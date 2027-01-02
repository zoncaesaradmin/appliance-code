//go:build integration

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

const lifecycleSecondZone = "34a283fa-04dd-4f6e-a786-6632e82fd6a4"
const lifecycleThirdZone = "5d1209b0-ec90-484b-9aec-01a005a43c47"

func (f *approvalScenarioFixture) zoneAction(zone, actor string, input identity.WorkflowCommand, parent bool) approval.Workflow {
	f.t.Helper()
	w, err := f.store.RequestZoneAction(f.t.Context(), scenarioAccount, scenarioAccount, zone, actor, input, parent)
	if err != nil {
		f.t.Fatalf("%s: %v", input.RequestID, err)
	}
	return w
}

func (f *approvalScenarioFixture) zoneReview(zone, reviewer string, w approval.Workflow, decision approval.Status) approval.Workflow {
	f.t.Helper()
	updated, err := f.store.ReviewZoneWorkflow(f.t.Context(), scenarioAccount, zone, reviewer, w.ID, approval.Decision{Status: decision, Version: w.Version})
	if err != nil {
		f.t.Fatalf("review %s: %v", w.ID, err)
	}
	return updated
}

func (f *approvalScenarioFixture) createZone(zone string, i int) string {
	f.t.Helper()
	if err := f.store.EnsureZoneReference(f.t.Context(), scenarioAccount, zone, "residential"); err != nil {
		f.t.Fatal(err)
	}
	user := f.user(i)
	f.exec(`INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES($1,$2,$3,'active',now(),'resident')`, user, scenarioAccount, zone)
	f.exec(`INSERT INTO identity_work_enrollments(user_id,work_type) VALUES($1,'office')`, user)
	f.exec(`INSERT INTO identity_offices(operator_account_id,zonity_id) VALUES($1,$2)`, scenarioAccount, zone)
	f.exec(`INSERT INTO identity_office_assignments(operator_account_id,zonity_id,user_id,role) VALUES($1,$2,$3,'admin')`, scenarioAccount, zone, user)
	return user
}

func (f *approvalScenarioFixture) activeClass(user, zone string, class identity.MembershipType, want int) {
	f.t.Helper()
	f.count(want, `SELECT COUNT(*) FROM identity_zone_memberships WHERE user_id=$1 AND zone_id=$2 AND membership_type=$3 AND status='active'`, user, zone, class)
}

