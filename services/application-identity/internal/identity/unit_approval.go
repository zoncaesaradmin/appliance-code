package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"appliance-code/sdk/golang/approval"
)

const UnitApprovalSchema = `
CREATE TABLE IF NOT EXISTS identity_unit_associations (
    owner_account_id text NOT NULL,
    operator_account_id text NOT NULL,
    zone_id text NOT NULL,
    unit_id text NOT NULL,
    user_id text NOT NULL,
    relationship text NOT NULL CHECK (relationship IN ('occupancy','ownership')),
    active boolean NOT NULL,
    workflow_id text NOT NULL REFERENCES approval_workflows(id),
    changed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_account_id,zone_id,unit_id,user_id,relationship),
    FOREIGN KEY (operator_account_id,zone_id,user_id) REFERENCES identity_zone_memberships(operator_account_id,zone_id,user_id)
);
CREATE TABLE IF NOT EXISTS identity_unit_admin_assignments (
    owner_account_id text NOT NULL,
    zone_id text NOT NULL,
    unit_id text NOT NULL,
    user_id text NOT NULL REFERENCES identity_users(id),
    active boolean NOT NULL,
    workflow_id text NOT NULL REFERENCES approval_workflows(id),
    PRIMARY KEY (owner_account_id,zone_id,unit_id,user_id)
);
CREATE INDEX IF NOT EXISTS identity_unit_associations_member_idx ON identity_unit_associations(operator_account_id,zone_id,user_id,active);
CREATE TABLE IF NOT EXISTS identity_unit_review_restrictions (
    owner_account_id text NOT NULL,
    zone_id text NOT NULL,
    unit_id text NOT NULL,
    user_id text NOT NULL REFERENCES identity_users(id),
    fact_kind text NOT NULL CHECK (fact_kind IN ('occupancy','ownership','admin')),
    workflow_id text NOT NULL REFERENCES approval_workflows(id),
    PRIMARY KEY(owner_account_id,zone_id,unit_id,user_id,fact_kind)
);
CREATE TABLE IF NOT EXISTS identity_unit_ownership_holds (
    owner_account_id text NOT NULL,
    zone_id text NOT NULL,
    unit_id text NOT NULL,
    workflow_id text NOT NULL REFERENCES approval_workflows(id),
    PRIMARY KEY(owner_account_id,zone_id,unit_id)
);
`

var ErrUnitApprovalPending = errors.New("unit association awaits approval")

