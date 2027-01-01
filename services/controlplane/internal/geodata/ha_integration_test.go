//go:build integration

package geodata

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The DSN must reference a disposable local PostGIS database created for this
// test. No installed appliance is contacted.
func TestConcurrentGeoSchemaAndSnapshotLock(t *testing.T) {
	dsn := os.Getenv("ZON_TEST_GEO_POSTGIS_DSN")
	if dsn == "" {
		t.Skip("set ZON_TEST_GEO_POSTGIS_DSN to a disposable local PostGIS database")
	}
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
		DO $$ BEGIN CREATE ROLE geo; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
		GRANT CREATE ON DATABASE geo_test TO geo;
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
