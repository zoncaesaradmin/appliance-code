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

const (
	unitConcernKind = "unit-association-concern"
	zoneConcernKind = "zone-association-concern"
)

type concernPayload struct {
	MemberAccount    string `json:"member_account"`
	ReferenceID      string `json:"reference_id"`
	Reason           string `json:"reason"`
	OwnershipDispute bool   `json:"ownership_dispute,omitempty"`
}

// TransitionApprovalWorkflow applies explicit lifecycle commands. An exact
// scope and live actor are checked before any versioned edit of a workflow.
func (s *PostgresStore) TransitionApprovalWorkflow(ctx context.Context, account, owner, zone, actor string, input WorkflowCommand, parent bool) (approval.Workflow, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	if input.ReferenceID == "" || len(input.ReferenceID) > 128 || input.Version <= 0 || len(input.RequestID) > 128 || len(input.Reason) > 2000 || input.TargetID != "" || input.SourceZoneID != "" || input.SourceUnitID != "" || input.MembershipType != "" || input.Latitude != nil || input.Longitude != nil {
		return approval.Workflow{}, approval.ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return approval.Workflow{}, err
	}
	defer tx.Rollback()
	// Scope and payload are immutable, so read the source zone of a possible
	// membership move before locking both zones in their canonical order.
	const scopeQuery = `SELECT body FROM approval_workflows WHERE id=$1 AND account_id=$2
 AND ((scope_kind='zonity' AND scope_id=$3) OR (scope_kind='unit' AND parent_id=$3))`
	initial, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, scopeQuery, input.ReferenceID, owner, zone))
	if err != nil {
		return initial, err
	}
	if initial.Kind == "unit-directory-correction" {
		return initial, approval.ErrInvalid
	}
	var move struct {
		SourceZone string `json:"source_zone"`
	}
	if initial.Scope.Kind == "zonity" {
		if err = json.Unmarshal(initial.Payload, &move); err != nil {
			return initial, err
		}
	}
	if _, err = lockZoneMove(ctx, tx, owner, zone, move.SourceZone); err != nil {
		return initial, err
	}
	// An arbitrary request ID cannot lock a workflow in a different Zonity.
	w, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, scopeQuery+` FOR UPDATE`, input.ReferenceID, owner, zone))
	if err != nil {
		return w, err
	}
	if input.UnitID != "" && (w.Scope.Kind != "unit" || w.Scope.ID != input.UnitID) {
		return w, ErrWorkIneligible
	}
	if err = lockTransitionUsers(ctx, tx, account, actor, w.TargetID); err != nil {
		return w, err
	}
	if parent {
		if account != owner {
			return w, ErrWorkIneligible
		}
		if err = checkActiveOfficeAdmin(ctx, tx, owner, zone, actor); err != nil {
			return w, err
		}
	}
	var payload struct {
		MemberAccount string `json:"member_account"`
	}
	if err = json.Unmarshal(w.Payload, &payload); err != nil {
		return w, err
	}
	if payload.MemberAccount == "" {
		return w, approval.ErrInvalid
	}
	personal := actor == w.TargetID && account == payload.MemberAccount
	requester := actor == w.RequestedBy && actor != w.TargetID
	// A declined or revoked invitation must remain closed even if the target
	// returns after a reviewer has acted on the stale screen.
	switch input.Kind {
	case "withdraw-request", "supersede-request":
		// A candidate may decline their appointment. Affected users cannot
		// cancel an authorized administrative correction against their grant.
		cancellable := personal && personalWorkflowCancellation(w)
		if !cancellable && !requester {
			return w, ErrWorkIneligible
		}
		if !cancellable && !parent {
			if w.Scope.Kind != "unit" {
				return w, ErrWorkIneligible
			}
			eligible, err := effectiveUnitAdmin(ctx, tx, owner, zone, w.Scope.ID, actor)
			if err != nil {
				return w, err
			}
			if !eligible {
				return w, ErrWorkIneligible
			}
			associated, err := transitionUnitRelationship(ctx, tx, w.Scope, account, actor, "occupancy")
			if err != nil {
				return w, err
			}
			if !associated {
				return w, ErrWorkIneligible
			}
		}
		w, err = s.endWorkflowIntent(ctx, tx, w, actor, input)
	case "accept-invitation":
		if !personal || parent || !w.AcceptanceRequired {
			return w, ErrWorkIneligible
		}
		w, err = s.acceptWorkflowInvitation(ctx, tx, w, actor, input.Version)
	case "endorse-ownership", "contest-ownership":
		if w.Scope.Kind != "unit" || w.Kind != unitOwnershipKind || actor == w.TargetID {
			return w, ErrWorkIneligible
		}
		if !parent || input.Kind == "endorse-ownership" {
			var activeOwner bool
			activeOwner, err = transitionUnitRelationship(ctx, tx, w.Scope, account, actor, "ownership")
			if err != nil {
				return w, err
			}
			if !activeOwner {
				return w, ErrWorkIneligible
			}
		}
		if w.Status == approval.Pending {
			w, err = s.recordOwnershipEvidence(ctx, tx, w, actor, input)
		} else if parent && input.Kind == "contest-ownership" && w.Activation == approval.ActivationEffective {
			w, err = s.openWorkflowConcern(ctx, tx, w, account, actor, input, true)
		} else {
			err = approval.ErrConflict
		}
	case "report-concern":
		if !parent {
			var associated bool
			if w.Scope.Kind == "unit" {
				associated, err = transitionUnitRelationship(ctx, tx, w.Scope, account, actor, "")
			} else {
				associated, err = transitionZoneRelationship(ctx, tx, account, zone, actor)
			}
			if err != nil {
				return w, err
			}
			if !associated {
				return w, ErrWorkIneligible
			}
		}
		w, err = s.openWorkflowConcern(ctx, tx, w, account, actor, input, false)
	case "reevaluate-policy":
		if !parent || actor == w.TargetID || actor == w.RequestedBy {
			return w, ErrWorkIneligible
		}
		w, err = s.reevaluateWorkflowPolicy(ctx, tx, w, actor, input)
	default:
		return w, approval.ErrInvalid
	}
	if err != nil {
		return w, err
	}
	return w, tx.Commit()
}

