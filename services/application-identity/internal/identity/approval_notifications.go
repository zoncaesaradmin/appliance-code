package identity

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"appliance-code/sdk/golang/approval"
)

// ApprovalNotificationSchema stores one durable inbox entry per event and
// recipient identity in its account. The approval_events row remains the
// authoritative immutable decision snapshot. Role flags record why a user
// received the event, and are reauthorized when reading the inbox.
const ApprovalNotificationSchema = `
CREATE TABLE IF NOT EXISTS identity_approval_notifications (
    event_id text NOT NULL REFERENCES approval_events(id),
    recipient_id text NOT NULL REFERENCES identity_users(id),
    recipient_account_id text NOT NULL REFERENCES identity_operator_accounts(id),
    owner_account_id text NOT NULL,
    zone_id text NOT NULL,
    unit_id text NOT NULL,
    personal boolean NOT NULL,
    office_admin boolean NOT NULL,
    unit_admin boolean NOT NULL,
    unit_owner boolean NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (event_id,recipient_id,recipient_account_id)
);
CREATE INDEX IF NOT EXISTS identity_approval_notifications_inbox_idx ON identity_approval_notifications
 (recipient_account_id,recipient_id,owner_account_id,zone_id,created_at DESC);
`

// ApprovalNotification exposes the decision outcome. Owner-only notices
// deliberately omit the other member's identity and request identifier.
// Unit Admin concern notices also use that restricted projection because
// the referred workflow may be a private ownership issue.
type ApprovalNotification struct {
	ID         string              `json:"id"`
	WorkflowID string              `json:"workflow_id,omitempty"`
	Kind       string              `json:"kind"`
	Scope      string              `json:"scope"`
	UnitID     string              `json:"unit_id,omitempty"`
	TargetID   string              `json:"target_id,omitempty"`
	Status     approval.Status     `json:"status"`
	Activation approval.Activation `json:"activation"`
	Version    int64               `json:"version"`
	CreatedAt  time.Time           `json:"created_at"`
}

func notificationID(eventID, user, account string) string {
	sum := sha256.Sum256([]byte(eventID + "\x00" + user + "\x00" + account))
	return hex.EncodeToString(sum[:])
}

// These recipient relations use the same live membership and role
// prerequisites as the scoped workflows. A suspended owner remains an
// established ownership fact but cannot receive or read notifications.
const approvalRecipientCTEs = `
 WITH office_admins AS (
    SELECT a.user_id, a.operator_account_id
    FROM identity_office_assignments a
    JOIN identity_work_enrollments e ON e.user_id=a.user_id AND e.work_type='office'
    JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zonity_id AND m.user_id=a.user_id AND m.status='active' AND m.membership_type='resident'
    JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
    WHERE a.operator_account_id=$1 AND a.zonity_id=$2 AND a.role='admin' AND a.active
 ),
 unit_admins AS (
    SELECT a.user_id,o.operator_account_id,a.unit_id
    FROM identity_unit_admin_assignments a
    JOIN identity_unit_associations o ON o.owner_account_id=a.owner_account_id AND o.zone_id=a.zone_id AND o.unit_id=a.unit_id AND o.user_id=a.user_id AND o.relationship='occupancy' AND o.active
    JOIN identity_zone_memberships m ON m.operator_account_id=o.operator_account_id AND m.zone_id=o.zone_id AND m.user_id=o.user_id AND m.status='active' AND m.membership_type='resident'
    JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
    WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.active
    AND EXISTS (SELECT 1 FROM identity_unit_associations own WHERE own.owner_account_id=a.owner_account_id AND own.zone_id=a.zone_id AND own.unit_id=a.unit_id AND own.relationship='ownership' AND own.active)
 ),
 unit_owners AS (
    SELECT a.user_id,a.operator_account_id,a.unit_id
    FROM identity_unit_associations a
    JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zone_id AND m.user_id=a.user_id AND m.status='active'
    JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
    WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.relationship='ownership' AND a.active
 )
`

func isUnitOccupancyNotification(kind string) bool {
	return kind == unitMembershipKind || strings.HasPrefix(kind, unitMembershipKind+"-")
}

func isUnitOwnershipNotification(kind string) bool {
	return kind == unitOwnershipKind || strings.HasPrefix(kind, "unit-ownership-")
}

func isUnitAdminNotification(kind string) bool {
	return strings.HasPrefix(kind, "unit-admin-")
}

