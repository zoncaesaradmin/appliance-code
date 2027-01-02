//go:build integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/approval/durable"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

func TestApprovalPersonalPendingRequests(t *testing.T) {
	f := makeApprovalRaceFixture(t, testdb.Start(t), 1, 3)
	admin, applicant, other := f.users[0], f.users[1], f.users[2]
	if _, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, admin, "personal-list-admin"); err != nil {
		t.Fatal(err)
	}
	for i, user := range []string{applicant, other} {
		request, err := f.store.CreateZoneJoinSelection(t.Context(), user, raceApprovalAccount, raceApprovalAccount, raceApprovalZone, 12.9, 77.6, time.Now(), identity.AssociationSelection{
			RequestID: "personal-list-" + user, UnitID: raceApprovalUnit, Relationship: identity.RelationshipOccupant, RequestUnitAdmin: i == 0,
		})
		if err != nil || request.Status != "pending" {
			t.Fatalf("compound admission: %+v %v", request, err)
		}
	}
	views, err := f.store.ListPersonalWorkflows(t.Context(), raceApprovalAccount, applicant)
	if err != nil || len(views) != 3 {
		t.Fatalf("personal requests: %+v %v", views, err)
	}
	for _, view := range views {
		if view.TargetID != applicant || view.ZonityID != raceApprovalZone || !view.Personal || !view.CanCancel || view.CanReview || view.CanManage {
			t.Fatalf("incorrect personal view: %+v", view)
		}
		if view.Scope == "unit" && view.UnitName == "" {
			t.Fatalf("unit name is missing: %+v", view)
		}
	}
	views, err = f.store.ListPersonalWorkflows(t.Context(), raceApprovalAccount, admin)
	if err != nil || len(views) != 0 {
		t.Fatalf("cross-scope list exposed a reviewer queue: %+v %v", views, err)
	}
	const otherAccount = "another-personal-account"
	f.exec(t, `INSERT INTO identity_operator_accounts(id,display_name,status,created_at) VALUES($1,'Other','active',now())`, otherAccount)
	views, err = f.store.ListPersonalWorkflows(t.Context(), otherAccount, applicant)
	if err != nil || len(views) != 0 {
		t.Fatalf("cross-scope list exposed a different account's records: %+v %v", views, err)
	}
	const origin = "https://approval-personal.fixture"
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if user == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(identity.Principal{ApplicationUserID: user, OperatorAccountID: raceApprovalAccount, Audience: "customer", ChannelID: "customer-web", AuthMethod: "mobile_otp"})
	}))
	defer auth.Close()
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/geo/zones/"+raceApprovalZone {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(identity.Zone{ID: raceApprovalZone, Name: "Race Fixture", OperatorAccountID: raceApprovalAccount, ZoneType: "residential", Latitude: 12.9, Longitude: 77.6})
	}))
	defer geo.Close()
	reader, err := identity.NewHTTPGeoZoneReader(geo.URL, []byte(strings.Repeat("x", 32)), geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewOnboardingService(f.store, origin, identity.HTTPPrincipalResolver{URL: auth.URL, Client: auth.Client()})
	service.SetGeoZoneReader(reader)
	handler := identity.HTTPHandler{Service: service, AllowedOrigin: origin}
	call := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.AddCookie(&http.Cookie{Name: identity.SessionCookieName, Value: applicant})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		return response
	}
	response := call(http.MethodGet, "/api/app/v1/onboarding/workflows")
	var body struct {
		Workflows []identity.WorkflowView `json:"workflows"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil || len(body.Workflows) != 3 {
		t.Fatalf("personal list HTTP: %d %s", response.Code, response.Body)
	}
	for _, view := range body.Workflows {
		if view.ZonityName != "Race Fixture" || view.ZonityID != raceApprovalZone {
			t.Fatalf("missing Zonity display identity: %+v", view)
		}
	}
	for _, test := range []struct{ method, path string }{
		{http.MethodPost, "/api/app/v1/onboarding/workflows"},
		{http.MethodPatch, "/api/app/v1/onboarding/workflows"},
		{http.MethodGet, "/api/app/v1/onboarding/workflows?zonity_id="},
	} {
		if response := call(test.method, test.path); response.Code != http.StatusBadRequest {
			t.Fatalf("unscoped command: %s %s: %d %s", test.method, test.path, response.Code, response.Body)
		}
	}

	readPersonal := func(want int) []identity.WorkflowView {
		t.Helper()
		response := call(http.MethodGet, "/api/app/v1/onboarding/workflows")
		var result struct {
			Workflows []identity.WorkflowView `json:"workflows"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || len(result.Workflows) != want {
			t.Fatalf("personal history after reload: %d %s", response.Code, response.Body)
		}
		for _, view := range result.Workflows {
			if view.TargetID != applicant || view.ZonityID != raceApprovalZone || view.ZonityName != "Race Fixture" || !view.Personal || view.CanManage || view.CanReview {
				t.Fatalf("personal history leaked or lost identity: %+v", view)
			}
			if view.Activation != approval.ActivationWaiting && (view.CanAccept || view.CanCancel || view.CanSubmitEvidence || view.CanReportConcern || view.CanReevaluate) {
				t.Fatalf("terminal history offered an unauthorized action: %+v", view)
			}
		}
		return result.Workflows
	}
	admission := func() approval.Workflow {
		t.Helper()
		workflow, err := approval.ScanWorkflow(f.db.QueryRowContext(t.Context(), `SELECT body FROM approval_workflows WHERE target_id=$1 AND workflow_key='zone-membership' AND status='pending'`, applicant))
		if err != nil {
			t.Fatal(err)
		}
		return workflow
	}
	first := admission()
	if _, err := f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, admin, first.ID, approval.Decision{Status: approval.Rejected, Version: first.Version}); err != nil {
		t.Fatal(err)
	}
	rejected := readPersonal(3)
	for _, view := range rejected {
		if view.Activation != approval.ActivationClosed || (view.ID == first.ID && view.Status != approval.Rejected) {
			t.Fatalf("wrong rejected admission history: %+v", view)
		}
	}
	applyAgain := func(id string, unitAdmin bool) {
		t.Helper()
		request, err := f.store.CreateZoneJoinSelection(t.Context(), applicant, raceApprovalAccount, raceApprovalAccount, raceApprovalZone, 12.9, 77.6, time.Now(), identity.AssociationSelection{
			RequestID: id, UnitID: raceApprovalUnit, Relationship: identity.RelationshipOccupant, RequestUnitAdmin: unitAdmin,
		})
		if err != nil || request.Status != "pending" {
			t.Fatalf("reapplication: %+v %v", request, err)
		}
	}
	applyAgain("reapply-after-rejection", true)
	second := admission()
	if second.ID == first.ID {
		t.Fatal("reapplication reused terminal admission")
	}
	for i, view := range readPersonal(6) {
		if i < 3 && view.Activation != approval.ActivationWaiting {
			t.Fatalf("terminal history displaced an unresolved request: %+v", view)
		}
	}
	if _, err := f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, applicant, identity.WorkflowCommand{Kind: "withdraw-request", ReferenceID: second.ID, Version: second.Version, Reason: "Changed plans"}, false); err != nil {
		t.Fatal(err)
	}
	for _, view := range readPersonal(6) {
		if view.Activation != approval.ActivationClosed || (view.ID == second.ID && view.Status != approval.Withdrawn) {
			t.Fatalf("wrong withdrawn admission history: %+v", view)
		}
	}
	applyAgain("reapply-after-withdrawal", false)
	third := admission()
	if _, err := f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, admin, third.ID, approval.Decision{Status: approval.Approved, Version: third.Version}); err != nil {
		t.Fatal(err)
	}
	readPersonal(0)
	departure, err := f.store.RequestZoneWithdrawal(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, applicant, "personal-successful-membership-departure")
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range readPersonal(9) {
		if view.ID == departure.ID {
			if view.Status != approval.Approved || view.Activation != approval.ActivationEffective {
				t.Fatalf("completed departure lost its historical outcome: %+v", view)
			}
		} else if view.Activation != approval.ActivationClosed {
			t.Fatalf("prior admission or unit grant presented as active after departure: %+v", view)
		}
	}
	views, err = f.store.ListPersonalWorkflows(t.Context(), raceApprovalAccount, admin)
	if err != nil || len(views) != 0 {
		t.Fatalf("terminal history appeared in the Admin's personal list: %+v %v", views, err)
	}
	views, err = f.store.ListPersonalWorkflows(t.Context(), otherAccount, applicant)
	if err != nil || len(views) != 0 {
		t.Fatalf("terminal history appeared under the wrong account: %+v %v", views, err)
	}
}