func personalWorkflowCancellation(w approval.Workflow) bool {
	return w.Kind != "unit-directory-correction" && (w.RequestedBy == w.TargetID || w.AcceptanceRequired || w.Kind == "unit-admin-recovery" || w.Kind == "zone-admin-recovery")
}

func lockTransitionUsers(ctx context.Context, tx *sql.Tx, account, actor, target string) error {
	// Lock in stable order, including the affected person, so suspension and
	// identity eligibility cannot change between validation and activation.
	if err := lockApprovalUsers(ctx, tx, actor, target); err != nil {
		return err
	}
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_users u, identity_operator_accounts a WHERE u.id=$1 AND u.onboarding_state<>'suspended' AND a.id=$2 AND a.status='active')`, actor, account).Scan(&active); err != nil {
		return err
	}
	if !active {
		return ErrWorkIneligible
	}
	return nil
}

func transitionUnitRelationship(ctx context.Context, tx *sql.Tx, scope approval.Scope, account, actor, relationship string) (bool, error) {
	var active bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_associations a
 JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zone_id AND m.user_id=a.user_id AND m.status='active'
 JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
 WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.unit_id=$3 AND a.operator_account_id=$4 AND a.user_id=$5 AND a.active
 AND ($6='' OR a.relationship=$6) AND (a.relationship='ownership' OR m.membership_type='resident'))`, scope.AccountID, scope.ParentID, scope.ID, account, actor, relationship).Scan(&active)
	return active, err
}