// deliverApprovalNotifications projects a committed event into the inbox in
// the same transaction as its DBOS processing marker. Retrying that event is
// safe because the recipient key includes the immutable event version.
// A missing team is not a delivery failure; the next eligible admin can
// review the durable workflow history through the existing scoped endpoint.
// A requester acting on behalf of a different target receives the same role-
// scoped notice as the other eligible admins. Operator/system actors do not
// acquire a customer inbox entry by virtue of creating a workflow.
func (s *PostgresStore) deliverApprovalNotifications(ctx context.Context, tx *sql.Tx, eventID string, w approval.Workflow) error {
	var zone, unit string
	switch w.Scope.Kind {
	case "zonity":
		zone = w.Scope.ID
	case "unit":
		zone, unit = w.Scope.ParentID, w.Scope.ID
	default:
		return nil
	}
	var payload struct {
		MemberAccount string `json:"member_account"`
	}
	if err := json.Unmarshal(w.Payload, &payload); err != nil {
		return fmt.Errorf("decode approval notification account: %w", err)
	}

	notifyUnitAdmins := unit != "" && (isUnitOccupancyNotification(w.Kind) || isUnitAdminNotification(w.Kind) || w.Kind == unitConcernKind)
	notifyUnitOwners := unit != "" && (isUnitOccupancyNotification(w.Kind) || isUnitOwnershipNotification(w.Kind) || w.Kind == unitConcernKind)
	_, err := tx.ExecContext(ctx, approvalRecipientCTEs+`,
 recipients AS (
    SELECT $4::text AS user_id,$5::text AS operator_account_id,true AS personal,false AS office_admin,false AS unit_admin,false AS unit_owner
    WHERE $5<>''
    UNION ALL
    SELECT user_id,operator_account_id,false,true,false,false FROM office_admins
    UNION ALL
    SELECT user_id,operator_account_id,false,false,true,false FROM unit_admins WHERE unit_id=$3 AND $6
    UNION ALL
    SELECT user_id,operator_account_id,false,false,false,true FROM unit_owners WHERE unit_id=$3 AND $7
 )
 INSERT INTO identity_approval_notifications(event_id,recipient_id,recipient_account_id,owner_account_id,zone_id,unit_id,personal,office_admin,unit_admin,unit_owner,created_at)
 SELECT e.id,r.user_id,r.operator_account_id,$1,$2,$3,bool_or(r.personal),bool_or(r.office_admin),bool_or(r.unit_admin),bool_or(r.unit_owner),e.created_at
 FROM recipients r
 JOIN identity_users u ON u.id=r.user_id AND u.onboarding_state<>'suspended'
 JOIN identity_operator_accounts a ON a.id=r.operator_account_id AND a.status='active'
 JOIN identity_zones z ON z.id=$2 AND z.operator_account_id=$1
 JOIN approval_events e ON e.id=$8 AND e.workflow_id=$9 AND e.version=$10
 GROUP BY e.id,r.user_id,r.operator_account_id,e.created_at
 ON CONFLICT(event_id,recipient_id,recipient_account_id) DO NOTHING`,
		w.Scope.AccountID, zone, unit, w.TargetID, payload.MemberAccount, notifyUnitAdmins, notifyUnitOwners, eventID, w.ID, w.Version)
	return err
}

// ListApprovalNotifications only returns entries for the authenticated user's
// account and the canonical owning Zonity. The provider workspace requires a
// currently eligible parent Admin, while the customer workspace is limited to
// own workflow receipts and current unit-specific roles. Losing a role does
// not erase the audit history, but immediately removes its inbox visibility.
func (s *PostgresStore) ListApprovalNotifications(ctx context.Context, account, owner, zone, user string, parent bool) ([]ApprovalNotification, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var active bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_users u,identity_operator_accounts a,identity_zones z
 WHERE u.id=$1 AND u.onboarding_state<>'suspended' AND a.id=$2 AND a.status='active' AND z.id=$3 AND z.operator_account_id=$4)`, user, account, zone, owner).Scan(&active); err != nil {
		return nil, err
	}
	if !active {
		return nil, ErrWorkIneligible
	}
	if parent {
		if account != owner {
			return nil, ErrWorkIneligible
		}
		// The requester's current authority is checked without row locks
		// because inbox reads use a read-only transaction.
		if err = tx.QueryRowContext(ctx, approvalRecipientCTEs+` SELECT EXISTS(SELECT 1 FROM office_admins WHERE user_id=$3)`, owner, zone, user).Scan(&active); err != nil {
			return nil, err
		}
		if !active {
			return nil, ErrWorkIneligible
		}
	}

	rows, err := tx.QueryContext(ctx, approvalRecipientCTEs+`,
 visible AS (
    SELECT n.event_id,e.body,n.created_at,e.workflow_id,e.version,n.personal AND NOT $5 AS personal,
    n.office_admin AND $5 AS office_visible,
    n.unit_admin AND NOT $5 AND EXISTS(SELECT 1 FROM unit_admins a WHERE a.user_id=$3 AND a.operator_account_id=$4 AND a.unit_id=n.unit_id) AS unit_visible,
    n.unit_owner AND NOT $5 AND EXISTS(SELECT 1 FROM unit_owners o WHERE o.user_id=$3 AND o.operator_account_id=$4 AND o.unit_id=n.unit_id) AS owner_visible
    FROM identity_approval_notifications n
    JOIN approval_events e ON e.id=n.event_id
    WHERE n.owner_account_id=$1 AND n.zone_id=$2 AND n.recipient_id=$3 AND n.recipient_account_id=$4
 )
 SELECT event_id,body,created_at,personal,office_visible OR (unit_visible AND body->>'kind'<>'unit-association-concern')
 FROM visible
 WHERE personal OR office_visible OR unit_visible OR owner_visible
 ORDER BY created_at DESC,workflow_id DESC,version DESC LIMIT 200`, owner, zone, user, account, parent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]ApprovalNotification, 0)
	for rows.Next() {
		var eventID string
		var body []byte
		var createdAt time.Time
		var personal, admin bool
		if err := rows.Scan(&eventID, &body, &createdAt, &personal, &admin); err != nil {
			return nil, err
		}
		var w approval.Workflow
		if err := json.Unmarshal(body, &w); err != nil {
			return nil, fmt.Errorf("decode approval notification: %w", err)
		}
		n := ApprovalNotification{
			ID: notificationID(eventID, user, account), Kind: w.Kind, Scope: w.Scope.Kind,
			Status: w.Status, Activation: w.Activation, Version: w.Version, CreatedAt: createdAt,
		}
		if w.Scope.Kind == "unit" {
			n.UnitID = w.Scope.ID
		}
		if personal || admin {
			n.WorkflowID = w.ID
		}
		if w.TargetID == user || admin {
			n.TargetID = w.TargetID
		}
		result = append(result, n)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
