//go:build integration

package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

const (
	raceApprovalAccount = identity.DefaultOperatorAccountID
	raceApprovalZone    = "33191658-1ce2-4f70-9247-8f7510dc46ed"
	raceApprovalUnit    = "approval-race-unit"
	raceApprovalUnit2   = "approval-race-unit-2"
)

type approvalRaceFixture struct {
	db    *sql.DB
	store *identity.PostgresStore
	users []string
}

func makeApprovalRaceFixture(t *testing.T, cluster *testdb.Cluster, residentCount, totalCount int) *approvalRaceFixture {
	t.Helper()
	db := cluster.Open(t, authProductionDDL(t))
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewPostgresStore(db, []byte(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureZoneReference(t.Context(), raceApprovalAccount, raceApprovalZone, "residential"); err != nil {
		t.Fatal(err)
	}
	f := &approvalRaceFixture{db: db, store: store}
	for i := 0; i < totalCount; i++ {
		user := fmt.Sprintf("%032x", i+1)
		f.users = append(f.users, user)
		f.exec(t, `INSERT INTO identity_users(id,phone,created_at) VALUES($1,$2,now())`, user, fmt.Sprintf("+199999940%02d", i))
		if i < residentCount {
			f.exec(t, `INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type)
 VALUES($1,$2,$3,'active',now(),'resident')`, user, raceApprovalAccount, raceApprovalZone)
		}
	}
	f.exec(t, `INSERT INTO identity_unit_directories(operator_account_id,zone_id,directory) VALUES($1,$2,$3::jsonb)`,
		raceApprovalAccount, raceApprovalZone, `{"revision":1,"layout":"apartment","premises":[{"code":"R","units":[{"id":"approval-race-unit","portion":"001"},{"id":"approval-race-unit-2","portion":"002"}]}]}`)
	return f
}

func (f *approvalRaceFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *approvalRaceFixture) newStore(t *testing.T, modes map[string]approval.Mode) *identity.PostgresStore {
	t.Helper()
	store, err := identity.NewPostgresStoreWithPolicy(f.db, []byte(strings.Repeat("x", 32)), approval.Policy{Workflows: modes})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func requestApprovalRaceUnit(t *testing.T, store *identity.PostgresStore, user, unit, kind, id string) approval.Workflow {
	t.Helper()
	w, err := store.RequestUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, user, identity.UnitWorkflowInput{RequestID: id, UnitID: unit, Kind: kind})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func requireApprovalRaceState(t *testing.T, w approval.Workflow, status approval.Status, activation approval.Activation) {
	t.Helper()
	if w.Status != status || w.Activation != activation {
		t.Fatalf("%s: got status %s activation %s, want %s/%s", w.ID, w.Status, w.Activation, status, activation)
	}
}

func (f *approvalRaceFixture) activeCount(t *testing.T, unit, user, relationship string) int {
	t.Helper()
	var count int
	if err := f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship=$5 AND active`, raceApprovalAccount, raceApprovalZone, unit, user, relationship).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func (f *approvalRaceFixture) eventCount(t *testing.T, id string) int {
	t.Helper()
	var count int
	if err := f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM approval_events WHERE workflow_id=$1`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func (f *approvalRaceFixture) workflow(t *testing.T, id string) approval.Workflow {
	t.Helper()
	w, err := approval.ScanWorkflow(f.db.QueryRowContext(t.Context(), `SELECT body FROM approval_workflows WHERE id=$1`, id))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (f *approvalRaceFixture) firstUnitAdmin(t *testing.T, user string) {
	t.Helper()
	for _, kind := range []string{"unit-membership", "unit-ownership-claim", "unit-admin-appointment"} {
		w := requestApprovalRaceUnit(t, f.store, user, raceApprovalUnit, kind, "first-"+kind)
		requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)
	}
}

func TestApprovalPolicyRevisionAndPrerequisiteRaces(t *testing.T) {
	cluster := testdb.Start(t)
	t.Run("P03_P04_P07_OPS05_pinned_policy_and_auto_prerequisites", func(t *testing.T) {
		f := makeApprovalRaceFixture(t, cluster, 4, 4)
		a, b, c, d := f.users[0], f.users[1], f.users[2], f.users[3]
		manual := f.newStore(t, map[string]approval.Mode{
			"unit-membership": approval.ModeManual, "unit-ownership-claim": approval.ModeManual,
		})
		waiting := requestApprovalRaceUnit(t, manual, a, raceApprovalUnit, "unit-membership", "manual-occupancy")
		owner := requestApprovalRaceUnit(t, manual, a, raceApprovalUnit2, "unit-ownership-claim", "manual-owner")
		requireApprovalRaceState(t, waiting, approval.Pending, approval.ActivationWaiting)
		requireApprovalRaceState(t, owner, approval.Pending, approval.ActivationWaiting)
		if _, err := manual.ReviewParentUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, b, owner.ID, approval.Decision{Status: approval.Approved, Version: owner.Version}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("unqualified ownership reviewer: %v", err)
		}
		if count := f.activeCount(t, raceApprovalUnit2, a, "ownership"); count != 0 {
			t.Fatalf("manual ownership with no reviewer activated: %d", count)
		}

		// A new service instance sees the new configuration, while old rows
		// still use their pinned rule even when reconciliation is triggered.
		automatic := f.newStore(t, map[string]approval.Mode{
			"unit-membership": approval.ModeAuto, "unit-admin-appointment": approval.ModeAuto,
		})
		for _, kind := range []string{"unit-membership", "unit-ownership-claim", "unit-admin-appointment"} {
			w := requestApprovalRaceUnit(t, automatic, b, raceApprovalUnit, kind, "automatic-"+kind)
			requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)
			if w.ReviewedBy != "system-policy" || w.Reason != string(w.Policy.Mode) || w.Policy.Revision == "" {
				t.Fatalf("missing policy audit: %+v", w)
			}
		}
		if got := f.workflow(t, waiting.ID); got.Policy != waiting.Policy || got.Version != waiting.Version || got.Status != approval.Pending {
			t.Fatalf("pending request changed policy or decision: %+v", got)
		}
		if count := f.eventCount(t, waiting.ID); count != 1 {
			t.Fatalf("reconciliation rewrote pinned manual request: %d events", count)
		}
		approved := requestApprovalRaceUnit(t, automatic, c, raceApprovalUnit, "unit-membership", "auto-with-admin")
		requireApprovalRaceState(t, approved, approval.Approved, approval.ActivationEffective)
		if approved.Policy.Mode != approval.ModeAuto || approved.Policy.Revision == waiting.Policy.Revision {
			t.Fatalf("new request did not pin new policy: %+v", approved.Policy)
		}
		if got := requestApprovalRaceUnit(t, automatic, a, raceApprovalUnit, "unit-membership", waiting.ID); got.Policy != waiting.Policy || got.ID != waiting.ID || got.Status != approval.Pending {
			t.Fatalf("retry substituted new policy: %+v", got)
		}
		different := requestApprovalRaceUnit(t, f.store, d, raceApprovalUnit, "unit-membership", "conditional-with-admin")
		requireApprovalRaceState(t, different, approval.Pending, approval.ActivationWaiting)
		if f.activeCount(t, raceApprovalUnit, d, "occupancy") != 0 {
			t.Fatal("conditional membership acquired active occupancy while awaiting Admin")
		}
		requireApprovalRaceState(t, requestApprovalRaceUnit(t, automatic, c, raceApprovalUnit2, "unit-membership", "vacant-unit-occupancy"), approval.Approved, approval.ActivationEffective)
		noOwner := requestApprovalRaceUnit(t, automatic, c, raceApprovalUnit2, "unit-admin-appointment", "auto-requires-owner")
		requireApprovalRaceState(t, noOwner, approval.Pending, approval.ActivationWaiting)
		if _, err := automatic.RequestUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, d, identity.UnitWorkflowInput{RequestID: "no-occupancy", UnitID: raceApprovalUnit2, Kind: "unit-admin-appointment"}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("auto Unit Admin without occupancy: %v", err)
		}
	})

	t.Run("P06_OPS04_incompatible_policy_rejected_before_store_use", func(t *testing.T) {
		f := makeApprovalRaceFixture(t, cluster, 1, 1)
		for _, modes := range []map[string]approval.Mode{
			{"unit-membership": approval.ModeAutoIfNoOwner},
			{"unit-ownership-claim": approval.ModeAuto},
			{"unit-admin-appointment": "invalid"},
		} {
			if _, err := identity.NewPostgresStoreWithPolicy(f.db, []byte(strings.Repeat("k", 32)), approval.Policy{Workflows: modes}); err == nil {
				t.Fatalf("accepted invalid domain policy: %v", modes)
			}
		}
		// An unrelated, known-valid policy belongs to another service.
		if _, err := identity.NewPostgresStoreWithPolicy(f.db, []byte(strings.Repeat("k", 32)), approval.Policy{Workflows: map[string]approval.Mode{"offering-participation": approval.ModeManual}}); err != nil {
			t.Fatalf("valid unrelated policy rejected: %v", err)
		}
		var count int
		if err := f.db.QueryRow(`SELECT count(*) FROM approval_workflows`).Scan(&count); err != nil || count != 0 {
			t.Fatalf("policy configuration changed workflow state: %d %v", count, err)
		}
	})
}

func TestApprovalPeerRaceAndLiveReviewerAuthority(t *testing.T) {
	cluster := testdb.Start(t)
	t.Run("P12_P13_P14_P15_P16_A13_A22_stale_version_and_concurrent_peer_decisions", func(t *testing.T) {
		f := makeApprovalRaceFixture(t, cluster, 3, 3)
		first, second, target := f.users[0], f.users[1], f.users[2]
		f.firstUnitAdmin(t, first)
		member := requestApprovalRaceUnit(t, f.store, second, raceApprovalUnit, "unit-membership", "second-occupant")
		reviewed, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, first, member.ID, approval.Decision{Status: approval.Approved, Version: member.Version})
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, reviewed, approval.Approved, approval.ActivationEffective)
		appointment := requestApprovalRaceUnit(t, f.store, second, raceApprovalUnit, "unit-admin-appointment", "second-admin")
		reviewed, err = f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, first, appointment.ID, approval.Decision{Status: approval.Approved, Version: appointment.Version})
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, reviewed, approval.Approved, approval.ActivationEffective)
		request := requestApprovalRaceUnit(t, f.store, target, raceApprovalUnit, "unit-membership", "competing-review")
		requireApprovalRaceState(t, request, approval.Pending, approval.ActivationWaiting)
		if again := requestApprovalRaceUnit(t, f.store, target, raceApprovalUnit, "unit-membership", request.ID); again.Version != request.Version || again.ID != request.ID {
			t.Fatalf("retry changed pending decision: %+v", again)
		}
		if duplicate := requestApprovalRaceUnit(t, f.store, target, raceApprovalUnit, "unit-membership", "alternate-key"); duplicate.ID != request.ID {
			t.Fatalf("duplicate compatible intent created separate request: %+v", duplicate)
		}
		if count := f.eventCount(t, request.ID); count != 1 {
			t.Fatalf("duplicate submissions produced new events: %d", count)
		}
		if _, err := f.store.RequestUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, target, identity.UnitWorkflowInput{RequestID: request.ID, UnitID: raceApprovalUnit2, Kind: "unit-membership"}); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("request key changed scope: %v", err)
		}
		if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, first, request.ID, approval.Decision{Status: approval.Approved, Version: request.Version + 1}); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("invalid decision version accepted: %v", err)
		}
		if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, target, request.ID, approval.Decision{Status: approval.Approved, Version: request.Version}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("self-approval accepted: %v", err)
		}
		if got := f.workflow(t, request.ID); got.Version != request.Version || got.Status != approval.Pending {
			t.Fatalf("stale/self review mutated pending request: %+v", got)
		}

		type result struct {
			actor    string
			decision approval.Decision
			w        approval.Workflow
			err      error
		}
		start := make(chan struct{})
		results := make(chan result, 2)
		for _, attempt := range []result{
			{actor: first, decision: approval.Decision{Status: approval.Approved, Version: request.Version, Reason: "Accept exact unit"}},
			{actor: second, decision: approval.Decision{Status: approval.Rejected, Version: request.Version, Reason: "Reject exact unit"}},
		} {
			replica := f.newStore(t, nil)
			go func(attempt result) {
				<-start
				attempt.w, attempt.err = replica.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, attempt.actor, request.ID, attempt.decision)
				results <- attempt
			}(attempt)
		}
		close(start)
		var winner result
		successes, conflicts := 0, 0
		for range 2 {
			got := <-results
			switch {
			case got.err == nil:
				successes++
				winner = got
			case errors.Is(got.err, approval.ErrConflict):
				conflicts++
			default:
				t.Errorf("unexpected peer review result: %v", got.err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("peer decision race: successes %d conflicts %d", successes, conflicts)
		}
		stored := f.workflow(t, request.ID)
		if stored.Status != winner.decision.Status || stored.ReviewedBy != winner.actor || stored.DecisionVersion != request.Version || stored.Reason != winner.decision.Reason {
			t.Fatalf("terminal actor/decision inconsistent with winning operation: %+v", stored)
		}
		expectedFacts, expectedActivation := 0, approval.ActivationClosed
		if winner.decision.Status == approval.Approved {
			expectedFacts, expectedActivation = 1, approval.ActivationEffective
		}
		if stored.Activation != expectedActivation || f.activeCount(t, raceApprovalUnit, target, "occupancy") != expectedFacts {
			t.Fatalf("terminal decision and resulting occupancy disagree: %+v", stored)
		}
		events := f.eventCount(t, request.ID)
		replay, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, winner.actor, request.ID, winner.decision)
		if err != nil || replay.Version != stored.Version || f.eventCount(t, request.ID) != events {
			t.Fatalf("identical replay changed terminal state/events: %+v %v", replay, err)
		}
	})

	t.Run("P12_P23_S08_A20_prior_reviewer_suspended_or_resigned", func(t *testing.T) {
		f := makeApprovalRaceFixture(t, cluster, 4, 4)
		first, second, target, other := f.users[0], f.users[1], f.users[2], f.users[3]
		f.firstUnitAdmin(t, first)
		member := requestApprovalRaceUnit(t, f.store, second, raceApprovalUnit, "unit-membership", "second-member")
		if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, first, member.ID, approval.Decision{Status: approval.Approved, Version: member.Version}); err != nil {
			t.Fatal(err)
		}
		appointment := requestApprovalRaceUnit(t, f.store, second, raceApprovalUnit, "unit-admin-appointment", "other-admin")
		if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, first, appointment.ID, approval.Decision{Status: approval.Approved, Version: appointment.Version}); err != nil {
			t.Fatal(err)
		}
		request := requestApprovalRaceUnit(t, f.store, target, raceApprovalUnit, "unit-membership", "reviewer-stale")
		f.exec(t, `UPDATE identity_users SET onboarding_state='suspended' WHERE id=$1`, first)
		decision := approval.Decision{Status: approval.Approved, Version: request.Version}
		if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, first, request.ID, decision); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("suspended Admin retained reviewer authority: %v", err)
		}
		// Suspension does not delete the accepted ownership association.
		if f.activeCount(t, raceApprovalUnit, first, "ownership") != 1 {
			t.Fatal("suspension deleted underlying ownership")
		}
		if got := f.workflow(t, request.ID); got.Version != request.Version || got.Status != approval.Pending {
			t.Fatalf("unauthorized review mutated pending decision: %+v", got)
		}
		w, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, second, request.ID, decision)
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)

		f.exec(t, `UPDATE identity_users SET onboarding_state='identified' WHERE id=$1`, first)
		requireApprovalRaceState(t, requestApprovalRaceUnit(t, f.store, second, raceApprovalUnit, "unit-admin-resignation", "voluntary-resignation"), approval.Approved, approval.ActivationEffective)
		otherRequest := requestApprovalRaceUnit(t, f.store, other, raceApprovalUnit, "unit-membership", "after-resignation")
		requireApprovalRaceState(t, otherRequest, approval.Pending, approval.ActivationWaiting)
		decision = approval.Decision{Status: approval.Approved, Version: otherRequest.Version}
		if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, second, otherRequest.ID, decision); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("resigned Admin retained reviewer authority: %v", err)
		}
		// Returning to eligibility restores the surviving assignment without
		// any second appointment; it does not restore a resigned assignment.
		w, err = f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, first, otherRequest.ID, decision)
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)
		if got := f.eventCount(t, "first-unit-admin-appointment"); got != 3 {
			t.Fatalf("temporarily ineligible role silently reappointed: %d events", got)
		}
	})
}

