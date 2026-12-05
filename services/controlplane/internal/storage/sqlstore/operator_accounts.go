package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"appliance-code/services/controlplane/internal/storage"
)

var operatorAccountIDPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]{1,62}$`)

// OperatorAccountStore is the SQL-backed store for business operator
// accounts and their staff memberships.
type OperatorAccountStore struct {
	db *DB
}

func NewOperatorAccountStore(db *DB) *OperatorAccountStore {
	return &OperatorAccountStore{db: db}
}

func (s *OperatorAccountStore) Create(ctx context.Context, account storage.OperatorAccount) error {
	account.ID = strings.TrimSpace(account.ID)
	account.DisplayName = strings.TrimSpace(account.DisplayName)
	if !operatorAccountIDPattern.MatchString(account.ID) || account.DisplayName == "" {
		return errors.New("operator account: invalid ID or display name")
	}
	now := time.Now().UTC()
	if account.CreatedAt.IsZero() {
		account.CreatedAt = now
	}
	if account.UpdatedAt.IsZero() {
		account.UpdatedAt = now
	}
	if account.State == "" {
		account.State = storage.OperatorAccountStateActive
	}
	if account.State != storage.OperatorAccountStateActive && account.State != storage.OperatorAccountStateDisabled {
		return errors.New("operator account: invalid state")
	}
	_, err := s.db.q(ctx).ExecContext(ctx, `
		INSERT INTO operator_accounts (id, display_name, state, created_by_user_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		account.ID, account.DisplayName, string(account.State), nullableString(account.CreatedByUserID),
		account.CreatedAt.Format(time.RFC3339Nano), account.UpdatedAt.Format(time.RFC3339Nano),
	)
	if isUniqueConstraintErr(err) {
		return storage.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("sqlite: creating operator account %s: %w", account.ID, err)
	}
	return nil
}

func scanOperatorAccount(row interface{ Scan(dest ...any) error }) (storage.OperatorAccount, error) {
	var (
		account              storage.OperatorAccount
		state                string
		createdBy            sql.NullString
		createdAt, updatedAt string
	)
	if err := row.Scan(&account.ID, &account.DisplayName, &state, &createdBy, &createdAt, &updatedAt); err != nil {
		return storage.OperatorAccount{}, err
	}
	account.State = storage.OperatorAccountState(state)
	if createdBy.Valid {
		account.CreatedByUserID = createdBy.String
	}
	var err error
	if account.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return storage.OperatorAccount{}, err
	}
	if account.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
		return storage.OperatorAccount{}, err
	}
	return account, nil
}

const selectOperatorAccountColumns = `id, display_name, state, created_by_user_id, created_at, updated_at`

func (s *OperatorAccountStore) Get(ctx context.Context, id string) (storage.OperatorAccount, error) {
	row := s.db.q(ctx).QueryRowContext(ctx,
		`SELECT `+selectOperatorAccountColumns+` FROM operator_accounts WHERE id = ?`, id)
	account, err := scanOperatorAccount(row)
	if errors.Is(err, sql.ErrNoRows) {
		return storage.OperatorAccount{}, storage.ErrNotFound
	}
	if err != nil {
		return storage.OperatorAccount{}, fmt.Errorf("sqlite: getting operator account %s: %w", id, err)
	}
	return account, nil
}

func (s *OperatorAccountStore) GetForUser(ctx context.Context, operatorUserID string) (storage.OperatorAccount, error) {
	row := s.db.q(ctx).QueryRowContext(ctx, `
		SELECT a.id, a.display_name, a.state, a.created_by_user_id, a.created_at, a.updated_at
		FROM operator_accounts a
		JOIN operator_account_memberships m ON m.operator_account_id = a.id
		WHERE m.operator_user_id = ? AND m.state = ? AND a.state = ?`,
		operatorUserID, string(storage.OperatorAccountMembershipStateActive), string(storage.OperatorAccountStateActive))
	account, err := scanOperatorAccount(row)
	if errors.Is(err, sql.ErrNoRows) {
		return storage.OperatorAccount{}, storage.ErrNotFound
	}
	if err != nil {
		return storage.OperatorAccount{}, fmt.Errorf("sqlite: resolving operator account for user %s: %w", operatorUserID, err)
	}
	return account, nil
}

func (s *OperatorAccountStore) ListUsers(ctx context.Context, operatorAccountID string) ([]storage.OperatorUser, error) {
	operatorAccountID = strings.TrimSpace(operatorAccountID)
	if !operatorAccountIDPattern.MatchString(operatorAccountID) {
		return nil, errors.New("operator account: invalid ID")
	}
	rows, err := s.db.q(ctx).QueryContext(ctx, `
		SELECT u.id, u.username, u.display_name, u.state, u.credential_version, u.created_at, u.updated_at
		FROM control_plane_users u
		JOIN operator_account_memberships m ON m.operator_user_id = u.id
		JOIN operator_accounts a ON a.id = m.operator_account_id
		WHERE m.operator_account_id = ? AND m.state = ? AND a.state = ?
		ORDER BY u.created_at, u.id`, operatorAccountID, string(storage.OperatorAccountMembershipStateActive), string(storage.OperatorAccountStateActive))
	if err != nil {
		return nil, fmt.Errorf("sqlite: listing operator users for account %s: %w", operatorAccountID, err)
	}
	defer rows.Close()
	users := make([]storage.OperatorUser, 0)
	for rows.Next() {
		var user storage.OperatorUser
		var state string
		var createdAt, updatedAt string
		if err := rows.Scan(&user.ID, &user.Username, &user.DisplayName, &state, &user.CredentialVersion, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("sqlite: scanning operator user: %w", err)
		}
		user.State = storage.OperatorUserState(state)
		if user.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
			return nil, fmt.Errorf("sqlite: parsing operator user created time: %w", err)
		}
		if user.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
			return nil, fmt.Errorf("sqlite: parsing operator user updated time: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: reading operator users: %w", err)
	}
	return users, nil
}

func (s *OperatorAccountStore) AddMembership(ctx context.Context, membership storage.OperatorAccountMembership) error {
	membership.OperatorAccountID = strings.TrimSpace(membership.OperatorAccountID)
	membership.OperatorUserID = strings.TrimSpace(membership.OperatorUserID)
	if !operatorAccountIDPattern.MatchString(membership.OperatorAccountID) || membership.OperatorUserID == "" {
		return errors.New("operator account membership: invalid account or user ID")
	}
	now := time.Now().UTC()
	if membership.CreatedAt.IsZero() {
		membership.CreatedAt = now
	}
	if membership.UpdatedAt.IsZero() {
		membership.UpdatedAt = now
	}
	if membership.State == "" {
		membership.State = storage.OperatorAccountMembershipStateActive
	}
	if membership.State != storage.OperatorAccountMembershipStateActive && membership.State != storage.OperatorAccountMembershipStateDisabled {
		return errors.New("operator account membership: invalid state")
	}
	_, err := s.db.q(ctx).ExecContext(ctx, `
		INSERT INTO operator_account_memberships
			(operator_account_id, operator_user_id, state, created_by_user_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		membership.OperatorAccountID, membership.OperatorUserID, string(membership.State),
		nullableString(membership.CreatedByUserID), membership.CreatedAt.Format(time.RFC3339Nano), membership.UpdatedAt.Format(time.RFC3339Nano),
	)
	if isUniqueConstraintErr(err) {
		return storage.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("sqlite: adding operator account membership: %w", err)
	}
	return nil
}
