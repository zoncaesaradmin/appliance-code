package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"appliance-code/sdk/golang/approval"
)

// lockZoneMove always locks both the source and destination in the same order
// before acquiring the candidate's identity lock.
func lockZoneMove(ctx context.Context, tx *sql.Tx, owner, zone, source string) (string, error) {
	if source == "" || source == zone {
		return "", lockOffice(ctx, tx, owner, zone)
	}
	ids := []string{zone, source}
	sort.Strings(ids)
	var sourceOwner string
	for _, id := range ids {
		var actual string
		if err := tx.QueryRowContext(ctx, `SELECT operator_account_id FROM identity_zones WHERE id=$1 FOR UPDATE`, id).Scan(&actual); err != nil {
			return "", err
		}
		if id == zone && actual != owner {
			return "", errOwnedZonityNotFound
		}
		if id == source {
			sourceOwner = actual
		}
	}
	return sourceOwner, nil
}

func zoneActiveMember(ctx context.Context, tx *sql.Tx, zone, user string) (string, MembershipType, error) {
	var account string
	var class MembershipType
	err := tx.QueryRowContext(ctx, `SELECT operator_account_id,membership_type FROM identity_zone_memberships WHERE zone_id=$1 AND user_id=$2 AND status='active'`, zone, user).Scan(&account, &class)
	return account, class, err
}

func zoneRestriction(ctx context.Context, tx *sql.Tx, owner, zone, user, correction, recovery string) (bool, error) {
	var kind string
	err := tx.QueryRowContext(ctx, `SELECT workflow_key FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND target_id=$3 AND workflow_key IN ($4,$5) AND activation='effective' ORDER BY created_at DESC,id DESC LIMIT 1`, owner, zone, user, correction, recovery).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return kind == correction, err
}