func TestApprovalIndependentDecisionBeforeAdmission(t *testing.T) {
	cluster := testdb.Start(t)
	t.Run("P10_P11_manual_ownership_before_membership_and_reviewer_departure", func(t *testing.T) {
		f := makeApprovalRaceFixture(t, cluster, 2, 3)
		first, second, claimant := f.users[0], f.users[1], f.users[2]
		appointment, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, first, "parent-first")
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, appointment, approval.Approved, approval.ActivationEffective)
		appointment, err = f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, second, "parent-second")
		if err != nil {
			t.Fatal(err)
		}
		appointment, err = f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, first, appointment.ID, approval.Decision{Status: approval.Approved, Version: appointment.Version})
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, appointment, approval.Approved, approval.ActivationEffective)
		requireApprovalRaceState(t, requestApprovalRaceUnit(t, f.store, second, raceApprovalUnit, "unit-ownership-claim", "incumbent"), approval.Approved, approval.ActivationEffective)
		join, err := f.store.CreateZoneJoinSelection(t.Context(), claimant, raceApprovalAccount, raceApprovalAccount, raceApprovalZone, 12.9, 77.6, time.Now(), identity.AssociationSelection{
			RequestID: "pending-join", UnitID: raceApprovalUnit, Relationship: identity.RelationshipNonOccupyingOwner,
		})
		if err != nil || join.Status != "pending" {
			t.Fatalf("candidate join: %+v %v", join, err)
		}
		var ownershipID string
		for _, w := range join.Workflows {
			if w.Kind == "unit-ownership-claim" {
				ownershipID = w.ID
			}
		}
		ownership := f.workflow(t, ownershipID)
		requireApprovalRaceState(t, ownership, approval.Pending, approval.ActivationWaiting)
		ownership, err = f.store.ReviewParentUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, first, ownership.ID, approval.Decision{
			Status: approval.Approved, Version: ownership.Version, Reason: "independent ownership review",
		})
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, ownership, approval.Approved, approval.ActivationWaiting)
		if f.activeCount(t, raceApprovalUnit, claimant, "ownership") != 0 {
			t.Fatal("human ownership approval bypassed the required membership prerequisite")
		}
		departed, err := f.store.RequestZoneWithdrawal(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, first, "parent-withdraws")
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, departed, approval.Approved, approval.ActivationEffective)
		var membershipID string
		var version int64
		if err := f.db.QueryRowContext(t.Context(), `SELECT id,version FROM approval_workflows WHERE workflow_key='zone-membership' AND target_id=$1`, claimant).Scan(&membershipID, &version); err != nil {
			t.Fatal(err)
		}
		decision := approval.Decision{Status: approval.Approved, Version: version}
		if _, err := f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, first, membershipID, decision); err == nil {
			t.Fatal("departed Zonity Admin still authorized to approve new membership")
		}
		got, err := f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, second, membershipID, decision)
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, got, approval.Approved, approval.ActivationEffective)
		activated := f.workflow(t, ownershipID)
		requireApprovalRaceState(t, activated, approval.Approved, approval.ActivationEffective)
		if activated.ReviewedBy != first || activated.Reason != ownership.Reason || activated.DecisionVersion != ownership.DecisionVersion || activated.Version != ownership.Version+1 {
			t.Fatalf("activation rewrote the departed reviewer's decision: old %+v; activated %+v", ownership, activated)
		}
		if f.activeCount(t, raceApprovalUnit, claimant, "ownership") != 1 || f.activeCount(t, raceApprovalUnit, claimant, "occupancy") != 0 {
			t.Fatal("non-occupying owner association did not activate independently")
		}
	})
}

