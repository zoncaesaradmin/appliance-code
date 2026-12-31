package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/services/channel-integration/internal/identityclient"
	"appliance-code/services/channel-integration/internal/meta"
)

type senderStub struct {
	response *meta.SendMessageResponse
	err      error
	body     string
	calls    int
}

type resolverStub struct {
	principal identityclient.Principal
	err       error
}

type interactionStub struct {
	result identityclient.InteractionResult
	err    error
	input  identityclient.InteractionInput
	to     string
}

type richSenderStub struct {
	senderStub
	locationCalls int
	listCalls     int
	buttonCalls   int
}

func (s resolverStub) Resolve(context.Context, string, string) (identityclient.Principal, error) {
	return s.principal, s.err
}

func (s *senderStub) SendText(_ context.Context, _, body string) (*meta.SendMessageResponse, error) {
	s.calls++
	s.body = body
	return s.response, s.err
}

func (s *interactionStub) Interact(_ context.Context, _, to string, input identityclient.InteractionInput) (identityclient.InteractionResult, error) {
	s.to = to
	s.input = input
	return s.result, s.err
}

func (s *richSenderStub) SendLocationRequest(context.Context, string, string) (*meta.SendMessageResponse, error) {
	s.locationCalls++
	return s.response, s.err
}

func (s *richSenderStub) SendReplyButtons(context.Context, string, string, []meta.InteractiveReply) (*meta.SendMessageResponse, error) {
	s.buttonCalls++
	return s.response, s.err
}

func (s *richSenderStub) SendList(context.Context, string, string, []meta.InteractiveRow) (*meta.SendMessageResponse, error) {
	s.listCalls++
	return s.response, s.err
}

type capturedLog struct {
	message string
	fields  []interface{}
}

type captureLogger struct {
	entries []capturedLog
}

func (l *captureLogger) Infow(message string, fields ...interface{}) {
	l.entries = append(l.entries, capturedLog{message: message, fields: fields})
}

func (l *captureLogger) Warnw(message string, fields ...interface{}) {
	l.entries = append(l.entries, capturedLog{message: message, fields: fields})
}

func (l *captureLogger) Errorw(message string, fields ...interface{}) {
	l.entries = append(l.entries, capturedLog{message: message, fields: fields})
}

func (l *captureLogger) hasEvent(event string) bool {
	for _, entry := range l.entries {
		for i := 0; i+1 < len(entry.fields); i += 2 {
			if entry.fields[i] == "event" && entry.fields[i+1] == event {
				return true
			}
		}
	}
	return false
}

func (l *captureLogger) hasField(key string, want interface{}) bool {
	for _, entry := range l.entries {
		for i := 0; i+1 < len(entry.fields); i += 2 {
			if entry.fields[i] == key && entry.fields[i+1] == want {
				return true
			}
		}
	}
	return false
}

