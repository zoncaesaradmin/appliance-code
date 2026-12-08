package httpapi

import (
	"appliance-code/sdk/golang/approval"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type routesStore struct {
	ListingStore
	OrderStore
	CatalogStore
	provider       string
	called         bool
	catalogVersion int64
	catalogErr     error
	orderErr       error
}

func (s *routesStore) ListOfferings(context.Context, string, int) ([]commerce.Offering, error) {
	s.called = true
	return []commerce.Offering{}, s.orderErr
}
func (s *routesStore) CreateOrder(context.Context, string, commerce.CreateInput) (commerce.Order, error) {
	s.called = true
	return commerce.Order{}, s.orderErr
}
func (s *routesStore) GetOrder(context.Context, string, string) (commerce.Order, error) {
	s.called = true
	return commerce.Order{}, s.orderErr
}

func TestCustomerAudienceAndTypedOrderErrors(t *testing.T) {
	for _, path := range []string{"/api/offering/v1/offerings?geo_zone_id=zone", "/api/offering/v1/orders", "/api/offering/v1/orders/order-id"} {
		for _, audience := range []string{"provider", "operator", "appliance", ""} {
			t.Run(path+audience, func(t *testing.T) {
				s := &routesStore{}
				h, err := New(Handler{CustomerAccess: allowCustomerAccess{}, Catalog: s, Listings: s, Orders: s, Participation: s, ChannelID: "test-web"})
				if err != nil {
					t.Fatal(err)
				}
				r := httptest.NewRequest("GET", path, nil)
				r.Header.Set("X-Appliance-Auth-Audience", audience)
				r.Header.Set("X-Appliance-Operator-User-ID", "actor")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if w.Code != 403 || s.called {
					t.Fatalf("audience reached customer store: %d", w.Code)
				}
			})
		}
	}
	for _, tc := range []struct {
		err  error
		want int
	}{{foundation.ErrInvalid, 400}, {foundation.ErrForbidden, 403}, {foundation.ErrConflict, 409}, {foundation.ErrUnavailable, 503}} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			s := &routesStore{orderErr: tc.err}
			h, err := New(Handler{CustomerAccess: allowCustomerAccess{}, Catalog: s, Listings: s, Orders: s, Participation: s, ChannelID: "test-web"})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", "/api/offering/v1/orders", strings.NewReader(`{"geo_zone_id":"zone","lines":[]}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Appliance-Auth-Audience", "customer")
			r.Header.Set("X-Appliance-Operator-User-ID", "actor")
			r.Header.Set("Idempotency-Key", "test-order-key")
			r.Header.Set("X-Appliance-Operator-Account-ID", "operator-1")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want || !s.called {
				t.Fatalf("typed order failure: %d %s", w.Code, w.Body)
			}
		})
	}
}

func (s *routesStore) SetCatalogEnabledBulk(_ context.Context, _ string, updates []foundation.CatalogUpdate, _ bool) ([]foundation.CatalogOffering, error) {
	s.called = true
	s.catalogVersion = updates[0].Version
	return []foundation.CatalogOffering{}, s.catalogErr
}

func (s *routesStore) ListProviderOfferings(ctx context.Context, actor, id string, operator bool) ([]commerce.Offering, error) {
	s.provider = id
	s.called = true
	return []commerce.Offering{}, nil
}
func (s *routesStore) ListOfferingAccess(context.Context, string, string, foundation.PageQuery) (foundation.RequestPage, error) {
	return foundation.RequestPage{Requests: []foundation.AccessRequest{}}, nil
}
func (s *routesStore) RequestOfferingAccess(context.Context, string, string, string, string) (foundation.AccessRequest, error) {
	return foundation.AccessRequest{}, nil
}
func (s *routesStore) SetOfferingAccess(context.Context, string, string, string, bool) (foundation.AccessRequest, error) {
	s.called = true
	return foundation.AccessRequest{}, nil
}
func (s *routesStore) ListAccessRequests(context.Context, string, foundation.PageQuery) (foundation.RequestPage, error) {
	return foundation.RequestPage{Requests: []foundation.AccessRequest{}}, nil
}
func (s *routesStore) ReviewOfferingAccess(context.Context, string, string, approval.Decision) (foundation.AccessRequest, error) {
	return foundation.AccessRequest{}, nil
}

func TestProviderRouteContract(t *testing.T) {
	s := &routesStore{}
	h, err := New(Handler{CustomerAccess: allowCustomerAccess{}, Catalog: s, Listings: s, Orders: s, Participation: s, ChannelID: "test-web"})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/provider/v1/offering/offerings/11111111111111111111111111111111", nil)
	r.Header.Set("X-Appliance-Auth-Audience", "provider")
	r.Header.Set("X-Appliance-Operator-User-ID", "actor")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !s.called || s.provider != "11111111111111111111111111111111" {
		t.Fatalf("route %d %s %+v", w.Code, w.Body, s)
	}
	s.called = false
	r.Header.Set("X-Appliance-Auth-Audience", "customer")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 || s.called {
		t.Fatal("customer reached provider store")
	}
}

func TestEnabledStateIsRequired(t *testing.T) {
	s := &routesStore{}
	h, err := New(Handler{CustomerAccess: allowCustomerAccess{}, Catalog: s, Listings: s, Orders: s, Participation: s, ChannelID: "test-web"})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPatch, "/api/provider/v1/offering/offering-access/11111111111111111111111111111111/test", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Appliance-Auth-Audience", "provider")
	r.Header.Set("X-Appliance-Operator-User-ID", "actor")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 || s.called {
		t.Fatal(w.Code, w.Body)
	}
}

func TestCatalogVersionPresenceAndConflict(t *testing.T) {
	for _, tc := range []struct {
		name   string
		body   string
		err    error
		want   int
		called bool
	}{
		{"missing version", `{"offerings":[{"slug":"fixture-app","enabled":true}]}`, nil, 400, false},
		{"null version", `{"offerings":[{"slug":"fixture-app","enabled":true,"version":null}]}`, nil, 400, false},
		{"explicit first version", `{"offerings":[{"slug":"fixture-app","enabled":true,"version":0}]}`, nil, 200, true},
		{"stale version", `{"offerings":[{"slug":"fixture-app","enabled":true,"version":0}]}`, foundation.ErrConflict, 409, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &routesStore{catalogErr: tc.err}
			h, err := New(Handler{CustomerAccess: allowCustomerAccess{}, Catalog: s, Listings: s, Orders: s, Participation: s, ChannelID: "test-web"})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodPut, "/api/operator/v1/offerings", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Appliance-Auth-Audience", "operator")
			r.Header.Set("X-Appliance-Operator-User-ID", "actor")
			r.Header.Set("X-Appliance-Scopes", "providers.manage")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want || s.called != tc.called {
				t.Fatalf("status=%d called=%v body=%s", w.Code, s.called, w.Body)
			}
		})
	}
}

type allowCustomerAccess struct{}

func (allowCustomerAccess) Check(context.Context, string, string, string) error { return nil }
