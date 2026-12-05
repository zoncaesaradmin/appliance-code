package sqlstore

import "testing"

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
