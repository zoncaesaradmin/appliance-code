//go:build integration

package httpapi

import (
	"encoding/json"
	"errors"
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
		account     = "operator-a"
		admin       = "11111111111111111111111111111111"
		staff       = "22222222222222222222222222222222"
		outsider    = "33333333333333333333333333333333"
		invalidZone = "44444444-4444-4444-4444-444444444444"
		zone        = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
		path        = "/api/provider/v1/provider/providers"
		origin      = "https://provider.example.test"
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
		if query.Get("application_user_id") == "" {
			t.Error("missing application user for the membership check")
		}
		if query.Get("zonity_id") == invalidZone || query.Get("latitude") == "1" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		authorized := query.Get("operator_account_id") == account
		verified := provider.ManagedZonity{ID: zone, Name: "Terrace Commons"}
		switch r.URL.Path {
		case "/internal/v1/provider-zonities":
			if !authorized || query.Get("zonity_id") != zone {
				http.NotFound(w, r)
				return
			}
			if query.Get("application_user_id") == outsider {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			_ = json.NewEncoder(w).Encode(verified)
		case "/internal/v1/provider-zonities/nearby":
			page := eligibleZonityPage{Zonities: []provider.ManagedZonity{}}
			if query.Get("latitude") == "91" || !query.Has("latitude") || !query.Has("longitude") {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if authorized && query.Get("application_user_id") != outsider && query.Get("latitude") == "12.9" && query.Get("longitude") == "77.6" {
				if query.Get("offset") == "25" {
					previous := 0
					page.PreviousOffset = &previous
					page.Zonities = append(page.Zonities, provider.ManagedZonity{ID: "9562e23f-0350-422b-9107-abc150d03afb", Name: "Park Court"})
				} else {
					next := 25
					page.NextOffset = &next
					page.Zonities = append(page.Zonities, verified)
				}
			}
			_ = json.NewEncoder(w).Encode(page)
		default:
			t.Errorf("unexpected verification path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer identity.Close()
	verifier, err := NewHTTPProviderZonityCatalog(identity.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Handler{Store: store, InternalAuth: key, ZonityCatalog: verifier})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, target, user, scope, audience, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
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

	call := func(user, scope, audience, zonityID string, want int) *httptest.ResponseRecorder {
		t.Helper()
		return request(http.MethodPost, path, user, scope, audience, `{"provider_type":"internal","zonity_id":"`+zonityID+`"}`, want)
	}
	eligible := func(user, audience string, want, count int, filters ...string) eligibleZonityPage {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/provider/v1/provider/eligible-zonities"+strings.Join(filters, ""), nil)
		req.Header.Set("X-Appliance-Auth-Audience", audience)
		req.Header.Set("X-Appliance-Operator-User-ID", user)
		req.Header.Set("X-Appliance-Operator-Account-ID", account)
		w := testdb.TraceHTTP(t, h, req)
		if w.Code != want {
			t.Fatalf("eligible status=%d want=%d body=%s", w.Code, want, w.Body)
		}
		var result eligibleZonityPage
		if want == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Zonities == nil || len(result.Zonities) != count {
				t.Fatalf("eligible zonities=%s want %d items: %v", w.Body, count, err)
			}
		}
		return result
	}
	eligible(admin, "operator", http.StatusForbidden, 0)
	eligible(outsider, "provider", http.StatusOK, 0, "?latitude=12.9&longitude=77.6&application_user_id="+admin)
	eligible(admin, "provider", http.StatusServiceUnavailable, 0, "?latitude=1&longitude=77.6")
	eligible(admin, "provider", http.StatusOK, 0)
	eligible(admin, "provider", http.StatusBadRequest, 0, "?latitude=12.9")
	eligible(admin, "provider", http.StatusBadRequest, 0, "?longitude=77.6")
	eligible(admin, "provider", http.StatusBadRequest, 0, "?offset=25")
	eligible(admin, "provider", http.StatusBadRequest, 0, "?latitude=%zz&longitude=%zz")
	eligible("", "provider", http.StatusUnauthorized, 0)
	eligible(admin, "provider", http.StatusOK, 1, "?latitude=12.9&longitude=77.6")
	eligible(admin, "provider", http.StatusOK, 0, "?latitude=0&longitude=0")
	eligible(admin, "provider", http.StatusBadRequest, 0, "?latitude=91&longitude=77.6")

	external, err := store.Create(ctx, admin, provider.CreateInput{Name: "External business", OperatorAccountID: account})
	if err != nil || external.ProviderType != "external" || external.ManagedZonities == nil || len(external.ManagedZonities) != 0 {
		t.Fatalf("external provider classification: %+v %v", external, err)
	}
	call(admin, account, "operator", zone, http.StatusForbidden)
	call(admin, "other-account", "provider", zone, http.StatusForbidden)
	call(outsider, account, "provider", zone, http.StatusForbidden)
	call(admin, "invalid account", "provider", zone, http.StatusBadRequest)
	call(admin, account, "provider", invalidZone, http.StatusServiceUnavailable)
	call("", account, "provider", zone, http.StatusUnauthorized)
	request(http.MethodPost, path, admin, account, "provider", `{"provider_type":"internal"}`, http.StatusBadRequest)
	request(http.MethodPost, path, admin, account, "provider", `{"name":"External business","zonity_id":"`+zone+`"}`, http.StatusBadRequest)
	request(http.MethodPost, path, admin, account, "provider", `{"provider_type":"internal","zonity_id":"`+zone+`","name":"Impersonated name"}`, http.StatusBadRequest)
	created := call(admin, account, "provider", zone, http.StatusCreated)
	var item provider.Provider
	if err := json.Unmarshal(created.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item.ID == external.ID || item.ProviderType != "internal" || item.Name != "Terrace Commons Administration" ||
		item.Description != "" || len(item.ManagedZonities) != 1 ||
		item.ManagedZonities[0] != (provider.ManagedZonity{ID: zone, Name: "Terrace Commons"}) {
		t.Fatalf("created provider lacks verified identity: %+v", item)
	}
	retried := call(admin, account, "provider", zone, http.StatusOK)
	if !strings.Contains(retried.Body.String(), item.ID) {
		t.Fatalf("retry did not return the canonical provider: %s", retried.Body)
	}
	profilePath := "/api/provider/v1/provider/providers/" + item.ID
	request(http.MethodPatch, profilePath, admin, account, "provider", `{"name":"A different organization"}`, http.StatusConflict)
	request(http.MethodPatch, profilePath, admin, account, "provider", `{"description":"Residents' management team"}`, http.StatusOK)
	retried = call(admin, account, "provider", zone, http.StatusOK)
	if err := json.Unmarshal(retried.Body.Bytes(), &item); err != nil || item.Name != "Terrace Commons Administration" || item.Description != "Residents' management team" {
		t.Fatalf("claim retry changed the existing profile: %s (%v)", retried.Body, err)
	}
	call(staff, account, "provider", zone, http.StatusConflict)
	call(outsider, account, "provider", zone, http.StatusForbidden)
	first := eligible(admin, "provider", http.StatusOK, 0, "?latitude=12.9&longitude=77.6")
	second := eligible(admin, "provider", http.StatusOK, 1, "?latitude=12.9&longitude=77.6&offset=25")
	if first.NextOffset == nil || *first.NextOffset != 25 || second.PreviousOffset == nil || *second.PreviousOffset != 0 {
		t.Fatalf("claim filtering lost adjacent pages: %+v %+v", first, second)
	}
	eligible(staff, "provider", http.StatusOK, 0, "?latitude=12.9&longitude=77.6")
	var approvals int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM provider_audit_events
		WHERE action='provider.internal-claim.approved' AND provider_id=$1 AND actor_user_id=$2 AND object_id=$3`,
		item.ID, admin, zone).Scan(&approvals); err != nil || approvals != 1 {
		t.Fatalf("approval audit entries = %d, err = %v", approvals, err)
	}
	if _, err := store.AddMember(ctx, admin, item.ID, provider.AddMemberInput{UserID: staff, Role: "provider-operator"}); err != nil {
		t.Fatal(err)
	}
	call(staff, account, "provider", zone, http.StatusConflict)
	access, err := store.ResolveAccess(ctx, item.ID, staff)
	if err != nil || access.Role != "provider-operator" || access.ProviderType != "internal" ||
		len(access.ManagedZonities) != 1 || access.ManagedZonities[0] != item.ManagedZonities[0] {
		t.Fatalf("staff access projection: %+v %v", access, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE provider_providers SET active=false WHERE id=$1`, item.ID); err != nil {
		t.Fatal(err)
	}
	eligible(staff, "provider", http.StatusOK, 1, "?latitude=12.9&longitude=77.6")
	call(staff, account, "provider", zone, http.StatusCreated)
	staffBusiness, err := store.Create(ctx, staff, provider.CreateInput{Name: "Staff's own business", OperatorAccountID: account})
	if err != nil || staffBusiness.ProviderType != "external" {
		t.Fatalf("internal provider affiliation blocked external registration: %+v %v", staffBusiness, err)
	}
}

func TestConcurrentInternalProviderClaimsApproveOnce(t *testing.T) {
	const (
		account     = "operator-a"
		firstActor  = "11111111111111111111111111111111"
		secondActor = "22222222222222222222222222222222"
		zonityID    = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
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
	input := provider.InternalProviderInput{ZonityID: zonityID}
	zonity := provider.ManagedZonity{ID: zonityID, Name: strings.Repeat("ಜಲ", 60)}
	type result struct {
		item    provider.Provider
		created bool
		err     error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for _, actor := range []string{firstActor, secondActor} {
		go func() {
			<-start
			item, created, err := store.CreateInternalProvider(ctx, actor, account, input, zonity)
			results <- result{item, created, err}
		}()
	}
	close(start)
	approved, conflicts := 0, 0
	for range 2 {
		outcome := <-results
		switch {
		case outcome.err == nil && outcome.created:
			if outcome.item.Name != zonity.Name+" Administration" {
				t.Fatalf("unexpected generated name: %q", outcome.item.Name)
			}
			approved++
		case errors.Is(outcome.err, provider.ErrZonityClaimed):
			conflicts++
		default:
			t.Fatalf("unexpected claim outcome: %+v", outcome)
		}
	}
	if approved != 1 || conflicts != 1 {
		t.Fatalf("approved %d claims with %d conflicts, want one of each", approved, conflicts)
	}
}
