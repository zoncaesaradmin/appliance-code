//go:build integration && postgis

package geodata

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"appliance-code/sdk/golang/geosnapshot"
	"appliance-code/sdk/golang/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresSnapshotRestoreIsAtomicAndAccountScoped(t *testing.T) {
	var open func() *sql.DB
	if dsn := os.Getenv("ZON_TEST_GEO_POSTGIS_DSN"); dsn != "" {
		// This explicitly supplied DSN must refer to a disposable local DB.
		open = func() *sql.DB {
			db, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			return db
		}
	} else {
		cluster := testdb.Start(t)
		open = func() *sql.DB { return cluster.Open(t, "") }
	}
	db := open()
	ctx := t.Context()
	var hasPostGIS bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pg_available_extensions WHERE name = 'postgis')").Scan(&hasPostGIS); err != nil {
		t.Fatal(err)
	}
	if !hasPostGIS {
		t.Skip("Geo restore integration requires PostGIS on the local test PostgreSQL server")
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `
		CREATE EXTENSION IF NOT EXISTS postgis WITH SCHEMA public;
		CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;
		DO $$ BEGIN CREATE ROLE geo; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
		DO $$ BEGIN EXECUTE format('GRANT CREATE ON DATABASE %I TO geo', current_database()); END $$;
		GRANT CREATE ON SCHEMA public TO geo;
		SET search_path TO public;
		SET ROLE geo;`); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := PostgresStore{DB: db}
	const account = DefaultOperatorAccountID
	const other = "other-operator"
	boundary := json.RawMessage(`{"type":"Polygon","coordinates":[[[77,12],[78,12],[78,13],[77,12]]]}`)
	create := func(owner, name, scope string) SavedZone {
		t.Helper()
		saved, err := store.Save(ctx, owner, SaveRequest{Name: name, Geometry: boundary, ZoneType: "residential", AccessScope: scope})
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	original := create(account, "Live name", "platform_shared")
	create(account, "Later shared", "platform_shared")
	create(account, "Later private", "operator")
	create(other, "Other operator zone", "operator")
	before, err := store.List(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	zone := geosnapshot.Zone{
		ID: original.ID, Name: "Saved name", OperatorAccountID: account, AccessScope: "platform_shared",
		ZoneType: "residential", Geometry: boundary, Revision: 1,
	}

	bad := zone
	bad.ID = "f3c69f9f-1def-4499-89ae-3784e195f90f"
	bad.Geometry = json.RawMessage(`{"type":"Polygon","coordinates":[[[77,12],[78,13],[77,13],[78,12],[77,12]]]}`)
	if err := store.RestoreZones(ctx, account, []geosnapshot.Zone{zone, bad}); err == nil {
		t.Fatal("invalid geometry unexpectedly loaded")
	}
	assertPrevious := func() {
		t.Helper()
		after, err := store.List(ctx, account)
		if err != nil || string(after) != string(before) {
			t.Fatalf("restore changed the previous set: %s, %v", after, err)
		}
	}
	assertPrevious()

	writer := open()
	tx, err := writer.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "LOCK TABLE public.zones IN ROW EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	if err := store.RestoreZones(ctx, account, []geosnapshot.Zone{zone}); !errors.Is(err, errRestoreBusy) {
		t.Fatalf("concurrent write did not block restore: %v", err)
	}
	assertPrevious()
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	retired, releaseRetired, acquired, err := store.LockSnapshots(ctx, true)
	if err != nil || !acquired {
		t.Fatalf("claim first snapshot owner: %v", err)
	}
	releaseRetired()
	successor, releaseSuccessor, acquired, err := store.LockSnapshots(ctx, true)
	if err != nil || !acquired {
		t.Fatalf("claim successor: %v", err)
	}
	if err := store.RestoreZones(retired, account, []geosnapshot.Zone{zone}); err == nil {
		t.Fatal("retired snapshot owner changed the live zone registry")
	}
	assertPrevious()
	if err := store.RestoreZones(successor, account, []geosnapshot.Zone{zone}); err != nil {
		t.Fatal(err)
	}
	releaseSuccessor()
	list, err := store.List(ctx, account)
	var restored []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Revision int    `json:"revision"`
	}
	if err != nil || json.Unmarshal(list, &restored) != nil || len(restored) != 1 ||
		restored[0].ID != original.ID || restored[0].Name != "Saved name" || restored[0].Revision <= 1 {
		t.Fatalf("unexpected committed registry: %s, %v", list, err)
	}
	if err := store.RestoreZones(ctx, account, []geosnapshot.Zone{}); err != nil {
		t.Fatal(err)
	}
	list, err = store.List(ctx, account)
	if err != nil || string(list) != "[]" {
		t.Fatalf("empty snapshot did not clear owned zones: %s, %v", list, err)
	}
	foreign, err := store.List(ctx, other)
	var others []struct{ Name string }
	if err != nil || json.Unmarshal(foreign, &others) != nil || len(others) != 1 || others[0].Name != "Other operator zone" {
		t.Fatalf("restore changed unrelated zones: %s, %v", foreign, err)
	}
}
