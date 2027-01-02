package approval

import (
	"context"
	"database/sql"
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

type failingEventSink struct {
	err    error
	events []string
}

func (s *failingEventSink) EnqueueTx(_ context.Context, _ *sql.Tx, id string) error {
	s.events = append(s.events, id)
	return s.err
}

func TestRepositoryRejectsInvalidWritesAndRollsBackEventFailure(t *testing.T) {
	db := testdb.Start(t).Open(t, SchemaSQL)
	ctx := t.Context()
	now := time.Now()
	w, err := NewWorkflow("request", "member", "member", Scope{AccountID: "account", Kind: "unit", ID: "unit"}, Rule{Key: "owner", Mode: ModeManual, Revision: "one"}, json.RawMessage(`{}`), now)
	if err != nil {
		t.Fatal(err)
	}
	begin := func() *sql.Tx {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tx
	}
	failure := errors.New("queue unavailable")
	sink := &failingEventSink{err: failure}
	repo := Repository{Sink: sink}
	tx := begin()
	if err = repo.Insert(ctx, tx, w); !errors.Is(err, failure) || len(sink.events) != 1 {
		t.Fatalf("enqueue: %v", err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	tx = begin()
	defer tx.Rollback()
	sink.err = nil
	invalid := w
	invalid.Payload = json.RawMessage(`{`)
	if err = repo.Insert(ctx, tx, invalid); err == nil {
		t.Fatal("invalid payload stored")
	}
	if err = repo.Insert(ctx, tx, w); err != nil {
		t.Fatal(err)
	}
	other := w
	other.ID = "other"
	if err = repo.Insert(ctx, tx, other); err != nil {
		t.Fatal(err)
	}
	if err = repo.BindAlias(ctx, tx, "", "other"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if err = repo.BindAlias(ctx, tx, w.ID, other.ID); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if err = repo.SavePolicyRevision(ctx, tx, w.Version, w.Policy, w); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if err = repo.Save(ctx, tx, w.Version, w); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	invalid.Version++
	if err = repo.Save(ctx, tx, w.Version, invalid); err == nil {
		t.Fatal("invalid update stored")
	}
	if err = ProcessEvent(ctx, tx, w.ID+":1", func(Workflow) error { return failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var processed bool
	if err = db.QueryRow(`SELECT processed_at IS NOT NULL FROM approval_events WHERE id=$1`, w.ID+":1").Scan(&processed); err != nil || processed {
		t.Fatalf("failed event marked processed: %v %v", processed, err)
	}
	tx = begin()
	defer tx.Rollback()
	if _, err = ScanWorkflow(tx.QueryRowContext(ctx, `SELECT '{'::text`)); err == nil {
		t.Fatal("malformed workflow decoded")
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	// An unavailable transaction must surface errors instead of pretending that an
	// alias, event or decision was committed.
	if err = repo.Insert(ctx, tx, Workflow{Request: Request{ID: "third"}, Payload: json.RawMessage(`{}`)}); err == nil {
		t.Fatal("closed insert succeeded")
	}
	if err = repo.BindAlias(ctx, tx, "new-key", w.ID); err == nil {
		t.Fatal("closed alias succeeded")
	}
	next, _, err := w.Review("reviewer", Decision{Status: Approved, Version: w.Version}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.Save(ctx, tx, w.Version, next); err == nil {
		t.Fatal("closed update succeeded")
	}
	if err = ProcessEvent(ctx, tx, w.ID+":1", func(Workflow) error { return nil }); err == nil {
		t.Fatal("closed event succeeded")
	}
}
