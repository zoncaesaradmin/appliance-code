package webhook

import (
	"appliance-code/services/channel-integration/internal/identityclient"
	"appliance-code/services/channel-integration/internal/meta"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const maxWebhookBytes = 1 << 20

type Logger interface {
	Infow(string, ...interface{})
	Warnw(string, ...interface{})
	Errorw(string, ...interface{})
}
type MessageSender interface {
	SendText(context.Context, string, string) (*meta.SendMessageResponse, error)
}
type ProviderEventSink interface {
	Deliver(context.Context, string, meta.Message) error
}
type RichMessageSender interface {
	MessageSender
	SendLocationRequest(context.Context, string, string) (*meta.SendMessageResponse, error)
	SendReplyButtons(context.Context, string, string, []meta.InteractiveReply) (*meta.SendMessageResponse, error)
	SendList(context.Context, string, string, []meta.InteractiveRow) (*meta.SendMessageResponse, error)
}
type InteractionResolver interface {
	Interact(context.Context, string, string, identityclient.InteractionInput) (identityclient.InteractionResult, error)
}
type Channel struct {
	ID                  string
	Audience            string
	PhoneNumberID       string
	Sender              MessageSender
	InteractionResolver InteractionResolver
}

type Credential struct {
	VerifyToken string
	AppSecret   string
}

type Handler struct {
	credentials         []Credential
	sender              MessageSender
	channels            map[string][]Channel
	logger              Logger
	principalResolver   identityclient.Resolver
	interactionResolver InteractionResolver
	providerSink        ProviderEventSink
	deduplicator        *messageDeduplicator
	now                 func() time.Time
	ready               atomic.Bool
}

func (h *Handler) SetPrincipalResolver(resolver identityclient.Resolver) {
	h.principalResolver = resolver
}

func (h *Handler) SetInteractionResolver(resolver InteractionResolver) {
	h.interactionResolver = resolver
}

func (h *Handler) SetProviderEventSink(sink ProviderEventSink) {
	h.providerSink = sink
}

// SetReady controls whether the handler may receive traffic that depends on
// the configured OTP delivery transport. Liveness remains process-only.
func (h *Handler) SetReady(ready bool) {
	h.ready.Store(ready)
}

func NewHandler(verifyToken, appSecret string, sender MessageSender, logger Logger) *Handler {
	if logger == nil {
		panic("channel integration logger is required")
	}
	return &Handler{credentials: []Credential{{VerifyToken: verifyToken, AppSecret: appSecret}}, sender: sender, logger: logger, now: time.Now, deduplicator: newMessageDeduplicator(time.Now)}
}

func NewMultiHandler(verifyToken, appSecret string, channels []Channel, logger Logger) *Handler {
	return NewMultiHandlerWithCredentials([]Credential{{VerifyToken: verifyToken, AppSecret: appSecret}}, channels, logger)
}

func NewMultiHandlerWithCredentials(credentials []Credential, channels []Channel, logger Logger) *Handler {
	if logger == nil {
		panic("channel integration logger is required")
	}
	handler := &Handler{credentials: append([]Credential(nil), credentials...), logger: logger, now: time.Now, deduplicator: newMessageDeduplicator(time.Now)}
	handler.channels = make(map[string][]Channel, len(channels))
	for _, channel := range channels {
		if channel.PhoneNumberID != "" {
			handler.channels[channel.PhoneNumberID] = append(handler.channels[channel.PhoneNumberID], channel)
		}
	}
	return handler
}
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /webhook", h.handleVerify)
	mux.HandleFunc("POST /webhook", h.handleEvent)
	mux.HandleFunc("GET /healthz", h.handleLive)
	mux.HandleFunc("GET /health/live", h.handleLive)
	mux.HandleFunc("GET /health/ready", h.handleReady)
}
func (h *Handler) handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
func (h *Handler) handleReady(w http.ResponseWriter, _ *http.Request) {
	if !h.ready.Load() {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}
	h.handleLive(w, nil)
}
func (h *Handler) handleVerify(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	mode := query.Get("hub.mode")
	verifyToken := query.Get("hub.verify_token")
	challenge := query.Get("hub.challenge")
	modeValid := mode == "subscribe"
	tokenMatches := h.verifyTokenMatches(verifyToken)
	challengePresent := challenge != ""
	valid := modeValid && tokenMatches && challengePresent
	if !valid || challenge == "" {
		h.logger.Warnw("webhook verification rejected",
			"event", "webhook_verification_rejected",
			"method", r.Method,
			"path", r.URL.Path,
			"mode", mode,
			"mode_valid", modeValid,
			"verify_token_present", verifyToken != "",
			"verify_token_matches", tokenMatches,
			"challenge_present", challengePresent,
		)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	h.logger.Infow("webhook verification accepted",
		"event", "webhook_verification_accepted",
		"method", r.Method,
		"path", r.URL.Path,
		"mode", mode,
		"challenge_present", challengePresent,
	)
	_, _ = w.Write([]byte(challenge))
}
func (h *Handler) handleEvent(w http.ResponseWriter, r *http.Request) {
	body, err := readBoundedBody(w, r)
	if err != nil {
		h.logger.Warnw("webhook request rejected", "event", "webhook_request_rejected", "reason", "body_read_failed")
		return
	}
	if !h.appSecretMatches(body, r.Header.Get("X-Hub-Signature-256")) {
		h.logger.Warnw("webhook signature rejected", "event", "webhook_signature_rejected", "signature_present", strings.TrimSpace(r.Header.Get("X-Hub-Signature-256")) != "")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var payload meta.WebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		h.logger.Warnw("webhook payload rejected", "event", "webhook_payload_rejected", "reason", "invalid_json")
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	h.logger.Infow("webhook received", "event", "webhook_received", "kind", classify(payload))
	deliveryStatuses := h.logDeliveryStatuses(payload)
	summary := h.replyToTextMessages(r.Context(), payload)
	h.logger.Infow("webhook processed", "event", "webhook_processed", "kind", classify(payload), "delivery_statuses", deliveryStatuses, "text_messages", summary.textMessages, "location_messages", summary.locationMessages, "other_messages", summary.otherMessages, "duplicate_messages", summary.duplicateMessages, "reply_attempts", summary.replyAttempts, "replies_sent", summary.repliesSent, "replies_failed", summary.repliesFailed, "replies_skipped", summary.repliesSkipped)
	if summary.repliesFailed > 0 {
		http.Error(w, "temporary webhook processing failure", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) logDeliveryStatuses(payload meta.WebhookPayload) int {
	count := 0
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			for _, status := range change.Value.Statuses {
				count++
				fields := []interface{}{
					"event", "whatsapp_delivery_status",
					"provider", "meta",
					"message_id", status.ID,
					"status", status.Status,
				}
				if status.Timestamp != "" {
					fields = append(fields, "provider_timestamp", status.Timestamp)
				}
				if status.Status == "failed" || len(status.Errors) > 0 {
					for _, deliveryError := range status.Errors {
						fields = append(fields, "provider_code", deliveryError.Code, "provider_title", deliveryError.Title, "provider_message", deliveryError.Message)
					}
					h.logger.Errorw("WhatsApp delivery status reported failure", fields...)
					continue
				}
				h.logger.Infow("WhatsApp delivery status received", fields...)
			}
		}
	}
	return count
}

func (h *Handler) verifyTokenMatches(got string) bool {
	matched := false
	for _, credential := range h.credentials {
		if subtle.ConstantTimeCompare([]byte(got), []byte(credential.VerifyToken)) == 1 {
			matched = true
		}
	}
	return matched
}

func (h *Handler) appSecretMatches(body []byte, signature string) bool {
	matched := false
	for _, credential := range h.credentials {
		if VerifySignature(credential.AppSecret, body, signature) == nil {
			matched = true
		}
	}
	return matched
}

func readBoundedBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
			return nil, err
		}
		http.Error(w, "bad request", http.StatusBadRequest)
		return nil, err
	}
	return body, nil
}

