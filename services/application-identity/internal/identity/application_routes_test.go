package identity

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompiledApplicationAudienceBridge(t *testing.T) {
	t.Parallel()
	for _, audience := range []string{"provider", "customer"} {
		t.Run(audience, func(t *testing.T) {
			for _, tt := range []struct {
				name, method, target, origin, aud, account, channel   string
				noCookie, wrongCookie, noOrigin, unavailable, expired bool
				want                                                  int
			}{
				{name: "get", method: "GET", want: 200}, {name: "head", method: "HEAD", want: 200}, {name: "post", method: "POST", want: 200}, {name: "put", method: "PUT", want: 200}, {name: "patch", method: "PATCH", want: 200}, {name: "delete", method: "DELETE", want: 200},
				{name: "unknown compiled slug", target: "/api/AUDIENCE/v1/applications/not-installed/records", want: 200},
				{name: "query does not select account", target: "/api/AUDIENCE/v1/applications/synthetic-notes/records?operator_account_id=forged", want: 200},
				{name: "wrong cookie", wrongCookie: true, want: 401}, {name: "bearer alone", noCookie: true, want: 401},
				{name: "operator session", aud: "operator", want: 403}, {name: "other audience", aud: "opposite", want: 403}, {name: "missing account", account: "missing", want: 403}, {name: "invalid account", account: "invalid/account", want: 403}, {name: "wrong channel", channel: "wrong-web", want: 403},
				{name: "write requires origin", method: "POST", noOrigin: true, want: 403}, {name: "write rejects other origin", method: "POST", origin: "https://evil.example", want: 403},
				{name: "unsupported method", method: "TRACE", want: 403},
				{name: "absolute target", target: "https://evil.example/api/AUDIENCE/v1/applications/synthetic-notes/records", want: 400},
				{name: "malformed target", target: "%invalid", want: 400},
				{name: "missing slug", target: "/api/AUDIENCE/v1/applications/", want: 400},
				{name: "missing slash", target: "/api/AUDIENCE/v1/applications/synthetic-notes", want: 400},
				{name: "invalid slug", target: "/api/AUDIENCE/v1/applications/Bad-Slug/records", want: 400},
				{name: "traversal", target: "/api/AUDIENCE/v1/applications/synthetic-notes/../orders", want: 400},
				{name: "encoded traversal", target: "/api/AUDIENCE/v1/applications/synthetic-notes/%2e%2e/orders", want: 400},
				{name: "encoded slash", target: "/api/AUDIENCE/v1/applications/synthetic-notes%2frecords/", want: 400},
				{name: "double encoded target", target: "/api/AUDIENCE/v1/applications/synthetic-notes/%252e%252e/orders", want: 400},
				{name: "cross audience path", target: "/api/opposite/v1/applications/synthetic-notes/records", want: 403},
				{name: "dependency unavailable", unavailable: true, want: 503}, {name: "expired", expired: true, want: 401},
			} {
				t.Run(tt.name, func(t *testing.T) {
					actualAudience := audience
					other := "provider"
					if audience == "provider" {
						other = "customer"
					}
					if tt.aud != "" {
						actualAudience = strings.ReplaceAll(tt.aud, "opposite", other)
					}
					account := "operator-a"
					if tt.account != "" {
						account = tt.account
					}
					if tt.account == "missing" {
						account = ""
					}
					channel := audience + "-web"
					if tt.channel != "" {
						channel = tt.channel
					}
					principal := Principal{ApplicationUserID: "11111111111111111111111111111111", OperatorAccountID: account, Audience: actualAudience, ChannelID: channel, AuthMethod: "mobile_otp", Permissions: []string{"orders.write", "providers.manage"}, Roles: []string{"administrator"}}
					store := &customerMembershipStore{err: errors.New("generic auth must not query membership or Geo")}
					resolver := &customerResolver{principal: principal}
					if tt.unavailable {
						resolver.err = errors.New("private dependency details")
					}
					if tt.expired {
						resolver.err = ErrUnauthenticated
					}
					service := NewOnboardingService(store, "https://customers.example", resolver)
					upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "__Host-provider_session=provider-token" {
							t.Error("provider bridge forwarded browser credential/other cookie")
						}
						if tt.unavailable {
							w.WriteHeader(503)
							return
						}
						if tt.expired {
							w.WriteHeader(401)
							return
						}
						_ = json.NewEncoder(w).Encode(principal)
					}))
					defer upstream.Close()
					bridge := HTTPHandler{Service: service, AuthServiceURL: upstream.URL, AuthClient: upstream.Client(), AllowedOrigin: "https://customers.example", ProviderAllowedOrigin: "https://partners.example"}
					method := tt.method
					if method == "" {
						method = "GET"
					}
					target := tt.target
					if target == "" {
						target = "/api/AUDIENCE/v1/applications/synthetic-notes/records"
					}
					target = strings.ReplaceAll(strings.ReplaceAll(target, "AUDIENCE", audience), "opposite", other)
					r := httptest.NewRequest("GET", "/internal/v1/"+audience+"-auth/check", nil)
					r.Header.Set("X-Forwarded-Method", method)
					r.Header.Set("X-Forwarded-Uri", target)
					origin := "https://customers.example"
					if audience == "provider" {
						origin = "https://partners.example"
					}
					if tt.origin != "" {
						origin = tt.origin
					}
					if !tt.noOrigin {
						r.Header.Set("Origin", origin)
					}
					r.Header.Set("Authorization", "Bearer forged")
					r.Header.Set("X-Appliance-Operator-User-ID", "forged")
					r.Header.Set("X-Appliance-Operator-Account-ID", "other-account")
					r.Header.Set("X-Appliance-Auth-Audience", "operator")
					r.Header.Set("X-Appliance-Scopes", "orders.write")
					r.Header.Set("X-Appliance-Roles", "administrator")
					cookie := ProviderSessionCookieName
					if audience == "customer" {
						cookie = SessionCookieName
					}
					token := audience + "-token"
					if tt.wrongCookie {
						cookie = SessionCookieName
						if audience == "customer" {
							cookie = ProviderSessionCookieName
						}
					}
					if !tt.noCookie {
						r.AddCookie(&http.Cookie{Name: cookie, Value: token})
					}
					w := httptest.NewRecorder()
					bridge.ServeHTTP(w, r)
					if w.Code != tt.want {
						t.Fatalf("status=%d body=%s", w.Code, w.Body)
					}
					if store.calls != 0 {
						t.Fatal("generic gate imposed domain admission")
					}
					if tt.want == 200 {
						if w.Header().Get("X-Appliance-Operator-User-ID") != principal.ApplicationUserID || w.Header().Get("X-Appliance-Operator-Account-ID") != "operator-a" || w.Header().Get("X-Appliance-Auth-Audience") != audience || w.Header().Get("X-Appliance-Channel-Id") != audience+"-web" {
							t.Fatal("wrong trusted scope", w.Header())
						}
						if w.Header().Get("X-Appliance-Scopes") != "" || w.Header().Get("X-Appliance-Roles") != "" {
							t.Fatal("generic gate granted business permissions")
						}
					} else if w.Header().Get("X-Appliance-Operator-User-ID") != "" {
						t.Fatal("denial emitted trusted identity")
					}
				})
			}
		})
	}
}

