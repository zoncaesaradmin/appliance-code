package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"appliance-code/sdk/golang/approval"
)

func (s *PostgresStore) ReviewZoneWorkflow(ctx context.Context, owner, zone, reviewer, id string, decision approval.Decision) (approval.Workflow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return approval.Workflow{}, err
	}
	defer tx.Rollback()
	if err = lockOffice(ctx, tx, owner, zone); err != nil {
		return approval.Workflow{}, err
	}
	w, err := approval.LoadWorkflow(ctx, tx, id)
	if err != nil {
		return w, err
	}
	if w.Scope.AccountID != owner || w.Scope.Kind != "zonity" || w.Scope.ID != zone || w.TargetID == reviewer || w.RequestedBy == reviewer {
		return w, ErrWorkIneligible
	}
	if err = checkActiveOfficeAdmin(ctx, tx, owner, zone, reviewer); err != nil {
		return w, err
	}
	before := w.Version
	w, changed, err := w.Review(reviewer, decision, time.Now())
	if err != nil {
		return w, err
	}
	if changed {
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return w, err
		}
		if w.Status == approval.Approved {
			if w.Kind == "zone-admin-appointment" {
				w, err = s.evaluateZoneAdmin(ctx, tx, w)
			} else {
				w, err = s.activateZoneWorkflow(ctx, tx, w)
			}
			if err != nil {
				return w, err
			}
		}
	}
	return w, tx.Commit()
}

func (s *PostgresStore) activateZoneWorkflow(ctx context.Context, tx *sql.Tx, w approval.Workflow) (approval.Workflow, error) {
	if w.Status != approval.Approved || w.Activation != approval.ActivationWaiting {
		return w, nil
	}
	var payload zoneJoinPayload
	if err := json.Unmarshal(w.Payload, &payload); err != nil {
		return w, err
	}
	var user string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM identity_users WHERE id=$1 AND onboarding_state<>'suspended' FOR NO KEY UPDATE`, w.TargetID).Scan(&user); err != nil {
		return w, err
	}
	switch w.Kind {
	case zoneMembershipKind:
		var sameType, otherAccount bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships WHERE user_id=$1 AND status='active' AND membership_type=$2 AND zone_id<>$3),
 EXISTS(SELECT 1 FROM identity_zone_memberships WHERE user_id=$1 AND status='active' AND zone_id=$3 AND operator_account_id<>$4)`, user, payload.MembershipType, w.Scope.ID, payload.MemberAccount).Scan(&sameType, &otherAccount); err != nil {
			return w, err
		}
		if sameType {
			return w, ErrMembershipLimit
		}
		if otherAccount {
			return w, ErrAlreadyMember
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES($1,$2,$3,'active',now(),$4)
 ON CONFLICT(user_id,operator_account_id,zone_id) DO UPDATE SET status='active',joined_at=now(),membership_type=EXCLUDED.membership_type WHERE identity_zone_memberships.status='revoked'`, user, payload.MemberAccount, w.Scope.ID, payload.MembershipType); err != nil {
			return w, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE identity_users SET onboarding_state='onboarded' WHERE id=$1`, user); err != nil {
			return w, err
		}
	case "zone-membership-withdrawal":
		if err := withdrawZoneMembership(ctx, tx, user, payload.MemberAccount, w.Scope.ID); err != nil {
			return w, err
		}
		if err := s.closeUnitRequests(ctx, tx, w.Scope.AccountID, w.Scope.ID, user, w.RequestedBy, "Zonity membership withdrawn", []string{}); err != nil {
			return w, err
		}
	case "zone-admin-appointment":
		if err := grantOffice(ctx, tx, w.Scope.AccountID, w.Scope.ID, user, "admin"); err != nil {
			return w, err
		}
	default:
		return w, approval.ErrInvalid
	}
	before := w.Version
	w, _, err := w.Activate(before)
	if err != nil {
		return w, err
	}
	if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
		return w, err
	}
	if w.Kind != "zone-admin-appointment" {
		if err = s.reconcileZoneAdmins(ctx, tx, w.Scope.AccountID, w.Scope.ID); err != nil {
			return w, err
		}
	}
	return w, s.reconcileZoneUnits(ctx, tx, w.Scope.AccountID, w.Scope.ID)
}

