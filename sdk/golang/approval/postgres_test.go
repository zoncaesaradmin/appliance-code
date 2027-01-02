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

func TestRepositoryIdempotencyPolicyRevisionAndRollback(t *testing.T) {
	db := testdb.Start(t).Open(t, SchemaSQL)
	ctx := t.Context()
	repo := Repository{}
	now := time.Now()
	rule := Rule{Key: "claim", Mode: ModeManual, Revision: "1"}
	w, err := NewWorkflow("request-one", "user", "user", Scope{AccountID: "account", Kind: "unit", ID: "unit", ParentID: "zone"}, rule, json.RawMessage(`{"claim":true}`), now)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.Insert(ctx, tx, w); err != nil {
		t.Fatal(err)
	}
	if err = repo.BindAlias(ctx, tx, "alias-one", w.ID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"approval_workflows", "approval_events", "approval_request_keys"} {
		var count int
		if err = db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial transaction in %s: %d %v", table, count, err)
		}
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = repo.Insert(ctx, tx, w); err != nil {
		t.Fatal(err)
	}
	if err = repo.BindAlias(ctx, tx, "alias-one", w.ID); err != nil {
		t.Fatal(err)
	}
	loaded, err := ResolveWorkflow(ctx, tx, "alias-one")
	if err != nil || loaded.ID != w.ID {
		t.Fatalf("alias: %+v %v", loaded, err)
	}
	revised, changed, err := loaded.Reevaluate(Rule{Key: "claim", Mode: ModeAuto, Revision: "2"}, "reviewer", "policy updated", loaded.Version, now)
	if err != nil || !changed {
		t.Fatalf("revision: %v", err)
	}
	if err = repo.SavePolicyRevision(ctx, tx, loaded.Version, loaded.Policy, revised); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	loaded, err = ResolveWorkflow(ctx, tx, "alias-one")
	if err != nil || len(loaded.PolicyChanges) != 1 || loaded.Policy.Revision != "2" {
		t.Fatalf("persisted history: %+v %v", loaded, err)
	}
	if err = repo.Insert(ctx, tx, w); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate key: %v", err)
	}
}
