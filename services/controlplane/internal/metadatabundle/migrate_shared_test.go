package metadatabundle_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/metadatabundle"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
	"appliance-code/services/controlplane/internal/version"
)

func TestLegacyMetadataMigrationPreservesRecordIdentity(t *testing.T) {
	source, err := metadatabundle.DevelopmentDirectory()
	if err != nil {
		t.Fatal(err)
	}
	previous := version.Version
	version.Version = "2.4.0"
	defer func() { version.Version = previous }()
	root := t.TempDir()
	prepare := func(path, metadataVersion string) {
		t.Helper()
		if err := os.CopyFS(path, os.DirFS(source)); err != nil {
			t.Fatal(err)
		}
		manifest := filepath.Join(path, "bundle.yaml")
		data, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		contents := strings.ReplaceAll(string(data), "0.0.0-dev", "2.4.0")
		contents = strings.ReplaceAll(contents, "0.0.0.0", metadataVersion)
		if err := os.WriteFile(manifest, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	legacyDir, sharedDir := filepath.Join(root, "legacy"), filepath.Join(root, "shared")
	for _, dir := range []string{legacyDir, sharedDir} {
		prepare(filepath.Join(dir, "metadata-bundles", metadatabundle.DirectoryName("2.4.0.0")), "2.4.0.0")
	}
	db, err := sqlstore.OpenSQLite(filepath.Join(root, "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	store := sqlstore.NewMetadataBundleStore(db)
	old, err := metadatabundle.NewService(db, store, nil, nil, legacyDir)
	if err != nil {
		t.Fatal(err)
	}
	upload := filepath.Join(root, metadatabundle.DirectoryName("2.4.0.1"))
	prepare(upload, "2.4.0.1")
	archive := filepath.Join(root, "upload.tar.zst")
	if err := metadatabundle.PackDirectory(upload, archive); err != nil {
		t.Fatal(err)
	}
	if _, _, err := old.InstallArchive(ctx, audit.SystemActor, archive, "offline-dev"); err != nil {
		t.Fatal(err)
	}
	before, err := store.GetMetadataBundle(ctx, "active")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "read", 500)
				return
			}
			objects[r.URL.Path] = data
			w.WriteHeader(200)
		case http.MethodGet:
			data, ok := objects[r.URL.Path]
			if !ok {
				w.WriteHeader(404)
				return
			}
			w.Write(data)
		default:
			w.WriteHeader(405)
		}
	}))
	defer server.Close()
	client, err := blobstore.New(server.URL, "appliance-internal", "test", "secret", "us-east-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := metadatabundle.MigrateLegacyArchives(ctx, store, client, legacyDir); err != nil {
		t.Fatal(err)
	}
	if err := metadatabundle.MigrateLegacyArchives(ctx, store, client, legacyDir); err != nil {
		t.Fatalf("retry: %v", err)
	}
	shared, err := metadatabundle.NewSharedService(db, store, nil, nil, sharedDir, client)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := shared.ActiveBundle(ctx)
	if err != nil || bundle.Manifest.Metadata.MetadataVersion != "2.4.0.1" {
		t.Fatalf("active metadata: %v", err)
	}
	after, err := store.GetMetadataBundle(ctx, "active")
	if err != nil || after.Digest != before.Digest || after.DirectoryPath != before.DirectoryPath {
		t.Fatalf("original metadata identity not retained: %v", err)
	}
	if _, err := shared.Rollback(ctx, audit.SystemActor); err != nil {
		t.Fatal(err)
	}
	bundle, err = shared.ActiveBundle(ctx)
	if err != nil || bundle.Manifest.Metadata.MetadataVersion != "2.4.0.0" {
		t.Fatalf("rollback: %v", err)
	}
}
