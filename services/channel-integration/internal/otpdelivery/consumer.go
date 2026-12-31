package otpdelivery

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	gen "appliance-code/sdk/golang/gen/messaging"
	"appliance-code/sdk/golang/messaging"
	"appliance-code/services/channel-integration/internal/delivery"
	"appliance-code/services/channel-integration/internal/meta"
)

type Logger interface {
	Infow(string, ...interface{})
	Warnw(string, ...interface{})
	Errorw(string, ...interface{})
}

type Sender interface {
	SendOTPTemplate(context.Context, string, string, string, string) (*meta.SendMessageResponse, error)
}

type Channel struct {
	ID               string
	Audience         string
	Sender           Sender
	TemplateName     string
	TemplateLanguage string
}

// A distinct shared durable can replay the retained identity stream during
// rollout. The longer-lived delivery journal and OTP expiry prevent duplicate
// external sends, while unacknowledged events remain available.
const Subject = "event.identity.otp.requested"
const Durable = "channel-integration-whatsapp-otp-workers"

var (
	challengeIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	phonePattern       = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
)

// Run consumes the durable WhatsApp OTP delivery stream. Events for other
// channels are acknowledged without side effects, allowing independent
// adapters to share the same provider-neutral event subject.
func Run(ctx context.Context, client *messaging.Client, key []byte, templateName, templateLanguage string, sender Sender, logger Logger) error {
	return RunMulti(ctx, client, key, []Channel{{ID: "default", Sender: sender, TemplateName: templateName, TemplateLanguage: templateLanguage}}, "default", "", logger)
}

func RunMulti(ctx context.Context, client *messaging.Client, key []byte, channels []Channel, customerDefaultChannelID, providerDefaultChannelID string, logger Logger) error {
	keys, err := client.OpenRevisionKeys(ctx, delivery.Bucket, delivery.Retention)
	if err != nil {
		return err
	}
	return RunWithJournal(ctx, client, key, channels, customerDefaultChannelID, providerDefaultChannelID, logger, delivery.New(keys))
}

func RunWithJournal(ctx context.Context, client *messaging.Client, key []byte, channels []Channel, customerDefaultChannelID, providerDefaultChannelID string, logger Logger, journal *delivery.Journal) error {
	return RunSharedWithJournal(ctx, client, key, channels, customerDefaultChannelID, providerDefaultChannelID, logger, journal, nil)
}

