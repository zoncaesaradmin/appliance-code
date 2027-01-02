package approval

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// SchemaSQL can be installed in each owning domain database. Scope and
// lifecycle fields are searchable while the immutable decision history is
// retained as versioned event snapshots.
const SchemaSQL = `
CREATE TABLE IF NOT EXISTS approval_workflows (
    id text PRIMARY KEY,
    account_id text NOT NULL,
    scope_kind text NOT NULL,
    scope_id text NOT NULL,
    parent_id text NOT NULL,
    workflow_key text NOT NULL,
    target_id text NOT NULL,
    requester_id text NOT NULL,
    version bigint NOT NULL CHECK (version > 0),
    status text NOT NULL CHECK (status IN ('pending','approved','rejected','withdrawn','superseded')),
    activation text NOT NULL CHECK (activation IN ('waiting','effective','closed')),
    body jsonb NOT NULL,
    created_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS approval_workflows_scope_idx ON approval_workflows
 (account_id,scope_kind,scope_id,parent_id,workflow_key,status);
CREATE INDEX IF NOT EXISTS approval_workflows_target_idx ON approval_workflows (target_id,account_id);
CREATE TABLE IF NOT EXISTS approval_request_keys (
    request_key text PRIMARY KEY,
    workflow_id text NOT NULL REFERENCES approval_workflows(id)
);
CREATE TABLE IF NOT EXISTS approval_events (
    id text PRIMARY KEY,
    workflow_id text NOT NULL REFERENCES approval_workflows(id),
    version bigint NOT NULL,
    body jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz,
    UNIQUE (workflow_id,version)
);
`

type EventSink interface {
	EnqueueTx(context.Context, *sql.Tx, string) error
}

// Repository takes a caller-owned transaction for every write. The same
// transaction contains the authoritative domain change and durable event.
type Repository struct {
	Sink EventSink
}

func (r Repository) Insert(ctx context.Context, tx *sql.Tx, w Workflow) error {
	body, err := json.Marshal(w)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO approval_workflows
 (id, account_id, scope_kind, scope_id, parent_id, workflow_key, target_id, requester_id, version, status, activation, body, created_at)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb,$13)`,
		w.ID, w.Scope.AccountID, w.Scope.Kind, w.Scope.ID, w.Scope.ParentID, w.Kind, w.TargetID, w.RequestedBy, w.Version, w.Status, w.Activation, body, w.CreatedAt)
	if err != nil {
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "23505" {
			return ErrConflict
		}
		return err
	}
	if err = r.BindAlias(ctx, tx, w.ID, w.ID); err != nil {
		return err
	}
	return r.record(ctx, tx, w, body)
}

// BindAlias reserves every successful idempotency key for its canonical
// workflow. A different payload must be rejected by the caller before binding.
func (r Repository) BindAlias(ctx context.Context, tx *sql.Tx, key, id string) error {
	if key == "" || id == "" {
		return ErrInvalid
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO approval_request_keys(request_key,workflow_id) VALUES($1,$2) ON CONFLICT(request_key) DO NOTHING`, key, id); err != nil {
		return err
	}
	var existing string
	if err := tx.QueryRowContext(ctx, `SELECT workflow_id FROM approval_request_keys WHERE request_key=$1`, key).Scan(&existing); err != nil {
		return err
	}
	if existing != id {
		return ErrConflict
	}
	return nil
}

// ResolveWorkflow looks up a submission key or canonical request ID. Reviewers
// use LoadWorkflow to address canonical versioned decisions.
func ResolveWorkflow(ctx context.Context, tx *sql.Tx, key string) (Workflow, error) {
	return ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE id=COALESCE((SELECT workflow_id FROM approval_request_keys WHERE request_key=$1),$1) FOR UPDATE`, key))
}

func (r Repository) Save(ctx context.Context, tx *sql.Tx, before int64, w Workflow) error {
	return r.save(ctx, tx, before, w, w.Policy)
}

func (r Repository) SavePolicyRevision(ctx context.Context, tx *sql.Tx, before int64, previous Rule, w Workflow) error {
	if w.Status != Pending || w.Policy == previous || len(w.PolicyChanges) == 0 || w.PolicyChanges[len(w.PolicyChanges)-1].Previous != previous {
		return ErrConflict
	}
	return r.save(ctx, tx, before, w, previous)
}

func (r Repository) save(ctx context.Context, tx *sql.Tx, before int64, w Workflow, previous Rule) error {
	if w.Version != before+1 {
		return ErrConflict
	}
	body, err := json.Marshal(w)
	if err != nil {
		return err
	}
	previousBody, err := json.Marshal(previous)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE approval_workflows SET version=$2,status=$3,activation=$4,body=$5::jsonb
 WHERE id=$1 AND version=$6 AND account_id=$7 AND scope_kind=$8 AND scope_id=$9 AND parent_id=$10 AND workflow_key=$11 AND target_id=$12 AND requester_id=$13 AND body->'payload'=$5::jsonb->'payload' AND body->'policy'=$14::jsonb`,
		w.ID, w.Version, w.Status, w.Activation, body, before, w.Scope.AccountID, w.Scope.Kind, w.Scope.ID, w.Scope.ParentID, w.Kind, w.TargetID, w.RequestedBy, previousBody)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return ErrConflict
	}
	return r.record(ctx, tx, w, body)
}

func (r Repository) record(ctx context.Context, tx *sql.Tx, w Workflow, body []byte) error {
	eventID := w.ID + ":" + strconv.FormatInt(w.Version, 10)
	if _, err := tx.ExecContext(ctx, `INSERT INTO approval_events(id,workflow_id,version,body) VALUES($1,$2,$3,$4::jsonb)`, eventID, w.ID, w.Version, body); err != nil {
		return err
	}
	if r.Sink != nil {
		return r.Sink.EnqueueTx(ctx, tx, eventID)
	}
	return nil
}

func LoadWorkflow(ctx context.Context, tx *sql.Tx, id string) (Workflow, error) {
	return ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows WHERE id=$1 FOR UPDATE`, id))
}

func ScanWorkflow(row interface{ Scan(...any) error }) (Workflow, error) {
	var w Workflow
	var body []byte
	if err := row.Scan(&body); err != nil {
		return w, err
	}
	if err := json.Unmarshal(body, &w); err != nil {
		return w, fmt.Errorf("decode approval workflow: %w", err)
	}
	return w, nil
}

// ProcessEvent holds an event lock and marks the event delivered only when
// the caller's transaction commits all local effects. External delivery must
// still use an idempotency key.
func ProcessEvent(ctx context.Context, tx *sql.Tx, id string, process func(Workflow) error) error {
	w, err := ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_events WHERE id=$1 AND processed_at IS NULL FOR UPDATE`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := process(w); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE approval_events SET processed_at=now() WHERE id=$1`, id)
	return err
}