func TestHandleVerifyLogsSafeRejectionDetails(t *testing.T) {
	logger := &captureLogger{}
	handler := NewHandler("expected-token", "app-secret", &senderStub{}, logger)
	request := httptest.NewRequest(http.MethodGet, "/webhook?hub.mode=subscribe&hub.verify_token=wrong-token&hub.challenge=challenge", nil)
	recorder := httptest.NewRecorder()

	handler.handleVerify(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
	if !logger.hasEvent("webhook_verification_rejected") {
		t.Fatalf("missing rejection log: %#v", logger.entries)
	}
	if !logger.hasField("verify_token_present", true) || !logger.hasField("verify_token_matches", false) {
		t.Fatalf("missing safe verification details: %#v", logger.entries)
	}
	if strings.Contains(fmt.Sprint(logger.entries), "wrong-token") {
		t.Fatal("verification token leaked into log fields")
	}
}

func TestHealthEndpointsSeparateLivenessFromMessagingReadiness(t *testing.T) {
	logger := &captureLogger{}
	handler := NewHandler("expected-token", "app-secret", &senderStub{}, logger)
	mux := http.NewServeMux()
	handler.Register(mux)

	readyRequest := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	readyRecorder := httptest.NewRecorder()
	mux.ServeHTTP(readyRecorder, readyRequest)
	if readyRecorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("initial readiness status = %d, want %d", readyRecorder.Code, http.StatusServiceUnavailable)
	}

	liveRequest := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	liveRecorder := httptest.NewRecorder()
	mux.ServeHTTP(liveRecorder, liveRequest)
	if liveRecorder.Code != http.StatusOK {
		t.Fatalf("liveness status = %d, want %d", liveRecorder.Code, http.StatusOK)
	}

	handler.SetReady(true)
	readyRecorder = httptest.NewRecorder()
	mux.ServeHTTP(readyRecorder, readyRequest)
	if readyRecorder.Code != http.StatusOK {
		t.Fatalf("ready status after dependency recovery = %d, want %d", readyRecorder.Code, http.StatusOK)
	}
	workerRequest := httptest.NewRequest(http.MethodGet, "/health/otp-ready", nil)
	workerRecorder := httptest.NewRecorder()
	mux.ServeHTTP(workerRecorder, workerRequest)
	if workerRecorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("HTTP readiness must not claim OTP worker readiness: %d", workerRecorder.Code)
	}
	handler.SetOTPReady(true)
	workerRecorder = httptest.NewRecorder()
	mux.ServeHTTP(workerRecorder, workerRequest)
	if workerRecorder.Code != http.StatusOK {
		t.Fatalf("OTP-ready status after worker recovery = %d", workerRecorder.Code)
	}
	handler.SetOTPReady(false)
	readyRecorder = httptest.NewRecorder()
	mux.ServeHTTP(readyRecorder, readyRequest)
	if readyRecorder.Code != http.StatusOK {
		t.Fatal("worker outage removed healthy webhook readiness")
	}
}

func TestHandleEventLogsReferenceLifecycle(t *testing.T) {
	logger := &captureLogger{}
	handler := NewHandler("expected-token", "app-secret", &senderStub{response: &meta.SendMessageResponse{}}, logger)
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"messages":[{"id":"wamid.lifecycle","from":"919999999999","type":"text","text":{"body":"private message"}}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()

	handler.handleEvent(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	for _, event := range []string{"webhook_received", "webhook_reply_sent", "webhook_processed"} {
		if !logger.hasEvent(event) {
			t.Fatalf("missing %s log: %#v", event, logger.entries)
		}
	}
	if !logger.hasField("kind", "user_message") || !logger.hasField("text_messages", 1) || !logger.hasField("replies_sent", 1) || !logger.hasField("replies_failed", 0) || !logger.hasField("duplicate_messages", 0) {
		t.Fatalf("missing lifecycle counts: %#v", logger.entries)
	}
	if strings.Contains(fmt.Sprint(logger.entries), "919999999999") || strings.Contains(fmt.Sprint(logger.entries), "private message") {
		t.Fatal("personal data appeared in logs")
	}
}

func TestHandleEventSendsAcknowledgementWithoutLoggingSender(t *testing.T) {
	logger := &captureLogger{}
	sender := &senderStub{response: &meta.SendMessageResponse{}}
	handler := NewHandler("expected-token", "app-secret", sender, logger)
	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"from":"919999999999","type":"text","text":{"body":"private message"}}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()

	handler.handleEvent(recorder, request)

	if recorder.Code != http.StatusOK || sender.body != "Thanks for your message." || strings.Contains(fmt.Sprint(logger.entries), "919999999999") {
		t.Fatalf("acknowledgement lifecycle failed: status=%d body=%q logs=%#v", recorder.Code, sender.body, logger.entries)
	}
}

func TestHandleEventSendsAcknowledgementInsteadOfDiscoveryLink(t *testing.T) {
	logger := &captureLogger{}
	sender := &senderStub{response: &meta.SendMessageResponse{}}
	handler := NewHandler("expected-token", "app-secret", sender, logger)
	handler.SetPrincipalResolver(resolverStub{principal: identityclient.Principal{ChannelID: "customer-whatsapp", Audience: "customer", AuthMethod: "channel_proof", DiscoveryURL: "https://example.test/app/discover?token=opaque"}})
	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"from":"919999999999","type":"text","text":{"body":"hello"}}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()
	handler.handleEvent(recorder, request)
	if recorder.Code != http.StatusOK || sender.body != "Thanks for your message." {
		t.Fatalf("unexpected acknowledgement: status=%d body=%q", recorder.Code, sender.body)
	}
}

