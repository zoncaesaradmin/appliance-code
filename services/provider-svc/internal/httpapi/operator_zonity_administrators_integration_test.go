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

func TestOperatorAssignsAndTransfersZonityAdministrator(t *testing.T) {
	const (
		account      = "operator-a"
		operator     = "11111111-1111-4111-8111-111111111111"
		firstAdmin   = "22222222222222222222222222222222"
		newAdmin     = "33333333333333333333333333333333"
		staff        = "44444444444444444444444444444444"
		secondAdmin  = "55555555555555555555555555555555"
		thirdAdmin   = "66666666666666666666666666666666"
		extraAdmin   = "77777777777777777777777777777777"
		nonmember    = "88888888888888888888888888888888"
		zonityID     = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
		claimedID    = "44444444-4444-4444-4444-444444444444"
		externalPath = "/api/operator/v1/providers/zonity-administrators"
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
	key := strings.Repeat("p", 48)
	unclaimed := provider.ManagedZonity{ID: zonityID, Name: "Terrace Commons"}
	claimed := provider.ManagedZonity{ID: claimedID, Name: "Park Court"}
	old, _, err := store.CreateInternalProvider(ctx, firstAdmin, account, provider.InternalProviderInput{ZonityID: claimedID}, claimed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddMember(ctx, firstAdmin, old.ID, provider.AddMemberInput{UserID: staff, Role: "provider-operator"}); err != nil {
		t.Fatal(err)
	}
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Appliance-Internal-Auth") != key {
			t.Error("unexpected identity request")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path == "/internal/v1/provider-zonities" && r.Method == http.MethodGet {
			query := r.URL.Query()
			if query.Get("operator_account_id") != account || query.Get("zonity_id") != claimed.ID {
				t.Error("incorrect membership lookup scope")
				http.NotFound(w, r)
				return
			}
			if query.Get("application_user_id") == nonmember {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			_ = json.NewEncoder(w).Encode(claimed)
			return
		}
		if r.URL.Path != identityOperatorZonitiesPath {
			t.Errorf("unexpected identity path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodGet {
			zones := []provider.ManagedZonity{}
			if r.URL.Query().Get("operator_account_id") == account {
				zones = append(zones, unclaimed, claimed)
			}
			_ = json.NewEncoder(w).Encode(eligibleZonityPage{Zonities: zones})
			return
		}
		var input map[string]string
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		zone := unclaimed
		if input["zonity_id"] == claimedID {
			zone = claimed
		}
		if input["operator_account_id"] != account || input["zonity_id"] != zone.ID {
			http.NotFound(w, r)
			return
		}
		if input["phone"] == "+19999990008" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		user := firstAdmin
		if input["phone"] == "+19999990003" {
			user = newAdmin
		}
		_ = json.NewEncoder(w).Encode(resolvedZonityAdministrator{Zonity: zone, UserID: user})
	}))
	defer identity.Close()
	catalog, err := NewHTTPProviderZonityCatalog(identity.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Handler{Store: store, InternalAuth: key, ZonityCatalog: catalog})
	if err != nil {
		t.Fatal(err)
	}

	call := func(method, audience, scope string, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, externalPath, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Appliance-Auth-Audience", audience)
		r.Header.Set("X-Appliance-Scopes", "providers.manage")
		r.Header.Set("X-Appliance-Operator-User-ID", operator)
		r.Header.Set("X-Appliance-Operator-Account-ID", scope)
		response := testdb.TraceHTTP(t, h, r)
		if response.Code != want {
			t.Fatalf("%s: status %d, want %d: %s", method, response.Code, want, response.Body)
		}
		return response
	}
	body := func(zoneID, number, revision string) string {
		return `{"zonity_id":"` + zoneID + `","phone":"` + number + `","revision":"` + revision + `"}`
	}
	call(http.MethodGet, "provider", account, "", http.StatusForbidden)
	call(http.MethodPut, "provider", account, body(zonityID, "+19999990002", "unassigned"), http.StatusForbidden)
	call(http.MethodPut, "operator", "other-account", body(zonityID, "+19999990002", "unassigned"), http.StatusNotFound)
	response := call(http.MethodGet, "operator", account, "", http.StatusOK)
	var page struct {
		Zonities []provider.ZonityAdministrator `json:"zonities"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || len(page.Zonities) != 2 {
		t.Fatalf("unexpected administrator list: %s (%v)", response.Body, err)
	}
	create := body(zonityID, "+19999990002", page.Zonities[0].Revision)
	rejected := call(http.MethodPut, "operator", account, body(zonityID, "+19999990008", page.Zonities[0].Revision), http.StatusForbidden)
	if !strings.Contains(rejected.Body.String(), "zonity_membership_required") {
		t.Fatalf("operator assignment lacked membership guidance: %s", rejected.Body)
	}
	call(http.MethodPut, "operator", account, create, http.StatusOK)
	call(http.MethodPut, "operator", account, create, http.StatusConflict)

	postStaff := func(actor, user, role string) *httptest.ResponseRecorder {
		t.Helper()
		path := "/api/provider/v1/provider/providers/" + old.ID + "/users"
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"user_id":"`+user+`","role":"`+role+`"}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Appliance-Auth-Audience", "provider")
		request.Header.Set("X-Appliance-Operator-User-ID", actor)
		return testdb.TraceHTTP(t, h, request)
	}
	addStaff := func(actor, user, role string, want int) string {
		t.Helper()
		recorder := postStaff(actor, user, role)
		if recorder.Code != want {
			t.Fatalf("staff status=%d want=%d: %s", recorder.Code, want, recorder.Body)
		}
		return recorder.Body.String()
	}
	addStaff(staff, secondAdmin, "provider-admin", http.StatusForbidden)
	if problem := addStaff(firstAdmin, nonmember, "provider-admin", http.StatusForbidden); !strings.Contains(problem, "zonity_membership_required") {
		t.Fatalf("staff promotion lacked membership guidance: %s", problem)
	}
	addStaff(firstAdmin, secondAdmin, "provider-admin", http.StatusCreated)
	addStaff(firstAdmin, thirdAdmin, "provider-admin", http.StatusCreated)
	addStaff(firstAdmin, secondAdmin, "provider-admin", http.StatusCreated)
	if problem := addStaff(firstAdmin, extraAdmin, "provider-admin", http.StatusConflict); !strings.Contains(problem, "internal_admin_limit") {
		t.Fatalf("fourth administrator conflict lacked limit: %s", problem)
	}
	call(http.MethodPut, "operator", account, body(claimedID, "+19999990008", page.Zonities[1].Revision), http.StatusForbidden)
	transfer := body(claimedID, "+19999990003", page.Zonities[1].Revision)
	response = call(http.MethodPut, "operator", account, transfer, http.StatusOK)
	var saved provider.ZonityAdministrator
	if err := json.Unmarshal(response.Body.Bytes(), &saved); err != nil || saved.ProviderName != old.Name || saved.Revision == page.Zonities[1].Revision {
		t.Fatalf("transfer changed or failed to revise the wrong record: %s (%v)", response.Body, err)
	}
	call(http.MethodPut, "operator", account, transfer, http.StatusConflict)
	call(http.MethodPut, "operator", account, body(claimedID, "+19999990003", saved.Revision), http.StatusOK)

	created, err := store.List(ctx, firstAdmin)
	if err != nil || len(created) != 1 || created[0].Name != "Terrace Commons Administration" {
		t.Fatalf("first assignment did not leave the correct role and provider: %+v (%v)", created, err)
	}
	if _, err := store.ResolveAccess(ctx, old.ID, firstAdmin); !errors.Is(err, provider.ErrForbidden) {
		t.Fatalf("outgoing administrator retained provider access: %v", err)
	}
	for user, want := range map[string]string{newAdmin: "provider-admin", secondAdmin: "provider-admin", thirdAdmin: "provider-admin", staff: "provider-operator"} {
		access, err := store.ResolveAccess(ctx, old.ID, user)
		if err != nil || access.Role != want {
			t.Fatalf("expected %s after transfer: %+v (%v)", want, access, err)
		}
	}
	if problem := addStaff(secondAdmin, newAdmin, "provider-viewer", http.StatusConflict); !strings.Contains(problem, "primary_provider_administrator") {
		t.Fatalf("primary administrator demotion lacked guidance: %s", problem)
	}
	addStaff(newAdmin, secondAdmin, "provider-viewer", http.StatusCreated)
	results := make(chan int, 2)
	for _, candidate := range []string{extraAdmin, secondAdmin} {
		go func() {
			results <- postStaff(newAdmin, candidate, "provider-admin").Code
		}()
	}
	counts := map[int]int{}
	for range 2 {
		counts[<-results]++
	}
	if counts[http.StatusCreated] != 1 || counts[http.StatusConflict] != 1 {
		t.Fatalf("only one concurrent promotion should fill the last slot: %v", counts)
	}
}
