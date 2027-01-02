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
	initial, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE id=$1 AND account_id=$2 AND scope_kind='zonity' AND scope_id=$3`, id, owner, zone))
	if err != nil {
		return initial, err
	}
	var initialPayload zoneJoinPayload
	if err = json.Unmarshal(initial.Payload, &initialPayload); err != nil {
		return initial, err
	}
	if _, err = lockZoneMove(ctx, tx, owner, zone, initialPayload.SourceZone); err != nil {
		return initial, err
	}
	w, err := approval.ResolveWorkflow(ctx, tx, id)
	if err != nil {
		return w, err
	}
	if w.Scope.AccountID != owner || w.Scope.Kind != "zonity" || w.Scope.ID != zone || w.TargetID == reviewer || w.RequestedBy == reviewer || w.Kind == "unit-directory-correction" {
		return w, ErrWorkIneligible
	}
	if err = checkActiveOfficeAdmin(ctx, tx, owner, zone, reviewer); err != nil {
		return w, err
	}
	if decision.Status == approval.Approved && (w.Kind == "zone-admin-appointment" || w.Kind == "zone-admin-recovery" || w.Kind == "zone-staff-appointment") {
		if err = lockZoneOfficeCandidate(ctx, tx, w.TargetID); err != nil {
			return w, err
		}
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
			w, err = s.evaluateZoneWorkflow(ctx, tx, w)
			if err != nil {
				return w, err
			}
		} else if w.Status == approval.Rejected && w.Kind == zoneMembershipKind {
			if err = s.closeDependentZoneIntent(ctx, tx, w, reviewer, "Zonity admission rejected"); err != nil {
				return w, err
			}
		}
	}
	return w, tx.Commit()
}

func (s *PostgresStore) activateZoneWorkflow(ctx context.Context, tx *sql.Tx, w approval.Workflow) (approval.Workflow, error) {
	if w.Status != approval.Approved || w.Activation != approval.ActivationWaiting || (w.AcceptanceRequired && w.AcceptedAt == nil) {
		return w, nil
	}
	var payload zoneJoinPayload
	if err := json.Unmarshal(w.Payload, &payload); err != nil {
		return w, err
	}
	var user string
	canRemove := w.Kind == "zone-admin-revocation" || w.Kind == "zone-staff-removal" || (w.Kind == "zone-membership-correction" && !payload.Reinstate)
	if err := tx.QueryRowContext(ctx, `SELECT id FROM identity_users WHERE id=$1 AND ($2 OR onboarding_state<>'suspended') FOR NO KEY UPDATE`, w.TargetID, canRemove).Scan(&user); err != nil {
		return w, err
	}
	switch w.Kind {
	case "zone-association-concern":
		return s.completeConcern(ctx, tx, w)
	case "zone-membership-amendment", "zone-membership-correction":
		if w.Kind == "zone-membership-correction" && !payload.Reinstate {
			if err := withdrawZoneMembership(ctx, tx, user, payload.MemberAccount, w.Scope.ID); err != nil {
				return w, err
			}
			if err := s.closeZoneDeparted(ctx, tx, w.Scope.AccountID, w.Scope.ID, user, w.ID, w.RequestedBy, "Zonity membership corrected"); err != nil {
				return w, err
			}
			break
		}
		if err := checkZoneMembershipChange(ctx, tx, w.Scope, user, payload); err != nil {
			return w, err
		}
		if payload.SourceZone != "" {
			if err := withdrawZoneMembership(ctx, tx, user, payload.SourceAccount, payload.SourceZone); err != nil {
				return w, err
			}
			if err := s.closeZoneDeparted(ctx, tx, payload.SourceOwner, payload.SourceZone, user, w.ID, w.RequestedBy, "Zonity membership moved"); err != nil {
				return w, err
			}
		}
		if payload.PreviousType != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE identity_zone_memberships SET membership_type=$4 WHERE user_id=$1 AND operator_account_id=$2 AND zone_id=$3 AND status='active'`, user, payload.MemberAccount, w.Scope.ID, payload.MembershipType); err != nil {
				return w, err
			}
			if payload.MembershipType == MembershipTypeNonResident {
				if _, err := tx.ExecContext(ctx, `UPDATE identity_office_assignments SET active=false WHERE user_id=$1 AND operator_account_id=$2 AND zonity_id=$3 AND role='admin' AND active`, user, payload.MemberAccount, w.Scope.ID); err != nil {
					return w, err
				}
			}
			break
		}
		fallthrough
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
		if err := s.closeZoneDeparted(ctx, tx, w.Scope.AccountID, w.Scope.ID, user, w.ID, w.RequestedBy, "Zonity membership withdrawn"); err != nil {
			return w, err
		}
	case "zone-admin-appointment", "zone-admin-recovery", "zone-staff-appointment":
		role := "admin"
		if w.Kind == "zone-staff-appointment" {
			role = "staff"
		}
		if err := grantOffice(ctx, tx, w.Scope.AccountID, w.Scope.ID, user, role); err != nil {
			return w, err
		}
	case "zone-admin-resignation", "zone-admin-revocation", "zone-staff-removal":
		role := "admin"
		if w.Kind == "zone-staff-removal" {
			role = "staff"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE identity_office_assignments SET active=false WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3 AND role=$4 AND active`, w.Scope.AccountID, w.Scope.ID, user, role); err != nil {
			return w, err
		}
		if w.Kind == "zone-admin-revocation" {
			if err := s.closeZoneAdminIntent(ctx, tx, w.Scope.AccountID, w.Scope.ID, user, w.RequestedBy, "Zonity Admin revoked"); err != nil {
				return w, err
			}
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
	if w.Kind == "zone-admin-recovery" {
		if err = s.closeZoneAdminIntent(ctx, tx, w.Scope.AccountID, w.Scope.ID, user, w.RequestedBy, "Zonity Admin recovered"); err != nil {
			return w, err
		}
	}
	if w.Kind != "zone-admin-appointment" && w.Kind != "zone-admin-recovery" {
		if err = s.reconcileZoneAdmins(ctx, tx, w.Scope.AccountID, w.Scope.ID); err != nil {
			return w, err
		}
	}
	if w.Kind == "zone-admin-resignation" || w.Kind == "zone-admin-revocation" || w.Kind == "zone-membership-withdrawal" || w.Kind == "zone-membership-correction" || w.Kind == "zone-membership-amendment" {
		if err = s.reconcileZoneMemberships(ctx, tx, w.Scope.AccountID, w.Scope.ID); err != nil {
			return w, err
		}
	}
	if payload.SourceZone != "" {
		if err = s.reconcileZoneAdmins(ctx, tx, payload.SourceOwner, payload.SourceZone); err != nil {
			return w, err
		}
		if err = s.reconcileZoneMemberships(ctx, tx, payload.SourceOwner, payload.SourceZone); err != nil {
			return w, err
		}
		if err = s.reconcileZoneUnits(ctx, tx, payload.SourceOwner, payload.SourceZone); err != nil {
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
	previous, err := approval.ResolveWorkflow(ctx, tx, id)
	if err == nil {
		var payload zoneJoinPayload
		if json.Unmarshal(previous.Payload, &payload) != nil || payload.MemberAccount != account || previous.Kind != "zone-membership-withdrawal" || previous.Scope != scope || previous.TargetID != user || previous.RequestedBy != user {
			return approval.Workflow{}, approval.ErrConflict
		}
		return previous, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return approval.Workflow{}, err
	}
	pending, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND target_id=$3 AND requester_id=$3 AND workflow_key='zone-membership-withdrawal' AND activation='waiting' AND status IN ('pending','approved') AND body->'payload'->>'member_account'=$4 ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, owner, zone, user, account))
	if err == nil {
		if err = s.approvalRepo.BindAlias(ctx, tx, id, pending.ID); err != nil {
			return pending, err
		}
		return pending, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return pending, err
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
	previous, err := approval.ResolveWorkflow(ctx, tx, id)
	if err == nil {
		if previous.Scope != scope || previous.Kind != "zone-admin-appointment" || previous.TargetID != user || previous.RequestedBy != user {
			return approval.Workflow{}, approval.ErrConflict
		}
		return previous, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return approval.Workflow{}, err
	}
	pending, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_id=$2 AND scope_kind='zonity' AND target_id=$3 AND workflow_key='zone-admin-appointment' AND status IN ('pending','approved') AND activation='waiting' ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, account, zone, user))
	if err == nil {
		if pending.RequestedBy != user {
			return approval.Workflow{}, approval.ErrConflict
		}
		if err = s.approvalRepo.BindAlias(ctx, tx, id, pending.ID); err != nil {
			return pending, err
		}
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
		if err == nil {
			err = s.approvalRepo.BindAlias(ctx, tx, id, current.ID)
		}
		return current, err
	}
	restricted, err := zoneRestriction(ctx, tx, account, zone, user, "zone-admin-revocation", "zone-admin-recovery")
	if err != nil {
		return approval.Workflow{}, err
	}
	if restricted {
		return approval.Workflow{}, ErrWorkIneligible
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
	facts := approval.Facts{RequiresReview: w.ReviewRequired}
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
	if w.Status != approval.Approved || !eligible || (w.AcceptanceRequired && w.AcceptedAt == nil) {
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

// CanRequestZonityAdmin is the current eligibility to submit an appointment
// request. The request's policy and work eligibility still govern activation.
func (s *PostgresStore) CanRequestZonityAdmin(ctx context.Context, account, owner, zone, user string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	eligible, err := canRequestZonityAdmin(ctx, tx, account, owner, zone, user, false)
	if err != nil {
		return false, err
	}
	return eligible, tx.Commit()
}

func canRequestZonityAdmin(ctx context.Context, tx *sql.Tx, account, owner, zone, user string, allowDiscovery bool) (bool, error) {
	if account != owner {
		return false, nil
	}
	var eligible bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_users u,identity_operator_accounts a
 WHERE u.id=$3 AND u.onboarding_state<>'suspended' AND a.id=$1 AND a.status='active'
 AND (EXISTS(SELECT 1 FROM identity_zone_memberships WHERE operator_account_id=$1 AND zone_id=$2 AND user_id=$3 AND status='active' AND membership_type='resident')
 OR ($4 AND NOT EXISTS(SELECT 1 FROM identity_zone_memberships WHERE zone_id=$2 AND user_id=$3 AND status='active'))))`, account, zone, user, allowDiscovery).Scan(&eligible); err != nil || !eligible {
		return false, err
	}
	restricted, err := zoneRestriction(ctx, tx, owner, zone, user, "zone-admin-revocation", "zone-admin-recovery")
	return !restricted, err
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
		ready, err := tryZoneUserLock(ctx, tx, w.TargetID)
		if err != nil {
			return err
		}
		if !ready {
			continue
		}
		w, err = approval.LoadWorkflow(ctx, tx, w.ID)
		if err != nil {
			return err
		}
		if _, err = s.evaluateZoneAdmin(ctx, tx, w); err != nil {
			return err
		}
	}
	return nil
}
