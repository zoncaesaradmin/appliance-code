package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	WorkOffice   = "office"
	WorkProvider = "service-provider"
)

// WorkSchema is owned by Application Identity. All work grants reference one
// normalized-phone identity, including grants in different operator accounts.
const WorkSchema = `
CREATE TABLE IF NOT EXISTS identity_work_enrollments (
	user_id text PRIMARY KEY REFERENCES identity_users(id),
	work_type text NOT NULL CHECK (work_type IN ('office', 'service-provider')),
	enrolled_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS identity_offices (
	operator_account_id text NOT NULL REFERENCES identity_operator_accounts(id),
	zonity_id text NOT NULL REFERENCES identity_zones(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (operator_account_id, zonity_id)
);
CREATE TABLE IF NOT EXISTS identity_office_assignments (
	operator_account_id text NOT NULL,
	zonity_id text NOT NULL,
	user_id text NOT NULL REFERENCES identity_work_enrollments(user_id),
	role text NOT NULL CHECK (role IN ('admin', 'staff')),
	PRIMARY KEY (operator_account_id, zonity_id, user_id),
	FOREIGN KEY (operator_account_id, zonity_id) REFERENCES identity_offices(operator_account_id, zonity_id)
);
CREATE INDEX IF NOT EXISTS identity_office_assignments_user_idx ON identity_office_assignments(user_id, operator_account_id);
CREATE TABLE IF NOT EXISTS identity_office_appointments (
	operator_account_id text NOT NULL,
	zonity_id text NOT NULL,
	user_id text NOT NULL,
	role text NOT NULL CHECK (role IN ('admin', 'staff')),
	requested_by_user_id text NOT NULL REFERENCES identity_users(id),
	policy text NOT NULL CHECK (policy IN ('operator-auto-approval', 'office-admin-invitation')),
	decision text NOT NULL CHECK (decision = 'approved'),
	requested_at timestamptz NOT NULL DEFAULT now(),
	decided_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (operator_account_id, zonity_id, user_id, role),
	FOREIGN KEY (operator_account_id, zonity_id, user_id) REFERENCES identity_office_assignments(operator_account_id, zonity_id, user_id)
);
`

var (
	ErrWorkTypeConflict = errors.New("this number is already registered for another work type")
	ErrWorkIneligible   = errors.New("this number is unavailable for work enrollment")
	ErrOfficeExists     = errors.New("this Zonity Admin Team already has an administrator")
)

type workEnrollmentStore interface {
	WorkType(context.Context, string) (string, error)
	EnrollProvider(context.Context, string) error
}

func (s *PostgresStore) WorkType(ctx context.Context, user string) (string, error) {
	var workType string
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(w.work_type, '') FROM identity_users u
		LEFT JOIN identity_work_enrollments w ON w.user_id=u.id
		WHERE u.id=$1 AND u.onboarding_state <> 'suspended'`, user).Scan(&workType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrWorkIneligible
	}
	return workType, err
}

func (s *PostgresStore) EnrollProvider(ctx context.Context, user string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := enrollWork(ctx, tx, user, WorkProvider); err != nil {
		return err
	}
	return tx.Commit()
}

func enrollWork(ctx context.Context, tx *sql.Tx, user, workType string) error {
	var id string
	// Lock the verified identity even when no enrollment exists yet. A retry
	// with the same work type converges, including after a lost HTTP response.
	err := tx.QueryRowContext(ctx, `SELECT id FROM identity_users
		WHERE id=$1 AND onboarding_state <> 'suspended' FOR NO KEY UPDATE`, user).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrWorkIneligible
	}
	if err != nil {
		return fmt.Errorf("lock work identity: %w", err)
	}
	var enrolled string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO identity_work_enrollments(user_id, work_type) VALUES ($1,$2)
		ON CONFLICT (user_id) DO UPDATE SET work_type=identity_work_enrollments.work_type
		RETURNING work_type`, user, workType).Scan(&enrolled)
	if err == nil && enrolled != workType {
		return ErrWorkTypeConflict
	}
	return err
}
