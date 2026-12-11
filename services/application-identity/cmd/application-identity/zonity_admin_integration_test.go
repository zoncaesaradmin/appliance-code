//go:build integration

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

func TestZonityManagementBootstrapHTTP(t *testing.T) {
	const (
		zone       = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
		admin      = "22222222222222222222222222222222"
		member     = "33333333333333333333333333333333"
		missing    = "44444444444444444444444444444444"
		account    = identity.DefaultOperatorAccountID
		foreign    = "another-operator-account"
		setupPath  = "/internal/v1/zonity-setup/initial-admin"
		verifyPath = "/internal/v1/zonity-admin-access"
	)
	ctx := t.Context()
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	if err := ensureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO identity_users (id,phone,created_at)
		VALUES ($1,'+19999990002',now()), ($2,'+19999990003',now())`, admin, member); err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewPostgresStore(db, []byte(strings.Repeat("r", 32)))
	if err != nil {
		t.Fatal(err)
	}
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/geodata/zones/"+zone {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(identity.Zone{
			ID: zone, Name: "Terrace Commons", ZoneType: identity.ZoneTypeResidential,
			OperatorAccountID: account, AccessScope: "platform_shared", Latitude: 12.9, Longitude: 77.6,
		})
	}))
	defer geo.Close()
	reader, err := identity.NewHTTPGeoZoneReader(geo.URL, []byte(strings.Repeat("g", 32)), geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	svc := identity.NewOnboardingService(store, "", nil)
	svc.SetGeoZoneReader(reader)
	setupKey, providerKey := strings.Repeat("s", 48), strings.Repeat("p", 48)
	handler := identity.HTTPHandler{Service: svc, ZonitySetupKey: setupKey, ProviderInternalKey: providerKey}

	setup := func(key, scope, role, owner, user string, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, setupPath, strings.NewReader(`{"zonity_id":"`+zone+`","application_user_id":"`+user+`"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Appliance-Internal-Auth", key)
		r.Header.Set("X-Appliance-Auth-Audience", "console")
		r.Header.Set("X-Appliance-Operator-User-ID", "bootstrap-admin")
		r.Header.Set("X-Appliance-Operator-Account-ID", owner)
		r.Header.Set("X-Appliance-Scopes", scope)
		r.Header.Set("X-Appliance-Roles", role)
		w := testdb.TraceHTTP(t, handler, r)
		if w.Code != want {
			t.Fatalf("bootstrap status=%d want=%d body=%s", w.Code, want, w.Body)
		}
	}
	verify := func(key, owner, user string, want int) {
		t.Helper()
		query := url.Values{"zonity_id": {zone}, "operator_account_id": {owner}, "application_user_id": {user}}
		r := httptest.NewRequest(http.MethodGet, verifyPath+"?"+query.Encode(), nil)
		r.Header.Set("X-Appliance-Internal-Auth", key)
		w := testdb.TraceHTTP(t, handler, r)
		if w.Code != want {
			t.Fatalf("verification status=%d want=%d body=%s", w.Code, want, w.Body)
		}
		if want == http.StatusOK && !strings.Contains(w.Body.String(), "Terrace Commons") {
			t.Fatalf("verification lost authoritative Zonity name: %s", w.Body)
		}
	}
	list := func(key, owner, user string, wantStatus, wantCount int, position ...string) {
		t.Helper()
		query := url.Values{"operator_account_id": {owner}, "application_user_id": {user}}
		if len(position) == 2 {
			query.Set("latitude", position[0])
			query.Set("longitude", position[1])
		}
		r := httptest.NewRequest(http.MethodGet, verifyPath+"/eligible-zonities?"+query.Encode(), nil)
		r.Header.Set("X-Appliance-Internal-Auth", key)
		w := testdb.TraceHTTP(t, handler, r)
		if w.Code != wantStatus {
			t.Fatalf("eligible status=%d want=%d body=%s", w.Code, wantStatus, w.Body)
		}
		if wantStatus == http.StatusOK {
			var result struct {
				Zonities []identity.Zone `json:"zonities"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Zonities == nil || len(result.Zonities) != wantCount {
				t.Fatalf("eligible zonities=%s want %d items: %v", w.Body, wantCount, err)
			}
		}
	}
	list(providerKey, account, admin, http.StatusOK, 0)
	list(setupKey, account, admin, http.StatusForbidden, 0)

	verify(providerKey, account, admin, http.StatusNotFound)
	setup(providerKey, "geo.write", "administrator", account, admin, http.StatusForbidden)
	setup(setupKey, "geo.read", "administrator", account, admin, http.StatusForbidden)
	setup(setupKey, "geo.write", "operator-member", account, admin, http.StatusForbidden)
	setup(setupKey, "geo.write", "operator-member,administrator-extra", account, admin, http.StatusForbidden)
	setup(setupKey, "geo.write", "administrator", account, missing, http.StatusNotFound)
	setup(setupKey, "geo.write", "administrator", foreign, admin, http.StatusNotFound)
	setup(setupKey, "geo.write", "administrator", account, admin, http.StatusOK)
	setup(setupKey, "geo.write", "administrator", account, admin, http.StatusOK)
	setup(setupKey, "geo.write", "administrator", account, member, http.StatusConflict)
	verify(setupKey, account, admin, http.StatusForbidden)
	verify(providerKey, foreign, admin, http.StatusNotFound)
	verify(providerKey, account, member, http.StatusNotFound)
	verify(providerKey, account, admin, http.StatusOK)
	list(providerKey, account, admin, http.StatusOK, 1)
	list(providerKey, account, admin, http.StatusOK, 1, "12.89", "77.60")
	list(providerKey, account, admin, http.StatusOK, 0, "0", "0")
	list(providerKey, account, admin, http.StatusBadRequest, 0, "91", "77.60")
	list(providerKey, foreign, admin, http.StatusOK, 0)

	join, err := store.CreateZoneJoinRequest(ctx, member, account, zone, identity.MembershipTypeResident, 12.9, 77.6, time.Now())
	if err != nil || join.Status != "approved" || join.ApprovalMode != "auto_no_admin" {
		t.Fatalf("management bootstrap changed customer join policy: join=%+v err=%v", join, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE identity_users SET onboarding_state='suspended' WHERE id=$1`, admin); err != nil {
		t.Fatal(err)
	}
	verify(providerKey, account, admin, http.StatusNotFound)
	if _, err := db.ExecContext(ctx, `UPDATE identity_users SET onboarding_state='identified' WHERE id=$1`, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE identity_zonity_management_admins SET status='revoked' WHERE zone_id=$1`, zone); err != nil {
		t.Fatal(err)
	}
	verify(providerKey, account, admin, http.StatusNotFound)
	setup(setupKey, "geo.write", "administrator", account, admin, http.StatusConflict)
	list(providerKey, account, admin, http.StatusOK, 0)
}
