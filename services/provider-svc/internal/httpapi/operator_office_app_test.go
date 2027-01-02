package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"appliance-code/sdk/golang/testdb"
)

func TestOperatorOfficeForwarding(t *testing.T) {
	const zone = "c6caf001-d28a-43bd-83d4-c2cc55318492"
	key := strings.Repeat("p", 48)
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Appliance-Internal-Auth") != key {
			t.Error("missing service credential")
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/internal/v1/provider-zonities/operator-app-grant" {
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if body["app"] == "uninstalled-app" {
				w.WriteHeader(403)
				return
			}
			if body["actor"] != "operator" || body["account"] != "own-account" || body["zonity_id"] != zone || body["app"] != "bills" || body["method"] != "POST" {
				t.Errorf("wrong grant request: %v", body)
				w.WriteHeader(403)
				return
			}
			_, _ = w.Write([]byte(`{"grant":"fixture-grant"}`))
			return
		}
		q := r.URL.Query()
		if r.URL.Path == "/internal/v1/provider-zonities/zone-creation-requests" && q.Get("operator_account_id") == "own-account" && q.Get("actor_id") == "operator" {
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{"requests":[]}`))
			} else {
				_, _ = w.Write([]byte(`{"id":"fixture","name":"New Zonity","status":"approved","version":3,"requested_at":"2027-01-01T00:00:00Z"}`))
			}
			return
		}
		if r.URL.Path != "/internal/v1/provider-zonities/operator-office" || q.Get("zonity_id") != zone || q.Get("operator_account_id") != "own-account" || q.Get("actor_id") != "operator" {
			t.Error("wrong trusted scope")
			w.WriteHeader(403)
			return
		}
		_, _ = w.Write([]byte(`{"zonity":{"id":"` + zone + `","name":"Fixture Zonity"},"members":[],"requests":[],"apps":["bills"]}`))
	}))
	defer identity.Close()
	catalog, err := NewHTTPProviderZonityCatalog(identity.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Handler{Store: problemStore{}, InternalAuth: key, ZonityCatalog: catalog})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, audience, scope, body string
		want                                int
	}{
		{"GET", "/api/operator/v1/providers/zone-creation-requests", "operator", "providers.manage", "", 200},
		{"GET", "/api/operator/v1/providers/zone-creation-requests", "provider", "providers.manage", "", 403},
		{"PATCH", "/api/operator/v1/providers/zone-creation-requests", "operator", "providers.manage", `{"request_id":"fixture","decision":{"status":"approved","version":1}}`, 200},
		{"PATCH", "/api/operator/v1/providers/zone-creation-requests", "operator", "providers.read", `{"request_id":"fixture","decision":{"status":"approved","version":1}}`, 403},
		{"GET", "/api/operator/v1/providers/zonity-office", "operator", "providers.manage", "", 200},
		{"POST", "/api/operator/v1/providers/zonity-office", "operator", "providers.manage", `{"action":"reject","request_id":"fixture"}`, 200},
		{"GET", "/api/operator/v1/providers/zonity-office", "provider", "providers.manage", "", 403},
		{"POST", "/api/operator/v1/providers/zonity-office", "operator", "providers.read", `{"action":"reject","request_id":"fixture"}`, 403},
		{"GET", "/internal/v1/operator-office-app-auth", "operator", "providers.manage", "", 200},
		{"GET", "/internal/v1/operator-office-app-auth", "provider", "providers.manage", "", 403},
		{"GET", "/internal/v1/operator-office-app-auth", "operator", "providers.read", "", 403},
	} {
		r := httptest.NewRequest(tc.method, tc.path+"?zonity_id="+zone+"&actor_id=forged", strings.NewReader(tc.body))
		r.Header.Set("X-Appliance-Auth-Audience", tc.audience)
		r.Header.Set("X-Appliance-Scopes", tc.scope)
		r.Header.Set("X-Appliance-Operator-Account-ID", "own-account")
		r.Header.Set("X-Appliance-Operator-User-ID", "operator")
		r.Header.Set("X-Forwarded-Uri", "/api/v1/operator/zonity-apps/bills/bills?zonity_id="+zone)
		r.Header.Set("X-Forwarded-Method", "POST")
		if tc.body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != tc.want {
			t.Errorf("%s %s %s: got %d want %d: %s", tc.method, tc.path, tc.audience, w.Code, tc.want, w.Body)
		}
		if tc.path == "/internal/v1/operator-office-app-auth" && tc.want == 200 && w.Header().Get(zonappgrant.Header) != "fixture-grant" {
			t.Error("missing app grant")
		}
	}
	// The second ingress check must reject a forged identity, malformed
	// target, conflicting scope selectors and an unavailable app.
	for _, tc := range []struct{ uri, actor string }{
		{"/api/v1/operator/zonity-apps/bills/bills?zonity_id=" + zone, ""},
		{"https://other.example/api/v1/operator/zonity-apps/bills/bills?zonity_id=" + zone, "operator"},
		{"/api/v1/operator/zonity-apps/bills/bills?zonity_id=" + zone + "&zonity_id=" + zone, "operator"},
		{"/api/v1/operator/zonity-apps/bills/bills?zonity_id=" + zone + "&provider_id=forged", "operator"},
		{"/api/v1/operator/zonity-apps/uninstalled-app/bills?zonity_id=" + zone, "operator"},
	} {
		r := httptest.NewRequest("GET", "/internal/v1/operator-office-app-auth", nil)
		r.Header.Set("X-Appliance-Auth-Audience", "operator")
		r.Header.Set("X-Appliance-Scopes", "providers.manage")
		r.Header.Set("X-Appliance-Operator-Account-ID", "own-account")
		r.Header.Set("X-Appliance-Operator-User-ID", tc.actor)
		r.Header.Set("X-Forwarded-Uri", tc.uri)
		r.Header.Set("X-Forwarded-Method", "POST")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 || w.Header().Get(zonappgrant.Header) != "" {
			t.Errorf("invalid ingress target granted access: %s %d", tc.uri, w.Code)
		}
	}

}
