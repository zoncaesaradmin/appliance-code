//go:build integration

package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

const (
	scenarioAccount   = identity.DefaultOperatorAccountID
	scenarioZone      = "c90a68aa-2caa-42f6-9759-3c8730fb457f"
	scenarioUnit      = "unit-a"
	scenarioOtherUnit = "unit-b"
)

type approvalScenarioFixture struct {
	t     *testing.T
	db    *sql.DB
	store *identity.PostgresStore
}

// Each scenario owns a schema populated through the production DDL and service
// APIs. The parent shares only the isolated PostgreSQL process.
func newApprovalScenario(t *testing.T, cluster *testdb.Cluster, policy approval.Policy) *approvalScenarioFixture {
	t.Helper()
	db := cluster.Open(t, authProductionDDL(t))
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewPostgresStoreWithPolicy(db, []byte(strings.Repeat("s", 32)), policy)
	if err != nil {
		t.Fatal(err)
	}
	f := &approvalScenarioFixture{t: t, db: db, store: store}
	if err = store.EnsureZoneReference(t.Context(), scenarioAccount, scenarioZone, "residential"); err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO identity_unit_directories(operator_account_id,zone_id,directory) VALUES($1,$2,$3::jsonb)`, scenarioAccount, scenarioZone,
		`{"revision":1,"layout":"apartment","premises":[{"code":"101","units":[{"id":"unit-a","portion":"001"},{"id":"unit-b","portion":"002"}]}]}`)
	return f
}

func (f *approvalScenarioFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.t.Context(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *approvalScenarioFixture) count(want int, query string, args ...any) {
	f.t.Helper()
	var actual int
	if err := f.db.QueryRowContext(f.t.Context(), query, args...).Scan(&actual); err != nil || actual != want {
		f.t.Fatalf("count: got %d, want %d, error %v; query %s", actual, want, err, query)
	}
}

func (f *approvalScenarioFixture) user(i int) string {
	f.t.Helper()
	user := fmt.Sprintf("%032x", i)
	f.exec(`INSERT INTO identity_users(id,phone,created_at) VALUES($1,$2,now())`, user, fmt.Sprintf("+19999991%03d", i))
	return user
}

func (f *approvalScenarioFixture) member(i int) string {
	f.t.Helper()
	user := f.user(i)
	f.exec(`INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES($1,$2,$3,'active',now(),'resident')`, user, scenarioAccount, scenarioZone)
	return user
}

func (f *approvalScenarioFixture) parentAdmin(i int) string {
	f.t.Helper()
	user := f.member(i)
	f.exec(`INSERT INTO identity_work_enrollments(user_id,work_type) VALUES($1,'office')`, user)
	f.exec(`INSERT INTO identity_offices(operator_account_id,zonity_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, scenarioAccount, scenarioZone)
	f.exec(`INSERT INTO identity_office_assignments(operator_account_id,zonity_id,user_id,role) VALUES($1,$2,$3,'admin')`, scenarioAccount, scenarioZone, user)
	return user
}

func (f *approvalScenarioFixture) ask(user, unit, kind, id string) approval.Workflow {
	f.t.Helper()
	w, err := f.store.RequestUnitWorkflow(f.t.Context(), scenarioAccount, scenarioAccount, scenarioZone, user, identity.UnitWorkflowInput{UnitID: unit, Kind: kind, RequestID: id})
	if err != nil {
		f.t.Fatalf("%s: %v", id, err)
	}
	return w
}

func (f *approvalScenarioFixture) grant(user, unit, kind, id string) approval.Workflow {
	f.t.Helper()
	w := f.ask(user, unit, kind, id)
	assertScenarioState(f.t, w, approval.Approved, approval.ActivationEffective)
	return w
}

func (f *approvalScenarioFixture) await(user, unit, kind, id string) approval.Workflow {
	f.t.Helper()
	w := f.ask(user, unit, kind, id)
	assertScenarioState(f.t, w, approval.Pending, approval.ActivationWaiting)
	return w
}

func (f *approvalScenarioFixture) review(reviewer string, w approval.Workflow, decision approval.Status) approval.Workflow {
	f.t.Helper()
	result, err := f.store.ReviewUnitWorkflow(f.t.Context(), scenarioAccount, scenarioZone, reviewer, w.ID, approval.Decision{Version: w.Version, Status: decision, Reason: "scenario decision"})
	if err != nil {
		f.t.Fatal(err)
	}
	return result
}

