//go:build integration

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

func TestOperatorZonityAdministratorPhoneIdentity(t *testing.T) {
	const (
		account   = identity.DefaultOperatorAccountID
		phone     = "+19999990101"
		memberID  = "11111111111111111111111111111111"
		zonityID  = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
		otherID   = "55555555-5555-5555-5555-555555555555"
		foreignID = "44444444-4444-4444-4444-444444444444"
		path      = "/internal/v1/provider-zonities/operator"
	)
	ctx := t.Context()
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	if err := ensureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewPostgresStore(db, []byte(strings.Repeat("i", 32)))
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("g", 40)
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Application-Operator-Account-ID") != account {
			t.Error("wrong operator scope for Geo")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		zone := identity.Zone{ID: zonityID, Name: "Terrace Commons", OperatorAccountID: account, ZoneType: identity.ZoneTypeResidential}
		switch r.URL.Path {
		case "/internal/v1/geodata/zones/search":
			if q := r.URL.Query(); q.Get("owned_only") != "true" || q.Get("q") != "Terrace" {
				t.Errorf("unexpected Geo lookup: %s", r.URL)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"zonities": []map[string]string{{"id": zonityID, "name": zone.Name}}, "total": 1})
		case "/internal/v1/geodata/zones/" + zonityID:
			_ = json.NewEncoder(w).Encode(zone)
		case "/internal/v1/geodata/zones/" + foreignID:
			zone.ID, zone.OperatorAccountID, zone.AccessScope = foreignID, "other-account", "platform_shared"
			_ = json.NewEncoder(w).Encode(zone)
		default:
			http.NotFound(w, r)
		}
	}))
	defer geo.Close()
	reader, err := identity.NewHTTPGeoZoneReader(geo.URL, []byte(key), geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewOnboardingService(store, "", nil)
	service.SetGeoZoneReader(reader)
	h := identity.HTTPHandler{Service: service, ProviderInternalKey: key}
	call := func(method, endpoint, token, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, endpoint, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Appliance-Internal-Auth", token)
		response := testdb.TraceHTTP(t, h, r)
		if response.Code != want {
			t.Fatalf("%s: got %d want %d: %s", method, response.Code, want, response.Body)
		}
		return response
	}
	body := func(id string) string {
		return `{"operator_account_id":"` + account + `","zonity_id":"` + id + `","phone":"` + phone + `"}`
	}
	searchURL := path + "?operator_account_id=" + account + "&q=Terrace"
	call(http.MethodGet, searchURL, "", "", http.StatusForbidden)
	call(http.MethodGet, searchURL, key, "", http.StatusOK)
	call(http.MethodPost, path, "", body(zonityID), http.StatusForbidden)
	call(http.MethodPost, path, key, body(foreignID), http.StatusNotFound)
	call(http.MethodPost, path, key, body(zonityID), http.StatusUnprocessableEntity)
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM identity_users WHERE phone=$1`, phone).Scan(&count); err != nil || count != 0 {
		t.Fatalf("a rejected assignment reserved a phone: %d %v", count, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO identity_users (id, phone, created_at) VALUES ($1,$2,now())`, memberID, phone); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO identity_zones (id, operator_account_id, created_at) VALUES ($1,$3,now()),($2,$3,now())`, zonityID, otherID, account); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO identity_zone_join_requests
		(user_id,operator_account_id,zone_id,status,approval_mode,requested_at) VALUES ($1,$2,$3,'pending','admin_review',now())`, memberID, account, zonityID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO identity_zone_memberships
		(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES
		($1,$2,$3,'active',now(),'resident'),($1,$2,$4,'revoked',now(),'non_resident')`, memberID, account, otherID, zonityID); err != nil {
		t.Fatal(err)
	}
	claimURL := "/internal/v1/provider-zonities?operator_account_id=" + account + "&zonity_id=" + zonityID + "&application_user_id=" + memberID
	call(http.MethodGet, claimURL, key, "", http.StatusUnprocessableEntity)
	call(http.MethodPost, path, key, body(zonityID), http.StatusUnprocessableEntity)
	if _, err := db.ExecContext(ctx, `UPDATE identity_zone_memberships SET status='active' WHERE user_id=$1 AND zone_id=$2`, memberID, zonityID); err != nil {
		t.Fatal(err)
	}
	call(http.MethodGet, claimURL, key, "", http.StatusOK)
	first := call(http.MethodPost, path, key, body(zonityID), http.StatusOK)
	retry := call(http.MethodPost, path, key, body(zonityID), http.StatusOK)
	if retry.Body.String() != first.Body.String() {
		t.Fatal("phone resolved to a different identity on retry")
	}
	var result struct {
		UserID string `json:"application_user_id"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil || result.UserID != memberID {
		t.Fatalf("phone identity was not resolved: %s %v", first.Body, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM identity_sessions WHERE user_id=$1`, result.UserID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("operator assignment created a login session: %d %v", count, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE identity_users SET onboarding_state='suspended' WHERE id=$1`, result.UserID); err != nil {
		t.Fatal(err)
	}
	call(http.MethodPost, path, key, body(zonityID), http.StatusConflict)
}