// Exercise the real bridge and a test-only non-commercial owner route together.
// Application composition/schema ownership is separately exercised by offering's
// Postgres fixture; this test protects the producer/consumer identity wire.
func TestApplicationBridgeTrustedHeaderHandoff(t *testing.T) {
	for _, audience := range []string{"customer", "provider"} {
		t.Run(audience, func(t *testing.T) {
			principal := Principal{ApplicationUserID: "11111111111111111111111111111111", OperatorAccountID: "operator-a", Audience: audience, ChannelID: audience + "-web", AuthMethod: "mobile_otp", Permissions: []string{"orders.write"}, Roles: []string{"administrator"}}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(principal) }))
			defer upstream.Close()
			bridge := HTTPHandler{Service: NewOnboardingService(&customerMembershipStore{}, "https://customers.example", &customerResolver{principal: principal}), AuthServiceURL: upstream.URL, AuthClient: upstream.Client(), AllowedOrigin: "https://customers.example", ProviderAllowedOrigin: "https://partners.example"}
			prefix := "/api/" + audience + "/v1/applications/synthetic-notes/"
			owner := http.NewServeMux()
			reached := 0
			owner.HandleFunc(prefix, func(w http.ResponseWriter, r *http.Request) {
				reached++
				if r.Header.Get("X-Appliance-Operator-User-ID") != principal.ApplicationUserID || r.Header.Get("X-Appliance-Operator-Account-ID") != "operator-a" || r.Header.Get("X-Appliance-Auth-Audience") != audience || r.Header.Get("X-Appliance-Scopes") != "" || r.Header.Get("X-Appliance-Roles") != "" {
					t.Error("untrusted identity reached owner")
				}
				w.WriteHeader(204)
			})
			authRequest := httptest.NewRequest("GET", "/internal/v1/"+audience+"-auth/check", nil)
			authRequest.Header.Set("X-Forwarded-Method", "GET")
			authRequest.Header.Set("X-Forwarded-Uri", prefix+"records")
			cookie := SessionCookieName
			if audience == "provider" {
				cookie = ProviderSessionCookieName
			}
			authRequest.AddCookie(&http.Cookie{Name: cookie, Value: "opaque-session"})
			authResponse := httptest.NewRecorder()
			bridge.ServeHTTP(authResponse, authRequest)
			if authResponse.Code != 200 {
				t.Fatal(authResponse)
			}
			original := httptest.NewRequest("GET", prefix+"records", nil)
			original.Header.Set("X-Appliance-Scopes", "orders.write")
			original.Header.Set("X-Appliance-Operator-Account-ID", "forged")
			for _, name := range []string{"X-Appliance-Operator-User-ID", "X-Appliance-Operator-Account-ID", "X-Appliance-Auth-Audience", "X-Appliance-Scopes", "X-Appliance-Roles"} {
				original.Header.Set(name, authResponse.Header().Get(name))
			}
			result := httptest.NewRecorder()
			owner.ServeHTTP(result, original)
			if result.Code != 204 || reached != 1 {
				t.Fatal("owner handoff failed")
			}
			result = httptest.NewRecorder()
			owner.ServeHTTP(result, httptest.NewRequest("GET", "/api/"+audience+"/v1/applications/not-installed/records", nil))
			if result.Code != 404 || reached != 1 {
				t.Fatal("unknown module became runnable")
			}
		})
	}
}