func transitionZoneRelationship(ctx context.Context, tx *sql.Tx, account, zone, actor string) (bool, error) {
	var active bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id AND u.onboarding_state<>'suspended'
 WHERE m.operator_account_id=$1 AND m.zone_id=$2 AND m.user_id=$3 AND m.status='active')`, account, zone, actor).Scan(&active)
	return active, err
}

func (s *PostgresStore) endWorkflowIntent(ctx context.Context, tx *sql.Tx, w approval.Workflow, actor string, input WorkflowCommand) (approval.Workflow, error) {
	if input.Reason == "" {
		return w, approval.ErrInvalid
	}
	status := approval.Withdrawn
	if input.Kind == "supersede-request" {
		status = approval.Superseded
	}
	before := w.Version
	var changed bool
	var err error
	if w.Status == approval.Approved {
		if w.Activation == approval.ActivationClosed && w.ActivationReason == input.Reason && input.Version == w.Version-1 {
			return w, nil
		}
		w, changed, err = w.CloseActivation(input.Reason, input.Version)
	} else {
		w, changed, err = w.ClosePending(actor, status, input.Reason, input.Version, time.Now())
	}
	if err != nil || !changed {
		return w, err
	}
	if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
		return w, err
	}
	switch w.Kind {
	case zoneMembershipKind:
		err = s.closeDependentZoneIntent(ctx, tx, w, actor, "Zonity membership request closed")
	case unitMembershipKind, "unit-membership-amendment":
		err = s.closeDependentUnitAdminIntent(ctx, tx, w, actor, "unit occupancy request closed")
	case unitConcernKind:
		err = releaseConcernHold(ctx, tx, w)
	}
	return w, err
}

func (s *PostgresStore) acceptWorkflowInvitation(ctx context.Context, tx *sql.Tx, w approval.Workflow, actor string, version int64) (approval.Workflow, error) {
	if w.Scope.Kind == "unit" {
		directory, err := readUnitDirectory(ctx, tx, unitDirectoryActor{owner: w.Scope.AccountID, zone: w.Scope.ParentID})
		if err != nil {
			return w, err
		}
		if _, err = directory.findActiveMemberUnit(w.Scope.ID); err != nil {
			return w, err
		}
	}
	before := w.Version
	next, changed, err := w.Accept(actor, version, time.Now())
	if err != nil || !changed {
		return next, err
	}
	if err = s.approvalRepo.Save(ctx, tx, before, next); err != nil {
		return next, err
	}
	return s.evaluateTransitionWorkflow(ctx, tx, next)
}

func (s *PostgresStore) recordOwnershipEvidence(ctx context.Context, tx *sql.Tx, w approval.Workflow, actor string, input WorkflowCommand) (approval.Workflow, error) {
	kind := "endorsement"
	if input.Kind == "contest-ownership" {
		kind = "contention"
	}
	// Return an identical immediately retried command without another event.
	if input.Version == w.Version-1 && len(w.Evidence) > 0 {
		last := w.Evidence[len(w.Evidence)-1]
		if last.Actor == actor && last.Kind == kind && last.Reason == input.Reason {
			return w, nil
		}
	}
	before := w.Version
	next, changed, err := w.RecordEvidence(actor, kind, input.Reason, input.Version, time.Now())
	if err != nil || !changed {
		return next, err
	}
	return next, s.approvalRepo.Save(ctx, tx, before, next)
}

func (s *PostgresStore) openWorkflowConcern(ctx context.Context, tx *sql.Tx, original approval.Workflow, account, actor string, input WorkflowCommand, dispute bool) (approval.Workflow, error) {
	if input.RequestID == "" || input.Reason == "" || original.Kind == unitConcernKind || original.Kind == zoneConcernKind {
		return original, approval.ErrInvalid
	}
	kind := zoneConcernKind
	if original.Scope.Kind == "unit" {
		kind = unitConcernKind
	}
	payload := concernPayload{MemberAccount: account, ReferenceID: original.ID, Reason: input.Reason, OwnershipDispute: dispute}
	previous, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE id=COALESCE((SELECT workflow_id FROM approval_request_keys WHERE request_key=$1),$1)`, input.RequestID))
	if err == nil {
		var oldPayload concernPayload
		if json.Unmarshal(previous.Payload, &oldPayload) != nil || previous.Scope != original.Scope || previous.Kind != kind || previous.TargetID != actor || previous.RequestedBy != actor || oldPayload != payload {
			return original, approval.ErrConflict
		}
		return previous, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return original, err
	}
	if original.Version != input.Version {
		return original, approval.ErrConflict
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return original, err
	}
	pending, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_kind=$2 AND scope_id=$3 AND parent_id=$4 AND workflow_key=$5 AND target_id=$6 AND requester_id=$6 AND body->'payload'=$7::jsonb AND activation='waiting' AND status='pending' ORDER BY created_at,id LIMIT 1 FOR UPDATE`, original.Scope.AccountID, original.Scope.Kind, original.Scope.ID, original.Scope.ParentID, kind, actor, body))
	if err == nil {
		return pending, s.approvalRepo.BindAlias(ctx, tx, input.RequestID, pending.ID)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return original, err
	}
	concern, err := approval.NewWorkflow(input.RequestID, actor, actor, original.Scope, s.approvalRules[kind], body, time.Now())
	if err != nil {
		return concern, err
	}
	if err = s.approvalRepo.Insert(ctx, tx, concern); err != nil {
		return concern, err
	}
	if dispute {
		_, err = tx.ExecContext(ctx, `INSERT INTO identity_unit_ownership_holds(owner_account_id,zone_id,unit_id,workflow_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, original.Scope.AccountID, original.Scope.ParentID, original.Scope.ID, concern.ID)
	}
	return concern, err
}

