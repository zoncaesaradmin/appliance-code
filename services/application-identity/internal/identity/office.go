package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
	AppointOfficeMember(context.Context, string, string, string, string, string) error
}

func (s *PostgresStore) ListOfficeAssignments(ctx context.Context, account, user string) ([]officeAssignment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.zonity_id, a.role
		FROM identity_office_assignments a
		JOIN identity_work_enrollments w ON w.user_id=a.user_id AND w.work_type='office'
		JOIN identity_operator_accounts o ON o.id=a.operator_account_id AND o.status='active'
		JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state <> 'suspended'
		WHERE a.operator_account_id=$1 AND a.user_id=$2 AND (a.role='staff' OR EXISTS (
			SELECT 1 FROM identity_zone_memberships m WHERE m.operator_account_id=a.operator_account_id
			AND m.zone_id=a.zonity_id AND m.user_id=a.user_id AND m.status='active'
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

func (s *PostgresStore) OfficeExists(ctx context.Context, account, zone string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM identity_offices WHERE operator_account_id=$1 AND zonity_id=$2
	)`, account, zone).Scan(&exists)
	return exists, err
}

// AppointOfficeMember records the request, automatic decision and resulting
// grant together. A blank phone means the verified member requests setup.
func (s *PostgresStore) AppointOfficeMember(ctx context.Context, account, zone, requester, phone, role string) error {
	first := phone == ""
	if (first && role != "admin") || (role != "admin" && role != "staff") {
		return ErrWorkIneligible
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Serialize Office actions even before the first Office record exists.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "office:"+zone); err != nil {
		return err
	}
	var ownedZone string
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM identity_zones WHERE id=$1 AND operator_account_id=$2`, zone, account).Scan(&ownedZone)
	if errors.Is(err, sql.ErrNoRows) {
		return errOwnedZonityNotFound
	}
	if err != nil {
		return err
	}
	candidate := requester
	if !first {
		if err := checkActiveOfficeAdmin(ctx, tx, account, zone, requester); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `
			SELECT id FROM identity_users WHERE phone=$1 AND onboarding_state <> 'suspended'`, phone).Scan(&candidate)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrWorkIneligible
		}
		if err != nil {
			return err
		}
		if candidate == requester {
			return ErrWorkIneligible
		}
	}

	// Take the identity lock before checking the membership row to preserve the
	// same lock order used by membership writes.
	if err := enrollWork(ctx, tx, candidate, WorkOffice); err != nil {
		return err
	}
	if role == "admin" {
		var requiredType MembershipType
		if first {
			requiredType = MembershipTypeResident
		}
		if err := requireOfficeMembership(ctx, tx, account, zone, candidate, requiredType); err != nil {
			return err
		}
	}
	if first {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO identity_offices(operator_account_id, zonity_id) VALUES ($1,$2)
			ON CONFLICT DO NOTHING`, account, zone)
		if err != nil {
			return err
		}
		if rows, err := result.RowsAffected(); err != nil {
			return err
		} else if rows == 0 {
			// A duplicate of the founding request succeeds, but a different
			// member needs a nomination from an existing Admin.
			var previous string
			err := tx.QueryRowContext(ctx, `
				SELECT user_id FROM identity_office_appointments
				WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3
				  AND role='admin' AND requested_by_user_id=$3`, account, zone, candidate).Scan(&previous)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrOfficeExists
			}
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO identity_office_assignments(operator_account_id,zonity_id,user_id,role)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (operator_account_id,zonity_id,user_id) DO UPDATE SET role=EXCLUDED.role
		WHERE identity_office_assignments.role='staff' AND EXCLUDED.role='admin'`, account, zone, candidate, role); err != nil {
		return fmt.Errorf("save Office assignment: %w", err)
	}
	policy := "operator-auto-approval"
	if role == "staff" {
		policy = "office-admin-invitation"
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO identity_office_appointments(operator_account_id,zonity_id,user_id,role,requested_by_user_id,policy,decision)
		SELECT $1,$2,$3,$4,$5,$6,'approved' FROM identity_office_assignments
		WHERE operator_account_id=$1 AND zonity_id=$2 AND user_id=$3 AND role=$4
		ON CONFLICT DO NOTHING`, account, zone, candidate, role, requester, policy); err != nil {
		return fmt.Errorf("record Office appointment: %w", err)
	}
	return tx.Commit()
}

func checkActiveOfficeAdmin(ctx context.Context, tx *sql.Tx, account, zone, user string) error {
	var admin string
	err := tx.QueryRowContext(ctx, `
		SELECT a.user_id FROM identity_office_assignments a
		JOIN identity_work_enrollments w ON w.user_id=a.user_id AND w.work_type='office'
		JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state <> 'suspended'
		WHERE a.operator_account_id=$1 AND a.zonity_id=$2 AND a.user_id=$3 AND a.role='admin'`, account, zone, user).Scan(&admin)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrWorkIneligible
	}
	if err != nil {
		return err
	}
	return requireOfficeMembership(ctx, tx, account, zone, user, "")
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