func TestApprovalLifecycleCommands(t *testing.T) {
	cluster := testdb.Start(t)
	t.Run("P07_explicit_policy_reevaluation_and_immutable_approval", func(t *testing.T) {
		f := makeApprovalRaceFixture(t, cluster, 3, 3)
		parent, target, outsider := f.users[0], f.users[1], f.users[2]
		w, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, "policy-admin")
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)
		manual := f.newStore(t, map[string]approval.Mode{"unit-membership": approval.ModeManual})
		pending := requestApprovalRaceUnit(t, manual, target, raceApprovalUnit, "unit-membership", "policy-pending")
		automatic := f.newStore(t, map[string]approval.Mode{"unit-membership": approval.ModeAuto})
		command := identity.WorkflowCommand{Kind: "reevaluate-policy", ReferenceID: pending.ID, Version: pending.Version, Reason: "Approved installation policy revision"}
		if _, err := automatic.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, outsider, command, true); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("ordinary member changed pinned policy: %v", err)
		}
		stale := command
		stale.Version++
		if _, err := automatic.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, parent, stale, true); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("stale policy change accepted: %v", err)
		}
		w, err = automatic.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, parent, command, true)
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)
		if len(w.PolicyChanges) != 1 || w.PolicyChanges[0].Previous != pending.Policy || w.PolicyChanges[0].Actor != parent || w.PolicyChanges[0].Reason != command.Reason || w.Policy.Mode != approval.ModeAuto || w.ReviewedBy != "system-policy" {
			t.Fatalf("missing explicit policy revision and decision history: %+v", w)
		}
		replay, err := automatic.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, parent, command, true)
		if err != nil || replay.Version != w.Version || f.eventCount(t, w.ID) != 4 {
			t.Fatalf("policy reevaluation retry changed the already applied decision: %+v %v", replay, err)
		}
		command.Version = w.Version
		if _, err := manual.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, parent, command, true); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("completed decision policy changed: %v", err)
		}
		if f.eventCount(t, w.ID) != 4 || f.activeCount(t, raceApprovalUnit, target, "occupancy") != 1 {
			t.Fatal("policy revision, decision and activation did not commit exactly once")
		}
	})

	t.Run("O09_O10_O11_O12_P21_authorized_evidence_and_separate_concern", func(t *testing.T) {
		f := makeApprovalRaceFixture(t, cluster, 5, 5)
		parent, incumbent, claimant, outsider, otherParent := f.users[0], f.users[1], f.users[2], f.users[3], f.users[4]
		w, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, "evidence-parent")
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)
		w, err = f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, otherParent, "second-evidence-parent")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, w.ID, approval.Decision{Status: approval.Approved, Version: w.Version}); err != nil {
			t.Fatal(err)
		}
		first := requestApprovalRaceUnit(t, f.store, incumbent, raceApprovalUnit, "unit-ownership-claim", "established-owner")
		additional := requestApprovalRaceUnit(t, f.store, claimant, raceApprovalUnit, "unit-ownership-claim", "coowner-claim")
		requireApprovalRaceState(t, additional, approval.Pending, approval.ActivationWaiting)
		command := identity.WorkflowCommand{Kind: "endorse-ownership", ReferenceID: additional.ID, Version: additional.Version, Reason: "Support the co-owner claim"}
		if _, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, outsider, command, false); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("unassociated member endorsed a claim: %v", err)
		}
		if _, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, parent, command, true); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("non-owner parent fabricated owner evidence: %v", err)
		}
		w, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, incumbent, command, false)
		if err != nil || len(w.Evidence) != 1 || w.Evidence[0].Kind != "endorsement" || w.Status != approval.Pending {
			t.Fatalf("owner evidence granted or failed: %+v %v", w, err)
		}
		replay, err := f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, incumbent, command, false)
		if err != nil || replay.Version != w.Version || len(replay.Evidence) != 1 {
			t.Fatalf("duplicate evidence changed version: %+v %v", replay, err)
		}
		command.Kind, command.Reason = "contest-ownership", "Ownership records conflict"
		if _, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, incumbent, command, false); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("stale distinct contention accepted: %v", err)
		}
		command.Version = w.Version
		w, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, incumbent, command, false)
		if err != nil || len(w.Evidence) != 2 || !w.ReviewRequired || w.Status != approval.Pending || f.activeCount(t, raceApprovalUnit, incumbent, "ownership") != 1 {
			t.Fatalf("contention bypassed authority or did not retain review: %+v %v", w, err)
		}
		concern := identity.WorkflowCommand{Kind: "report-concern", RequestID: "independent-report", ReferenceID: first.ID, Version: first.Version, Reason: "Please review this association"}
		if _, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, outsider, concern, false); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("unrelated user filed concern: %v", err)
		}
		report, err := f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, incumbent, concern, false)
		if err != nil || report.ID == first.ID || report.Kind != "unit-association-concern" || report.Status != approval.Pending {
			t.Fatalf("concern did not create separate review: %+v %v", report, err)
		}
		concern.RequestID = "independent-report-retry-key"
		if replay, err := f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, incumbent, concern, false); err != nil || replay.ID != report.ID || replay.Version != report.Version {
			t.Fatalf("duplicate compatible report produced another concern: %+v %v", replay, err)
		}
		correction, err := f.store.RequestUnitAction(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, parent, identity.WorkflowCommand{Kind: "unit-ownership-correction", RequestID: "parent-ownership-correction", UnitID: raceApprovalUnit, TargetID: incumbent, Reason: "Review the ownership association", ReferenceID: first.ID}, true)
		if err != nil || correction.Status != approval.Pending {
			t.Fatalf("manual ownership correction was not pending: %+v %v", correction, err)
		}
		forgedCancel := identity.WorkflowCommand{Kind: "withdraw-request", ReferenceID: correction.ID, Version: correction.Version, Reason: "Affected owner declines correction"}
		if _, err := f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, incumbent, forgedCancel, false); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("affected user cancelled authorized corrective action: %v", err)
		}
		if _, err := f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, parent, forgedCancel, true); err != nil {
			t.Fatalf("current parent requester cannot withdraw own pending correction: %v", err)
		}
		if before := f.workflow(t, first.ID); before.Version != first.Version || before.Status != approval.Approved {
			t.Fatal("report rewrote original automatic approval")
		}
		var holds int
		if err = f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM identity_unit_ownership_holds`).Scan(&holds); err != nil || holds != 0 {
			t.Fatalf("ordinary concern imposed ownership hold: %d %v", holds, err)
		}
		// Parent-authorized dispute associated with a distinct effective fact.
		contested := identity.WorkflowCommand{Kind: "contest-ownership", RequestID: "authorized-dispute", ReferenceID: first.ID, Version: first.Version, Reason: "Parent review opened"}
		dispute, err := f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, parent, contested, true)
		if err != nil || dispute.ID == first.ID || dispute.Status != approval.Pending {
			t.Fatalf("authorized dispute not recorded: %+v %v", dispute, err)
		}
		if err = f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM identity_unit_ownership_holds WHERE workflow_id=$1`, dispute.ID).Scan(&holds); err != nil || holds != 1 {
			t.Fatalf("authorized dispute did not hold ownership review: %d %v", holds, err)
		}
		if _, err = f.store.ReviewParentUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, otherParent, dispute.ID, approval.Decision{Status: approval.Rejected, Version: dispute.Version}); err != nil {
			t.Fatal(err)
		}
		if err = f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM identity_unit_ownership_holds`).Scan(&holds); err != nil || holds != 0 {
			t.Fatalf("dismissed concern left review hold: %d %v", holds, err)
		}
		if _, err = f.store.ReviewParentUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, report.ID, approval.Decision{Status: approval.Approved, Version: report.Version}); err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, f.workflow(t, report.ID), approval.Approved, approval.ActivationEffective)
		if f.activeCount(t, raceApprovalUnit, incumbent, "ownership") != 1 || f.workflow(t, first.ID).Version != first.Version {
			t.Fatal("concern decision changed underlying ownership or historical approval")
		}
		requireApprovalRaceState(t, requestApprovalRaceUnit(t, f.store, incumbent, raceApprovalUnit, "unit-ownership-withdrawal", "owner-leaves-after-dispute"), approval.Approved, approval.ActivationEffective)
		if got := f.workflow(t, additional.ID); got.Status != approval.Pending || !got.ReviewRequired || len(got.Evidence) != 2 || f.activeCount(t, raceApprovalUnit, claimant, "ownership") != 0 {
			t.Fatalf("incumbent withdrawal downgraded prior contention: %+v", got)
		}
	})

	t.Run("A11_A12_E15_E21_accept_or_decline_race_and_supersede", func(t *testing.T) {
		f := makeApprovalRaceFixture(t, cluster, 3, 3)
		admin, nominee, other := f.users[0], f.users[1], f.users[2]
		f.firstUnitAdmin(t, admin)
		membership := requestApprovalRaceUnit(t, f.store, nominee, raceApprovalUnit, "unit-membership", "nominee-occupant")
		if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, membership.ID, approval.Decision{Status: approval.Approved, Version: membership.Version}); err != nil {
			t.Fatal(err)
		}
		invitation, err := f.store.RequestUnitAction(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, identity.WorkflowCommand{Kind: "unit-admin-appointment", RequestID: "explicit-nomination", UnitID: raceApprovalUnit, TargetID: nominee}, false)
		if err != nil {
			t.Fatal(err)
		}
		if !invitation.AcceptanceRequired || invitation.AcceptedAt != nil || invitation.RequestedBy != admin || invitation.ReviewedBy != admin {
			t.Fatalf("nomination missing actor or consent prerequisite: %+v", invitation)
		}
		requireApprovalRaceState(t, invitation, approval.Approved, approval.ActivationWaiting)
		accept := identity.WorkflowCommand{Kind: "accept-invitation", ReferenceID: invitation.ID, Version: invitation.Version}
		if _, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, other, accept, false); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("different candidate accepted invitation: %v", err)
		}
		decline := identity.WorkflowCommand{Kind: "withdraw-request", ReferenceID: invitation.ID, Version: invitation.Version, Reason: "Candidate declined"}
		type outcome struct {
			w   approval.Workflow
			err error
		}
		start, results := make(chan struct{}), make(chan outcome, 2)
		for _, command := range []identity.WorkflowCommand{accept, decline} {
			replica := f.newStore(t, nil)
			go func(command identity.WorkflowCommand) {
				<-start
				w, err := replica.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, nominee, command, false)
				results <- outcome{w, err}
			}(command)
		}
		close(start)
		successes := 0
		for range 2 {
			result := <-results
			if result.err == nil {
				successes++
			} else if !errors.Is(result.err, approval.ErrConflict) && !errors.Is(result.err, approval.ErrInvalid) {
				t.Fatalf("unexpected stale candidate transition: %+v", result)
			}
		}
		if successes != 1 {
			t.Fatalf("invitation acceptance and cancellation both committed: %d", successes)
		}
		stored := f.workflow(t, invitation.ID)
		var activeAdmins int
		if err = f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM identity_unit_admin_assignments WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND active`, raceApprovalAccount, raceApprovalZone, raceApprovalUnit, nominee).Scan(&activeAdmins); err != nil {
			t.Fatal(err)
		}
		if (stored.Activation == approval.ActivationEffective) != (activeAdmins == 1) || stored.Status != approval.Approved || f.activeCount(t, raceApprovalUnit, nominee, "occupancy") != 1 {
			t.Fatalf("invitation race altered membership or conflicted with grant: %+v %d", stored, activeAdmins)
		}
		if stored.Activation == approval.ActivationClosed && stored.ReviewedBy != admin {
			t.Fatal("decline rewrote nomination review")
		}
		old := requestApprovalRaceUnit(t, f.store, other, raceApprovalUnit, "unit-membership", "old-selection")
		requireApprovalRaceState(t, old, approval.Pending, approval.ActivationWaiting)
		command := identity.WorkflowCommand{Kind: "supersede-request", ReferenceID: old.ID, Version: old.Version, Reason: "Corrected the selected unit"}
		if _, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, nominee, command, false); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("unrelated applicant superseded request: %v", err)
		}
		closed, err := f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, other, command, false)
		if err != nil {
			t.Fatal(err)
		}
		requireApprovalRaceState(t, closed, approval.Superseded, approval.ActivationClosed)
		if _, err = f.store.ReviewCustomerUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, admin, old.ID, approval.Decision{Status: approval.Approved, Version: old.Version}); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("review of superseded request succeeded: %v", err)
		}
		replacement := requestApprovalRaceUnit(t, f.store, other, raceApprovalUnit2, "unit-membership", "new-selection")
		requireApprovalRaceState(t, replacement, approval.Approved, approval.ActivationEffective)
		if f.activeCount(t, raceApprovalUnit, other, "occupancy") != 0 || f.activeCount(t, raceApprovalUnit2, other, "occupancy") != 1 {
			t.Fatal("superseded association activated alongside replacement")
		}
	})
}