func TestApprovalEventRetriesContendedCandidate(t *testing.T) {
	cluster := testdb.Start(t)
	for _, kind := range []string{"unit", "zonity"} {
		t.Run(kind, func(t *testing.T) {
			residentCount := 2
			if kind == "zonity" {
				residentCount = 1
			}
			f := makeApprovalRaceFixture(t, cluster, residentCount, 2)
			admin, applicant := f.users[0], f.users[1]
			var pending approval.Workflow
			if kind == "unit" {
				f.firstUnitAdmin(t, admin)
				pending = requestApprovalRaceUnit(t, f.store, applicant, raceApprovalUnit, "unit-membership", "contended-unit-admission")
			} else {
				if _, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, admin, "contended-zone-admin"); err != nil {
					t.Fatal(err)
				}
				join, err := f.store.CreateZoneJoinRequest(t.Context(), applicant, raceApprovalAccount, raceApprovalZone, identity.MembershipTypeResident, 12.9, 77.6, time.Now())
				if err != nil || join.Status != "pending" {
					t.Fatalf("pending join: %+v %v", join, err)
				}
				pending, err = approval.ScanWorkflow(f.db.QueryRowContext(t.Context(), `SELECT body FROM approval_workflows WHERE target_id=$1 AND workflow_key='zone-membership'`, applicant))
				if err != nil {
					t.Fatal(err)
				}
			}
			requireApprovalRaceState(t, pending, approval.Pending, approval.ActivationWaiting)
			lock, err := f.db.BeginTx(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Rollback()
			var user string
			if err = lock.QueryRowContext(t.Context(), `SELECT id FROM identity_users WHERE id=$1 FOR NO KEY UPDATE`, applicant).Scan(&user); err != nil {
				t.Fatal(err)
			}
			var resigned approval.Workflow
			if kind == "unit" {
				resigned = requestApprovalRaceUnit(t, f.store, admin, raceApprovalUnit, "unit-admin-resignation", "contended-unit-resignation")
			} else {
				resigned, err = f.store.RequestZoneAction(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, identity.WorkflowCommand{Kind: "zone-admin-resignation", RequestID: "contended-zone-resignation"}, false)
				if err != nil {
					t.Fatal(err)
				}
			}
			requireApprovalRaceState(t, resigned, approval.Approved, approval.ActivationEffective)
			var eventID string
			if err = f.db.QueryRowContext(t.Context(), `SELECT id FROM approval_events WHERE workflow_id=$1 AND version=$2`, resigned.ID, resigned.Version).Scan(&eventID); err != nil {
				t.Fatal(err)
			}
			if err = f.store.ProcessApprovalEvent(t.Context(), eventID); err == nil || !strings.Contains(err.Error(), "candidate is locked") {
				t.Fatalf("event must retain the retry obligation: %v", err)
			}
			var processed bool
			if err = f.db.QueryRowContext(t.Context(), `SELECT processed_at IS NOT NULL FROM approval_events WHERE id=$1`, eventID).Scan(&processed); err != nil || processed {
				t.Fatalf("retryable event prematurely processed: %t %v", processed, err)
			}
			requireApprovalRaceState(t, f.workflow(t, pending.ID), approval.Pending, approval.ActivationWaiting)
			if err = lock.Rollback(); err != nil {
				t.Fatal(err)
			}
			if err = f.store.ProcessApprovalEvent(t.Context(), eventID); err != nil {
				t.Fatal(err)
			}
			requireApprovalRaceState(t, f.workflow(t, pending.ID), approval.Approved, approval.ActivationEffective)
			if err = f.db.QueryRowContext(t.Context(), `SELECT processed_at IS NOT NULL FROM approval_events WHERE id=$1`, eventID).Scan(&processed); err != nil || !processed {
				t.Fatalf("event not marked after successful retry: %t %v", processed, err)
			}
		})
	}
}