func RunSharedWithJournal(ctx context.Context, client *messaging.Client, key []byte, channels []Channel, customerDefaultChannelID, providerDefaultChannelID string, logger Logger, journal *delivery.Journal, onReady func(bool)) error {
	if client == nil || len(key) != 32 || len(channels) == 0 || logger == nil || journal == nil {
		return errors.New("invalid OTP delivery consumer configuration")
	}
	byID := make(map[string]Channel, len(channels))
	for _, channel := range channels {
		if channel.ID == "" || channel.Sender == nil || channel.TemplateName == "" || channel.TemplateLanguage == "" {
			return errors.New("invalid OTP delivery channel configuration")
		}
		byID[channel.ID] = channel
	}
	defaultChannel, ok := byID[customerDefaultChannelID]
	if !ok {
		return errors.New("default customer OTP delivery channel is not configured")
	}
	providerChannel, providerConfigured := byID[providerDefaultChannelID]
	if providerDefaultChannelID != "" && !providerConfigured {
		return errors.New("default provider OTP delivery channel is not configured")
	}
	return client.SubscribeShared(ctx, Subject, Durable, func(ctx context.Context, message messaging.Message) error {
		event := message.Wire.GetIdentityEvent()
		if event == nil || event.GetType() != gen.IdentityEvent_OTP_REQUESTED || !contains(event.GetDeliveryChannels(), "whatsapp") {
			return nil
		}
		if !challengeIDPattern.MatchString(event.GetChallengeId()) || !phonePattern.MatchString(event.GetPhone()) {
			logger.Warnw("OTP event rejected", "event", "otp_delivery_rejected", "error_kind", "invalid_identity")
			return nil
		}
		expiresAt := event.GetExpiresAt()
		if expiresAt == nil || !expiresAt.IsValid() || !expiresAt.AsTime().After(time.Now()) {
			logger.Warnw("expired OTP event skipped", "event", "otp_delivery_skipped", "error_kind", "expired")
			return nil
		}
		codeBytes, err := messaging.Open(key, event.GetEncryptedCode())
		if err != nil {
			logger.Errorw("OTP event decryption failed", "event", "otp_delivery_failed", "error_kind", "decrypt_failed")
			return err
		}
		code := string(codeBytes)
		if len(code) != 6 {
			logger.Errorw("OTP event contained an invalid code", "event", "otp_delivery_failed", "error_kind", "invalid_code")
			return errors.New("invalid OTP code")
		}
		channel := defaultChannel
		if event.GetAudience() == "provider" {
			if !providerConfigured {
				logger.Errorw("provider OTP event has no provider WhatsApp channel", "event", "otp_delivery_failed", "error_kind", "provider_channel_unavailable")
				return errors.New("provider OTP delivery channel is unavailable")
			}
			channel = providerChannel
		}
		if configured, exists := byID[event.GetOriginChannel()]; exists && normalizedAudience(configured.Audience) == normalizedAudience(event.GetAudience()) {
			channel = configured
		}
		claim, state, err := journal.Reserve("otp", event.GetChallengeId())
		if err != nil {
			return err
		}
		if claim == nil {
			if state == delivery.Preparing || state == delivery.Sending {
				return errors.New("OTP delivery is being processed")
			}
			logger.Infow("duplicate OTP event skipped", "event", "otp_delivery_skipped", "delivery_state", state)
			return nil
		}
		if !expiresAt.AsTime().After(time.Now()) {
			return claim.Release()
		}
		if err := claim.BeginSend(); err != nil {
			return err
		}
		response, err := channel.Sender.SendOTPTemplate(ctx, event.GetPhone(), channel.TemplateName, channel.TemplateLanguage, code)
		if err != nil {
			kind, status, providerCode, providerType, providerMessage := safeDeliveryError(err)
			outcome, retry := delivery.Outcome(err)
			logger.Errorw("WhatsApp OTP delivery failed", "event", "otp_delivery_failed", "delivery_state", outcome, "error_kind", kind, "http_status", status, "provider_code", providerCode, "provider_type", providerType, "provider_message", providerMessage)
			if retry {
				if releaseErr := claim.Release(); releaseErr != nil {
					return releaseErr
				}
				return err
			}
			return claim.Finish(outcome)
		}
		if err := claim.Finish(delivery.Accepted); err != nil {
			return err
		}
		providerMessages := 0
		messageID := ""
		messageStatus := ""
		if response != nil {
			providerMessages = len(response.Messages)
			if providerMessages > 0 {
				messageID = response.Messages[0].ID
				messageStatus = response.Messages[0].MessageStatus
			}
		}
		// Meta's synchronous response means that it accepted the message for
		// processing. Actual WhatsApp delivery is reported asynchronously by
		// the status webhook and must not be described as delivered here.
		logger.Infow("WhatsApp OTP accepted by Meta", "event", "otp_delivery_accepted", "provider", "meta", "provider_messages", providerMessages, "message_id", messageID, "message_status", messageStatus)
		return nil
	}, onReady)
}

func normalizedAudience(audience string) string {
	if strings.EqualFold(strings.TrimSpace(audience), "provider") {
		return "provider"
	}
	return "customer"
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), want) {
			return true
		}
	}
	return false
}

func safeDeliveryError(err error) (string, int, int, string, string) {
	var deliveryErr *meta.DeliveryError
	if errors.As(err, &deliveryErr) {
		if deliveryErr == nil {
			return "delivery_failed", 0, 0, "", ""
		}
		return deliveryErr.Kind, deliveryErr.StatusCode, deliveryErr.ProviderCode, deliveryErr.ProviderType, deliveryErr.ProviderMessage
	}
	return "delivery_failed", 0, 0, "", ""
}