func (s *PostgresStore) RequestZoneAction(ctx context.Context, account, owner, zone, actor string, input WorkflowCommand, parent bool) (approval.Workflow, error) {
	if input.RequestID == "" || len(input.RequestID) > 128 || len(input.Reason) > 2000 || input.UnitID != "" || input.SourceUnitID != "" {
		return approval.Workflow{}, approval.ErrInvalid
	}
	if input.SourceZoneID != "" && (input.Kind != "zone-membership-amendment" || input.SourceZoneID == zone) {
		return approval.Workflow{}, approval.ErrInvalid
	}
	if input.Kind == "zone-membership-withdrawal" && (input.TargetID == "" || input.TargetID == actor) && !parent {
		return s.RequestZoneWithdrawal(ctx, account, owner, zone, actor, input.RequestID)
	}
	if input.Kind == "zone-admin-appointment" && !parent && (input.TargetID == "" || input.TargetID == actor) {
		if account != owner {
			return approval.Workflow{}, ErrWorkIneligible
		}
		return s.RequestZoneAdminWorkflow(ctx, owner, zone, actor, input.RequestID)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return approval.Workflow{}, err
	}
	defer tx.Rollback()
	sourceOwner, err := lockZoneMove(ctx, tx, owner, zone, input.SourceZoneID)
	if err != nil {
		return approval.Workflow{}, err
	}
	target := input.TargetID
	if target == "" {
		target = actor
	}
	if parent {
		if account != owner {
			return approval.Workflow{}, ErrWorkIneligible
		}
		if err = checkActiveOfficeAdmin(ctx, tx, owner, zone, actor); err != nil {
			return approval.Workflow{}, err
		}
	} else if target != actor {
		return approval.Workflow{}, ErrWorkIneligible
	}
	scope := approval.Scope{AccountID: owner, Kind: "zonity", ID: zone}
	previous, err := approval.ResolveWorkflow(ctx, tx, input.RequestID)
	if err == nil {
		var p zoneJoinPayload
		if json.Unmarshal(previous.Payload, &p) != nil || previous.Scope != scope || previous.Kind != input.Kind || previous.RequestedBy != actor || previous.TargetID != target || p.SourceZone != input.SourceZoneID || p.Reason != strings.TrimSpace(input.Reason) || p.ReferenceID != input.ReferenceID || (input.MembershipType != "" && p.MembershipType != input.MembershipType) {
			return approval.Workflow{}, approval.ErrConflict
		}
		return previous, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return approval.Workflow{}, err
	}
	var lockedUser string
	canRemove := parent && (input.Kind == "zone-admin-revocation" || input.Kind == "zone-staff-removal" || (input.Kind == "zone-membership-correction" && input.MembershipType == ""))
	if err = tx.QueryRowContext(ctx, `SELECT id FROM identity_users WHERE id=$1 AND ($2 OR onboarding_state<>'suspended') FOR NO KEY UPDATE`, target, canRemove).Scan(&lockedUser); err != nil {
		return approval.Workflow{}, err
	}
	payload := zoneJoinPayload{MemberAccount: account, MembershipType: input.MembershipType, SourceZone: input.SourceZoneID, SourceOwner: sourceOwner, ReferenceID: input.ReferenceID, Reason: strings.TrimSpace(input.Reason)}
	switch input.Kind {
	case "zone-membership-amendment":
		if parent || !input.MembershipType.Valid() {
			return approval.Workflow{}, approval.ErrInvalid
		}
		if payload.SourceZone != "" {
			sourceAccount, class, err := zoneActiveMember(ctx, tx, payload.SourceZone, target)
			if err != nil || sourceAccount != account || class != input.MembershipType {
				return approval.Workflow{}, ErrMembershipLinked
			}
			payload.SourceAccount = sourceAccount
			var joined time.Time
			if err = tx.QueryRowContext(ctx, `SELECT joined_at FROM identity_zone_memberships WHERE zone_id=$1 AND user_id=$2 AND operator_account_id=$3 AND status='active'`, payload.SourceZone, target, sourceAccount).Scan(&joined); err != nil {
				return approval.Workflow{}, err
			}
			payload.SourceJoinedAt = joined.UTC().Format(time.RFC3339Nano)
		} else {
			memberAccount, class, err := zoneActiveMember(ctx, tx, zone, target)
			if err != nil || memberAccount != account || class == input.MembershipType {
				return approval.Workflow{}, ErrMembershipLinked
			}
			payload.PreviousType = class
			var joined time.Time
			if err = tx.QueryRowContext(ctx, `SELECT joined_at FROM identity_zone_memberships WHERE zone_id=$1 AND user_id=$2 AND operator_account_id=$3 AND status='active'`, zone, target, memberAccount).Scan(&joined); err != nil {
				return approval.Workflow{}, err
			}
			payload.SourceJoinedAt = joined.UTC().Format(time.RFC3339Nano)
		}
		if err = checkZoneMembershipChange(ctx, tx, scope, target, payload); err != nil {
			return approval.Workflow{}, err
		}
	case "zone-membership-correction":
		if !parent || target == actor || payload.Reason == "" {
			return approval.Workflow{}, ErrWorkIneligible
		}
		if input.MembershipType != "" && !input.MembershipType.Valid() {
			return approval.Workflow{}, approval.ErrInvalid
		}
		if input.MembershipType.Valid() {
			// Explicit reinstatement following a recorded corrective removal.
			restricted, err := zoneMembershipRestricted(ctx, tx, owner, zone, target)
			if err != nil || !restricted {
				return approval.Workflow{}, ErrMembershipLinked
			}
			if err = tx.QueryRowContext(ctx, `SELECT operator_account_id FROM identity_zone_memberships WHERE user_id=$1 AND zone_id=$2 AND status='revoked' ORDER BY joined_at DESC LIMIT 1`, target, zone).Scan(&payload.MemberAccount); err != nil {
				return approval.Workflow{}, err
			}
			payload.Reinstate = true
			if err = checkZoneMembershipChange(ctx, tx, scope, target, payload); err != nil {
				return approval.Workflow{}, err
			}
		} else {
			memberAccount, _, err := zoneActiveMember(ctx, tx, zone, target)
			if err != nil {
				return approval.Workflow{}, ErrMembershipLinked
			}
			payload.MemberAccount = memberAccount
		}
	case "zone-admin-resignation":
		if parent || target != actor {
			return approval.Workflow{}, ErrWorkIneligible
		}
		if err = checkActiveOfficeAdmin(ctx, tx, owner, zone, target); err != nil {
			return approval.Workflow{}, err
		}
	case "zone-admin-revocation", "zone-staff-removal":
		if !parent || target == actor || payload.Reason == "" {
			return approval.Workflow{}, ErrWorkIneligible
		}
		role := "admin"
		if input.Kind == "zone-staff-removal" {
			role = "staff"
		}
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_office_assignments WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3 AND role=$4 AND active)`, owner, zone, target, role).Scan(&exists); err != nil {
			return approval.Workflow{}, err
		}
		if !exists {
			return approval.Workflow{}, ErrWorkIneligible
		}
	case "zone-admin-appointment", "zone-staff-appointment":
		if !parent || target == actor {
			return approval.Workflow{}, ErrWorkIneligible
		}
		role := "admin"
		if input.Kind == "zone-staff-appointment" {
			role = "staff"
		}
		if err = checkOfficeCandidate(ctx, tx, owner, zone, target, role, false); err != nil {
			return approval.Workflow{}, err
		}
	default:
		return approval.Workflow{}, approval.ErrInvalid
	}
	w, err := s.submitZoneAction(ctx, tx, scope, actor, target, input.RequestID, input.Kind, payload, parent && (input.Kind == "zone-admin-appointment" || input.Kind == "zone-staff-appointment"))
	if err != nil {
		return w, err
	}
	return w, tx.Commit()
}

func (s *PostgresStore) submitZoneAction(ctx context.Context, tx *sql.Tx, scope approval.Scope, actor, target, id, kind string, payload zoneJoinPayload, nomination bool) (approval.Workflow, error) {
	rule, ok := s.approvalRules[kind]
	if !ok {
		return approval.Workflow{}, approval.ErrInvalid
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return approval.Workflow{}, err
	}
	prior, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND target_id=$3 AND workflow_key=$4 AND activation='waiting' AND status IN ('pending','approved') ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, scope.AccountID, scope.ID, target, kind))
	if err == nil {
		if string(prior.Payload) != string(raw) {
			var p zoneJoinPayload
			if json.Unmarshal(prior.Payload, &p) != nil || p != payload {
				return approval.Workflow{}, approval.ErrConflict
			}
		}
		if prior.RequestedBy != actor || prior.AcceptanceRequired != nomination {
			return approval.Workflow{}, approval.ErrConflict
		}
		if err = s.approvalRepo.BindAlias(ctx, tx, id, prior.ID); err != nil {
			return approval.Workflow{}, err
		}
		return prior, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return approval.Workflow{}, err
	}
	if kind == "zone-admin-appointment" {
		restricted, err := zoneRestriction(ctx, tx, scope.AccountID, scope.ID, target, "zone-admin-revocation", "zone-admin-recovery")
		if err != nil {
			return approval.Workflow{}, err
		}
		if restricted {
			return approval.Workflow{}, ErrWorkIneligible
		}
	}
	w, err := approval.NewWorkflow(id, actor, target, scope, rule, raw, time.Now())
	if err != nil {
		return w, err
	}
	w.AcceptanceRequired = nomination
	if err = s.approvalRepo.Insert(ctx, tx, w); err != nil {
		return w, err
	}
	if nomination {
		before := w.Version
		w, _, err = w.Review(actor, approval.Decision{Status: approval.Approved, Version: before, Reason: "Zonity Team nomination"}, time.Now())
		if err != nil {
			return w, err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return w, err
		}
	}
	return s.evaluateZoneWorkflow(ctx, tx, w)
}

func checkZoneMembershipChange(ctx context.Context, tx *sql.Tx, scope approval.Scope, user string, p zoneJoinPayload) error {
	if !p.MembershipType.Valid() {
		return approval.ErrInvalid
	}
	var sameClass, otherTarget, occupancy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships WHERE user_id=$1 AND membership_type=$2 AND status='active' AND zone_id<>$3 AND zone_id<>$4), EXISTS(SELECT 1 FROM identity_zone_memberships WHERE user_id=$1 AND status='active' AND zone_id=$3 AND ($5 OR operator_account_id<>$6)), EXISTS(SELECT 1 FROM identity_unit_associations WHERE user_id=$1 AND operator_account_id=$6 AND zone_id=$3 AND relationship='occupancy' AND active)`, user, p.MembershipType, scope.ID, p.SourceZone, p.PreviousType == "", p.MemberAccount).Scan(&sameClass, &otherTarget, &occupancy); err != nil {
		return err
	}
	if sameClass {
		return ErrMembershipLimit
	}
	if otherTarget {
		return ErrAlreadyMember
	}
	if occupancy && p.MembershipType == MembershipTypeNonResident {
		return ErrMembershipLinked
	}
	if p.SourceZone != "" {
		account, class, err := zoneActiveMember(ctx, tx, p.SourceZone, user)
		if err != nil || account != p.SourceAccount || class != p.MembershipType {
			return approval.ErrConflict
		}
	}
	if p.SourceJoinedAt != "" {
		source := p.SourceZone
		if source == "" {
			source = scope.ID
		}
		var joined time.Time
		if err := tx.QueryRowContext(ctx, `SELECT joined_at FROM identity_zone_memberships WHERE zone_id=$1 AND user_id=$2 AND status='active'`, source, user).Scan(&joined); err != nil {
			return approval.ErrConflict
		}
		if joined.UTC().Format(time.RFC3339Nano) != p.SourceJoinedAt {
			return approval.ErrConflict
		}
	}
	if p.PreviousType != "" {
		account, class, err := zoneActiveMember(ctx, tx, scope.ID, user)
		if err != nil || account != p.MemberAccount || class != p.PreviousType {
			return approval.ErrConflict
		}
	}
	return nil
}

