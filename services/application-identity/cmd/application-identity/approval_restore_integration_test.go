//go:build integration

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/approval/durable"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/application-identity/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

func approvalTestConfig(t *testing.T, db *sql.DB) *pgx.ConnConfig {
	t.Helper()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var config *pgx.ConnConfig
	if err = conn.Raw(func(raw any) error { config = raw.(*stdlib.Conn).Conn().Config().Copy(); return nil }); err != nil {
		t.Fatal(err)
	}
	// The backup tools may only touch the private cluster created by testdb.
	if !strings.HasPrefix(config.Host, "/tmp/offering-pg-") || config.User != "postgres" || config.Database != "postgres" {
		t.Fatalf("unexpected backup fixture: %s", config.Host)
	}
	return config
}

func approvalRuntimePool(t *testing.T, config *pgx.ConnConfig) *pgxpool.Pool {
	t.Helper()
	poolConfig, err := pgxpool.ParseConfig(config.ConnString())
	if err != nil {
		t.Fatal(err)
	}
	poolConfig.ConnConfig = config.Copy()
	pool, err := pgxpool.NewWithConfig(t.Context(), poolConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func runApprovalArchiveTool(t *testing.T, config *pgx.ConnConfig, tool string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	args = append(args, "--host="+config.Host, fmt.Sprintf("--port=%d", config.Port), "--username="+config.User, "--dbname="+config.Database, "--no-password")
	if out, err := exec.CommandContext(ctx, tool, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", tool, err, out)
	}
}

func waitApprovalEvent(t *testing.T, db *sql.DB, workflowID string, version int64) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var done bool
		if err := db.QueryRowContext(t.Context(), `SELECT processed_at IS NOT NULL FROM approval_events WHERE workflow_id=$1 AND version=$2`, workflowID, version).Scan(&done); err != nil {
			t.Fatal(err)
		}
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("DBOS did not process restored workflow %s revision %d", workflowID, version)
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func TestApprovalNotificationAndDBOSRestore(t *testing.T) {
	for _, tool := range []string{"pg_dump", "pg_restore"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("backup/restore integration requires local %s: %v", tool, err)
		}
	}
	source := newNotificationFixture(t)
	sourceConfig := approvalTestConfig(t, source.db)
	sourcePool := approvalRuntimePool(t, sourceConfig)
	// Hold DBOS after the durable event has been committed but before its
	// notification transaction. The dump captures the interrupted step and
	// its committed event without relying on a timing race.
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	rt, err := durable.Start(t.Context(), sourcePool, "identity-restore-test", func(ctx context.Context, eventID string) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
			return source.store.ProcessApprovalEvent(ctx, eventID)
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rt.Close(); err != nil {
			t.Error(err)
		}
	})
	source.store.SetApprovalEventSink(rt)
	pending := source.request(t, source.applicant, notificationUnit, "unit-ownership-claim", "restore-pending")
	if pending.Status != approval.Pending {
		t.Fatalf("additional owner was not pinned to review: %+v", pending)
	}
	select {
	case <-entered:
	case <-time.After(15 * time.Second):
		t.Fatal("source DBOS worker did not enter committed workflow")
	}
	var inboxBefore, pendingBefore int
	if err = source.db.QueryRow(`SELECT count(*) FROM identity_approval_notifications`).Scan(&inboxBefore); err != nil {
		t.Fatal(err)
	}
	if err = source.db.QueryRow(`SELECT count(*) FROM approval_events WHERE processed_at IS NULL`).Scan(&pendingBefore); err != nil || pendingBefore < 1 {
		t.Fatalf("expected pending committed events: %d %v", pendingBefore, err)
	}
	archive := filepath.Join(t.TempDir(), "identity.dump")
	runApprovalArchiveTool(t, sourceConfig, "pg_dump", "--format=custom", "--no-owner", "--no-acl", "--file="+archive)
	close(release)

	target := testdb.Start(t).Open(t, "")
	targetConfig := approvalTestConfig(t, target)
	runApprovalArchiveTool(t, targetConfig, "pg_restore", "--exit-on-error", "--no-owner", "--no-acl", archive)
	targetConfig.RuntimeParams["search_path"] = sourceConfig.RuntimeParams["search_path"]
	db := stdlib.OpenDB(*targetConfig)
	t.Cleanup(func() { _ = db.Close() })
	var inboxAfter, pendingAfter int
	if err = db.QueryRow(`SELECT count(*) FROM identity_approval_notifications`).Scan(&inboxAfter); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM approval_events WHERE processed_at IS NULL`).Scan(&pendingAfter); err != nil || inboxAfter != inboxBefore || pendingAfter != pendingBefore {
		t.Fatalf("restored domain and inbox mismatch: inbox=%d/%d pending=%d/%d %v", inboxAfter, inboxBefore, pendingAfter, pendingBefore, err)
	}

	store, err := identity.NewPostgresStore(db, []byte(strings.Repeat("n", 32)))
	if err != nil {
		t.Fatal(err)
	}
	restored := source
	restored.store, restored.db = store, db
	targetPool := approvalRuntimePool(t, targetConfig)
	recovered, err := durable.Start(t.Context(), targetPool, "identity-restore-test", store.ProcessApprovalEvent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := recovered.Close(); err != nil {
			t.Error(err)
		}
	})
	store.SetApprovalEventSink(recovered)
	waitApprovalEvent(t, db, pending.ID, pending.Version)
	notes := notificationMatches(restored.inbox(t, restored.applicant, false), pending.ID)
	if len(notes) == 0 || notes[0].Version != pending.Version || notes[0].Status != approval.Pending {
		t.Fatalf("restored pending event was not delivered exactly once: %+v", notes)
	}

	replay := restored.request(t, restored.applicant, notificationUnit, "unit-ownership-claim", pending.ID)
	if replay.Version != pending.Version || replay.Policy != pending.Policy || !replay.ReviewRequired {
		t.Fatalf("restored policy pin and idempotent request changed: %+v", replay)
	}
	restored.exec(t, `UPDATE identity_office_assignments SET active=false WHERE user_id=$1`, restored.officeAdmin)
	review := approval.Decision{Status: approval.Approved, Version: pending.Version}
	if _, err = store.ReviewUnitWorkflow(t.Context(), notificationAccount, notificationZone, restored.officeAdmin, pending.ID, review); !errors.Is(err, identity.ErrWorkIneligible) {
		t.Fatalf("recovered workflow accepted stale reviewer authority: %v", err)
	}
	restored.exec(t, `UPDATE identity_office_assignments SET active=true WHERE user_id=$1`, restored.officeAdmin)
	approved, err := store.ReviewUnitWorkflow(t.Context(), notificationAccount, notificationZone, restored.officeAdmin, pending.ID, review)
	if err != nil || approved.Activation != approval.ActivationEffective {
		t.Fatalf("restored review could not activate: %+v %v", approved, err)
	}
	waitApprovalEvent(t, db, pending.ID, approved.Version)
	notes = notificationMatches(restored.inbox(t, restored.applicant, false), pending.ID)
	if len(notes) < 2 || notes[0].Status != approval.Approved {
		t.Fatalf("restored workflow could not continue delivery: %+v", notes)
	}
}
