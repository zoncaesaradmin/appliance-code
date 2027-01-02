package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"appliance-code/sdk/golang/approval"
)

type approvalWorkflowStore interface {
	RequestUnitAction(context.Context, string, string, string, string, WorkflowCommand, bool) (approval.Workflow, error)
	RequestZoneAction(context.Context, string, string, string, string, WorkflowCommand, bool) (approval.Workflow, error)
	TransitionApprovalWorkflow(context.Context, string, string, string, string, WorkflowCommand, bool) (approval.Workflow, error)
	ListApprovalNotifications(context.Context, string, string, string, string, bool) ([]ApprovalNotification, error)

	RequestUnitWorkflow(context.Context, string, string, string, string, UnitWorkflowInput) (approval.Workflow, error)
	RequestUnitSelection(context.Context, string, string, string, string, AssociationSelection) ([]WorkflowView, error)
	RequestZoneWithdrawal(context.Context, string, string, string, string, string) (approval.Workflow, error)
	RequestZoneAdminWorkflow(context.Context, string, string, string, string) (approval.Workflow, error)
	ListScopedWorkflows(context.Context, string, string, string, string, bool) ([]WorkflowView, error)
	ListPersonalWorkflows(context.Context, string, string) ([]WorkflowView, error)
	CanRequestZonityAdmin(context.Context, string, string, string, string) (bool, error)
	ReviewParentUnitWorkflow(context.Context, string, string, string, string, approval.Decision) (approval.Workflow, error)
	ReviewCustomerUnitWorkflow(context.Context, string, string, string, string, string, approval.Decision) (approval.Workflow, error)
	ReviewZoneWorkflow(context.Context, string, string, string, string, approval.Decision) (approval.Workflow, error)
}

