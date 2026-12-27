package identity

import (
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type customerMembershipStore struct {
	proxyStore
	memberships []ActiveMembership
	err         error
	calls       int
}

func (s *customerMembershipStore) ListActiveMemberships(_ context.Context, user, operator string) ([]ActiveMembership, error) {
	s.calls++
	if user != "customer-1" || operator != "operator-1" {
		return nil, errors.New("untrusted principal scope")
	}
	return s.memberships, s.err
}

type customerResolver struct {
	principal Principal
	err       error
	token     string
	deadline  bool
}

func (s *customerResolver) ResolvePrincipal(ctx context.Context, token string) (Principal, error) {
	s.token = token
	_, s.deadline = ctx.Deadline()
	return s.principal, s.err
}

func TestCustomerForwardAuthBodyless(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, method, uri, origin, cookie, audience, allowedOrigin string
		resolverErr                                                error
		want                                                       int
	}{
		{name: "discovery", method: "GET", uri: "/api/offering/v1/offerings?geo_zone_id=zone-1", cookie: "customer", want: 200},
		{name: "actual order body is not required", method: "POST", uri: "/api/offering/v1/orders", origin: "https://app.example", cookie: "customer", want: 200},
		{name: "history independent of membership", method: "GET", uri: "/api/offering/v1/orders/order-1", cookie: "customer", want: 200},
		{name: "customer can cancel a changed delivery", method: "PATCH", uri: "/api/offering/v1/orders/0123456789abcdef0123456789abcdef", origin: "https://app.example", cookie: "customer", want: 200},
		{name: "cancellation requires configured origin", method: "PATCH", uri: "/api/offering/v1/orders/0123456789abcdef0123456789abcdef", origin: "https://other.example", cookie: "customer", want: 403},
		{name: "cancellation requires customer session", method: "PATCH", uri: "/api/offering/v1/orders/0123456789abcdef0123456789abcdef", origin: "https://app.example", cookie: "provider", want: 401},
		{name: "cancellation requires a single order", method: "PATCH", uri: "/api/offering/v1/orders/order-1/other", origin: "https://app.example", cookie: "customer", want: 403},
		{name: "menu discovery", method: "GET", uri: "/api/offering/v1/menus?geo_zone_id=zone-1", cookie: "customer", want: 200},
		{name: "advertisement list", method: "GET", uri: "/api/offering/v1/advertisements?geo_zone_id=zone-1", cookie: "customer", want: 200},
		{name: "advertisement image", method: "GET", uri: "/api/offering/v1/advertisements/0123456789abcdef0123456789abcdef/image?geo_zone_id=zone-1", cookie: "customer", want: 200},
		{name: "advertisement writes stay unavailable", method: "POST", uri: "/api/offering/v1/advertisements", cookie: "customer", origin: "https://app.example", want: 403},
		{name: "cart changes require origin", method: "PUT", uri: "/api/offering/v1/cart", cookie: "customer", want: 403},
		{name: "customer checkout", method: "POST", uri: "/api/offering/v1/purchases", cookie: "customer", origin: "https://app.example", want: 200},
		{name: "customer khata", method: "GET", uri: "/api/offering/v1/water-khata?month=2026-12", cookie: "customer", want: 200},
		{name: "customer khata is read only", method: "POST", uri: "/api/offering/v1/water-khata", cookie: "customer", origin: "https://app.example", want: 403},
		{name: "customer bills", method: "GET", uri: "/api/customer/v1/applications/bills/bills", cookie: "customer", want: 200},
		{name: "customer cannot issue provider bills", method: "POST", uri: "/api/provider/v1/applications/bills/bills", cookie: "customer", origin: "https://app.example", want: 403},
		{name: "customer order feedback", method: "PATCH", uri: "/api/offering/v1/purchases", cookie: "customer", origin: "https://app.example", want: 200},
		{name: "order feedback rejects other origins", method: "PATCH", uri: "/api/offering/v1/purchases", cookie: "customer", origin: "https://other.example", want: 403},
		{name: "order feedback requires customer cookie", method: "PATCH", uri: "/api/offering/v1/purchases", origin: "https://app.example", want: 401},
		{name: "purchase deletion is unavailable", method: "DELETE", uri: "/api/offering/v1/purchases", cookie: "customer", origin: "https://app.example", want: 403},
		{name: "release", method: "HEAD", uri: "/api/offering/v1/release", cookie: "customer", want: 200},
		{name: "LAN alias is not implicitly trusted", method: "POST", uri: "/api/offering/v1/orders", origin: "https://192.0.2.10", cookie: "customer", want: 403},
		{name: "explicit configured LAN origin", method: "POST", uri: "/api/offering/v1/orders", origin: "https://192.0.2.10", allowedOrigin: "https://192.0.2.10", cookie: "customer", want: 200},
		{name: "wrong origin", method: "POST", uri: "/api/offering/v1/orders", origin: "https://evil.example", cookie: "customer", want: 403},
		{name: "missing origin", method: "POST", uri: "/api/offering/v1/orders", cookie: "customer", want: 403},
		{name: "provider cookie", method: "GET", uri: "/api/offering/v1/orders/order-1", cookie: "provider", want: 401},
		{name: "bearer alone", method: "GET", uri: "/api/offering/v1/orders/order-1", want: 401},
		{name: "provider session in customer cookie", method: "GET", uri: "/api/offering/v1/orders/order-1", cookie: "customer", audience: "provider", want: 403},
		{name: "expired session", method: "GET", uri: "/api/offering/v1/orders/order-1", cookie: "customer", resolverErr: ErrUnauthenticated, want: 401},
		{name: "auth unavailable", method: "GET", uri: "/api/offering/v1/orders/order-1", cookie: "customer", resolverErr: errors.New("unavailable"), want: 503},
		{name: "private route denied", method: "POST", uri: "/internal/v1/customer-access/check", origin: "https://app.example", cookie: "customer", want: 403},
		{name: "unavailable route", method: "GET", uri: "/api/operator/v1/providers", cookie: "customer", want: 403},
		{name: "absolute request target", method: "GET", uri: "https://evil.example/api/offering/v1/orders/order-1", cookie: "customer", want: 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &customerMembershipStore{err: errors.New("membership must not be checked by ForwardAuth")}
			resolver := &customerResolver{principal: Principal{ApplicationUserID: "customer-1", OperatorAccountID: "operator-1", Audience: CustomerAudience, ChannelID: CustomerWebChannelID, AuthMethod: "mobile_otp"}, err: tt.resolverErr}
			if tt.audience != "" {
				resolver.principal.Audience = tt.audience
			}
			service := NewOnboardingService(store, "https://app.example", resolver)
			h := HTTPHandler{Service: service, AllowedOrigin: "https://app.example"}
			if tt.allowedOrigin != "" {
				h.AllowedOrigin = tt.allowedOrigin
			}
			// Pinned Traefik v2.10.7 creates a GET with nil body for every original method.
			r := httptest.NewRequest("GET", "/internal/v1/customer-auth/check", nil)
			r.Header.Set("X-Forwarded-Method", tt.method)
			r.Header.Set("X-Forwarded-Uri", tt.uri)
			r.Header.Set("Origin", tt.origin)
			r.Header.Set("Authorization", "Bearer forged")
			r.Header.Set("X-Appliance-Operator-User-ID", "forged")
			r.Header.Set("X-Appliance-Auth-Audience", "operator")
			r.AddCookie(&http.Cookie{Name: ProviderSessionCookieName, Value: "provider-token"})
			if tt.cookie == "customer" {
				r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "customer-token"})
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
			if store.calls != 0 {
				t.Fatal("bodyless ForwardAuth queried membership")
			}
			if tt.want == 200 {
				if resolver.token != "customer-token" || !resolver.deadline {
					t.Fatal("cookie/deadline not enforced")
				}
				if w.Header().Get("X-Appliance-Operator-User-ID") != "customer-1" || w.Header().Get("X-Appliance-Operator-Account-ID") != "operator-1" || w.Header().Get("X-Appliance-Auth-Audience") != "customer" || w.Header().Get("X-Appliance-Channel-Id") != CustomerWebChannelID {
					t.Fatal("wrong trusted principal")
				}
				if w.Header().Get("X-Appliance-Scopes") != "" || w.Header().Get("X-Appliance-Roles") != "" {
					t.Fatal("customer gained operator scope")
				}
			} else if w.Header().Get("X-Appliance-Operator-User-ID") != "" {
				t.Fatal("denial stamped identity")
			}
		})
	}
}

