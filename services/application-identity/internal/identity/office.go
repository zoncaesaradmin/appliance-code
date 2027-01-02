package identity

import (
	"appliance-code/sdk/golang/approval"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

type officeAssignment struct {
	ZonityID string `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
}

type officeStore interface {
	workEnrollmentStore
	ListOfficeAssignments(context.Context, string, string) ([]officeAssignment, error)
	OfficeExists(context.Context, string, string) (bool, error)
	AppointOfficeMember(context.Context, string, string, string, string, string) (string, error)
	ListOfficeRequests(context.Context, string, string) ([]officeRequest, error)
}

func (s *PostgresStore) ListOfficeAssignments(ctx context.Context, account, user string) ([]officeAssignment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.zonity_id, a.role
		FROM identity_office_assignments a
		JOIN identity_work_enrollments w ON w.user_id=a.user_id AND w.work_type='office'
		JOIN identity_operator_accounts o ON o.id=a.operator_account_id AND o.status='active'
		JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state <> 'suspended'
		WHERE a.operator_account_id=$1 AND a.user_id=$2 AND a.active AND (a.role='staff' OR EXISTS (
			SELECT 1 FROM identity_zone_memberships m WHERE m.operator_account_id=a.operator_account_id
			AND m.zone_id=a.zonity_id AND m.user_id=a.user_id AND m.status='active' AND m.membership_type='resident'
		))
		ORDER BY a.zonity_id`, account, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	assignments := []officeAssignment{}
	for rows.Next() {
		var item officeAssignment
		if err := rows.Scan(&item.ZonityID, &item.Role); err != nil {
			return nil, err
		}
		assignments = append(assignments, item)
	}
	return assignments, rows.Err()
}

// A team without an eligible active Admin is available for recovery requests.
func (s *PostgresStore) OfficeExists(ctx context.Context, account, zone string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, activeOfficeAdminSQL, account, zone).Scan(&exists)
	return exists, err
}

const activeOfficeAdminSQL = `SELECT EXISTS(SELECT 1 FROM identity_office_assignments a
 JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
 JOIN identity_work_enrollments w ON w.user_id=a.user_id AND w.work_type='office'
 JOIN identity_zone_memberships m ON m.operator_account_id=a.operator_account_id AND m.zone_id=a.zonity_id AND m.user_id=a.user_id AND m.status='active' AND m.membership_type='resident'
 WHERE a.operator_account_id=$1 AND a.zonity_id=$2 AND a.role='admin' AND a.active)`

func lockOffice(ctx context.Context, tx *sql.Tx, account, zone string) error {
	var owned string
	err := tx.QueryRowContext(ctx, `SELECT id FROM identity_zones WHERE id=$1 AND operator_account_id=$2 FOR UPDATE`, zone, account).Scan(&owned)
	if errors.Is(err, sql.ErrNoRows) {
		return errOwnedZonityNotFound
	}
	return err
}

func officeCandidate(ctx context.Context, tx *sql.Tx, phone string) (string, error) {
	var candidate string
	err := tx.QueryRowContext(ctx, `SELECT id FROM identity_users WHERE phone=$1 AND onboarding_state<>'suspended'`, phone).Scan(&candidate)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrWorkIneligible
	}
	return candidate, err
}

func checkOfficeCandidate(ctx context.Context, tx *sql.Tx, account, zone, user, role string, grant bool) error {
	if grant {
		if err := enrollWork(ctx, tx, user, WorkOffice); err != nil {
			return err
		}
	} else {
		var work string
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(w.work_type,'') FROM identity_users u LEFT JOIN identity_work_enrollments w ON w.user_id=u.id WHERE u.id=$1 AND u.onboarding_state<>'suspended'`, user).Scan(&work)
		if err != nil {
			return err
		}
		if work != "" && work != WorkOffice {
			return ErrWorkTypeConflict
		}
	}
	if role == "admin" {
		return requireOfficeMembership(ctx, tx, account, zone, user, MembershipTypeResident)
	}
	return nil
}

func grantOffice(ctx context.Context, tx *sql.Tx, account, zone, user, role string) error {
	if err := checkOfficeCandidate(ctx, tx, account, zone, user, role, true); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO identity_offices(operator_account_id,zonity_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, account, zone); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO identity_office_assignments(operator_account_id,zonity_id,user_id,role,active) VALUES($1,$2,$3,$4,true)
 ON CONFLICT(operator_account_id,zonity_id,user_id) DO UPDATE SET role=EXCLUDED.role,active=true WHERE NOT identity_office_assignments.active OR identity_office_assignments.role='staff' OR EXCLUDED.role='admin'`, account, zone, user, role)
	return err
}