type unitApprovalPayload struct {
	MemberAccount string `json:"member_account"`
	SourceUnitID  string `json:"source_unit_id,omitempty"`
	SourceGrantID string `json:"source_grant_id,omitempty"`
	TargetGrantID string `json:"target_grant_id,omitempty"`
	ReferenceID   string `json:"reference_id,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

// UnitWorkflowInput uses only canonical published unit IDs and workflow names.
type UnitWorkflowInput struct {
	RequestID string
	UnitID    string
	Kind      string
}

func (s *PostgresStore) submitUnitWorkflow(ctx context.Context, tx *sql.Tx, a unitDirectoryActor, input UnitWorkflowInput, allowPendingMember bool) (approval.Workflow, error) {
	switch input.Kind {
	case unitMembershipKind, unitOwnershipKind, unitAdminKind, "unit-membership-withdrawal", "unit-ownership-withdrawal", "unit-admin-resignation":
	default:
		return approval.Workflow{}, approval.ErrInvalid
	}
	if len(input.RequestID) > 128 || input.UnitID == "" || len(input.UnitID) > 64 {
		return approval.Workflow{}, approval.ErrInvalid
	}
	var eligible bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id
 WHERE m.user_id=$1 AND m.operator_account_id=$2 AND m.zone_id=$3 AND m.status='active' AND u.onboarding_state<>'suspended')`, a.user, a.account, a.zone).Scan(&eligible); err != nil {
		return approval.Workflow{}, err
	}
	if !eligible && allowPendingMember {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND target_id=$3 AND workflow_key='zone-membership' AND status='pending' AND body->'payload'->>'member_account'=$4)`, a.owner, a.zone, a.user, a.account).Scan(&eligible); err != nil {
			return approval.Workflow{}, err
		}
	}
	if !eligible {
		return approval.Workflow{}, errZonityMembershipNeeded
	}
	if input.Kind == unitMembershipKind || input.Kind == unitAdminKind {
		var nonResident bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships WHERE user_id=$1 AND operator_account_id=$2 AND zone_id=$3 AND status='active' AND membership_type='non_resident')`, a.user, a.account, a.zone).Scan(&nonResident); err != nil {
			return approval.Workflow{}, err
		}
		if nonResident {
			return approval.Workflow{}, ErrMembershipLinked
		}
	}
	directory, err := readUnitDirectory(ctx, tx, a)
	if err != nil {
		return approval.Workflow{}, err
	}
	if _, err := directory.findActiveMemberUnit(input.UnitID); err != nil {
		return approval.Workflow{}, err
	}
	scope := approval.Scope{AccountID: a.owner, Kind: "unit", ID: input.UnitID, ParentID: a.zone}
	if input.RequestID != "" {
		w, err := approval.ResolveWorkflow(ctx, tx, input.RequestID)
		if err == nil {
			var payload unitApprovalPayload
			if json.Unmarshal(w.Payload, &payload) != nil || w.Scope != scope || !unitIntentMatches(input.Kind, w.Kind) || w.TargetID != a.user || payload.MemberAccount != a.account {
				return approval.Workflow{}, approval.ErrConflict
			}
			return w, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return approval.Workflow{}, err
		}
	} else {
		input.RequestID = rand.Text()
	}
	payload := unitApprovalPayload{MemberAccount: a.account}
	switch input.Kind {
	case "unit-membership-withdrawal", "unit-ownership-withdrawal", "unit-admin-resignation":
		payload.TargetGrantID, err = currentUnitCorrectionGrant(ctx, tx, scope, a.user, input.Kind)
		if errors.Is(err, sql.ErrNoRows) {
			return approval.Workflow{}, approval.ErrConflict
		}
		if err != nil {
			return approval.Workflow{}, err
		}
	}
	pending, lookupErr := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_id=$3 AND scope_kind='unit' AND target_id=$4 AND workflow_key=$5 AND status IN ('pending','approved') AND body->>'activation'='waiting' ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, a.owner, a.zone, input.UnitID, a.user, input.Kind))
	if lookupErr == nil {
		var prior unitApprovalPayload
		if json.Unmarshal(pending.Payload, &prior) != nil || prior.MemberAccount != a.account {
			return pending, approval.ErrConflict
		}
		if payload.TargetGrantID == "" || prior.TargetGrantID == payload.TargetGrantID {
			return pending, s.approvalRepo.BindAlias(ctx, tx, input.RequestID, pending.ID)
		}
		if _, err = s.closeObsoleteWorkflow(ctx, tx, pending, "target grant changed"); err != nil {
			return pending, err
		}
	}
	if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		return approval.Workflow{}, lookupErr
	}
	// A repeated request for a currently effective grant returns its existing
	// workflow. In particular an existing owner is not a new ownership claimant.
	var existingID string
	switch input.Kind {
	case unitMembershipKind, unitOwnershipKind:
		relationship := "occupancy"
		if input.Kind == unitOwnershipKind {
			relationship = "ownership"
		}
		err = tx.QueryRowContext(ctx, `SELECT workflow_id FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship=$5 AND active`, a.owner, a.zone, input.UnitID, a.user, relationship).Scan(&existingID)
	case unitAdminKind:
		err = tx.QueryRowContext(ctx, `SELECT workflow_id FROM identity_unit_admin_assignments WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND active`, a.owner, a.zone, input.UnitID, a.user).Scan(&existingID)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return approval.Workflow{}, err
	}
	if existingID != "" {
		w, err := approval.LoadWorkflow(ctx, tx, existingID)
		if err != nil {
			return w, err
		}
		var payload unitApprovalPayload
		if json.Unmarshal(w.Payload, &payload) != nil || payload.MemberAccount != a.account {
			return w, approval.ErrConflict
		}
		return w, s.approvalRepo.BindAlias(ctx, tx, input.RequestID, w.ID)
	}
	if input.Kind == unitAdminKind {
		var occupant bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship='occupancy' AND active)
 OR EXISTS(SELECT 1 FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_id=$3 AND target_id=$4 AND scope_kind='unit' AND workflow_key='unit-membership' AND activation='waiting' AND status IN ('pending','approved'))`, a.owner, a.zone, input.UnitID, a.user).Scan(&occupant)
		if err != nil {
			return approval.Workflow{}, err
		}
		if !occupant {
			return approval.Workflow{}, ErrWorkIneligible
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return approval.Workflow{}, err
	}
	w, err := approval.NewWorkflow(input.RequestID, a.user, a.user, scope, s.approvalRules[input.Kind], body, time.Now())
	if err != nil {
		return w, err
	}
	if err = s.approvalRepo.Insert(ctx, tx, w); err != nil {
		return w, err
	}
	return s.evaluateUnitWorkflow(ctx, tx, w)
}

func unitFacts(ctx context.Context, tx *sql.Tx, w approval.Workflow, memberAccount string) (approval.Facts, error) {
	var facts approval.Facts
	var member, resident, occupant bool
	err := tx.QueryRowContext(ctx, `
 SELECT
  EXISTS(SELECT 1 FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id WHERE m.operator_account_id=$5 AND m.zone_id=$2 AND m.user_id=$4 AND m.status='active' AND u.onboarding_state<>'suspended'),
  EXISTS(SELECT 1 FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id WHERE m.operator_account_id=$5 AND m.zone_id=$2 AND m.user_id=$4 AND m.status='active' AND m.membership_type='resident' AND u.onboarding_state<>'suspended'),
  EXISTS(SELECT 1 FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND operator_account_id=$5 AND relationship='occupancy' AND active),
  (SELECT count(*) FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND relationship='ownership' AND active),
  (SELECT count(*) FROM identity_unit_admin_assignments a JOIN identity_unit_associations o ON o.owner_account_id=a.owner_account_id AND o.zone_id=a.zone_id AND o.unit_id=a.unit_id AND o.user_id=a.user_id AND o.relationship='occupancy' AND o.active
   JOIN identity_zone_memberships m ON m.operator_account_id=o.operator_account_id AND m.zone_id=o.zone_id AND m.user_id=o.user_id AND m.status='active' AND m.membership_type='resident'
   JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
   WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.unit_id=$3 AND a.active)`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, memberAccount).
		Scan(&member, &resident, &occupant, &facts.ActiveOwners, &facts.ActiveAdmins)
	if err != nil {
		return facts, err
	}
	if facts.ActiveOwners == 0 {
		facts.ActiveAdmins = 0
	}
	facts.PrerequisitesMet = member
	switch w.Kind {
	case unitMembershipKind, "unit-membership-amendment":
		facts.PrerequisitesMet = resident
	case unitAdminKind, "unit-admin-recovery":
		facts.PrerequisitesMet = resident && occupant && facts.ActiveOwners > 0
	case "unit-membership-correction", "unit-ownership-correction", "unit-admin-revocation":
		// An authorized correction may remove a suspended or ineligible grant.
		facts.PrerequisitesMet = true
	}
	if w.AcceptanceRequired && w.AcceptedAt == nil {
		facts.PrerequisitesMet = false
	}
	facts.RequiresReview = w.ReviewRequired
	var restrictionKind string
	switch w.Kind {
	case unitMembershipKind, "unit-membership-amendment":
		restrictionKind = "occupancy"
	case unitAdminKind:
		restrictionKind = "admin"
	case unitOwnershipKind:
		restrictionKind = "ownership"
	}
	if restrictionKind != "" && w.Status == approval.Pending {
		var restricted bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_review_restrictions WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND fact_kind=$5)`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, restrictionKind).Scan(&restricted); err != nil {
			return facts, err
		}
		facts.RequiresReview = facts.RequiresReview || restricted
	}
	if w.Kind == unitOwnershipKind && w.Status == approval.Pending {
		var unresolved bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_id=$3 AND scope_kind='unit' AND workflow_key='unit-ownership-claim' AND status='pending' AND id<>$4 AND body->>'review_required'='true')
 OR EXISTS(SELECT 1 FROM identity_unit_ownership_holds WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3)
 OR EXISTS(SELECT 1 FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_id=$3 AND scope_kind='unit' AND workflow_key='unit-association-concern' AND status='pending' AND body->'payload'->>'ownership_dispute'='true')`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.ID).Scan(&unresolved); err != nil {
			return facts, err
		}
		facts.RequiresReview = facts.RequiresReview || unresolved || facts.ActiveOwners > 0
	}
	return facts, nil
}

func (s *PostgresStore) evaluateUnitWorkflow(ctx context.Context, tx *sql.Tx, w approval.Workflow) (approval.Workflow, error) {
	if w.Activation != approval.ActivationWaiting {
		return w, nil
	}
	if w.Kind == "unit-association-concern" {
		if w.Status == approval.Approved {
			return s.completeConcern(ctx, tx, w)
		}
		return w, nil
	}
	var payload unitApprovalPayload
	if err := json.Unmarshal(w.Payload, &payload); err != nil {
		return w, err
	}
	if w.Kind == "unit-membership-amendment" {
		valid, err := unitMoveSourceCurrent(ctx, tx, w, payload)
		if err != nil {
			return w, err
		}
		if !valid {
			return s.closeObsoleteWorkflow(ctx, tx, w, "source occupancy changed")
		}
	}
	if err := lockApprovalUsers(ctx, tx, w.TargetID); err != nil {
		return w, err
	}
	if payload.TargetGrantID != "" {
		current, err := currentUnitCorrectionGrant(ctx, tx, w.Scope, w.TargetID, w.Kind)
		if errors.Is(err, sql.ErrNoRows) || err == nil && current != payload.TargetGrantID {
			return s.closeObsoleteWorkflow(ctx, tx, w, "target grant changed")
		}
		if err != nil {
			return w, err
		}
	}
	facts, err := unitFacts(ctx, tx, w, payload.MemberAccount)
	if err != nil {
		return w, err
	}
	if w.Status == approval.Pending {
		if facts.RequiresReview && !w.ReviewRequired {
			before := w.Version
			w, _, err = w.RequireReview()
			if err != nil {
				return w, err
			}
			if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
				return w, err
			}
			facts.RequiresReview = true
		}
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
	if w.Status != approval.Approved || !facts.PrerequisitesMet {
		return w, nil
	}
	if w.Kind == "unit-membership-correction" || w.Kind == "unit-ownership-correction" || w.Kind == "unit-admin-revocation" {
		err = s.applyUnitCorrection(ctx, tx, w, payload)
	} else if w.Kind == "unit-membership-amendment" {
		err = s.applyUnitMove(ctx, tx, w, payload)
	} else {
		err = s.applyUnitWorkflow(ctx, tx, w, payload.MemberAccount)
	}
	if err != nil {
		return w, err
	}
	before := w.Version
	w, _, err = w.Activate(before)
	if err != nil {
		return w, err
	}
	return w, s.approvalRepo.Save(ctx, tx, before, w)
}

func (s *PostgresStore) applyUnitWorkflow(ctx context.Context, tx *sql.Tx, w approval.Workflow, memberAccount string) error {
	var relationship string
	switch w.Kind {
	case unitMembershipKind, "unit-membership-amendment":
		relationship = "occupancy"
	case unitOwnershipKind:
		relationship = "ownership"
	case unitAdminKind, "unit-admin-recovery":
		if _, err := tx.ExecContext(ctx, `DELETE FROM identity_unit_review_restrictions WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND fact_kind='admin'`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO identity_unit_admin_assignments(owner_account_id,zone_id,unit_id,user_id,active,workflow_id) VALUES($1,$2,$3,$4,true,$5)
 ON CONFLICT(owner_account_id,zone_id,unit_id,user_id) DO UPDATE SET active=true,workflow_id=EXCLUDED.workflow_id`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, w.ID)
		return err
	case "unit-membership-withdrawal", "unit-ownership-withdrawal":
		relationship = "occupancy"
		if w.Kind == "unit-ownership-withdrawal" {
			relationship = "ownership"
		}
		if _, err := tx.ExecContext(ctx, `UPDATE identity_unit_associations SET active=false,workflow_id=$5,changed_at=now() WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship=$6`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, w.ID, relationship); err != nil {
			return err
		}
		if relationship == "occupancy" {
			if _, err := tx.ExecContext(ctx, `UPDATE identity_unit_admin_assignments SET active=false,workflow_id=$5 WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, w.ID); err != nil {
				return err
			}
			return s.closeUnitIntent(ctx, tx, w, "occupancy withdrawn", []string{unitMembershipKind, "unit-membership-amendment", unitAdminKind, "unit-admin-recovery"})
		}
		return s.closeUnitIntent(ctx, tx, w, "ownership withdrawn", []string{unitOwnershipKind})
	case "unit-admin-resignation":
		_, err := tx.ExecContext(ctx, `UPDATE identity_unit_admin_assignments SET active=false,workflow_id=$5 WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, w.ID)
		if err != nil {
			return err
		}
		return s.closeUnitIntent(ctx, tx, w, "Admin resigned", []string{unitAdminKind, "unit-admin-recovery"})
	default:
		return approval.ErrInvalid
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM identity_unit_review_restrictions WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND fact_kind=$5`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, relationship); err != nil {
		return err
	}
	if relationship == "ownership" && w.ReviewedBy != "system-policy" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM identity_unit_ownership_holds WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO identity_unit_associations(owner_account_id,operator_account_id,zone_id,unit_id,user_id,relationship,active,workflow_id)
	 VALUES($1,$2,$3,$4,$5,$6,true,$7) ON CONFLICT(owner_account_id,zone_id,unit_id,user_id,relationship) DO UPDATE SET operator_account_id=EXCLUDED.operator_account_id,active=true,workflow_id=EXCLUDED.workflow_id,changed_at=now()`,
		w.Scope.AccountID, memberAccount, w.Scope.ParentID, w.Scope.ID, w.TargetID, relationship, w.ID)
	return err
}