func TestHandleEventRoutesWhatsAppInputThroughStatefulInteraction(t *testing.T) {
	logger := &captureLogger{}
	sender := &richSenderStub{senderStub: senderStub{response: &meta.SendMessageResponse{}}}
	interaction := &interactionStub{result: identityclient.InteractionResult{Actions: []identityclient.Action{{Kind: "text", Text: "Welcome"}, {Kind: "location_request", Text: "Share a location"}}}}
	handler := NewHandler("expected-token", "app-secret", sender, logger)
	handler.SetInteractionResolver(interaction)
	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"id":"wamid.interaction","from":"919999999999","type":"text","text":{"body":"hi"}}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()

	handler.handleEvent(recorder, request)

	if recorder.Code != http.StatusOK || interaction.input.Kind != "text" || interaction.input.Text != "hi" || interaction.to != "+919999999999" {
		t.Fatalf("interaction input = %#v, to=%q, status=%d", interaction.input, interaction.to, recorder.Code)
	}
	if sender.calls != 1 || sender.locationCalls != 1 {
		t.Fatalf("sent actions = text:%d location:%d", sender.calls, sender.locationCalls)
	}
}

func TestMultiHandlerRoutesInboundMessageByMetaPhoneNumberID(t *testing.T) {
	logger := &captureLogger{}
	mainSender := &senderStub{response: &meta.SendMessageResponse{}}
	supportSender := &senderStub{response: &meta.SendMessageResponse{}}
	mainInteraction := &interactionStub{result: identityclient.InteractionResult{Actions: []identityclient.Action{{Kind: "text", Text: "main"}}}}
	supportInteraction := &interactionStub{result: identityclient.InteractionResult{Actions: []identityclient.Action{{Kind: "text", Text: "support"}}}}
	handler := NewMultiHandler("expected-token", "app-secret", []Channel{
		{ID: "customer-whatsapp-main", PhoneNumberID: "111", Sender: mainSender, InteractionResolver: mainInteraction},
		{ID: "customer-whatsapp-support", PhoneNumberID: "222", Sender: supportSender, InteractionResolver: supportInteraction},
	}, logger)
	body := []byte(`{"entry":[{"changes":[{"value":{"metadata":{"phone_number_id":"222"},"messages":[{"id":"wamid.multi","from":"919999999999","type":"text","text":{"body":"hi"}}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()
	handler.handleEvent(recorder, request)
	if recorder.Code != http.StatusOK || mainSender.calls != 0 || supportSender.calls != 1 || supportSender.body != "support" || supportInteraction.to != "+919999999999" {
		t.Fatalf("multi-channel routing failed: status=%d main=%d support=%d body=%q interaction=%q", recorder.Code, mainSender.calls, supportSender.calls, supportSender.body, supportInteraction.to)
	}
}

func TestHandleEventRoutesLocationThroughStatefulInteraction(t *testing.T) {
	logger := &captureLogger{}
	sender := &richSenderStub{senderStub: senderStub{response: &meta.SendMessageResponse{}}}
	interaction := &interactionStub{result: identityclient.InteractionResult{Actions: []identityclient.Action{{Kind: "list", Text: "Choose a zonity."}}}}
	handler := NewHandler("expected-token", "app-secret", sender, logger)
	handler.SetInteractionResolver(interaction)
	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"id":"wamid.location","from":"919999999999","type":"location","location":{"latitude":12.7184,"longitude":77.7139}}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()

	handler.handleEvent(recorder, request)

	if recorder.Code != http.StatusOK || interaction.input.Kind != "location" || interaction.input.Latitude == nil || interaction.input.Longitude == nil {
		t.Fatalf("location interaction input = %#v, status=%d", interaction.input, recorder.Code)
	}
	if *interaction.input.Latitude != 12.7184 || *interaction.input.Longitude != 77.7139 || sender.listCalls != 1 {
		t.Fatalf("location interaction = %#v, list calls=%d", interaction.input, sender.listCalls)
	}
}

func TestHandleEventRoutesListSelectionThroughStatefulInteraction(t *testing.T) {
	logger := &captureLogger{}
	sender := &richSenderStub{senderStub: senderStub{response: &meta.SendMessageResponse{}}}
	interaction := &interactionStub{result: identityclient.InteractionResult{Actions: []identityclient.Action{{Kind: "text", Text: "Your request was sent."}}}}
	handler := NewHandler("expected-token", "app-secret", sender, logger)
	handler.SetInteractionResolver(interaction)
	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"id":"wamid.list-selection","from":"919999999999","type":"interactive","interactive":{"type":"list_reply","list_reply":{"id":"zone-1","title":"Local zonity"}}}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()

	handler.handleEvent(recorder, request)

	if recorder.Code != http.StatusOK || interaction.input.Kind != "list_selection" || interaction.input.ActionID != "zone-1" || interaction.input.Text != "Local zonity" {
		t.Fatalf("list selection interaction = %#v, status=%d", interaction.input, recorder.Code)
	}
	if sender.calls != 1 || sender.body != "Your request was sent." {
		t.Fatalf("selection response = calls:%d body:%q", sender.calls, sender.body)
	}
}

func TestHandleEventSkipsDuplicateMessageDelivery(t *testing.T) {
	logger := &captureLogger{}
	sender := &senderStub{response: &meta.SendMessageResponse{}}
	handler := NewHandler("expected-token", "app-secret", sender, logger)
	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"id":"wamid.duplicate","from":"919999999999","type":"text","text":{"body":"hello"}}]}}]}]}`)
	for attempt := 0; attempt < 2; attempt++ {
		request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
		request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
		recorder := httptest.NewRecorder()
		handler.handleEvent(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("attempt %d status = %d, want %d", attempt+1, recorder.Code, http.StatusOK)
		}
	}
	if sender.calls != 1 {
		t.Fatalf("sender calls = %d, want 1", sender.calls)
	}
	if !logger.hasEvent("webhook_duplicate_message_skipped") || !logger.hasField("duplicate_messages", 1) {
		t.Fatalf("missing duplicate delivery evidence: %#v", logger.entries)
	}
}