func recordOfficeDecision(ctx context.Context, tx *sql.Tx, account, zone, user, role, actor, audience, status string) error {
	if status == "pending" {
		_, err := tx.ExecContext(ctx, `INSERT INTO identity_office_decisions(id,operator_account_id,zonity_id,user_id,role,requester_id,requester_audience,status) VALUES($1,$2,$3,$4,$5,$6,$7,'pending') ON CONFLICT(operator_account_id,zonity_id,user_id,role) WHERE status='pending' DO NOTHING`, rand.Text(), account, zone, user, role, actor, audience)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO identity_office_decisions(id,operator_account_id,zonity_id,user_id,role,requester_id,requester_audience,status,decided_by,decided_audience,decided_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$6,$7,now())`, rand.Text(), account, zone, user, role, actor, audience, status)
	return err
}

// A member's own Admin request uses the shared policy and scoped review
// lifecycle. Existing nomination and Staff entry points remain available.
func (s *PostgresStore) AppointOfficeMember(ctx context.Context, account, zone, requester, phone, role string) (string, error) {
	first := phone == ""
	if (first && role != "admin") || (role != "admin" && role != "staff") {
		return "", ErrWorkIneligible
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err = lockOffice(ctx, tx, account, zone); err != nil {
		return "", err
	}
	if first {
		if err = checkOfficeCandidate(ctx, tx, account, zone, requester, "admin", false); err != nil {
			return "", err
		}
		var activeAdmin bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_office_assignments WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3 AND active AND role='admin')`, account, zone, requester).Scan(&activeAdmin); err != nil {
			return "", err
		}
		if activeAdmin {
			return "approved", nil
		}
		w, err := s.submitZoneAdminWorkflow(ctx, tx, account, zone, requester, rand.Text(), false)
		if err != nil {
			return "", err
		}
		return string(w.Status), tx.Commit()
	}
	if err = checkActiveOfficeAdmin(ctx, tx, account, zone, requester); err != nil {
		return "", err
	}
	candidate, err := officeCandidate(ctx, tx, phone)
	if err != nil {
		return "", err
	}
	if candidate == requester {
		return "", ErrWorkIneligible
	}
	if err = checkOfficeCandidate(ctx, tx, account, zone, candidate, role, false); err != nil {
		return "", err
	}
	var activeRole string
	err = tx.QueryRowContext(ctx, `SELECT role FROM identity_office_assignments WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3 AND active`, account, zone, candidate).Scan(&activeRole)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if activeRole == "admin" || activeRole == role {
		return "approved", nil
	}
	kind := "zone-admin-appointment"
	if role == "staff" {
		kind = "zone-staff-appointment"
	}
	w, err := s.submitZoneAction(ctx, tx, approval.Scope{AccountID: account, Kind: "zonity", ID: zone}, requester, candidate, rand.Text(), kind, zoneJoinPayload{MemberAccount: account, MembershipType: MembershipTypeResident}, role == "admin")
	if err != nil {
		return "", err
	}
	status := string(w.Status)
	if w.Activation == approval.ActivationWaiting {
		status = "pending"
	}
	return status, tx.Commit()
}

func checkActiveOfficeAdmin(ctx context.Context, tx *sql.Tx, account, zone, user string) error {
	var admin string
	err := tx.QueryRowContext(ctx, `
		SELECT a.user_id FROM identity_office_assignments a
		JOIN identity_work_enrollments w ON w.user_id=a.user_id AND w.work_type='office'
		JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state <> 'suspended'
        JOIN identity_zone_memberships m ON m.user_id=a.user_id AND m.operator_account_id=a.operator_account_id AND m.zone_id=a.zonity_id AND m.status='active' AND m.membership_type='resident'
		WHERE a.operator_account_id=$1 AND a.zonity_id=$2 AND a.user_id=$3 AND a.role='admin' AND a.active`, account, zone, user).Scan(&admin)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrWorkIneligible
	}
	if err != nil {
		return err
	}
	return nil
}

func requireOfficeMembership(ctx context.Context, tx *sql.Tx, account, zone, user string, requiredType MembershipType) error {
	var member string
	err := tx.QueryRowContext(ctx, `
		SELECT user_id FROM identity_zone_memberships
		WHERE operator_account_id=$1 AND zone_id=$2 AND user_id=$3 AND status='active'
		  AND ($4 = '' OR membership_type = $4)
		FOR SHARE`, account, zone, user, requiredType).Scan(&member)
	if errors.Is(err, sql.ErrNoRows) {
		if requiredType == MembershipTypeResident {
			return errResidentMembershipNeeded
		}
		return errZonityMembershipNeeded
	}
	return err
}
