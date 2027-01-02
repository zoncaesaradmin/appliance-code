//go:build integration

package main

import (
	"errors"
	"testing"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

func TestUnitLifecycleScenarios(t *testing.T) {
	cluster := testdb.Start(t)
	action := func(f *approvalScenarioFixture, actor string, cmd identity.WorkflowCommand, parent bool) approval.Workflow {
		f.t.Helper()
		w, err := f.store.RequestUnitAction(f.t.Context(), scenarioAccount, scenarioAccount, scenarioZone, actor, cmd, parent)
		if err != nil {
			f.t.Fatalf("%s: %v", cmd.RequestID, err)
		}
		return w
	}
	t.Run("E04_E06_reviewed_move_preserves_source_until_approved", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, approval.Policy{})
		source, target := f.member(1), f.member(2)
		f.grant(source, scenarioUnit, "unit-membership", "a-occupancy")
		f.grant(source, scenarioUnit, "unit-ownership-claim", "a-owner")
		f.grant(source, scenarioUnit, "unit-admin-appointment", "a-admin")
		f.grant(target, scenarioOtherUnit, "unit-membership", "b-occupancy")
		f.grant(target, scenarioOtherUnit, "unit-ownership-claim", "b-owner")
		f.grant(target, scenarioOtherUnit, "unit-admin-appointment", "b-admin")
		cmd := identity.WorkflowCommand{Kind: "unit-membership-amendment", RequestID: "move-a-to-b", UnitID: scenarioOtherUnit, SourceUnitID: scenarioUnit}
		pending := action(f, source, cmd, false)
		assertScenarioState(t, pending, approval.Pending, approval.ActivationWaiting)
		f.occupant(source, scenarioUnit, 1)
		f.occupant(source, scenarioOtherUnit, 0)
		f.owner(source, scenarioUnit, 1)
		assertScenarioState(t, f.review(target, pending, approval.Rejected), approval.Rejected, approval.ActivationClosed)
		f.occupant(source, scenarioUnit, 1)
		f.occupant(source, scenarioOtherUnit, 0)
		cmd.RequestID = "move-after-rejection"
		pending = action(f, source, cmd, false)
		assertScenarioState(t, f.review(target, pending, approval.Approved), approval.Approved, approval.ActivationEffective)
		f.occupant(source, scenarioUnit, 0)
		f.occupant(source, scenarioOtherUnit, 1)
		f.owner(source, scenarioUnit, 1)
		f.view(source, "a-admin", approval.ActivationClosed)
		alias := f.ask(source, scenarioOtherUnit, "unit-membership", "repeat-active-move")
		if alias.ID != pending.ID || f.ask(source, scenarioOtherUnit, "unit-membership", "repeat-active-move").ID != pending.ID {
			t.Fatal("effective move alias failed")
		}
	})
	t.Run("E05_E06_automatic_move_and_stale_source", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, approval.Policy{})
		u := f.member(1)
		f.grant(u, scenarioUnit, "unit-membership", "a-occ")
		f.grant(u, scenarioUnit, "unit-ownership-claim", "a-own")
		f.grant(u, scenarioUnit, "unit-admin-appointment", "a-adm")
		cmd := identity.WorkflowCommand{Kind: "unit-membership-amendment", RequestID: "automatic-move", UnitID: scenarioOtherUnit, SourceUnitID: scenarioUnit}
		assertScenarioState(t, action(f, u, cmd, false), approval.Approved, approval.ActivationEffective)
		f.occupant(u, scenarioUnit, 0)
		f.occupant(u, scenarioOtherUnit, 1)
		f.owner(u, scenarioUnit, 1)
		f.view(u, "a-adm", approval.ActivationClosed)
		cmd.RequestID = "stale-move"
		if _, err := f.store.RequestUnitAction(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, u, cmd, false); err == nil {
			t.Fatal("stale source accepted")
		}
	})
	t.Run("O19_E13_ownership_transfer_and_review_required_correction", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, approval.Policy{})
		parent, first, next := f.parentAdmin(1), f.member(2), f.member(3)
		f.grant(first, scenarioUnit, "unit-membership", "first-occ")
		grant := f.grant(first, scenarioUnit, "unit-ownership-claim", "first-owner")
		f.grant(first, scenarioUnit, "unit-admin-appointment", "first-admin")
		claim := f.await(next, scenarioUnit, "unit-ownership-claim", "next-owner")
		f.owner(first, scenarioUnit, 1)
		f.owner(next, scenarioUnit, 0)
		assertScenarioState(t, f.review(parent, claim, approval.Approved), approval.Approved, approval.ActivationEffective)
		f.owner(first, scenarioUnit, 1)
		f.owner(next, scenarioUnit, 1)
		correction := action(f, parent, identity.WorkflowCommand{Kind: "unit-ownership-correction", RequestID: "correct-owner", UnitID: scenarioUnit, TargetID: first, ReferenceID: grant.ID, Reason: "incorrect claim"}, true)
		assertScenarioState(t, correction, approval.Pending, approval.ActivationWaiting)
		f.owner(first, scenarioUnit, 1)
		assertScenarioState(t, f.review(parent, correction, approval.Approved), approval.Approved, approval.ActivationEffective)
		f.owner(first, scenarioUnit, 0)
		f.owner(next, scenarioUnit, 1)
		f.occupant(first, scenarioUnit, 1)
		f.await(first, scenarioUnit, "unit-ownership-claim", "restricted-claim")
	})
	t.Run("E17_E18_E22_nomination_revocation_and_recovery", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, approval.Policy{})
		parent, admin, candidate := f.parentAdmin(1), f.member(2), f.member(3)
		f.grant(admin, scenarioUnit, "unit-membership", "admin-occ")
		f.grant(admin, scenarioUnit, "unit-ownership-claim", "admin-owner")
		f.grant(admin, scenarioUnit, "unit-admin-appointment", "admin-grant")
		occupancy := f.review(admin, f.await(candidate, scenarioUnit, "unit-membership", "candidate-occ"), approval.Approved)
		nomination := action(f, admin, identity.WorkflowCommand{Kind: "unit-admin-appointment", RequestID: "nominate", UnitID: scenarioUnit, TargetID: candidate}, false)
		assertScenarioState(t, nomination, approval.Approved, approval.ActivationWaiting)
		if !nomination.AcceptanceRequired {
			t.Fatal("missing consent")
		}
		accept := func(w approval.Workflow) approval.Workflow {
			result, err := f.store.TransitionApprovalWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, candidate, identity.WorkflowCommand{Kind: "accept-invitation", ReferenceID: w.ID, Version: w.Version}, false)
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
		assertScenarioState(t, accept(nomination), approval.Approved, approval.ActivationEffective)
		revoke := action(f, parent, identity.WorkflowCommand{Kind: "unit-admin-revocation", RequestID: "revoke-candidate", UnitID: scenarioUnit, TargetID: candidate, Reason: "incorrect appointment"}, true)
		assertScenarioState(t, revoke, approval.Approved, approval.ActivationEffective)
		f.occupant(candidate, scenarioUnit, 1)
		f.view(candidate, nomination.ID, approval.ActivationClosed)
		f.grant(admin, scenarioUnit, "unit-admin-resignation", "admin-resigns")
		f.await(candidate, scenarioUnit, "unit-admin-appointment", "cannot-bootstrap-after-revocation")
		recovery := action(f, parent, identity.WorkflowCommand{Kind: "unit-admin-recovery", RequestID: "restore-candidate", UnitID: scenarioUnit, TargetID: candidate, Reason: "resolved concern", ReferenceID: "cannot-bootstrap-after-revocation"}, true)
		assertScenarioState(t, recovery, approval.Approved, approval.ActivationEffective)
		removal := action(f, parent, identity.WorkflowCommand{Kind: "unit-membership-correction", RequestID: "correct-occupancy", UnitID: scenarioUnit, TargetID: candidate, ReferenceID: occupancy.ID, Reason: "incorrect association"}, true)
		assertScenarioState(t, removal, approval.Approved, approval.ActivationEffective)
		f.occupant(candidate, scenarioUnit, 0)
		f.view(candidate, recovery.ID, approval.ActivationClosed)
		f.await(candidate, scenarioUnit, "unit-membership", "restricted-occupancy")
	})
	t.Run("E11_nonoccupying_owner_moves_in_with_classification_change", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, approval.Policy{})
		u := f.user(1)
		_, err := f.store.CreateZoneJoinSelection(t.Context(), u, scenarioAccount, scenarioAccount, scenarioZone, 12, 77, time.Now(), identity.AssociationSelection{RequestID: "nonoccupying", UnitID: scenarioUnit, Relationship: identity.RelationshipNonOccupyingOwner})
		if err != nil {
			t.Fatal(err)
		}
		f.owner(u, scenarioUnit, 1)
		f.occupant(u, scenarioUnit, 0)
		if _, err = f.store.RequestUnitWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, u, identity.UnitWorkflowInput{RequestID: "before-class-change", Kind: "unit-membership", UnitID: scenarioUnit}); !errors.Is(err, identity.ErrMembershipLinked) {
			t.Fatalf("nonresident occupancy: %v", err)
		}
		w, err := f.store.RequestZoneAction(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, u, identity.WorkflowCommand{RequestID: "resident-amendment", Kind: "zone-membership-amendment", MembershipType: "resident"}, false)
		if err != nil {
			t.Fatal(err)
		}
		assertScenarioState(t, w, approval.Approved, approval.ActivationEffective)
		f.grant(u, scenarioUnit, "unit-membership", "moves-in")
		f.owner(u, scenarioUnit, 1)
		f.occupant(u, scenarioUnit, 1)
	})
	t.Run("P20_P22_S03_S07_pending_reason_and_scoped_recovery", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, approval.Policy{})
		parent, member, other := f.parentAdmin(1), f.member(2), f.member(3)
		f.grant(member, scenarioUnit, "unit-membership", "waiting-occ")
		w := f.await(member, scenarioUnit, "unit-admin-appointment", "waiting-admin")
		f.exec(`UPDATE approval_workflows SET created_at=now()-interval '90 days' WHERE id=$1`, w.ID)
		if err := f.store.ProcessApprovalEvent(t.Context(), w.ID+":1"); err != nil {
			t.Fatal(err)
		}
		views, err := f.store.ListScopedWorkflows(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, member, false)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, v := range views {
			if v.ID == w.ID {
				found = true
				if !v.CanCancel || v.PendingReason == "" || v.Status != approval.Pending {
					t.Fatalf("pending projection: %+v", v)
				}
			}
		}
		if !found {
			t.Fatal("pending appointment missing")
		}
		f.occupant(member, scenarioUnit, 1)
		otherZone := "c90a68aa-2caa-42f6-9759-3c8730fb4599"
		if err = f.store.EnsureZoneReference(t.Context(), scenarioAccount, otherZone, "residential"); err != nil {
			t.Fatal(err)
		}
		if _, err = f.store.ReviewParentUnitWorkflow(t.Context(), scenarioAccount, otherZone, parent, w.ID, approval.Decision{Version: w.Version, Status: approval.Approved}); err == nil {
			t.Fatal("foreign scope review succeeded")
		}
		if _, err = f.store.ReviewParentUnitWorkflow(t.Context(), scenarioAccount, scenarioZone, other, w.ID, approval.Decision{Version: w.Version, Status: approval.Approved}); err == nil {
			t.Fatal("ordinary member review succeeded")
		}
		recovery := action(f, parent, identity.WorkflowCommand{Kind: "unit-admin-recovery", RequestID: "pending-recovery", UnitID: scenarioUnit, TargetID: member, ReferenceID: w.ID, Reason: "no eligible team"}, true)
		if recovery.Activation == approval.ActivationEffective {
			t.Fatal("parent recovery bypassed ownership prerequisite")
		}
		f.grant(other, scenarioUnit, "unit-ownership-claim", "owner-establishes")
		f.view(member, recovery.ID, approval.ActivationEffective)
	})

}
