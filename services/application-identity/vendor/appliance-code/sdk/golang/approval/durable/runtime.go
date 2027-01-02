// Package durable connects approval domain transactions to the embedded DBOS
// runtime. Workflows carry an immutable event ID; domain records remain the
// authority for permission, approval state, and idempotent application.
package durable

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	workflowName    = "zon-approval-event-v1"
	runtimeVersion  = "zon-approval-v1"
	databaseSchema  = "zon_approval"
	localExecutorID = "local"
	retryPrefix     = "zon-approval-retry-"
	retryDelay      = 5 * time.Second
	maxRetryDelay   = 5 * time.Minute
	maxRetryTier    = 6
	// Preserve the checkpoint name from the original implicit step registration.
	applyStepName = "appliance-code/sdk/golang/approval/durable.Start.func1.1"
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
	// DBOS reads these environment variables even when its configuration is
	// supplied directly. Preserve offline operation and local crash recovery.
	if os.Getenv("DBOS__CLOUD") == "true" ||
		(os.Getenv("DBOS__APPVERSION") != "" && os.Getenv("DBOS__APPVERSION") != runtimeVersion) ||
		(os.Getenv("DBOS__VMID") != "" && os.Getenv("DBOS__VMID") != localExecutorID) {
		return nil, errors.New("unsupported DBOS cloud or executor/version environment override")
	}
	logger := runtimeLogger(os.Stdout, pool.Config())
	executor, err := dbos.NewContext(ctx, dbos.Config{
		AppName:            applicationName,
		SystemDBPool:       pool,
		DatabaseSchema:     databaseSchema,
		ApplicationVersion: runtimeVersion,
		ExecutorID:         localExecutorID,
		Logger:             logger,
	})
	if err != nil {
		return nil, err
	}
	runtime := &Runtime{ctx: executor, queue: applicationName + "-approval"}
	dbos.RegisterWorkflow(executor, func(ctx dbos.Context, eventID string) (string, error) {
		result, err := dbos.RunAsStep(ctx, func(ctx context.Context) (string, error) {
			return eventID, handler(ctx, eventID)
		}, dbos.WithStepName(applyStepName), dbos.WithStepMaxRetries(5))
		if err == nil || ctx.Err() != nil || errors.Is(err, dbos.ErrConflictingWorkflowID) || errors.Is(err, dbos.ErrWorkflowCancelled) {
			return result, err
		}
		// The short step retry budget has been exhausted. Persist a delayed
		// retry on the same queue instead of leaving an unprocessed event in
		// a terminal workflow or keeping a worker occupied during an outage.
		// DBOS checkpoints the child enqueue together with the child row.
		workflowID, idErr := dbos.GetWorkflowID(ctx)
		if idErr != nil {
			return "", errors.Join(err, idErr)
		}
		retryID, delay := nextRetry(workflowID, eventID)
		_, enqueueErr := dbos.Enqueue[string](ctx, runtime.queue, workflowName, eventID,
			dbos.WithEnqueueWorkflowID(retryID), dbos.WithEnqueueDelay(delay))
		if enqueueErr != nil {
			logger.Error("Approval event retry could not be enqueued", "event_id", eventID, "workflow_id", workflowID, "error", enqueueErr)
			return "", errors.Join(err, enqueueErr)
		}
		logger.Warn("Approval event processing deferred", "event_id", eventID, "workflow_id", workflowID, "retry_workflow_id", retryID, "retry_delay", delay.String())
		return eventID, nil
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

func runtimeLogger(writer io.Writer, config *pgxpool.Config) *slog.Logger {
	password := config.ConnConfig.Password
	secrets := []string{config.ConnString(), password, url.QueryEscape(password), url.PathEscape(password), strings.TrimPrefix(url.UserPassword("", password).String(), ":")}
	return slog.New(slog.NewJSONHandler(writer, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == "database_url" {
				return slog.Attr{}
			}
			// A database error may contain a driver config or DSN. Serialize its
			// diagnostic text instead of its underlying structure, then remove
			// connection credentials from both ordinary and grouped strings.
			if err, ok := attr.Value.Any().(error); ok {
				attr.Value = slog.StringValue(err.Error())
			}
			if attr.Value.Kind() == slog.KindString {
				value := attr.Value.String()
				for _, secret := range secrets {
					if secret != "" {
						value = strings.ReplaceAll(value, secret, "[redacted]")
					}
				}
				attr.Value = slog.StringValue(value)
			}
			return attr
		},
	})).With("component", "approval-workflows")
}

// Bound the rate of retry workflows during a long-lived failure. Derive each
// retry's ID from its predecessor, keeping IDs short and replay deterministic.
func nextRetry(workflowID, eventID string) (string, time.Duration) {
	tier := 0
	if workflowID != eventID {
		if suffix, ok := strings.CutPrefix(workflowID, retryPrefix); ok {
			number, _, _ := strings.Cut(suffix, "-")
			if previous, err := strconv.Atoi(number); err == nil && previous >= 0 && previous <= maxRetryTier {
				tier = min(previous+1, maxRetryTier)
			}
		}
	}
	return fmt.Sprintf("%s%d-%x", retryPrefix, tier, sha256.Sum256([]byte(workflowID))), min(retryDelay<<tier, maxRetryDelay)
}

// EnqueueTx atomically records an event's work in the same transaction as
// its domain change. The caller owns commit and rollback.
func (r *Runtime) EnqueueTx(ctx context.Context, tx *sql.Tx, eventID string) error {
	if tx == nil || eventID == "" {
		return errors.New("approval event transaction and ID are required")
	}
	// A reconciliation callback can create another domain event. Its context
	// carries DBOS workflow metadata, but this enqueue belongs to its own
	// SQL transaction, not a new checkpointed step in the current workflow.
	// Keep cancellation and deadlines and omit the workflow context values.
	_, err := dbos.Enqueue[string](dbos.From(r.ctx, transactionContext{ctx}), r.queue, workflowName, eventID,
		dbos.WithEnqueueWorkflowID(eventID), dbos.WithEnqueueTransaction(tx))
	return err
}

type transactionContext struct{ context.Context }

func (transactionContext) Value(any) any { return nil }

func (r *Runtime) Close() error {
	return dbos.Shutdown(r.ctx, 10*time.Second)
}
