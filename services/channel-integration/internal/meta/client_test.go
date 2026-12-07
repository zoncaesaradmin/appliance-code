package meta

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSendOTPTemplateUsesAuthenticationTemplatePayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v21.0/123/messages" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Fatalf("authorization = %q", got)
		}
		var payload SendTemplateRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Type != "template" || payload.RecipientType != "individual" || payload.Template.Name != "login_code" || payload.Template.Language.Code != "en_US" {
			t.Fatalf("unexpected template: %#v", payload)
		}
		if len(payload.Template.Components) != 2 {
			t.Fatalf("unexpected code parameter: %#v", payload.Template.Components)
		}
		body := payload.Template.Components[0]
		if body.Type != "body" || len(body.Parameters) != 1 || body.Parameters[0].Text != "123456" {
			t.Fatalf("unexpected body parameter: %#v", body)
		}
		button := payload.Template.Components[1]
		if button.Type != "button" || button.SubType != "url" || button.Index != "0" || len(button.Parameters) != 1 || button.Parameters[0].Text != "123456" {
			t.Fatalf("unexpected copy-code button: %#v", button)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messaging_product":"whatsapp","messages":[{"id":"wamid.test","message_status":"accepted"}]}`))
	}))
	defer server.Close()

	client := NewClient("secret", "123", "v21.0")
	client.baseURL = server.URL
	response, err := client.SendOTPTemplate(context.Background(), "+919876543210", "login_code", "en_US", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if response == nil || len(response.Messages) != 1 || response.Messages[0].ID != "wamid.test" || response.Messages[0].MessageStatus != "accepted" {
		t.Fatalf("unexpected response: %#v", response)
	}
}

func TestSendOnboardingTemplateUsesQuickReplyPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload SendTemplateRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Template.Name != "zonity_onboarding" || payload.Template.Language.Code != "en_US" || len(payload.Template.Components) != 1 {
			t.Fatalf("unexpected onboarding template: %#v", payload.Template)
		}
		button := payload.Template.Components[0]
		if button.Type != "button" || button.SubType != "quick_reply" || button.Index != "0" || len(button.Parameters) != 1 || button.Parameters[0].Type != "payload" || button.Parameters[0].Payload != "start_location_onboarding" {
			t.Fatalf("unexpected onboarding button: %#v", button)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.onboarding"}]}`))
	}))
	defer server.Close()

	client := NewClient("secret", "123", "v21.0")
	client.baseURL = server.URL
	if _, err := client.SendOnboardingTemplate(context.Background(), "+919876543210", "zonity_onboarding", "en_US"); err != nil {
		t.Fatal(err)
	}
}

func TestSendLocationRequestUsesNativeLocationRequestPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload SendInteractiveRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Type != "interactive" || payload.Interactive.Type != "location_request_message" || payload.Interactive.Body.Type != "text" || payload.Interactive.Body.Text != "Tap Send location." {
			t.Fatalf("unexpected location request: %#v", payload)
		}
		if payload.Interactive.Action.Name != "send_location" {
			t.Fatalf("unexpected location action: %#v", payload.Interactive.Action)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.location"}]}`))
	}))
	defer server.Close()

	client := NewClient("secret", "123", "v21.0")
	client.baseURL = server.URL
	if _, err := client.SendLocationRequest(context.Background(), "+919876543210", "Tap Send location."); err != nil {
		t.Fatal(err)
	}
}

func TestSendOTPTemplatePreservesProviderRejectionDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":132018,"type":"OAuthException","message":"Invalid parameter: template button parameter is missing"}}`))
	}))
	defer server.Close()

	client := NewClient("secret", "123", "v21.0")
	client.baseURL = server.URL
	_, err := client.SendOTPTemplate(context.Background(), "+919876543210", "login_code", "en_US", "123456")
	var deliveryErr *DeliveryError
	if !errors.As(err, &deliveryErr) {
		t.Fatalf("error = %v, want DeliveryError", err)
	}
	if deliveryErr.Kind != "provider_rejected" || deliveryErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("unexpected delivery error: %#v", deliveryErr)
	}
	if deliveryErr.ProviderCode != 132018 || deliveryErr.ProviderType != "OAuthException" || deliveryErr.ProviderMessage != "Invalid parameter: template button parameter is missing" {
		t.Fatalf("provider details = %#v", deliveryErr)
	}
}

func TestSendOTPTemplateRejectsEmptyProviderSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[]}`))
	}))
	defer server.Close()

	client := NewClient("secret", "123", "v21.0")
	client.baseURL = server.URL
	_, err := client.SendOTPTemplate(context.Background(), "+919876543210", "login_code", "en_US", "123456")
	var deliveryErr *DeliveryError
	if !errors.As(err, &deliveryErr) || deliveryErr.Kind != "response_missing_message" {
		t.Fatalf("error = %v, want response_missing_message", err)
	}
}

func TestSendOTPTemplateRejectsMalformedCode(t *testing.T) {
	client := NewClient("secret", "123", "v21.0")
	if _, err := client.SendOTPTemplate(context.Background(), "919876543210", "login_code", "en_US", "12345"); err == nil {
		t.Fatal("expected malformed code error")
	}
	if _, err := client.SendOTPTemplate(context.Background(), "919876543210", "login_code", "en_US", "12a456"); err == nil {
		t.Fatal("expected non-numeric code error")
	}
}

func TestSendTextNormalizesE164Recipient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload SendTextRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.To != "919876543210" {
			t.Fatalf("recipient = %q, want digits-only E.164", payload.To)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.text"}]}`))
	}))
	defer server.Close()

	client := NewClient("secret", "123", "v21.0")
	client.baseURL = server.URL
	if _, err := client.SendText(context.Background(), "+919876543210", "hello"); err != nil {
		t.Fatal(err)
	}
}

func TestSendListIncludesRequiredSelectionButton(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload SendInteractiveRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Type != "interactive" || payload.Interactive.Type != "list" || payload.Interactive.Action.Button != "Choose a zonity" {
			t.Fatalf("unexpected list action: %#v", payload.Interactive.Action)
		}
		if len(payload.Interactive.Action.Sections) != 1 || len(payload.Interactive.Action.Sections[0].Rows) != 1 {
			t.Fatalf("unexpected list rows: %#v", payload.Interactive.Action.Sections)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.list"}]}`))
	}))
	defer server.Close()

	client := NewClient("secret", "123", "v21.0")
	client.baseURL = server.URL
	if _, err := client.SendList(context.Background(), "+919876543210", "Choose a zonity.", []InteractiveRow{{ID: "zone-1", Title: "Local zonity"}}); err != nil {
		t.Fatal(err)
	}
}
