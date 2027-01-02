// Package durable connects approval domain transactions to the embedded DBOS
// runtime. Workflows carry an immutable event ID; domain records remain the
// authority for permission, approval state, and idempotent application.
package durable

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	workflowName   = "zon-approval-event-v1"
	runtimeVersion = "zon-approval-v1"
	databaseSchema = "zon_approval"
)

// Handler processes a committed domain event. It must be idempotent because
// an interruption between a domain commit and a DBOS step checkpoint can
// repeat the call. The event ID is the domain's deduplication key.
type Handler func(context.Context, string) error

type Runtime struct {
	ctx   dbos.Context
	queue string
}

// Start uses the domain's PostgreSQL database. The passed pool is owned by
// the caller. DBOS logs must not receive the connection URL or credentials.
// No Conductor, enterprise key, or remote runtime is configured.
func Start(ctx context.Context, pool *pgxpool.Pool, applicationName string, handler Handler) (*Runtime, error) {
	if pool == nil || applicationName == "" || handler == nil {
		return nil, errors.New("invalid approval runtime configuration")
	}
	executor, err := dbos.NewContext(ctx, dbos.Config{
		AppName:            applicationName,
		SystemDBPool:       pool,
		DatabaseSchema:     databaseSchema,
		ApplicationVersion: runtimeVersion,
	})
	if err != nil {
		return nil, err
	}
	runtime := &Runtime{ctx: executor, queue: applicationName + "-approval"}
	dbos.RegisterWorkflow(executor, func(ctx dbos.Context, eventID string) (string, error) {
		return dbos.RunAsStep(ctx, func(ctx context.Context) (string, error) {
			return eventID, handler(ctx, eventID)
		}, dbos.WithStepMaxRetries(5))
	}, dbos.WithWorkflowName(workflowName))
	if _, err = dbos.RegisterQueue(executor, runtime.queue, dbos.WithWorkerConcurrency(2)); err != nil {
		_ = runtime.Close()
		return nil, err
	}
	if err = dbos.Launch(executor); err != nil {
		_ = runtime.Close()
		return nil, err
	}
	return runtime, nil
}

// EnqueueTx atomically records an event's work in the same transaction as
// its domain change. The caller owns commit and rollback.
func (r *Runtime) EnqueueTx(ctx context.Context, tx *sql.Tx, eventID string) error {
	if tx == nil || eventID == "" {
		return errors.New("approval event transaction and ID are required")
	}
	_, err := dbos.Enqueue[string](dbos.From(r.ctx, ctx), r.queue, workflowName, eventID,
		dbos.WithEnqueueWorkflowID(eventID), dbos.WithEnqueueTransaction(tx))
	return err
}

func (r *Runtime) Close() error {
	return dbos.Shutdown(r.ctx, 10*time.Second)
}
