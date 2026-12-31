package webhook

import (
	"appliance-code/services/channel-integration/internal/delivery"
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
	journal             *delivery.Journal
	requireMessageID    bool
	dependencyReady     func(context.Context) error
	ready               atomic.Bool
	otpReady            atomic.Bool
}

// SetJournal is called at startup before the HTTP listener begins accepting
// requests. The signed appliance deployment uses the same durable journal on
// every replica.
func (h *Handler) SetJournal(journal *delivery.Journal, ready func(context.Context) error) {
	h.journal = journal
	h.requireMessageID = true
	h.dependencyReady = ready
}

func (h *Handler) SetPrincipalResolver(resolver identityclient.Resolver) {
	h.principalResolver = resolver
}

func (h *Handler) SetInteractionResolver(resolver InteractionResolver) {
	h.interactionResolver = resolver
}

// SetReady controls HTTP readiness after identity registration. The shared
// delivery journal remains a separate dependency of webhook processing.
func (h *Handler) SetReady(ready bool) {
	h.ready.Store(ready)
}

// SetOTPReady tracks the background worker independently of HTTP availability.
func (h *Handler) SetOTPReady(ready bool) {
	h.otpReady.Store(ready)
}

func NewHandler(verifyToken, appSecret string, sender MessageSender, logger Logger) *Handler {
	if logger == nil {
		panic("channel integration logger is required")
	}
	return &Handler{credentials: []Credential{{VerifyToken: verifyToken, AppSecret: appSecret}}, sender: sender, logger: logger, journal: delivery.NewMemory()}
}

func NewMultiHandler(verifyToken, appSecret string, channels []Channel, logger Logger) *Handler {
	return NewMultiHandlerWithCredentials([]Credential{{VerifyToken: verifyToken, AppSecret: appSecret}}, channels, logger)
}

func NewMultiHandlerWithCredentials(credentials []Credential, channels []Channel, logger Logger) *Handler {
	if logger == nil {
		panic("channel integration logger is required")
	}
	handler := &Handler{credentials: append([]Credential(nil), credentials...), logger: logger, journal: delivery.NewMemory()}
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
	mux.HandleFunc("GET /health/otp-ready", h.handleOTPReady)
}
func (h *Handler) handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
func (h *Handler) handleReady(w http.ResponseWriter, r *http.Request) {
	if !h.ready.Load() || (h.dependencyReady != nil && h.dependencyReady(r.Context()) != nil) {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}
	h.handleLive(w, nil)
}
func (h *Handler) handleOTPReady(w http.ResponseWriter, r *http.Request) {
	if !h.otpReady.Load() || (h.dependencyReady != nil && h.dependencyReady(r.Context()) != nil) {
		http.Error(w, "OTP worker not ready", http.StatusServiceUnavailable)
		return
	}
	h.handleLive(w, r)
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
				if channel.Audience == "provider" && channel.InteractionResolver == nil {
					// Never fall back to customer handling on the work number.
					h.logger.Infow("webhook message skipped", "event", "webhook_message_skipped", "reason", "provider_inbound_unsupported", "channel_id", channel.ID)
					summary.otherMessages++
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
				if message.ID == "" && h.requireMessageID {
					summary.otherMessages++
					h.logger.Warnw("webhook message skipped", "event", "webhook_message_skipped", "reason", "missing_message_id")
					continue
				}
				var claim *delivery.Claim
				if message.ID != "" {
					var state string
					var err error
					claim, state, err = h.journal.Reserve("webhook:"+channel.ID, message.ID)
					if err != nil || state == delivery.Preparing || state == delivery.Sending {
						summary.repliesFailed++
						h.logger.Warnw("webhook delivery reservation unavailable", "event", "webhook_delivery_pending", "delivery_state", state)
						continue
					}
					if claim == nil {
						summary.duplicateMessages++
						h.logger.Infow("duplicate webhook message skipped", "event", "webhook_duplicate_message_skipped", "message_id_present", true, "delivery_state", state)
						continue
					}
				}
				resolver := channel.InteractionResolver
				if resolver == nil {
					resolver = h.interactionResolver
				}
				sender := channel.Sender
				if sender == nil {
					sender = h.sender
				}
				if sender == nil {
					if claim != nil {
						_ = claim.Release()
					}
					summary.repliesSkipped++
					continue
				}
				summary.replyAttempts++
				var actions []identityclient.Action
				if resolver != nil {
					phone := normalizePhone(message.From)
					result, err := resolver.Interact(ctx, message.From, phone, identityclient.InteractionInput{EventID: message.ID, Kind: kind, Text: text, ActionID: actionID, Latitude: latitude, Longitude: longitude})
					if err != nil {
						if claim != nil {
							_ = claim.Release()
						}
						summary.repliesFailed++
						h.logger.Errorw("channel interaction failed", "event", "channel_interaction_failed", "error_kind", "identity_unavailable")
						continue
					}
					actions = result.Actions
				} else {
					actions = []identityclient.Action{{Kind: "text", Text: "Thanks for your message."}}
				}
				if claim != nil && claim.BeginSend() != nil {
					summary.repliesFailed++
					continue
				}
				sent, sendErr := h.sendActions(ctx, message.From, actions, sender)
				summary.repliesSent += sent
				outcome, retry := delivery.Outcome(sendErr)
				if sent > 0 && sendErr != nil {
					outcome, retry = delivery.Partial, false
				}
				var journalErr error
				if claim != nil {
					if retry {
						journalErr = claim.Release()
					} else {
						journalErr = claim.Finish(outcome)
					}
				}
				if sendErr != nil || journalErr != nil {
					summary.repliesFailed++
					errorKind, statusCode := safeDeliveryError(sendErr)
					h.logger.Errorw("webhook reply failed", "event", "webhook_reply_failed", "provider", "meta", "delivery_state", outcome, "error_kind", errorKind, "http_status", statusCode)
					continue
				}
				h.logger.Infow("webhook reply sent", "event", "webhook_reply_sent", "provider", "meta", "replies_sent", sent)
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
		// ambiguous in that state, so fail closed instead of processing traffic
		// for the wrong audience.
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