func TestMultiHandlerPreservesAudienceIsolation(t *testing.T) {
	cases := []struct {
		name          string
		phoneNumberID string
		providerPhone string
		wantCalls     int
		wantSkip      string
	}{
		{name: "customer interaction", phoneNumberID: "111", providerPhone: "222", wantCalls: 1},
		{name: "provider inbound acknowledged", phoneNumberID: "222", providerPhone: "222", wantSkip: "provider_inbound_unsupported"},
		{name: "shared phone is ambiguous", phoneNumberID: "111", providerPhone: "111", wantSkip: "unknown_channel"},
		{name: "unknown phone", phoneNumberID: "333", providerPhone: "222", wantSkip: "unknown_channel"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logger := &captureLogger{}
			customerSender := &senderStub{}
			providerSender := &senderStub{}
			interaction := &interactionStub{result: identityclient.InteractionResult{Actions: []identityclient.Action{{Kind: "text", Text: "Customer reply"}}}}
			handler := NewMultiHandlerWithCredentials([]Credential{
				{VerifyToken: "customer-verify", AppSecret: "customer-secret"},
				{VerifyToken: "provider-verify", AppSecret: "provider-secret"},
			}, []Channel{
				{ID: "customer-whatsapp-main", Audience: "customer", PhoneNumberID: "111", Sender: customerSender, InteractionResolver: interaction},
				{ID: "provider-whatsapp-main", Audience: "provider", PhoneNumberID: tc.providerPhone, Sender: providerSender},
			}, logger)
			// Even a shared fallback resolver must not receive provider traffic.
			handler.SetInteractionResolver(interaction)
			body := []byte(fmt.Sprintf(`{"entry":[{"changes":[{"value":{"metadata":{"phone_number_id":%q},"messages":[{"id":"wamid.audience","from":"919999999999","type":"text","text":{"body":"hello"}}]}}]}]}`, tc.phoneNumberID))
			secret := "customer-secret"
			if tc.phoneNumberID == tc.providerPhone {
				secret = "provider-secret"
			}
			request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
			request.Header.Set("X-Hub-Signature-256", signature(secret, body))
			recorder := httptest.NewRecorder()
			handler.handleEvent(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
			if customerSender.calls != tc.wantCalls || providerSender.calls != 0 {
				t.Fatalf("customer/provider sends = %d/%d, want %d/0", customerSender.calls, providerSender.calls, tc.wantCalls)
			}
			if (interaction.input.EventID != "") != (tc.wantCalls > 0) {
				t.Fatalf("unexpected customer interaction: %#v", interaction.input)
			}
			if tc.wantSkip != "" && !logger.hasField("reason", tc.wantSkip) {
				t.Fatalf("missing skip reason %q: %#v", tc.wantSkip, logger.entries)
			}
		})
	}
}

