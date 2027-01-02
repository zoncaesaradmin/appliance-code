package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"appliance-code/sdk/golang/approval"
)

func unitCorrectionKind(kind string) bool {
	switch kind {
	case "unit-membership-correction", "unit-ownership-correction", "unit-admin-revocation", "unit-admin-recovery":
		return true
	default:
		return false
	}
}

func effectiveUnitAdmin(ctx context.Context, tx *sql.Tx, owner, zone, unit, actor string) (bool, error) {
	var eligible bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_admin_assignments a
 JOIN identity_unit_associations o ON o.owner_account_id=a.owner_account_id AND o.zone_id=a.zone_id AND o.unit_id=a.unit_id AND o.user_id=a.user_id AND o.relationship='occupancy' AND o.active
 JOIN identity_zone_memberships m ON m.operator_account_id=o.operator_account_id AND m.zone_id=o.zone_id AND m.user_id=o.user_id AND m.status='active' AND m.membership_type='resident'
 JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
 WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.unit_id=$3 AND a.user_id=$4 AND a.active
 AND EXISTS(SELECT 1 FROM identity_unit_associations own WHERE own.owner_account_id=a.owner_account_id AND own.zone_id=a.zone_id AND own.unit_id=a.unit_id AND own.relationship='ownership' AND own.active))`, owner, zone, unit, actor).Scan(&eligible)
	return eligible, err
}

func lockApprovalUsers(ctx context.Context, tx *sql.Tx, users ...string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM identity_users WHERE id=ANY($1) ORDER BY id FOR NO KEY UPDATE`, users)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
	}
	return rows.Err()
}