func TestUnitApprovalIndependentDecisionsAndAccountScope(t *testing.T) {
	f := makeApprovalRaceFixture(t, testdb.Start(t), 2, 2)
	admin, applicant := f.users[0], f.users[1]
	f.firstUnitAdmin(t, admin)
	if _, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, admin, "independent-decisions-parent"); err != nil {
		t.Fatal(err)
	}
	occupancy := requestApprovalRaceUnit(t, f.store, applicant, raceApprovalUnit, "unit-membership", "independent-occupancy")
	const otherAccount = "approval-independent-other"
	f.exec(t, `INSERT INTO identity_operator_accounts(id,display_name,status,created_at) VALUES($1,'Other','active',now())`, otherAccount)
	decision := approval.Decision{Status: approval.Approved, Version: occupancy.Version}
	if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), otherAccount, raceApprovalAccount, raceApprovalZone, admin, occupancy.ID, decision); !errors.Is(err, identity.ErrWorkIneligible) {
		t.Fatalf("review from wrong session account: %v", err)
	}
	if _, err := f.store.RequestZoneAction(t.Context(), otherAccount, raceApprovalAccount, raceApprovalZone, admin, identity.WorkflowCommand{Kind: "zone-admin-appointment", RequestID: "wrong-account-appointment"}, false); !errors.Is(err, identity.ErrWorkIneligible) {
		t.Fatalf("appointment from wrong session account: %v", err)
	}
	if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, occupancy.ID, decision); err != nil {
		t.Fatal(err)
	}
	appointment := requestApprovalRaceUnit(t, f.store, applicant, raceApprovalUnit, "unit-admin-appointment", "independent-admin")
	claim := requestApprovalRaceUnit(t, f.store, applicant, raceApprovalUnit, "unit-ownership-claim", "independent-ownership")
	requireApprovalRaceState(t, appointment, approval.Pending, approval.ActivationWaiting)
	requireApprovalRaceState(t, claim, approval.Pending, approval.ActivationWaiting)
	if _, err := f.store.ReviewParentUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, admin, claim.ID, approval.Decision{Status: approval.Rejected, Version: claim.Version}); err != nil {
		t.Fatal(err)
	}
	requireApprovalRaceState(t, f.workflow(t, appointment.ID), approval.Pending, approval.ActivationWaiting)
	if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, appointment.ID, approval.Decision{Status: approval.Approved, Version: appointment.Version}); err != nil {
		t.Fatal(err)
	}
	requireApprovalRaceState(t, f.workflow(t, appointment.ID), approval.Approved, approval.ActivationEffective)
}

