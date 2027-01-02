//go:build integration

package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
)

const (
	notificationAccount   = identity.DefaultOperatorAccountID
	notificationZone      = "77888888-1111-4111-8111-111111111111"
	notificationUnit      = "unit-101-001"
	notificationOtherUnit = "unit-102-001"
)

type notificationFixture struct {
	db                                                              *sql.DB
	store                                                           *identity.PostgresStore
	officeAdmin, unitOwner, unitAdmin, applicant, otherAdmin, staff string
}

func newNotificationFixture(t *testing.T) notificationFixture {
	t.Helper()
	db := testdb.Start(t).Open(t, authProductionDDL(t))
	if err := ensureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewPostgresStore(db, []byte(strings.Repeat("n", 32)))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.EnsureZoneReference(t.Context(), notificationAccount, notificationZone, "residential"); err != nil {
		t.Fatal(err)
	}
	f := notificationFixture{db: db, store: store}
	users := []*string{&f.officeAdmin, &f.unitOwner, &f.unitAdmin, &f.applicant, &f.otherAdmin, &f.staff}
	for i, dest := range users {
		*dest = strings.Repeat(fmt.Sprintf("%x", i+1), 32)
		f.exec(t, `INSERT INTO identity_users(id,phone,created_at) VALUES($1,$2,now())`, *dest, fmt.Sprintf("+199999920%02d", i))
		memberType := "resident"
		if *dest == f.unitOwner {
			memberType = "non_resident"
		}
		f.exec(t, `INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES($1,$2,$3,'active',now(),$4)`, *dest, notificationAccount, notificationZone, memberType)
	}
	f.exec(t, `INSERT INTO identity_work_enrollments(user_id,work_type) VALUES($1,'office'),($2,'office')`, f.officeAdmin, f.staff)
	f.exec(t, `INSERT INTO identity_offices(operator_account_id,zonity_id) VALUES($1,$2)`, notificationAccount, notificationZone)
	f.exec(t, `INSERT INTO identity_office_assignments(operator_account_id,zonity_id,user_id,role) VALUES($1,$2,$3,'admin'),($1,$2,$4,'staff')`, notificationAccount, notificationZone, f.officeAdmin, f.staff)
	f.exec(t, `INSERT INTO identity_unit_directories(operator_account_id,zone_id,directory) VALUES($1,$2,$3::jsonb)`, notificationAccount, notificationZone,
		`{"revision":1,"layout":"apartment","premises":[{"code":"101","units":[{"id":"unit-101-001","portion":"001"}]},{"code":"102","units":[{"id":"unit-102-001","portion":"001"}]}]}`)
	f.request(t, f.unitOwner, notificationUnit, "unit-ownership-claim", "owner")
	f.request(t, f.unitAdmin, notificationUnit, "unit-membership", "occupant")
	f.request(t, f.unitAdmin, notificationUnit, "unit-admin-appointment", "admin")
	f.request(t, f.otherAdmin, notificationOtherUnit, "unit-ownership-claim", "other-owner")
	f.request(t, f.otherAdmin, notificationOtherUnit, "unit-membership", "other-occupant")
	f.request(t, f.otherAdmin, notificationOtherUnit, "unit-admin-appointment", "other-admin")
	f.drain(t)
	return f
}

