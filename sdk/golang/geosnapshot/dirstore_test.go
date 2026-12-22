package geosnapshot

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDirStoreWriteListAndRead(t *testing.T) {
	root := t.TempDir()
	store, err := NewDirStore(root)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte(`{"type":"FeatureCollection","features":[]}`)
	manifest, err := Write(context.Background(), store, "", content, time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.ContentKey != manifest.SnapshotID+"/zones.geojson.gz" || manifest.ManifestKey != manifest.SnapshotID+"/manifest.json" || manifest.CurrentKey != "current.json" {
		t.Fatalf("local keys %+v, want snapshot-id directories under the store root", manifest)
	}
	keys, err := store.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{manifest.ContentKey: true, manifest.ManifestKey: true, manifest.CurrentKey: true}
	if len(keys) != 3 {
		t.Fatalf("listed %v, want the three snapshot objects", keys)
	}
	for _, key := range keys {
		if !want[key] {
			t.Fatalf("unexpected key %q in %v", key, keys)
		}
	}
	snapshot, err := Read(context.Background(), store, "")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Manifest != manifest {
		t.Fatalf("read manifest %+v, want %+v", snapshot.Manifest, manifest)
	}
	if _, err := os.Stat(filepath.Join(root, manifest.SnapshotID, "zones.geojson.gz")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "geo", "zones")); err == nil {
		t.Fatal("local snapshots must not create a geo/zones directory")
	}
}

func TestDirStoreReadsLegacyPrefixedSnapshots(t *testing.T) {
	root := t.TempDir()
	store, err := NewDirStore(root)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte(`{"type":"FeatureCollection","features":[]}`)
	manifest, err := Write(context.Background(), store, "geo/zones", content, time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := Read(context.Background(), store, "")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Manifest != manifest {
		t.Fatalf("legacy read manifest %+v, want %+v", snapshot.Manifest, manifest)
	}
}

func TestDirStoreRejectsEscapingKeys(t *testing.T) {
	store, err := NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "/geo/zones/current.json", "../outside", "geo/../outside", "geo\\zones"} {
		if _, err := store.Put(context.Background(), key, strings.NewReader("x"), 1, "text/plain"); err == nil {
			t.Fatalf("Put accepted key %q", key)
		}
		if _, err := store.Get(context.Background(), key); err == nil {
			t.Fatalf("Get accepted key %q", key)
		}
	}
}

func TestDirStoreRequiresExistingAbsoluteDirectory(t *testing.T) {
	if _, err := NewDirStore("relative"); err == nil {
		t.Fatal("relative snapshot directory accepted")
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := NewDirStore(missing); err == nil {
		t.Fatal("missing snapshot directory accepted")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewDirStore(file); err == nil {
		t.Fatal("file path accepted as snapshot directory")
	}
}

func TestDirStorePutRejectsSizeMismatch(t *testing.T) {
	store, err := NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(context.Background(), "geo/zones/current.json", bytes.NewReader([]byte("abc")), 2, "application/json"); err == nil {
		t.Fatal("size mismatch accepted")
	}
	if _, err := store.Get(context.Background(), "geo/zones/current.json"); err == nil {
		t.Fatal("mismatched object was published")
	}
}

func TestDirStoreGetMissingObject(t *testing.T) {
	store, err := NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	body, err := store.Get(context.Background(), "geo/zones/current.json")
	if err == nil {
		_ = body.Close()
		t.Fatal("missing object returned")
	}
	if body != nil {
		_, _ = io.Copy(io.Discard, body)
	}
}
