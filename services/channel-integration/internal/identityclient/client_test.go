package identityclient

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveUsesGenericContractAndDoesNotExposeProviderData(t *testing.T) {
	key := []byte(strings.Repeat("i", 32))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/application-principal/resolve" || r.Header.Get("X-Application-Identity-Key") != base64.StdEncoding.EncodeToString(key) {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"principal":{"application_user_id":"user-1","operator_account_id":"default-operator-account","channel_id":"customer-whatsapp","audience":"customer","auth_method":"channel_proof","permissions":[]}}`))
	}))
	defer server.Close()
	client, err := New(server.URL, base64.StdEncoding.EncodeToString(key), "default-operator-account", "customer-whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	principal, err := client.Resolve(context.Background(), "919999999999", "+919999999999")
	if err != nil || principal.ApplicationUserID != "user-1" || principal.ChannelID != "customer-whatsapp" {
		t.Fatalf("principal = %+v, error = %v", principal, err)
	}
}

func TestNewRejectsWeakKey(t *testing.T) {
	if _, err := New("http://identity", base64.StdEncoding.EncodeToString([]byte("short")), "default-operator-account", "customer-whatsapp"); err == nil {
		t.Fatal("weak key accepted")
	}
}

func TestPrepareOnboardingUsesTrustedIdentityContract(t *testing.T) {
	key := []byte(strings.Repeat("i", 32))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/channel/outreach/onboarding" || r.Header.Get("X-Application-Identity-Key") != base64.StdEncoding.EncodeToString(key) {
			t.Fatalf("unexpected outreach request: %s %s", r.Method, r.URL.String())
		}
		var request struct {
			OperatorAccountID string `json:"operator_account_id"`
			ChannelID         string `json:"channel_id"`
			Phone             string `json:"phone"`
			OptInConfirmed    bool   `json:"opt_in_confirmed"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request.Phone != "+919999999999" || !request.OptInConfirmed || request.ChannelID != "customer-whatsapp" {
			t.Fatalf("unexpected outreach body: %+v", request)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"eligible":true,"user_state":"identified"}`))
	}))
	defer server.Close()
	client, err := New(server.URL, base64.StdEncoding.EncodeToString(key), "default-operator-account", "customer-whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.PrepareOnboarding(context.Background(), "+919999999999", true)
	if err != nil || !result.Eligible || result.UserState != "identified" {
		t.Fatalf("outreach result = %+v, error = %v", result, err)
	}
}

func TestEnsureChannelRegistersConfiguredWhatsAppChannel(t *testing.T) {
	key := []byte(strings.Repeat("i", 32))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/channel/registrations" || r.Header.Get("X-Application-Identity-Key") != base64.StdEncoding.EncodeToString(key) {
			t.Fatalf("unexpected registration request: %s %s", r.Method, r.URL.String())
		}
		var request struct {
			OperatorAccountID string `json:"operator_account_id"`
			ChannelID         string `json:"channel_id"`
			Audience          string `json:"audience"`
			AutoRegister      bool   `json:"auto_register"`
			Enabled           bool   `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request.OperatorAccountID != "default-operator-account" || request.ChannelID != "customer-whatsapp-support" || request.Audience != CustomerAudience || !request.AutoRegister || !request.Enabled {
			t.Fatalf("unexpected registration body: %+v", request)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client, err := New(server.URL, base64.StdEncoding.EncodeToString(key), "default-operator-account", "customer-whatsapp-support")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.EnsureChannel(context.Background(), CustomerAudience, true, true); err != nil {
		t.Fatal(err)
	}
}