// RequestUnitAction handles explicit moves, nominations, corrections and
// parent recovery. The owning scope and current actor are server-resolved.
func (s *PostgresStore) RequestUnitAction(ctx context.Context, account, owner, zone, actor string, input WorkflowCommand, parent bool) (approval.Workflow, error) {
	if input.RequestID == "" || len(input.RequestID) > 128 || input.UnitID == "" || len(input.UnitID) > 64 || len(input.SourceUnitID) > 64 || len(input.Reason) > 2000 {
		return approval.Workflow{}, approval.ErrInvalid
	}
	target := input.TargetID
	if target == "" {
		target = actor
	}
	switch input.Kind {
	case "unit-membership-amendment":
		if parent || target != actor || input.SourceUnitID == "" || input.SourceUnitID == input.UnitID {
			return approval.Workflow{}, approval.ErrInvalid
		}
	case unitAdminKind:
		if target == actor || parent {
			return approval.Workflow{}, approval.ErrInvalid
		}
	case "unit-membership-correction", "unit-ownership-correction", "unit-admin-revocation", "unit-admin-recovery":
		if target == actor || strings.TrimSpace(input.Reason) == "" {
			return approval.Workflow{}, approval.ErrInvalid
		}
	default:
		return approval.Workflow{}, approval.ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return approval.Workflow{}, err
	}
	defer tx.Rollback()
	a := unitDirectoryActor{owner: owner, account: account, zone: zone, user: actor}
	if err = lockUnitDirectory(ctx, tx, a); err != nil {
		return approval.Workflow{}, err
	}
	if err = lockApprovalUsers(ctx, tx, actor, target); err != nil {
		return approval.Workflow{}, err
	}

	var memberAccount string
	if err = tx.QueryRowContext(ctx, `SELECT operator_account_id FROM identity_zone_memberships WHERE zone_id=$1 AND user_id=$2 AND status='active'`, zone, target).Scan(&memberAccount); err != nil {
		return approval.Workflow{}, err
	}
	if target == actor && account != memberAccount {
		return approval.Workflow{}, ErrWorkIneligible
	}
	if parent {
		if account != owner {
			return approval.Workflow{}, ErrWorkIneligible
		}
		if err = checkActiveOfficeAdmin(ctx, tx, owner, zone, actor); err != nil {
			return approval.Workflow{}, err
		}
	} else if target != actor {
		if input.Kind == "unit-ownership-correction" || input.Kind == "unit-admin-recovery" {
			return approval.Workflow{}, ErrWorkIneligible
		}
		eligible, err := effectiveUnitAdmin(ctx, tx, owner, zone, input.UnitID, actor)
		if err != nil {
			return approval.Workflow{}, err
		}
		if !eligible {
			return approval.Workflow{}, ErrWorkIneligible
		}
		eligible, err = transitionUnitRelationship(ctx, tx, approval.Scope{AccountID: owner, Kind: "unit", ID: input.UnitID, ParentID: zone}, account, actor, "occupancy")
		if err != nil {
			return approval.Workflow{}, err
		}
		if !eligible {
			return approval.Workflow{}, ErrWorkIneligible
		}
	}
	directory, err := readUnitDirectory(ctx, tx, a)
	if err != nil {
		return approval.Workflow{}, err
	}
	if _, err = directory.findActiveMemberUnit(input.UnitID); err != nil {
		return approval.Workflow{}, err
	}
	scope := approval.Scope{AccountID: owner, Kind: "unit", ID: input.UnitID, ParentID: zone}
	payload := unitApprovalPayload{MemberAccount: memberAccount, SourceUnitID: input.SourceUnitID, ReferenceID: input.ReferenceID, Reason: strings.TrimSpace(input.Reason)}
	if prior, loadErr := approval.ResolveWorkflow(ctx, tx, input.RequestID); loadErr == nil {
		var old unitApprovalPayload
		if json.Unmarshal(prior.Payload, &old) != nil || prior.Scope != scope || prior.Kind != input.Kind || prior.RequestedBy != actor || prior.TargetID != target ||
			old.MemberAccount != payload.MemberAccount || old.SourceUnitID != payload.SourceUnitID || old.ReferenceID != payload.ReferenceID || old.Reason != payload.Reason {
			return prior, approval.ErrConflict
		}
		return prior, nil
	} else if !errors.Is(loadErr, sql.ErrNoRows) {
		return approval.Workflow{}, loadErr
	}

	if input.Kind == "unit-membership-amendment" {
		if _, err = directory.findActiveMemberUnit(input.SourceUnitID); err != nil {
			return approval.Workflow{}, err
		}
		if err = tx.QueryRowContext(ctx, `SELECT workflow_id FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND operator_account_id=$5 AND relationship='occupancy' AND active`, owner, zone, input.SourceUnitID, target, memberAccount).Scan(&payload.SourceGrantID); err != nil {
			return approval.Workflow{}, err
		}
		var resident bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id WHERE m.operator_account_id=$1 AND m.zone_id=$2 AND m.user_id=$3 AND m.status='active' AND m.membership_type='resident' AND u.onboarding_state<>'suspended')`, memberAccount, zone, target).Scan(&resident); err != nil {
			return approval.Workflow{}, err
		}
		if !resident {
			return approval.Workflow{}, ErrMembershipLinked
		}
	}
	if input.Kind == unitAdminKind || input.Kind == "unit-admin-recovery" {
		if input.Kind == unitAdminKind {
			var restricted bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_review_restrictions WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND fact_kind='admin')`, owner, zone, input.UnitID, target).Scan(&restricted); err != nil {
				return approval.Workflow{}, err
			}
			if restricted {
				return approval.Workflow{}, ErrWorkIneligible
			}
		}
		var occupant bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship='occupancy' AND active)`, owner, zone, input.UnitID, target).Scan(&occupant); err != nil {
			return approval.Workflow{}, err
		}
		if !occupant {
			return approval.Workflow{}, ErrWorkIneligible
		}
	}
	if unitCorrectionKind(input.Kind) && input.Kind != "unit-admin-recovery" {
		payload.TargetGrantID, err = currentUnitCorrectionGrant(ctx, tx, scope, target, input.Kind)
		if errors.Is(err, sql.ErrNoRows) {
			return approval.Workflow{}, approval.ErrConflict
		}
		if err != nil {
			return approval.Workflow{}, err
		}
	}
	if input.ReferenceID != "" && input.Kind != "unit-admin-recovery" {
		reference, err := approval.LoadWorkflow(ctx, tx, input.ReferenceID)
		if err != nil {
			return approval.Workflow{}, err
		}
		if reference.Scope != scope || reference.TargetID != target {
			return approval.Workflow{}, approval.ErrConflict
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return approval.Workflow{}, err
	}
	pending, lookupErr := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_id=$3 AND scope_kind='unit' AND target_id=$4 AND workflow_key=$5 AND activation='waiting' AND status IN ('pending','approved') ORDER BY created_at,id LIMIT 1 FOR UPDATE`, owner, zone, input.UnitID, target, input.Kind))
	if lookupErr == nil {
		var old unitApprovalPayload
		if json.Unmarshal(pending.Payload, &old) != nil || old != payload || pending.RequestedBy != actor {
			return pending, approval.ErrConflict
		}
		if err = s.approvalRepo.BindAlias(ctx, tx, input.RequestID, pending.ID); err != nil {
			return pending, err
		}
		return pending, tx.Commit()
	}
	if !errors.Is(lookupErr, sql.ErrNoRows) {
		return approval.Workflow{}, lookupErr
	}
	w, err := approval.NewWorkflow(input.RequestID, actor, target, scope, s.approvalRules[input.Kind], body, time.Now())
	if err != nil {
		return w, err
	}
	var candidateIntent *approval.Workflow
	if input.Kind == "unit-admin-recovery" && input.ReferenceID != "" {
		prior, err := approval.LoadWorkflow(ctx, tx, input.ReferenceID)
		if err != nil {
			return w, err
		}
		if prior.Scope != scope || prior.TargetID != target || prior.RequestedBy != target || prior.Kind != unitAdminKind || prior.Activation != approval.ActivationWaiting || (prior.Status != approval.Pending && prior.Status != approval.Approved) {
			return w, approval.ErrConflict
		}
		candidateIntent = &prior
	}
	if input.Kind == unitAdminKind || (input.Kind == "unit-admin-recovery" && candidateIntent == nil) {
		w.AcceptanceRequired = true
	}
	if err = s.approvalRepo.Insert(ctx, tx, w); err != nil {
		return w, err
	}
	// A live same-scope Admin's explicit nomination supplies peer approval,
	// while the grant still waits for the candidate's authenticated acceptance.
	if input.Kind == unitAdminKind {
		before := w.Version
		w, _, err = w.Review(actor, approval.Decision{Status: approval.Approved, Version: before, Reason: "Admin nomination"}, time.Now())
		if err != nil {
			return w, err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return w, err
		}
	}
	if candidateIntent != nil {
		if _, err = s.closeObsoleteWorkflow(ctx, tx, *candidateIntent, "replaced by authorized Unit Admin recovery"); err != nil {
			return w, err
		}
	}
	w, err = s.evaluateUnitWorkflow(ctx, tx, w)
	if err != nil {
		return w, err
	}
	if err = s.reconcileUnitWorkflows(ctx, tx, owner, zone, input.UnitID); err != nil {
		return w, err
	}
	w, err = approval.LoadWorkflow(ctx, tx, w.ID)
	if err != nil {
		return w, err
	}
	return w, tx.Commit()
}

