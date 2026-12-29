package sdk

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceHeaderAssets(t *testing.T) {
	mux := http.NewServeMux()
	const prefix = "/provider/mini-apps/example/"
	mux.HandleFunc("GET "+prefix, func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) })
	RegisterWorkspaceHeader(mux, prefix)
	for _, asset := range []struct{ name, contentType, marker string }{
		{"header.css", "text/css", ".zon-workspace-header"},
		{"number-field.js", "text/javascript", "appendNumberField"},
		{"header.js", "text/javascript", "export function mountWorkspaceHeader"},
		{"header.js", "text/javascript", "export function createWorkspaceTile"},
		{"header.css", "text/css", ".zon-workspace-tile:focus-visible"},
		{"dashboard.svg", "image/svg+xml", "<svg"},
		{"back.svg", "image/svg+xml", "<svg"},
		{"logo-circle.png", "image/png", "\x89PNG\r\n\x1a\n"},
		{"provider-logo-square.png", "image/png", "\x89PNG\r\n\x1a\n"},
	} {
		t.Run(asset.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+"workspace-header/"+asset.name, nil))
			if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), asset.contentType) || !strings.Contains(w.Body.String(), asset.marker) {
				t.Fatalf("unexpected asset response: %d, %s", w.Code, w.Header().Get("Content-Type"))
			}
		})
	}
}

func TestPrincipalFromRequest(t *testing.T) {
	tests := []struct {
		name     string
		audience Audience
		change   func(http.Header)
		allowed  bool
	}{
		{name: "customer", audience: Customer, allowed: true},
		{name: "provider", audience: Provider, allowed: true},
		{name: "unknown audience", audience: "unknown"},
		{name: "operator with scoped grant", audience: Operator, allowed: true, change: func(h http.Header) {
			h.Set("X-Appliance-Auth-Domain", "local")
			h.Set("X-Appliance-Auth-Method", "session")
			h.Set("X-Zonapp-Provider-Grant", "signed-grant")
		}},
		{name: "operator without scoped grant", audience: Operator, change: func(h http.Header) {
			h.Set("X-Appliance-Auth-Domain", "local")
			h.Set("X-Appliance-Auth-Method", "session")
		}},
		{name: "missing account", audience: Customer, change: func(h http.Header) {
			h.Del("X-Appliance-Operator-Account-ID")
		}},
		{name: "another audience", audience: Customer, change: func(h http.Header) {
			h.Set("X-Appliance-Auth-Audience", string(Provider))
		}},
		{name: "wrong domain", audience: Customer, change: func(h http.Header) {
			h.Set("X-Appliance-Auth-Domain", "appliance")
		}},
		{name: "wrong method", audience: Customer, change: func(h http.Header) {
			h.Set("X-Appliance-Auth-Method", "password")
		}},
		{name: "duplicate user", audience: Customer, change: func(h http.Header) {
			h.Add("X-Appliance-Operator-User-ID", "other-user")
		}},
		{name: "multiple account values", audience: Customer, change: func(h http.Header) {
			h.Set("X-Appliance-Operator-Account-ID", "account,other-account")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Header.Set("X-Appliance-Auth-Audience", string(tt.audience))
			r.Header.Set("X-Appliance-Auth-Domain", "application")
			r.Header.Set("X-Appliance-Auth-Method", "mobile_otp")
			r.Header.Set("X-Appliance-Operator-Account-ID", "account")
			r.Header.Set("X-Appliance-Operator-User-ID", "user")
			if tt.change != nil {
				tt.change(r.Header)
			}
			principal, allowed := PrincipalFromRequest(r, tt.audience)
			if allowed != tt.allowed {
				t.Fatalf("allowed = %t, want %t", allowed, tt.allowed)
			}
			want := Principal{}
			if tt.allowed {
				want = Principal{AccountID: "account", UserID: "user"}
			}
			if principal != want {
				t.Errorf("principal = %+v, want %+v", principal, want)
			}
		})
	}
}

func TestRegisterHealthSeparatesReadinessFromLiveness(t *testing.T) {
	mux := http.NewServeMux()
	RegisterHealth(mux, func(context.Context) error { return errors.New("storage check details") })
	for path, want := range map[string]int{"/health/live": http.StatusOK, "/health/ready": http.StatusServiceUnavailable} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != want || strings.Contains(recorder.Body.String(), "storage check details") {
			t.Errorf("%s returned %d %q", path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestOpenLoggerWritesToAppLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "application.log")
	logger, closeLog, err := OpenLogger(path)
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("app_started", "address", ":8080")
	if err := closeLog(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"msg":"app_started"`) {
		t.Errorf("missing structured log entry in %q", data)
	}
}
