package identityclient

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/servicehealth"
)

func TestCustomerAccessWireAndErrors(t *testing.T) {
	t.Parallel()
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	for _, tt := range []struct {
		name string
		code int
		body string
		want error
	}{
		{"allowed", 204, "", nil}, {"invalid", 400, "private error", ErrInvalid}, {"denied", 403, "private error", ErrForbidden},
		{"unauthenticated service", 401, "", ErrUnavailable}, {"unavailable", 503, "secret detail", ErrUnavailable},
		{"unexpected success", 200, "{}", ErrUnavailable}, {"oversize error", 403, strings.Repeat("x", 4097), ErrUnavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/internal/v1/customer-access/check" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Application-Identity-Key") != key {
					t.Error("wrong private request")
				}
				if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
					t.Error("browser credentials forwarded")
				}
				if r.Header.Get("X-Request-ID") != "customer-request-1" {
					t.Error("missing correlation")
				}
				var input map[string]string
				if json.NewDecoder(r.Body).Decode(&input) != nil || len(input) != 3 || input["user_id"] != "customer-1" || input["operator_account_id"] != "operator-1" || input["geo_zone_id"] != "zone-1" {
					t.Error("wrong admission body")
				}
				w.WriteHeader(tt.code)
				io.WriteString(w, tt.body)
			}))
			defer server.Close()
			client, err := New(server.URL, key)
			if err != nil {
				t.Fatal(err)
			}
			// Establish the same validated correlation context as service startup.
			observed, err := servicehealth.ObserveRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got := client.Check(r.Context(), "customer-1", "operator-1", "zone-1")
				if !errors.Is(got, tt.want) {
					t.Errorf("error=%v want=%v", got, tt.want)
				}
			}), slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", "/api/offering/v1/orders", nil)
			r.Header.Set("X-Request-ID", "customer-request-1")
			r.Header.Set("Cookie", "do-not-forward")
			r.Header.Set("Authorization", "Bearer do-not-forward")
			observed.ServeHTTP(httptest.NewRecorder(), r)
		})
	}
}

func TestCustomerAccessRejectsRedirectsAndInvalidConfiguration(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	for _, tt := range []struct{ name, origin, key string }{
		{"empty", "", ""}, {"bad key", "http://identity.test", "bad"}, {"short key", "http://identity.test", base64.StdEncoding.EncodeToString([]byte("short"))},
		{"credentials", "http://user:pass@identity.test", key}, {"path", "http://identity.test/path", key}, {"query", "http://identity.test?q=x", key},
		{"fragment", "http://identity.test#x", key}, {"scheme", "file://identity.test", key},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.origin, tt.key); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
	reached := false
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true; w.WriteHeader(204) }))
	defer destination.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, destination.URL, 307) }))
	defer redirect.Close()
	client, err := New(redirect.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Check(t.Context(), "customer-1", "operator-1", "zone-1"); !errors.Is(err, ErrUnavailable) || reached {
		t.Fatal("followed redirect or accepted failure", err)
	}
	if err := (Unavailable{}).Check(t.Context(), "customer-1", "operator-1", "zone-1"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCustomerAccessBoundsDeadlineAndCancellation(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	client, err := New("http://identity.test", key)
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		deadline, ok := r.Context().Deadline()
		if !ok || time.Until(deadline) > 5*time.Second {
			t.Error("unbounded request")
		}
		return nil, context.DeadlineExceeded
	})
	if err := client.Check(t.Context(), "customer-1", "operator-1", "zone-1"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := client.Check(ctx, "customer-1", "operator-1", "zone-1"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if err := client.Check(t.Context(), "", "operator-1", "zone-1"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