func unitMoveSourceCurrent(ctx context.Context, tx *sql.Tx, w approval.Workflow, payload unitApprovalPayload) (bool, error) {
	var active bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND operator_account_id=$5 AND relationship='occupancy' AND active AND workflow_id=$6)`, w.Scope.AccountID, w.Scope.ParentID, payload.SourceUnitID, w.TargetID, payload.MemberAccount, payload.SourceGrantID).Scan(&active)
	return active, err
}

func (s *PostgresStore) closeObsoleteWorkflow(ctx context.Context, tx *sql.Tx, w approval.Workflow, reason string) (approval.Workflow, error) {
	before := w.Version
	var err error
	switch w.Status {
	case approval.Pending:
		w, _, err = w.ClosePending("system-policy", approval.Superseded, reason, before, time.Now())
	case approval.Approved:
		w, _, err = w.CloseActivation(reason, before)
	default:
		return w, nil
	}
	if err != nil {
		return w, err
	}
	return w, s.approvalRepo.Save(ctx, tx, before, w)
}

func (s *PostgresStore) closeUnitIntent(ctx context.Context, tx *sql.Tx, scope approval.Workflow, reason string, kinds []string) error {
	rows, err := tx.QueryContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_id=$3 AND scope_kind='unit' AND target_id=$4 AND activation='waiting' AND status IN ('pending','approved') AND workflow_key=ANY($5) AND id<>$6 ORDER BY created_at,id FOR UPDATE`, scope.Scope.AccountID, scope.Scope.ParentID, scope.Scope.ID, scope.TargetID, kinds, scope.ID)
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
		if _, err = s.closeObsoleteWorkflow(ctx, tx, w, reason); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) applyUnitMove(ctx context.Context, tx *sql.Tx, w approval.Workflow, payload unitApprovalPayload) error {
	valid, err := unitMoveSourceCurrent(ctx, tx, w, payload)
	if err != nil {
		return err
	}
	if !valid {
		return approval.ErrConflict
	}
	if err = s.applyUnitWorkflow(ctx, tx, w, payload.MemberAccount); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE identity_unit_associations SET active=false,workflow_id=$5,changed_at=now() WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship='occupancy' AND active`, w.Scope.AccountID, w.Scope.ParentID, payload.SourceUnitID, w.TargetID, w.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE identity_unit_admin_assignments SET active=false,workflow_id=$5 WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND active`, w.Scope.AccountID, w.Scope.ParentID, payload.SourceUnitID, w.TargetID, w.ID); err != nil {
		return err
	}
	source := w
	source.Scope.ID = payload.SourceUnitID
	return s.closeUnitIntent(ctx, tx, source, "source occupancy replaced", []string{unitMembershipKind, unitAdminKind, "unit-admin-recovery"})
}