type replySummary struct {
	textMessages      int
	locationMessages  int
	otherMessages     int
	replyAttempts     int
	repliesSent       int
	repliesFailed     int
	repliesSkipped    int
	duplicateMessages int
}

func (h *Handler) replyToTextMessages(ctx context.Context, payload meta.WebhookPayload) replySummary {
	var summary replySummary
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			channel, channelKnown := h.channelFor(change.Value)
			for _, message := range change.Value.Messages {
				if !channelKnown {
					summary.otherMessages++
					h.logger.Warnw("webhook message skipped", "event", "webhook_message_skipped", "reason", "unknown_channel")
					continue
				}
				if channel.Audience == "provider" {
					summary.otherMessages++
					if h.providerSink == nil || h.providerSink.Deliver(ctx, channel.ID, message) != nil {
						summary.repliesFailed++
						h.logger.Warnw("provider channel message could not be routed", "event", "provider_channel_not_routed", "channel_id", channel.ID)
					} else {
						h.logger.Infow("provider channel message routed", "event", "provider_channel_message_routed", "channel_id", channel.ID)
					}
					continue
				}
				kind, text, actionID, latitude, longitude, supported := messageInput(message)
				if !supported || message.From == "" {
					summary.otherMessages++
					continue
				}
				if kind == "text" {
					summary.textMessages++
				} else {
					summary.locationMessages++
				}
				if message.ID != "" && !h.deduplicator.reserve(message.ID) {
					summary.duplicateMessages++
					h.logger.Infow("duplicate webhook message skipped", "event", "webhook_duplicate_message_skipped", "message_id_present", true)
					continue
				}
				reserved := message.ID != ""
				resolver := channel.InteractionResolver
				if resolver == nil {
					resolver = h.interactionResolver
				}
				sender := channel.Sender
				if sender == nil {
					sender = h.sender
				}
				if resolver != nil {
					summary.replyAttempts++
					phone := normalizePhone(message.From)
					result, err := resolver.Interact(ctx, message.From, phone, identityclient.InteractionInput{EventID: message.ID, Kind: kind, Text: text, ActionID: actionID, Latitude: latitude, Longitude: longitude})
					if err == nil {
						sent, sendErr := h.sendActions(ctx, message.From, result.Actions, sender)
						if sendErr == nil {
							summary.repliesSent += sent
						} else {
							if reserved {
								h.deduplicator.release(message.ID)
							}
							summary.repliesFailed++
						}
					} else {
						if reserved {
							h.deduplicator.release(message.ID)
						}
						summary.repliesFailed++
						h.logger.Errorw("channel interaction failed", "event", "channel_interaction_failed", "error_kind", "identity_unavailable")
					}
					continue
				}
				if sender == nil {
					if reserved {
						h.deduplicator.release(message.ID)
					}
					summary.repliesSkipped++
					continue
				}
				summary.replyAttempts++
				reply := "Thanks for your message."
				response, err := sender.SendText(ctx, message.From, reply)
				if err != nil {
					if reserved {
						h.deduplicator.release(message.ID)
					}
					summary.repliesFailed++
					errorKind, statusCode := safeDeliveryError(err)
					h.logger.Errorw("webhook reply failed", "event", "webhook_reply_failed", "provider", "meta", "error_kind", errorKind, "http_status", statusCode)
					continue
				}
				summary.repliesSent++
				providerMessages := 0
				if response != nil {
					providerMessages = len(response.Messages)
				}
				h.logger.Infow("webhook reply sent", "event", "webhook_reply_sent", "provider", "meta", "provider_messages", providerMessages)
			}
		}
	}
	if summary.repliesSkipped > 0 {
		h.logger.Warnw("webhook reply skipped", "event", "webhook_reply_skipped", "reason", "sender_unavailable", "replies_skipped", summary.repliesSkipped)
	}
	return summary
}

