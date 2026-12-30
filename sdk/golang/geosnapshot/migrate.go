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

// MigrateDirectory copies verified completed snapshots into a shared object
// store. The source must be quiesced. Immutable snapshot IDs, account ownership,
// timestamps and compressed content are preserved; only the storage keys change.
// Repeated runs validate existing destination objects and never overwrite a
// conflicting snapshot.
func MigrateDirectory(ctx context.Context, source Store, destination Store, prefix string) (int, error) {
	keys, err := source.List(ctx, "")
	if err != nil {
		return 0, err
	}
	prefix = normalizePrefix(prefix)
	if prefix == "" {
		return 0, errors.New("shared snapshot prefix is required")
	}
	count := 0
	for _, key := range keys {
		if !IsManifestKey(key) {
			continue
		}
		manifest, err := readManifest(ctx, source, key)
		if err != nil {
			return count, err
		}
		sourcePrefix := ""
		if strings.HasSuffix(key, ".manifest.json") {
			sourcePrefix = strings.TrimSuffix(key, "/"+manifest.SnapshotID+".manifest.json")
		}
		sourceSnapshot, err := readSnapshotByID(ctx, source, sourcePrefix, manifest.SnapshotID)
		if err != nil {
			return count, fmt.Errorf("verify local snapshot %q: %w", key, err)
		}
		if sourceSnapshot.Manifest.ManifestKey != key {
			return count, fmt.Errorf("local snapshot manifest key mismatch: %q", key)
		}
		content, err := readObject(ctx, source, manifest.ContentKey, MaxContentBytes+MaxManifestBytes)
		if err != nil {
			return count, err
		}
		if int64(len(content)) != manifest.CompressedBytes {
			return count, errors.New("local snapshot compressed size mismatch")
		}
		manifest.ContentKey, manifest.ManifestKey, manifest.CurrentKey = snapshotObjectKeys(prefix, manifest.SnapshotID)
		if err := copyImmutable(ctx, destination, manifest.ContentKey, content, "application/gzip", MaxContentBytes+MaxManifestBytes); err != nil {
			return count, err
		}
		encoded, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return count, err
		}
		if err := copyImmutable(ctx, destination, manifest.ManifestKey, encoded, "application/json", MaxManifestBytes); err != nil {
			return count, err
		}
		if _, err := readSnapshotByID(ctx, destination, prefix, manifest.SnapshotID); err != nil {
			return count, err
		}
		count++
	}
	// Local and legacy-prefixed pointers can coexist. Keep the most recent
	// verified current snapshot across the existing destination and sources.
	for _, sourcePrefix := range []string{"", DefaultPrefix} {
		current, err := readSnapshot(ctx, source, sourcePrefix)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return count, err
		}
		target, err := readSnapshotManifestByID(ctx, destination, prefix, current.Manifest.SnapshotID)
		if err != nil {
			return count, err
		}
		existing, err := readSnapshot(ctx, destination, prefix)
		if err == nil {
			newTime, newErr := time.Parse(time.RFC3339Nano, target.ExportedAt)
			oldTime, oldErr := time.Parse(time.RFC3339Nano, existing.Manifest.ExportedAt)
			if newErr != nil || oldErr != nil {
				return count, errors.New("invalid snapshot timestamp")
			}
			if !newTime.After(oldTime) {
				continue
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return count, err
		}
		encoded, err := json.Marshal(target)
		if err != nil {
			return count, err
		}
		if _, err := destination.Put(ctx, target.CurrentKey, bytes.NewReader(encoded), int64(len(encoded)), "application/json"); err != nil {
			return count, err
		}
	}
	return count, nil
}

func copyImmutable(ctx context.Context, store Store, key string, data []byte, contentType string, limit int64) error {
	existing, err := readObject(ctx, store, key, limit)
	if err == nil {
		if !bytes.Equal(existing, data) {
			return fmt.Errorf("snapshot destination object %q conflicts with the local source", key)
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err = store.Put(ctx, key, bytes.NewReader(data), int64(len(data)), contentType)
	return err
}
