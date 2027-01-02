package durable

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

func TestTransactionalApprovalEvent(t *testing.T) {
	cluster := testdb.Start(t)
	db := cluster.Open(t, "CREATE TABLE approval_event (id text PRIMARY KEY, applied boolean NOT NULL DEFAULT false)")
	pool := runtimeTestPool(t, db)
	defer pool.Close()
	handled := make(chan string, 4)
	handler := func(ctx context.Context, id string) error {
		result, err := db.ExecContext(ctx, "UPDATE approval_event SET applied=true WHERE id=$1 AND NOT applied", id)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err == nil && changed == 1 {
			handled <- id
		}
		return err
	}
	runtime, err := Start(t.Context(), pool, "approval-test", handler)
	if err != nil {
		t.Fatal(err)
	}
	if err = runtime.EnqueueTx(t.Context(), nil, "missing-transaction"); err == nil {
		t.Fatal("nil transaction accepted")
	}
	invalidTx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = runtime.EnqueueTx(t.Context(), invalidTx, ""); err == nil {
		t.Fatal("empty event ID accepted")
	}
	if err = invalidTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err = runtime.EnqueueTx(t.Context(), invalidTx, "closed-transaction"); err == nil {
		t.Fatal("closed transaction accepted")
	}
	defer func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	}()
	submit := func(id string, commit bool) {
		t.Helper()
		tx, err := db.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec("INSERT INTO approval_event (id) VALUES ($1)", id); err != nil {
			t.Fatal(err)
		}
		if err := runtime.EnqueueTx(t.Context(), tx, id); err != nil {
			t.Fatal(err)
		}
		if commit {
			err = tx.Commit()
		} else {
			err = tx.Rollback()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	submit("rolled-back", false)
	submit("committed", true)
	handle, err := dbos.RetrieveWorkflow[string](runtime.ctx, "committed")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := handle.GetResult(dbos.WithHandleTimeout(15 * time.Second)); err != nil || got != "committed" {
		t.Fatalf("committed workflow result %q %v", got, err)
	}
	if _, err := dbos.RetrieveWorkflow[string](runtime.ctx, "rolled-back"); !errors.Is(err, dbos.ErrNonExistentWorkflow) {
		t.Fatalf("rolled-back request unexpectedly queued: %v", err)
	}
	var applied bool
	if err := db.QueryRow("SELECT applied FROM approval_event WHERE id='committed'").Scan(&applied); err != nil || !applied {
		t.Fatalf("committed event not applied: %v %v", applied, err)
	}
	if err := db.QueryRow("SELECT applied FROM approval_event WHERE id='rolled-back'").Scan(&applied); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("rolled-back event persisted: %v", err)
	}
	select {
	case id := <-handled:
		if id != "committed" {
			t.Fatalf("processed wrong event %q", id)
		}
	default:
		t.Fatal("no committed event handled")
	}
}