func TestZoneLifecycleScenarios(t *testing.T) {
	cluster := testdb.Start(t)
	defaultPolicy := approval.Policy{}
	t.Run("ID12_zone_creation_proposal_uses_manual_workflow", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaultPolicy)
		member := f.user(8)
		for i := 0; i < 2; i++ {
			request, err := f.store.CreateZoneCreationRequest(t.Context(), member, scenarioAccount, "Proposed Zonity", time.Now())
			if err != nil || request.Status != "pending" {
				t.Fatalf("proposal: %+v %v", request, err)
			}
		}
		items, err := f.store.ListZoneCreationWorkflows(t.Context(), scenarioAccount)
		if err != nil || len(items) != 1 || items[0].Status != approval.Pending || items[0].Policy.Mode != approval.ModeManual {
			t.Fatalf("proposal workflow: %+v %v", items, err)
		}
		proposal := items[0]
		if _, err = f.store.ReviewZoneCreationWorkflow(t.Context(), scenarioAccount, member, proposal.ID, approval.Decision{Status: approval.Approved, Version: proposal.Version}); err == nil {
			t.Fatal("applicant approved own proposal")
		}
		if _, err = f.store.ReviewZoneCreationWorkflow(t.Context(), "another-account", "operator", proposal.ID, approval.Decision{Status: approval.Approved, Version: proposal.Version}); err == nil {
			t.Fatal("foreign operator approved proposal")
		}
		key := strings.Repeat("p", 48)
		h := identity.HTTPHandler{Service: identity.NewOnboardingService(f.store, "", nil), ProviderInternalKey: key}
		path := "/internal/v1/provider-zonities/zone-creation-requests?operator_account_id=" + scenarioAccount + "&actor_id=operator"
		call := func(method, body, token string, want int) []byte {
			t.Helper()
			r := httptest.NewRequest(method, path, strings.NewReader(body))
			r.Header.Set("X-Appliance-Internal-Auth", token)
			r.Header.Set("Content-Type", "application/json")
			res := testdb.TraceHTTP(t, h, r)
			if res.Code != want {
				t.Fatalf("%d %s", res.Code, res.Body)
			}
			return res.Body.Bytes()
		}
		call(http.MethodGet, "", "", 403)
		call(http.MethodGet, "", key, 200)
		data, _ := json.Marshal(map[string]any{"request_id": proposal.ID, "decision": approval.Decision{Status: approval.Approved, Version: proposal.Version}})
		call(http.MethodPatch, string(data), "", 403)
		call(http.MethodPatch, string(data), key, 200)
		reviewed, err := f.store.ReviewZoneCreationWorkflow(t.Context(), scenarioAccount, "operator", proposal.ID, approval.Decision{Status: approval.Approved, Version: proposal.Version})
		if err != nil || reviewed.Activation != approval.ActivationEffective {
			t.Fatalf("operator review: %+v %v", reviewed, err)
		}
		f.count(1, `SELECT COUNT(*) FROM identity_zone_creation_requests WHERE user_id=$1 AND status='accepted'`, member)
		f.count(0, `SELECT COUNT(*) FROM identity_zone_memberships WHERE user_id=$1`, member)
		f.count(1, `SELECT COUNT(*) FROM identity_zones`)
	})
	t.Run("E01_E02_E23_E24_classification_and_eligibility", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaultPolicy)
		reviewer := f.parentAdmin(1)
		member := f.member(2)
		request := identity.WorkflowCommand{Kind: "zone-membership-amendment", RequestID: "class", MembershipType: identity.MembershipTypeNonResident}
		w := f.zoneAction(scenarioZone, member, request, false)
		if w.Status != approval.Pending {
			t.Fatalf("expected review: %+v", w)
		}
		f.activeClass(member, scenarioZone, identity.MembershipTypeResident, 1)
		approved := f.zoneReview(scenarioZone, reviewer, w, approval.Approved)
		if approved.Activation != approval.ActivationEffective {
			t.Fatalf("amendment not active: %+v", approved)
		}
		f.activeClass(member, scenarioZone, identity.MembershipTypeNonResident, 1)
		f.activeClass(member, scenarioZone, identity.MembershipTypeResident, 0)
		other := f.member(3)
		f.createZone(lifecycleSecondZone, 4)
		f.exec(`INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES($1,$2,$3,'active',now(),'non_resident')`, other, scenarioAccount, lifecycleSecondZone)
		request.RequestID = "class-limit"
		if _, err := f.store.RequestZoneAction(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, other, request, false); !errors.Is(err, identity.ErrMembershipLimit) {
			t.Fatalf("class limit: %v", err)
		}
		f.activeClass(other, scenarioZone, identity.MembershipTypeResident, 1)
		occupancy := f.member(5)
		f.grant(occupancy, scenarioUnit, "unit-membership", "occupancy")
		request.RequestID = "class-occupancy"
		if _, err := f.store.RequestZoneAction(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, occupancy, request, false); !errors.Is(err, identity.ErrMembershipLinked) {
			t.Fatalf("incompatible occupancy: %v", err)
		}
		request.RequestID = "class-self"
		w = f.zoneAction(scenarioZone, reviewer, request, false)
		if w.Status != approval.Pending {
			t.Fatalf("sole admin should count: %+v", w)
		}
		if _, err := f.store.ReviewZoneWorkflow(t.Context(), scenarioAccount, scenarioZone, reviewer, w.ID, approval.Decision{Status: approval.Approved, Version: w.Version}); err == nil {
			t.Fatal("self-review succeeded")
		}
		f.activeClass(reviewer, scenarioZone, identity.MembershipTypeResident, 1)
	})
	t.Run("E08_E09_explicit_move_preserves_source_and_rechecks_stale_source", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaultPolicy)
		member := f.member(1)
		f.grant(member, scenarioUnit, "unit-membership", "source-occupancy")
		reviewer := f.createZone(lifecycleSecondZone, 3)
		otherReviewer := f.createZone(lifecycleThirdZone, 4)
		request := identity.WorkflowCommand{Kind: "zone-membership-amendment", RequestID: "move-rejected", MembershipType: identity.MembershipTypeResident, SourceZoneID: scenarioZone}
		rejected := f.zoneAction(lifecycleSecondZone, member, request, false)
		if rejected.Status != approval.Pending {
			t.Fatalf("move not pending: %+v", rejected)
		}
		f.activeClass(member, scenarioZone, identity.MembershipTypeResident, 1)
		f.activeClass(member, lifecycleSecondZone, identity.MembershipTypeResident, 0)
		f.zoneReview(lifecycleSecondZone, reviewer, rejected, approval.Rejected)
		f.activeClass(member, scenarioZone, identity.MembershipTypeResident, 1)
		request.RequestID = "move-success"
		accepted := f.zoneAction(lifecycleSecondZone, member, request, false)
		request.RequestID = "move-stale"
		stale := f.zoneAction(lifecycleThirdZone, member, request, false)
		f.zoneReview(lifecycleSecondZone, reviewer, accepted, approval.Approved)
		f.activeClass(member, scenarioZone, identity.MembershipTypeResident, 0)
		f.activeClass(member, lifecycleSecondZone, identity.MembershipTypeResident, 1)
		f.count(0, `SELECT COUNT(*) FROM identity_unit_associations WHERE user_id=$1 AND zone_id=$2 AND active`, member, scenarioZone)
		if _, err := f.store.ReviewZoneWorkflow(t.Context(), scenarioAccount, lifecycleThirdZone, otherReviewer, stale.ID, approval.Decision{Status: approval.Approved, Version: stale.Version}); err == nil {
			t.Fatal("stale move succeeded")
		}
		f.activeClass(member, lifecycleSecondZone, identity.MembershipTypeResident, 1)
		f.activeClass(member, lifecycleThirdZone, identity.MembershipTypeResident, 0)
	})
	t.Run("A11_A12_nomination_requires_candidate_acceptance", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaultPolicy)
		reviewer, candidate := f.parentAdmin(1), f.member(2)
		input := identity.WorkflowCommand{Kind: "zone-admin-appointment", RequestID: "nom1", TargetID: candidate}
		w := f.zoneAction(scenarioZone, reviewer, input, true)
		if w.Status != approval.Approved || w.Activation != approval.ActivationWaiting || !w.AcceptanceRequired {
			t.Fatalf("not consent-gated: %+v", w)
		}
		f.count(0, `SELECT COUNT(*) FROM identity_office_assignments WHERE user_id=$1 AND active`, candidate)
		other := f.member(3)
		accept := identity.WorkflowCommand{Kind: "accept-invitation", ReferenceID: w.ID, Version: w.Version}
		if _, err := f.store.TransitionApprovalWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, other, accept, false); err == nil {
			t.Fatal("other user accepted nomination")
		}
		cancelled, err := f.store.TransitionApprovalWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, candidate, identity.WorkflowCommand{Kind: "withdraw-request", ReferenceID: w.ID, Version: w.Version, Reason: "declined"}, false)
		if err != nil || cancelled.Activation != approval.ActivationClosed {
			t.Fatalf("decline: %+v %v", cancelled, err)
		}
		input.RequestID = "nom2"
		w = f.zoneAction(scenarioZone, reviewer, input, true)
		accepted, err := f.store.TransitionApprovalWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, candidate, identity.WorkflowCommand{Kind: "accept-invitation", ReferenceID: w.ID, Version: w.Version}, false)
		if err != nil || accepted.Activation != approval.ActivationEffective || accepted.AcceptedAt == nil {
			t.Fatalf("accept: %+v %v", accepted, err)
		}
		f.count(1, `SELECT COUNT(*) FROM identity_office_assignments WHERE user_id=$1 AND active AND role='admin'`, candidate)
		f.activeClass(candidate, scenarioZone, identity.MembershipTypeResident, 1)
	})
	t.Run("M20_E17_E18_E22_correction_and_restricted_reapplication", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaultPolicy)
		reviewer := f.parentAdmin(1)
		member := f.user(2)
		if _, err := f.store.CreateZoneJoinRequest(t.Context(), member, scenarioAccount, scenarioZone, identity.MembershipTypeResident, 1, 2, time.Now()); err != nil {
			t.Fatal(err)
		}
		getJoin := func() approval.Workflow {
			var raw []byte
			if err := f.db.QueryRow(`SELECT body FROM approval_workflows WHERE target_id=$1 AND workflow_key='zone-membership' ORDER BY created_at DESC,id DESC LIMIT 1`, member).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			w, err := approval.ScanWorkflow(f.db.QueryRow(`SELECT $1::jsonb`, raw))
			if err != nil {
				t.Fatal(err)
			}
			return w
		}
		first := getJoin()
		f.zoneReview(scenarioZone, reviewer, first, approval.Rejected)
		if _, err := f.store.CreateZoneJoinRequest(t.Context(), member, scenarioAccount, scenarioZone, identity.MembershipTypeResident, 1, 2, time.Now()); err != nil {
			t.Fatal(err)
		}
		second := getJoin()
		if second.ID == first.ID {
			t.Fatal("reapplication reused rejected request")
		}
		f.zoneReview(scenarioZone, reviewer, second, approval.Approved)
		f.zoneAction(scenarioZone, reviewer, identity.WorkflowCommand{Kind: "zone-membership-correction", RequestID: "revoke-member", TargetID: member, Reason: "incorrect association"}, true)
		f.activeClass(member, scenarioZone, identity.MembershipTypeResident, 0)
		if _, err := f.store.CreateZoneJoinRequest(t.Context(), member, scenarioAccount, scenarioZone, identity.MembershipTypeResident, 1, 2, time.Now()); err == nil {
			t.Fatal("corrective revoke bypassed")
		}
		f.zoneAction(scenarioZone, reviewer, identity.WorkflowCommand{Kind: "zone-membership-correction", RequestID: "restore-member", TargetID: member, Reason: "correction resolved", MembershipType: identity.MembershipTypeResident}, true)
		f.activeClass(member, scenarioZone, identity.MembershipTypeResident, 1)
		other := f.parentAdmin(3)
		f.zoneAction(scenarioZone, reviewer, identity.WorkflowCommand{Kind: "zone-admin-revocation", RequestID: "revoke-admin", TargetID: other, Reason: "role revoked"}, true)
		f.activeClass(other, scenarioZone, identity.MembershipTypeResident, 1)
		f.count(0, `SELECT COUNT(*) FROM identity_office_assignments WHERE user_id=$1 AND active`, other)
		if _, err := f.store.RequestZoneAdminWorkflow(t.Context(), scenarioAccount, scenarioZone, other, "admin-reapply"); err == nil {
			t.Fatal("revoked admin reapplication bypassed")
		}
	})
	t.Run("A17_A19_P08_last_admin_resignation_reevaluates_pending_admission", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaultPolicy)
		reviewer := f.parentAdmin(1)
		member := f.user(2)
		pending, err := f.store.CreateZoneJoinRequest(t.Context(), member, scenarioAccount, scenarioZone, identity.MembershipTypeResident, 1, 2, time.Now())
		if err != nil || pending.Status != "pending" {
			t.Fatalf("pending join: %+v %v", pending, err)
		}
		w := f.zoneAction(scenarioZone, reviewer, identity.WorkflowCommand{Kind: "zone-admin-resignation", RequestID: "resign"}, false)
		if w.Activation != approval.ActivationEffective {
			t.Fatalf("resignation: %+v", w)
		}
		f.count(0, `SELECT COUNT(*) FROM identity_office_assignments WHERE user_id=$1 AND active`, reviewer)
		f.activeClass(member, scenarioZone, identity.MembershipTypeResident, 1)
		f.count(1, `SELECT COUNT(*) FROM approval_workflows WHERE target_id=$1 AND workflow_key='zone-membership' AND activation='effective' AND body->>'reviewed_by'='system-policy'`, member)
		again, err := f.store.RequestZoneAdminWorkflow(t.Context(), scenarioAccount, scenarioZone, reviewer, "resigned-reapply")
		if err != nil || again.Activation != approval.ActivationEffective {
			t.Fatalf("reapply: %+v %v", again, err)
		}
	})
}