// A concern decision acknowledges or dismisses the report. It does not alter
// the referenced association, grant or historical decision.
func (s *PostgresStore) completeConcern(ctx context.Context, tx *sql.Tx, w approval.Workflow) (approval.Workflow, error) {
	if w.Kind != unitConcernKind && w.Kind != zoneConcernKind {
		return w, approval.ErrInvalid
	}
	if w.Status == approval.Rejected {
		return w, releaseConcernHold(ctx, tx, w)
	}
	if w.Kind == unitConcernKind {
		var payload concernPayload
		if err := json.Unmarshal(w.Payload, &payload); err != nil {
			return w, err
		}
		if payload.OwnershipDispute {
			if _, err := tx.ExecContext(ctx, `INSERT INTO identity_unit_ownership_holds(owner_account_id,zone_id,unit_id,workflow_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.ID); err != nil {
				return w, err
			}
		}
	}
	before := w.Version
	next, changed, err := w.Activate(before)
	if err != nil || !changed {
		return next, err
	}
	return next, s.approvalRepo.Save(ctx, tx, before, next)
}

// If another authorized dispute remains open, dismissal of this report must
// not clear the unit's review hold. A later corrective ownership decision can
// resolve the hold; prior historical concerns need not be reopened.
func releaseConcernHold(ctx context.Context, tx *sql.Tx, w approval.Workflow) error {
	result, err := tx.ExecContext(ctx, `DELETE FROM identity_unit_ownership_holds WHERE workflow_id=$1`, w.ID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO identity_unit_ownership_holds(owner_account_id,zone_id,unit_id,workflow_id)
 SELECT account_id,parent_id,scope_id,id FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_id=$3 AND created_at>=$4 AND id<>$5
 AND scope_kind='unit' AND workflow_key='unit-association-concern' AND body->'payload'->>'ownership_dispute'='true'
 AND (status='pending' OR (status='approved' AND activation='effective')) ORDER BY created_at,id LIMIT 1
 ON CONFLICT DO NOTHING`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.CreatedAt, w.ID)
	return err
}

func (s *PostgresStore) reevaluateWorkflowPolicy(ctx context.Context, tx *sql.Tx, w approval.Workflow, actor string, input WorkflowCommand) (approval.Workflow, error) {
	rule, ok := s.approvalRules[w.Kind]
	if !ok {
		return w, approval.ErrInvalid
	}
	if input.Version < w.Version {
		prior, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_events WHERE workflow_id=$1 AND version=$2`, w.ID, input.Version+1))
		if err == nil && prior.Policy == rule && len(prior.PolicyChanges) > 0 {
			original, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_events WHERE workflow_id=$1 AND version=$2`, w.ID, input.Version))
			if err != nil {
				return w, err
			}
			change := prior.PolicyChanges[len(prior.PolicyChanges)-1]
			if len(prior.PolicyChanges) == len(original.PolicyChanges)+1 && change.Previous == original.Policy && change.Actor == actor && change.Reason == input.Reason {
				return w, nil
			}
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return w, err
		}
	}
	before, previous := w.Version, w.Policy
	next, changed, err := w.Reevaluate(rule, actor, input.Reason, input.Version, time.Now())
	if err != nil || !changed {
		return next, err
	}
	if err = s.approvalRepo.SavePolicyRevision(ctx, tx, before, previous, next); err != nil {
		return next, err
	}
	return s.evaluateTransitionWorkflow(ctx, tx, next)
}