type customerGeoReader struct {
	fixedGeoZoneReader
	err     error
	bounded bool
}

func (g *customerGeoReader) GetZone(ctx context.Context, account, zone string) (Zone, error) {
	deadline, ok := ctx.Deadline()
	g.bounded = ok && time.Until(deadline) <= 5*time.Second
	return g.zone, g.err
}

func TestCustomerAccessPrivatePolicy(t *testing.T) {
	t.Parallel()
	key := []byte(strings.Repeat("k", 32))
	for _, tt := range []struct {
		name, body, credential, zoneAccount, zoneScope string
		noMember, wrongMemberScope, noGeo              bool
		storeErr, geoErr                               error
		want                                           int
	}{
		{name: "member admitted", want: 204},
		{name: "other-account shared zone", zoneAccount: "other-account", zoneScope: "platform_shared", want: 403},
		{name: "other zone owner", zoneAccount: "other-account", want: 403},
		{name: "nonmember", noMember: true, want: 403},
		{name: "wrong membership account", wrongMemberScope: true, want: 403},
		{name: "membership unavailable", storeErr: errors.New("database password must not leak"), want: 503},
		{name: "geo unavailable", geoErr: errors.New("unavailable"), want: 503},
		{name: "geo deleted", geoErr: ErrGeoZoneNotFound, want: 403},
		{name: "geo absent", noGeo: true, want: 503},
		{name: "wrong key", credential: base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32))), want: 403},
		{name: "malformed key", credential: "!invalid", want: 403},
		{name: "missing key", credential: "missing", want: 403},
		{name: "missing scope", body: `{"user_id":"customer-1","geo_zone_id":"zone-1"}`, want: 400},
		{name: "missing actor", body: `{"operator_account_id":"operator-1","geo_zone_id":"zone-1"}`, want: 400},
		{name: "missing zone", body: `{"user_id":"customer-1","operator_account_id":"operator-1"}`, want: 400},
		{name: "malformed", body: `{`, want: 400},
		{name: "unknown field", body: `{"user_id":"customer-1","operator_account_id":"operator-1","geo_zone_id":"zone-1","allowed":true}`, want: 400},
		{name: "trailing body", body: `{} {}`, want: 400},
		{name: "oversize", body: strings.Repeat(" ", 4097), want: 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &customerMembershipStore{err: tt.storeErr}
			if !tt.noMember {
				store.memberships = []ActiveMembership{{ZoneID: "zone-1", OperatorAccountID: "operator-1"}}
			}
			if tt.wrongMemberScope {
				store.memberships[0].OperatorAccountID = "operator-2"
			}
			service := NewOnboardingService(store, "https://app.example", nil)
			account := tt.zoneAccount
			if account == "" {
				account = "operator-1"
			}
			geo := &customerGeoReader{fixedGeoZoneReader: fixedGeoZoneReader{zone: Zone{ID: "zone-1", OperatorAccountID: account, AccessScope: tt.zoneScope}}, err: tt.geoErr}
			if !tt.noGeo {
				service.SetGeoZoneReader(geo)
			}
			body := tt.body
			if body == "" {
				body = `{"user_id":"customer-1","operator_account_id":"operator-1","geo_zone_id":"zone-1"}`
			}
			r := httptest.NewRequest("POST", "/internal/v1/customer-access/check", strings.NewReader(body))
			credential := tt.credential
			if credential == "" {
				credential = base64.StdEncoding.EncodeToString(key)
			}
			if credential != "missing" {
				r.Header.Set("X-Application-Identity-Key", credential)
			}
			r.Header.Set("X-Appliance-Operator-Account-ID", "forged")
			r.Header.Set("X-Appliance-Operator-User-ID", "forged")
			r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "customer-token"})
			w := httptest.NewRecorder()
			(HTTPHandler{Service: service, InternalKey: key}).ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
			if tt.want == 204 && !geo.bounded {
				t.Fatal("missing bounded policy deadline")
			}
			if strings.Contains(w.Body.String(), "password") {
				t.Fatal("dependency detail leaked")
			}
		})
	}
	r := httptest.NewRequest("GET", "/internal/v1/customer-access/check", nil)
	w := httptest.NewRecorder()
	(HTTPHandler{InternalKey: key}).ServeHTTP(w, r)
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
}

