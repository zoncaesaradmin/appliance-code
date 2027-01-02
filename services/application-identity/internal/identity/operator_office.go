package identity

import (
	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

type officeRequest struct {
	ID                string    `json:"id"`
	ZonityID          string    `json:"zonity_id"`
	ZonityName        string    `json:"zonity_name,omitempty"`
	UserID            string    `json:"user_id"`
	Phone             string    `json:"phone,omitempty"`
	Role              string    `json:"role"`
	Status            string    `json:"status"`
	RequestedAt       time.Time `json:"requested_at"`
	RequesterAudience string    `json:"requester_audience"`
}

type officeTeamMember struct {
	UserID   string `json:"user_id"`
	Phone    string `json:"phone"`
	Role     string `json:"role"`
	Eligible bool   `json:"eligible"`
}

type operatorOfficeView struct {
	Zonity   managedZonity      `json:"zonity"`
	Members  []officeTeamMember `json:"members"`
	Requests []officeRequest    `json:"requests"`
	Apps     []string           `json:"apps"`
}

type operatorOfficeAction struct {
	Action    string `json:"action"`
	RequestID string `json:"request_id,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Role      string `json:"role,omitempty"`
	UserID    string `json:"user_id,omitempty"`
}

var errOfficeDecisionChanged = errors.New("Admin appointment decision changed")

func (a operatorOfficeAction) valid() bool {
	switch a.Action {
	case "approve", "reject":
		return a.RequestID != "" && len(a.RequestID) <= 128 && a.Phone == "" && a.Role == "" && a.UserID == ""
	case "appoint":
		return phonePattern.MatchString(a.Phone) && (a.Role == "staff" || a.Role == "admin") && a.RequestID == "" && a.UserID == ""
	case "revoke":
		return providerClaimUserIDPattern.MatchString(a.UserID) && a.Phone == "" && a.Role == "" && a.RequestID == ""
	default:
		return false
	}
}

type operatorOfficeStore interface {
	OperatorOffice(context.Context, string, string) (operatorOfficeView, error)
	ManageOperatorOffice(context.Context, string, string, string, ZoneType, operatorOfficeAction) error
}

func (s *PostgresStore) ListOfficeRequests(ctx context.Context, account, user string) ([]officeRequest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT ON (zonity_id,role) id,zonity_id,user_id,role,status,requested_at,requester_audience FROM (
 SELECT id,zonity_id,user_id,role,status,requested_at,requester_audience FROM identity_office_decisions WHERE operator_account_id=$1 AND user_id=$2
 UNION ALL
 SELECT id,scope_id,target_id,CASE WHEN workflow_key='zone-staff-appointment' THEN 'staff' ELSE 'admin' END,CASE WHEN activation='waiting' THEN 'pending' ELSE status END,created_at,CASE WHEN requester_id=target_id THEN 'member' ELSE 'office' END FROM approval_workflows WHERE account_id=$1 AND target_id=$2 AND scope_kind='zonity' AND workflow_key IN ('zone-admin-appointment','zone-admin-recovery','zone-staff-appointment') AND status IN ('pending','approved','rejected')
 ) d ORDER BY zonity_id,role,requested_at DESC,id DESC`, account, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []officeRequest{}
	for rows.Next() {
		var r officeRequest
		if err = rows.Scan(&r.ID, &r.ZonityID, &r.UserID, &r.Role, &r.Status, &r.RequestedAt, &r.RequesterAudience); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

func (s *PostgresStore) OperatorOffice(ctx context.Context, account, zone string) (operatorOfficeView, error) {
	result := operatorOfficeView{Members: []officeTeamMember{}, Requests: []officeRequest{}, Apps: []string{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT a.user_id,u.phone,a.role,(u.onboarding_state<>'suspended' AND (a.role='staff' OR EXISTS(SELECT 1 FROM identity_zone_memberships m WHERE m.operator_account_id=a.operator_account_id AND m.zone_id=a.zonity_id AND m.user_id=a.user_id AND m.status='active' AND m.membership_type='resident'))) FROM identity_office_assignments a JOIN identity_users u ON u.id=a.user_id WHERE a.operator_account_id=$1 AND a.zonity_id=$2 AND a.active ORDER BY a.role,u.phone`, account, zone)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var m officeTeamMember
		if err = rows.Scan(&m.UserID, &m.Phone, &m.Role, &m.Eligible); err != nil {
			rows.Close()
			return result, err
		}
		result.Members = append(result.Members, m)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT d.id,d.zonity_id,d.user_id,u.phone,d.role,d.status,d.requested_at,d.requester_audience FROM (
 SELECT id,zonity_id,user_id,role,status,requested_at,requester_audience FROM identity_office_decisions WHERE operator_account_id=$1 AND zonity_id=$2 AND status='pending'
 UNION ALL
 SELECT id,scope_id,target_id,CASE WHEN workflow_key='zone-staff-appointment' THEN 'staff' ELSE 'admin' END,status,created_at,'member' FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND workflow_key IN ('zone-admin-appointment','zone-admin-recovery','zone-staff-appointment') AND status='pending'
 AND NOT EXISTS(SELECT 1 FROM identity_office_assignments a JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended' JOIN identity_work_enrollments w ON w.user_id=a.user_id AND w.work_type='office' JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zonity_id AND m.user_id=a.user_id AND m.status='active' AND m.membership_type='resident' WHERE a.operator_account_id=$1 AND a.zonity_id=$2 AND a.role='admin' AND a.active)
 ) d JOIN identity_users u ON u.id=d.user_id ORDER BY d.requested_at,d.id`, account, zone)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var r officeRequest
		if err = rows.Scan(&r.ID, &r.ZonityID, &r.UserID, &r.Phone, &r.Role, &r.Status, &r.RequestedAt, &r.RequesterAudience); err != nil {
			rows.Close()
			return result, err
		}
		result.Requests = append(result.Requests, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}

func (s *PostgresStore) ManageOperatorOffice(ctx context.Context, account, zone, operator string, zoneType ZoneType, a operatorOfficeAction) error {
	if !a.valid() {
		return ErrWorkIneligible
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO identity_zones(id,operator_account_id,zone_type,created_at) VALUES($1,$2,$3,now()) ON CONFLICT(id) DO NOTHING`, zone, account, zoneType); err != nil {
		return err
	}
	if err = lockOffice(ctx, tx, account, zone); err != nil {
		return err
	}
	switch a.Action {
	case "approve", "reject":
		var user, role, status string
		err = tx.QueryRowContext(ctx, `SELECT user_id,role,status FROM identity_office_decisions WHERE id=$1 AND operator_account_id=$2 AND zonity_id=$3 FOR UPDATE`, a.RequestID, account, zone).Scan(&user, &role, &status)
		if errors.Is(err, sql.ErrNoRows) {
			w, workflowErr := approval.LoadWorkflow(ctx, tx, a.RequestID)
			if errors.Is(workflowErr, sql.ErrNoRows) {
				return errOfficeDecisionChanged
			}
			if workflowErr != nil {
				return workflowErr
			}
			if w.Scope.AccountID != account || w.Scope.Kind != "zonity" || w.Scope.ID != zone || (w.Kind != "zone-admin-appointment" && w.Kind != "zone-admin-recovery" && w.Kind != "zone-staff-appointment") {
				return errOfficeDecisionChanged
			}
			decision := approval.Rejected
			if a.Action == "approve" {
				decision = approval.Approved
			}
			if w.Status == decision && w.ReviewedBy == operator {
				return nil
			}
			var hasAdmin bool
			if err = tx.QueryRowContext(ctx, activeOfficeAdminSQL, account, zone).Scan(&hasAdmin); err != nil {
				return err
			}
			if (hasAdmin && w.Kind == "zone-admin-appointment") || w.Status != approval.Pending {
				return errOfficeDecisionChanged
			}
			if decision == approval.Approved {
				if err = lockZoneOfficeCandidate(ctx, tx, w.TargetID); err != nil {
					return err
				}
			}
			before := w.Version
			w, _, err = w.Review(operator, approval.Decision{Status: decision, Version: before, Reason: "operator recovery"}, time.Now())
			if err != nil {
				return err
			}
			if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
				return err
			}
			if w.Status == approval.Approved {
				if _, err = s.evaluateZoneWorkflow(ctx, tx, w); err != nil {
					return err
				}
			}
			return tx.Commit()
		}
		if err != nil {
			return err
		}
		decision := "rejected"
		if a.Action == "approve" {
			decision = "approved"
		}
		if status == decision {
			return nil
		}
		if status != "pending" {
			return errOfficeDecisionChanged
		}
		if decision == "approved" {
			if err = grantOffice(ctx, tx, account, zone, user, role); err != nil {
				return err
			}
		}
		if _, err = tx.ExecContext(ctx, `UPDATE identity_office_decisions SET status=$2,decided_by=$3,decided_audience='operator',decided_at=now() WHERE id=$1`, a.RequestID, decision, operator); err != nil {
			return err
		}
	case "appoint":
		user, err := officeCandidate(ctx, tx, a.Phone)
		if err != nil {
			return err
		}
		var activeRole string
		err = tx.QueryRowContext(ctx, `SELECT role FROM identity_office_assignments WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3 AND active`, account, zone, user).Scan(&activeRole)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if activeRole == a.Role || activeRole == "admin" {
			return nil
		}
		if a.Role == "admin" {
			w, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND target_id=$3 AND workflow_key='zone-admin-appointment' AND status='pending' ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, account, zone, user))
			if err == nil {
				before := w.Version
				w, _, err = w.Review(operator, approval.Decision{Status: approval.Approved, Version: before, Reason: "operator recovery"}, time.Now())
				if err != nil {
					return err
				}
				if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
					return err
				}
				if _, err = s.evaluateZoneWorkflow(ctx, tx, w); err != nil {
					return err
				}
				return tx.Commit()
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		kind := "zone-admin-recovery"
		if a.Role == "staff" {
			kind = "zone-staff-appointment"
		}
		if err = checkOfficeCandidate(ctx, tx, account, zone, user, a.Role, false); err != nil {
			return err
		}
		_, err = s.submitZoneAction(ctx, tx, approval.Scope{AccountID: account, Kind: "zonity", ID: zone}, operator, user, rand.Text(), kind, zoneJoinPayload{MemberAccount: account, MembershipType: MembershipTypeResident, Reason: "Operator Team recovery"}, false)
		if err != nil {
			return err
		}
	case "revoke":
		var role string
		err = tx.QueryRowContext(ctx, `SELECT role FROM identity_office_assignments WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3 AND active`, account, zone, a.UserID).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) {
			var exists bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_office_assignments WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3)`, account, zone, a.UserID).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return nil
			}
			return ErrWorkIneligible
		}
		if err != nil {
			return err
		}
		kind := "zone-admin-revocation"
		if role == "staff" {
			kind = "zone-staff-removal"
		}
		_, err = s.submitZoneAction(ctx, tx, approval.Scope{AccountID: account, Kind: "zonity", ID: zone}, operator, a.UserID, rand.Text(), kind, zoneJoinPayload{MemberAccount: account, Reason: "Operator Team revocation"}, false)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (h HTTPHandler) operatorOffice(w http.ResponseWriter, r *http.Request) {
	if !h.providerZonityServiceAuthorized(w, r) {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		authError(w, r, 405, "Method not allowed.")
		return
	}
	account, zoneID, actor := r.URL.Query().Get("operator_account_id"), r.URL.Query().Get("zonity_id"), r.URL.Query().Get("actor_id")
	if !operatorAccountIDPattern.MatchString(account) || !zonityIDPattern.MatchString(zoneID) || strings.TrimSpace(actor) == "" || len(actor) > 128 {
		authError(w, r, 400, "Choose a valid Zonity.")
		return
	}
	if h.Service == nil || h.Service.geoZoneReader == nil {
		workError(w, r, errors.New("office unavailable"))
		return
	}
	zone, err := h.Service.ownedZonity(r.Context(), account, zoneID)
	if err != nil {
		workError(w, r, err)
		return
	}
	store, ok := h.Service.store.(operatorOfficeStore)
	if !ok {
		workError(w, r, errors.New("office unavailable"))
		return
	}
	if r.Method == http.MethodPost {
		var action operatorOfficeAction
		if !readWorkJSON(w, r, &action) {
			return
		}
		if !action.valid() {
			authError(w, r, 400, "Invalid Admin Team action.")
			return
		}
		if err = store.ManageOperatorOffice(r.Context(), account, zoneID, actor, zone.ZoneType, action); err != nil {
			workError(w, r, err)
			return
		}
	}
	view, err := store.OperatorOffice(r.Context(), account, zoneID)
	if err != nil {
		workError(w, r, err)
		return
	}
	view.Zonity = managedZonity{ID: zone.ID, Name: zone.Name}
	for id, binding := range h.ProviderApps {
		if binding.Installed && binding.Office && binding.OperatorOffice {
			view.Apps = append(view.Apps, id)
		}
	}
	slices.Sort(view.Apps)
	writeAuthJSON(w, 200, view)
}

// Mint a short-lived scoped grant for an already authenticated operator via
// the trusted provider service. An operator is never enrolled as an Admin.
func (h HTTPHandler) operatorOfficeAppGrant(w http.ResponseWriter, r *http.Request) {
	if !h.providerZonityServiceAuthorized(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		authError(w, r, 405, "Method not allowed.")
		return
	}
	var in struct {
		Account string `json:"account"`
		Actor   string `json:"actor"`
		Zone    string `json:"zonity_id"`
		App     string `json:"app"`
		Method  string `json:"method"`
	}
	if !readWorkJSON(w, r, &in) {
		return
	}
	binding := h.ProviderApps[in.App]
	if !operatorAccountIDPattern.MatchString(in.Account) || !zonityIDPattern.MatchString(in.Zone) || strings.TrimSpace(in.Actor) == "" || len(in.Actor) > 128 || !binding.Office || !binding.OperatorOffice || !binding.Installed {
		authError(w, r, 403, "Zonity operator application access denied.")
		return
	}
	if h.Service == nil || h.Service.geoZoneReader == nil {
		workError(w, r, errors.New("office unavailable"))
		return
	}
	zone, err := h.Service.ownedZonity(r.Context(), in.Account, in.Zone)
	if err != nil {
		workError(w, r, err)
		return
	}
	if zone.ZoneType != ZoneTypeResidential {
		workError(w, r, errOwnedZonityNotFound)
		return
	}
	token := (zonappgrant.Provider{App: in.App, Account: in.Account, User: in.Actor, Provider: in.Zone, Method: in.Method}).SignOperatorOffice(h.InternalKey, time.Now())
	if token == "" {
		authError(w, r, 403, "Zonity operator application access denied.")
		return
	}
	writeAuthJSON(w, 200, map[string]string{"grant": token})
}
