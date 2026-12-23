//go:build integration

package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/provider-svc/internal/provider"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestProviderHTTPContract(t *testing.T) {
	db := testdb.Start(t).Open(t, "")
	if err := provider.EnsureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store, err := provider.NewPostgresStore(db)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Handler{Store: store, InternalAuth: strings.Repeat("s", 48)})
	if err != nil {
		t.Fatal(err)
	}
	const actor = "11111111111111111111111111111111"
	request := func(method, path, body, audience string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://provider.example.test")
		r.Header.Set("X-Appliance-Operator-User-ID", actor)
		r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		r.Header.Set("X-Appliance-Auth-Audience", audience)
		r.Header.Set("X-Appliance-Scopes", "providers.manage")
		r.Header.Set("X-Request-ID", "provider-contract")
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w
	}
	const root = "/api/provider/v1/provider"
	request("GET", "/api/provider/v1/release", "", "provider", 200)
	request("POST", root+"/providers", `{"name":"Example"}`, "customer", 403)
	w := request("POST", root+"/providers", `{"name":"Example"}`, "provider", 201)
	var created provider.Provider
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	profile := root + "/providers/" + created.ID
	request("POST", root+"/providers", `{"name":"Duplicate"}`, "provider", 409)
	for _, path := range []string{root + "/me", root + "/providers", profile, profile + "/users", root + "/tools", profile + "/tools"} {
		request("GET", path, "", "provider", 200)
		request("GET", path, "", "customer", 403)
	}
	request("PATCH", profile, `{"name":"Renamed"}`, "provider", 200)
	settingsBody := `{"zonities":{"search":{"latitude":0,"longitude":77.71,"radius_km":20}}}`
	settingsPath := profile + "/settings"
	request("GET", settingsPath, "", "customer", 403)
	request("PATCH", settingsPath, settingsBody, "customer", 403)
	request("PATCH", settingsPath, `{"zonities":{"search":{"longitude":77.71,"radius_km":20}}}`, "provider", 400)
	request("PATCH", settingsPath, strings.Replace(settingsBody, `"radius_km":20`, `"radius_km":101`, 1), "provider", 400)
	request("PATCH", settingsPath, settingsBody, "provider", 200)
	for _, path := range []string{settingsPath, root + "/me"} {
		w := request("GET", path, "", "provider", 200)
		if !strings.Contains(w.Body.String(), settingsBody) {
			t.Fatalf("settings not returned from %s: %s", path, w.Body)
		}
	}
	businessSettings := `{"business":{"time_zone":"Europe/London"}}`
	request("PATCH", settingsPath, `{"business":{"time_zone":"Europe/Unknown"}}`, "provider", 400)
	request("PATCH", settingsPath, businessSettings, "provider", 200)
	w = request("GET", settingsPath, "", "provider", 200)
	if !strings.Contains(w.Body.String(), `"time_zone":"Europe/London"`) || !strings.Contains(w.Body.String(), `"radius_km":20`) {
		t.Fatalf("business time zone and serving radius must both survive the partial settings update: %s", w.Body)
	}
	for _, media := range []string{"", "text/plain"} {
		r := httptest.NewRequest("PATCH", profile, strings.NewReader(`{"name":"Wrong media"}`))
		r.Header.Set("X-Appliance-Operator-User-ID", actor)
		r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		r.Header.Set("X-Appliance-Auth-Audience", "provider")
		if media != "" {
			r.Header.Set("Content-Type", media)
		}
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != 415 {
			t.Fatalf("media %q: %d %s", media, w.Code, w.Body)
		}
	}
	request("PATCH", profile, `{"name":"Rejected"}`, "customer", 403)
	request("PATCH", profile, `{"name":""}`, "provider", 400)
	request("POST", profile+"/users", `{"user_id":"22222222222222222222222222222222","role":"provider-viewer"}`, "provider", 201)
	viewerPatch := httptest.NewRequest("PATCH", settingsPath, strings.NewReader(settingsBody))
	viewerPatch.Header.Set("Content-Type", "application/json")
	viewerPatch.Header.Set("X-Appliance-Auth-Audience", "provider")
	viewerPatch.Header.Set("X-Appliance-Operator-User-ID", "22222222222222222222222222222222")
	if w := testdb.TraceHTTP(t, h, viewerPatch); w.Code != 403 {
		t.Fatalf("viewer changed provider settings: %d %s", w.Code, w.Body)
	}
	request("POST", profile+"/users", `{"user_id":"22222222222222222222222222222222","role":"provider-admin"}`, "customer", 403)
	request("POST", profile+"/users", `{"user_id":"11111111111111111111111111111111","role":"provider-viewer"}`, "provider", 409)
	request("PATCH", profile+"/tools/service-planning", `{"enabled":true}`, "provider", 200)
	request("PATCH", profile+"/tools/service-planning", `{"enabled":false}`, "customer", 403)
	request("PATCH", profile+"/tools/service-planning", `{}`, "provider", 400)
	request("GET", "/api/operator/v1/providers", "", "operator", 200)
	request("GET", "/api/operator/v1/providers", "", "provider", 403)
	for _, authorized := range []bool{true, false} {
		r := httptest.NewRequest("GET", "/internal/v1/providers/"+created.ID+"?actor_id="+actor, nil)
		want := 403
		if authorized {
			r.Header.Set("X-Appliance-Internal-Auth", strings.Repeat("s", 48))
			want = 200
		}
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != want {
			t.Fatalf("private provider access: %d %s", w.Code, w.Body)
		}
		if authorized && (!strings.Contains(w.Body.String(), `"time_zone":"Europe/London"`) || !strings.Contains(w.Body.String(), `"radius_km":20`)) {
			t.Fatalf("private provider access did not return business and search settings: %s", w.Body)
		}
	}
	var storedName string
	if err := db.QueryRowContext(t.Context(), `SELECT name FROM provider_providers WHERE id=$1`, created.ID).Scan(&storedName); err != nil || storedName != "Renamed" {
		t.Fatalf("profile mutation not persisted: %q %v", storedName, err)
	}
}
