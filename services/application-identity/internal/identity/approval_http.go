package identity

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"appliance-code/sdk/golang/approval"
)

type approvalWorkflowStore interface {
	RequestUnitWorkflow(context.Context, string, string, string, string, UnitWorkflowInput) (approval.Workflow, error)
	RequestUnitSelection(context.Context, string, string, string, string, AssociationSelection) ([]WorkflowView, error)
	RequestZoneWithdrawal(context.Context, string, string, string, string, string) (approval.Workflow, error)
	RequestZoneAdminWorkflow(context.Context, string, string, string, string) (approval.Workflow, error)
	ListScopedWorkflows(context.Context, string, string, string, string, bool) ([]WorkflowView, error)
	ReviewParentUnitWorkflow(context.Context, string, string, string, string, approval.Decision) (approval.Workflow, error)
	ReviewCustomerUnitWorkflow(context.Context, string, string, string, string, approval.Decision) (approval.Workflow, error)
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
	store, ok := h.Service.store.(approvalWorkflowStore)
	if !ok {
		unitDirectoryError(w, r, errors.New("approval unavailable"))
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
		writeAuthJSON(w, http.StatusOK, map[string]any{"workflows": result})
	case http.MethodPost:
		if parent {
			authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
			return
		}
		var input struct {
			RequestID   string                `json:"request_id"`
			Kind        string                `json:"kind"`
			UnitID      string                `json:"unit_id,omitempty"`
			Association *AssociationSelection `json:"association,omitempty"`
		}
		if !unitWriteOrigin(w, r, h.AllowedOrigin) || !readUnitJSON(w, r, &input, 8192) {
			return
		}
		if input.Association != nil {
			if input.Kind != "" || input.UnitID != "" || input.RequestID != "" || input.Association.RequestZoneAdmin {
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
		if input.RequestID == "" {
			approvalWorkflowError(w, r, approval.ErrInvalid)
			return
		}
		var result approval.Workflow
		switch input.Kind {
		case "zone-membership-withdrawal":
			result, err = store.RequestZoneWithdrawal(r.Context(), account, owner, zoneID, user, input.RequestID)
		case "zone-admin-appointment":
			if owner != account {
				err = ErrWorkIneligible
			} else {
				result, err = store.RequestZoneAdminWorkflow(r.Context(), account, zoneID, user, input.RequestID)
			}
		default:
			result, err = store.RequestUnitWorkflow(r.Context(), account, owner, zoneID, user, UnitWorkflowInput{RequestID: input.RequestID, Kind: input.Kind, UnitID: input.UnitID})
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
				result, err = store.ReviewCustomerUnitWorkflow(r.Context(), owner, zoneID, user, input.RequestID, input.Decision)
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
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_office_assignments a JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended' JOIN identity_work_enrollments e ON e.user_id=a.user_id AND e.work_type='office' JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zonity_id AND m.user_id=a.user_id AND m.status='active' WHERE a.operator_account_id=$1 AND a.zonity_id=$2 AND a.user_id=$3 AND a.role='admin' AND a.active)`, owner, zone, user).Scan(&authorized)
		if err != nil {
			return nil, err
		}
		if !authorized {
			return nil, ErrWorkIneligible
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT body FROM approval_workflows w WHERE account_id=$1
 AND ((scope_kind='unit' AND parent_id=$2) OR (scope_kind='zonity' AND scope_id=$2))
 AND ($3 OR target_id=$4 OR requester_id=$4 OR (scope_kind='unit' AND workflow_key NOT IN ('unit-ownership-claim','unit-ownership-withdrawal','unit-ownership-correction')
 AND EXISTS(SELECT 1 FROM identity_unit_admin_assignments a JOIN identity_unit_associations o ON o.owner_account_id=a.owner_account_id AND o.zone_id=a.zone_id AND o.unit_id=a.unit_id AND o.user_id=a.user_id AND o.relationship='occupancy' AND o.active
 JOIN identity_zone_memberships m ON m.operator_account_id=o.operator_account_id AND m.zone_id=o.zone_id AND m.user_id=o.user_id AND m.status='active'
 JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
 WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.unit_id=w.scope_id AND a.user_id=$4 AND a.active
 AND EXISTS(SELECT 1 FROM identity_unit_associations own WHERE own.owner_account_id=a.owner_account_id AND own.zone_id=a.zone_id AND own.unit_id=a.unit_id AND own.relationship='ownership' AND own.active))))
 ORDER BY created_at DESC,id DESC LIMIT 200`, owner, zone, parent, user)
	if err != nil {
		return nil, err
	}
	result := make([]WorkflowView, 0)
	for rows.Next() {
		workflow, err := approval.ScanWorkflow(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		result = append(result, workflowView(workflow))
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
 SELECT a.workflow_id,CASE WHEN m.status='active' AND (a.relationship='ownership' OR u.onboarding_state<>'suspended') THEN 'effective' ELSE 'waiting' END
 FROM identity_unit_associations a JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zone_id AND m.user_id=a.user_id
 JOIN identity_users u ON u.id=a.user_id
 WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.active
 UNION ALL
 SELECT a.workflow_id,CASE WHEN u.onboarding_state<>'suspended'
 AND EXISTS(SELECT 1 FROM identity_unit_associations o JOIN identity_zone_memberships m ON m.operator_account_id=o.operator_account_id AND m.zone_id=o.zone_id AND m.user_id=o.user_id AND m.status='active'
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
		case unitMembershipKind, unitOwnershipKind, unitAdminKind:
			if state, ok := states[w.ID]; ok {
				w.Activation = state
			} else {
				w.Activation = approval.ActivationClosed
			}
		}
	}
	return nil
}
