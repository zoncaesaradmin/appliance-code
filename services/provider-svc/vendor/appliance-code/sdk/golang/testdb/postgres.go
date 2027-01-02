// Package testdb provides isolated local PostgreSQL servers for integration tests.
package testdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Cluster owns a temporary PostgreSQL server with no TCP listener.
type Cluster struct {
	dsn       string
	socketDir string
}

// Start launches PostgreSQL on a private Unix socket and stops it at cleanup.
// Missing server tools skip the test; startup failures fail it. No environment
// database URL or existing server is used. Share a cluster across subtests and
// call Open for each test's isolated schema.
func Start(t *testing.T) *Cluster {
	t.Helper()
	for _, name := range []string{"initdb", "pg_ctl"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("real PostgreSQL integration requires local %s: %v", name, err)
		}
	}
	// Keep the Unix socket path short enough on macOS.
	dir, err := os.MkdirTemp("/tmp", "offering-pg-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	data := filepath.Join(dir, "data")
	run := func(name string, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if output, err := exec.CommandContext(ctx, name, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s failed: %v\n%s", name, err, output)
		}
	}
	run("initdb", "-D", data, "-U", "postgres", "-A", "trust", "--no-locale", "-E", "UTF8")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if output, err := exec.CommandContext(ctx, "pg_ctl", "-D", data, "-m", "immediate", "-w", "stop").CombinedOutput(); err != nil {
			t.Errorf("stop test PostgreSQL: %v\n%s", err, output)
		}
	})
	run("pg_ctl", "-D", data, "-l", filepath.Join(dir, "postgres.log"), "-w", "-t", "10", "-o", "-F -k "+dir+" -c listen_addresses='' -c unix_socket_permissions=0700", "start")
	return &Cluster{dsn: "host=" + dir + " user=postgres dbname=postgres sslmode=disable", socketDir: dir}
}

// URL returns a PostgreSQL URL for production constructors which validate URL
// syntax. The explicit host parameter selects the cluster's private socket;
// PostgreSQL remains isolated from TCP and other test packages.
func (c *Cluster) URL() string {
	return (&url.URL{Scheme: "postgres", User: url.User("postgres"), Host: "localhost", Path: "/postgres", RawQuery: url.Values{"host": {c.socketDir}, "sslmode": {"disable"}}.Encode()}).String()
}

// Open creates an isolated schema, applies the caller's production DDL, and
// returns a connection pool scoped to it. Connections and schema are cleaned up
// when t finishes, before the parent test's cluster shuts down.
func (c *Cluster) Open(t *testing.T, schemaSQL string) *sql.DB {
	t.Helper()
	admin, err := sql.Open("pgx", c.dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	// Only locally generated hex is interpolated as an SQL identifier.
	schema := "test_" + hex.EncodeToString(id[:])
	if _, err := admin.ExecContext(t.Context(), `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, `DROP SCHEMA `+schema+` CASCADE`); err != nil {
			t.Errorf("cleanup schema: %v", err)
		}
	})
	db, err := sql.Open("pgx", c.dsn+" search_path="+schema)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(12)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(t.Context(), schemaSQL); err != nil {
		t.Fatalf("production schema: %v", err)
	}
	return db
}
