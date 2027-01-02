//go:build integration

package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

func TestOfficeAndProviderShareExclusiveWorkEnrollment(t *testing.T) {
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	const account = identity.DefaultOperatorAccountID
	const origin = "https://work.fixture"
	const zone = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
	const other = "d1ca78fa-fd6a-42c5-ba93-ed74c8bd21e4"
	const admin = "11111111111111111111111111111111"
	const second = "22222222222222222222222222222222"
	const staff = "33333333333333333333333333333333"
	const provider = "44444444444444444444444444444444"
	const racing = "55555555555555555555555555555555"
	const visitor = "66666666666666666666666666666666"
	key := []byte(strings.Repeat("k", 32))
	providerKey := strings.Repeat("p", 48)
	store, err := identity.NewPostgresStoreWithPolicy(db, key, approval.Policy{Workflows: map[string]approval.Mode{"zone-admin-appointment": approval.ModeManual}})
	if err != nil {
		t.Fatal(err)
	}
	for i, user := range []string{admin, second, staff, provider, racing, visitor} {
		if _, err := db.Exec(`INSERT INTO identity_users(id,phone,created_at) VALUES ($1,$2,now())`, user, fmt.Sprintf("+1999999000%d", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{zone, other} {
		if err := store.EnsureZoneReference(t.Context(), account, id, "residential"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`
		INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type)
		VALUES ($1,$5,$6,'active',now(),'resident'), ($2,$5,$6,'active',now(),'resident'),
		       ($3,$5,$7,'active',now(),'resident'), ($4,$5,$6,'active',now(),'non_resident')`,
		admin, second, racing, visitor, account, zone, other); err != nil {
		t.Fatal(err)
	}
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(identity.ProviderSessionCookieName)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(identity.Principal{ApplicationUserID: cookie.Value, OperatorAccountID: account,
			ChannelID: "provider-web", Audience: "provider", AuthMethod: "mobile_otp"})
	}))
	defer auth.Close()
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/geo/zones/")
		if id != zone && id != other {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "name": "Fixture Zonity", "operator_account_id": account,
			"zone_type": "residential", "access_scope": "platform_shared", "latitude": 12.9, "longitude": 77.6})
	}))
	defer geo.Close()
	reader, err := identity.NewHTTPGeoZoneReader(geo.URL, key, geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewOnboardingService(store, "https://app.fixture", nil)
	service.SetGeoZoneReader(reader)
	service.SetWorkOrigin(origin)
	if err := service.EnsureChannelRegistration(t.Context(), identity.ChannelRegistrationRequest{OperatorAccountID: account, ChannelID: "fixture-work-whatsapp", Audience: "provider", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	h := identity.HTTPHandler{Service: service, AuthServiceURL: auth.URL, AuthClient: auth.Client(),
		ProviderAllowedOrigin: origin, ProviderInternalKey: providerKey, InternalKey: key,
		ProviderApps: zonappgrant.Bindings{"bills": {Installed: true, Office: true, OperatorOffice: true, MemberRoster: true}}}
	const setup = "/api/provider/v1/office/setup"
	const appoint = "/api/provider/v1/office/members"
	const list = "/api/provider/v1/office"
	const session = "/api/provider/v1/auth/session"
	const enroll = "/internal/v1/work/enroll-service-provider"
	const interaction = "/internal/v1/channel/interactions"
	call := func(method, path, user, body string, trusted bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(t.Context())
		req.Header.Set("Origin", origin)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if user != "" {
			req.AddCookie(&http.Cookie{Name: identity.ProviderSessionCookieName, Value: user})
		}
		if trusted {
			req.Header.Set("X-Appliance-Internal-Auth", providerKey)
			req.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString(key))
		}
		rec := testdb.TraceHTTP(t, h, req)
		if want != 0 && rec.Code != want {
			t.Errorf("%s %s got %d want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		return rec
	}
	zonityBody := fmt.Sprintf(`{"zonity_id":%q}`, zone)
	invite := func(phone, role string) string {
		return fmt.Sprintf(`{"zonity_id":%q,"phone":%q,"role":%q}`, zone, phone, role)
	}
	enrollment := func(user string) string { return fmt.Sprintf(`{"application_user_id":%q}`, user) }
	call("GET", list, "", "", false, 401)
	if out := call("GET", list, admin, "", false, 200).Body.String(); !strings.Contains(out, `"eligible_zonities":[{"id":"`+zone+`"`) {
		t.Errorf("active resident should see the eligible Zonity: %s", out)
	}
	if out := call("GET", list, visitor, "", false, 200).Body.String(); !strings.Contains(out, `"eligible_zonities":[]`) || !strings.Contains(out, `"has_active_membership":true`) {
		t.Errorf("active non-resident should have no eligible Zonity: %s", out)
	}
	if out := call("POST", setup, visitor, zonityBody, false, 422).Body.String(); !strings.Contains(out, "active resident") {
		t.Errorf("setup denial should explain the Resident requirement: %s", out)
	}
	if out := call("GET", session, visitor, "", false, 200).Body.String(); !strings.Contains(out, `"work_type":""`) {
		t.Errorf("a denied setup must leave work enrollment available: %s", out)
	}
	call("POST", setup, staff, zonityBody, false, 422)
	call("POST", setup, admin, fmt.Sprintf(`{"zonity_id":%q}`, other), false, 422)
	const actor = "operator-fixture"
	officePath := func(zone string) string {
		return "/internal/v1/provider-zonities/operator-office?actor_id=" + actor + "&operator_account_id=" + account + "&zonity_id=" + zone
	}
	requestID := func(zone, user string) string {
		t.Helper()
		var view struct {
			Requests []struct {
				ID     string
				UserID string `json:"user_id"`
			}
		}
		if err := json.Unmarshal(call("GET", officePath(zone), "", "", true, 200).Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		for _, request := range view.Requests {
			if request.UserID == user {
				return request.ID
			}
		}
		t.Fatalf("no request for %s", user)
		return ""
	}
	decide := func(zone, action, id string, status int) {
		call("POST", officePath(zone), "", fmt.Sprintf(`{"action":%q,"request_id":%q}`, action, id), true, status)
	}
	call("GET", officePath(zone), "", "", false, 403)
	call("GET", strings.Replace(officePath(zone), account, "other-account", 1), "", "", true, 404)
	call("POST", officePath(zone), "", `{"action":"appoint","phone":"invalid","role":"admin"}`, true, 400)
	call("POST", officePath(zone), "", `{"action":"appoint","phone":"+19999999999","role":"admin"}`, true, 403)
	call("POST", officePath(zone), "", `{"action":"appoint","phone":"+19999990006","role":"admin"}`, true, 422)
	call("POST", officePath(zone), "", `{"action":"appoint","phone":"+19999990001","role":"admin"}`, false, 403)
	if out := call("POST", setup, admin, zonityBody, false, 200).Body.String(); !strings.Contains(out, `"status":"pending"`) {
		t.Fatalf("expected pending: %s", out)
	}
	call("POST", setup, admin, zonityBody, false, 200)
	call("POST", setup, second, zonityBody, false, 200)
	if out := call("GET", session, admin, "", false, 200).Body.String(); !strings.Contains(out, `"work_type":""`) {
		t.Fatalf("pending user enrolled: %s", out)
	}
	call("POST", appoint, admin, invite("+19999990003", "staff"), false, 400)
	adminRequest := requestID(zone, admin)
	secondRequest := requestID(zone, second)
	decide(other, "approve", adminRequest, 409)
	decide(zone, "approve", adminRequest, 200)
	decide(zone, "approve", adminRequest, 200)
	// Once the first Admin is active, the existing team reviews the
	// additional self-appointment. Operator recovery cannot act as a peer.
	decide(zone, "reject", secondRequest, 409)
	decide(zone, "approve", secondRequest, 409)
	reviewPath := "/api/provider/v1/office/workflows?zonity_id=" + zone
	reviewBody := fmt.Sprintf(`{"scope":"zonity","request_id":%q,"decision":{"status":"rejected","version":1}}`, secondRequest)
	call("PATCH", reviewPath, admin, reviewBody, false, 200)
	call("PATCH", reviewPath, admin, reviewBody, false, 200)
	call("POST", appoint, admin, invite("+19999990002", "admin"), false, 200)
	// Peer nomination records approval separately from candidate acceptance.
	var nominationID string
	var nominationVersion int64
	if err := db.QueryRow(`SELECT id,version FROM approval_workflows WHERE target_id=$1 AND scope_id=$2 AND workflow_key='zone-admin-appointment' AND status='approved' AND activation='waiting'`, second, zone).Scan(&nominationID, &nominationVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := store.TransitionApprovalWorkflow(t.Context(), account, account, zone, second, identity.WorkflowCommand{Kind: "accept-invitation", ReferenceID: nominationID, Version: nominationVersion}, false); err != nil {
		t.Fatal(err)
	}
	call("POST", appoint, admin, invite("+19999990003", "admin"), false, 422)
	call("POST", appoint, admin, invite("+19999990003", "staff"), false, 200)
	call("POST", appoint, staff, invite("+19999990004", "staff"), false, 403)
	call("POST", enroll, "", enrollment(admin), true, 409)
	call("POST", enroll, "", enrollment(provider), true, 200)
	call("GET", list, provider, "", false, 409)
	call("POST", setup, provider, zonityBody, false, 409)
	call("POST", appoint, admin, invite("+19999990004", "staff"), false, 409)

	for user, expected := range map[string]string{admin: "office", second: "office", staff: "office", provider: "service-provider"} {
		if out := call("GET", session, user, "", false, 200).Body.String(); !strings.Contains(out, fmt.Sprintf(`"work_type":%q`, expected)) {
			t.Errorf("unexpected work type: %s", out)
		}
	}
	for _, tc := range []struct{ phone, expected string }{
		{"+19999990001", "Open Zonity Admin Team and choose your Zonity. " + origin + "/provider/office"},
		{"+19999990004", "Open Service Provider"},
		{"+19999990009", origin + "/provider/login"},
	} {
		body := fmt.Sprintf(`{"operator_account_id":%q,"channel_id":"fixture-work-whatsapp","subject_id":%q,"phone":%q,"kind":"text","text":"get me water"}`, account, tc.phone[1:], tc.phone)
		if out := call("POST", interaction, "", body, true, 200).Body.String(); !strings.Contains(out, tc.expected) || strings.Contains(out, "customer") {
			t.Errorf("unexpected response on work WhatsApp: %s", out)
		}
	}

	const billing = "/api/provider/v1/applications/bills/bills"
	const officeContext = "/internal/v1/zonapps/office-context"
	forward := func(user, path, method string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/internal/v1/provider-auth/check", nil).WithContext(t.Context())
		req.AddCookie(&http.Cookie{Name: identity.ProviderSessionCookieName, Value: user})
		req.Header.Set("X-Forwarded-Uri", path)
		req.Header.Set("X-Forwarded-Method", method)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s got %d want %d: %s", path, rec.Code, want, rec.Body)
		}
		return rec.Header().Get(zonappgrant.Header)
	}
	readContext := func(token, query string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, officeContext+query, nil).WithContext(t.Context())
		req.Header.Set("Authorization", "Bearer "+token)
		rec := testdb.TraceHTTP(t, h, req)
		if rec.Code != want {
			t.Fatalf("%s got %d want %d: %s", req.URL, rec.Code, want, rec.Body)
		}
		return rec.Body.String()
	}
	forward(admin, "/api/provider/v1/provider/providers", http.MethodGet, 403)
	forward(admin, billing+"?provider_id=old-provider", http.MethodGet, 403)
	adminGrant := forward(admin, billing+"?zonity_id="+zone, http.MethodPost, 200)
	if out := readContext(adminGrant, "?roster_zonity_id="+zone, 200); !strings.Contains(out, "office.roster.read") || !strings.Contains(out, second) {
		t.Errorf("invalid Office Admin roster: %s", out)
	}
	readContext(adminGrant, "?roster_zonity_id="+other, 403)
	staffGrant := forward(staff, billing+"?zonity_id="+zone, http.MethodPatch, 200)
	if out := readContext(staffGrant, "", 200); strings.Contains(out, "office.app.manage") || !strings.Contains(out, "office.app.use") {
		t.Errorf("invalid Office Staff capability: %s", out)
	}
	readContext(staffGrant, "?roster_zonity_id="+zone, 403)
	readContext(forward(admin, billing+"?zonity_id="+other, http.MethodGet, 200), "", 403)
	legacyGrant := forward(provider, billing+"?provider_id=old-provider", http.MethodGet, 200)
	readContext(legacyGrant, "", 403)
	if _, err := db.Exec(`UPDATE identity_zone_memberships SET status='revoked' WHERE user_id=$1 AND zone_id=$2`, admin, zone); err != nil {
		t.Fatal(err)
	}
	readContext(adminGrant, "", 403)

	// An operator keeps office controls even while no Admin is appointed.
	const mint = "/internal/v1/provider-zonities/operator-app-grant"
	mintBody := fmt.Sprintf(`{"account":%q,"actor":%q,"zonity_id":%q,"app":"bills","method":"POST"}`, account, actor, other)
	call("POST", mint, "", mintBody, false, 403)
	var minted struct{ Grant string }
	if err := json.Unmarshal(call("POST", mint, "", mintBody, true, 200).Body.Bytes(), &minted); err != nil {
		t.Fatal(err)
	}
	if out := readContext(minted.Grant, "?roster_zonity_id="+other, 200); !strings.Contains(out, actor) || !strings.Contains(out, "office.app.manage") {
		t.Fatalf("operator missing actual authority: %s", out)
	}
	call("POST", mint, "", strings.Replace(mintBody, `"bills"`, `"unknown"`, 1), true, 403)
	call("POST", officePath(zone), "", fmt.Sprintf(`{"action":"revoke","user_id":%q}`, second), true, 200)
	call("POST", officePath(zone), "", fmt.Sprintf(`{"action":"revoke","user_id":%q}`, second), true, 200)
	// Explicit revocation must not be bypassed by ordinary self-appointment.
	call("POST", setup, second, zonityBody, false, 403)
	readContext(forward(second, billing+"?zonity_id="+zone, http.MethodGet, 200), "", 403)
	call("POST", officePath(zone), "", `{"action":"appoint","phone":"+19999990002","role":"admin"}`, true, 200)
	readContext(forward(second, billing+"?zonity_id="+zone, http.MethodGet, 200), "", 200)
	call("POST", officePath(zone), "", `{"action":"appoint","phone":"+19999990002","role":"admin"}`, true, 200)
	for _, method := range []string{"PUT", "DELETE"} {
		body := strings.Replace(mintBody, `"POST"`, fmt.Sprintf("%q", method), 1)
		call("POST", mint, "", body, true, 200)
		readContext(forward(second, billing+"?zonity_id="+zone, method, 200), "", 200)
	}
	var decidedBy string
	if err := db.QueryRow(`SELECT body->>'reviewed_by' FROM approval_workflows WHERE id=$1`, adminRequest).Scan(&decidedBy); err != nil || decidedBy != actor {
		t.Fatalf("audit actor: %s %v", decidedBy, err)
	}

	call("POST", setup, racing, fmt.Sprintf(`{"zonity_id":%q}`, other), false, 200)
	raceRequest := requestID(other, racing)
	outcomes := make(chan int, 2)
	go func() {
		outcomes <- call("POST", officePath(other), "", fmt.Sprintf(`{"action":"approve","request_id":%q}`, raceRequest), true, 0).Code
	}()
	go func() { outcomes <- call("POST", enroll, "", enrollment(racing), true, 0).Code }()
	a, b := <-outcomes, <-outcomes
	if !((a == 200 && b == 409) || (a == 409 && b == 200)) {
		t.Fatalf("parallel work enrollment: got %d and %d", a, b)
	}
}
