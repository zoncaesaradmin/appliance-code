package outreach

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"

	"appliance-code/services/channel-integration/internal/delivery"
	"appliance-code/services/channel-integration/internal/identityclient"
	"appliance-code/services/channel-integration/internal/meta"
)

const maxRequestBytes = 16 << 10

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

type Logger interface {
	Infow(string, ...interface{})
	Warnw(string, ...interface{})
	Errorw(string, ...interface{})
}

type Resolver interface {
	PrepareOnboarding(context.Context, string, bool) (identityclient.OutreachResult, error)
}

type Sender interface {
	SendOnboardingTemplate(context.Context, string, string, string) (*meta.SendMessageResponse, error)
}

type Channel struct {
	ID               string
	Audience         string
	Resolver         Resolver
	Sender           Sender
	TemplateName     string
	TemplateLanguage string
}

type Request struct {
	ChannelID      string `json:"channel_id,omitempty"`
	Phone          string `json:"phone"`
	OptInConfirmed bool   `json:"opt_in_confirmed"`
}

type Response struct {
	Status    string `json:"status"`
	UserState string `json:"user_state,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type Handler struct {
	key              []byte
	templateName     string
	templateLanguage string
	resolver         Resolver
	sender           Sender
	logger           Logger
	channels         map[string]Channel
	defaultChannelID string
}

func NewHandler(key []byte, templateName, templateLanguage string, resolver Resolver, sender Sender, logger Logger) *Handler {
	return &Handler{
		key:              append([]byte(nil), key...),
		templateName:     strings.TrimSpace(templateName),
		templateLanguage: strings.TrimSpace(templateLanguage),
		resolver:         resolver,
		sender:           sender,
		logger:           logger,
	}
}

func NewMultiHandler(key []byte, defaultChannelID string, channels []Channel, logger Logger) *Handler {
	handler := &Handler{key: append([]byte(nil), key...), logger: logger, defaultChannelID: strings.TrimSpace(defaultChannelID), channels: make(map[string]Channel, len(channels))}
	for _, channel := range channels {
		handler.channels[channel.ID] = channel
	}
	return handler
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /internal/v1/channel/outreach/zonity-onboarding", h.handleOnboarding)
	mux.HandleFunc("POST /internal/v1/channel/outreach/operator", h.handleOperator)
}

func (h *Handler) handleOnboarding(w http.ResponseWriter, r *http.Request) {
	if len(h.key) != 32 || !validKey(r.Header.Get("X-Channel-Outreach-Key"), h.key) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	h.handleOutreach(w, r)
}

// handleOperator is reachable only through the control-plane's authenticated
// service proxy. The proxy supplies a private internal-auth token, so an
// employee does not need the channel outreach key or a CLI command.
func (h *Handler) handleOperator(w http.ResponseWriter, r *http.Request) {
	if len(strings.TrimSpace(r.Header.Get("X-Appliance-Internal-Auth"))) < 32 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	h.handleOutreach(w, r)
}

func (h *Handler) handleOutreach(w http.ResponseWriter, r *http.Request) {
	if len(h.channels) == 0 && (h.resolver == nil || h.sender == nil || h.templateName == "" || h.templateLanguage == "") {
		http.Error(w, "outreach is unavailable", http.StatusServiceUnavailable)
		return
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		http.Error(w, "send JSON content", http.StatusUnsupportedMediaType)
		return
	}
	var request Request
	decoder := json.NewDecoder(io.LimitReader(http.MaxBytesReader(w, r.Body, maxRequestBytes), maxRequestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid outreach request", http.StatusBadRequest)
		return
	}
	request.Phone = strings.TrimSpace(request.Phone)
	if !phonePattern.MatchString(request.Phone) || !request.OptInConfirmed {
		http.Error(w, "a valid opted-in phone number is required", http.StatusBadRequest)
		return
	}
	channel, ok := h.channelFor(request.ChannelID)
	if !ok || channel.Resolver == nil || channel.Sender == nil || channel.TemplateName == "" || channel.TemplateLanguage == "" {
		http.Error(w, "channel is unavailable", http.StatusBadRequest)
		return
	}
	if channel.Audience != "" && channel.Audience != "customer" {
		http.Error(w, "outreach channel audience is not customer", http.StatusBadRequest)
		return
	}
	decision, err := channel.Resolver.PrepareOnboarding(r.Context(), request.Phone, request.OptInConfirmed)
	if err != nil {
		h.logger.Errorw("channel outreach preparation failed", "event", "channel_outreach_failed", "error_kind", "identity_unavailable")
		http.Error(w, "outreach preparation is unavailable", http.StatusBadGateway)
		return
	}
	if !decision.Eligible {
		writeJSON(w, http.StatusOK, Response{Status: "skipped", UserState: decision.UserState, Reason: decision.Reason})
		return
	}
	response, err := channel.Sender.SendOnboardingTemplate(r.Context(), request.Phone, channel.TemplateName, channel.TemplateLanguage)
	if err != nil {
		state, _ := delivery.Outcome(err)
		h.logger.Errorw("channel outreach delivery failed", "event", "channel_outreach_delivery_failed", "delivery_state", state, "error_kind", deliveryErrorKind(err))
		message := "outreach delivery failed"
		if state == delivery.Uncertain {
			message = "outreach delivery outcome is uncertain; verify delivery before retrying"
		}
		http.Error(w, message, http.StatusBadGateway)
		return
	}
	providerMessages := 0
	if response != nil {
		providerMessages = len(response.Messages)
	}
	h.logger.Infow("channel outreach submitted", "event", "channel_outreach_sent", "provider", "meta", "provider_messages", providerMessages)
	writeJSON(w, http.StatusOK, Response{Status: "sent", UserState: decision.UserState})
}

func (h *Handler) channelFor(channelID string) (Channel, bool) {
	if len(h.channels) == 0 {
		return Channel{Resolver: h.resolver, Sender: h.sender, TemplateName: h.templateName, TemplateLanguage: h.templateLanguage}, true
	}
	channelID = strings.TrimSpace(channelID)
	if channelID == "" {
		if len(h.channels) > 1 {
			return Channel{}, false
		}
		channelID = h.defaultChannelID
	}
	channel, ok := h.channels[channelID]
	return channel, ok
}

func validKey(encoded string, expected []byte) bool {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	return err == nil && subtle.ConstantTimeCompare(decoded, expected) == 1
}

func deliveryErrorKind(err error) string {
	var deliveryErr *meta.DeliveryError
	if errors.As(err, &deliveryErr) && deliveryErr != nil && deliveryErr.Kind != "" {
		return deliveryErr.Kind
	}
	return "delivery_failed"
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
