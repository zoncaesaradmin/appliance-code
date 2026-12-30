package sqlstore

import (
	"context"
	"embed"
	"fmt"
	"strings"
)

//go:embed schema.sql
var schemaFS embed.FS

// EnsureSchema initializes the complete current control-plane schema. The
// product is deployed onto a clean database; there is deliberately no schema
// version table, migration history, upgrade path, or compatibility SQL.
func (db *DB) EnsureSchema(ctx context.Context) error {
	if db == nil || db.sqlDB == nil {
		return fmt.Errorf("schema: database is not open")
	}
	schema, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return fmt.Errorf("schema: read current schema: %w", err)
	}
	sql := string(schema)
	if db.postgres {
		sql = postgresSchemaSQL(sql)
	}
	return db.WithLockedTask(ctx, "controlplane-schema", func(ctx context.Context) error {
		if _, err := db.q(ctx).ExecContext(ctx, sql); err != nil {
			return fmt.Errorf("schema: initialize current schema: %w", err)
		}
		return nil
	})
}

// postgresSchemaSQL converts the SQLite-oriented current schema to the
// PostgreSQL equivalents. Application timestamps remain RFC3339 text because
// the repository contract serializes and hashes them in that representation.
func postgresSchemaSQL(sql string) string {
	sql = strings.ReplaceAll(sql, "BLOB", "BYTEA")
	sql = strings.ReplaceAll(sql,
		"strftime('%Y-%m-%dT%H:%M:%fZ', 'now')",
		`to_char(CURRENT_TIMESTAMP AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`,
	)
	return sql
}
