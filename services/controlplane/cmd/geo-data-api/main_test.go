package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/geodata"
)

func TestManagedSnapshotBucketWaitsForProvider(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/snapshots" {
			http.Error(w, "unexpected bucket request", http.StatusBadRequest)
			return
		}
		if attempts.Add(1) == 1 {
			http.Error(w, "provider not ready", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client, err := blobstore.New(server.URL, "snapshots", "test-access", "test-secret", "us-east-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := waitForManagedSnapshotBucket(t.Context(), client); err != nil {
		t.Fatal(err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("bucket creation attempts = %d, want 2", got)
	}
}

func TestSecretFileRequiresNonemptyFile(t *testing.T) {
	t.Setenv("GEO_TEST_SECRET_FILE", "")
	if _, err := secretFile("GEO_TEST_SECRET_FILE"); err == nil {
		t.Fatal("missing path accepted")
	}
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEO_TEST_SECRET_FILE", path)
	if _, err := secretFile("GEO_TEST_SECRET_FILE"); err == nil {
		t.Fatal("empty secret accepted")
	}
	if err := os.WriteFile(path, []byte("token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := secretFile("GEO_TEST_SECRET_FILE")
	if err != nil || got != "token" {
		t.Fatalf("secret=%q err=%v", got, err)
	}
}

func TestIdentityKeyFileDecodesMountedSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity-key")
	raw := []byte("01234567890123456789012345678901")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(raw)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEO_APPLICATION_IDENTITY_KEY_FILE", path)
	got, err := identityKeyFile("GEO_APPLICATION_IDENTITY_KEY_FILE")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(raw) {
		t.Fatalf("identity key = %q, want decoded key", got)
	}
}

func setLocalSnapshotEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GEO_SNAPSHOT_STORAGE_ENDPOINT", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_BUCKET", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_REGION", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_PREFIX", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_ACCESS_KEY_FILE", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_SECRET_KEY_FILE", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_DIR", dir)
	return dir
}

func TestSnapshotStoreFromEnvUsesLocalDirectoryWhenS3IsUnset(t *testing.T) {
	setLocalSnapshotEnv(t)
	store, prefix, err := snapshotStoreFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if _, local := store.(*geosnapshot.DirStore); !local || prefix != "" {
		t.Fatalf("store=%v prefix=%q, want local store and empty prefix", store, prefix)
	}
}

func TestSnapshotStoreFromEnvRejectsPartialS3Configuration(t *testing.T) {
	for name, value := range map[string]string{
		"GEO_SNAPSHOT_STORAGE_ENDPOINT": "https://s3.example.test",
		"GEO_SNAPSHOT_STORAGE_PREFIX":   "private/geo",
	} {
		t.Run(name, func(t *testing.T) {
			setLocalSnapshotEnv(t)
			t.Setenv(name, value)
			if _, _, err := snapshotStoreFromEnv(); err == nil {
				t.Fatal("partial S3 configuration fell back to local storage")
			}
		})
	}
}

func TestConfiguredS3ExcludesLocalSnapshotHistory(t *testing.T) {
	dir := setLocalSnapshotEnv(t)
	local, err := geosnapshot.NewDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	const content = `{"type":"FeatureCollection","features":[]}`
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	localSnapshot, err := geosnapshot.Write(t.Context(), local, "", []byte(content), now)
	if err != nil {
		t.Fatal(err)
	}

	const prefix = "remote/geo"
	const bucketPath = "/snapshots"
	objects := map[string][]byte{}
	var mu sync.Mutex
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet && r.URL.Path == bucketPath && r.URL.Query().Get("prefix") == prefix+"/" {
			fmt.Fprint(w, "<ListBucketResult>")
			for key := range objects {
				fmt.Fprintf(w, "<Contents><Key>%s</Key></Contents>", key)
			}
			fmt.Fprint(w, "</ListBucketResult>")
			return
		}
		key, ok := strings.CutPrefix(r.URL.Path, bucketPath+"/")
		if !ok || !strings.HasPrefix(key, prefix+"/") {
			http.Error(w, "unexpected snapshot path", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "read test upload", http.StatusBadRequest)
				return
			}
			objects[key] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			body, ok := objects[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer s3.Close()
	t.Setenv("GEO_SNAPSHOT_STORAGE_ENDPOINT", s3.URL)
	t.Setenv("GEO_SNAPSHOT_STORAGE_BUCKET", "snapshots")
	t.Setenv("GEO_SNAPSHOT_STORAGE_REGION", "us-east-1")
	t.Setenv("GEO_SNAPSHOT_STORAGE_PREFIX", "/"+prefix+"/")
	for _, name := range []string{"ACCESS_KEY_FILE", "SECRET_KEY_FILE"} {
		file := filepath.Join(t.TempDir(), "test-credential")
		if err := os.WriteFile(file, []byte("synthetic-key"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GEO_SNAPSHOT_STORAGE_"+name, file)
	}
	active, activePrefix, err := snapshotStoreFromEnv()
	if err != nil || activePrefix != prefix {
		t.Fatalf("S3 configuration failed: prefix=%q, err=%v", activePrefix, err)
	}
	remote, err := geosnapshot.WriteForAccount(t.Context(), active, activePrefix, []byte(content), now.Add(time.Hour), geodata.DefaultOperatorAccountID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := geosnapshot.ReadByID(t.Context(), active, activePrefix, remote.SnapshotID); err != nil {
		t.Fatalf("could not read the S3 snapshot: %v", err)
	}
	if _, err := geosnapshot.ReadByID(t.Context(), active, activePrefix, localSnapshot.SnapshotID); !errors.Is(err, geosnapshot.ErrSnapshotNotFound) {
		t.Fatalf("S3 read should exclude the local snapshot: %v", err)
	}
	if _, err := geosnapshot.ReadByID(t.Context(), local, "", remote.SnapshotID); !errors.Is(err, geosnapshot.ErrSnapshotNotFound) {
		t.Fatalf("S3 export wrote to the local directory: %v", err)
	}
	handler, err := geodata.NewHandlerWithSnapshotStore(struct{ geodata.Store }{}, "synthetic-token", active, activePrefix)
	if err != nil {
		t.Fatal(err)
	}
	list := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/geo/snapshots", nil)
		r.Header.Set(geodata.InternalAuthHeader, "synthetic-token")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	response := list()
	var snapshots geodata.SnapshotList
	if response.Code != http.StatusOK || json.NewDecoder(response.Body).Decode(&snapshots) != nil ||
		len(snapshots.Snapshots) != 1 || snapshots.Snapshots[0].SnapshotID != remote.SnapshotID {
		t.Fatalf("snapshot list did not exclusively use S3: status=%d, list=%+v", response.Code, snapshots)
	}
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/geo/snapshots/"+remote.SnapshotID, nil)
	req.Header.Set(geodata.InternalAuthHeader, "synthetic-token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("S3 delete returned %d: %s", rec.Code, rec.Body)
	}
	mu.Lock()
	remaining := len(objects)
	mu.Unlock()
	if remaining != 0 {
		t.Fatalf("S3 delete left %d objects", remaining)
	}
	if _, err := geosnapshot.Read(t.Context(), local, ""); err != nil {
		t.Fatalf("S3 delete changed the local snapshot: %v", err)
	}
	s3.Close()
	if unavailable := list(); unavailable.Code != http.StatusBadGateway {
		t.Fatalf("S3 outage should fail the list: %d %s", unavailable.Code, unavailable.Body)
	}
}

func TestIdentityKeyFileRejectsInvalidEncoding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity-key")
	if err := os.WriteFile(path, []byte("not-base64\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEO_APPLICATION_IDENTITY_KEY_FILE", path)
	if _, err := identityKeyFile("GEO_APPLICATION_IDENTITY_KEY_FILE"); err == nil {
		t.Fatal("invalid identity key encoding accepted")
	}
}