func (h HTTPHandler) approvalWorkflows(w http.ResponseWriter, r *http.Request, parent bool) {
	if h.Service == nil || h.Service.geoZoneReader == nil {
		unitDirectoryError(w, r, errors.New("approval unavailable"))
		return
	}
	var principal Principal
	var ok bool
	if parent {
		principal, ok = h.providerBrowserPrincipal(w, r)
		if !ok {
			return
		}
		if principal.ChannelID != "provider-web" {
			authError(w, r, http.StatusForbidden, "Sign in to the Zonity Admin Team.")
			return
		}
	} else {
		token := h.sessionCookie(r)
		if token == "" {
			unitDirectoryError(w, r, ErrUnauthenticated)
			return
		}
		var err error
		principal, err = h.Service.Principal(r.Context(), token)
		if err != nil {
			unitDirectoryError(w, r, err)
			return
		}
		if principal.Audience != CustomerAudience || principal.ChannelID != CustomerWebChannelID || principal.AuthMethod != "mobile_otp" {
			authError(w, r, http.StatusForbidden, "Member sign-in required.")
			return
		}
	}
	store, ok := h.Service.store.(approvalWorkflowStore)
	if !ok {
		unitDirectoryError(w, r, errors.New("approval unavailable"))
		return
	}
	if !parent && r.Method == http.MethodGet && !r.URL.Query().Has("zonity_id") {
		result, err := store.ListPersonalWorkflows(r.Context(), principal.OperatorAccountID, principal.ApplicationUserID)
		if err != nil {
			approvalWorkflowError(w, r, err)
			return
		}
		names := map[string]string{}
		// Display names enrich the durable personal list when GeoData is
		// available. Bound the entire lookup pass, rather than each of the
		// potentially many scopes, to preserve request responsiveness.
		lookupContext, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		for i := range result {
			id := result[i].ZonityID
			if _, resolved := names[id]; !resolved && lookupContext.Err() == nil {
				names[id] = ""
				zone, lookupErr := h.Service.geoZoneReader.GetZone(lookupContext, principal.OperatorAccountID, id)
				if lookupErr == nil && zone.ID == id {
					names[id] = zone.Name
				}
			}
			result[i].ZonityName = names[id]
		}
		writeAuthJSON(w, http.StatusOK, map[string]any{"workflows": result, "notifications": []ApprovalNotification{}})
		return
	}
	zoneID := r.URL.Query().Get("zonity_id")
	if !zonityIDPattern.MatchString(zoneID) {
		authError(w, r, http.StatusBadRequest, "Choose a Zonity.")
		return
	}
	zone, err := h.Service.geoZoneReader.GetZone(r.Context(), principal.OperatorAccountID, zoneID)
	if errors.Is(err, ErrGeoZoneNotFound) {
		err = errOwnedZonityNotFound
	}
	if err != nil {
		unitDirectoryError(w, r, err)
		return
	}
	if zone.ID != zoneID || parent && zone.OperatorAccountID != principal.OperatorAccountID {
		unitDirectoryError(w, r, errOwnedZonityNotFound)
		return
	}
	owner, user, account := zone.OperatorAccountID, principal.ApplicationUserID, principal.OperatorAccountID
	switch r.Method {
	case http.MethodGet:
		result, err := store.ListScopedWorkflows(r.Context(), account, owner, zoneID, user, parent)
		if err != nil {
			approvalWorkflowError(w, r, err)
			return
		}
		notifications, err := store.ListApprovalNotifications(r.Context(), account, owner, zoneID, user, parent)
		if err != nil {
			approvalWorkflowError(w, r, err)
			return
		}
		response := map[string]any{"workflows": result, "notifications": notifications}
		if !parent {
			eligible, err := store.CanRequestZonityAdmin(r.Context(), account, owner, zoneID, user)
			if err != nil {
				approvalWorkflowError(w, r, err)
				return
			}
			response["can_request_zonity_admin"] = eligible
		}
		writeAuthJSON(w, http.StatusOK, response)
	case http.MethodPost:
		var input struct {
			WorkflowCommand
			Association *AssociationSelection `json:"association,omitempty"`
		}
		origin := h.AllowedOrigin
		if parent {
			origin = h.ProviderAllowedOrigin
		}
		if !unitWriteOrigin(w, r, origin) || !readUnitJSON(w, r, &input, 8192) {
			return
		}
		if input.Association != nil {
			if parent || input.WorkflowCommand != (WorkflowCommand{}) || input.Association.RequestZoneAdmin {
				approvalWorkflowError(w, r, approval.ErrInvalid)
				return
			}
			result, err := store.RequestUnitSelection(r.Context(), account, owner, zoneID, user, *input.Association)
			if err != nil {
				approvalWorkflowError(w, r, err)
				return
			}
			writeAuthJSON(w, http.StatusOK, map[string]any{"workflows": result})
			return
		}
		command := input.WorkflowCommand
		if command.Kind == "" {
			approvalWorkflowError(w, r, approval.ErrInvalid)
			return
		}
		// The destination admission of an explicit move uses the same GeoData
		// radius and canonical visibility as ordinary joining.
		if command.SourceZoneID != "" && command.SourceZoneID != zoneID {
			if parent || command.Kind != "zone-membership-amendment" || command.Latitude == nil || command.Longitude == nil ||
				!validCoordinates(*command.Latitude, *command.Longitude) || haversineKM(*command.Latitude, *command.Longitude, zone.Latitude, zone.Longitude) > onboardingRadiusKM {
				approvalWorkflowError(w, r, ErrWorkIneligible)
				return
			}
			if _, err = h.Service.geoZoneReader.GetZone(r.Context(), account, command.SourceZoneID); err != nil {
				approvalWorkflowError(w, r, err)
				return
			}
			onboarding, ok := h.Service.store.(OnboardingStore)
			if !ok {
				approvalWorkflowError(w, r, errors.New("onboarding unavailable"))
				return
			}
			if err = onboarding.EnsureZoneReference(r.Context(), owner, zoneID, string(zone.ZoneType)); err != nil {
				approvalWorkflowError(w, r, err)
				return
			}
		}
		var result approval.Workflow
		switch command.Kind {
		case "withdraw-request", "supersede-request", "accept-invitation", "endorse-ownership", "contest-ownership", "report-concern", "reevaluate-policy":
			result, err = store.TransitionApprovalWorkflow(r.Context(), account, owner, zoneID, user, command, parent)
		case "zone-membership-withdrawal", "zone-admin-appointment", "zone-membership-amendment", "zone-membership-correction", "zone-admin-resignation", "zone-admin-revocation", "zone-admin-recovery", "zone-staff-appointment", "zone-staff-removal":
			result, err = store.RequestZoneAction(r.Context(), account, owner, zoneID, user, command, parent)
		case "unit-membership-amendment", "unit-membership-correction", "unit-ownership-correction", "unit-admin-revocation", "unit-admin-recovery":
			result, err = store.RequestUnitAction(r.Context(), account, owner, zoneID, user, command, parent)
		case unitAdminKind:
			if command.TargetID != "" {
				result, err = store.RequestUnitAction(r.Context(), account, owner, zoneID, user, command, parent)
			} else if parent {
				err = ErrWorkIneligible
			} else {
				result, err = store.RequestUnitWorkflow(r.Context(), account, owner, zoneID, user, UnitWorkflowInput{RequestID: command.RequestID, Kind: command.Kind, UnitID: command.UnitID})
			}
		default:
			if parent || command.RequestID == "" || command.TargetID != "" || command.ReferenceID != "" || command.SourceUnitID != "" || command.SourceZoneID != "" || command.Reason != "" || command.Version != 0 || command.MembershipType != "" || command.Latitude != nil || command.Longitude != nil {
				err = approval.ErrInvalid
			} else {
				result, err = store.RequestUnitWorkflow(r.Context(), account, owner, zoneID, user, UnitWorkflowInput{RequestID: command.RequestID, Kind: command.Kind, UnitID: command.UnitID})
			}
		}
		if err != nil {
			approvalWorkflowError(w, r, err)
			return
		}
		writeAuthJSON(w, http.StatusOK, map[string]any{"workflows": []WorkflowView{workflowView(result)}})
	case http.MethodPatch:
		var input struct {
			RequestID string            `json:"request_id"`
			Decision  approval.Decision `json:"decision"`
			Scope     string            `json:"scope"`
		}
		origin := h.AllowedOrigin
		if parent {
			origin = h.ProviderAllowedOrigin
		}
		if !unitWriteOrigin(w, r, origin) || !readUnitJSON(w, r, &input, 8192) {
			return
		}
		var result approval.Workflow
		switch input.Scope {
		case "zonity":
			if !parent {
				err = ErrWorkIneligible
			} else {
				result, err = store.ReviewZoneWorkflow(r.Context(), owner, zoneID, user, input.RequestID, input.Decision)
			}
		case "unit":
			// Customer reviews are limited to effective Unit Admins. Ownership
			// review and parent recovery require the provider workspace session.
			if parent {
				result, err = store.ReviewParentUnitWorkflow(r.Context(), owner, zoneID, user, input.RequestID, input.Decision)
			} else {
				result, err = store.ReviewCustomerUnitWorkflow(r.Context(), account, owner, zoneID, user, input.RequestID, input.Decision)
			}
		default:
			err = approval.ErrInvalid
		}
		if err != nil {
			approvalWorkflowError(w, r, err)
			return
		}
		writeAuthJSON(w, http.StatusOK, workflowView(result))
	default:
		w.Header().Set("Allow", "GET, POST, PATCH")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
	}
}

