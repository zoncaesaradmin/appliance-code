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
