package approval

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestRepositoryAtomicHistory(t *testing.T) {
	db := testdb.Start(t).Open(t, SchemaSQL)
	ctx := t.Context()
	now := time.Now()
	rule, err := (Policy{}).Resolve("claim", "1", ModeManual, ModeManual)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWorkflow("test-claim", "user", "user", Scope{AccountID: "account", Kind: "unit", ID: "unit", ParentID: "zone"}, rule, json.RawMessage(`{"claim":true}`), now)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	repo := Repository{}
	if err := repo.Insert(ctx, tx, w); err != nil {
		t.Fatal(err)
	}
	approved, _, err := w.Review("reviewer", Decision{Status: Approved, Version: w.Version}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, tx, w.Version, approved); err != nil {
		t.Fatal(err)
	}
	effective, _, err := approved.Activate(approved.Version)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, tx, approved.Version, effective); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var events int
	if err := db.QueryRow("SELECT count(*) FROM approval_events WHERE workflow_id=$1", w.ID).Scan(&events); err != nil || events != 3 {
		t.Fatalf("expected three events, got %d %v", events, err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	loaded, err := LoadWorkflow(ctx, tx, w.ID)
	if err != nil || loaded.Status != Approved || loaded.Activation != ActivationEffective {
		t.Fatalf("got %+v %v", loaded, err)
	}
	if err := repo.Save(ctx, tx, approved.Version, effective); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	count := 0
	for i := 0; i < 2; i++ {
		err = ProcessEvent(ctx, tx, w.ID+":1", func(Workflow) error { count++; return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatalf("event applied %d times", count)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
