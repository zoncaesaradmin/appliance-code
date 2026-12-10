package foundation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (s *PostgresStore) ListCatalog(ctx context.Context, actor string, operator bool) ([]CatalogOffering, error) {
	if !operator || !actorIDPattern.MatchString(actor) || OperatorAccount(ctx) == "" {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT d.slug,d.name,d.description,d.menu_enabled,COALESCE(c.enabled,false),COALESCE(c.version,0),COALESCE(c.updated_at,d.updated_at) FROM offering_catalog d LEFT JOIN offering_operator_catalog c ON c.catalog_slug=d.slug AND c.operator_account_id=$1 ORDER BY d.slug`, OperatorAccount(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]CatalogOffering, 0)
	for rows.Next() {
		var i CatalogOffering
		if err := rows.Scan(&i.Slug, &i.Name, &i.Description, &i.MenuEnabled, &i.Enabled, &i.Version, &i.UpdatedAt); err != nil {
			return nil, err
		}
		i.Runnable = s.modules.Describe(i.Slug).Runnable
		i.AuthorizedActions = []string{"set_availability"}
		items = append(items, i)
	}
	return items, rows.Err()
}

func (s *PostgresStore) SetCatalogEnabledBulk(ctx context.Context, actor string, updates []CatalogUpdate, operator bool) ([]CatalogOffering, error) {
	account := OperatorAccount(ctx)
	if !operator || !actorIDPattern.MatchString(actor) || account == "" || len(updates) == 0 {
		return nil, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Serialize complete-catalog replacement per operator, including first writes.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "offering-catalog:"+account); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT slug FROM offering_catalog ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for rows.Next() {
		var slug string
		if err = rows.Scan(&slug); err != nil {
			rows.Close()
			return nil, err
		}
		known[slug] = false
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(known) != len(updates) {
		return nil, ErrConflict
	}
	// Checkout and catalog replacement take availability locks in slug order.
	ordered := slices.Clone(updates)
	slices.SortFunc(ordered, func(a, b CatalogUpdate) int { return strings.Compare(a.Slug, b.Slug) })
	for _, u := range ordered {
		seen, exists := known[u.Slug]
		if !exists || seen {
			return nil, ErrInvalid
		}
		known[u.Slug] = true
		var version int64
		err = tx.QueryRowContext(ctx, `SELECT version FROM offering_operator_catalog WHERE operator_account_id=$1 AND catalog_slug=$2 FOR UPDATE`, account, u.Slug).Scan(&version)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if version != u.Version {
			return nil, ErrConflict
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO offering_operator_catalog(operator_account_id,catalog_slug,enabled,version) VALUES($1,$2,$3,1) ON CONFLICT(operator_account_id,catalog_slug) DO UPDATE SET enabled=EXCLUDED.enabled,version=offering_operator_catalog.version+1,updated_at=now()`, account, u.Slug, u.Enabled); err != nil {
			return nil, err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO offering_audit_events(actor_id,operator_account_id,action,target_id) VALUES($1,$2,'catalog.updated',$2)`, actor, account); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListCatalog(ctx, actor, true)
}

type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *PostgresStore) requireEnabledCatalog(ctx context.Context, slug string) error {
	return s.requireEnabledCatalogTx(ctx, nil, slug)
}

func (s *PostgresStore) requireEnabledCatalogTx(ctx context.Context, tx *sql.Tx, slug string) error {
	if OperatorAccount(ctx) == "" {
		return ErrForbidden
	}
	var q rowQuery = s.db
	if tx != nil {
		q = tx
	}
	var exists bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM offering_catalog WHERE slug=$1)`, strings.TrimSpace(slug)).Scan(&exists); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if !exists {
		return ErrNotFound
	}
	query := `SELECT enabled FROM offering_operator_catalog WHERE catalog_slug=$1 AND operator_account_id=$2`
	if tx != nil {
		query += ` FOR SHARE`
	}
	var enabled bool
	err := q.QueryRowContext(ctx, query, strings.TrimSpace(slug), OperatorAccount(ctx)).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrCatalogDisabled
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if !enabled {
		return ErrCatalogDisabled
	}
	return nil
}

// MenuOfferingName returns the label of a definition that allows a generic menu.
func (s *PostgresStore) MenuOfferingName(ctx context.Context, slug string) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM offering_catalog WHERE slug=$1 AND menu_enabled`, slug).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}
