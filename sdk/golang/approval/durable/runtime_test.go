package durable

import (
	"context"
	"database/sql"
	"errors"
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

func TestRuntimeInvalidConfiguration(t *testing.T) {
	if _, err := Start(t.Context(), nil, "approval-test", func(context.Context, string) error { return nil }); err == nil {
		t.Fatal("invalid runtime accepted")
	}
	db := testdb.Start(t).Open(t, "")
	pool := runtimeTestPool(t, db)
	pool.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := Start(ctx, pool, "approval-test", func(context.Context, string) error { return nil }); err == nil {
		t.Fatal("closed connection pool accepted")
	}
}
