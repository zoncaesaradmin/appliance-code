//go:build integration

package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/approval/durable"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

func TestUnitApprovalWorkflows(t *testing.T) {
	const account = identity.DefaultOperatorAccountID
	const zone = "11111111-1111-4111-8111-111111111111"
	const unit = "stable-unit-id"
	const otherUnit = "other-stable-unit-id"
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewPostgresStore(db, []byte(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.EnsureZoneReference(t.Context(), account, zone, "commercial"); err != nil {
		t.Fatal(err)
	}
	seed := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	users := []string{strings.Repeat("1", 32), strings.Repeat("2", 32), strings.Repeat("3", 32), strings.Repeat("4", 32), strings.Repeat("5", 32)}
	for i, user := range users {
		seed(`INSERT INTO identity_users(id,phone,created_at) VALUES($1,$2,now())`, user, fmt.Sprintf("+199999910%02d", i))
		seed(`INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES($1,$2,$3,'active',now(),'resident')`, user, account, zone)
	}
	admin, first, second, occupant, other := users[0], users[1], users[2], users[3], users[4]
	seed(`INSERT INTO identity_work_enrollments(user_id,work_type) VALUES($1,'office')`, admin)
	seed(`INSERT INTO identity_offices(operator_account_id,zonity_id) VALUES($1,$2)`, account, zone)
	seed(`INSERT INTO identity_office_assignments(operator_account_id,zonity_id,user_id,role) VALUES($1,$2,$3,'admin')`, account, zone, admin)
	seed(`INSERT INTO identity_unit_directories(operator_account_id,zone_id,directory) VALUES($1,$2,$3::jsonb)`, account, zone,
		`{"revision":1,"layout":"apartment","premises":[{"code":"101","units":[{"id":"stable-unit-id","portion":"001"},{"id":"other-stable-unit-id","portion":"002"}]}]}`)
	request := func(user, unitID, kind, id string) approval.Workflow {
		t.Helper()
		w, err := store.RequestUnitWorkflow(t.Context(), account, account, zone, user, identity.UnitWorkflowInput{UnitID: unitID, Kind: kind, RequestID: id})
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	effective := func(w approval.Workflow) {
		t.Helper()
		if w.Status != approval.Approved || w.Activation != approval.ActivationEffective {
			t.Fatalf("expected effective: %+v", w)
		}
	}
	pending := func(w approval.Workflow) {
		t.Helper()
		if w.Status != approval.Pending || w.Activation != approval.ActivationWaiting {
			t.Fatalf("expected pending: %+v", w)
		}
	}
	t.Run("first occupant, prerequisite, two concurrent owners", func(t *testing.T) {
		effective(request(first, unit, "unit-membership", "first-occupancy"))
		pending(request(first, unit, "unit-admin-appointment", "first-admin"))
		effective(request(second, unit, "unit-membership", "second-occupancy"))
		type claim struct {
			w   approval.Workflow
			err error
		}
		done := make(chan claim, 2)
		start := make(chan struct{})
		for i, user := range []string{first, second} {
			go func(i int, user string) {
				<-start
				w, err := store.RequestUnitWorkflow(t.Context(), account, account, zone, user, identity.UnitWorkflowInput{UnitID: unit, Kind: "unit-ownership-claim", RequestID: fmt.Sprintf("claim-%d", i)})
				done <- claim{w, err}
			}(i, user)
		}
		close(start)
		var incumbent, contested approval.Workflow
		for range 2 {
			result := <-done
			if result.err != nil {
				t.Fatal(result.err)
			}
			if result.w.Status == approval.Approved {
				incumbent = result.w
			} else {
				contested = result.w
			}
		}
		effective(incumbent)
		pending(contested)
		if !contested.ReviewRequired {
			t.Fatal("additional claim not pinned to review")
		}
		effective(request(first, unit, "unit-admin-appointment", "first-admin"))
		additional := request(second, unit, "unit-admin-appointment", "second-admin")
		pending(additional)
		if duplicate := request(second, unit, "unit-admin-appointment", "another-second-admin-key"); duplicate.ID != additional.ID {
			t.Fatalf("duplicate pending appointment: %s versus %s", duplicate.ID, additional.ID)
		}

		if _, err := store.ReviewUnitWorkflow(t.Context(), account, zone, second, additional.ID, approval.Decision{Status: approval.Approved, Version: additional.Version}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("self-review: %v", err)
		}
		if _, err := store.ReviewUnitWorkflow(t.Context(), account, zone, first, contested.ID, approval.Decision{Status: approval.Approved, Version: contested.Version}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("unit admin decided ownership: %v", err)
		}
		approved, err := store.ReviewUnitWorkflow(t.Context(), account, zone, first, additional.ID, approval.Decision{Status: approval.Approved, Version: additional.Version})
		if err != nil {
			t.Fatal(err)
		}
		effective(approved)
		effective(request(incumbent.TargetID, unit, "unit-ownership-withdrawal", "owner-withdraws"))
		assertAdminActivation := func(want approval.Activation) {
			t.Helper()
			views, err := store.ListScopedWorkflows(t.Context(), account, account, zone, first, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range views {
				if w.ID == "first-admin" {
					if w.Activation != want {
						t.Fatalf("Unit Admin activation %s, want %s", w.Activation, want)
					}
					return
				}
			}
			t.Fatal("Unit Admin request missing from visible history")
		}
		assertAdminActivation(approval.ActivationWaiting)

		pending(request(contested.TargetID, unit, "unit-ownership-claim", contested.ID))
		// An additional claim remains unresolved after the incumbent leaves,
		// so a third claimant cannot take the first-owner shortcut.
		thirdClaim := request(occupant, unit, "unit-ownership-claim", "third-owner-while-contested")
		pending(thirdClaim)
		if !thirdClaim.ReviewRequired {
			t.Fatal("unresolved ownership conflict was ignored")
		}

		approved, err = store.ReviewUnitWorkflow(t.Context(), account, zone, admin, contested.ID, approval.Decision{Status: approval.Approved, Version: contested.Version})
		if err != nil {
			t.Fatal(err)
		}
		effective(approved)
		assertAdminActivation(approval.ActivationEffective)
	})
	t.Run("scope, pending member, review, voluntary leave", func(t *testing.T) {
		pendingMember := request(occupant, unit, "unit-membership", "additional-occupancy")
		pending(pendingMember)
		if _, err := store.RequestUnitWorkflow(t.Context(), account, account, zone, other, identity.UnitWorkflowInput{RequestID: "unassociated-admin", UnitID: unit, Kind: "unit-admin-appointment"}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("unassociated admin: %v", err)
		}
		effective(request(other, otherUnit, "unit-membership", "other-occupancy"))
		effective(request(other, otherUnit, "unit-ownership-claim", "other-ownership"))
		effective(request(other, otherUnit, "unit-admin-appointment", "other-admin"))
		if _, err := store.ReviewUnitWorkflow(t.Context(), account, zone, other, pendingMember.ID, approval.Decision{Status: approval.Approved, Version: pendingMember.Version}); !errors.Is(err, identity.ErrWorkIneligible) {
			t.Fatalf("different-unit reviewer: %v", err)
		}
		decision := approval.Decision{Status: approval.Approved, Version: pendingMember.Version}
		approved, err := store.ReviewUnitWorkflow(t.Context(), account, zone, first, pendingMember.ID, decision)
		if err != nil {
			t.Fatal(err)
		}
		effective(approved)
		replay, err := store.ReviewUnitWorkflow(t.Context(), account, zone, first, pendingMember.ID, decision)
		if err != nil || replay.Version != approved.Version {
			t.Fatalf("decision replay changed: %+v %v", replay, err)
		}
		effective(request(occupant, unit, "unit-membership-withdrawal", "withdraw-occupancy"))
		var active bool
		if err = db.QueryRow(`SELECT active FROM identity_unit_associations WHERE user_id=$1 AND unit_id=$2 AND relationship='occupancy'`, occupant, unit).Scan(&active); err != nil || active {
			t.Fatalf("occupancy retained: %v %v", active, err)
		}
		if _, err := store.RequestUnitWorkflow(t.Context(), account, account, zone, occupant, identity.UnitWorkflowInput{RequestID: pendingMember.ID, UnitID: otherUnit, Kind: "unit-membership"}); !errors.Is(err, approval.ErrConflict) {
			t.Fatalf("changed idempotency payload: %v", err)
		}
	})
}

func TestCompoundZonityUnitOnboarding(t *testing.T) {
	const account = identity.DefaultOperatorAccountID
	const zone = "b60be944-4ec7-4fc0-a29b-55a3fd5a60af"
	const unit = "unit-101-001"
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewPostgresStore(db, []byte(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var dsn string
	err = conn.Raw(func(raw any) error { dsn = raw.(*stdlib.Conn).Conn().Config().ConnString(); return nil })
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	runtime, err := durable.Start(t.Context(), pool, "identity-approval-integration", store.ProcessApprovalEvent)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	}()
	store.SetApprovalEventSink(runtime)
	if err = store.EnsureZoneReference(t.Context(), account, zone, "residential"); err != nil {
		t.Fatal(err)
	}
	seed := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	first, second, third := strings.Repeat("6", 32), strings.Repeat("7", 32), strings.Repeat("8", 32)
	for i, user := range []string{first, second, third} {
		seed(`INSERT INTO identity_users(id,phone,created_at) VALUES($1,$2,now())`, user, fmt.Sprintf("+199999920%02d", i))
	}
	seed(`INSERT INTO identity_unit_directories(operator_account_id,zone_id,directory) VALUES($1,$2,$3::jsonb)`, account, zone, `{"revision":1,"layout":"apartment","premises":[{"code":"101","units":[{"id":"unit-101-001","portion":"001"}]}]}`)
	selection := identity.AssociationSelection{RequestID: "first-selection", UnitID: unit, Relationship: identity.RelationshipOccupyingOwner, RequestUnitAdmin: true, RequestZoneAdmin: true}
	result, err := store.CreateZoneJoinSelection(t.Context(), first, account, account, zone, 12.9, 77.6, time.Now(), selection)
	if err != nil || result.Status != "approved" || len(result.Workflows) != 4 {
		t.Fatalf("first compound join: %+v %v", result, err)
	}
	for _, w := range result.Workflows {
		if w.Status != approval.Approved || w.Activation != approval.ActivationEffective {
			t.Fatalf("first workflow not active: %+v", w)
		}
	}
	retry, err := store.CreateZoneJoinSelection(t.Context(), first, account, account, zone, 12.9, 77.6, time.Now(), selection)
	if err != nil || len(retry.Workflows) != len(result.Workflows) {
		t.Fatalf("compound retry: %+v %v", retry, err)
	}
	for i, w := range retry.Workflows {
		if w != result.Workflows[i] {
			t.Fatalf("retry changed workflow: %+v", w)
		}
	}
	pending, err := store.CreateZoneJoinSelection(t.Context(), second, account, account, zone, 12.9, 77.6, time.Now(), identity.AssociationSelection{RequestID: "second-selection", UnitID: unit, Relationship: identity.RelationshipOccupyingOwner, RequestUnitAdmin: true, RequestZoneAdmin: true})
	if err != nil || pending.Status != "pending" || len(pending.Workflows) != 4 {
		t.Fatalf("second compound join: %+v %v", pending, err)
	}
	for _, w := range pending.Workflows {
		if w.Activation != approval.ActivationWaiting {
			t.Fatalf("premature effective grant: %+v", w)
		}
	}
	var joinID string
	var version int64
	if err = db.QueryRow(`SELECT id,version FROM approval_workflows WHERE workflow_key='zone-membership' AND target_id=$1`, second).Scan(&joinID, &version); err != nil {
		t.Fatal(err)
	}
	join, err := store.ReviewZoneWorkflow(t.Context(), account, zone, first, joinID, approval.Decision{Status: approval.Approved, Version: version})
	if err != nil || join.Activation != approval.ActivationEffective {
		t.Fatalf("membership review: %+v %v", join, err)
	}
	bad, err := store.CreateZoneJoinSelection(t.Context(), third, account, account, zone, 12.9, 77.6, time.Now(), identity.AssociationSelection{RequestID: "bad-selection", UnitID: "missing", Relationship: identity.RelationshipOccupant})
	if err == nil {
		t.Fatalf("missing unit accepted: %+v", bad)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM approval_workflows WHERE target_id=$1`, third).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial compound join wrote requests: %d %v", count, err)
	}
	const withoutDirectory = "a4725747-5f4d-4a44-b899-66b3c695b2c6"
	if err = store.EnsureZoneReference(t.Context(), account, withoutDirectory, "commercial"); err != nil {
		t.Fatal(err)
	}
	joinWithoutUnit, err := store.CreateZoneJoinRequest(t.Context(), third, account, withoutDirectory, identity.MembershipTypeResident, 12.9, 77.6, time.Now())
	if err != nil || joinWithoutUnit.Status != "approved" {
		t.Fatalf("no-directory join: %+v %v", joinWithoutUnit, err)
	}
	if status, err := store.AppointOfficeMember(t.Context(), account, withoutDirectory, third, "", "admin"); err != nil || status != "approved" {
		t.Fatalf("default first Admin setup: %q %v", status, err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		if err = db.QueryRow(`SELECT count(*) FROM approval_events WHERE processed_at IS NULL`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("DBOS left %d committed approval events unprocessed", count)
		}
		time.Sleep(50 * time.Millisecond)
	}

}
