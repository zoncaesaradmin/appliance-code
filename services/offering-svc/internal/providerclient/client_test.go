package providerclient

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/foundation"
)

func TestClientConfiguration(t *testing.T) {
	for _, origin := range []string{"", "ftp://example.test", "http://user:pass@example.test", "http://example.test/path", "http://example.test?x=1", "http://example.test#fragment"} {
		t.Run(origin, func(t *testing.T) {
			if _, err := New(origin, strings.Repeat("s", 32)); err == nil {
				t.Fatal("invalid origin accepted")
			}
		})
	}
	for _, token := range []string{"short", strings.Repeat("s", 32) + "\n"} {
		if _, err := New("http://example.test", token); err == nil {
			t.Fatal("invalid token accepted")
		}
	}
}

func TestResolveTransportAndCorrelation(t *testing.T) {
	token := strings.Repeat("s", 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.EscapedPath() != "/internal/v1/providers/provider%2Fone" || r.URL.Query().Get("actor_id") != "actor?one" {
			t.Errorf("wrong request: %s %s", r.Method, r.URL)
		}
		if r.Header.Get("X-Appliance-Internal-Auth") != token || r.Header.Get("X-Request-ID") != "correlation-123" {
			t.Error("internal credential/correlation missing")
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("browser credentials forwarded")
		}
		io.WriteString(w, `{"provider_id":"provider/one","operator_account_id":"account","name":"Human provider","role":"provider-admin","active":true}`)
	}))
	defer server.Close()
	c, err := New(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	if c.http.Timeout != 5*time.Second {
		t.Fatal("unbounded provider timeout")
	}
	h, err := servicehealth.ObserveRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, err := c.Resolve(r.Context(), "actor?one", "provider/one")
		if err != nil {
			t.Error(err)
		}
		if a.Name != "Human provider" || !a.Active {
			t.Errorf("wrong response: %+v", a)
		}
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/test", nil)
	r.Header.Set("X-Request-ID", "correlation-123")
	r.Header.Set("Authorization", "Bearer browser-secret")
	h.ServeHTTP(httptest.NewRecorder(), r)
}

func TestResolveStatusAndResponseValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"forbidden", 403, "", foundation.ErrForbidden}, {"not found", 404, "", foundation.ErrNotFound}, {"dependency unavailable", 503, "", foundation.ErrUnavailable},
		{"bad JSON", 200, "{", foundation.ErrUnavailable}, {"wrong provider", 200, `{"provider_id":"other","operator_account_id":"account","name":"Name"}`, foundation.ErrUnavailable},
		{"missing scope", 200, `{"provider_id":"provider","name":"Name"}`, foundation.ErrUnavailable}, {"missing name", 200, `{"provider_id":"provider","operator_account_id":"account"}`, foundation.ErrUnavailable},
		{"unknown staff role", 200, `{"provider_id":"provider","operator_account_id":"account","name":"Name","role":"manager"}`, foundation.ErrUnavailable},
		{"oversized response", 200, `{"name":"` + strings.Repeat("x", 17<<10) + `"}`, foundation.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); io.WriteString(w, tc.body) }))
			defer s.Close()
			c, _ := New(s.URL, strings.Repeat("s", 32))
			if _, err := c.Resolve(t.Context(), "actor", "provider"); !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
		})
	}
}

func TestResolveDoesNotFollowRedirectsAndCancels(t *testing.T) {
	called := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer target.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer s.Close()
	c, _ := New(s.URL, strings.Repeat("s", 32))
	if _, err := c.Resolve(t.Context(), "", "provider"); !errors.Is(err, foundation.ErrUnavailable) || called {
		t.Fatalf("redirect followed: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Resolve(ctx, "", "provider"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestResolveCanonicalReadRoles(t *testing.T) {
	for _, role := range []string{"provider-admin", "provider-operator", "provider-viewer", "provider-staff", "manager", ""} {
		t.Run(role, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `{"provider_id":"provider","operator_account_id":"account","name":"Name","role":"`+role+`","active":true}`)
			}))
			defer s.Close()
			c, _ := New(s.URL, strings.Repeat("s", 32))
			_, err := c.Resolve(t.Context(), "actor", "provider")
			valid := role == "provider-admin" || role == "provider-operator" || role == "provider-viewer"
			if valid && err != nil {
				t.Fatal(err)
			}
			if !valid && !errors.Is(err, foundation.ErrUnavailable) {
				t.Fatalf("invalid role accepted: %v", err)
			}
		})
	}
}

func TestStatisticsTransportAndFailureValidation(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
		valid  bool
	}{
		{"zero", 200, `{"operator_account_id":"operator-a","provider_count":0}`, true},
		{"positive", 200, `{"operator_account_id":"operator-a","provider_count":257}`, true},
		{"wrong account", 200, `{"operator_account_id":"operator-b","provider_count":257}`, false},
		{"absent count", 200, `{"operator_account_id":"operator-a"}`, false},
		{"null count", 200, `{"operator_account_id":"operator-a","provider_count":null}`, false},
		{"negative", 200, `{"operator_account_id":"operator-a","provider_count":-1}`, false},
		{"noninteger", 200, `{"operator_account_id":"operator-a","provider_count":1.5}`, false},
		{"invalid JSON", 200, `{`, false},
		{"oversized", 200, strings.Repeat(" ", 1025), false},
		{"forbidden", 403, ``, false},
		{"unavailable", 503, ``, false},
		{"redirect", 302, ``, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "GET" || r.URL.Path != "/internal/v1/provider-statistics" || r.URL.Query().Get("operator_account_id") != "operator-a" {
					t.Error("wrong statistics request", r.URL)
				}
				if r.Header.Get("X-Appliance-Internal-Auth") != strings.Repeat("s", 32) || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("incorrect internal credentials")
				}
				if tt.status == 302 {
					w.Header().Set("Location", "/must-not-follow")
				}
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()
			client, err := New(server.URL, strings.Repeat("s", 32))
			if err != nil {
				t.Fatal(err)
			}
			result, err := client.Statistics(t.Context(), "operator-a")
			if (err == nil) != tt.valid {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if !tt.valid && !errors.Is(err, foundation.ErrUnavailable) {
				t.Fatal(err)
			}
			if tt.valid && result.OperatorAccountID != "operator-a" {
				t.Fatal(result)
			}
			if calls != 1 {
				t.Fatalf("statistics followed redirect/retried: %d", calls)
			}
			if _, err = client.Statistics(t.Context(), ""); !errors.Is(err, foundation.ErrForbidden) || calls != 1 {
				t.Fatal("empty scope reached owner")
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err = client.Statistics(ctx, "operator-a"); !errors.Is(err, foundation.ErrUnavailable) {
				t.Fatal("cancelled statistics accepted", err)
			}
		})
	}
}

func TestStatisticsPropagatesRequestCorrelation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Request-ID") != "statistics-correlation" {
			t.Error("statistics lost request correlation")
		}
		_, _ = io.WriteString(w, `{"operator_account_id":"operator-a","provider_count":0}`)
	}))
	defer server.Close()
	client, err := New(server.URL, strings.Repeat("s", 32))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := servicehealth.ObserveRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := client.Statistics(r.Context(), "operator-a"); err != nil {
			t.Fatal(err)
		}
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/statistics", nil)
	r.Header.Set("X-Request-ID", "statistics-correlation")
	handler.ServeHTTP(httptest.NewRecorder(), r)
}
