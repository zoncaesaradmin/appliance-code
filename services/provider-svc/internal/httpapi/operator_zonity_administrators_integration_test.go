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
		if r.URL.Path != identityOperatorZonitiesPath || r.Header.Get("X-Appliance-Internal-Auth") != key {
			t.Error("unexpected identity request")
			w.WriteHeader(http.StatusForbidden)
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
	call(http.MethodPut, "operator", account, create, http.StatusOK)
	call(http.MethodPut, "operator", account, create, http.StatusConflict)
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
	for user, want := range map[string]string{newAdmin: "provider-admin", staff: "provider-operator"} {
		access, err := store.ResolveAccess(ctx, old.ID, user)
		if err != nil || access.Role != want {
			t.Fatalf("expected %s after transfer: %+v (%v)", want, access, err)
		}
	}
	if _, err := store.AddMember(ctx, newAdmin, old.ID, provider.AddMemberInput{UserID: staff, Role: "provider-admin"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddMember(ctx, staff, old.ID, provider.AddMemberInput{UserID: newAdmin, Role: "provider-viewer"}); !errors.Is(err, provider.ErrPrimaryProviderAdmin) {
		t.Fatalf("primary administrator can be replaced through the ordinary staff editor: %v", err)
	}
}
