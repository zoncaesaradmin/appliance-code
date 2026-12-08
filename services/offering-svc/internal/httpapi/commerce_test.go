package httpapi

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

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/identityclient"
)

type admissionOrders struct {
	routesStore
	zone, user string
}

func (s *admissionOrders) CreateOrder(_ context.Context, user string, in commerce.CreateInput) (commerce.Order, error) {
	s.called = true
	s.zone = in.GeoZoneID
	s.user = user
	return commerce.Order{}, nil
}
func (s *admissionOrders) ListOfferings(_ context.Context, zone string, _ int) ([]commerce.Offering, error) {
	s.called = true
	s.zone = zone
	return []commerce.Offering{}, nil
}

func TestCustomerAdmissionFromActualDecodedRequest(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, method, path, body string
		response, want           int
		calls, store             bool
	}{
		{"order body chooses zone", "POST", "/api/offering/v1/orders?geo_zone_id=spoofed", `{"geo_zone_id":"zone-1","lines":[]}`, 204, 201, true, true},
		{"discovery query chooses zone", "GET", "/api/offering/v1/offerings?geo_zone_id=zone-1", "", 204, 200, true, true},
		{"order denied", "POST", "/api/offering/v1/orders", `{"geo_zone_id":"zone-1","lines":[]}`, 403, 403, true, false},
		{"discovery unavailable", "GET", "/api/offering/v1/offerings?geo_zone_id=zone-1", "", 503, 503, true, false},
		{"invalid policy input", "POST", "/api/offering/v1/orders", `{"geo_zone_id":"zone-1","lines":[]}`, 400, 400, true, false},
		{"malformed order", "POST", "/api/offering/v1/orders", `{`, 204, 400, false, false},
		{"oversize order", "POST", "/api/offering/v1/orders", strings.Repeat(" ", 32769), 204, 400, false, false},
		{"missing zone", "POST", "/api/offering/v1/orders", `{"lines":[]}`, 204, 400, false, false},
		{"duplicate discovery zones", "GET", "/api/offering/v1/offerings?geo_zone_id=zone-1&geo_zone_id=zone-2", "", 204, 400, false, false},
		{"history ignores current membership", "GET", "/api/offering/v1/orders/order-1", "", 403, 200, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
			identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var body map[string]string
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["geo_zone_id"] != "zone-1" || body["user_id"] != "customer-1" || body["operator_account_id"] != "operator-1" {
					t.Error("did not admit decoded zone + trusted actor/account", body)
				}
				if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Application-Identity-Key") != key || r.Header.Get("X-Request-ID") != "order-request-1" {
					t.Error("wrong credentials/correlation")
				}
				w.WriteHeader(tt.response)
			}))
			defer identity.Close()
			access, err := identityclient.New(identity.URL, key)
			if err != nil {
				t.Fatal(err)
			}
			store := &admissionOrders{}
			h, err := New(Handler{CustomerAccess: access, Catalog: &store.routesStore, Listings: store, Orders: store, Participation: &store.routesStore, ChannelID: "offering-web"})
			if err != nil {
				t.Fatal(err)
			}
			h, err = servicehealth.ObserveRequests(h, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Appliance-Operator-User-ID", "customer-1")
			r.Header.Set("X-Appliance-Operator-Account-ID", "operator-1")
			r.Header.Set("X-Appliance-Auth-Audience", "customer")
			r.Header.Set("X-Appliance-Geo-Zone-ID", "spoofed")
			r.Header.Set("X-Appliance-Customer-Access", "allowed")
			r.Header.Set("X-Request-ID", "order-request-1")
			r.Header.Set("Idempotency-Key", "order-key")
			r.AddCookie(&http.Cookie{Name: "__Host-app_session", Value: "never-forward"})
			r.Header.Set("Authorization", "Bearer never-forward")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.want || (calls == 1) != tt.calls || calls > 1 || store.called != tt.store {
				t.Fatalf("status=%d calls=%d store=%v body=%s", w.Code, calls, store.called, w.Body)
			}
			if tt.calls && tt.store && store.zone != "zone-1" {
				t.Fatal("store target differs from admission")
			}
		})
	}
}

func TestCustomerAccessDependencyRequiredAndFailClosed(t *testing.T) {
	store := &routesStore{}
	h := Handler{Catalog: store, Listings: store, Orders: store, Participation: store, ChannelID: "offering-web"}
	if _, err := New(h); err == nil {
		t.Fatal("nil admission dependency accepted")
	}
	h.CustomerAccess = identityclient.Unavailable{}
	handler, err := New(h)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, account, audience string
		want                    int
	}{
		{"unavailable", "operator-1", "customer", 503}, {"missing account", "", "customer", 403}, {"provider audience", "operator-1", "provider", 403},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/offering/v1/offerings?geo_zone_id=zone-1", nil)
			r.Header.Set("X-Appliance-Operator-User-ID", "customer-1")
			r.Header.Set("X-Appliance-Operator-Account-ID", tt.account)
			r.Header.Set("X-Appliance-Auth-Audience", tt.audience)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tt.want || store.called {
				t.Fatal(w.Code, w.Body)
			}
		})
	}
	if !errors.Is((identityclient.Unavailable{}).Check(t.Context(), "x", "y", "z"), identityclient.ErrUnavailable) {
		t.Fatal("adapter allowed access")
	}
}
