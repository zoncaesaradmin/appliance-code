//go:build integration

package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Auth owns the prerequisite tables; read its production DDL constant instead
// of creating a reduced test-only identity schema or importing its internals.
func authProductionDDL(t *testing.T) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../../../auth-service/cmd/auth-service/auth.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			v := spec.(*ast.ValueSpec)
			for i, name := range v.Names {
				if name.Name == "authSchemaSQL" {
					literal, ok := v.Values[i].(*ast.BasicLit)
					if !ok {
						t.Fatal("auth schema must remain a string constant")
					}
					value, err := strconv.Unquote(literal.Value)
					if err != nil {
						t.Fatal(err)
					}
					return value
				}
			}
		}
	}
	t.Fatal("production auth schema constant not found")
	return ""
}

func TestPrivatePostgresSerializesMembershipLimitsAcrossAccounts(t *testing.T) {
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	startup := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { startup <- ensureSchema(t.Context(), db) }()
	}
	for i := 0; i < 2; i++ {
		if err := <-startup; err != nil {
			t.Fatal(err)
		}
	}
	const user = "22222222222222222222222222222222"
	const account = identity.DefaultOperatorAccountID
	const otherAccount = "another-operator-account"
	if _, err := db.Exec(`INSERT INTO identity_users(id,phone,created_at) VALUES ($1,'+19999990002',CURRENT_TIMESTAMP)`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO identity_operator_accounts(id,display_name,status,created_at) VALUES ($1,'Another account','active',CURRENT_TIMESTAMP)`, otherAccount); err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewPostgresStore(db, []byte(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatal(err)
	}
	zones := []struct{ account, id string }{{account, "zone-one"}, {otherAccount, "zone-two"}}
	for _, zone := range zones {
		if err := store.EnsureZoneReference(t.Context(), zone.account, zone.id, "residential"); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	results := make(chan error, len(zones))
	for _, zone := range zones {
		replica, err := identity.NewPostgresStore(db, []byte(strings.Repeat("k", 32)))
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			<-start
			_, err := replica.CreateZoneJoinRequest(t.Context(), user, zone.account, zone.id, identity.MembershipTypeResident, 12.9, 77.6, time.Now())
			results <- err
		}()
	}
	close(start)
	var created, limited int
	for range zones {
		switch err := <-results; {
		case err == nil:
			created++
		case errors.Is(err, identity.ErrMembershipLimit):
			limited++
		default:
			t.Errorf("unexpected join error: %v", err)
		}
	}
	if created != 1 || limited != 1 {
		t.Fatalf("resident results: %d created, %d limited", created, limited)
	}
	var activeZone, activeAccount string
	if err := db.QueryRow(`SELECT zone_id, operator_account_id FROM identity_zone_memberships WHERE user_id = $1 AND status = 'active'`, user).Scan(&activeZone, &activeAccount); err != nil {
		t.Fatal(err)
	}
	secondAccount := account
	if activeAccount == account {
		secondAccount = otherAccount
	}
	_, err = store.CreateZoneJoinRequest(t.Context(), user, secondAccount, activeZone, identity.MembershipTypeNonResident, 12.9, 77.6, time.Now())
	if !errors.Is(err, identity.ErrAlreadyMember) {
		t.Fatalf("second active type for the same zonity: %v", err)
	}
}

func TestPrivatePostgresOnboardingAndAdmissionHTTP(t *testing.T) {
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	const user = "11111111111111111111111111111111"
	const account = identity.DefaultOperatorAccountID
	if _, err := db.Exec(`INSERT INTO identity_users(id,phone,created_at) VALUES ($1,'+19999990001',CURRENT_TIMESTAMP)`, user); err != nil {
		t.Fatal(err)
	}
	key := []byte(strings.Repeat("k", 32))
	store, err := identity.NewPostgresStore(db, key)
	if err != nil {
		t.Fatal(err)
	}
	// Auth and Geo are explicit local protocol fixtures. Identity's schema,
	// store, onboarding policy and HTTP handlers are the production ones.
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-session" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(identity.Principal{ApplicationUserID: user, OperatorAccountID: account, ChannelID: identity.CustomerWebChannelID, Audience: identity.CustomerAudience, AuthMethod: "mobile_otp"})
	}))
	defer auth.Close()
	var zoneDeleted atomic.Bool
	var zoneTemporarilyUnavailable atomic.Bool
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/geo/zones" {
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			zones := []identity.Zone{}
			for i := offset; i < min(offset+limit, 7); i++ {
				zones = append(zones, identity.Zone{
					ID: "zone-" + strconv.Itoa(i), Name: "Zonity " + strconv.Itoa(i), OperatorAccountID: account,
					ZoneType: "residential", AccessScope: "platform_shared", Latitude: 12.9, Longitude: 77.6, Distance: float64(i),
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"zones": zones})
			return
		}
		zoneID := strings.TrimPrefix(r.URL.Path, "/api/v1/geo/zones/")
		if zoneID == "zone-fixture" && zoneTemporarilyUnavailable.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if zoneID == "zone-fixture" && zoneDeleted.Load() {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": zoneID, "name": "Fixture zone", "operator_account_id": account,
			"zone_type": "residential", "access_scope": "platform_shared", "latitude": 12.9, "longitude": 77.6})
	}))
	defer geo.Close()
	reader, err := identity.NewHTTPGeoZoneReader(geo.URL, key, geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewOnboardingService(store, "https://app.fixture", identity.HTTPPrincipalResolver{URL: auth.URL, Client: auth.Client()})
	service.SetGeoZoneReader(reader)
	limiter, err := identity.NewPostgresRequestLimiter(db, key, time.Minute, map[string]int{"/api/app/v1/onboarding/nearby": 10, "/api/app/v1/onboarding/join": 20, "/api/app/v1/onboarding/zone-requests": 10})
	if err != nil {
		t.Fatal(err)
	}
	clientKey, err := identity.TrustedClientKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	h := identity.HTTPHandler{Service: service, InternalKey: key, AllowedOrigin: "https://app.fixture", Limiter: limiter, ClientKey: clientKey}
	call := func(method, path, body string, internal bool, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://app.fixture")
		req.AddCookie(&http.Cookie{Name: identity.SessionCookieName, Value: "fixture-session"})
		if internal {
			req.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString(key))
		}
		res := testdb.TraceHTTP(t, h, req).Result()
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s status=%d want=%d body=%s", method, path, res.StatusCode, want, data)
		}
		return data
	}
	const nearbyPath = "/api/app/v1/onboarding/nearby"
	for _, test := range []struct {
		request     string
		count, next int
		first       string
	}{
		{`{"latitude":12.9,"longitude":77.6}`, 5, 5, "zone-0"},
		{`{"latitude":12.9,"longitude":77.6,"offset":5}`, 2, 0, "zone-5"},
	} {
		var result struct {
			Zones []identity.Zone `json:"zones"`
			Next  int             `json:"next_offset"`
		}
		body := call("POST", nearbyPath, test.request, false, 200)
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Zones) != test.count || result.Next != test.next || result.Zones[0].ID != test.first {
			t.Fatalf("unexpected nearby page: %s", body)
		}
	}
	call("POST", nearbyPath, `{"latitude":12.9,"longitude":77.6,"offset":-1}`, false, 400)

	input := `{"user_id":"` + user + `","operator_account_id":"` + account + `","geo_zone_id":"zone-fixture"}`
	call("POST", "/internal/v1/customer-access/check", input, false, 403)
	call("POST", "/internal/v1/customer-access/check", input, true, 403)
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-fixture","longitude":77.6}`, false, 400)
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-fixture","latitude":12.928,"longitude":null}`, false, 400)
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-fixture","latitude":12.928,"longitude":77.6}`, false, 400)
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-fixture","latitude":12.928,"longitude":77.6,"membership_type":"other"}`, false, 400)
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-fixture","latitude":0,"longitude":0,"membership_type":"resident"}`, false, 403)
	const administrator = "22222222222222222222222222222222"
	if err := store.EnsureZoneReference(t.Context(), account, "zone-review", "residential"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO identity_users(id,phone,created_at) VALUES ($1,'+19999990002',CURRENT_TIMESTAMP)`, administrator); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES ($1,$2,'zone-review','active',now(),'resident')`, administrator, account); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO identity_work_enrollments(user_id,work_type) VALUES ($1,'office')`, administrator); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO identity_offices(operator_account_id,zonity_id) VALUES ($1,'zone-review')`, account); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO identity_office_assignments(operator_account_id,zonity_id,user_id,role) VALUES ($1,'zone-review',$2,'admin')`, account, administrator); err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{201, 200} {
		data := call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-review","latitude":12.928,"longitude":77.6,"membership_type":"resident"}`, false, status)
		var pending identity.JoinRequest
		if err := json.Unmarshal(data, &pending); err != nil || pending.ZoneID != "zone-review" || pending.Status != "pending" || pending.ApprovalMode != "admin_review" {
			t.Fatalf("expected the original pending decision on HTTP %d, got %s (%v)", status, data, err)
		}
	}
	// Existing zone references with the old 1 km column still use the shared
	// discovery and join limit.
	if err := store.EnsureZoneReference(t.Context(), account, "zone-fixture", "residential"); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-fixture","latitude":12.991,"longitude":77.6,"membership_type":"resident"}`, false, 403)
	joined := call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-fixture","latitude":12.928,"longitude":77.6,"membership_type":"resident"}`, false, 201)
	var request identity.JoinRequest
	if err := json.Unmarshal(joined, &request); err != nil {
		t.Fatal(err)
	}
	if request.Status != "approved" || request.DistanceKM < 3.1 || request.DistanceKM > 3.2 || request.MembershipType != identity.MembershipTypeResident {
		t.Fatalf("expected approved request about 3.1 km away, got %+v", request)
	}
	rosterPath := "/internal/v1/member-roster?operator_account_id=" + account + "&zonity_id=zone-fixture"
	call("GET", rosterPath, "", false, 403)
	roster := call("GET", rosterPath, "", true, 200)
	if string(roster) != "{\"zonity_name\":\"Fixture zone\",\"members\":[{\"id\":\""+user+"\",\"phone_suffix\":\"0001\"}]}\n" {
		t.Fatalf("unexpected billing roster: %s", roster)
	}
	call("GET", "/internal/v1/member-roster?operator_account_id=other-account&zonity_id=zone-fixture", "", true, 404)
	zoneDeleted.Store(true)
	call("GET", rosterPath, "", true, 404)
	zoneDeleted.Store(false)
	type joinRecord struct {
		latitude, longitude               float64
		requestedAt, approvedAt, joinedAt time.Time
		requestVersion, memberVersion     string
	}
	readJoinRecord := func() joinRecord {
		t.Helper()
		var record joinRecord
		err := db.QueryRowContext(t.Context(), `
			SELECT (r.body->'payload'->>'latitude')::double precision,(r.body->'payload'->>'longitude')::double precision,r.created_at,(r.body->>'reviewed_at')::timestamptz,m.joined_at,r.xmin::text,m.xmin::text
 FROM approval_workflows r JOIN identity_zone_memberships m ON m.user_id=r.target_id AND m.operator_account_id=r.body->'payload'->>'member_account' AND m.zone_id=r.scope_id
 WHERE r.target_id=$1 AND m.operator_account_id=$2 AND r.scope_id='zone-fixture' AND r.workflow_key='zone-membership'`, user, account,
		).Scan(&record.latitude, &record.longitude, &record.requestedAt, &record.approvedAt, &record.joinedAt, &record.requestVersion, &record.memberVersion)
		if err != nil {
			t.Fatal(err)
		}
		return record
	}
	original := readJoinRecord()
	if original.latitude != 12.928 || original.longitude != 77.6 || original.requestedAt.IsZero() || !original.joinedAt.Equal(original.requestedAt) {
		t.Fatalf("unexpected stored join record: %+v", original)
	}
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	assertAlreadyMember := func(zoneID string, membershipType identity.MembershipType) {
		t.Helper()
		body := `{"zone_id":"` + zoneID + `","latitude":12.931,"longitude":77.61,"membership_type":"` + string(membershipType) + `"}`
		data := call("POST", "/api/app/v1/onboarding/join", body, false, 409)
		var problem servicehealth.Problem
		if err := json.Unmarshal(data, &problem); err != nil {
			t.Fatal(err)
		}
		if problem.Code != "already_member" || problem.Detail != "You are already a member of this Zonity." {
			t.Fatalf("unexpected duplicate join response: %+v", problem)
		}
	}
	assertAlreadyMember("zone-fixture", identity.MembershipTypeResident)
	assertAlreadyMember("zone-fixture", identity.MembershipTypeNonResident)
	if retried := readJoinRecord(); retried != original {
		t.Fatalf("duplicate join changed the original record: got %+v, want %+v", retried, original)
	}
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-two","latitude":12.928,"longitude":77.6,"membership_type":"resident"}`, false, 409)
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-two","latitude":12.928,"longitude":77.6,"membership_type":"non_resident"}`, false, 201)
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-three","latitude":12.928,"longitude":77.6,"membership_type":"non_resident"}`, false, 409)
	if err := store.EnsureZoneReference(t.Context(), account, "legacy-zone", "residential"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO identity_zone_memberships (user_id, operator_account_id, zone_id, status, joined_at) VALUES ($1,$2,'legacy-zone','active',CURRENT_TIMESTAMP)`, user, account); err != nil {
		t.Fatal(err)
	}
	assertAlreadyMember("legacy-zone", identity.MembershipTypeNonResident)
	var legacyRequests int
	if err := db.QueryRow(`SELECT COUNT(*) FROM approval_workflows WHERE target_id=$1 AND scope_id='legacy-zone' AND workflow_key='zone-membership'`, user).Scan(&legacyRequests); err != nil || legacyRequests != 0 {
		t.Fatalf("legacy member duplicate created a join request: count=%d error=%v", legacyRequests, err)
	}
	call("POST", "/api/app/v1/onboarding/zone-requests", `{"name":"Fixture community"}`, false, 201)
	call("POST", "/api/app/v1/onboarding/zone-requests", `{"name":"Fixture community"}`, false, 201)
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM identity_zone_creation_requests`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("request retry created duplicates: count=%d error=%v", count, err)
	}
	result := call("GET", "/api/app/v1/onboarding/memberships", "", false, 200)
	var listed struct{ Memberships []identity.ActiveMembership }
	if err := json.Unmarshal(result, &listed); err != nil {
		t.Fatal(err)
	}
	gotTypes := make(map[string]identity.MembershipType)
	for _, membership := range listed.Memberships {
		gotTypes[membership.ZoneID] = membership.MembershipType
	}
	legacyType, hasLegacy := gotTypes["legacy-zone"]
	if len(gotTypes) != 3 || !hasLegacy || legacyType != "" || gotTypes["zone-fixture"] != identity.MembershipTypeResident || gotTypes["zone-two"] != identity.MembershipTypeNonResident {
		t.Fatalf("unexpected memberships: %v", gotTypes)
	}
	call("POST", "/internal/v1/customer-access/check", input, true, 204)
	call("POST", "/internal/v1/customer-access/check", strings.Replace(input, account, "other-account", 1), true, 403)
	// S-12/S-13: a real ownership grant survives a transient Geo outage,
	// while confirmed absence permits compound admission and closes old facts.
	if err = store.EnsureZoneReference(t.Context(), account, "zone-three", "residential"); err != nil {
		t.Fatal(err)
	}
	for _, z := range []string{"zone-fixture", "zone-three"} {
		if _, err = db.Exec(`INSERT INTO identity_unit_directories(operator_account_id,zone_id,directory) VALUES($1,$2,$3::jsonb)`, account, z, `{"revision":1,"layout":"apartment","premises":[{"code":"A","units":[{"id":"fixture-unit","portion":"001"}]}]}`); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"unit-membership", "unit-ownership-claim", "unit-admin-appointment"} {
		w, err := store.RequestUnitWorkflow(t.Context(), account, account, "zone-fixture", user, identity.UnitWorkflowInput{RequestID: "geo-" + kind, Kind: kind, UnitID: "fixture-unit"})
		if err != nil || w.Activation != "effective" {
			t.Fatalf("source grant: %+v %v", w, err)
		}
	}
	countFacts := func(z string, want int) {
		t.Helper()
		var actual int
		if err = db.QueryRow(`SELECT count(*) FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND user_id=$3 AND active`, account, z, user).Scan(&actual); err != nil || actual != want {
			t.Fatalf("%s association count=%d want=%d: %v", z, actual, want, err)
		}
	}
	replacement := `{"zone_id":"zone-three","latitude":12.928,"longitude":77.6,"membership_type":"resident","association":{"request_id":"replacement-unit","unit_id":"fixture-unit","relationship":"occupant"}}`
	zoneTemporarilyUnavailable.Store(true)
	call("POST", "/api/app/v1/onboarding/join", replacement, false, 503)
	countFacts("zone-fixture", 2)
	countFacts("zone-three", 0)
	zoneTemporarilyUnavailable.Store(false)
	call("POST", "/api/app/v1/onboarding/join", replacement, false, 409)
	zoneDeleted.Store(true)
	call("POST", "/api/app/v1/onboarding/join", replacement, false, 201)
	countFacts("zone-fixture", 0)
	countFacts("zone-three", 1)
	var activeAdmins int
	if err = db.QueryRow(`SELECT count(*) FROM identity_unit_admin_assignments WHERE zone_id='zone-fixture' AND user_id=$1 AND active`, user).Scan(&activeAdmins); err != nil || activeAdmins != 0 {
		t.Fatalf("stale admin after Geo removal: %d %v", activeAdmins, err)
	}
	call("POST", "/internal/v1/customer-access/check", input, true, 403)
	retained := readJoinRecord()
	// Recovery revokes the stale membership. Compare the preserved join data.
	retained.memberVersion = original.memberVersion
	if retained != original {
		t.Fatalf("replacing a deleted Zonity changed the original join record: got %+v, want %+v", retained, original)
	}
	zoneDeleted.Store(false)
	if _, err := db.Exec(`UPDATE identity_zone_memberships SET status='revoked' WHERE user_id=$1`, user); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/app/v1/onboarding/join", `{"zone_id":"zone-fixture","latitude":12.928,"longitude":77.6,"membership_type":"resident"}`, false, 403)
	call("POST", "/internal/v1/customer-access/check", input, true, 403)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	call("POST", "/internal/v1/customer-access/check", input, true, 503)
}