type approvalReconciliationKey struct{}

func tryZoneUserLock(ctx context.Context, tx *sql.Tx, user string) (bool, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM identity_users WHERE id=$1 AND onboarding_state<>'suspended' FOR NO KEY UPDATE SKIP LOCKED`, user).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		if required, _ := ctx.Value(approvalReconciliationKey{}).(bool); required {
			// Distinguish an ineligible candidate from a candidate whose valid
			// identity is locked by a concurrent transaction. The latter must
			// keep the durable event unprocessed until retry.
			var eligible bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_users WHERE id=$1 AND onboarding_state<>'suspended')`, user).Scan(&eligible); err != nil {
				return false, err
			}
			if eligible {
				return false, errors.New("approval reconciliation candidate is locked")
			}
		}
		return false, nil
	}
	return err == nil, err
}

func (s *PostgresStore) evaluateZoneWorkflow(ctx context.Context, tx *sql.Tx, w approval.Workflow) (approval.Workflow, error) {
	if w.Activation != approval.ActivationWaiting {
		return w, nil
	}
	if w.Kind == "zone-admin-appointment" || w.Kind == "zone-admin-recovery" {
		return s.evaluateZoneAdmin(ctx, tx, w)
	}
	if w.Kind == "zone-association-concern" {
		if w.Status == approval.Approved {
			return s.completeConcern(ctx, tx, w)
		}
		return w, nil
	}
	var p zoneJoinPayload
	if err := json.Unmarshal(w.Payload, &p); err != nil {
		return w, err
	}
	var user string
	canRemove := w.Kind == "zone-admin-revocation" || w.Kind == "zone-staff-removal" || (w.Kind == "zone-membership-correction" && !p.Reinstate)
	if err := tx.QueryRowContext(ctx, `SELECT id FROM identity_users WHERE id=$1 AND ($2 OR onboarding_state<>'suspended') FOR NO KEY UPDATE`, w.TargetID, canRemove).Scan(&user); err != nil {
		return w, err
	}
	if w.Kind == zoneMembershipKind || w.Kind == "zone-membership-amendment" || p.Reinstate {
		if err := checkZoneMembershipChange(ctx, tx, w.Scope, w.TargetID, p); err != nil {
			return w, err
		}
		restricted, err := zoneMembershipRestricted(ctx, tx, w.Scope.AccountID, w.Scope.ID, w.TargetID)
		if err != nil {
			return w, err
		}
		if restricted && !p.Reinstate {
			return w, ErrWorkIneligible
		}
	}
	if w.Kind == "zone-staff-appointment" {
		if err := checkOfficeCandidate(ctx, tx, w.Scope.AccountID, w.Scope.ID, w.TargetID, "staff", false); err != nil {
			return w, err
		}
	}
	if w.Status == approval.Pending {
		var hasAdmin bool
		if err := tx.QueryRowContext(ctx, activeOfficeAdminSQL, w.Scope.AccountID, w.Scope.ID).Scan(&hasAdmin); err != nil {
			return w, err
		}
		facts := approval.Facts{PrerequisitesMet: true, RequiresReview: w.ReviewRequired}
		if hasAdmin {
			facts.ActiveAdmins = 1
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
	return s.activateZoneWorkflow(ctx, tx, w)
}

func zoneMembershipRestricted(ctx context.Context, tx *sql.Tx, owner, zone, user string) (bool, error) {
	var reinstated bool
	err := tx.QueryRowContext(ctx, `SELECT COALESCE((body->'payload'->>'reinstate')::boolean,false) FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND target_id=$3 AND workflow_key='zone-membership-correction' AND activation='effective' ORDER BY created_at DESC,id DESC LIMIT 1`, owner, zone, user).Scan(&reinstated)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return !reinstated, err
}

func (s *PostgresStore) reconcileZoneMemberships(ctx context.Context, tx *sql.Tx, owner, zone string) error {
	// Cross-Zonity moves are reviewed or explicitly reevaluated with both
	// zone rows locked; never acquire another zone while holding a single one.
	rows, err := tx.QueryContext(ctx, `SELECT id,target_id FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND workflow_key IN ('zone-membership','zone-membership-amendment') AND status IN ('pending','approved') AND activation='waiting' AND COALESCE(body->'payload'->>'source_zone','')='' ORDER BY created_at,id`, owner, zone)
	if err != nil {
		return err
	}
	type pending struct{ id, user string }
	var items []pending
	for rows.Next() {
		var p pending
		if err = rows.Scan(&p.id, &p.user); err != nil {
			rows.Close()
			return err
		}
		items = append(items, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, item := range items {
		ready, err := tryZoneUserLock(ctx, tx, item.user)
		if err != nil {
			return err
		}
		if !ready {
			continue
		}
		w, err := approval.LoadWorkflow(ctx, tx, item.id)
		if err != nil {
			return err
		}
		if w.Activation != approval.ActivationWaiting {
			continue
		}
		if _, err = s.evaluateZoneWorkflow(ctx, tx, w); err != nil && !errors.Is(err, ErrMembershipLimit) && !errors.Is(err, ErrMembershipLinked) && !errors.Is(err, ErrAlreadyMember) && !errors.Is(err, ErrWorkIneligible) && !errors.Is(err, approval.ErrConflict) {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) closeZoneAdminIntent(ctx context.Context, tx *sql.Tx, owner, zone, user, actor, reason string) error {
	return s.closeZoneWaiting(ctx, tx, owner, zone, user, "", actor, reason, true)
}
func (s *PostgresStore) closeZoneDeparted(ctx context.Context, tx *sql.Tx, owner, zone, user, except, actor, reason string) error {
	if err := s.closeZoneWaiting(ctx, tx, owner, zone, user, except, actor, reason, false); err != nil {
		return err
	}
	return s.closeUnitRequests(ctx, tx, owner, zone, user, actor, reason, []string{})
}
func (s *PostgresStore) closeZoneWaiting(ctx context.Context, tx *sql.Tx, owner, zone, user, except, actor, reason string, adminOnly bool) error {
	rows, err := tx.QueryContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND target_id=$3 AND id<>$4 AND activation='waiting' AND status IN ('pending','approved') AND workflow_key<>'zone-association-concern' AND (NOT $5 OR workflow_key IN ('zone-admin-appointment','zone-admin-recovery')) ORDER BY created_at,id`, owner, zone, user, except, adminOnly)
	if err != nil {
		return err
	}
	var items []approval.Workflow
	for rows.Next() {
		w, err := approval.ScanWorkflow(rows)
		if err != nil {
			rows.Close()
			return err
		}
		items = append(items, w)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, w := range items {
		before := w.Version
		if w.Status == approval.Pending {
			w, _, err = w.ClosePending(actor, approval.Withdrawn, reason, before, time.Now())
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

func lockZoneOfficeCandidate(ctx context.Context, tx *sql.Tx, user string) error {
	var id string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM identity_users WHERE id=$1 AND onboarding_state<>'suspended' FOR NO KEY UPDATE`, user).Scan(&id); err != nil {
		return err
	}
	var eligible bool
	if err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM identity_work_enrollments WHERE user_id=$1 AND work_type<>'office')`, user).Scan(&eligible); err != nil {
		return err
	}
	if !eligible {
		return ErrWorkTypeConflict
	}
	return nil
}

// Scope events can satisfy pending cross-Zonity moves. Collect candidate
// source scopes first, then acquire all involved zone rows in stable order.
// The candidate list is immutable during this event; a later submission
// evaluates itself under its own ordered scope locks.
func lockZoneEventMoves(ctx context.Context, tx *sql.Tx, owner, zone string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,body->'payload'->>'source_zone' FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND workflow_key='zone-membership-amendment' AND activation='waiting' AND status IN ('approved','pending') AND COALESCE(body->'payload'->>'source_zone','')<>'' ORDER BY created_at,id`, owner, zone)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	zones := map[string]bool{zone: true}
	for rows.Next() {
		var id, source string
		if err = rows.Scan(&id, &source); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
		zones[source] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	sorted := make([]string, 0, len(zones))
	for id := range zones {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	for _, id := range sorted {
		var actual string
		err = tx.QueryRowContext(ctx, `SELECT operator_account_id FROM identity_zones WHERE id=$1 FOR UPDATE`, id).Scan(&actual)
		if err != nil {
			return nil, err
		}
		if id == zone && actual != owner {
			return nil, errOwnedZonityNotFound
		}
	}
	return ids, nil
}

func (s *PostgresStore) reconcileEventMoves(ctx context.Context, tx *sql.Tx, ids []string) error {
	for _, id := range ids {
		w, err := approval.LoadWorkflow(ctx, tx, id)
		if err != nil {
			return err
		}
		if w.Activation != approval.ActivationWaiting {
			continue
		}
		ready, err := tryZoneUserLock(ctx, tx, w.TargetID)
		if err != nil {
			return err
		}
		if !ready {
			continue
		}
		_, err = s.evaluateZoneWorkflow(ctx, tx, w)
		if err != nil && !errors.Is(err, ErrMembershipLimit) && !errors.Is(err, ErrMembershipLinked) && !errors.Is(err, ErrAlreadyMember) && !errors.Is(err, ErrWorkIneligible) && !errors.Is(err, approval.ErrConflict) && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}