func TestCustomerPaymentGrant(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	service := NewOnboardingService(&customerMembershipStore{}, "https://app.example", &customerResolver{principal: Principal{ApplicationUserID: "customer-1", OperatorAccountID: "operator-1", Audience: CustomerAudience, ChannelID: CustomerWebChannelID, AuthMethod: "mobile_otp"}})
	h := HTTPHandler{Service: service, AllowedOrigin: "https://app.example", InternalKey: key, ProviderApps: zonappgrant.Bindings{"bills": {Installed: true, Audiences: []string{"customer", "provider"}}}}
	for _, tc := range []struct {
		path  string
		grant bool
	}{{"/api/customer/v1/applications/bills/payments/open", true}, {"/api/customer/v1/applications/other/payments/open", false}, {"/api/offering/v1/water-khata/payment-context", false}} {
		r := httptest.NewRequest("GET", "/internal/v1/customer-auth/check", nil)
		r.Header.Set("X-Forwarded-Method", "POST")
		r.Header.Set("X-Forwarded-Uri", tc.path)
		r.Header.Set("Origin", "https://app.example")
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "customer-token"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d", tc.path, w.Code)
		}
		g, ok := zonappgrant.VerifyCustomer(key, w.Header().Get(zonappgrant.Header), time.Now())
		if ok != tc.grant || (ok && (g.App != "bills" || g.User != "customer-1" || g.Method != "POST")) {
			t.Fatalf("bad app grant for %s: %+v %v", tc.path, g, ok)
		}
	}
}
