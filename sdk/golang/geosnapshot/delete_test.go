package geosnapshot

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type failManifestRemoval struct {
	DeleteStore
	key string
}

func (s *failManifestRemoval) Delete(ctx context.Context, key string) error {
	if key == s.key {
		s.key = ""
		return fs.ErrPermission
	}
	return s.DeleteStore.Delete(ctx, key)
}

func TestDeleteForAccountCanRetryAfterPayloadWasRemoved(t *testing.T) {
	ctx := t.Context()
	local, err := NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const content = `{"type":"FeatureCollection","features":[]}`
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	manifest, err := WriteForAccount(ctx, local, "", []byte(content), now, "owner")
	if err != nil {
		t.Fatal(err)
	}
	store := &failManifestRemoval{DeleteStore: local, key: manifest.ManifestKey}
	if err := DeleteForAccount(ctx, store, "", manifest.SnapshotID, "owner"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("first delete = %v", err)
	}
	if _, err := os.Stat(filepath.Join(local.root, manifest.ContentKey)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("payload was not removed: %v", err)
	}
	if err := DeleteForAccount(ctx, store, "", manifest.SnapshotID, "owner"); err != nil {
		t.Fatalf("retry = %v", err)
	}
	if _, err := ReadByID(ctx, store, "", manifest.SnapshotID); !errors.Is(err, ErrSnapshotNotFound) {
		t.Fatalf("deleted snapshot still loads: %v", err)
	}
}

func TestDirStoreDeleteRejectsPathsThroughAnExternalSymlink(t *testing.T) {
	base, outside := t.TempDir(), t.TempDir()
	store, err := NewDirStore(base)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(outside, "manifest.json")
	if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(t.Context(), "link/manifest.json"); err == nil {
		t.Fatal("delete through an external directory symlink succeeded")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
		t.Fatalf("external file changed: %q, %v", data, err)
	}
}