func TestUnitApprovalWithdrawalBoundToGrant(t *testing.T) {
	f := makeApprovalRaceFixture(t, testdb.Start(t), 2, 2)
	admin, applicant := f.users[0], f.users[1]
	f.firstUnitAdmin(t, admin)
	occupancy := requestApprovalRaceUnit(t, f.store, applicant, raceApprovalUnit, "unit-membership", "withdrawal-bound-occupancy")
	decision := approval.Decision{Status: approval.Approved, Version: occupancy.Version}
	if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, occupancy.ID, decision); err != nil {
		t.Fatal(err)
	}
	manual := f.newStore(t, map[string]approval.Mode{"unit-membership-withdrawal": approval.ModeManual})
	withdrawal := requestApprovalRaceUnit(t, manual, applicant, raceApprovalUnit, "unit-membership-withdrawal", "withdrawal-pending")
	requireApprovalRaceState(t, withdrawal, approval.Pending, approval.ActivationWaiting)
	if _, err := manual.RequestUnitAction(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, identity.WorkflowCommand{Kind: "unit-membership-correction", RequestID: "withdrawal-replaces-grant", TargetID: applicant, UnitID: raceApprovalUnit, Reason: "Corrected occupancy"}, false); err != nil {
		t.Fatal(err)
	}
	requireApprovalRaceState(t, f.workflow(t, withdrawal.ID), approval.Superseded, approval.ActivationClosed)
	if _, err := manual.RequestUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, applicant, identity.UnitWorkflowInput{Kind: "unit-membership-withdrawal", UnitID: raceApprovalUnit, RequestID: "withdrawal-without-grant"}); !errors.Is(err, approval.ErrConflict) {
		t.Fatalf("withdrawal without an active association: %v", err)
	}
	replacement := requestApprovalRaceUnit(t, manual, applicant, raceApprovalUnit, "unit-membership", "withdrawal-replacement-occupancy")
	if _, err := manual.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, replacement.ID, approval.Decision{Status: approval.Approved, Version: replacement.Version}); err != nil {
		t.Fatal(err)
	}
	if _, err := manual.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, withdrawal.ID, approval.Decision{Status: approval.Approved, Version: withdrawal.Version}); !errors.Is(err, approval.ErrConflict) {
		t.Fatalf("stale withdrawal could change the replacement association: %v", err)
	}
	if got := f.activeCount(t, raceApprovalUnit, applicant, "occupancy"); got != 1 {
		t.Fatalf("replacement occupancy removed: %d", got)
	}
}

