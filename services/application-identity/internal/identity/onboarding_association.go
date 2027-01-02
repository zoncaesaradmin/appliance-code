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

type UnitRelationship string

const (
	RelationshipOccupant          UnitRelationship = "occupant"
	RelationshipOccupyingOwner    UnitRelationship = "occupying_owner"
	RelationshipNonOccupyingOwner UnitRelationship = "non_occupying_owner"
)

type AssociationSelection struct {
	RequestID        string           `json:"request_id"`
	UnitID           string           `json:"unit_id"`
	Relationship     UnitRelationship `json:"relationship"`
	RequestZoneAdmin bool             `json:"request_zone_admin"`
	RequestUnitAdmin bool             `json:"request_unit_admin"`
}

func (s AssociationSelection) membershipType() (MembershipType, error) {
	if strings.TrimSpace(s.RequestID) == "" || len(s.RequestID) > 80 || s.UnitID == "" || len(s.UnitID) > 64 {
		return "", approval.ErrInvalid
	}
	switch s.Relationship {
	case RelationshipOccupant, RelationshipOccupyingOwner:
		return MembershipTypeResident, nil
	case RelationshipNonOccupyingOwner:
		if s.RequestUnitAdmin || s.RequestZoneAdmin {
			return "", approval.ErrInvalid
		}
		return MembershipTypeNonResident, nil
	default:
		return "", approval.ErrInvalid
	}
}

// WorkflowView exposes the decision and activation without the domain's
// internal payload or other members' personal information.
type WorkflowView struct {
	ID                 string              `json:"id"`
	Scope              string              `json:"scope"`
	ZonityID           string              `json:"zonity_id,omitempty"`
	ZonityName         string              `json:"zonity_name,omitempty"`
	TargetID           string              `json:"target_id"`
	RequestedBy        string              `json:"requested_by,omitempty"`
	PolicyMode         approval.Mode       `json:"policy_mode,omitempty"`
	AcceptanceRequired bool                `json:"acceptance_required,omitempty"`
	Accepted           bool                `json:"accepted,omitempty"`
	Personal           bool                `json:"personal"`
	PendingReason      string              `json:"pending_reason,omitempty"`
	CanManage          bool                `json:"can_manage"`
	CanReview          bool                `json:"can_review"`
	CanAccept          bool                `json:"can_accept"`
	CanCancel          bool                `json:"can_cancel"`
	CanSubmitEvidence  bool                `json:"can_submit_evidence"`
	CanReportConcern   bool                `json:"can_report_concern"`
	CanReevaluate      bool                `json:"can_reevaluate"`
	SourceUnitID       string              `json:"source_unit_id,omitempty"`
	SourceZoneID       string              `json:"source_zone_id,omitempty"`
	MembershipType     MembershipType      `json:"membership_type,omitempty"`
	Kind               string              `json:"kind"`
	UnitName           string              `json:"unit_name,omitempty"`
	UnitID             string              `json:"unit_id,omitempty"`
	Status             approval.Status     `json:"status"`
	Activation         approval.Activation `json:"activation"`
	Version            int64               `json:"version"`
	ReviewRequired     bool                `json:"review_required"`
}

func workflowView(w approval.Workflow) WorkflowView {
	unitID, zonityID := "", ""
	if w.Scope.Kind == "unit" {
		unitID = w.Scope.ID
		zonityID = w.Scope.ParentID
	} else if w.Scope.Kind == "zonity" {
		zonityID = w.Scope.ID
	}
	var detail struct {
		SourceUnitID   string         `json:"source_unit_id"`
		SourceZoneID   string         `json:"source_zone"`
		MembershipType MembershipType `json:"membership_type"`
	}
	_ = json.Unmarshal(w.Payload, &detail)
	return WorkflowView{RequestedBy: w.RequestedBy, PolicyMode: w.Policy.Mode, AcceptanceRequired: w.AcceptanceRequired, Accepted: w.AcceptedAt != nil, SourceUnitID: detail.SourceUnitID, SourceZoneID: detail.SourceZoneID, MembershipType: detail.MembershipType, ID: w.ID, Scope: w.Scope.Kind, ZonityID: zonityID, TargetID: w.TargetID, Kind: w.Kind, UnitID: unitID, Status: w.Status, Activation: w.Activation, Version: w.Version, ReviewRequired: w.ReviewRequired}
}

