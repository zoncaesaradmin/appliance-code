package commerce

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed schema.sql
var schemaSQL string

// EnsureSchema initializes only commerce-owned tables after foundation setup.
func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("commerce schema: database is nil")
	}
	if _, err := db.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('zon:offering-schema', 0));`+"\n"+schemaSQL); err != nil {
		return fmt.Errorf("commerce schema: %w", err)
	}
	return nil
}
