package outreach

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/services/channel-integration/internal/identityclient"
	"appliance-code/services/channel-integration/internal/meta"
)

type resolverStub struct {
	result identityclient.OutreachResult
	err    error
}

func (s resolverStub) PrepareOnboarding(context.Context, string, bool) (identityclient.OutreachResult, error) {
	return s.result, s.err
}

type senderStub struct {
	calls        int
	phone        string
	templateName string
	language     string
	err          error
}

func (s *senderStub) SendOnboardingTemplate(_ context.Context, phone, templateName, language string) (*meta.SendMessageResponse, error) {
	s.calls++
	s.phone, s.templateName, s.language = phone, templateName, language
	return &meta.SendMessageResponse{}, s.err
}

type loggerStub struct{}

func (loggerStub) Infow(string, ...interface{})  {}
func (loggerStub) Warnw(string, ...interface{})  {}
func (loggerStub) Errorw(string, ...interface{}) {}

func TestHandleOnboardingSendsTemplateOnlyForEligibleOptedInUser(t *testing.T) {
	key := []byte("01234567890123456789012345678901")
	sender := &senderStub{}
	handler := NewHandler(key, "zonity_onboarding", "en_US", resolverStub{result: identityclient.OutreachResult{Eligible: true, UserState: "identified"}}, sender, loggerStub{})
	mux := http.NewServeMux()
	handler.Register(mux)

	request := httptest.NewRequest(http.MethodPost, "/internal/v1/channel/outreach/zonity-onboarding", strings.NewReader(`{"phone":"+919876543210","opt_in_confirmed":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Channel-Outreach-Key", base64.StdEncoding.EncodeToString(key))
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"status":"sent"`) {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
	if sender.calls != 1 || sender.phone != "+919876543210" || sender.templateName != "zonity_onboarding" || sender.language != "en_US" {
		t.Fatalf("template delivery = %+v", sender)
	}
}

func TestHandleOnboardingSkipsIneligibleUser(t *testing.T) {
	key := []byte("01234567890123456789012345678901")
	sender := &senderStub{}
	handler := NewHandler(key, "zonity_onboarding", "en_US", resolverStub{result: identityclient.OutreachResult{UserState: "member", Reason: "already_member"}}, sender, loggerStub{})
	mux := http.NewServeMux()
	handler.Register(mux)

	request := httptest.NewRequest(http.MethodPost, "/internal/v1/channel/outreach/zonity-onboarding", strings.NewReader(`{"phone":"+919876543210","opt_in_confirmed":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Channel-Outreach-Key", base64.StdEncoding.EncodeToString(key))
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"status":"skipped"`) || sender.calls != 0 {
		t.Fatalf("skip response = %d %s calls=%d", recorder.Code, recorder.Body.String(), sender.calls)
	}
}

func TestHandleOnboardingSelectsConfiguredChannel(t *testing.T) {
	key := []byte("01234567890123456789012345678901")
	mainSender := &senderStub{}
	supportSender := &senderStub{}
	handler := NewMultiHandler(key, "customer-whatsapp-main", []Channel{
		{ID: "customer-whatsapp-main", Resolver: resolverStub{result: identityclient.OutreachResult{Eligible: true}}, Sender: mainSender, TemplateName: "main_template", TemplateLanguage: "en_US"},
		{ID: "customer-whatsapp-support", Resolver: resolverStub{result: identityclient.OutreachResult{Eligible: true}}, Sender: supportSender, TemplateName: "support_template", TemplateLanguage: "en_US"},
	}, loggerStub{})
	mux := http.NewServeMux()
	handler.Register(mux)

	request := httptest.NewRequest(http.MethodPost, "/internal/v1/channel/outreach/zonity-onboarding", strings.NewReader(`{"channel_id":"customer-whatsapp-support","phone":"+919876543210","opt_in_confirmed":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Channel-Outreach-Key", base64.StdEncoding.EncodeToString(key))
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || mainSender.calls != 0 || supportSender.calls != 1 || supportSender.templateName != "support_template" {
		t.Fatalf("channel selection failed: status=%d main=%d support=%d template=%q", recorder.Code, mainSender.calls, supportSender.calls, supportSender.templateName)
	}
}

func TestHandleOperatorRequiresInternalAuth(t *testing.T) {
	key := []byte("01234567890123456789012345678901")
	sender := &senderStub{}
	handler := NewHandler(key, "zonity_onboarding", "en_US", resolverStub{result: identityclient.OutreachResult{Eligible: true}}, sender, loggerStub{})
	mux := http.NewServeMux()
	handler.Register(mux)

	request := httptest.NewRequest(http.MethodPost, "/internal/v1/channel/outreach/operator", strings.NewReader(`{"phone":"+919876543210","opt_in_confirmed":true}`))
	request.Header.Set("Content-Type", "application/json")
	unauthorized := httptest.NewRecorder()
	mux.ServeHTTP(unauthorized, request)
	if unauthorized.Code != http.StatusForbidden {
		t.Fatalf("without internal auth status = %d, want %d", unauthorized.Code, http.StatusForbidden)
	}

	request = httptest.NewRequest(http.MethodPost, "/internal/v1/channel/outreach/operator", strings.NewReader(`{"phone":"+919876543210","opt_in_confirmed":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Appliance-Internal-Auth", strings.Repeat("a", 32))
	authorized := httptest.NewRecorder()
	mux.ServeHTTP(authorized, request)
	if authorized.Code != http.StatusOK || sender.calls != 1 {
		t.Fatalf("with internal auth status = %d body=%s calls=%d", authorized.Code, authorized.Body.String(), sender.calls)
	}
}

func TestHandleOnboardingReportsDeliveryFailureWithoutClaimingSuccess(t *testing.T) {
	key := []byte("01234567890123456789012345678901")
	for _, test := range []struct {
		name string
		err  error
		want string
	}{
		{"provider rejection", &meta.DeliveryError{Kind: "provider_rejected", StatusCode: http.StatusBadRequest}, "outreach delivery failed"},
		{"uncertain transport", errors.New("connection interrupted"), "outreach delivery outcome is uncertain"},
	} {
		t.Run(test.name, func(t *testing.T) {
			sender := &senderStub{err: test.err}
			handler := NewHandler(key, "onboarding", "en_US", resolverStub{result: identityclient.OutreachResult{Eligible: true}}, sender, loggerStub{})
			mux := http.NewServeMux()
			handler.Register(mux)
			request := httptest.NewRequest(http.MethodPost, "/internal/v1/channel/outreach/zonity-onboarding", strings.NewReader(`{"phone":"+919876543210","opt_in_confirmed":true}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Channel-Outreach-Key", base64.StdEncoding.EncodeToString(key))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), test.want) || sender.calls != 1 {
				t.Fatalf("delivery failure: status=%d body=%s calls=%d", response.Code, response.Body.String(), sender.calls)
			}
		})
	}
}
