package identity

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/servicehealth/zonappgrant"
)

type proxyStore struct{}

func (proxyStore) CreateDiscoveryLink(context.Context, [32]byte, Principal, time.Time) error {
	return nil
}

func (proxyStore) LookupDiscoveryPrincipal(context.Context, [32]byte, time.Time) (Principal, error) {
	return Principal{}, nil
}

func (proxyStore) ListActiveMemberships(context.Context, string, string) ([]ActiveMembership, error) {
	return nil, nil
}

func (proxyStore) EnsureZoneReference(context.Context, string, string, string) error { return nil }

func (proxyStore) CreateZoneJoinRequest(context.Context, string, string, string, MembershipType, float64, float64, time.Time) (JoinRequest, error) {
	return JoinRequest{}, nil
}

func (proxyStore) CreateZoneCreationRequest(context.Context, string, string, string, time.Time) (ZoneCreationRequest, error) {
	return ZoneCreationRequest{}, nil
}

func (proxyStore) ResolveChannelSession(context.Context, ChannelSessionRequest, [32]byte, string, time.Time, time.Time) (Principal, error) {
	return Principal{}, nil
}

func TestAuthRoutesProxyToConfiguredService(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/app/v1/auth/otp/verify" || r.Header.Get("Origin") != "https://app.example" {
			t.Fatalf("unexpected forwarded request: %s %s", r.Method, r.URL.String())
		}
		w.Header().Add("Set-Cookie", "__Host-app_session=test; Path=/; Secure; HttpOnly")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()
	service := NewOnboardingService(proxyStore{}, "https://app.example", nil)
	h := HTTPHandler{Service: service, AuthServiceURL: upstream.URL, AuthClient: upstream.Client()}
	r := httptest.NewRequest(http.MethodPost, "/api/app/v1/auth/otp/verify?x=1", strings.NewReader(`{"challenge_id":"id","code":"123456"}`))
	r.Header.Set("Origin", "https://app.example")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Body.String() != `{"ok":true}` || len(w.Result().Cookies()) != 1 {
		t.Fatalf("proxy response: %d %s cookies=%d", w.Code, w.Body.String(), len(w.Result().Cookies()))
	}
}

func TestAuthRoutesFailClosedWithoutEndpoint(t *testing.T) {
	h := HTTPHandler{}
	r := httptest.NewRequest(http.MethodPost, "/api/app/v1/auth/otp/challenges", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", w.Code)
	}
}

func TestAuthCapabilitiesProxyToConfiguredService(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/app/v1/auth/capabilities" || r.Method != http.MethodGet {
			t.Errorf("unexpected upstream request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"authentication":{"methods":["otp"]}}`)
	}))
	defer upstream.Close()
	h := HTTPHandler{AuthServiceURL: upstream.URL, AuthClient: upstream.Client()}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/app/v1/auth/capabilities", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"methods"`) {
		t.Fatalf("unexpected proxied response: %d %s", w.Code, w.Body.String())
	}
}