func (s *PostgresStore) evaluateTransitionWorkflow(ctx context.Context, tx *sql.Tx, w approval.Workflow) (approval.Workflow, error) {
	if w.Kind == unitConcernKind || w.Kind == zoneConcernKind {
		return w, nil
	}
	if w.Scope.Kind == "unit" {
		if err := s.reconcileUnitWorkflows(ctx, tx, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID); err != nil {
			return w, err
		}
		return approval.LoadWorkflow(ctx, tx, w.ID)
	}
	return s.evaluateZoneWorkflow(ctx, tx, w)
}

func (s *PostgresStore) closeDependentZoneIntent(ctx context.Context, tx *sql.Tx, w approval.Workflow, actor, reason string) error {
	var payload struct {
		MemberAccount string `json:"member_account"`
	}
	if err := json.Unmarshal(w.Payload, &payload); err != nil {
		return err
	}
	return s.closeDependentIntent(ctx, tx, actor, reason, `SELECT body FROM approval_workflows WHERE account_id=$1 AND target_id=$2 AND id<>$3 AND body->'payload'->>'member_account'=$4
 AND ((scope_kind='unit' AND parent_id=$5 AND workflow_key NOT IN ('unit-association-concern')) OR (scope_kind='zonity' AND scope_id=$5 AND workflow_key IN ('zone-admin-appointment','zone-admin-recovery')))
 AND activation='waiting' AND status IN ('pending','approved') ORDER BY created_at,id FOR UPDATE`, w.Scope.AccountID, w.TargetID, w.ID, payload.MemberAccount, w.Scope.ID)
}

func (s *PostgresStore) closeDependentUnitAdminIntent(ctx context.Context, tx *sql.Tx, w approval.Workflow, actor, reason string) error {
	var hasOccupancyIntent bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND relationship='occupancy' AND active)
 OR EXISTS(SELECT 1 FROM approval_workflows WHERE account_id=$1 AND parent_id=$2 AND scope_id=$3 AND target_id=$4 AND scope_kind='unit' AND workflow_key IN ('unit-membership','unit-membership-amendment') AND activation='waiting' AND status IN ('pending','approved') AND id<>$5)`, w.Scope.AccountID, w.Scope.ParentID, w.Scope.ID, w.TargetID, w.ID).Scan(&hasOccupancyIntent); err != nil {
		return err
	}
	if hasOccupancyIntent {
		return nil
	}
	return s.closeDependentIntent(ctx, tx, actor, reason, `SELECT body FROM approval_workflows WHERE account_id=$1 AND target_id=$2 AND parent_id=$3 AND scope_kind='unit' AND scope_id=$4
 AND workflow_key IN ('unit-admin-appointment','unit-admin-recovery') AND activation='waiting' AND status IN ('pending','approved') ORDER BY created_at,id FOR UPDATE`, w.Scope.AccountID, w.TargetID, w.Scope.ParentID, w.Scope.ID)
}

func (s *PostgresStore) closeDependentIntent(ctx context.Context, tx *sql.Tx, actor, reason, query string, args ...any) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	var workflows []approval.Workflow
	for rows.Next() {
		w, err := approval.ScanWorkflow(rows)
		if err != nil {
			rows.Close()
			return err
		}
		workflows = append(workflows, w)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, w := range workflows {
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