func TestUnitApprovalRejoinFromDifferentAccount(t *testing.T) {
	f := makeApprovalRaceFixture(t, testdb.Start(t), 1, 1)
	member := f.users[0]
	for _, kind := range []string{"unit-membership", "unit-ownership-claim"} {
		w := requestApprovalRaceUnit(t, f.store, member, raceApprovalUnit, kind, "first-account-"+kind)
		requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)
	}
	withdrawal, err := f.store.RequestZoneWithdrawal(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, member, "depart-first-account")
	if err != nil {
		t.Fatal(err)
	}
	requireApprovalRaceState(t, withdrawal, approval.Approved, approval.ActivationEffective)
	const secondAccount = "approval-rejoin-account"
	f.exec(t, `INSERT INTO identity_operator_accounts(id,display_name,status,created_at) VALUES($1,'Other','active',now())`, secondAccount)
	join, err := f.store.CreateZoneJoinSelection(t.Context(), member, secondAccount, raceApprovalAccount, raceApprovalZone, 12.9, 77.6, time.Now(), identity.AssociationSelection{
		RequestID: "second-account-join", UnitID: raceApprovalUnit, Relationship: identity.RelationshipOccupyingOwner, RequestUnitAdmin: true,
	})
	if err != nil || join.Status != "approved" || len(join.Workflows) != 3 {
		t.Fatalf("rejoin: %+v %v", join, err)
	}
	for _, w := range join.Workflows {
		if w.Status != approval.Approved || w.Activation != approval.ActivationEffective {
			t.Fatalf("rejoined association failed prerequisites: %+v", w)
		}
	}
	var newCount, oldCount int
	if err = f.db.QueryRowContext(t.Context(), `SELECT count(*) FILTER(WHERE operator_account_id=$1 AND active),count(*) FILTER(WHERE operator_account_id=$2 AND active) FROM identity_unit_associations WHERE user_id=$3 AND zone_id=$4`, secondAccount, raceApprovalAccount, member, raceApprovalZone).Scan(&newCount, &oldCount); err != nil || newCount != 2 || oldCount != 0 {
		t.Fatalf("rejoined associations have wrong member account: current=%d previous=%d %v", newCount, oldCount, err)
	}
}

