package configuration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/storage"
)

type archiveRevisionStore struct{ revision storage.ConfigurationRevision }

func (s archiveRevisionStore) CreateConfigurationRevision(context.Context, storage.ConfigurationRevision) error {
	return nil
}

func TestS3ArchiveInventoryReadsEachObjectOnceAcrossPages(t *testing.T) {
	payload := []byte(`{"apiVersion":"configuration.zon/v1","customProfiles":[],"profileActivation":{},"dnsRecords":[]}`)
	sum := sha256.Sum256(payload)
	revision := storage.ConfigurationRevision{ID: "revision", SchemaVersion: SchemaVersion, Payload: payload, PayloadDigest: "sha256:" + hex.EncodeToString(sum[:])}
	keys := archiveKeyProvider{key: make([]byte, 32)}
	data, manifest, err := Seal(revision, keys.key, "operator-backup-key-v1")
	if err != nil {
		t.Fatal(err)
	}
	badID := "archive-11111111111111111111111111111111"
	const prefix = "backups/"
	var healthyReads, damagedReads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/configurations":
			query := r.URL.Query()
			if query.Get("prefix") != prefix || query.Get("list-type") != "2" {
				t.Errorf("unexpected archive listing query: %v", query)
			}
			switch query.Get("continuation-token") {
			case "":
				_, _ = fmt.Fprintf(w, "<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>next+/=</NextContinuationToken><Contents><Key>%s%s.json</Key></Contents></ListBucketResult>", prefix, badID)
			case "next+/=":
				_, _ = fmt.Fprintf(w, "<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>%s%s.json</Key></Contents></ListBucketResult>", prefix, manifest.ArchiveID)
			default:
				t.Errorf("unexpected continuation token: %q", query.Get("continuation-token"))
				http.Error(w, "invalid continuation token", http.StatusBadRequest)
			}
		case "/configurations/" + prefix + badID + ".json":
			damagedReads.Add(1)
			_, _ = w.Write([]byte("damaged archive"))
		case "/configurations/" + prefix + manifest.ArchiveID + ".json":
			healthyReads.Add(1)
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := blobstore.New(server.URL, "configurations", "fixture-access", "fixture-secret", "us-east-1")
	if err != nil {
		t.Fatal(err)
	}
	service := ArchiveService{
		Revisions: archiveRevisionStore{revision: revision},
		Keys:      keys,
		Target:    S3ArchiveTarget{Client: client, Prefix: prefix},
	}
	ready, unavailable, err := service.Inventory(context.Background())
	if err != nil || len(ready) != 1 || ready[0].ArchiveID != manifest.ArchiveID || len(unavailable) != 1 || unavailable[0] != badID {
		t.Fatalf("Inventory = %#v, %v, %v", ready, unavailable, err)
	}
	if healthyReads.Load() != 1 || damagedReads.Load() != 1 {
		t.Fatalf("archive reads = %d and %d, want one each", healthyReads.Load(), damagedReads.Load())
	}
}
func (s archiveRevisionStore) GetConfigurationRevision(_ context.Context, id string) (storage.ConfigurationRevision, error) {
	if id != s.revision.ID {
		return storage.ConfigurationRevision{}, storage.ErrNotFound
	}
	return s.revision, nil
}
func (s archiveRevisionStore) LatestConfigurationRevision(context.Context) (storage.ConfigurationRevision, error) {
	return s.revision, nil
}
func (s archiveRevisionStore) SetConfigurationRevisionStatus(context.Context, string, string, string, *time.Time) error {
	return nil
}

type archiveKeyProvider struct{ key []byte }

func (p archiveKeyProvider) ConfigurationArchiveKey(context.Context) ([]byte, string, error) {
	return p.key, "operator-backup-key-v1", nil
}

func TestArchiveServiceExportAndVerify(t *testing.T) {
	payload := []byte(`{"apiVersion":"configuration.zon/v1","customProfiles":[],"profileActivation":{},"dnsRecords":[]}`)
	sum := sha256.Sum256(payload)
	revision := storage.ConfigurationRevision{
		ID: "revision-1", SchemaVersion: SchemaVersion, Payload: payload,
		PayloadDigest: "sha256:" + hex.EncodeToString(sum[:]), CreatedAt: time.Now().UTC(),
	}
	service := ArchiveService{
		Revisions: archiveRevisionStore{revision: revision},
		Keys:      archiveKeyProvider{key: make([]byte, 32)},
		Target:    FileArchiveTarget{Root: filepath.Join(t.TempDir(), "archives")},
	}
	manifest, err := service.Export(context.Background(), "")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	verified, err := service.Verify(context.Background(), manifest.ArchiveID)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if verified.ArchiveID != manifest.ArchiveID || verified.PayloadDigest != revision.PayloadDigest {
		t.Fatalf("verified manifest = %#v", verified)
	}
	target := service.Target.(FileArchiveTarget)
	badID := "archive-11111111111111111111111111111111"
	if err := os.WriteFile(target.path(badID), []byte("broken archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	listed, unavailable, err := service.Inventory(context.Background())
	if err != nil || len(listed) != 1 || listed[0].ArchiveID != manifest.ArchiveID || len(unavailable) != 1 || unavailable[0] != badID {
		t.Fatalf("Inventory = %#v, %v, %v", listed, unavailable, err)
	}
}
