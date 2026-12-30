package geosnapshot

import (
	"bytes"
	"testing"
	"time"
)

func TestMigrateDirectoryPreservesSnapshotsAndCurrentAcrossRetries(t *testing.T) {
	oldSource, err := NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	newSource, err := NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	shared, err := NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content := []byte(`{"type":"FeatureCollection","features":[]}`)
	old, err := WriteForAccount(t.Context(), oldSource, "", content, time.Unix(100, 0), "account-a")
	if err != nil {
		t.Fatal(err)
	}
	newer, err := WriteForAccount(t.Context(), newSource, DefaultPrefix, content, time.Unix(200, 0), "account-b")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []Store{oldSource, newSource, oldSource} {
		if count, err := MigrateDirectory(t.Context(), source, shared, DefaultPrefix); err != nil || count != 1 {
			t.Fatalf("copy count=%d: %v", count, err)
		}
	}
	for _, want := range []Manifest{old, newer} {
		snapshot, err := ReadByID(t.Context(), shared, DefaultPrefix, want.SnapshotID)
		if err != nil || snapshot.Manifest.ContentSHA256 != want.ContentSHA256 || snapshot.Manifest.OperatorAccount != want.OperatorAccount {
			t.Fatalf("snapshot identity not preserved: %+v: %v", snapshot.Manifest, err)
		}
	}
	current, err := Read(t.Context(), shared, DefaultPrefix)
	if err != nil || current.Manifest.SnapshotID != newer.SnapshotID {
		t.Fatalf("older migration regressed current: %+v: %v", current.Manifest, err)
	}
	if _, err := ReadByID(t.Context(), oldSource, "", old.SnapshotID); err != nil {
		t.Fatalf("source data was lost: %v", err)
	}
	conflicting := []byte("conflict")
	if _, err := shared.Put(t.Context(), current.Manifest.ContentKey, bytes.NewReader(conflicting), int64(len(conflicting)), "application/gzip"); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateDirectory(t.Context(), newSource, shared, DefaultPrefix); err == nil {
		t.Fatal("conflicting destination was overwritten")
	}
}
