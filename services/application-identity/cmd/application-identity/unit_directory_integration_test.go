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

func TestZonityUnitDirectory(t *testing.T) {
	const (
		account = identity.DefaultOperatorAccountID
		zone    = "c6caf001-d28a-43bd-83d4-c2cc55318492"
		admin   = "11111111111111111111111111111111"
		member  = "22222222222222222222222222222222"
		origin  = "https://app.fixture"
	)
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("p", 48)
	store, err := identity.NewPostgresStore(db, []byte(key))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureZoneReference(t.Context(), account, zone, "residential"); err != nil {
		t.Fatal(err)
	}
	seed := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	seed(`INSERT INTO identity_users(id,phone,created_at) VALUES ($1,'+19999990001',now()), ($2,'+19999990002',now())`, admin, member)
	seed(`INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at)
		VALUES ($1,$3,$4,'active',now()), ($2,$3,$4,'active',now())`, admin, member, account, zone)
	seed(`INSERT INTO identity_work_enrollments(user_id,work_type) VALUES ($1,'office'), ($2,'office')`, admin, member)
	seed(`INSERT INTO identity_offices(operator_account_id,zonity_id) VALUES ($1,$2)`, account, zone)
	seed(`INSERT INTO identity_office_assignments(operator_account_id,zonity_id,user_id,role)
		VALUES ($1,$2,$3,'admin'), ($1,$2,$4,'staff')`, account, zone, admin, member)

	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		audience, channel := "customer", "customer-web"
		if cookie, err := r.Cookie(identity.ProviderSessionCookieName); err == nil {
			user, audience, channel = cookie.Value, "provider", "provider-web"
		}
		if user == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(identity.Principal{ApplicationUserID: user, OperatorAccountID: account,
			Audience: audience, ChannelID: channel, AuthMethod: "mobile_otp"})
	}))
	defer auth.Close()
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/geodata/zones/"+zone {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": zone, "name": "Standalone Building", "operator_account_id": account,
			"zone_type": "residential", "latitude": 12.9, "longitude": 77.6,
		})
	}))
	defer geo.Close()
	reader, err := identity.NewHTTPGeoZoneReader(geo.URL, []byte(key), geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewOnboardingService(store, origin, identity.HTTPPrincipalResolver{URL: auth.URL, Client: auth.Client()})
	service.SetGeoZoneReader(reader)
	h := identity.HTTPHandler{Service: service, AllowedOrigin: origin, ProviderAllowedOrigin: origin,
		ProviderInternalKey: key, AuthServiceURL: auth.URL, AuthClient: auth.Client()}
	internal := "/internal/v1/provider-zonities/unit-directory?zonity_id=" + zone + "&operator_account_id=" + account + "&actor_id=operator"
	office := "/api/provider/v1/office/unit-directory?zonity_id=" + zone
	customer := "/api/app/v1/onboarding/units?zonity_id=" + zone

	call := func(method, path, user, body string, expected int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		switch {
		case user == "operator":
			r.Header.Set("X-Appliance-Internal-Auth", key)
		case user != "" && strings.HasPrefix(path, "/api/provider/"):
			r.AddCookie(&http.Cookie{Name: identity.ProviderSessionCookieName, Value: user})
		case user != "":
			r.AddCookie(&http.Cookie{Name: identity.SessionCookieName, Value: user})
		}
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != expected {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, expected, w.Body)
		}
		return w.Body.Bytes()
	}
	const first = `{"revision":0,"layout":"apartment","premises":[{"code":"","units":[{"portion":"001"}]}]}`
	call("GET", internal, "", "", 403)
	call("GET", internal, "operator", "", 200)
	call("PATCH", internal, "", first, 403)
	published := call("PATCH", internal, "operator", first, 200)
	if !strings.Contains(string(published), `"code":"SB"`) || !strings.Contains(string(published), `"name":"SB-001"`) {
		t.Fatalf("unnamed building did not receive its published unit name: %s", published)
	}
	call("PATCH", internal, "operator", first, 409)
	call("GET", office, member, "", 403)
	call("GET", office, admin, "", 200)
	call("PATCH", office, member, first, 403)
	call("GET", customer, "", "", 401)
	var pick struct {
		Units []struct{ ID, Name string }
	}
	choices := call("GET", customer, member, "", 200)
	if err := json.Unmarshal(choices, &pick); err != nil {
		t.Fatal(err)
	}
	if len(pick.Units) != 1 || pick.Units[0].Name != "SB-001" || strings.Contains(string(choices), `"premises"`) || strings.Contains(string(choices), `"portion"`) {
		t.Fatalf("wrong member picker choices: %+v", pick)
	}
	id := pick.Units[0].ID
	link := `{"unit_id":"` + id + `"}`
	call("PUT", customer, member, `{"unit_id":"another-unit"}`, 409)
	if saved := string(call("PUT", customer, member, link, 200)); !strings.Contains(saved, `"name":"SB-001"`) {
		t.Fatalf("saved selection did not return its complete name: %s", saved)
	}
	if memberships := string(call("GET", "/api/app/v1/onboarding/memberships", member, "", 200)); !strings.Contains(memberships, `"has_unit_directory":true`) || !strings.Contains(memberships, `"unit_name":"SB-001"`) {
		t.Fatalf("saved unit name not available in My Zonities: %s", memberships)
	}
	// Rename the unit while retaining its ID and distinguishing it from a unit in the new building.
	added := strings.Replace(string(published), `"portion":"001","name":"SB-001"}]}]}`, `"portion":"01A"}]},{"code":"B","label":"Block B","units":[{"portion":"01A"}]}]}`, 1)
	updated := call("PATCH", office, admin, added, 200)
	if !strings.Contains(string(updated), `"name":"SB-01A"`) || !strings.Contains(string(updated), `"name":"B-01A"`) {
		t.Fatalf("building prefixes were lost: %s", updated)
	}
	if result := string(call("GET", customer, member, "", 200)); !strings.Contains(result, `"selected":{"id":"`+id+`","name":"SB-01A"`) || !strings.Contains(result, `"name":"B-01A"`) {
		t.Fatalf("selection did not survive renaming: %s", result)
	}
	if memberships := string(call("GET", "/api/app/v1/onboarding/memberships", member, "", 200)); !strings.Contains(memberships, `"unit_name":"SB-01A"`) {
		t.Fatalf("renamed unit name not available in My Zonities: %s", memberships)
	}
	retired := strings.Replace(string(updated), `"id":"`+id+`","portion":"01A"`, `"id":"`+id+`","portion":"01A","retired":true`, 1)
	call("PATCH", office, admin, retired, 200)
	call("PUT", customer, member, link, 409)
	seed(`UPDATE identity_zone_memberships SET status='revoked' WHERE user_id=$1`, member)
	call("GET", customer, member, "", 403)
	call("PUT", customer, member, link, 403)
}