func withdrawZoneMembership(ctx context.Context, tx *sql.Tx, user, account, zone string) error {
	for _, stmt := range []string{
		`UPDATE identity_zone_memberships SET status='revoked' WHERE user_id=$1 AND operator_account_id=$2 AND zone_id=$3 AND status='active'`,
		`UPDATE identity_unit_associations SET active=false,changed_at=now() WHERE user_id=$1 AND operator_account_id=$2 AND zone_id=$3 AND active`,
		`UPDATE identity_unit_admin_assignments a SET active=false WHERE a.user_id=$1 AND a.zone_id=$3 AND EXISTS(SELECT 1 FROM identity_unit_associations o WHERE o.owner_account_id=a.owner_account_id AND o.zone_id=a.zone_id AND o.unit_id=a.unit_id AND o.user_id=a.user_id AND o.operator_account_id=$2)`,
		`UPDATE identity_office_assignments SET active=false WHERE user_id=$1 AND operator_account_id=$2 AND zonity_id=$3 AND active`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, user, account, zone); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) reconcileZoneUnits(ctx context.Context, tx *sql.Tx, owner, zone string) error {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT scope_id FROM approval_workflows WHERE account_id=$1 AND scope_kind='unit' AND parent_id=$2 AND activation='waiting' AND status IN ('pending','approved') ORDER BY scope_id`, owner, zone)
	if err != nil {
		return err
	}
	var units []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		units = append(units, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range units {
		if err = s.reconcileUnitWorkflows(ctx, tx, owner, zone, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) RequestZoneWithdrawal(ctx context.Context, account, owner, zone, user, id string) (approval.Workflow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return approval.Workflow{}, err
	}
	defer tx.Rollback()
	if err = lockOffice(ctx, tx, owner, zone); err != nil {
		return approval.Workflow{}, err
	}
	if id == "" || len(id) > 128 {
		return approval.Workflow{}, approval.ErrInvalid
	}
	scope := approval.Scope{AccountID: owner, Kind: "zonity", ID: zone}
	previous, err := approval.LoadWorkflow(ctx, tx, id)
	if err == nil {
		if previous.Kind != "zone-membership-withdrawal" || previous.Scope != scope || previous.TargetID != user {
			return approval.Workflow{}, approval.ErrConflict
		}
		return previous, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return approval.Workflow{}, err
	}
	var membershipType MembershipType
	if err = tx.QueryRowContext(ctx, `SELECT membership_type FROM identity_zone_memberships WHERE user_id=$1 AND operator_account_id=$2 AND zone_id=$3 AND status='active'`, user, account, zone).Scan(&membershipType); err != nil {
		return approval.Workflow{}, err
	}
	payload, err := json.Marshal(zoneJoinPayload{MemberAccount: account, MembershipType: membershipType})
	if err != nil {
		return approval.Workflow{}, err
	}
	w, err := approval.NewWorkflow(id, user, user, scope, s.approvalRules["zone-membership-withdrawal"], payload, time.Now())
	if err != nil {
		return w, err
	}
	if err = s.approvalRepo.Insert(ctx, tx, w); err != nil {
		return w, err
	}
	outcome, err := approval.Evaluate(w.Policy.Mode, approval.Facts{PrerequisitesMet: true})
	if err != nil {
		return w, err
	}
	if outcome == approval.Automatic {
		before := w.Version
		w, _, err = w.Review("system-policy", approval.Decision{Status: approval.Approved, Version: before, Reason: string(w.Policy.Mode)}, time.Now())
		if err != nil {
			return w, err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return w, err
		}
		w, err = s.activateZoneWorkflow(ctx, tx, w)
		if err != nil {
			return w, err
		}
	}
	return w, tx.Commit()
}

func (s *PostgresStore) submitZoneAdminWorkflow(ctx context.Context, tx *sql.Tx, account, zone, user, id string, allowPending bool) (approval.Workflow, error) {
	scope := approval.Scope{AccountID: account, Kind: "zonity", ID: zone}
	if id == "" || len(id) > 128 {
		return approval.Workflow{}, approval.ErrInvalid
	}
	previous, err := approval.LoadWorkflow(ctx, tx, id)
	if err == nil {
		if previous.Scope != scope || previous.Kind != "zone-admin-appointment" || previous.TargetID != user || previous.RequestedBy != user {
			return approval.Workflow{}, approval.ErrConflict
		}
		return previous, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return approval.Workflow{}, err
	}
	pending, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_id=$2 AND scope_kind='zonity' AND target_id=$3 AND workflow_key='zone-admin-appointment' AND status='pending' ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, account, zone, user))
	if err == nil {
		return pending, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return approval.Workflow{}, err
	}
	var alreadyAdmin bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_office_assignments WHERE user_id=$1 AND operator_account_id=$2 AND zonity_id=$3 AND role='admin' AND active)`, user, account, zone).Scan(&alreadyAdmin); err != nil {
		return approval.Workflow{}, err
	}
	if alreadyAdmin {
		current, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_id=$2 AND scope_kind='zonity' AND target_id=$3 AND workflow_key='zone-admin-appointment' AND activation='effective' ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, account, zone, user))
		if errors.Is(err, sql.ErrNoRows) {
			return approval.Workflow{}, approval.ErrConflict
		}
		return current, err
	}
	var active bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id WHERE m.user_id=$1 AND m.operator_account_id=$2 AND m.zone_id=$3 AND m.status='active' AND m.membership_type='resident' AND u.onboarding_state<>'suspended')`, user, account, zone).Scan(&active); err != nil {
		return approval.Workflow{}, err
	}
	if !active && !allowPending {
		return approval.Workflow{}, errResidentMembershipNeeded
	}
	payload, err := json.Marshal(zoneJoinPayload{MemberAccount: account, MembershipType: MembershipTypeResident})
	if err != nil {
		return approval.Workflow{}, err
	}
	w, err := approval.NewWorkflow(id, user, user, scope, s.approvalRules["zone-admin-appointment"], payload, time.Now())
	if err != nil {
		return w, err
	}
	if err = s.approvalRepo.Insert(ctx, tx, w); err != nil {
		return w, err
	}
	return s.evaluateZoneAdmin(ctx, tx, w)
}

func (s *PostgresStore) evaluateZoneAdmin(ctx context.Context, tx *sql.Tx, w approval.Workflow) (approval.Workflow, error) {
	if w.Activation != approval.ActivationWaiting {
		return w, nil
	}
	facts := approval.Facts{}
	var hasAdmin, eligible bool
	if err := tx.QueryRowContext(ctx, activeOfficeAdminSQL, w.Scope.AccountID, w.Scope.ID).Scan(&hasAdmin); err != nil {
		return w, err
	}
	if hasAdmin {
		facts.ActiveAdmins = 1
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id LEFT JOIN identity_work_enrollments e ON e.user_id=u.id WHERE m.user_id=$1 AND m.operator_account_id=$2 AND m.zone_id=$3 AND m.status='active' AND m.membership_type='resident' AND u.onboarding_state<>'suspended' AND (e.work_type IS NULL OR e.work_type='office'))`, w.TargetID, w.Scope.AccountID, w.Scope.ID).Scan(&eligible); err != nil {
		return w, err
	}
	facts.PrerequisitesMet = eligible
	if w.Status == approval.Pending {
		outcome, err := approval.Evaluate(w.Policy.Mode, facts)
		if err != nil || outcome != approval.Automatic {
			return w, err
		}
		before := w.Version
		w, _, err = w.Review("system-policy", approval.Decision{Status: approval.Approved, Version: before, Reason: string(w.Policy.Mode)}, time.Now())
		if err != nil {
			return w, err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return w, err
		}
	}
	if w.Status != approval.Approved || !eligible {
		return w, nil
	}
	return s.activateZoneWorkflow(ctx, tx, w)
}

func (s *PostgresStore) RequestZoneAdminWorkflow(ctx context.Context, account, zone, user, id string) (approval.Workflow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return approval.Workflow{}, err
	}
	defer tx.Rollback()
	if err = lockOffice(ctx, tx, account, zone); err != nil {
		return approval.Workflow{}, err
	}
	w, err := s.submitZoneAdminWorkflow(ctx, tx, account, zone, user, id, false)
	if err != nil {
		return w, err
	}
	return w, tx.Commit()
}

func (s *PostgresStore) reconcileZoneAdmins(ctx context.Context, tx *sql.Tx, owner, zone string) error {
	rows, err := tx.QueryContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_id=$2 AND scope_kind='zonity' AND workflow_key='zone-admin-appointment' AND activation='waiting' AND status IN ('pending','approved') ORDER BY created_at,id`, owner, zone)
	if err != nil {
		return err
	}
	var pending []approval.Workflow
	for rows.Next() {
		w, err := approval.ScanWorkflow(rows)
		if err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, w)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, w := range pending {
		if _, err = s.evaluateZoneAdmin(ctx, tx, w); err != nil {
			return err
		}
	}
	return nil
}