func TestHandleEventDoesNotReplyToProviderStatusAcknowledgement(t *testing.T) {
	logger := &captureLogger{}
	sender := &senderStub{response: &meta.SendMessageResponse{}}
	handler := NewHandler("expected-token", "app-secret", sender, logger)
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"statuses":[{"id":"wamid.outbound","status":"delivered"}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()
	handler.handleEvent(recorder, request)
	if recorder.Code != http.StatusOK || sender.calls != 0 {
		t.Fatalf("status acknowledgement was replied to: status=%d calls=%d", recorder.Code, sender.calls)
	}
	if !logger.hasField("kind", "status_update") {
		t.Fatalf("status update was not classified: %#v", logger.entries)
	}
	if !logger.hasEvent("whatsapp_delivery_status") || !logger.hasField("message_id", "wamid.outbound") || !logger.hasField("status", "delivered") {
		t.Fatalf("delivery status was not logged: %#v", logger.entries)
	}
}

func TestHandleEventLogsFailedDeliveryStatusDetails(t *testing.T) {
	logger := &captureLogger{}
	handler := NewHandler("expected-token", "app-secret", &senderStub{}, logger)
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"statuses":[{"id":"wamid.failed","status":"failed","errors":[{"code":131026,"title":"Message undeliverable","message":"Recipient is not reachable"}]}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()
	handler.handleEvent(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !logger.hasEvent("whatsapp_delivery_status") || !logger.hasField("status", "failed") || !logger.hasField("provider_code", 131026) {
		t.Fatalf("failed delivery status details missing: %#v", logger.entries)
	}
}

func TestHandleEventLogsOtherPayload(t *testing.T) {
	logger := &captureLogger{}
	handler := NewHandler("expected-token", "app-secret", &senderStub{}, logger)
	body := []byte(`{"object":"whatsapp_business_account","entry":[]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()

	handler.handleEvent(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !logger.hasField("kind", "other") || !logger.hasField("text_messages", 0) || !logger.hasField("replies_skipped", 0) {
		t.Fatalf("missing other-event summary: %#v", logger.entries)
	}
}

func TestHandleEventLogsReplyFailure(t *testing.T) {
	logger := &captureLogger{}
	sender := &senderStub{err: &meta.DeliveryError{Kind: "provider_rejected", StatusCode: http.StatusUnauthorized}}
	handler := NewHandler("expected-token", "app-secret", sender, logger)
	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"from":"919999999999","type":"text","text":{"body":"hello"}}]}}]}]}`)
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	request.Header.Set("X-Hub-Signature-256", signature("app-secret", body))
	recorder := httptest.NewRecorder()

	handler.handleEvent(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if !logger.hasEvent("webhook_reply_failed") || !logger.hasField("error_kind", "provider_rejected") || !logger.hasField("http_status", http.StatusUnauthorized) || !logger.hasField("replies_failed", 1) {
		t.Fatalf("missing reply failure details: %#v", logger.entries)
	}
}

func signature(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
