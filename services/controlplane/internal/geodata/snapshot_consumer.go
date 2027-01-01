package geodata

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
)

var errSnapshotWouldRetire = errors.New("snapshot would remove existing Zonity IDs; reconcile dependent records before applying")
var errOlderSnapshot = errors.New("published snapshot is older than the applied dataset")

type SnapshotStatus struct {
	Consumer           bool   `json:"consumer"`
	SnapshotID         string `json:"snapshotId,omitempty"`
	ExportedAt         string `json:"exportedAt,omitempty"`
	AppliedAt          string `json:"appliedAt,omitempty"`
	ContentSHA256      string `json:"contentSha256,omitempty"`
	LastError          string `json:"lastError,omitempty"`
	StorageUnavailable bool   `json:"storageUnavailable,omitempty"`
}

type publishedSnapshot struct {
	Source   string
	Manifest geosnapshot.Manifest
	Latest   bool
}

type snapshotReplica interface {
	restorePublished(context.Context, string, []geosnapshot.Zone, *publishedSnapshot) error
	publishedStatus(context.Context, string, string) (SnapshotStatus, error)
}

// SnapshotConsumer retrieves an explicitly configured published dataset. All
// application queries still use the local database. Manual and scheduled
// application use the same verification and transactional restore path.
type SnapshotConsumer struct {
	store     snapshotReplica
	objects   geosnapshot.ObjectStore
	prefix    string
	source    string
	interval  time.Duration
	applyMu   sync.Mutex
	mu        sync.Mutex
	lastError string
}

func NewSnapshotConsumer(store snapshotReplica, objects geosnapshot.ObjectStore, prefix, source string, interval time.Duration) (*SnapshotConsumer, error) {
	if store == nil || objects == nil || prefix == "" || source == "" || interval <= 0 {
		return nil, errors.New("published snapshot source, database and positive synchronization interval required")
	}
	return &SnapshotConsumer{store: store, objects: objects, prefix: prefix, source: source, interval: interval}, nil
}

func (c *SnapshotConsumer) Apply(ctx context.Context, account, id string) (result geosnapshot.LoadResult, err error) {
	// A local lock avoids duplicate fetches. The database transaction also
	// serializes application across Geo replicas.
	if !c.applyMu.TryLock() {
		return result, errRestoreBusy
	}
	defer c.applyMu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if errors.Is(err, errSnapshotWouldRetire) {
			c.lastError = errSnapshotWouldRetire.Error()
		} else if errors.Is(err, errOlderSnapshot) {
			c.lastError = errOlderSnapshot.Error()
		} else if err != nil {
			c.lastError = "Snapshot synchronization failed. The last applied dataset is retained."
		} else {
			c.lastError = ""
		}
	}()
	var snapshot geosnapshot.Snapshot
	if id == "" {
		snapshot, err = geosnapshot.Read(ctx, c.objects, c.prefix)
	} else {
		snapshot, err = geosnapshot.ReadByID(ctx, c.objects, c.prefix, id)
	}
	if err != nil {
		return result, err
	}
	if snapshot.Manifest.OperatorAccount != account {
		return result, geosnapshot.ErrSnapshotNotFound
	}
	zones, err := ownedSnapshotZones(snapshot, account)
	if err != nil {
		return result, err
	}
	publication := &publishedSnapshot{Source: c.source, Manifest: snapshot.Manifest, Latest: id == ""}
	if err := c.store.restorePublished(ctx, account, zones, publication); err != nil {
		return result, err
	}
	return geosnapshot.LoadResult{SnapshotID: snapshot.Manifest.SnapshotID, ZoneCount: len(zones)}, nil
}

func (c *SnapshotConsumer) Status(ctx context.Context, account string) (SnapshotStatus, error) {
	status, err := c.store.publishedStatus(ctx, account, c.source)
	if err != nil {
		return status, err
	}
	c.mu.Lock()
	status.LastError = c.lastError
	c.mu.Unlock()
	return status, nil
}

// Run only after local schema initialization so an unavailable remote source
// never blocks the appliance's HTTP startup or health checks.
func (c *SnapshotConsumer) Run(ctx context.Context) {
	syncNow := func() {
		if ctx.Err() != nil {
			return
		}
		attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		_, err := c.Apply(attempt, DefaultOperatorAccountID, "")
		if err != nil && ctx.Err() == nil {
			log.Print("Geo snapshot synchronization failed; retaining the last applied dataset")
		}
	}
	syncNow()
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			syncNow()
		}
	}
}
