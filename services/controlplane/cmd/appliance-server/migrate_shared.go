package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/metadatabundle"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
)

// This recovery subcommand runs in a protected, non-serving pod with the
// legacy control-plane volume mounted read-only and the original Secrets.
func runMigrateSharedState(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: appliance-server recovery migrate-shared-state")
	}
	ctx := context.Background()
	dataDir := os.Getenv("APPLIANCE_DATA_DIR")
	if !filepath.IsAbs(dataDir) {
		return fmt.Errorf("legacy data directory is required")
	}
	db, err := sqlstore.OpenPostgres(ctx, os.Getenv("APPLIANCE_DATABASE_DSN"), 2, 1, 0)
	if err != nil {
		return fmt.Errorf("open migration database failed")
	}
	defer db.Close()
	objects, err := blobstore.New(os.Getenv("APPLIANCE_BLOB_STORAGE_ENDPOINT"), "appliance-internal", os.Getenv("APPLIANCE_BLOB_STORAGE_ACCESS_KEY"), os.Getenv("APPLIANCE_BLOB_STORAGE_SECRET_KEY"), os.Getenv("APPLIANCE_BLOB_STORAGE_REGION"))
	if err != nil {
		return fmt.Errorf("configure migration object storage: %w", err)
	}
	if err := objects.EnsureBucket(ctx); err != nil {
		return err
	}
	for _, directory := range []string{"audit-exports", "configuration-archives"} {
		entries, err := os.ReadDir(filepath.Join(dataDir, directory))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				return fmt.Errorf("unsupported legacy control-plane entry in %s", directory)
			}
			prefix := directory
			if directory == "configuration-archives" {
				if configured := strings.Trim(os.Getenv("APPLIANCE_CONFIGURATION_ARCHIVE_PREFIX"), "/"); configured != "" {
					prefix = configured
				}
			}
			if err := copyLegacyObject(ctx, objects, filepath.Join(dataDir, directory, entry.Name()), prefix+"/"+entry.Name()); err != nil {
				return err
			}
		}
	}
	if err := metadatabundle.MigrateLegacyArchives(ctx, sqlstore.NewMetadataBundleStore(db), objects, dataDir); err != nil {
		return err
	}
	fmt.Println("legacy control-plane objects verified in shared storage")
	return nil
}

func copyLegacyObject(ctx context.Context, objects *blobstore.Client, path, key string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return err
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	verify := func() error {
		response, _, err := objects.Get(ctx, key, "")
		if err != nil {
			return err
		}
		defer response.Body.Close()
		hash := sha256.New()
		read, err := io.Copy(hash, response.Body)
		if err != nil {
			return err
		}
		if read != size || hex.EncodeToString(hash.Sum(nil)) != digest {
			return fmt.Errorf("legacy object verification failed for %s", key)
		}
		return nil
	}
	if err := verify(); err == nil {
		return nil
	} else if !errors.Is(err, blobstore.ErrNotFound) {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	contentType := "application/x-ndjson"
	if strings.HasSuffix(key, ".json") {
		contentType = "application/json"
	}
	if _, err := objects.Put(ctx, key, file, size, contentType); err != nil {
		return err
	}
	return verify()
}
