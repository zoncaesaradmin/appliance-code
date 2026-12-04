package offering

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed schema.sql
var schemaSQL string

// EnsureSchema initializes the latest offering-owned tables in the appliance
// PostgreSQL database. It is intentionally limited to the offering_* namespace.
func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("offering schema: database is nil")
	}
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("offering schema: create tables: %w", err)
	}
	return nil
}
