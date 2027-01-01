//go:build integration

package geodata

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
	"appliance-code/sdk/golang/testdb"
)

// The disposable PostgreSQL fixture isolates the transaction and receipt
// contract. Geometry validation is exercised by the separate PostGIS suite.
func TestPublishedSnapshotReceiptPreservesExistingZones(t *testing.T) {
	cluster := testdb.Start(t)
	db := cluster.Open(t, "")
	ctx := t.Context()
	if _, err := db.ExecContext(ctx, `CREATE SCHEMA api;
 CREATE TABLE public.zones(id uuid PRIMARY KEY,operator_account_id text NOT NULL,name text NOT NULL,revision integer NOT NULL);
 CREATE TABLE public.geo_snapshot_sync(operator_account_id text PRIMARY KEY,source text NOT NULL,snapshot_id text NOT NULL,content_sha256 text NOT NULL,exported_at timestamptz NOT NULL,applied_at timestamptz NOT NULL DEFAULT now());
 CREATE FUNCTION api.import_zones(payload jsonb) RETURNS integer LANGUAGE plpgsql AS $$ BEGIN
 INSERT INTO public.zones(id,operator_account_id,name,revision)
 SELECT (value->>'id')::uuid,value->>'operator_account_id',value->>'name',(value->>'revision')::integer FROM jsonb_array_elements(payload)
 ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,revision=EXCLUDED.revision;
 RETURN jsonb_array_length(payload); END $$;`); err != nil {
		t.Fatal(err)
	}
	store := PostgresStore{DB: db}
	account := DefaultOperatorAccountID
	zone := geosnapshot.Zone{ID: "11111111-1111-4111-8111-111111111111", Name: "Garden", OperatorAccountID: account, Revision: 1, ZoneType: "residential", AccessScope: "platform_shared", Geometry: json.RawMessage(`{"type":"Polygon","coordinates":[[[77,12],[78,12],[78,13],[77,12]]]}`)}
	now := time.Now().UTC().Truncate(time.Second)
	p := &publishedSnapshot{Source: "bucket/prefix", Latest: true, Manifest: geosnapshot.Manifest{SnapshotID: "first", ContentSHA256: "first", ExportedAt: now.Format(time.RFC3339Nano)}}
	if err := store.restorePublished(ctx, account, []geosnapshot.Zone{zone}, p); err != nil {
		t.Fatal(err)
	}
	if err := store.restorePublished(ctx, account, []geosnapshot.Zone{zone}, p); err != nil {
		t.Fatal(err)
	}
	var revision int
	if err := db.QueryRowContext(ctx, `SELECT revision FROM public.zones WHERE id=$1`, zone.ID).Scan(&revision); err != nil || revision != 1 {
		t.Fatalf("repeated synchronization rewrote zone revision: %d %v", revision, err)
	}
	next := *p
	next.Manifest.SnapshotID = "second"
	next.Manifest.ContentSHA256 = "second"
	next.Manifest.ExportedAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	if err := store.restorePublished(ctx, account, nil, &next); !errors.Is(err, errSnapshotWouldRetire) {
		t.Fatalf("retirement unexpectedly accepted: %v", err)
	}
	status, err := store.publishedStatus(ctx, account, p.Source)
	if err != nil || status.SnapshotID != "first" {
		t.Fatalf("failed application changed receipt: %+v %v", status, err)
	}
	zone.Name = "Garden revised"
	if err := store.restorePublished(ctx, account, []geosnapshot.Zone{zone}, &next); err != nil {
		t.Fatal(err)
	}
	if err := store.restorePublished(ctx, account, []geosnapshot.Zone{zone}, p); !errors.Is(err, errOlderSnapshot) {
		t.Fatalf("older current pointer accepted: %v", err)
	}
	status, err = store.publishedStatus(ctx, account, p.Source)
	if err != nil || status.SnapshotID != "second" {
		t.Fatalf("latest receipt missing: %+v %v", status, err)
	}
}
