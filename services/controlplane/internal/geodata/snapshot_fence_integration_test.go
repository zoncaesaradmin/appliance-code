//go:build integration

package geodata

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
	"appliance-code/sdk/golang/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type lostSnapshotResponse struct{ SnapshotObjectStore }

func (s lostSnapshotResponse) Put(ctx context.Context, key string, body io.Reader, size int64, typ string) (SnapshotObject, error) {
	_, err := s.SnapshotObjectStore.Put(ctx, key, body, size, typ)
	if err != nil {
		return SnapshotObject{}, err
	}
	return SnapshotObject{}, errors.New("simulated lost response after storage committed")
}

func TestSnapshotOwnerSurvivesBackendLossAndAmbiguousObjectWrite(t *testing.T) {
	cluster := testdb.Start(t)
	a, b := PostgresStore{DB: cluster.Open(t, "")}, PostgresStore{DB: cluster.Open(t, "")}
	ctx := t.Context()
	// Use the exact production ownership table without requiring PostGIS for
	// this coordination test. The chart/schema parity test covers the DDL.
	ddl := strings.SplitN(schemaSQL, "CREATE TABLE IF NOT EXISTS public.zones", 2)[0]
	if _, err := a.DB.ExecContext(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	a.DB.SetMaxOpenConns(1)
	first, release, acquired, err := a.LockSnapshots(ctx, true)
	if err != nil || !acquired {
		t.Fatalf("claim first owner: %t %v", acquired, err)
	}
	var backend int
	if err := a.DB.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&backend); err != nil {
		t.Fatal(err)
	}
	if _, err := b.DB.ExecContext(ctx, "SELECT pg_terminate_backend($1)", backend); err != nil {
		t.Fatal(err)
	}
	assertOccupied := func() {
		t.Helper()
		if _, _, got, err := b.LockSnapshots(ctx, true); err != nil || got {
			t.Fatalf("competing snapshot owner admitted: %t %v", got, err)
		}
	}
	assertOccupied()
	// A cached connection can report the terminated backend once before the
	// pool reconnects. Dispose of idle connections so this test explicitly
	// exercises a new connection under the same committed owner token.
	a.DB.SetMaxIdleConns(0)
	if err := a.DB.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	archive, err := geosnapshot.NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const content = `{"type":"FeatureCollection","features":[]}`
	// Reconnect on the original owner and publish a valid snapshot.
	manifest, err := geosnapshot.WriteForAccount(first, fencedSnapshotStore{archive}, "", []byte(content), time.Now(), DefaultOperatorAccountID)
	if err != nil {
		t.Fatal(err)
	}
	assertOccupied()
	// A pointer request can commit before its client loses the response. An
	// error must retain ownership, even after the handler has returned.
	_, err = (fencedSnapshotStore{lostSnapshotResponse{archive}}).Put(first, "ambiguous-object", strings.NewReader("saved"), 5, "text/plain")
	if err == nil {
		t.Fatal("lost response was accepted")
	}
	release()
	assertOccupied()
	// The test owns the simulated process and knows its calls have returned;
	// this conditional deletion models an externally fenced reconciliation.
	owner := snapshotFenceFrom(first).owner
	if _, err := b.DB.ExecContext(ctx, `DELETE FROM public.geo_snapshot_fence WHERE owner = $1::uuid`, owner); err != nil {
		t.Fatal(err)
	}
	second, releaseSecond, acquired, err := b.LockSnapshots(ctx, true)
	if err != nil || !acquired {
		t.Fatalf("claim successor: %t %v", acquired, err)
	}
	defer releaseSecond()
	if _, err := (fencedSnapshotStore{archive}).Put(first, manifest.CurrentKey, strings.NewReader("stale"), 5, "application/json"); err == nil {
		t.Fatal("retired owner overwrote pointer")
	}
	if err := (fencedDeleteStore{fencedSnapshotStore{archive}, archive}).Delete(first, manifest.ContentKey); err == nil {
		t.Fatal("retired owner deleted immutable snapshot content")
	}
	tx, err := a.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := bindSnapshotFence(first, tx); err == nil {
		t.Fatal("retired owner authorized a zone restore")
	}
	_ = tx.Rollback()
	current, err := geosnapshot.Read(second, archive, "")
	if err != nil || current.Manifest.SnapshotID != manifest.SnapshotID {
		t.Fatalf("verified snapshot pointer or content changed: %v", err)
	}
}