func runtimeTestPool(t *testing.T, db *sql.DB) *pgxpool.Pool {
	t.Helper()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var dsn string
	err = conn.Raw(func(driverConn any) error {
		dsn = driverConn.(*stdlib.Conn).Conn().Config().ConnString()
		return nil
	})
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestCommittedApprovalEventRecoveredOnRestart(t *testing.T) {
	db := testdb.Start(t).Open(t, "CREATE TABLE approval_event (id text PRIMARY KEY, applied boolean NOT NULL DEFAULT false)")
	pool := runtimeTestPool(t, db)
	defer pool.Close()
	// Register and enqueue with no worker launched, then shut down the
	// executor and start the production adapter on the existing DBOS state.
	executor, err := dbos.NewContext(t.Context(), dbos.Config{AppName: "approval-restart", SystemDBPool: pool, DatabaseSchema: databaseSchema, ApplicationVersion: runtimeVersion})
	if err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{ctx: executor, queue: "approval-restart-approval"}
	dbos.RegisterWorkflow(executor, func(ctx dbos.Context, id string) (string, error) { return id, nil }, dbos.WithWorkflowName(workflowName))
	if _, err = dbos.RegisterQueue(executor, runtime.queue, dbos.WithWorkerConcurrency(2)); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO approval_event(id) VALUES ('persistent')"); err != nil {
		t.Fatal(err)
	}
	if err = runtime.EnqueueTx(t.Context(), tx, "persistent"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = runtime.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := Start(t.Context(), pool, "approval-restart", func(ctx context.Context, id string) error {
		_, err := db.ExecContext(ctx, "UPDATE approval_event SET applied=true WHERE id=$1", id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	handle, err := dbos.RetrieveWorkflow[string](restarted.ctx, "persistent")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := handle.GetResult(dbos.WithHandleTimeout(15 * time.Second)); err != nil || result != "persistent" {
		t.Fatalf("committed event not recovered: %q %v", result, err)
	}
	var applied bool
	if err = db.QueryRow("SELECT applied FROM approval_event WHERE id='persistent'").Scan(&applied); err != nil || !applied {
		t.Fatalf("recovered event not applied: %v %v", applied, err)
	}
}

// A callback may apply a predecessor and enqueue the corresponding successor
// in one domain transaction. DBOS receives that enqueue as an external
// transaction operation, even though the callback runs in a durable step.
func TestCallbackCanEnqueueDependentEvent(t *testing.T) {
	db := testdb.Start(t).Open(t, "CREATE TABLE approval_event (id text PRIMARY KEY, applied boolean NOT NULL DEFAULT false)")
	pool := runtimeTestPool(t, db)
	defer pool.Close()
	var active atomic.Pointer[Runtime]
	var attempts atomic.Int32
	runtime, err := Start(t.Context(), pool, "approval-dependent-test", func(ctx context.Context, id string) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(ctx, "UPDATE approval_event SET applied=true WHERE id=$1", id); err != nil {
			return err
		}
		if id == "parent" {
			if _, err = tx.ExecContext(ctx, "INSERT INTO approval_event(id) VALUES ('dependent')"); err != nil {
				return err
			}
			if err = active.Load().EnqueueTx(ctx, tx, "dependent"); err != nil {
				return err
			}
			if attempts.Add(1) == 1 {
				return errors.New("retry parent transaction after rollback")
			}
		}
		return tx.Commit()
	})
	if err != nil {
		t.Fatal(err)
	}
	active.Store(runtime)
	defer runtime.Close()
	enqueueRuntimeTestEvent(t, db, runtime, "parent")
	parent, err := dbos.RetrieveWorkflow[string](runtime.ctx, "parent")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := parent.GetResult(dbos.WithHandleTimeout(15 * time.Second)); err != nil || result != "parent" {
		t.Fatalf("parent result %q: %v", result, err)
	}
	dependent, err := dbos.RetrieveWorkflow[string](runtime.ctx, "dependent")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := dependent.GetResult(dbos.WithHandleTimeout(15 * time.Second)); err != nil || result != "dependent" {
		t.Fatalf("dependent result %q: %v", result, err)
	}
	var applied int
	if err := db.QueryRow(`SELECT count(*) FROM approval_event WHERE applied`).Scan(&applied); err != nil || applied != 2 || attempts.Load() != 2 {
		t.Fatalf("applied=%d parent attempts=%d: %v", applied, attempts.Load(), err)
	}
}

func TestExhaustedStepRetriesRecoverAfterRestart(t *testing.T) {
	db := testdb.Start(t).Open(t, "CREATE TABLE approval_event (id text PRIMARY KEY, applied boolean NOT NULL DEFAULT false)")
	pool := runtimeTestPool(t, db)
	defer pool.Close()
	var attempts atomic.Int32
	runtime, err := Start(t.Context(), pool, "approval-outage-test", func(context.Context, string) error {
		attempts.Add(1)
		return errors.New("domain processing unavailable")
	})
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	// The retry enqueue and its DBOS step checkpoint must survive a failed
	// database transaction. A sequence increment survives rollback, letting
	// the first retry enqueue raise a genuine PostgreSQL serialization error.
	if _, err = db.Exec(`CREATE SEQUENCE retry_enqueue_attempts;
CREATE FUNCTION fail_first_retry_enqueue() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.workflow_uuid LIKE 'zon-approval-retry-%' THEN
        IF nextval('retry_enqueue_attempts') = 1 THEN
            RAISE EXCEPTION 'injected retry enqueue serialization failure' USING ERRCODE='40001';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER fail_first_retry_enqueue BEFORE INSERT ON zon_approval.workflow_status
FOR EACH ROW EXECUTE FUNCTION fail_first_retry_enqueue()`); err != nil {
		t.Fatal(err)
	}
	enqueueRuntimeTestEvent(t, db, runtime, "long-outage")
	first, err := dbos.RetrieveWorkflow[string](runtime.ctx, "long-outage")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = first.GetResult(dbos.WithHandleTimeout(15 * time.Second)); err != nil {
		t.Fatalf("exhausted step could not schedule its retry: %v", err)
	}
	if attempts.Load() != 6 {
		t.Fatalf("expected six failed attempts before delayed retry, got %d", attempts.Load())
	}
	var enqueueAttempts int
	if err = db.QueryRow(`SELECT last_value FROM retry_enqueue_attempts`).Scan(&enqueueAttempts); err != nil || enqueueAttempts < 2 {
		t.Fatalf("retry enqueue did not replay its rolled back transaction: %d %v", enqueueAttempts, err)
	}
	if err = runtime.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := Start(t.Context(), pool, "approval-outage-test", func(ctx context.Context, id string) error {
		_, err := db.ExecContext(ctx, "UPDATE approval_event SET applied=true WHERE id=$1", id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	retryID, _ := nextRetry("long-outage", "long-outage")
	retry, err := dbos.RetrieveWorkflow[string](restarted.ctx, retryID)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := retry.GetResult(dbos.WithHandleTimeout(20 * time.Second)); err != nil || result != "long-outage" {
		t.Fatalf("delayed retry result %q: %v", result, err)
	}
	var applied bool
	if err = db.QueryRow(`SELECT applied FROM approval_event WHERE id='long-outage'`).Scan(&applied); err != nil || !applied {
		t.Fatalf("retried domain event not applied: %v %v", applied, err)
	}
}

func TestRetryBackoffIsBoundedAndReplayStable(t *testing.T) {
	const eventID = "workflow:1"
	workflowID := eventID
	want := retryDelay
	for i := 0; i < 20; i++ {
		next, delay := nextRetry(workflowID, eventID)
		again, repeatedDelay := nextRetry(workflowID, eventID)
		if next == workflowID || next != again || delay != want || delay != repeatedDelay || len(next) > 100 {
			t.Fatalf("retry %d: id %q delay %v, expected stable short ID and %v", i, next, delay, want)
		}
		workflowID = next
		want = min(want*2, maxRetryDelay)
	}
}

func TestRuntimeLoggerOmitsConnectionCredentials(t *testing.T) {
	const password = "private password:/@"
	dsn := "postgres://" + url.UserPassword("identity", password).String() + "@localhost/identity"
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	logger := runtimeLogger(&output, config)
	logger.Error("database diagnostic retained", "database_url", dsn,
		"error", fmt.Errorf("driver failed with %s and %s", dsn, password),
		slog.Group("nested", "details", url.QueryEscape(password)))
	line := output.String()
	for _, secret := range []string{"database_url", dsn, password, url.QueryEscape(password), url.PathEscape(password), strings.TrimPrefix(url.UserPassword("", password).String(), ":")} {
		if strings.Contains(line, secret) {
			t.Fatal("connection configuration leaked in diagnostic log")
		}
	}
	if !strings.Contains(line, "database diagnostic retained") || !strings.Contains(line, "driver failed") || !strings.Contains(line, "[redacted]") {
		t.Fatal("redacted diagnostic should still report the failure")
	}
}

func TestConcurrentRuntimesRecoverPendingEvents(t *testing.T) {
	db := testdb.Start(t).Open(t, "CREATE TABLE approval_event (id text PRIMARY KEY, applied boolean NOT NULL DEFAULT false)")
	firstPool := runtimeTestPool(t, db)
	defer firstPool.Close()
	secondPool := runtimeTestPool(t, db)
	defer secondPool.Close()
	apply := func(ctx context.Context, id string) error {
		_, err := db.ExecContext(ctx, "UPDATE approval_event SET applied=true WHERE id=$1 AND NOT applied", id)
		return err
	}
	started := make(chan string, 2)
	first, err := Start(t.Context(), firstPool, "approval-replicas-test", func(ctx context.Context, id string) error {
		if id == "first-worker" {
			return apply(ctx, id)
		}
		started <- id
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	await := func(runtime *Runtime, id string) {
		t.Helper()
		handle, err := dbos.RetrieveWorkflow[string](runtime.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if result, err := handle.GetResult(dbos.WithHandleTimeout(20 * time.Second)); err != nil || result != id {
			t.Fatalf("workflow %q result %q: %v", id, result, err)
		}
	}
	enqueueRuntimeTestEvent(t, db, first, "first-worker")
	await(first, "first-worker")
	// Occupy both local worker slots. The second replica launches against
	// the same engine database and recovers the pending work while the first
	// workers are still running, as during a replacement pod rollout.
	for _, id := range []string{"interrupted-one", "interrupted-two"} {
		enqueueRuntimeTestEvent(t, db, first, id)
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(10 * time.Second):
			t.Fatal("first runtime did not begin both workflows")
		}
	}
	second, err := Start(t.Context(), secondPool, "approval-replicas-test", apply)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	await(second, "interrupted-one")
	await(second, "interrupted-two")
	if err = first.Close(); err != nil {
		t.Fatal(err)
	}
	enqueueRuntimeTestEvent(t, db, second, "second-worker")
	await(second, "second-worker")
	var applied int
	if err = db.QueryRow(`SELECT count(*) FROM approval_event WHERE applied`).Scan(&applied); err != nil || applied != 4 {
		t.Fatalf("replica recovery applied %d events: %v", applied, err)
	}
}

func enqueueRuntimeTestEvent(t *testing.T, db *sql.DB, runtime *Runtime, id string) {
	t.Helper()
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(t.Context(), "INSERT INTO approval_event(id) VALUES ($1)", id); err != nil {
		t.Fatal(err)
	}
	if err = runtime.EnqueueTx(t.Context(), tx, id); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeInvalidConfiguration(t *testing.T) {
	if _, err := Start(t.Context(), nil, "approval-test", func(context.Context, string) error { return nil }); err == nil {
		t.Fatal("invalid runtime accepted")
	}
	db := testdb.Start(t).Open(t, "")
	pool := runtimeTestPool(t, db)
	for _, name := range []string{"DBOS__CLOUD", "DBOS__APPVERSION", "DBOS__VMID"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "true")
			if _, err := Start(t.Context(), pool, "approval-test", func(context.Context, string) error { return nil }); err == nil {
				t.Fatal("unsupported DBOS environment override accepted")
			}
		})
	}
	pool.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := Start(ctx, pool, "approval-test", func(context.Context, string) error { return nil }); err == nil {
		t.Fatal("closed connection pool accepted")
	}
}
