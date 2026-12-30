package metadatabundle

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"appliance-code/services/controlplane/internal/storage"
)

const maxSharedArchiveBytes = 128 << 20

func sharedMetadataKey(digest string) (string, error) {
	hash := strings.TrimPrefix(digest, "sha256:")
	if len(hash) != 64 || !strings.HasPrefix(digest, "sha256:") {
		return "", fmt.Errorf("metadatabundle: invalid shared archive digest")
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return "", fmt.Errorf("metadatabundle: invalid shared archive digest")
	}
	return "metadata-bundles/" + hash + ".tar.zst", nil
}

func (s *Service) loadRecord(ctx context.Context, rec storage.MetadataBundleRecord) (*Bundle, error) {
	if s.objectStore == nil {
		return LoadDirectory(rec.DirectoryPath)
	}
	if strings.HasPrefix(rec.DirectoryPath, "s3:") {
		key, err := sharedMetadataKey(rec.Digest)
		if err != nil {
			return nil, err
		}
		if rec.DirectoryPath != "s3:"+key {
			return nil, fmt.Errorf("metadatabundle: invalid shared archive reference")
		}
		return s.loadSharedArchive(ctx, rec.Digest, rec.MetadataVersion)
	}
	if rec.InstalledBy != "system" {
		key, err := legacyReferenceKey(rec.Digest)
		if err != nil {
			return nil, err
		}
		response, _, err := s.objectStore.Get(ctx, key, "")
		if err != nil {
			return nil, fmt.Errorf("metadatabundle: read migrated archive reference: %w", err)
		}
		defer response.Body.Close()
		var ref legacyArchiveReference
		if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&ref); err != nil || ref.Version != rec.MetadataVersion {
			return nil, fmt.Errorf("metadatabundle: invalid migrated archive reference")
		}
		return s.loadSharedArchive(ctx, ref.Digest, ref.Version)
	}
	// Only the signed base metadata tree is authoritative on local disk.
	base, err := BaseMetadataVersion(s.software)
	if err != nil {
		return nil, err
	}
	if rec.MetadataVersion != base || rec.InstalledBy != "system" {
		return nil, fmt.Errorf("metadatabundle: active metadata requires logical migration to shared storage")
	}
	path := filepath.Join(s.dataDir, "metadata-bundles", DirectoryName(base))
	digest, err := dirDigest(path)
	if err != nil {
		return nil, err
	}
	if digest != rec.Digest {
		return nil, fmt.Errorf("metadatabundle: staged base digest differs from active record")
	}
	return LoadDirectory(path)
}

func (s *Service) loadSharedArchive(ctx context.Context, digest, version string) (*Bundle, error) {
	key, err := sharedMetadataKey(digest)
	if err != nil {
		return nil, err
	}
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	root := filepath.Join(s.dataDir, "metadata-cache")
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	dest := filepath.Join(root, strings.TrimPrefix(digest, "sha256:"))
	path := filepath.Join(dest, DirectoryName(version))
	if bundle, err := LoadDirectory(path); err == nil && bundle.Manifest.Metadata.MetadataVersion == version {
		return bundle, nil
	}
	tmp, err := os.MkdirTemp(root, "download-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, "archive.tar.zst")
	file, err := os.OpenFile(archive, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	response, _, err := s.objectStore.Get(ctx, key, "")
	if err != nil {
		file.Close()
		return nil, err
	}
	n, err := io.Copy(file, io.LimitReader(response.Body, maxSharedArchiveBytes+1))
	response.Body.Close()
	closeErr := file.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if n > maxSharedArchiveBytes {
		return nil, fmt.Errorf("metadatabundle: shared archive too large")
	}
	actual, err := fileDigest(archive)
	if err != nil {
		return nil, err
	}
	if actual != digest {
		return nil, fmt.Errorf("metadatabundle: shared archive digest mismatch")
	}
	extracted, err := ExtractArchive(archive, tmp)
	if err != nil {
		return nil, err
	}
	bundle, err := LoadDirectory(extracted)
	if err != nil {
		return nil, err
	}
	if bundle.Manifest.Metadata.MetadataVersion != version {
		return nil, fmt.Errorf("metadatabundle: shared archive version mismatch")
	}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return nil, err
	}
	if err := os.Rename(extracted, path); err != nil {
		return nil, err
	}
	return LoadDirectory(path)
}
