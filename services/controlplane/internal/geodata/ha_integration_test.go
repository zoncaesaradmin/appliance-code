//go:build integration

package geodata

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Start a private PostgreSQL cluster with the locally installed PostGIS
// extension. Both connections exercise the same isolated database.
func TestConcurrentGeoSchemaAndSnapshotLock(t *testing.T) {
	dsn := testdb.Start(t).URL()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	first, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := first.ExecContext(ctx, `CREATE EXTENSION IF NOT EXISTS postgis;
		CREATE EXTENSION IF NOT EXISTS pgcrypto;
		CREATE ROLE geo;
		GRANT CREATE ON DATABASE postgres TO geo;
		GRANT CREATE ON SCHEMA public TO geo;`); err != nil {
		t.Fatal(err)
	}
	for _, db := range []*sql.DB{first, second} {
		db.SetMaxOpenConns(1)
		if _, err := db.ExecContext(ctx, "SET ROLE geo; SET search_path TO public"); err != nil {
			t.Fatal(err)
		}
	}
	result := make(chan error, 2)
	go func() { result <- EnsureSchema(ctx, first) }()
	go func() { result <- EnsureSchema(ctx, second) }()
	for range 2 {
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
	a, b := PostgresStore{DB: first}, PostgresStore{DB: second}
	_, release, acquired, err := a.LockSnapshots(ctx, false)
	if err != nil || !acquired {
		t.Fatalf("first snapshot lock: %v", err)
	}
	if _, _, acquired, err := b.LockSnapshots(ctx, true); err != nil || acquired {
		t.Fatalf("second replica acquired an occupied lock: %t %v", acquired, err)
	}
	release()
	_, release, acquired, err = b.LockSnapshots(ctx, true)
	if err != nil || !acquired {
		t.Fatalf("second snapshot lock: %v", err)
	}
	release()
	if _, err := a.List(ctx, DefaultOperatorAccountID); err != nil {
		t.Fatal(err)
	}
}
