package sqlstore

import (
	"context"
	"strings"
	"testing"
)

func TestPostgresPlaceholders(t *testing.T) {
	got := postgresPlaceholders(`SELECT '?' AS literal, id FROM control_plane_users WHERE id = ? AND username = ?`)
	const want = `SELECT '?' AS literal, id FROM control_plane_users WHERE id = $1 AND username = $2`
	if got != want {
		t.Fatalf("postgresPlaceholders() = %q, want %q", got, want)
	}
}

func TestPostgresSchemaSQL(t *testing.T) {
	got := postgresSchemaSQL("digest BLOB, created_at TEXT DEFAULT strftime('%Y-%m-%dT%H:%M:%fZ', 'now')")
	if got == "" || got == "digest BLOB, created_at TEXT DEFAULT strftime('%Y-%m-%dT%H:%M:%fZ', 'now')" {
		t.Fatalf("postgresSchemaSQL did not translate PostgreSQL-incompatible SQL: %q", got)
	}
}

func TestOpenPostgresRejectsInvalidPoolConfiguration(t *testing.T) {
	for _, test := range []struct {
		dsn        string
		open, idle int
		want       string
	}{
		{"", 1, 1, "DSN is required"},
		{"postgres://localhost/test", 0, 0, "invalid connection pool limits"},
		{"postgres://localhost/test", 2, 3, "invalid connection pool limits"},
	} {
		db, err := OpenPostgres(context.Background(), test.dsn, test.open, test.idle, 0)
		if db != nil || err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("invalid configuration accepted: %v", err)
		}
	}
}
