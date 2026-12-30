package foundation

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"slices"
)

//go:embed schema.sql
var schemaSQL string

// EnsureSchema initializes the latest offering-owned tables in the appliance
// PostgreSQL database. Omitted catalog slugs are skipped when seeding and
// existing offering records are preserved.
func EnsureSchema(ctx context.Context, db *sql.DB, omittedCatalogSlugs ...string) error {
	if db == nil {
		return fmt.Errorf("offering schema: database is nil")
	}
	if _, err := db.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('zon:offering-schema', 0));`+"\n"+schemaSQL); err != nil {
		return fmt.Errorf("offering schema: create tables: %w", err)
	}
	if err := seedCatalog(ctx, db, omittedCatalogSlugs); err != nil {
		return err
	}
	return nil
}

func seedCatalog(ctx context.Context, db *sql.DB, omitted []string) error {
	items, err := loadCatalogDefinitions()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("offering catalog: begin seed: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('zon:offering-schema', 0))`); err != nil {
		return fmt.Errorf("offering catalog: lock seed: %w", err)
	}
	for _, item := range items {
		if slices.Contains(omitted, item.Slug) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO offering_catalog(slug,name,description,menu_enabled,provider_types)
			VALUES($1,$2,$3,$4,$5)
			ON CONFLICT (slug) DO UPDATE SET name=EXCLUDED.name,description=EXCLUDED.description,menu_enabled=EXCLUDED.menu_enabled,provider_types=EXCLUDED.provider_types`,
			item.Slug, item.Name, item.Description, item.MenuEnabled, item.ProviderTypes); err != nil {
			return fmt.Errorf("offering catalog: seed %q: %w", item.Slug, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("offering catalog: commit seed: %w", err)
	}
	return nil
}