func (f notificationFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (f notificationFixture) request(t *testing.T, user, unit, kind, id string) approval.Workflow {
	t.Helper()
	w, err := f.store.RequestUnitWorkflow(t.Context(), notificationAccount, notificationAccount, notificationZone, user, identity.UnitWorkflowInput{UnitID: unit, Kind: kind, RequestID: id})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (f notificationFixture) drain(t *testing.T) {
	t.Helper()
	for i := 0; i < 20; i++ {
		rows, err := f.db.QueryContext(t.Context(), `SELECT id FROM approval_events WHERE processed_at IS NULL ORDER BY created_at,id`)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
		if len(ids) == 0 {
			return
		}
		for _, id := range ids {
			if err := f.store.ProcessApprovalEvent(t.Context(), id); err != nil {
				t.Fatalf("process %s: %v", id, err)
			}
		}
	}
	t.Fatal("approval events continue to be generated")
}

func (f notificationFixture) inbox(t *testing.T, user string, parent bool) []identity.ApprovalNotification {
	t.Helper()
	notes, err := f.store.ListApprovalNotifications(t.Context(), notificationAccount, notificationAccount, notificationZone, user, parent)
	if err != nil {
		t.Fatal(err)
	}
	return notes
}

func notificationMatches(notes []identity.ApprovalNotification, id string) []identity.ApprovalNotification {
	var result []identity.ApprovalNotification
	for _, note := range notes {
		if note.WorkflowID == id {
			result = append(result, note)
		}
	}
	return result
}

func TestApprovalNotificationRecipientPrivacy(t *testing.T) {
	f := newNotificationFixture(t)
	const requestID = "additional-occupant"
	request := f.request(t, f.applicant, notificationUnit, "unit-membership", requestID)
	if request.Status != approval.Pending {
		t.Fatalf("existing Unit Admin should review: %+v", request)
	}
	before := len(f.inbox(t, f.unitOwner, false))
	f.drain(t)
	ownerNotes := f.inbox(t, f.unitOwner, false)
	if len(ownerNotes) <= before {
		t.Fatalf("expected new occupancy revision notices for non-occupying owner, got %d -> %d", before, len(ownerNotes))
	}
	for _, note := range ownerNotes {
		if note.Kind == "unit-membership" && note.Status == approval.Pending {
			if note.WorkflowID != "" || note.TargetID != "" || strings.Contains(note.ID, requestID) || note.UnitID != notificationUnit {
				t.Fatalf("owner-only notice leaked another occupant: %+v", note)
			}
		}
	}
	for _, recipient := range []struct {
		user   string
		parent bool
	}{{f.applicant, false}, {f.unitAdmin, false}, {f.officeAdmin, true}} {
		notes := notificationMatches(f.inbox(t, recipient.user, recipient.parent), request.ID)
		if len(notes) == 0 || notes[0].Version != request.Version || notes[0].TargetID != f.applicant {
			t.Fatalf("eligible recipient %s did not get pending request revision: %+v", recipient.user, notes)
		}
	}
	for _, user := range []string{f.otherAdmin, f.staff} {
		if notes := notificationMatches(f.inbox(t, user, false), requestID); len(notes) != 0 {
			t.Fatalf("unrelated user %s saw private unit request: %+v", user, notes)
		}
	}
	if _, err := f.store.ListApprovalNotifications(t.Context(), notificationAccount, notificationAccount, notificationZone, f.staff, true); !errors.Is(err, identity.ErrWorkIneligible) {
		t.Fatalf("staff received parent inbox: %v", err)
	}

	const otherAccount = "notification-other-account"
	f.exec(t, `INSERT INTO identity_operator_accounts(id,display_name,status,created_at) VALUES($1,'Other','active',now())`, otherAccount)
	otherNotes, err := f.store.ListApprovalNotifications(t.Context(), otherAccount, notificationAccount, notificationZone, f.applicant, false)
	if err != nil || len(otherNotes) != 0 {
		t.Fatalf("cross-account inbox leakage: %+v %v", otherNotes, err)
	}

	approved, err := f.store.ReviewUnitWorkflow(t.Context(), notificationAccount, notificationZone, f.unitAdmin, requestID, approval.Decision{Status: approval.Approved, Version: request.Version})
	if err != nil {
		t.Fatal(err)
	}
	f.drain(t)
	notes := notificationMatches(f.inbox(t, f.applicant, false), requestID)
	if len(notes) < 2 || notes[0].Version != approved.Version || notes[0].Status != approval.Approved {
		t.Fatalf("immutable revisions not retained: %+v", notes)
	}
	seen := map[int64]bool{}
	for _, note := range notes {
		if seen[note.Version] {
			t.Fatalf("duplicate decision version: %+v", notes)
		}
		seen[note.Version] = true
	}
	// Associated residents may escalate a concern. Local admins and owners
	// receive a minimal notice, while only the reporter and parent admin
	// receive the actionable request identifier.
	concern, err := f.store.TransitionApprovalWorkflow(t.Context(), notificationAccount, notificationAccount, notificationZone, f.applicant, identity.WorkflowCommand{
		Kind: "report-concern", RequestID: "occupancy-concern", ReferenceID: approved.ID, Version: approved.Version, Reason: "please review this grant",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	f.drain(t)
	for _, user := range []string{f.unitOwner, f.unitAdmin} {
		found := false
		for _, note := range f.inbox(t, user, false) {
			if note.Kind == "unit-association-concern" {
				found = true
				if note.WorkflowID != "" || note.TargetID != "" {
					t.Fatalf("concern notice leaked reporter identity: %+v", note)
				}
			}
		}
		if !found {
			t.Fatalf("relevant recipient %s missed concern", user)
		}
	}
	if notes := notificationMatches(f.inbox(t, f.officeAdmin, true), concern.ID); len(notes) == 0 || notes[0].TargetID != f.applicant {
		t.Fatalf("parent reviewer missed concern: %+v", notes)
	}
	if notes := notificationMatches(f.inbox(t, f.applicant, false), concern.ID); len(notes) == 0 {
		t.Fatal("reporter missed concern receipt")
	}
	f.exec(t, `UPDATE identity_unit_admin_assignments SET active=false WHERE user_id=$1 AND unit_id=$2`, f.unitAdmin, notificationUnit)
	if visible := notificationMatches(f.inbox(t, f.unitAdmin, false), requestID); len(visible) != 0 {
		t.Fatalf("former Unit Admin still sees private request: %+v", visible)
	}
	f.exec(t, `UPDATE identity_unit_associations SET active=false WHERE user_id=$1 AND unit_id=$2 AND relationship='ownership'`, f.unitOwner, notificationUnit)
	if notes := f.inbox(t, f.unitOwner, false); len(notes) == 0 {
		t.Fatal("own receipt history disappeared with role removal")
	} else {
		for _, note := range notes {
			if note.WorkflowID == "" {
				t.Fatalf("former owner still sees others' activity: %+v", note)
			}
		}
	}
	f.exec(t, `UPDATE identity_office_assignments SET active=false WHERE user_id=$1`, f.officeAdmin)
	if _, err := f.store.ListApprovalNotifications(t.Context(), notificationAccount, notificationAccount, notificationZone, f.officeAdmin, true); !errors.Is(err, identity.ErrWorkIneligible) {
		t.Fatalf("former parent Admin received inbox: %v", err)
	}
	f.exec(t, `UPDATE identity_users SET onboarding_state='suspended' WHERE id=$1`, f.applicant)
	if _, err := f.store.ListApprovalNotifications(t.Context(), notificationAccount, notificationAccount, notificationZone, f.applicant, false); !errors.Is(err, identity.ErrWorkIneligible) {
		t.Fatalf("suspended user received inbox: %v", err)
	}
}

func TestApprovalNotificationAtomicRetry(t *testing.T) {
	f := newNotificationFixture(t)
	request := f.request(t, f.applicant, notificationUnit, "unit-ownership-claim", "contested-owner")
	if request.Status != approval.Pending {
		t.Fatalf("additional owner should require review: %+v", request)
	}
	var eventID string
	if err := f.db.QueryRowContext(t.Context(), `SELECT id FROM approval_events WHERE workflow_id=$1 AND version=$2`, request.ID, request.Version).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `CREATE FUNCTION fail_notification_delivery() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test notification failure'; END $$;
CREATE TRIGGER fail_notification_delivery BEFORE INSERT ON identity_approval_notifications FOR EACH ROW EXECUTE FUNCTION fail_notification_delivery()`)
	if err := f.store.ProcessApprovalEvent(t.Context(), eventID); err == nil {
		t.Fatal("injected notification failure did not roll back processing")
	}
	var processed bool
	var count int
	if err := f.db.QueryRowContext(t.Context(), `SELECT processed_at IS NOT NULL,(SELECT count(*) FROM identity_approval_notifications WHERE event_id=$1) FROM approval_events WHERE id=$1`, eventID).Scan(&processed, &count); err != nil {
		t.Fatal(err)
	}
	if processed || count != 0 {
		t.Fatalf("partial delivery committed: processed=%t notifications=%d", processed, count)
	}
	f.exec(t, `DROP TRIGGER fail_notification_delivery ON identity_approval_notifications; DROP FUNCTION fail_notification_delivery()`)
	for range 2 {
		if err := f.store.ProcessApprovalEvent(t.Context(), eventID); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.db.QueryRowContext(t.Context(), `SELECT processed_at IS NOT NULL,(SELECT count(*) FROM identity_approval_notifications WHERE event_id=$1) FROM approval_events WHERE id=$1`, eventID).Scan(&processed, &count); err != nil {
		t.Fatal(err)
	}
	if !processed || count != 3 {
		t.Fatalf("idempotent delivery expected claimant, owner, and parent Admin: processed=%t recipients=%d", processed, count)
	}
	if notes := notificationMatches(f.inbox(t, f.unitAdmin, false), request.ID); len(notes) != 0 {
		t.Fatalf("unit admin received private ownership workflow: %+v", notes)
	}
}
