package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"appliance-code/services/controlplane/internal/storage"
)

// TenantStore is the SQL-backed storage.TenantStore.
type TenantStore struct {
	db *DB
}

func NewTenantStore(db *DB) *TenantStore {
	return &TenantStore{db: db}
}

const selectTenantColumns = `id, display_name, state, created_at, updated_at`

func scanTenant(row interface{ Scan(dest ...any) error }) (storage.Tenant, error) {
	var tenant storage.Tenant
	var createdAt, updatedAt string
	if err := row.Scan(&tenant.ID, &tenant.DisplayName, &tenant.State, &createdAt, &updatedAt); err != nil {
		return storage.Tenant{}, err
	}
	var err error
	if tenant.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return storage.Tenant{}, err
	}
	if tenant.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
		return storage.Tenant{}, err
	}
	return tenant, nil
}

func (s *TenantStore) Create(ctx context.Context, tenant storage.Tenant) error {
	now := time.Now().UTC()
	if tenant.CreatedAt.IsZero() {
		tenant.CreatedAt = now
	}
	if tenant.UpdatedAt.IsZero() {
		tenant.UpdatedAt = now
	}
	if tenant.State == "" {
		tenant.State = "active"
	}
	_, err := s.db.q(ctx).ExecContext(ctx, `
		INSERT INTO tenants (id, display_name, state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`,
		tenant.ID, tenant.DisplayName, tenant.State,
		tenant.CreatedAt.Format(time.RFC3339Nano), tenant.UpdatedAt.Format(time.RFC3339Nano),
	)
	if isUniqueConstraintErr(err) {
		return storage.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("sqlite: creating tenant %s: %w", tenant.ID, err)
	}
	return nil
}

func (s *TenantStore) Get(ctx context.Context, id string) (storage.Tenant, error) {
	tenant, err := scanTenant(s.db.q(ctx).QueryRowContext(ctx, `SELECT `+selectTenantColumns+` FROM tenants WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return storage.Tenant{}, storage.ErrNotFound
	}
	if err != nil {
		return storage.Tenant{}, fmt.Errorf("sqlite: getting tenant %s: %w", id, err)
	}
	return tenant, nil
}

func (s *TenantStore) List(ctx context.Context) ([]storage.Tenant, error) {
	rows, err := s.db.q(ctx).QueryContext(ctx, `SELECT `+selectTenantColumns+` FROM tenants ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: listing tenants: %w", err)
	}
	defer rows.Close()

	var tenants []storage.Tenant
	for rows.Next() {
		tenant, err := scanTenant(rows)
		if err != nil {
			return nil, fmt.Errorf("sqlite: scanning tenant: %w", err)
		}
		tenants = append(tenants, tenant)
	}
	return tenants, rows.Err()
}

func (s *TenantStore) Update(ctx context.Context, tenant storage.Tenant) error {
	if tenant.UpdatedAt.IsZero() {
		tenant.UpdatedAt = time.Now().UTC()
	}
	res, err := s.db.q(ctx).ExecContext(ctx, `
		UPDATE tenants SET display_name = ?, state = ?, updated_at = ? WHERE id = ?`,
		tenant.DisplayName, tenant.State, tenant.UpdatedAt.Format(time.RFC3339Nano), tenant.ID,
	)
	if err != nil {
		return fmt.Errorf("sqlite: updating tenant %s: %w", tenant.ID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("sqlite: checking tenant update: %w", err)
	}
	if n == 0 {
		return storage.ErrNotFound
	}
	return nil
}
