package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"appliance-code/services/controlplane/internal/storage"
)

// OperatorUserStore is the SQL-backed storage.OperatorUserStore for central
// control-plane logins. Business operator accounts live in operator_accounts.go.
type OperatorUserStore struct {
	db *DB
}

// NewOperatorUserStore returns a OperatorUserStore backed by db.
func NewOperatorUserStore(db *DB) *OperatorUserStore {
	return &OperatorUserStore{db: db}
}

func (s *OperatorUserStore) Create(ctx context.Context, u storage.OperatorUser) error {
	now := time.Now().UTC()
	if u.CreatedAt.IsZero() {
		u.CreatedAt = now
	}
	if u.UpdatedAt.IsZero() {
		u.UpdatedAt = now
	}
	if u.CredentialVersion == 0 {
		u.CredentialVersion = 1
	}
	_, err := s.db.q(ctx).ExecContext(ctx, `
		INSERT INTO control_plane_users (id, username, display_name, state, credential_version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Username, u.DisplayName, string(u.State), u.CredentialVersion,
		u.CreatedAt.Format(time.RFC3339Nano), u.UpdatedAt.Format(time.RFC3339Nano),
	)
	if isUniqueConstraintErr(err) {
		return storage.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("sqlite: creating operator %s: %w", u.Username, err)
	}
	return nil
}

func scanOperatorUser(row interface {
	Scan(dest ...any) error
}) (storage.OperatorUser, error) {
	var (
		u                    storage.OperatorUser
		state                string
		createdAt, updatedAt string
	)
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &state, &u.CredentialVersion, &createdAt, &updatedAt); err != nil {
		return storage.OperatorUser{}, err
	}
	u.State = storage.OperatorUserState(state)
	var err error
	if u.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return storage.OperatorUser{}, err
	}
	if u.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
		return storage.OperatorUser{}, err
	}
	return u, nil
}

const selectOperatorColumns = `id, username, display_name, state, credential_version, created_at, updated_at`

func (s *OperatorUserStore) Get(ctx context.Context, id string) (storage.OperatorUser, error) {
	row := s.db.q(ctx).QueryRowContext(ctx, `SELECT `+selectOperatorColumns+` FROM control_plane_users WHERE id = ?`, id)
	u, err := scanOperatorUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return storage.OperatorUser{}, storage.ErrNotFound
	}
	if err != nil {
		return storage.OperatorUser{}, fmt.Errorf("sqlite: getting operator %s: %w", id, err)
	}
	return u, nil
}

func (s *OperatorUserStore) GetByUsername(ctx context.Context, username string) (storage.OperatorUser, error) {
	row := s.db.q(ctx).QueryRowContext(ctx, `SELECT `+selectOperatorColumns+` FROM control_plane_users WHERE username = ?`, username)
	u, err := scanOperatorUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return storage.OperatorUser{}, storage.ErrNotFound
	}
	if err != nil {
		return storage.OperatorUser{}, fmt.Errorf("sqlite: getting operator by username %s: %w", username, err)
	}
	return u, nil
}

func (s *OperatorUserStore) List(ctx context.Context) ([]storage.OperatorUser, error) {
	rows, err := s.db.q(ctx).QueryContext(ctx, `SELECT `+selectOperatorColumns+` FROM control_plane_users ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: listing operators: %w", err)
	}
	defer rows.Close()

	var operators []storage.OperatorUser
	for rows.Next() {
		u, err := scanOperatorUser(rows)
		if err != nil {
			return nil, fmt.Errorf("sqlite: scanning operator row: %w", err)
		}
		operators = append(operators, u)
	}
	return operators, rows.Err()
}

func (s *OperatorUserStore) UpdateDisplayName(ctx context.Context, id, displayName string) error {
	return s.exec1(ctx, `UPDATE control_plane_users SET display_name = ?, updated_at = ? WHERE id = ?`,
		displayName, time.Now().UTC().Format(time.RFC3339Nano), id)
}

func (s *OperatorUserStore) SetState(ctx context.Context, id string, state storage.OperatorUserState) error {
	return s.exec1(ctx, `UPDATE control_plane_users SET state = ?, updated_at = ? WHERE id = ?`,
		string(state), time.Now().UTC().Format(time.RFC3339Nano), id)
}