// ListPersonalWorkflows provides unresolved requests and admission history
// for Zonities where membership is no longer active or has not been granted.
// It never returns a review queue or another member's requests.
func (s *PostgresStore) ListPersonalWorkflows(ctx context.Context, account, user string) ([]WorkflowView, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT w.body FROM approval_workflows w
 WHERE w.target_id=$2 AND w.body->'payload'->>'member_account'=$1
 AND w.scope_kind IN ('zonity','unit')
 AND ((w.status IN ('pending','approved') AND w.activation='waiting') OR (
  w.status IN ('approved','rejected','withdrawn','superseded') AND w.activation IN ('closed','effective')
  AND w.workflow_key IN ('zone-membership','zone-membership-amendment','zone-membership-withdrawal','zone-membership-correction',
   'zone-admin-appointment','zone-admin-recovery','zone-admin-resignation','zone-admin-revocation',
   'unit-membership','unit-membership-amendment','unit-membership-withdrawal','unit-membership-correction',
   'unit-ownership-claim','unit-ownership-withdrawal','unit-ownership-correction',
   'unit-admin-appointment','unit-admin-recovery','unit-admin-resignation','unit-admin-revocation')
  AND NOT EXISTS(SELECT 1 FROM identity_zone_memberships m WHERE m.operator_account_id=$1 AND m.user_id=$2 AND m.status='active'
    AND m.zone_id=CASE WHEN w.scope_kind='zonity' THEN w.scope_id ELSE w.parent_id END)))
 AND EXISTS(SELECT 1 FROM identity_users u,identity_operator_accounts a WHERE u.id=$2 AND u.onboarding_state<>'suspended' AND a.id=$1 AND a.status='active')
 ORDER BY (w.activation='waiting') DESC,w.created_at DESC,w.id DESC LIMIT 200`, account, user)
	if err != nil {
		return nil, err
	}
	var workflows []approval.Workflow
	for rows.Next() {
		workflow, err := approval.ScanWorkflow(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		workflows = append(workflows, workflow)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	result := make([]WorkflowView, 0, len(workflows))
	directories := map[string]unitDirectory{}
	for _, workflow := range workflows {
		view := workflowView(workflow)
		if err = populateWorkflowPermissions(ctx, tx, &view, workflow, account, workflow.Scope.AccountID, view.ZonityID, user, false); err != nil {
			return nil, err
		}
		// Effective grant history enters this view only when the membership
		// no longer exists. Preserve the historical approval and present the
		// grant as closed. Completed removal/correction actions stay effective.
		if view.Activation == approval.ActivationEffective {
			switch view.Kind {
			case zoneMembershipKind, "zone-membership-amendment", "zone-admin-appointment", "zone-admin-recovery",
				unitMembershipKind, "unit-membership-amendment", unitOwnershipKind, unitAdminKind, "unit-admin-recovery":
				view.Activation = approval.ActivationClosed
			}
		}
		if view.UnitID != "" {
			key := workflow.Scope.AccountID + ":" + view.ZonityID
			directory, ok := directories[key]
			if !ok {
				directory, err = readUnitDirectory(ctx, tx, unitDirectoryActor{owner: workflow.Scope.AccountID, zone: view.ZonityID})
				if err != nil {
					return nil, err
				}
				directories[key] = directory
			}
			if unit, err := directory.findActiveMemberUnit(view.UnitID); err == nil {
				view.UnitName = unit.Name
			} else if !errors.Is(err, errUnitUnavailable) {
				return nil, err
			}
		}
		result = append(result, view)
	}
	return result, tx.Commit()
}

func approvalWorkflowError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, approval.ErrInvalid):
		authError(w, r, http.StatusBadRequest, "Choose a valid workflow request.")
	case errors.Is(err, approval.ErrConflict), errors.Is(err, ErrMembershipLimit), errors.Is(err, ErrMembershipLinked), errors.Is(err, ErrAlreadyMember):
		authError(w, r, http.StatusConflict, "The request changed. Reload and review the current state.")
	case errors.Is(err, sql.ErrNoRows):
		authError(w, r, http.StatusNotFound, "The request is unavailable.")
	default:
		unitDirectoryError(w, r, err)
	}
}

func (s *PostgresStore) ListScopedWorkflows(ctx context.Context, account, owner, zone, user string, parent bool) ([]WorkflowView, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if parent {
		if account != owner {
			return nil, ErrWorkIneligible
		}
		// This read uses ordinary SELECTs because the transaction is read-only.
		var authorized bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_office_assignments a JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended' JOIN identity_work_enrollments e ON e.user_id=a.user_id AND e.work_type='office' JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zonity_id AND m.user_id=a.user_id AND m.status='active' AND m.membership_type='resident' WHERE a.operator_account_id=$1 AND a.zonity_id=$2 AND a.user_id=$3 AND a.role='admin' AND a.active)`, owner, zone, user).Scan(&authorized)
		if err != nil {
			return nil, err
		}
		if !authorized {
			return nil, ErrWorkIneligible
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT body FROM approval_workflows w WHERE account_id=$1
 AND ((scope_kind='unit' AND parent_id=$2) OR (scope_kind='zonity' AND scope_id=$2))
 AND ($3 OR ((target_id=$4 OR requester_id=$4) AND body->'payload'->>'member_account'=$5) OR (scope_kind='unit' AND workflow_key NOT IN ('unit-ownership-claim','unit-ownership-withdrawal','unit-ownership-correction','unit-association-concern')
 AND EXISTS(SELECT 1 FROM identity_unit_admin_assignments a JOIN identity_unit_associations o ON o.owner_account_id=a.owner_account_id AND o.zone_id=a.zone_id AND o.unit_id=a.unit_id AND o.user_id=a.user_id AND o.relationship='occupancy' AND o.active
 JOIN identity_zone_memberships m ON m.operator_account_id=o.operator_account_id AND m.zone_id=o.zone_id AND m.user_id=o.user_id AND m.status='active' AND m.membership_type='resident'
 JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
 WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.unit_id=w.scope_id AND a.user_id=$4 AND o.operator_account_id=$5 AND a.active
 AND EXISTS(SELECT 1 FROM identity_unit_associations own WHERE own.owner_account_id=a.owner_account_id AND own.zone_id=a.zone_id AND own.unit_id=a.unit_id AND own.relationship='ownership' AND own.active))) OR (scope_kind='unit' AND workflow_key='unit-ownership-claim' AND status='pending' AND EXISTS(SELECT 1 FROM identity_unit_associations own JOIN identity_zone_memberships m ON m.operator_account_id=own.operator_account_id AND m.zone_id=own.zone_id AND m.user_id=own.user_id AND m.status='active' JOIN identity_users u ON u.id=own.user_id AND u.onboarding_state<>'suspended' WHERE own.owner_account_id=$1 AND own.zone_id=$2 AND own.unit_id=w.scope_id AND own.user_id=$4 AND own.operator_account_id=$5 AND own.relationship='ownership' AND own.active)))
 ORDER BY created_at DESC,id DESC LIMIT 200`, owner, zone, parent, user, account)
	if err != nil {
		return nil, err
	}
	result := make([]WorkflowView, 0)
	loaded := make([]approval.Workflow, 0)
	for rows.Next() {
		workflow, err := approval.ScanWorkflow(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		result = append(result, workflowView(workflow))
		loaded = append(loaded, workflow)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	dir, err := readUnitDirectory(ctx, tx, unitDirectoryActor{zone: zone, owner: owner})
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, premise := range dir.Premises {
		for _, unit := range premise.Units {
			choice, err := premise.memberUnit(unit)
			if err != nil {
				return nil, err
			}
			names[unit.ID] = choice.Name
		}
	}
	for i := range result {
		result[i].UnitName = names[result[i].UnitID]
		if err = populateWorkflowPermissions(ctx, tx, &result[i], loaded[i], account, owner, zone, user, parent); err != nil {
			return nil, err
		}
	}
	if err = projectZoneActivation(ctx, tx, owner, zone, result, loaded); err != nil {
		return nil, err
	}
	if err = projectUnitActivation(ctx, tx, owner, zone, result); err != nil {
		return nil, err
	}
	return result, tx.Commit()
}

// Current workflow views reflect live grants without changing historical
// decisions. An approved Unit Admin whose unit has lost its owner remains
// historically approved but cannot exercise authority until eligible again.
func projectUnitActivation(ctx context.Context, tx *sql.Tx, owner, zone string, views []WorkflowView) error {
	states := make(map[string]approval.Activation)
	rows, err := tx.QueryContext(ctx, `
 SELECT a.workflow_id,CASE WHEN m.status='active' AND (a.relationship='ownership' OR (m.membership_type='resident' AND u.onboarding_state<>'suspended')) THEN 'effective' ELSE 'waiting' END
 FROM identity_unit_associations a JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zone_id AND m.user_id=a.user_id
 JOIN identity_users u ON u.id=a.user_id
 WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.active
 UNION ALL
 SELECT a.workflow_id,CASE WHEN u.onboarding_state<>'suspended'
 AND EXISTS(SELECT 1 FROM identity_unit_associations o JOIN identity_zone_memberships m ON m.operator_account_id=o.operator_account_id AND m.zone_id=o.zone_id AND m.user_id=o.user_id AND m.status='active' AND m.membership_type='resident'
 WHERE o.owner_account_id=a.owner_account_id AND o.zone_id=a.zone_id AND o.unit_id=a.unit_id AND o.user_id=a.user_id AND o.relationship='occupancy' AND o.active)
 AND EXISTS(SELECT 1 FROM identity_unit_associations own WHERE own.owner_account_id=a.owner_account_id AND own.zone_id=a.zone_id AND own.unit_id=a.unit_id AND own.relationship='ownership' AND own.active)
 THEN 'effective' ELSE 'waiting' END
 FROM identity_unit_admin_assignments a JOIN identity_users u ON u.id=a.user_id
 WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.active`, owner, zone)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		var state approval.Activation
		if err = rows.Scan(&id, &state); err != nil {
			rows.Close()
			return err
		}
		states[id] = state
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for i := range views {
		w := &views[i]
		if w.Activation != approval.ActivationEffective {
			continue
		}
		switch w.Kind {
		case unitMembershipKind, unitOwnershipKind, unitAdminKind, "unit-membership-amendment", "unit-admin-recovery":
			if state, ok := states[w.ID]; ok {
				w.Activation = state
			} else {
				w.Activation = approval.ActivationClosed
			}
		}
	}
	return nil
}

func populateWorkflowPermissions(ctx context.Context, tx *sql.Tx, view *WorkflowView, w approval.Workflow, account, owner, zone, user string, parent bool) error {
	personal := w.TargetID == user
	view.Personal = personal
	requester := w.RequestedBy == user
	pending := w.Status == approval.Pending
	waiting := w.Activation == approval.ActivationWaiting
	mayReview := !personal && (!requester || unitCorrectionKind(w.Kind))
	view.CanAccept = !parent && personal && waiting && w.AcceptanceRequired && w.AcceptedAt == nil
	view.CanReevaluate = parent && pending && !personal && !requester && w.Kind != "unit-directory-correction"
	view.CanCancel = waiting && personal && personalWorkflowCancellation(w)
	if w.Scope.Kind == "zonity" {
		view.CanReview = parent && pending && !personal && !requester && w.Kind != "unit-directory-correction"
		view.CanManage = parent && !personal
		if waiting && w.AcceptanceRequired && w.AcceptedAt == nil {
			view.PendingReason = "Awaiting invitation acceptance"
		} else if pending {
			view.PendingReason = "Awaiting authorized Zonity Admin review"
		} else if waiting {
			view.PendingReason = "Awaiting membership or work eligibility"
		}
		view.CanCancel = view.CanCancel || waiting && parent && requester
		associated, err := transitionZoneRelationship(ctx, tx, account, zone, user)
		view.CanReportConcern = (parent || associated) && !personal && w.Kind != zoneConcernKind
		return err
	}
	admin, err := effectiveUnitAdmin(ctx, tx, owner, zone, w.Scope.ID, user)
	if err != nil {
		return err
	}
	ownerFact, err := transitionUnitRelationship(ctx, tx, w.Scope, account, user, "ownership")
	if err != nil {
		return err
	}
	associated, err := transitionUnitRelationship(ctx, tx, w.Scope, account, user, "")
	if err != nil {
		return err
	}
	if admin && !parent {
		admin, err = transitionUnitRelationship(ctx, tx, w.Scope, account, user, "occupancy")
		if err != nil {
			return err
		}
	}
	privileged := parent || admin
	view.CanManage = !personal && privileged
	if waiting {
		if w.AcceptanceRequired && w.AcceptedAt == nil {
			view.PendingReason = "Awaiting invitation acceptance"
		} else {
			var p unitApprovalPayload
			if err = json.Unmarshal(w.Payload, &p); err != nil {
				return err
			}
			facts, err := unitFacts(ctx, tx, w, p.MemberAccount)
			if err != nil {
				return err
			}
			switch {
			case w.Kind == unitConcernKind:
				view.PendingReason = "Awaiting Zonity Admin concern review"
			case !facts.PrerequisitesMet && (w.Kind == unitAdminKind || w.Kind == "unit-admin-recovery"):
				view.PendingReason = "Awaiting active occupancy and approved ownership"
			case !facts.PrerequisitesMet:
				view.PendingReason = "Awaiting eligible Zonity membership"
			case pending && (w.Kind == unitOwnershipKind || w.Kind == "unit-ownership-correction"):
				view.PendingReason = "Awaiting authorized Zonity Admin ownership review"
			case pending:
				view.PendingReason = "Awaiting authorized Admin review"
			}
		}
	}
	view.CanCancel = view.CanCancel || waiting && requester && privileged
	view.CanSubmitEvidence = pending && w.Kind == unitOwnershipKind && !personal && (parent || ownerFact)
	view.CanReportConcern = (parent || associated) && !personal && w.Kind != unitConcernKind
	switch w.Kind {
	case unitOwnershipKind, "unit-ownership-withdrawal", "unit-ownership-correction", "unit-admin-recovery", unitConcernKind:
		view.CanReview = pending && mayReview && parent
	default:
		view.CanReview = pending && mayReview && privileged
		if view.CanReview && w.Kind == unitAdminKind {
			var restricted bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_unit_review_restrictions WHERE owner_account_id=$1 AND zone_id=$2 AND unit_id=$3 AND user_id=$4 AND fact_kind='admin')`, owner, zone, w.Scope.ID, w.TargetID).Scan(&restricted); err != nil {
				return err
			}
			if restricted {
				view.CanReview = false
			}
		}
		if view.CanReview && w.Kind == unitAdminKind && !admin {
			var payload unitApprovalPayload
			if err = json.Unmarshal(w.Payload, &payload); err != nil {
				return err
			}
			facts, err := unitFacts(ctx, tx, w, payload.MemberAccount)
			if err != nil {
				return err
			}
			view.CanReview = facts.ActiveAdmins == 0
		}
	}
	if !personal && !requester && (!privileged || (w.Kind == unitOwnershipKind && !parent)) {
		view.CanManage = false
		view.TargetID = ""
		view.RequestedBy = ""
		view.SourceUnitID = ""
		view.SourceZoneID = ""
		view.MembershipType = ""
	}
	return nil
}

