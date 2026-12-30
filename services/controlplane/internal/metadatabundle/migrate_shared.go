package metadatabundle

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/storage"
)

type legacyArchiveReference struct {
	Digest  string `json:"digest"`
	Version string `json:"version"`
}

func legacyReferenceKey(digest string) (string, error) {
	key, err := sharedMetadataKey(digest)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(key, ".tar.zst") + ".legacy.json", nil
}

// MigrateLegacyArchives publishes the current and previous locally installed
// metadata bundles without modifying the SQL records or their original digest.
// The original archive may have been discarded after extraction; the reference
// records the checksum of the new verified pack and retains the original identity.
func MigrateLegacyArchives(ctx context.Context, store storage.MetadataBundleStore, objects *blobstore.Client, dataDir string) error {
	for _, slot := range []string{"active", "previous"} {
		rec, err := store.GetMetadataBundle(ctx, slot)
		if err == storage.ErrNotFound {
			continue
		}
		if err != nil {
			return err
		}
		if rec.InstalledBy == "system" || rec.Signature == "development-only" || strings.HasPrefix(rec.DirectoryPath, "s3:") {
			continue
		}
		referenceKey, err := legacyReferenceKey(rec.Digest)
		if err != nil {
			return err
		}
		// A prior migration attempt may have published the immutable reference.
		// Resolve and verify it rather than changing its archive bytes.
		s := &Service{objectStore: objects, dataDir: os.TempDir()}
		response, _, err := objects.Get(ctx, referenceKey, "")
		if err == nil {
			var ref legacyArchiveReference
			decodeErr := json.NewDecoder(response.Body).Decode(&ref)
			response.Body.Close()
			if decodeErr != nil || ref.Version != rec.MetadataVersion {
				return fmt.Errorf("invalid legacy metadata reference")
			}
			tmp, err := os.MkdirTemp("", "metadata-legacy-cache-")
			if err != nil {
				return err
			}
			s.dataDir = tmp
			_, err = s.loadSharedArchive(ctx, ref.Digest, ref.Version)
			os.RemoveAll(tmp)
			if err != nil {
				return err
			}
			continue
		}
		if err != blobstore.ErrNotFound {
			return err
		}
		path := filepath.Join(dataDir, "metadata-bundles", DirectoryName(rec.MetadataVersion))
		if filepath.Clean(rec.DirectoryPath) != path {
			return fmt.Errorf("invalid legacy metadata directory for %s", slot)
		}
		bundle, err := LoadDirectory(path)
		if err != nil {
			return err
		}
		if bundle.Manifest.Metadata.MetadataVersion != rec.MetadataVersion {
			return fmt.Errorf("legacy metadata version differs for %s", slot)
		}
		tmp, err := os.MkdirTemp("", "metadata-legacy-pack-")
		if err != nil {
			return err
		}
		err = func() error {
			defer os.RemoveAll(tmp)
			archive := filepath.Join(tmp, "bundle.tar.zst")
			if err := PackDirectory(path, archive); err != nil {
				return err
			}
			digest, err := fileDigest(archive)
			if err != nil {
				return err
			}
			key, err := sharedMetadataKey(digest)
			if err != nil {
				return err
			}
			file, err := os.Open(archive)
			if err != nil {
				return err
			}
			defer file.Close()
			stat, err := file.Stat()
			if err != nil {
				return err
			}
			if stat.Size() > maxSharedArchiveBytes {
				return fmt.Errorf("legacy metadata archive exceeds size limit")
			}
			if _, err := objects.Put(ctx, key, file, stat.Size(), "application/zstd"); err != nil {
				return err
			}
			s.dataDir = tmp
			if _, err := s.loadSharedArchive(ctx, digest, rec.MetadataVersion); err != nil {
				return err
			}
			data, err := json.Marshal(legacyArchiveReference{Digest: digest, Version: rec.MetadataVersion})
			if err != nil {
				return err
			}
			_, err = objects.Put(ctx, referenceKey, strings.NewReader(string(data)), int64(len(data)), "application/json")
			return err
		}()
		if err != nil {
			return err
		}
	}
	return nil
}
