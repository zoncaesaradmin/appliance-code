package geosnapshot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"
)

// DeleteStore can remove snapshot objects. Removing an absent key is safe.
type DeleteStore interface {
	Store
	Delete(context.Context, string) error
}

// DeleteForAccount removes a saved copy owned by account. Callers serialize
// deletion with snapshot publication on the same store and prefix.
func DeleteForAccount(ctx context.Context, store DeleteStore, prefix, id, account string) error {
	if store == nil {
		return errors.New("snapshot object store is required")
	}
	if !snapshotIDPattern.MatchString(id) {
		return ErrInvalidSnapshotID
	}
	prefix = normalizePrefix(prefix)
	manifest, err := readSnapshotManifestByID(ctx, store, prefix, id)
	if prefix == "" && errors.Is(err, ErrSnapshotNotFound) {
		prefix = DefaultPrefix
		manifest, err = readSnapshotManifestByID(ctx, store, prefix, id)
	}
	if err != nil {
		return err
	}
	// Older snapshots did not record ownership and may include several
	// accounts' data. Only an explicit owner can delete the saved file.
	if manifest.OperatorAccount == "" || manifest.OperatorAccount != account {
		return ErrSnapshotNotFound
	}

	current, err := readManifest(ctx, store, manifest.CurrentKey)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read current snapshot pointer: %w", err)
	}
	if err == nil && current.ManifestKey == manifest.ManifestKey {
		if err := moveCurrentAfterDelete(ctx, store, prefix, manifest); err != nil {
			return err
		}
	}

	// Keep the ownership record until the payload is gone. A failed delete
	// can be retried even if storage already removed the payload.
	if err := store.Delete(ctx, manifest.ContentKey); err != nil {
		return fmt.Errorf("delete snapshot content: %w", err)
	}
	if err := store.Delete(ctx, manifest.ManifestKey); err != nil {
		return fmt.Errorf("delete snapshot manifest: %w", err)
	}
	return nil
}

func moveCurrentAfterDelete(ctx context.Context, store DeleteStore, prefix string, deleted Manifest) error {
	keys, err := store.List(ctx, prefix)
	if err != nil {
		return fmt.Errorf("list replacement snapshots: %w", err)
	}
	var latest Manifest
	var latestTime time.Time
	for _, key := range keys {
		id := strings.TrimSuffix(key, "/manifest.json")
		if prefix != "" {
			id = strings.TrimSuffix(strings.TrimPrefix(key, prefix+"/"), ".manifest.json")
		}
		_, manifestKey, _ := snapshotObjectKeys(prefix, id)
		if !snapshotIDPattern.MatchString(id) || key != manifestKey || id == deleted.SnapshotID {
			continue
		}
		candidate, err := readSnapshotManifestByID(ctx, store, prefix, id)
		if errors.Is(err, ErrSnapshotNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read replacement snapshot: %w", err)
		}
		if candidate.OperatorAccount != deleted.OperatorAccount {
			continue
		}
		exported, err := time.Parse(time.RFC3339Nano, candidate.ExportedAt)
		if err != nil {
			return fmt.Errorf("read replacement snapshot date: %w", err)
		}
		if latest.SnapshotID == "" || exported.After(latestTime) || (exported.Equal(latestTime) && id > latest.SnapshotID) {
			latest, latestTime = candidate, exported
		}
	}
	if latest.SnapshotID == "" {
		if err := store.Delete(ctx, deleted.CurrentKey); err != nil {
			return fmt.Errorf("delete current snapshot pointer: %w", err)
		}
		return nil
	}
	if _, err := verifySnapshot(ctx, store, latest); err != nil {
		return fmt.Errorf("verify replacement snapshot: %w", err)
	}
	body, err := json.Marshal(latest)
	if err != nil {
		return err
	}
	if _, err := store.Put(ctx, deleted.CurrentKey, bytes.NewReader(body), int64(len(body)), "application/json"); err != nil {
		return fmt.Errorf("publish replacement snapshot pointer: %w", err)
	}
	return nil
}
