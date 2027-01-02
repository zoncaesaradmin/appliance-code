package storage

import (
	"context"
	"errors"
	"testing"
)

type transactionOnlyDB struct {
	DB
	called string
}

func (d *transactionOnlyDB) WithTx(ctx context.Context, fn func(context.Context) error) error {
	d.called = "transaction"
	return fn(ctx)
}

type taskLockDB struct {
	transactionOnlyDB
	name string
}

func (d *taskLockDB) WithLockedTask(ctx context.Context, name string, fn func(context.Context) error) error {
	d.called, d.name = "locked", name
	return fn(ctx)
}

func (d *taskLockDB) TryLockedTask(ctx context.Context, name string, fn func(context.Context) error) error {
	d.called, d.name = "try-locked", name
	return fn(ctx)
}

func (d *taskLockDB) WithSessionTask(ctx context.Context, name string, fn func(context.Context) error) error {
	d.called, d.name = "session", name
	return fn(ctx)
}

func TestTaskLockDispatchAndFallback(t *testing.T) {
	for _, tc := range []struct {
		name   string
		run    func(context.Context, DB, string, func(context.Context) error) error
		shared string
		local  string
	}{
		{"transactional lock", WithLockedTask, "locked", "transaction"},
		{"try lock", TryLockedTask, "try-locked", "transaction"},
		{"session lock", WithSessionTask, "session", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			wantErr := errors.New("task failed")
			calls := 0
			fn := func(got context.Context) error {
				if got != ctx {
					t.Fatal("task context changed")
				}
				calls++
				return wantErr
			}
			shared := &taskLockDB{}
			if err := tc.run(ctx, shared, "test-task", fn); !errors.Is(err, wantErr) || shared.called != tc.shared || shared.name != "test-task" || calls != 1 {
				t.Fatalf("shared dispatch: called=%q name=%q calls=%d err=%v", shared.called, shared.name, calls, err)
			}
			local := &transactionOnlyDB{}
			if err := tc.run(ctx, local, "test-task", fn); !errors.Is(err, wantErr) || local.called != tc.local || calls != 2 {
				t.Fatalf("local fallback: called=%q calls=%d err=%v", local.called, calls, err)
			}
		})
	}
}