func (f *approvalScenarioFixture) view(user, id string, expected approval.Activation) {
	f.t.Helper()
	views, err := f.store.ListScopedWorkflows(f.t.Context(), scenarioAccount, scenarioAccount, scenarioZone, user, false)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, view := range views {
		if view.ID == id {
			if view.Activation != expected {
				f.t.Fatalf("view %s: activation %s, want %s", id, view.Activation, expected)
			}
			return
		}
	}
	f.t.Fatalf("workflow %s missing from scope view", id)
}

func (f *approvalScenarioFixture) occupant(user, unit string, want int) {
	f.t.Helper()
	f.count(want, `SELECT count(*) FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship='occupancy' AND active`, scenarioAccount, scenarioZone, unit, user)
}

func (f *approvalScenarioFixture) owner(user, unit string, want int) {
	f.t.Helper()
	f.count(want, `SELECT count(*) FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship='ownership' AND active`, scenarioAccount, scenarioZone, unit, user)
}

func assertScenarioState(t *testing.T, w approval.Workflow, status approval.Status, activation approval.Activation) {
	t.Helper()
	if w.Status != status || w.Activation != activation {
		t.Fatalf("workflow %s: got %s/%s want %s/%s", w.ID, w.Status, w.Activation, status, activation)
	}
}