func TestApprovalCancellationKeepsDependentHistory(t *testing.T) {
	cluster := testdb.Start(t)
	for _, cancel := range []bool{true, false} {
		name := "P10_M15_rejected_admission_closes_dependents"
		if cancel {
			name = "E21_P10_cancelled_admission_closes_dependents"
		}
		t.Run(name, func(t *testing.T) {
			f := makeApprovalRaceFixture(t, cluster, 1, 2)
			parent, applicant := f.users[0], f.users[1]
			w, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, "parent-for-dependency")
			if err != nil {
				t.Fatal(err)
			}
			requireApprovalRaceState(t, w, approval.Approved, approval.ActivationEffective)
			requireApprovalRaceState(t, requestApprovalRaceUnit(t, f.store, parent, raceApprovalUnit, "unit-ownership-claim", "current-owner"), approval.Approved, approval.ActivationEffective)
			join, err := f.store.CreateZoneJoinSelection(t.Context(), applicant, raceApprovalAccount, raceApprovalAccount, raceApprovalZone, 12.9, 77.6, time.Now(), identity.AssociationSelection{
				RequestID: "join-to-close", UnitID: raceApprovalUnit, Relationship: identity.RelationshipNonOccupyingOwner,
			})
			if err != nil || join.Status != "pending" {
				t.Fatalf("compound request: %+v %v", join, err)
			}
			var membership, ownership approval.Workflow
			for _, view := range join.Workflows {
				switch view.Kind {
				case "zone-membership":
					membership = f.workflow(t, view.ID)
				case "unit-ownership-claim":
					ownership = f.workflow(t, view.ID)
				}
			}
			if membership.ID == "" {
				if err = f.db.QueryRowContext(t.Context(), `SELECT id FROM approval_workflows WHERE target_id=$1 AND workflow_key='zone-membership'`, applicant).Scan(&membership.ID); err != nil {
					t.Fatal(err)
				}
				membership = f.workflow(t, membership.ID)
			}
			ownership, err = f.store.ReviewParentUnitWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, ownership.ID, approval.Decision{Status: approval.Approved, Version: ownership.Version, Reason: "Independent owner decision"})
			if err != nil {
				t.Fatal(err)
			}
			requireApprovalRaceState(t, ownership, approval.Approved, approval.ActivationWaiting)
			if cancel {
				command := identity.WorkflowCommand{Kind: "withdraw-request", ReferenceID: membership.ID, Version: membership.Version, Reason: "Applicant changed their plans"}
				otherAccount := "approval-race-other-account"
				f.exec(t, `INSERT INTO identity_operator_accounts(id,display_name,status,created_at) VALUES($1,'Other','active',now())`, otherAccount)
				if _, err = f.store.TransitionApprovalWorkflow(t.Context(), otherAccount, raceApprovalAccount, raceApprovalZone, applicant, command, false); !errors.Is(err, identity.ErrWorkIneligible) {
					t.Fatalf("same identity from wrong account cancelled request: %v", err)
				}
				w, err = f.store.TransitionApprovalWorkflow(t.Context(), raceApprovalAccount, raceApprovalAccount, raceApprovalZone, applicant, command, false)
				if err != nil {
					t.Fatal(err)
				}
				requireApprovalRaceState(t, w, approval.Withdrawn, approval.ActivationClosed)
			} else {
				w, err = f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, membership.ID, approval.Decision{Status: approval.Rejected, Version: membership.Version, Reason: "Admission denied"})
				if err != nil {
					t.Fatal(err)
				}
				requireApprovalRaceState(t, w, approval.Rejected, approval.ActivationClosed)
			}
			closed := f.workflow(t, ownership.ID)
			requireApprovalRaceState(t, closed, approval.Approved, approval.ActivationClosed)
			if closed.ReviewedBy != ownership.ReviewedBy || closed.Reason != ownership.Reason || closed.DecisionVersion != ownership.DecisionVersion || closed.ActivationReason == "" || f.activeCount(t, raceApprovalUnit, applicant, "ownership") != 0 {
				t.Fatalf("dependent cancellation rewrote decision or activated a grant: %+v", closed)
			}
			if _, err = f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, membership.ID, approval.Decision{Status: approval.Approved, Version: membership.Version}); !errors.Is(err, approval.ErrConflict) {
				t.Fatalf("stale membership reviewer could reanimate grant: %v", err)
			}
			// A later genuine application can be reviewed independently without
			// reactivating the old approved but closed owner association.
			join, err = f.store.CreateZoneJoinRequest(t.Context(), applicant, raceApprovalAccount, raceApprovalZone, identity.MembershipTypeResident, 12.9, 77.6, time.Now())
			if err != nil || join.Status != "pending" {
				t.Fatalf("new application after terminal prior request: %+v %v", join, err)
			}
			if err = f.db.QueryRowContext(t.Context(), `SELECT id FROM approval_workflows WHERE target_id=$1 AND workflow_key='zone-membership' AND status='pending'`, applicant).Scan(&membership.ID); err != nil {
				t.Fatal(err)
			}
			fresh := f.workflow(t, membership.ID)
			if _, err = f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, parent, fresh.ID, approval.Decision{Status: approval.Approved, Version: fresh.Version}); err != nil {
				t.Fatal(err)
			}
			if got := f.workflow(t, ownership.ID); got.Activation != approval.ActivationClosed || f.activeCount(t, raceApprovalUnit, applicant, "ownership") != 0 {
				t.Fatalf("new membership reactivated closed ownership: %+v", got)
			}
		})
	}
}