func (s *PostgresStore) applyUnitCorrection(ctx context.Context, tx *sql.Tx, w approval.Workflow, payload unitApprovalPayload) error {
	var fact string
	switch w.Kind {
	case "unit-membership-correction":
		fact = "occupancy"
	case "unit-ownership-correction":
		fact = "ownership"
	case "unit-admin-revocation":
		fact = "admin"
	default:
		return approval.ErrInvalid
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO identity_unit_review_restrictions(owner_account_id,zone_id,unit_id,user_id,fact_kind,workflow_id) VALUES($1,$2,$3,$4,$5,$6)
 ON CONFLICT(owner_account_id,zone_id,unit_id,user_id,fact_kind) DO UPDATE SET workflow_id=EXCLUDED.workflow_id`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, fact, w.ID); err != nil {
		return err
	}
	if fact != "admin" {
		if _, err := tx.ExecContext(ctx, `UPDATE identity_unit_associations SET active=false,workflow_id=$5,changed_at=now() WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship=$6 AND active`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, w.ID, fact); err != nil {
			return err
		}
	}
	if fact == "ownership" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO identity_unit_ownership_holds(owner_account_id,zone_id,unit_id,workflow_id) VALUES($1,$2,$3,$4) ON CONFLICT(owner_account_id,zone_id,unit_id) DO UPDATE SET workflow_id=EXCLUDED.workflow_id`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.ID); err != nil {
			return err
		}
		return s.closeUnitIntent(ctx, tx, w, "ownership corrected", []string{unitOwnershipKind})
	}
	if _, err := tx.ExecContext(ctx, `UPDATE identity_unit_admin_assignments SET active=false,workflow_id=$5 WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND active`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, w.ID); err != nil {
		return err
	}
	kinds := []string{unitAdminKind, "unit-admin-recovery"}
	if fact == "occupancy" {
		kinds = append(kinds, unitMembershipKind, "unit-membership-amendment")
	}
	return s.closeUnitIntent(ctx, tx, w, payload.Reason, kinds)
}

func currentUnitCorrectionGrant(ctx context.Context, tx *sql.Tx, scope approval.Scope, user, kind string) (string, error) {
	var id string
	if kind == "unit-admin-revocation" || kind == "unit-admin-resignation" {
		err := tx.QueryRowContext(ctx, `SELECT workflow_id FROM identity_unit_admin_assignments WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND active`, scope.AccountID, scope.ParentID, scope.ID, user).Scan(&id)
		return id, err
	}
	relationship := "occupancy"
	if kind == "unit-ownership-correction" || kind == "unit-ownership-withdrawal" {
		relationship = "ownership"
	}
	err := tx.QueryRowContext(ctx, `SELECT workflow_id FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship=$5 AND active`, scope.AccountID, scope.ParentID, scope.ID, user, relationship).Scan(&id)
	return id, err
}