func (s *OperatorUserStore) BumpCredentialVersion(ctx context.Context, id string) error {
	return s.exec1(ctx, `UPDATE control_plane_users SET credential_version = credential_version + 1, updated_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339Nano), id)
}

func (s *OperatorUserStore) exec1(ctx context.Context, query string, args ...any) error {
	res, err := s.db.q(ctx).ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: checking update result: %w", err)
	}
	if n == 0 {
		return storage.ErrNotFound
	}
	return nil
}

// CountEnabledAdministrators counts active operator users holding adminRoleID.
func (s *OperatorUserStore) CountEnabledAdministrators(ctx context.Context, adminRoleID string) (int, error) {
	row := s.db.q(ctx).QueryRowContext(ctx, `
		SELECT COUNT(*) FROM control_plane_users u
		JOIN operator_roles ur ON ur.operator_user_id = u.id
		WHERE ur.role_id = ? AND u.state = ?`, adminRoleID, string(storage.OperatorUserStateActive))
	var n int
	if err := row.Scan(&n); err != nil {
		return 0, fmt.Errorf("sqlite: counting enabled administrators: %w", err)
	}
	return n, nil
}

func (s *OperatorUserStore) SetPassword(ctx context.Context, cred storage.PasswordCredential) error {
	now := time.Now().UTC()
	if cred.UpdatedAt.IsZero() {
		cred.UpdatedAt = now
	}
	_, err := s.db.q(ctx).ExecContext(ctx, `
		INSERT INTO password_credentials (operator_user_id, algorithm, params, salt, hash, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (operator_user_id) DO UPDATE SET
			algorithm = excluded.algorithm,
			params = excluded.params,
			salt = excluded.salt,
			hash = excluded.hash,
			updated_at = excluded.updated_at`,
		cred.OperatorUserID, cred.Algorithm, cred.Params, cred.Salt, cred.Hash, cred.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("sqlite: setting password for operator %s: %w", cred.OperatorUserID, err)
	}
	return nil
}

func (s *OperatorUserStore) GetPasswordCredential(ctx context.Context, operatorUserID string) (storage.PasswordCredential, error) {
	row := s.db.q(ctx).QueryRowContext(ctx, `
		SELECT operator_user_id, algorithm, params, salt, hash, updated_at
		FROM password_credentials WHERE operator_user_id = ?`, operatorUserID)

	var (
		cred      storage.PasswordCredential
		updatedAt string
	)
	if err := row.Scan(&cred.OperatorUserID, &cred.Algorithm, &cred.Params, &cred.Salt, &cred.Hash, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return storage.PasswordCredential{}, storage.ErrNotFound
		}
		return storage.PasswordCredential{}, fmt.Errorf("sqlite: getting password credential for operator %s: %w", operatorUserID, err)
	}
	var err error
	if cred.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
		return storage.PasswordCredential{}, err
	}
	return cred, nil
}

func (s *OperatorUserStore) CreatePasswordReset(ctx context.Context, cred storage.PasswordResetCredential) error {
	_, err := s.db.q(ctx).ExecContext(ctx, `
		INSERT INTO password_reset_credentials (id, operator_user_id, lookup_id, digest, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		cred.ID, cred.OperatorUserID, cred.LookupID, cred.Digest,
		cred.CreatedAt.Format(time.RFC3339Nano), cred.ExpiresAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("sqlite: creating password reset for operator %s: %w", cred.OperatorUserID, err)
	}
	return nil
}

func (s *OperatorUserStore) GetPasswordResetByLookupID(ctx context.Context, lookupID string) (storage.PasswordResetCredential, error) {
	row := s.db.q(ctx).QueryRowContext(ctx, `
		SELECT id, operator_user_id, lookup_id, digest, created_at, expires_at, used_at
		FROM password_reset_credentials WHERE lookup_id = ?`, lookupID)

	var (
		cred                 storage.PasswordResetCredential
		createdAt, expiresAt string
		usedAt               sql.NullString
	)
	if err := row.Scan(&cred.ID, &cred.OperatorUserID, &cred.LookupID, &cred.Digest, &createdAt, &expiresAt, &usedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return storage.PasswordResetCredential{}, storage.ErrNotFound
		}
		return storage.PasswordResetCredential{}, fmt.Errorf("sqlite: getting password reset %s: %w", lookupID, err)
	}
	var err error
	if cred.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return storage.PasswordResetCredential{}, err
	}
	if cred.ExpiresAt, err = time.Parse(time.RFC3339Nano, expiresAt); err != nil {
		return storage.PasswordResetCredential{}, err
	}
	if usedAt.Valid {
		t, err := time.Parse(time.RFC3339Nano, usedAt.String)
		if err != nil {
			return storage.PasswordResetCredential{}, err
		}
		cred.UsedAt = &t
	}
	return cred, nil
}

func (s *OperatorUserStore) MarkPasswordResetUsed(ctx context.Context, id string) error {
	return s.exec1(ctx, `UPDATE password_reset_credentials SET used_at = ? WHERE id = ? AND used_at IS NULL`,
		time.Now().UTC().Format(time.RFC3339Nano), id)
}

func isUniqueConstraintErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
