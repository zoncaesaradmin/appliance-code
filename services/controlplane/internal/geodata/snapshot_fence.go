package geodata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
	"github.com/google/uuid"
)

type snapshotFenceKey struct{}

type snapshotFence struct {
	db        *sql.DB
	owner     string
	uncertain bool
}

// LockSnapshots commits ownership before executing either database or object
// store work. A connection loss cannot grant a second handler ownership while
// the original handler can still mutate the object store. A failed or ambiguous
// object write retains the record for fenced operator reconciliation.
func (s PostgresStore) LockSnapshots(ctx context.Context, try bool) (context.Context, func(), bool, error) {
	if s.DB == nil {
		return ctx, nil, false, errors.New("geo database is required")
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		return ctx, nil, false, errors.New("snapshot owner hostname unavailable")
	}
	fence := &snapshotFence{db: s.DB, owner: uuid.NewString()}
	wait, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	for {
		acquired, err := fence.claim(wait, host)
		if err != nil {
			return ctx, nil, false, err
		}
		if acquired {
			return context.WithValue(ctx, snapshotFenceKey{}, fence), fence.release, true, nil
		}
		if try {
			return ctx, nil, false, nil
		}
		select {
		case <-wait.Done():
			return ctx, nil, false, nil
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (f *snapshotFence) claim(ctx context.Context, host string) (bool, error) {
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SET LOCAL synchronous_commit = on"); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO public.geo_snapshot_fence (owner, owner_host) VALUES ($1::uuid, $2) ON CONFLICT (singleton) DO NOTHING`, f.owner, host)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit snapshot ownership: %w", err)
	}
	return true, nil
}

func (f *snapshotFence) release() {
	if f.uncertain {
		log.Printf("Geo snapshot ownership %s retained after an ambiguous object-store mutation", f.owner)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := f.db.ExecContext(ctx, `DELETE FROM public.geo_snapshot_fence WHERE owner = $1::uuid`, f.owner); err != nil {
		log.Printf("Geo snapshot ownership %s release failed; reconcile the persisted owner", f.owner)
	}
}

func snapshotFenceFrom(ctx context.Context) *snapshotFence {
	fence, _ := ctx.Value(snapshotFenceKey{}).(*snapshotFence)
	return fence
}

// Check and hold the ownership row in the same transaction as the zone data
// operation. An operator cannot retire the owner during its DB mutation.
func bindSnapshotFence(ctx context.Context, tx *sql.Tx) error {
	fence := snapshotFenceFrom(ctx)
	if fence == nil {
		return nil
	}
	var owner string
	if err := tx.QueryRowContext(ctx, `SELECT owner::text FROM public.geo_snapshot_fence WHERE singleton AND owner = $1::uuid FOR SHARE`, fence.owner).Scan(&owner); err != nil {
		return errors.New("snapshot ownership lost or unavailable")
	}
	return nil
}

// Object calls cannot participate in a PostgreSQL transaction. The committed
// ownership row outlives their connections, and a lost response never releases
// it. A manual recovery must first fence the owner and drain its object calls.
func (f *snapshotFence) authorize(ctx context.Context) error {
	var owner string
	if err := f.db.QueryRowContext(ctx, `SELECT owner::text FROM public.geo_snapshot_fence WHERE singleton AND owner = $1::uuid`, f.owner).Scan(&owner); err != nil {
		return errors.New("snapshot ownership lost or unavailable")
	}
	return nil
}

type fencedSnapshotStore struct {
	SnapshotObjectStore
}

func (s fencedSnapshotStore) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) (SnapshotObject, error) {
	fence := snapshotFenceFrom(ctx)
	var previouslyUncertain bool
	if fence != nil {
		if err := fence.authorize(ctx); err != nil {
			return SnapshotObject{}, err
		}
		previouslyUncertain = fence.uncertain
		fence.uncertain = true
	}
	result, err := s.SnapshotObjectStore.Put(ctx, key, body, size, contentType)
	if err == nil && fence != nil {
		fence.uncertain = previouslyUncertain
	}
	return result, err
}

type fencedDeleteStore struct {
	fencedSnapshotStore
	deleteStore geosnapshot.DeleteStore
}

func (s fencedDeleteStore) Delete(ctx context.Context, key string) error {
	fence := snapshotFenceFrom(ctx)
	var previouslyUncertain bool
	if fence != nil {
		if err := fence.authorize(ctx); err != nil {
			return err
		}
		previouslyUncertain = fence.uncertain
		fence.uncertain = true
	}
	err := s.deleteStore.Delete(ctx, key)
	if err == nil && fence != nil {
		fence.uncertain = previouslyUncertain
	}
	return err
}