func (h *Handler) sendActions(ctx context.Context, to string, actions []identityclient.Action, sender MessageSender) (int, error) {
	rich, _ := sender.(RichMessageSender)
	sent := 0
	for _, action := range actions {
		var err error
		switch action.Kind {
		case "text":
			_, err = sender.SendText(ctx, to, action.Text)
		case "location_request":
			if rich == nil {
				return sent, fmt.Errorf("rich WhatsApp sender is unavailable")
			}
			_, err = rich.SendLocationRequest(ctx, to, action.Text)
		case "reply_buttons":
			if rich == nil {
				return sent, fmt.Errorf("rich WhatsApp sender is unavailable")
			}
			buttons := make([]meta.InteractiveReply, len(action.Buttons))
			for i, button := range action.Buttons {
				buttons[i] = meta.InteractiveReply{ID: button.ID, Title: button.Title}
			}
			_, err = rich.SendReplyButtons(ctx, to, action.Text, buttons)
		case "list":
			if rich == nil {
				return sent, fmt.Errorf("rich WhatsApp sender is unavailable")
			}
			rows := make([]meta.InteractiveRow, len(action.Rows))
			for i, row := range action.Rows {
				rows[i] = meta.InteractiveRow{ID: row.ID, Title: row.Title, Description: row.Description}
			}
			_, err = rich.SendList(ctx, to, action.Text, rows)
		default:
			continue
		}
		if err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

func (h *Handler) channelFor(value meta.Value) (Channel, bool) {
	if len(h.channels) == 0 {
		return Channel{Sender: h.sender, InteractionResolver: h.interactionResolver}, true
	}
	channels, ok := h.channels[value.Metadata.PhoneNumberID]
	if !ok || len(channels) != 1 {
		// A temporary customer/provider configuration may deliberately share a
		// Meta phone number for outbound OTP testing. Inbound webhook routing is
		// ambiguous in that state, so fail closed instead of sending customer
		// traffic to the provider sink (or vice versa).
		return Channel{}, false
	}
	return channels[0], true
}

func messageInput(message meta.Message) (kind, text, actionID string, latitude, longitude *float64, supported bool) {
	switch {
	case message.Type == "text" && message.Text != nil:
		return "text", message.Text.Body, "", nil, nil, true
	case message.Type == "location" && message.Location != nil:
		return "location", "", "", &message.Location.Latitude, &message.Location.Longitude, true
	case message.Type == "interactive" && message.Interactive != nil && message.Interactive.ButtonReply != nil:
		return "reply", message.Interactive.ButtonReply.Title, message.Interactive.ButtonReply.ID, nil, nil, true
	case message.Type == "interactive" && message.Interactive != nil && message.Interactive.ListReply != nil:
		return "list_selection", message.Interactive.ListReply.Title, message.Interactive.ListReply.ID, nil, nil, true
	case message.Type == "button" && message.Button != nil:
		return "reply", message.Button.Text, firstNonEmpty(message.Button.Payload, message.Button.ID), nil, nil, true
	default:
		return "", "", "", nil, nil, false
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func normalizePhone(sender string) string {
	sender = strings.TrimSpace(sender)
	if sender == "" {
		return ""
	}
	if strings.HasPrefix(sender, "+") {
		for _, char := range sender[1:] {
			if char < '0' || char > '9' {
				return ""
			}
		}
		if len(sender) >= 9 && len(sender) <= 16 {
			return sender
		}
		return ""
	}
	for _, char := range sender {
		if char < '0' || char > '9' {
			return ""
		}
	}
	if len(sender) < 8 || len(sender) > 15 || sender[0] == '0' {
		return ""
	}
	return "+" + sender
}

func classify(payload meta.WebhookPayload) string {
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			if len(change.Value.Messages) > 0 {
				return "user_message"
			}
			if len(change.Value.Statuses) > 0 {
				return "status_update"
			}
		}
	}
	return "other"
}

func safeDeliveryError(err error) (string, int) {
	if err == nil {
		return "", 0
	}
	var deliveryErr *meta.DeliveryError
	if errors.As(err, &deliveryErr) {
		return deliveryErr.Kind, deliveryErr.StatusCode
	}
	return "unknown", 0
}