func TestApprovalDirectoryAndAssociationRaces(t *testing.T) {
	f := makeApprovalRaceFixture(t, testdb.Start(t), 3, 3)
	adminA, adminB, member := f.users[0], f.users[1], f.users[2]
	if _, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, adminA, "directory-admin-a"); err != nil {
		t.Fatal(err)
	}
	w, err := f.store.RequestZoneAdminWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, adminB, "directory-admin-b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.store.ReviewZoneWorkflow(t.Context(), raceApprovalAccount, raceApprovalZone, adminA, w.ID, approval.Decision{Status: approval.Approved, Version: w.Version}); err != nil {
		t.Fatal(err)
	}
	const initial = `{"revision":1,"layout":"apartment","premises":[{"id":"race-premise","code":"R","units":[{"id":"approval-race-unit","portion":"001"},{"id":"approval-race-unit-2","portion":"002"}]}]}`
	f.exec(t, `UPDATE identity_unit_directories SET directory=$3::jsonb WHERE operator_account_id=$1 AND zone_id=$2`, raceApprovalAccount, raceApprovalZone, initial)
	const origin = "https://approval-race.fixture"
	key := strings.Repeat("p", 48)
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
		_ = json.NewEncoder(w).Encode(identity.Principal{ApplicationUserID: user, OperatorAccountID: raceApprovalAccount, Audience: audience, ChannelID: channel, AuthMethod: "mobile_otp"})
	}))
	defer auth.Close()
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/geo/zones/"+raceApprovalZone {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": raceApprovalZone, "name": "Race Fixture", "operator_account_id": raceApprovalAccount, "zone_type": "residential", "latitude": 12.9, "longitude": 77.6})
	}))
	defer geo.Close()
	reader, err := identity.NewHTTPGeoZoneReader(geo.URL, []byte(key), geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	service := identity.NewOnboardingService(f.store, origin, identity.HTTPPrincipalResolver{URL: auth.URL, Client: auth.Client()})
	service.SetGeoZoneReader(reader)
	handler := identity.HTTPHandler{Service: service, AllowedOrigin: origin, ProviderAllowedOrigin: origin, ProviderInternalKey: key, AuthServiceURL: auth.URL, AuthClient: auth.Client()}
	directory := "/api/provider/v1/office/unit-directory?zonity_id=" + raceApprovalZone
	workflows := "/api/app/v1/onboarding/workflows?zonity_id=" + raceApprovalZone
	call := func(method, path, actor, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		cookie := identity.SessionCookieName
		if strings.HasPrefix(path, "/api/provider/") {
			cookie = identity.ProviderSessionCookieName
		}
		r.AddCookie(&http.Cookie{Name: cookie, Value: actor})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		return response
	}
	t.Run("S14_publish_retirement_vs_association_activation", func(t *testing.T) {
		retired := strings.Replace(initial, `"portion":"001"`, `"portion":"001","retired":true`, 1)
		start := make(chan struct{})
		publish, request := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
		go func() {
			<-start
			publish <- call(http.MethodPatch, directory, adminA, retired)
		}()
		go func() {
			<-start
			request <- call(http.MethodPost, workflows, member, `{"kind":"unit-membership","request_id":"concurrent-association","unit_id":"approval-race-unit"}`)
		}()
		close(start)
		publication, association := <-publish, <-request
		if publication.Code != http.StatusOK || (association.Code != http.StatusOK && association.Code != http.StatusConflict) {
			t.Fatalf("retirement and application race: publish %d %s; association %d %s", publication.Code, publication.Body, association.Code, association.Body)
		}
		if f.activeCount(t, raceApprovalUnit, member, "occupancy") != 0 {
			t.Fatal("retired unit retained live occupancy")
		}
		var waiting int
		if err = f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM approval_workflows WHERE scope_id=$1 AND activation='waiting'`, raceApprovalUnit).Scan(&waiting); err != nil || waiting != 0 {
			t.Fatalf("retired scope retained pending activation: %d %v", waiting, err)
		}
		if association.Code == http.StatusOK {
			requireApprovalRaceState(t, f.workflow(t, "concurrent-association"), approval.Approved, approval.ActivationEffective)
		} else {
			var count int
			if err = f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM approval_workflows WHERE id='concurrent-association'`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("retired selection created a partial workflow: %d %v", count, err)
			}
		}
	})
	t.Run("S15_concurrent_admin_directory_revisions", func(t *testing.T) {
		current := call(http.MethodGet, directory, adminA, "")
		if current.Code != http.StatusOK {
			t.Fatalf("directory read: %d %s", current.Code, current.Body)
		}
		start, results := make(chan struct{}), make(chan *httptest.ResponseRecorder, 2)
		for i, actor := range []string{adminA, adminB} {
			body := strings.Replace(current.Body.String(), `"portion":"002"`, fmt.Sprintf(`"portion":"%03d"`, i+3), 1)
			go func(actor, body string) {
				<-start
				results <- call(http.MethodPatch, directory, actor, body)
			}(actor, body)
		}
		close(start)
		first, second := <-results, <-results
		if first.Code != http.StatusOK {
			first, second = second, first
		}
		if first.Code != http.StatusOK || second.Code != http.StatusConflict {
			t.Fatalf("directory revision race: %d %s and %d %s", first.Code, first.Body, second.Code, second.Body)
		}
		stored := call(http.MethodGet, directory, adminB, "")
		if stored.Code != http.StatusOK || stored.Body.String() != first.Body.String() || !strings.Contains(stored.Body.String(), `"revision":3`) || !strings.Contains(stored.Body.String(), `"retired":true`) {
			t.Fatalf("losing revision overwrote committed directory: %s", stored.Body)
		}
	})
	t.Run("S11_republish_retired_unit_does_not_restore_grants", func(t *testing.T) {
		current := call(http.MethodGet, directory, adminA, "")
		if current.Code != 200 {
			t.Fatal(current.Body)
		}
		unretired := strings.Replace(current.Body.String(), `,"retired":true`, "", 1)
		response := call(http.MethodPatch, directory, adminA, unretired)
		if response.Code != 200 {
			t.Fatalf("republish: %d %s", response.Code, response.Body)
		}
		if f.activeCount(t, raceApprovalUnit, member, "occupancy") != 0 {
			t.Fatal("republishing restored old occupancy")
		}
		if !strings.Contains(response.Body.String(), `"id":"approval-race-unit"`) {
			t.Fatal("republishing changed stable ID")
		}
		fresh := call(http.MethodPost, workflows, member, `{"kind":"unit-membership","request_id":"republished-unit-membership","unit_id":"approval-race-unit"}`)
		if fresh.Code != 200 {
			t.Fatalf("new request: %d %s", fresh.Code, fresh.Body)
		}
		if f.activeCount(t, raceApprovalUnit, member, "occupancy") != 1 {
			t.Fatal("explicit association did not use republished unit")
		}
	})

}