func TestProviderForwardAuthRequiresProviderSessionAndEmitsTrustedHeaders(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "__Host-provider_session=provider-token" {
			t.Fatalf("provider cookie was not forwarded: %q", r.Header.Get("Cookie"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"application_user_id":"0123456789abcdef0123456789abcdef","operator_account_id":"default-operator-account","audience":"provider","auth_method":"mobile_otp"}`)
	}))
	defer upstream.Close()
	h := HTTPHandler{AuthServiceURL: upstream.URL, AuthClient: upstream.Client()}
	r := httptest.NewRequest(http.MethodGet, "/internal/v1/provider-auth/check", nil)
	r.AddCookie(&http.Cookie{Name: ProviderSessionCookieName, Value: "provider-token"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("X-Appliance-Auth-Audience"); got != "provider" {
		t.Fatalf("audience header = %q", got)
	}
	if got := w.Header().Get("X-Appliance-Operator-User-ID"); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("user header = %q", got)
	}
}

func TestProviderForwardAuthRejectsCustomerSession(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"application_user_id":"0123456789abcdef0123456789abcdef","audience":"customer","auth_method":"mobile_otp"}`)
	}))
	defer upstream.Close()
	h := HTTPHandler{AuthServiceURL: upstream.URL, AuthClient: upstream.Client()}
	r := httptest.NewRequest(http.MethodGet, "/internal/v1/provider-auth/check", nil)
	r.AddCookie(&http.Cookie{Name: ProviderSessionCookieName, Value: "provider-token"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestProviderProfileCreationRequiresProviderOrigin(t *testing.T) {
	const origin = "https://provider.example.test"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"application_user_id":"0123456789abcdef0123456789abcdef","operator_account_id":"default-operator-account","audience":"provider","channel_id":"provider-web","auth_method":"mobile_otp"}`)
	}))
	defer upstream.Close()
	handler := HTTPHandler{AuthServiceURL: upstream.URL, AuthClient: upstream.Client(), ProviderAllowedOrigin: origin}
	for _, test := range []struct {
		method string
		origin string
		status int
	}{
		{http.MethodPost, origin, http.StatusOK},
		{http.MethodPost, "", http.StatusForbidden},
		{http.MethodPost, "https://other.example.test", http.StatusForbidden},
		{http.MethodGet, "", http.StatusOK},
	} {
		request := httptest.NewRequest(http.MethodGet, "/internal/v1/provider-auth/check", nil)
		request.AddCookie(&http.Cookie{Name: ProviderSessionCookieName, Value: "provider-token"})
		request.Header.Set("X-Forwarded-Method", test.method)
		request.Header.Set("X-Forwarded-Uri", "/api/provider/v1/provider/providers")
		request.Header.Set("Origin", test.origin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Errorf("%s with origin %q: got %d, want %d", test.method, test.origin, response.Code, test.status)
		}
	}
}

func TestProviderForwardAuthScopesAppGrant(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"application_user_id":"0123456789abcdef0123456789abcdef","operator_account_id":"default-operator-account","audience":"provider","auth_method":"mobile_otp","channel_id":"provider-web"}`)
	}))
	defer upstream.Close()
	key := []byte(strings.Repeat("k", 32))
	handler := HTTPHandler{AuthServiceURL: upstream.URL, AuthClient: upstream.Client(),
		InternalKey: key, ProviderAllowedOrigin: "https://provider.example",
		ProviderApps: zonappgrant.Bindings{"bills": {Installed: true}}}
	for _, tc := range []struct {
		path, origin string
		method       string
		status       int
		wantGrant    bool
	}{
		{"/api/provider/v1/applications/bills/bills?provider_id=provider-a", "https://provider.example", http.MethodPost, 200, true},
		{"/api/provider/v1/applications/bills/bills?provider_id=provider-a", "https://other.example", http.MethodPost, 403, false},
		{"/api/provider/v1/applications/other-app/bills?provider_id=provider-a", "https://provider.example", http.MethodPost, 200, false},
		{"/api/provider/v1/applications/bills/bills?provider_id=provider-a&provider_id=provider-b", "https://provider.example", http.MethodPost, 200, false},
		{"/api/provider/v1/offering/water-khata", "https://provider.example", http.MethodPost, 200, false},
		{"/api/provider/v1/offering/water-khata", "https://other.example", http.MethodPost, 403, false},
		{"/api/provider/v1/offering/water-khata", "https://provider.example", http.MethodPatch, 200, false},
		{"/api/provider/v1/offering/water-khata", "https://other.example", http.MethodPatch, 403, false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/internal/v1/provider-auth/check", nil)
		r.AddCookie(&http.Cookie{Name: ProviderSessionCookieName, Value: "provider-token"})
		r.Header.Set("X-Forwarded-Method", tc.method)
		r.Header.Set("X-Forwarded-Uri", tc.path)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		grant, ok := zonappgrant.VerifyProvider(key, w.Header().Get(zonappgrant.Header), time.Now())
		if w.Code != tc.status || ok != tc.wantGrant {
			t.Fatalf("%s status=%d grant=%v", tc.path, w.Code, ok)
		}
		if ok && (grant.App != "bills" || grant.Provider != "provider-a" || grant.Account != "default-operator-account" || grant.Method != tc.method) {
			t.Fatal("grant did not carry the authenticated request scope")
		}
	}
}