func (s *PostgresStore) submitUnitSelection(ctx context.Context, tx *sql.Tx, a unitDirectoryActor, selection AssociationSelection, allowPendingMember bool) ([]WorkflowView, error) {
	if _, err := selection.membershipType(); err != nil {
		return nil, err
	}
	kinds := []string{}
	if selection.Relationship != RelationshipNonOccupyingOwner {
		kinds = append(kinds, unitMembershipKind)
	}
	if selection.Relationship != RelationshipOccupant {
		kinds = append(kinds, unitOwnershipKind)
	}
	if selection.RequestUnitAdmin {
		kinds = append(kinds, unitAdminKind)
	}
	workflows := make([]WorkflowView, 0, len(kinds))
	for _, kind := range kinds {
		w, err := s.submitUnitWorkflow(ctx, tx, a, UnitWorkflowInput{RequestID: selection.RequestID + ":" + kind, UnitID: selection.UnitID, Kind: kind}, allowPendingMember)
		if err != nil {
			return nil, err
		}
		workflows = append(workflows, workflowView(w))
	}
	if err := s.reconcileUnitWorkflows(ctx, tx, a.owner, a.zone, selection.UnitID); err != nil {
		return nil, err
	}
	for i, view := range workflows {
		w, err := approval.LoadWorkflow(ctx, tx, view.ID)
		if err != nil {
			return nil, err
		}
		workflows[i] = workflowView(w)
	}
	return workflows, nil
}

// CreateZoneJoinSelection creates the individual approval requests together,
// including when the Zonity membership itself still awaits human review.
func (s *PostgresStore) CreateZoneJoinSelection(ctx context.Context, user, account, owner, zone string, latitude, longitude float64, now time.Time, selection AssociationSelection) (JoinRequest, error) {
	membershipType, err := selection.membershipType()
	if err != nil {
		return JoinRequest{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return JoinRequest{}, err
	}
	defer tx.Rollback()
	request, err := s.createZoneJoinRequestTx(ctx, tx, user, account, zone, membershipType, latitude, longitude, now)
	if err != nil && !errors.Is(err, ErrJoinExists) && !errors.Is(err, ErrAlreadyMember) {
		return request, err
	}
	if errors.Is(err, ErrAlreadyMember) {
		var existing MembershipType
		var zoneType ZoneType
		if err = tx.QueryRowContext(ctx, `SELECT m.membership_type,z.zone_type FROM identity_zone_memberships m JOIN identity_zones z ON z.id=m.zone_id WHERE m.user_id=$1 AND m.zone_id=$2 AND m.operator_account_id=$3 AND m.status='active'`, user, zone, account).Scan(&existing, &zoneType); err != nil {
			return request, err
		}
		if existing != membershipType && !(existing == MembershipTypeResident && membershipType == MembershipTypeNonResident) {
			return request, ErrMembershipLinked
		}
		request = JoinRequest{ZoneID: zone, ZoneType: zoneType, Status: "approved", ApprovalMode: "admin_review", MembershipType: existing}
	}
	if request.Status != "pending" && request.Status != "approved" {
		return request, ErrJoinExists
	}
	a := unitDirectoryActor{account: account, owner: owner, zone: zone, user: user}
	if err = lockUnitDirectory(ctx, tx, a); err != nil {
		return request, err
	}
	request.Workflows, err = s.submitUnitSelection(ctx, tx, a, selection, request.Status == "pending")
	if err == nil && selection.RequestZoneAdmin {
		if account != owner {
			return request, ErrWorkIneligible
		}
		admin, adminErr := s.submitZoneAdminWorkflow(ctx, tx, owner, zone, user, selection.RequestID+":zone-admin-appointment", request.Status == "pending")
		if adminErr != nil {
			return request, adminErr
		}
		request.Workflows = append(request.Workflows, workflowView(admin))
	}

	if err != nil {
		return request, err
	}
	return request, tx.Commit()
}

type onboardingAssociationStore interface {
	CreateZoneJoinSelection(context.Context, string, string, string, string, float64, float64, time.Time, AssociationSelection) (JoinRequest, error)
}

func (s *PostgresStore) RequestUnitSelection(ctx context.Context, account, owner, zone, user string, selection AssociationSelection) ([]WorkflowView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	a := unitDirectoryActor{account: account, owner: owner, zone: zone, user: user}
	if err = lockUnitDirectory(ctx, tx, a); err != nil {
		return nil, err
	}
	workflows, err := s.submitUnitSelection(ctx, tx, a, selection, false)
	if err != nil {
		return nil, err
	}
	return workflows, tx.Commit()
}