func TestApprovalExistingScenarioAcceptance(t *testing.T) {
	cluster := testdb.Start(t)
	defaults := approval.Policy{}

	t.Run("M-02_O-02_O-04_A-06_nonoccupying_owner_without_admin", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		user := f.user(1)
		result, err := f.store.CreateZoneJoinSelection(t.Context(), user, scenarioAccount, scenarioAccount, scenarioZone, 12.9, 77.6, time.Now(), identity.AssociationSelection{
			RequestID: "nonoccupying-owner", UnitID: scenarioUnit, Relationship: identity.RelationshipNonOccupyingOwner,
		})
		if err != nil || result.Status != "approved" || len(result.Workflows) != 1 || result.Workflows[0].Kind != "unit-ownership-claim" || result.Workflows[0].Activation != approval.ActivationEffective {
			t.Fatalf("owner admission: %+v %v", result, err)
		}
		f.count(1, `SELECT count(*) FROM identity_zone_memberships WHERE user_id=$1 AND status='active' AND membership_type='non_resident'`, user)
		f.owner(user, scenarioUnit, 1)
		f.occupant(user, scenarioUnit, 0)
		f.count(0, `SELECT count(*) FROM identity_unit_admin_assignments WHERE active`)
		f.count(0, `SELECT count(*) FROM identity_office_assignments WHERE active`)
		f.count(1, `SELECT count(*) FROM approval_workflows WHERE id=$1 AND body->>'reviewed_by'='system-policy'`, result.Workflows[0].ID)
		if _, err = f.store.RequestUnitWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, user, identity.UnitWorkflowInput{RequestID: "owner-only-admin", UnitID: scenarioUnit, Kind: "unit-admin-appointment"}); err == nil {
			t.Fatal("nonoccupying owner could request Unit Admin")
		}
		f.count(0, `SELECT count(*) FROM approval_workflows WHERE id='owner-only-admin'`)
	})

	t.Run("ID-09_ID-10_ID-11_scope_selection_and_missing_directory", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		user := f.member(1)
		const otherZone = "c83b46df-9054-4d17-885a-e3b1c51754c9"
		if err := f.store.EnsureZoneReference(t.Context(), scenarioAccount, otherZone, "commercial"); err != nil {
			t.Fatal(err)
		}
		f.exec(`INSERT INTO identity_unit_directories(operator_account_id,zone_id,directory) VALUES($1,$2,$3::jsonb)`, scenarioAccount, otherZone,
			`{"revision":1,"layout":"apartment","premises":[{"code":"101","units":[{"id":"foreign-unit","portion":"001"}]}]}`)
		for _, id := range []string{"foreign-unit", "invented-unit", "101-001"} {
			if _, err := f.store.RequestUnitWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, user, identity.UnitWorkflowInput{RequestID: "denied-" + id, UnitID: id, Kind: "unit-membership"}); err == nil {
				t.Fatalf("noncanonical selection accepted: %s", id)
			}
		}
		f.count(0, `SELECT count(*) FROM approval_workflows`)
		f.count(0, `SELECT count(*) FROM identity_unit_associations`)
		const emptyZone = "0d60feac-f504-4f62-a485-96309db4a425"
		if err := f.store.EnsureZoneReference(t.Context(), scenarioAccount, emptyZone, "commercial"); err != nil {
			t.Fatal(err)
		}
		result, err := f.store.CreateZoneJoinRequest(t.Context(), f.user(2), scenarioAccount, emptyZone, identity.MembershipTypeResident, 12.9, 77.6, time.Now())
		if err != nil || result.Status != "approved" {
			t.Fatalf("membership-only admission: %+v %v", result, err)
		}
		f.count(0, `SELECT count(*) FROM identity_unit_associations`)
		f.count(0, `SELECT count(*) FROM identity_unit_admin_assignments`)
	})

	t.Run("M-04_A-20_ineligible_admin_does_not_count_as_reviewer", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		admin, next := f.member(1), f.member(2)
		f.grant(admin, scenarioUnit, "unit-membership", "admin-occupancy")
		f.grant(admin, scenarioUnit, "unit-ownership-claim", "admin-owner")
		appointment := f.grant(admin, scenarioUnit, "unit-admin-appointment", "admin-role")
		f.exec(`UPDATE identity_users SET onboarding_state='suspended' WHERE id=$1`, admin)
		f.view(admin, appointment.ID, approval.ActivationWaiting)
		f.grant(next, scenarioUnit, "unit-membership", "next-member")
		f.exec(`UPDATE identity_users SET onboarding_state='onboarded' WHERE id=$1`, admin)
		f.view(admin, appointment.ID, approval.ActivationEffective)
		f.count(1, `SELECT count(*) FROM approval_workflows WHERE target_id=$1 AND workflow_key='unit-admin-appointment'`, admin)
	})

	t.Run("M-10_M-11_E-07_E-10_multiple_relationships_one_membership", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		user := f.member(1)
		f.grant(user, scenarioUnit, "unit-membership", "initial-occupancy")
		f.owner(user, scenarioUnit, 0)
		f.grant(user, scenarioOtherUnit, "unit-ownership-claim", "other-owner")
		f.grant(user, scenarioOtherUnit, "unit-membership", "other-occupancy")
		f.grant(user, scenarioUnit, "unit-ownership-claim", "become-occupying-owner")
		f.count(1, `SELECT count(*) FROM identity_zone_memberships WHERE user_id=$1 AND status='active' AND membership_type='resident'`, user)
		for _, unit := range []string{scenarioUnit, scenarioOtherUnit} {
			f.occupant(user, unit, 1)
			f.owner(user, unit, 1)
		}
		f.count(0, `SELECT count(*) FROM identity_unit_admin_assignments WHERE active`)
	})

	t.Run("M-15_E-21_withdrawal_closes_waiting_unit_requests", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		admin, user := f.member(1), f.member(2)
		f.grant(admin, scenarioUnit, "unit-membership", "admin-occupancy")
		f.grant(admin, scenarioUnit, "unit-ownership-claim", "admin-owner")
		f.grant(admin, scenarioUnit, "unit-admin-appointment", "admin-role")
		pending := f.await(user, scenarioUnit, "unit-membership", "waiting-occupancy")
		f.await(user, scenarioUnit, "unit-ownership-claim", "waiting-owner")
		leave, err := f.store.RequestZoneWithdrawal(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, user, "leave-pending")
		if err != nil {
			t.Fatal(err)
		}
		assertScenarioState(t, leave, approval.Approved, approval.ActivationEffective)
		f.count(0, `SELECT count(*) FROM approval_workflows WHERE target_id=$1 AND scope_kind='unit' AND activation='waiting'`, user)
		f.occupant(user, scenarioUnit, 0)
		f.owner(user, scenarioUnit, 0)
		if _, err = f.store.ReviewUnitWorkflow(t.Context(), scenarioAccount, scenarioZone, admin, pending.ID, approval.Decision{Status: approval.Approved, Version: pending.Version}); err == nil {
			t.Fatal("stale reviewer reactivated closed request")
		}
	})

	t.Run("M-17_auto_policy_with_existing_admin", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, approval.Policy{Workflows: map[string]approval.Mode{"unit-membership": approval.ModeAuto}})
		admin, user := f.member(1), f.member(2)
		f.grant(admin, scenarioUnit, "unit-membership", "admin-occupancy")
		f.grant(admin, scenarioUnit, "unit-ownership-claim", "admin-owner")
		f.grant(admin, scenarioUnit, "unit-admin-appointment", "admin-role")
		w := f.grant(user, scenarioUnit, "unit-membership", "automatic-member")
		if w.Policy.Mode != approval.ModeAuto || w.ReviewedBy != "system-policy" {
			t.Fatalf("approval audit mismatch: %+v", w)
		}
		f.occupant(user, scenarioUnit, 1)
		f.await(user, scenarioUnit, "unit-admin-appointment", "admin-remains-reviewed")
		if _, err := f.store.RequestUnitWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, f.user(3), identity.UnitWorkflowInput{RequestID: "unauthorized", UnitID: scenarioUnit, Kind: "unit-membership"}); err == nil {
			t.Fatal("auto mode bypassed required membership")
		}
	})

	t.Run("M-18_manual_without_local_admin", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, approval.Policy{Workflows: map[string]approval.Mode{"unit-membership": approval.ModeManual}})
		parent, user := f.parentAdmin(1), f.member(2)
		w := f.await(user, scenarioUnit, "unit-membership", "manual-without-admin")
		if w.Policy.Mode != approval.ModeManual {
			t.Fatalf("manual policy was replaced: %+v", w)
		}
		f.occupant(user, scenarioUnit, 0)
		if _, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, parent, w.ID, approval.Decision{Status: approval.Approved, Version: w.Version}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("parent used wrong review audience: %v", err)
		}
		w, err := f.store.ReviewParentUnitWorkflow(t.Context(), scenarioAccount, scenarioZone, parent, w.ID, approval.Decision{Status: approval.Approved, Version: w.Version})
		if err != nil {
			t.Fatal(err)
		}
		assertScenarioState(t, w, approval.Approved, approval.ActivationEffective)
		f.occupant(user, scenarioUnit, 1)
	})

	t.Run("M-19_A-22_simultaneous_opposite_peer_reviews", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		first, second, user := f.member(1), f.member(2), f.member(3)
		f.grant(first, scenarioUnit, "unit-membership", "first-occupancy")
		f.grant(second, scenarioUnit, "unit-membership", "second-occupancy")
		f.grant(first, scenarioUnit, "unit-ownership-claim", "first-owner")
		f.grant(first, scenarioUnit, "unit-admin-appointment", "first-admin")
		w := f.await(second, scenarioUnit, "unit-admin-appointment", "second-admin")
		assertScenarioState(t, f.review(first, w, approval.Approved), approval.Approved, approval.ActivationEffective)
		target := f.await(user, scenarioUnit, "unit-membership", "pending-occupant")
		type result struct {
			w   approval.Workflow
			err error
		}
		outcomes := make(chan result, 2)
		start := make(chan struct{})
		decisions := []struct {
			reviewer string
			status   approval.Status
		}{{first, approval.Approved}, {second, approval.Rejected}}
		for _, decision := range decisions {
			go func() {
				<-start
				w, err := f.store.ReviewCustomerUnitWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, decision.reviewer, target.ID, approval.Decision{Version: target.Version, Status: decision.status})
				outcomes <- result{w, err}
			}()
		}
		close(start)
		var winner approval.Workflow
		conflicts := 0
		for range 2 {
			out := <-outcomes
			if out.err == nil {
				winner = out.w
			} else if errors.Is(out.err, approval.ErrConflict) {
				conflicts++
			} else {
				t.Fatalf("unexpected concurrent review: %v", out.err)
			}
		}
		if conflicts != 1 || winner.ID != target.ID {
			t.Fatalf("winner %s, conflicts %d", winner.ID, conflicts)
		}
		want := 0
		if winner.Status == approval.Approved {
			want = 1
		}
		f.occupant(user, scenarioUnit, want)
		f.count(1, `SELECT count(*) FROM approval_workflows WHERE id=$1 AND status=$2 AND body->>'reviewed_by'=$3`, target.ID, string(winner.Status), winner.ReviewedBy)
	})

	t.Run("O-13_O-14_O-15_first_owner_independent_and_parent_self_review_denied", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		first, additional, third := f.member(1), f.member(2), f.member(3)
		f.grant(first, scenarioUnit, "unit-ownership-claim", "first-owner-without-admin")
		pending := f.await(additional, scenarioUnit, "unit-ownership-claim", "additional-without-reviewer")
		if !pending.ReviewRequired {
			t.Fatal("additional claim must wait even with no parent reviewer")
		}
		parent := f.parentAdmin(4)
		views, err := f.store.ListScopedWorkflows(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, parent, true)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, candidate := range views {
			if candidate.ID == pending.ID && candidate.Status == approval.Pending {
				found = true
			}
		}
		if !found {
			t.Fatal("established parent could not find earlier pending claim")
		}
		w := f.grant(parent, scenarioOtherUnit, "unit-ownership-claim", "parent-first-owner")
		if w.ReviewedBy != "system-policy" {
			t.Fatalf("parent first owner's approval method %q", w.ReviewedBy)
		}
		pendingSelf := f.await(parent, scenarioUnit, "unit-ownership-claim", "parent-additional-owner")
		if _, err := f.store.ReviewParentUnitWorkflow(t.Context(), scenarioAccount, scenarioZone, parent, pendingSelf.ID, approval.Decision{Version: pendingSelf.Version, Status: approval.Approved}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("parent human self-approval: %v", err)
		}
		if _, err := f.store.ReviewParentUnitWorkflow(t.Context(), scenarioAccount, scenarioZone, third, pendingSelf.ID, approval.Decision{Version: pendingSelf.Version, Status: approval.Approved}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("ordinary member reviewed ownership: %v", err)
		}
		peer := f.parentAdmin(5)
		assertScenarioState(t, f.review(peer, pendingSelf, approval.Approved), approval.Approved, approval.ActivationEffective)
		f.owner(parent, scenarioUnit, 1)
		f.owner(first, scenarioUnit, 1)
	})

	t.Run("O-16_O-17_E-14_owner_withdrawals_keep_occupants_and_suspend_admin", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		parent, first, second, third := f.parentAdmin(1), f.member(2), f.member(3), f.member(4)
		f.grant(first, scenarioUnit, "unit-membership", "first-occupant")
		f.grant(first, scenarioUnit, "unit-ownership-claim", "first-owner")
		admin := f.grant(first, scenarioUnit, "unit-admin-appointment", "first-admin")
		additional := f.await(second, scenarioUnit, "unit-ownership-claim", "second-owner")
		assertScenarioState(t, f.review(parent, additional, approval.Approved), approval.Approved, approval.ActivationEffective)
		f.grant(first, scenarioUnit, "unit-ownership-withdrawal", "first-owner-leave")
		f.owner(first, scenarioUnit, 0)
		f.owner(second, scenarioUnit, 1)
		f.occupant(first, scenarioUnit, 1)
		f.view(first, admin.ID, approval.ActivationEffective)
		f.grant(second, scenarioUnit, "unit-ownership-withdrawal", "last-owner-leave")
		f.view(first, admin.ID, approval.ActivationWaiting)
		w := f.grant(third, scenarioUnit, "unit-ownership-claim", "new-owner-uncontested")
		if w.ReviewedBy != "system-policy" || w.ReviewRequired {
			t.Fatalf("uncontested vacant unit forced into review: %+v", w)
		}
		f.view(first, admin.ID, approval.ActivationEffective)
		f.count(1, `SELECT count(*) FROM approval_workflows WHERE target_id=$1 AND workflow_key='unit-admin-appointment'`, first)
		f.occupant(first, scenarioUnit, 1)
	})

	t.Run("O-20_E-03_E-12_E-20_occupancy_withdrawal_retains_owner_and_membership", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		user := f.member(1)
		occupancy := f.grant(user, scenarioUnit, "unit-membership", "owner-occupies")
		f.grant(user, scenarioUnit, "unit-ownership-claim", "owner-established")
		admin := f.grant(user, scenarioUnit, "unit-admin-appointment", "owner-admin")
		f.grant(user, scenarioUnit, "unit-membership-withdrawal", "owner-leaves-occupancy")
		f.owner(user, scenarioUnit, 1)
		f.occupant(user, scenarioUnit, 0)
		f.view(user, occupancy.ID, approval.ActivationClosed)
		f.view(user, admin.ID, approval.ActivationClosed)
		f.count(1, `SELECT count(*) FROM identity_zone_memberships WHERE user_id=$1 AND status='active'`, user)
		f.count(0, `SELECT count(*) FROM identity_unit_admin_assignments WHERE user_id=$1 AND active`, user)
	})

	t.Run("O-21_suspended_owner_remains_established", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		owner, user := f.member(1), f.member(2)
		f.grant(owner, scenarioUnit, "unit-ownership-claim", "established-owner")
		f.exec(`UPDATE identity_users SET onboarding_state='suspended' WHERE id=$1`, owner)
		f.owner(owner, scenarioUnit, 1)
		pending := f.await(user, scenarioUnit, "unit-ownership-claim", "additional-while-suspended")
		if !pending.ReviewRequired {
			t.Fatal("temporary suspension opened first-owner policy")
		}
		if _, err := f.store.RequestUnitWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, owner, identity.UnitWorkflowInput{RequestID: "suspended-act", UnitID: scenarioUnit, Kind: "unit-ownership-withdrawal"}); err == nil {
			t.Fatal("suspended owner could mutate association")
		}
		f.owner(owner, scenarioUnit, 1)
	})

	t.Run("O-25_concurrent_owner_withdrawal_and_first_admin", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		owner, occupant := f.member(1), f.member(2)
		f.grant(owner, scenarioUnit, "unit-ownership-claim", "owner-established")
		f.grant(occupant, scenarioUnit, "unit-membership", "occupant-established")
		type result struct {
			workflow approval.Workflow
			err      error
		}
		results := make(chan result, 2)
		start := make(chan struct{})
		inputs := []struct{ user, kind, id string }{{owner, "unit-ownership-withdrawal", "owner-leaves"}, {occupant, "unit-admin-appointment", "admin-requests"}}
		for _, input := range inputs {
			go func() {
				<-start
				w, err := f.store.RequestUnitWorkflow(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, input.user, identity.UnitWorkflowInput{RequestID: input.id, UnitID: scenarioUnit, Kind: input.kind})
				results <- result{w, err}
			}()
		}
		close(start)
		for range 2 {
			if result := <-results; result.err != nil {
				t.Fatal(result.err)
			}
		}
		f.owner(owner, scenarioUnit, 0)
		f.view(occupant, "admin-requests", approval.ActivationWaiting)
	})

	t.Run("A-08_independent_unit_and_zonity_roles", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		parent, owner, member := f.parentAdmin(1), f.member(2), f.member(3)
		f.grant(owner, scenarioUnit, "unit-ownership-claim", "unit-owner")
		f.grant(member, scenarioUnit, "unit-membership", "unit-occupant")
		f.grant(member, scenarioUnit, "unit-admin-appointment", "unit-admin")
		f.count(0, `SELECT count(*) FROM identity_unit_admin_assignments WHERE user_id=$1 AND active`, parent)
		f.count(0, `SELECT count(*) FROM identity_office_assignments WHERE user_id=$1 AND active`, member)
		f.count(1, `SELECT count(*) FROM identity_unit_admin_assignments WHERE user_id=$1 AND active`, member)
		if _, err := f.store.ListScopedWorkflows(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, member, true); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("Unit Admin entered parent review audience: %v", err)
		}
	})

	t.Run("A-09_A-10_four_concurrent_compound_bootstraps", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		type result struct {
			join identity.JoinRequest
			err  error
		}
		results := make(chan result, 4)
		start := make(chan struct{})
		for i := 1; i <= 4; i++ {
			user := f.user(i)
			go func() {
				<-start
				join, err := f.store.CreateZoneJoinSelection(t.Context(), user, scenarioAccount, scenarioAccount, scenarioZone, 12.9, 77.6, time.Now(), identity.AssociationSelection{RequestID: "compound-" + user, UnitID: scenarioUnit, Relationship: identity.RelationshipOccupyingOwner, RequestUnitAdmin: true, RequestZoneAdmin: true})
				results <- result{join, err}
			}()
		}
		close(start)
		for range 4 {
			out := <-results
			if out.err != nil || len(out.join.Workflows) != 4 {
				t.Fatalf("concurrent admission not a complete request: %+v %v", out.join, out.err)
			}
		}
		f.count(1, `SELECT count(*) FROM identity_office_assignments WHERE role='admin' AND active`)
		f.count(1, `SELECT count(*) FROM identity_unit_admin_assignments WHERE active`)
		f.count(1, `SELECT count(*) FROM identity_unit_associations WHERE relationship='ownership' AND active`)
		f.count(4, `SELECT count(*) FROM approval_workflows WHERE workflow_key='zone-admin-appointment'`)
		f.count(4, `SELECT count(*) FROM approval_workflows WHERE workflow_key='unit-admin-appointment'`)
		f.count(4, `SELECT count(*) FROM approval_workflows WHERE workflow_key='unit-ownership-claim'`)
	})

	t.Run("A-17_A-19_voluntary_resignation_releases_first_admin_slot", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		first, second := f.member(1), f.member(2)
		f.grant(first, scenarioUnit, "unit-membership", "first-occupancy")
		f.grant(second, scenarioUnit, "unit-membership", "second-occupancy")
		f.grant(first, scenarioUnit, "unit-ownership-claim", "first-owner")
		old := f.grant(first, scenarioUnit, "unit-admin-appointment", "previous-admin")
		waiting := f.await(second, scenarioUnit, "unit-admin-appointment", "pending-next-admin")
		f.grant(first, scenarioUnit, "unit-admin-resignation", "admin-resigns")
		f.view(first, old.ID, approval.ActivationClosed)
		f.view(second, waiting.ID, approval.ActivationEffective)
		f.occupant(first, scenarioUnit, 1)
		f.owner(first, scenarioUnit, 1)
		f.grant(second, scenarioUnit, "unit-admin-resignation", "second-resigns")
		f.grant(first, scenarioUnit, "unit-admin-appointment", "first-returns")
		f.count(1, `SELECT count(*) FROM identity_unit_admin_assignments WHERE active`)
	})

	t.Run("E-19_leave_zonity_and_rejoin_without_restoring_old_unit_grants", func(t *testing.T) {
		f := newApprovalScenario(t, cluster, defaults)
		user := f.user(1)
		result, err := f.store.CreateZoneJoinSelection(t.Context(), user, scenarioAccount, scenarioAccount, scenarioZone, 12.9, 77.6, time.Now(), identity.AssociationSelection{RequestID: "initial", UnitID: scenarioUnit, Relationship: identity.RelationshipOccupyingOwner, RequestZoneAdmin: true, RequestUnitAdmin: true})
		if err != nil || result.Status != "approved" {
			t.Fatalf("initial admission: %+v %v", result, err)
		}
		leave, err := f.store.RequestZoneWithdrawal(t.Context(), scenarioAccount, scenarioAccount, scenarioZone, user, "leave-zonity")
		if err != nil {
			t.Fatal(err)
		}
		assertScenarioState(t, leave, approval.Approved, approval.ActivationEffective)
		f.count(0, `SELECT count(*) FROM identity_zone_memberships WHERE status='active'`)
		f.count(0, `SELECT count(*) FROM identity_unit_associations WHERE active`)
		f.count(0, `SELECT count(*) FROM identity_unit_admin_assignments WHERE active`)
		f.count(0, `SELECT count(*) FROM identity_office_assignments WHERE active`)
		f.count(1, `SELECT count(*) FROM identity_users WHERE id=$1`, user)
		result, err = f.store.CreateZoneJoinRequest(t.Context(), user, scenarioAccount, scenarioZone, identity.MembershipTypeResident, 12.9, 77.6, time.Now())
		if err != nil || result.Status != "approved" {
			t.Fatalf("rejoin: %+v %v", result, err)
		}
		f.count(1, `SELECT count(*) FROM identity_zone_memberships WHERE status='active'`)
		f.count(0, `SELECT count(*) FROM identity_unit_associations WHERE active`)
		f.count(0, `SELECT count(*) FROM identity_unit_admin_assignments WHERE active`)
		f.count(0, `SELECT count(*) FROM identity_office_assignments WHERE active`)
		f.count(2, `SELECT count(*) FROM approval_workflows WHERE target_id=$1 AND workflow_key='zone-membership' AND status='approved'`, user)
	})
}