func projectZoneActivation(ctx context.Context, tx *sql.Tx, owner, zone string, views []WorkflowView, workflows []approval.Workflow) error {
	seen := map[string]bool{}
	for i, w := range workflows {
		if w.Scope.Kind != "zonity" || w.Activation != approval.ActivationEffective {
			continue
		}
		var role string
		switch w.Kind {
		case zoneMembershipKind, "zone-membership-amendment":
			role = "membership"
		case "zone-admin-appointment", "zone-admin-recovery":
			role = "admin"
		case "zone-staff-appointment":
			role = "staff"
		default:
			continue
		}
		key := w.TargetID + ":" + role
		if seen[key] {
			views[i].Activation = approval.ActivationClosed
			continue
		}
		seen[key] = true
		var p zoneJoinPayload
		if err := json.Unmarshal(w.Payload, &p); err != nil {
			return err
		}
		var present, eligible bool
		if role == "membership" {
			err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships WHERE operator_account_id=$1 AND zone_id=$2 AND user_id=$3 AND status='active'), EXISTS(SELECT 1 FROM identity_users WHERE id=$3 AND onboarding_state<>'suspended')`, p.MemberAccount, zone, w.TargetID).Scan(&present, &eligible)
			if err != nil {
				return err
			}
		} else {
			err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_office_assignments WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3 AND role=$4 AND active), EXISTS(SELECT 1 FROM identity_zone_memberships m JOIN identity_users u ON u.id=m.user_id AND u.onboarding_state<>'suspended' JOIN identity_work_enrollments e ON e.user_id=m.user_id AND e.work_type='office' WHERE m.operator_account_id=$1 AND m.zone_id=$2 AND m.user_id=$3 AND m.status='active' AND ($4='staff' OR m.membership_type='resident'))`, owner, zone, w.TargetID, role).Scan(&present, &eligible)
			if err != nil {
				return err
			}
		}
		if !present {
			views[i].Activation = approval.ActivationClosed
		} else if !eligible {
			views[i].Activation = approval.ActivationWaiting
		}
	}
	return nil
}
