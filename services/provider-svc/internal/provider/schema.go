package provider

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
)

// The provider schema is deliberately isolated from control-plane and
// customer tables. Provider service owns these records; other services use
// provider APIs rather than reading them directly.
//
//go:embed schema.sql
var schemaFS embed.FS

func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("missing provider database")
	}
	schema, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return fmt.Errorf("read provider schema: %w", err)
	}
	if _, err := db.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('zon:provider-schema', 0));`+"\n"+string(schema)); err != nil {
		return fmt.Errorf("apply provider schema: %w", err)
	}
	return nil
}