func TestMemberDirectoryZonityAdminEligibility(t *testing.T) {
	f := makeApprovalRaceFixture(t, testdb.Start(t), 1, 3)
	member, localApplicant, sharedApplicant := f.users[0], f.users[1], f.users[2]
	const otherAccount = "shared-membership-account"
	f.exec(t, `INSERT INTO identity_operator_accounts(id,display_name,status,created_at) VALUES($1,'Other','active',now())`, otherAccount)
	const origin = "https://directory-eligibility.fixture"
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		account := raceApprovalAccount
		if user == sharedApplicant {
			account = otherAccount
		}
		_ = json.NewEncoder(w).Encode(identity.Principal{ApplicationUserID: user, OperatorAccountID: account, Audience: "customer", ChannelID: "customer-web", AuthMethod: "mobile_otp"})
	}))
	defer auth.Close()
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(identity.Zone{ID: raceApprovalZone, Name: "Shared Zonity", OperatorAccountID: raceApprovalAccount, AccessScope: "platform_shared", ZoneType: "residential", Latitude: 12.9, Longitude: 77.6})
	}))
	defer geo.Close()
	reader, err := identity.NewHTTPGeoZoneReader(geo.URL, []byte(strings.Repeat("x", 32)), geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewOnboardingService(f.store, origin, identity.HTTPPrincipalResolver{URL: auth.URL, Client: auth.Client()})
	service.SetGeoZoneReader(reader)
	handler := identity.HTTPHandler{Service: service, AllowedOrigin: origin}
	check := func(user, path string, want bool, units bool) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.AddCookie(&http.Cookie{Name: identity.SessionCookieName, Value: user})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		var body struct {
			CanRequestZonityAdmin *bool             `json:"can_request_zonity_admin"`
			Units                 []json.RawMessage `json:"units"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil || body.CanRequestZonityAdmin == nil || *body.CanRequestZonityAdmin != want || (units && len(body.Units) != 2) {
			t.Fatalf("Zonity Admin eligibility for %s: %d %s", user, response.Code, response.Body)
		}
	}
	directory := "/api/app/v1/onboarding/units?zonity_id=" + raceApprovalZone
	nearby := directory + "&latitude=12.9&longitude=77.6"
	workflows := "/api/app/v1/onboarding/workflows?zonity_id=" + raceApprovalZone
	check(member, directory, true, true)
	check(member, workflows, true, false)
	check(localApplicant, nearby, true, true)
	check(localApplicant, workflows, false, false)
	check(sharedApplicant, nearby, false, true)
	selection := identity.AssociationSelection{RequestID: "shared-account-selection", UnitID: raceApprovalUnit, Relationship: identity.RelationshipOccupyingOwner, RequestUnitAdmin: true, RequestZoneAdmin: true}
	if _, err := f.store.CreateZoneJoinSelection(t.Context(), sharedApplicant, otherAccount, raceApprovalAccount, raceApprovalZone, 12.9, 77.6, time.Now(), selection); !errors.Is(err, identity.ErrWorkIneligible) {
		t.Fatalf("foreign-account Zonity Admin request: %v", err)
	}
	selection.RequestZoneAdmin = false
	request, err := f.store.CreateZoneJoinSelection(t.Context(), sharedApplicant, otherAccount, raceApprovalAccount, raceApprovalZone, 12.9, 77.6, time.Now(), selection)
	if err != nil || request.Status != "approved" || len(request.Workflows) != 3 {
		t.Fatalf("shared Zonity occupancy and owner/Admin association: %+v %v", request, err)
	}
	check(sharedApplicant, directory, false, true)
	check(sharedApplicant, workflows, false, false)
	f.exec(t, `UPDATE identity_zone_memberships SET membership_type='non_resident' WHERE user_id=$1`, member)
	check(member, directory, false, true)
	check(member, workflows, false, false)
}

func TestApprovalDurableReconciliationEnqueuesActivation(t *testing.T) {
	f := makeApprovalRaceFixture(t, testdb.Start(t), 2, 2)
	admin, applicant := f.users[0], f.users[1]
	f.firstUnitAdmin(t, admin)
	pending := requestApprovalRaceUnit(t, f.store, applicant, raceApprovalUnit, "unit-membership", "durable-pending-admission")
	requireApprovalRaceState(t, pending, approval.Pending, approval.ActivationWaiting)
	// The pending request is already processed. Only a subsequent scope event
	// may activate it after the last Unit Admin resigns.
	fixture := notificationFixture{db: f.db, store: f.store}
	fixture.drain(t)
	pool := approvalRuntimePool(t, approvalTestConfig(t, f.db))
	contended := make(chan struct{}, 1)
	runtime, err := durable.Start(t.Context(), pool, "identity-reconciliation-test", func(ctx context.Context, eventID string) error {
		err := f.store.ProcessApprovalEvent(ctx, eventID)
		if err != nil && strings.Contains(err.Error(), "candidate is locked") {
			select {
			case contended <- struct{}{}:
			default:
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	f.store.SetApprovalEventSink(runtime)
	lock, err := f.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	var user string
	if err = lock.QueryRowContext(t.Context(), `SELECT id FROM identity_users WHERE id=$1 FOR NO KEY UPDATE`, applicant).Scan(&user); err != nil {
		t.Fatal(err)
	}
	resigned := requestApprovalRaceUnit(t, f.store, admin, raceApprovalUnit, "unit-admin-resignation", "durable-admin-resigns")
	requireApprovalRaceState(t, resigned, approval.Approved, approval.ActivationEffective)
	select {
	case <-contended:
	case <-time.After(15 * time.Second):
		t.Fatal("DBOS callback did not encounter the contended candidate")
	}
	if err = lock.Rollback(); err != nil {
		t.Fatal(err)
	}
	wantVersion := pending.Version + 2
	deadline := time.Now().Add(20 * time.Second)
	for {
		var processed bool
		if err = f.db.QueryRowContext(t.Context(), `SELECT EXISTS(SELECT 1 FROM approval_events WHERE workflow_id=$1 AND version=$2 AND processed_at IS NOT NULL)`, pending.ID, wantVersion).Scan(&processed); err != nil {
			t.Fatal(err)
		}
		if processed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("DBOS did not process the activation event enqueued inside the reconciliation callback")
		}
		time.Sleep(40 * time.Millisecond)
	}
	waitApprovalEvent(t, f.db, resigned.ID, resigned.Version)
	requireApprovalRaceState(t, f.workflow(t, pending.ID), approval.Approved, approval.ActivationEffective)
}