// RequestUnitWorkflow submits a scoped request for an authenticated member. The
// caller resolves the zone owner through GeoData before entering this method.
func (s *PostgresStore) RequestUnitWorkflow(ctx context.Context, account, owner, zone, user string, input UnitWorkflowInput) (approval.Workflow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return approval.Workflow{}, err
	}
	defer tx.Rollback()
	a := unitDirectoryActor{account: account, owner: owner, zone: zone, user: user}
	if err = lockUnitDirectory(ctx, tx, a); err != nil {
		return approval.Workflow{}, err
	}
	w, err := s.submitUnitWorkflow(ctx, tx, a, input, false)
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

func (s *PostgresStore) reconcileUnitWorkflows(ctx context.Context, tx *sql.Tx, owner, zone, unit string) error {
	rows, err := tx.QueryContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_kind='unit' AND parent_id=$2 AND scope_id=$3 AND activation='waiting' AND status IN ('pending','approved') ORDER BY created_at,id`, owner, zone, unit)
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
	d, err := readUnitDirectory(ctx, tx, unitDirectoryActor{owner: owner, zone: zone})
	if err != nil {
		return err
	}
	if _, err = d.findActiveMemberUnit(unit); err != nil {
		// Retired units must never activate a pending request.
		if errors.Is(err, errUnitUnavailable) {
			return nil
		}
		return err
	}
	for _, w := range pending {
		ready, lockErr := tryZoneUserLock(ctx, tx, w.TargetID)
		if lockErr != nil {
			return lockErr
		}
		if !ready {
			continue
		}
		w, err = approval.LoadWorkflow(ctx, tx, w.ID)
		if err != nil {
			return err
		}
		if w.Activation != approval.ActivationWaiting {
			continue
		}
		if _, err = s.evaluateUnitWorkflow(ctx, tx, w); err != nil {
			return err
		}
	}
	return nil
}

// ProcessApprovalEvent is the idempotent DBOS callback. Its effects and
// processing marker commit in the same domain transaction.
func (s *PostgresStore) ProcessApprovalEvent(ctx context.Context, eventID string) error {
	// A durable event must retain its retry obligation if reconciliations
	// cannot acquire a candidate lock. Synchronous callers may defer this
	// work to their newly committed events instead.
	ctx = context.WithValue(ctx, approvalReconciliationKey{}, true)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = approval.ProcessEvent(ctx, tx, eventID, func(w approval.Workflow) error {
		if w.Scope.Kind == "zonity" {
			moves, err := lockZoneEventMoves(ctx, tx, w.Scope.AccountID, w.Scope.ID)
			if err != nil {
				return err
			}
			if err := s.deliverApprovalNotifications(ctx, tx, eventID, w); err != nil {
				return err
			}
			if err := s.reconcileZoneMemberships(ctx, tx, w.Scope.AccountID, w.Scope.ID); err != nil {
				return err
			}
			if err := s.reconcileZoneAdmins(ctx, tx, w.Scope.AccountID, w.Scope.ID); err != nil {
				return err
			}
			if err := s.reconcileEventMoves(ctx, tx, moves); err != nil {
				return err
			}
			return s.reconcileZoneUnits(ctx, tx, w.Scope.AccountID, w.Scope.ID)
		}
		if w.Scope.Kind != "unit" {
			return nil
		}
		a := unitDirectoryActor{zone: w.Scope.ParentID, owner: w.Scope.AccountID}
		if err := lockUnitDirectory(ctx, tx, a); err != nil {
			return fmt.Errorf("lock approval scope: %w", err)
		}
		if err := s.deliverApprovalNotifications(ctx, tx, eventID, w); err != nil {
			return err
		}
		if err := s.reconcileUnitWorkflows(ctx, tx, a.owner, a.zone, w.Scope.ID); err != nil {
			return err
		}
		if w.Kind == "unit-membership-amendment" {
			var p unitApprovalPayload
			if err := json.Unmarshal(w.Payload, &p); err != nil {
				return err
			}
			if p.SourceUnitID != "" {
				return s.reconcileUnitWorkflows(ctx, tx, a.owner, a.zone, p.SourceUnitID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ReviewUnitWorkflow checks the live reviewer authority under the same scope
// lock as admission and activation. A reviewed request never bypasses domain
// eligibility or the approved-owner prerequisite.
func (s *PostgresStore) ReviewUnitWorkflow(ctx context.Context, owner, zone, reviewer, id string, decision approval.Decision) (approval.Workflow, error) {
	return s.reviewUnitWorkflow(ctx, "", owner, zone, reviewer, id, decision, true, false)
}

func (s *PostgresStore) ReviewCustomerUnitWorkflow(ctx context.Context, account, owner, zone, reviewer, id string, decision approval.Decision) (approval.Workflow, error) {
	return s.reviewUnitWorkflow(ctx, account, owner, zone, reviewer, id, decision, false, false)
}

func (s *PostgresStore) ReviewParentUnitWorkflow(ctx context.Context, owner, zone, reviewer, id string, decision approval.Decision) (approval.Workflow, error) {
	return s.reviewUnitWorkflow(ctx, owner, owner, zone, reviewer, id, decision, true, true)
}

func (s *PostgresStore) reviewUnitWorkflow(ctx context.Context, account, owner, zone, reviewer, id string, decision approval.Decision, allowParent, requireParent bool) (approval.Workflow, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return approval.Workflow{}, err
	}
	defer tx.Rollback()
	a := unitDirectoryActor{owner: owner, zone: zone}
	if err = lockUnitDirectory(ctx, tx, a); err != nil {
		return approval.Workflow{}, err
	}
	w, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE id=$1 AND account_id=$2 AND scope_kind='unit' AND parent_id=$3 FOR UPDATE`, id, owner, zone))
	if err != nil {
		return w, err
	}
	if w.Scope.AccountID != owner || w.Scope.ParentID != zone || w.Scope.Kind != "unit" || w.TargetID == reviewer || (w.RequestedBy == reviewer && !unitCorrectionKind(w.Kind)) {
		return w, ErrWorkIneligible
	}
	if err = lockApprovalUsers(ctx, tx, reviewer, w.TargetID); err != nil {
		return w, err
	}
	directory, err := readUnitDirectory(ctx, tx, a)
	if err != nil {
		return w, err
	}
	if _, err = directory.findActiveMemberUnit(w.Scope.ID); err != nil {
		return w, err
	}
	parentErr := checkActiveOfficeAdmin(ctx, tx, owner, zone, reviewer)
	if parentErr != nil && !errors.Is(parentErr, ErrWorkIneligible) && !errors.Is(parentErr, errZonityMembershipNeeded) {
		return w, parentErr
	}
	parentAdmin := allowParent && parentErr == nil
	if requireParent && !parentAdmin {
		return w, ErrWorkIneligible
	}
	if w.Kind == unitOwnershipKind || w.Kind == "unit-ownership-withdrawal" || w.Kind == "unit-ownership-correction" || w.Kind == "unit-admin-recovery" || w.Kind == "unit-association-concern" {
		if !parentAdmin {
			return w, ErrWorkIneligible
		}
	} else {
		unitAdmin, err := effectiveUnitAdmin(ctx, tx, owner, zone, w.Scope.ID, reviewer)
		if err != nil {
			return w, err
		}
		if unitAdmin && !allowParent {
			unitAdmin, err = transitionUnitRelationship(ctx, tx, w.Scope, account, reviewer, "occupancy")
			if err != nil {
				return w, err
			}
		}
		if !unitAdmin && !parentAdmin {
			return w, ErrWorkIneligible
		}
		if w.Kind == unitAdminKind {
			var restricted bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_review_restrictions WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND fact_kind='admin')`, owner, zone, w.Scope.ID, w.TargetID).Scan(&restricted); err != nil {
				return w, err
			}
			if restricted {
				return w, ErrWorkIneligible
			}
		}
		if w.Kind == unitAdminKind && !unitAdmin {
			var payload unitApprovalPayload
			if err := json.Unmarshal(w.Payload, &payload); err != nil {
				return w, err
			}
			facts, err := unitFacts(ctx, tx, w, payload.MemberAccount)
			if err != nil {
				return w, err
			}
			if facts.ActiveAdmins > 0 {
				return w, ErrWorkIneligible
			}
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
		w, err = s.evaluateUnitWorkflow(ctx, tx, w)
		if err != nil {
			return w, err
		}
		if w.Status == approval.Rejected {
			if w.Kind == "unit-association-concern" {
				w, err = s.completeConcern(ctx, tx, w)
			} else if w.Kind == unitMembershipKind || w.Kind == "unit-membership-amendment" {
				err = s.closeDependentUnitAdminIntent(ctx, tx, w, reviewer, "occupancy request rejected")
			}
			if err != nil {
				return w, err
			}
		}
		if err = s.reconcileUnitWorkflows(ctx, tx, owner, zone, w.Scope.ID); err != nil {
			return w, err
		}
	}
	return w, tx.Commit()
}

// closeUnitRequests records the end of requests whose scope or prerequisite
// has been permanently removed, while preserving decisions already made.
func (s *PostgresStore) closeUnitRequests(ctx context.Context, tx *sql.Tx, owner, zone, user, actor, reason string, activeUnits []string) error {
	rows, err := tx.QueryContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_kind='unit' AND activation='waiting' AND status IN ('pending','approved')
 AND (($3<>'' AND target_id=$3) OR ($3='' AND NOT(scope_id=ANY($4)))) ORDER BY created_at,id`, owner, zone, user, activeUnits)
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
		before := w.Version
		if w.Status == approval.Pending {
			w, _, err = w.ClosePending(actor, approval.Superseded, reason, before, time.Now())
		} else {
			w, _, err = w.CloseActivation(reason, before)
		}
		if err != nil {
			return err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return err
		}
	}
	return nil
}

func unitIntentMatches(requested, existing string) bool {
	return requested == existing || requested == unitMembershipKind && existing == "unit-membership-amendment" || requested == unitAdminKind && existing == "unit-admin-recovery"
}
