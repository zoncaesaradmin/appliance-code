//go:build integration

package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/provider-svc/internal/provider"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestInternalProviderSetupHTTP(t *testing.T) {
	const (
		account  = "operator-a"
		admin    = "11111111111111111111111111111111"
		staff    = "22222222222222222222222222222222"
		outsider = "33333333333333333333333333333333"
		badReply = "44444444444444444444444444444444"
		zone     = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
		path     = "/api/provider/v1/provider/internal-providers"
		origin   = "https://provider.example.test"
	)
	ctx := t.Context()
	db := testdb.Start(t).Open(t, "")
	if err := provider.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	store, err := provider.NewPostgresStore(db)
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("i", 48)
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("X-Appliance-Internal-Auth") != key {
			t.Error("provider made an unauthenticated or unexpected identity request")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		query := r.URL.Query()
		user := query.Get("application_user_id")
		if user == badReply {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		authorized := (user == admin || user == staff) && query.Get("operator_account_id") == account
		verified := provider.ManagedZonity{ID: zone, Name: "Terrace Commons"}
		switch r.URL.Path {
		case "/internal/v1/zonity-admin-access":
			if !authorized || query.Get("zonity_id") != zone {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(verified)
		case "/internal/v1/zonity-admin-access/eligible-zonities":
			zones := []provider.ManagedZonity{}
			if query.Get("latitude") == "91" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if authorized && (!query.Has("latitude") || (query.Get("latitude") == "12.9" && query.Get("longitude") == "77.6")) {
				zones = append(zones, verified)
			}
			_ = json.NewEncoder(w).Encode(map[string][]provider.ManagedZonity{"zonities": zones})
		default:
			t.Errorf("unexpected verification path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer identity.Close()
	verifier, err := NewHTTPZonityAdminVerifier(identity.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Handler{Store: store, InternalAuth: key, ZonityAdmin: verifier})
	if err != nil {
		t.Fatal(err)
	}
	call := func(user, scope, audience, name string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"zonity_id":"`+zone+`","name":"`+name+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Appliance-Auth-Audience", audience)
		req.Header.Set("X-Appliance-Operator-User-ID", user)
		req.Header.Set("X-Appliance-Operator-Account-ID", scope)
		req.Header.Set("X-Application-Identity-Key", "browser-supplied-key")
		w := testdb.TraceHTTP(t, h, req)
		if w.Code != want {
			t.Fatalf("setup status=%d want=%d body=%s", w.Code, want, w.Body)
		}
		return w
	}

	eligible := func(user, audience string, want, count int, filters ...string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/provider/v1/provider/eligible-zonities"+strings.Join(filters, ""), nil)
		req.Header.Set("X-Appliance-Auth-Audience", audience)
		req.Header.Set("X-Appliance-Operator-User-ID", user)
		req.Header.Set("X-Appliance-Operator-Account-ID", account)
		w := testdb.TraceHTTP(t, h, req)
		if w.Code != want {
			t.Fatalf("eligible status=%d want=%d body=%s", w.Code, want, w.Body)
		}
		if want == http.StatusOK {
			var result struct {
				Zonities []provider.ManagedZonity `json:"zonities"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Zonities == nil || len(result.Zonities) != count {
				t.Fatalf("eligible zonities=%s want %d items: %v", w.Body, count, err)
			}
		}
	}
	eligible(admin, "operator", http.StatusForbidden, 0)
	eligible(outsider, "provider", http.StatusOK, 0)
	eligible(badReply, "provider", http.StatusServiceUnavailable, 0)
	eligible(admin, "provider", http.StatusOK, 1)
	eligible(admin, "provider", http.StatusOK, 1, "?latitude=12.9&longitude=77.6")
	eligible(admin, "provider", http.StatusOK, 0, "?latitude=0&longitude=0")
	eligible(admin, "provider", http.StatusBadRequest, 0, "?latitude=91&longitude=77.6")

	external, err := store.Create(ctx, admin, provider.CreateInput{Name: "External business", OperatorAccountID: account})
	if err != nil || external.ProviderType != "external" || external.ManagedZonities == nil || len(external.ManagedZonities) != 0 {
		t.Fatalf("external provider classification: %+v %v", external, err)
	}
	call(admin, account, "operator", "Terrace management", http.StatusForbidden)
	call(outsider, account, "provider", "Terrace management", http.StatusForbidden)
	call(admin, "other-account", "provider", "Terrace management", http.StatusForbidden)
	call(admin, "invalid account", "provider", "Terrace management", http.StatusBadRequest)
	call(badReply, account, "provider", "Terrace management", http.StatusServiceUnavailable)
	created := call(admin, account, "provider", "Terrace management", http.StatusCreated)
	var item provider.Provider
	if err := json.Unmarshal(created.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item.ID == external.ID || item.ProviderType != "internal" || len(item.ManagedZonities) != 1 ||
		item.ManagedZonities[0] != (provider.ManagedZonity{ID: zone, Name: "Terrace Commons"}) {
		t.Fatalf("created provider lacks verified identity: %+v", item)
	}
	retried := call(admin, account, "provider", "Terrace management", http.StatusOK)
	if !strings.Contains(retried.Body.String(), item.ID) {
		t.Fatalf("retry did not return the canonical provider: %s", retried.Body)
	}
	call(admin, account, "provider", "A different organization", http.StatusConflict)
	call(staff, account, "provider", "Terrace management", http.StatusConflict)
	eligible(admin, "provider", http.StatusOK, 0)
	eligible(staff, "provider", http.StatusOK, 0)
	if _, err := store.AddMember(ctx, admin, item.ID, provider.AddMemberInput{UserID: staff, Role: "provider-operator"}); err != nil {
		t.Fatal(err)
	}
	call(staff, account, "provider", "Terrace management", http.StatusConflict)
	access, err := store.ResolveAccess(ctx, item.ID, staff)
	if err != nil || access.Role != "provider-operator" || access.ProviderType != "internal" ||
		len(access.ManagedZonities) != 1 || access.ManagedZonities[0] != item.ManagedZonities[0] {
		t.Fatalf("staff access projection: %+v %v", access, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE provider_providers SET active=false WHERE id=$1`, item.ID); err != nil {
		t.Fatal(err)
	}
	eligible(staff, "provider", http.StatusOK, 1)
	call(staff, account, "provider", "New organization", http.StatusCreated)
	staffBusiness, err := store.Create(ctx, staff, provider.CreateInput{Name: "Staff's own business", OperatorAccountID: account})
	if err != nil || staffBusiness.ProviderType != "external" {
		t.Fatalf("internal provider affiliation blocked external registration: %+v %v", staffBusiness, err)
	}
}
