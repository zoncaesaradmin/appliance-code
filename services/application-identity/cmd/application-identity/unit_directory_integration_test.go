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
		account  = identity.DefaultOperatorAccountID
		zone     = "c6caf001-d28a-43bd-83d4-c2cc55318492"
		admin    = "11111111111111111111111111111111"
		member   = "22222222222222222222222222222222"
		claimant = "33333333333333333333333333333333"
		origin   = "https://app.fixture"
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
	seed(`INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type)
		VALUES ($1,$3,$4,'active',now(),'resident'), ($2,$3,$4,'active',now(),'resident')`, admin, member, account, zone)
	seed(`INSERT INTO identity_users(id,phone,created_at) VALUES ($1,'+19999990003',now())`, claimant)
	seed(`INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES($1,$2,$3,'active',now(),'resident')`, claimant, account, zone)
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
		if r.URL.Path != "/api/v1/geo/zones/"+zone {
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
	workflows := "/api/app/v1/onboarding/workflows?zonity_id=" + zone
	parentWorkflows := "/api/provider/v1/office/workflows?zonity_id=" + zone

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
	link := `{"request_id":"member-first-occupancy","kind":"unit-membership","unit_id":"` + id + `"}`
	call("POST", workflows, member, `{"request_id":"invalid-unit","kind":"unit-membership","unit_id":"another-unit"}`, 409)
	if saved := string(call("POST", workflows, member, link, 200)); !strings.Contains(saved, `"activation":"effective"`) {
		t.Fatalf("saved selection did not return its complete name: %s", saved)
	}
	call("GET", workflows, "", "", 401)
	call("GET", workflows, member, "", 200)
	call("GET", parentWorkflows, member, "", 403)
	call("GET", parentWorkflows, admin, "", 200)
	// The first owner and first eligible Unit Admin can bootstrap. The
	// second owner and administrator must be reviewed in distinct audiences.
	call("POST", workflows, admin, `{"association":{"request_id":"admin-unit-selection","unit_id":"`+id+`","relationship":"occupying_owner","request_unit_admin":true}}`, 200)
	var ownership struct {
		Workflows []identity.WorkflowView `json:"workflows"`
	}
	if err := json.Unmarshal(call("POST", workflows, member, `{"request_id":"member-owner","kind":"unit-ownership-claim","unit_id":"`+id+`"}`, 200), &ownership); err != nil || len(ownership.Workflows) != 1 || ownership.Workflows[0].Status != "pending" {
		t.Fatalf("additional ownership: %+v %v", ownership, err)
	}
	reviewBody := func(w identity.WorkflowView) string {
		body, _ := json.Marshal(map[string]any{"scope": w.Scope, "request_id": w.ID, "decision": map[string]any{"status": "approved", "version": w.Version}})
		return string(body)
	}
	var visible struct {
		Workflows []identity.WorkflowView `json:"workflows"`
	}
	if err := json.Unmarshal(call("GET", workflows, admin, "", 200), &visible); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range visible.Workflows {
		if w.ID == ownership.Workflows[0].ID {
			found = true
			if w.TargetID != "" || !w.CanSubmitEvidence || w.CanReview {
				t.Fatalf("owner-only view leaked authority: %+v", w)
			}
		}
	}
	if !found {
		t.Fatal("owner cannot see scoped competing claim")
	}
	transition := func(kind, reason string, w identity.WorkflowView) string {
		data, _ := json.Marshal(map[string]any{"kind": kind, "reference_id": w.ID, "version": w.Version, "reason": reason})
		return string(data)
	}
	call("POST", parentWorkflows, member, transition("reevaluate-policy", "Recheck", ownership.Workflows[0]), 403)
	if err := json.Unmarshal(call("POST", workflows, admin, transition("endorse-ownership", "Confirmed co-owner", ownership.Workflows[0]), 200), &ownership); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(call("POST", parentWorkflows, admin, transition("reevaluate-policy", "Recheck", ownership.Workflows[0]), 200), &ownership); err != nil {
		t.Fatal(err)
	}
	call("PATCH", workflows, admin, reviewBody(ownership.Workflows[0]), 403)
	call("PATCH", parentWorkflows, member, reviewBody(ownership.Workflows[0]), 403)
	call("PATCH", parentWorkflows, admin, reviewBody(ownership.Workflows[0]), 200)
	var appointment struct {
		Workflows []identity.WorkflowView `json:"workflows"`
	}
	if err := json.Unmarshal(call("POST", workflows, member, `{"request_id":"member-admin","kind":"unit-admin-appointment","unit_id":"`+id+`"}`, 200), &appointment); err != nil || len(appointment.Workflows) != 1 || appointment.Workflows[0].Status != "pending" {
		t.Fatalf("additional admin: %+v %v", appointment, err)
	}
	call("PATCH", workflows, member, reviewBody(appointment.Workflows[0]), 403)
	call("PATCH", workflows, admin, reviewBody(appointment.Workflows[0]), 200)
	// E-16: Unit Admin has no directory publication authority.
	call("PATCH", office, member, first, 403)
	// O-23: pending ownership follows stable ID through rename, then closes on retirement.
	var pendingOwner struct {
		Workflows []identity.WorkflowView `json:"workflows"`
	}
	if err = json.Unmarshal(call("POST", workflows, claimant, `{"request_id":"pending-owner-retirement","kind":"unit-ownership-claim","unit_id":"`+id+`"}`, 200), &pendingOwner); err != nil || len(pendingOwner.Workflows) != 1 || pendingOwner.Workflows[0].Status != "pending" {
		t.Fatalf("pending owner: %+v %v", pendingOwner, err)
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
	call("PATCH", parentWorkflows, admin, reviewBody(pendingOwner.Workflows[0]), 409)
	var closed int
	if err = db.QueryRow(`SELECT count(*) FROM approval_workflows WHERE id=$1 AND activation='closed'`, pendingOwner.Workflows[0].ID).Scan(&closed); err != nil || closed != 1 {
		t.Fatalf("retirement did not close pending claim %d %v", closed, err)
	}
	call("POST", workflows, member, link, 409)
	// Generate 300 prefixes through a read-only preview, then publish from the
	// Admin workspace and add a resident-reported portion through the same editor.
	var draft map[string]any
	if err = json.Unmarshal(call("GET", internal, "operator", "", 200), &draft); err != nil {
		t.Fatal(err)
	}
	revision := draft["revision"]
	draft["suffix_format"] = "numeric"
	draft["preview"] = true
	draft["generate"] = map[string]any{"prefix_ranges": []map[string]string{{"from": "1", "to": "300"}}, "suffix_ranges": []map[string]string{{"from": "001", "to": "001"}}}
	wire := func(v any) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	if err = json.Unmarshal(call("PATCH", internal, "operator", wire(draft), 200), &draft); err != nil {
		t.Fatal(err)
	}
	// Decode into a fresh map because omitted transient fields must not survive.
	delete(draft, "preview")
	delete(draft, "generate")
	if draft["revision"] != revision || len(draft["premises"].([]any)) != 302 {
		t.Fatal("preview invalid")
	}
	var untouched map[string]any
	_ = json.Unmarshal(call("GET", internal, "operator", "", 200), &untouched)
	if untouched["revision"] != revision || len(untouched["premises"].([]any)) != 2 {
		t.Fatal("preview mutated published data")
	}
	for _, entry := range draft["premises"].([]any) {
		p := entry.(map[string]any)
		if p["code"] == "10" {
			p["units"] = []any{}
			draft["excluded"] = []map[string]string{{"prefix": "10", "suffix": "001"}}
		}
	}
	call("PATCH", office, member, wire(draft), 403)
	call("PATCH", office, admin, wire(draft), 200)
	var page struct {
		Units []struct{ ID, Name string }
		Total int
	}
	if err = json.Unmarshal(call("GET", customer+"&prefix=295&limit=1", member, "", 200), &page); err != nil || page.Total != 1 || len(page.Units) != 1 || page.Units[0].Name != "295-001" {
		t.Fatalf("paged directory: %+v %v", page, err)
	}
	if existing := string(call("POST", customer, member, `{"prefix":"295","suffix":"1"}`, 200)); !strings.Contains(existing, `"name":"295-001"`) {
		t.Fatalf("canonical report existing: %s", existing)
	}
	call("POST", customer, member, `{"prefix":"9999","suffix":"002"}`, 400)
	call("POST", customer, member, `{"prefix":"295","suffix":"G02"}`, 400)
	for i := 0; i < 2; i++ {
		if result := string(call("POST", customer, member, `{"prefix":"295","suffix":"2"}`, 200)); !strings.Contains(result, `"reported":true`) {
			t.Fatal(result)
		}
	}
	var reports int
	if err = db.QueryRow(`SELECT count(*) FROM identity_unit_reports WHERE resolved_at IS NULL`).Scan(&reports); err != nil || reports != 1 {
		t.Fatalf("duplicate report %d %v", reports, err)
	}
	var review map[string]any
	if err = json.Unmarshal(call("GET", office, admin, "", 200), &review); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM approval_workflows WHERE workflow_key='unit-directory-correction' AND status='pending'`).Scan(&reports); err != nil || reports != 1 {
		t.Fatalf("missing shared pending directory workflow %d %v", reports, err)
	}
	if !strings.Contains(wire(review["reports"]), "295-002") {
		t.Fatal("missing correction in admin view")
	}
	review["preview"] = true
	review["generate"] = map[string]any{"prefix_ranges": []map[string]string{{"from": "295", "to": "295"}}, "suffix_ranges": []map[string]string{{"from": "001", "to": "002"}}}
	var reviewed map[string]any
	_ = json.Unmarshal(call("PATCH", office, admin, wire(review), 200), &reviewed)
	call("PATCH", office, admin, wire(reviewed), 200)
	if err = db.QueryRow(`SELECT count(*) FROM approval_workflows WHERE workflow_key='unit-directory-correction' AND activation='effective' AND body->>'reviewed_by'=$1`, admin).Scan(&reports); err != nil || reports != 1 {
		t.Fatalf("missing shared directory approval %d %v", reports, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM identity_unit_reports WHERE resolved_at IS NOT NULL AND resolved_by=$1`, admin).Scan(&reports); err != nil || reports != 1 {
		t.Fatalf("report not resolved by admin %d %v", reports, err)
	}
	var final struct{ Units []struct{ ID, Name string } }
	_ = json.Unmarshal(call("GET", customer+"&prefix=295", member, "", 200), &final)
	if len(final.Units) != 2 || final.Units[1].Name != "295-002" {
		t.Fatalf("new portion not selectable: %+v", final)
	}
	call("POST", workflows, member, wire(map[string]string{"request_id": "second-occupancy", "kind": "unit-membership", "unit_id": final.Units[1].ID}), 200)

	// The same range workflow supports named and numbered building prefixes.
	var towers map[string]any
	if err := json.Unmarshal(call("GET", internal, "operator", "", 200), &towers); err != nil {
		t.Fatal(err)
	}
	towers["preview"] = true
	towers["generate"] = map[string]any{"prefix_ranges": []map[string]string{{"from": "T09", "to": "T10"}, {"from": "Maple", "to": "Maple"}}, "suffix_ranges": []map[string]string{{"from": "1001", "to": "1001"}}}
	var towerPreview map[string]any
	if err := json.Unmarshal(call("PATCH", internal, "operator", wire(towers), 200), &towerPreview); err != nil {
		t.Fatal(err)
	}
	call("PATCH", internal, "operator", wire(towerPreview), 200)
	for _, prefix := range []string{"T09", "T10", "Maple"} {
		var view struct{ Units []struct{ ID, Name string } }
		if err := json.Unmarshal(call("GET", customer+"&prefix="+prefix, member, "", 200), &view); err != nil || len(view.Units) != 1 || view.Units[0].Name != prefix+"-1001" {
			t.Fatalf("range %s: %+v %v", prefix, view, err)
		}
	}
	seed(`UPDATE identity_zone_memberships SET status='revoked' WHERE user_id=$1`, member)
	call("GET", customer, member, "", 403)
	call("POST", workflows, member, link, 403)
	call("POST", customer, member, `{"prefix":"295","suffix":"003"}`, 403)
}
