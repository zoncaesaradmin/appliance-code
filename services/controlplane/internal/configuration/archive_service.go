package configuration

import (
	"context"
	"fmt"
	"sort"

	"appliance-code/services/controlplane/internal/storage"
)

// ArchiveKeyProvider resolves the purpose-separated key used to protect a
// portable configuration archive. Implementations may obtain it from a
// protected local file, an appliance secret, or a cloud key-management
// integration. The key is never persisted in the archive target or manifest.
type ArchiveKeyProvider interface {
	ConfigurationArchiveKey(ctx context.Context) (key []byte, keyID string, err error)
}

// ArchiveService coordinates archive bytes around the backend-neutral
// configuration repository. It deliberately does not know whether the live
// database is appliance-local PostgreSQL or a managed cloud service.
type ArchiveService struct {
	Revisions storage.ConfigurationRevisionStore
	Config    *Service
	Keys      ArchiveKeyProvider
	Target    ArchiveTarget
}

func (s ArchiveService) validateExportDependencies() error {
	if s.Revisions == nil || s.Keys == nil || s.Target == nil {
		return fmt.Errorf("configuration: archive revisions, key provider, and target are required")
	}
	return nil
}

// Export seals and stores one immutable revision. An empty revision ID means
// the current latest revision. Callers must select the target deliberately;
// this service never silently treats same-appliance object storage as an
// off-appliance backup.
func (s ArchiveService) Export(ctx context.Context, revisionID string) (ArchiveManifest, error) {
	if err := s.validateExportDependencies(); err != nil {
		return ArchiveManifest{}, err
	}
	var (
		revision storage.ConfigurationRevision
		err      error
	)
	if revisionID == "" {
		revision, err = s.Revisions.LatestConfigurationRevision(ctx)
	} else {
		revision, err = s.Revisions.GetConfigurationRevision(ctx, revisionID)
	}
	if err != nil {
		return ArchiveManifest{}, fmt.Errorf("configuration: load revision for archive: %w", err)
	}
	key, keyID, err := s.Keys.ConfigurationArchiveKey(ctx)
	if err != nil {
		return ArchiveManifest{}, fmt.Errorf("configuration: resolve archive key: %w", err)
	}
	data, manifest, err := Seal(revision, key, keyID)
	if err != nil {
		return ArchiveManifest{}, err
	}
	if err := s.Target.Put(ctx, manifest, data); err != nil {
		return ArchiveManifest{}, fmt.Errorf("configuration: store archive: %w", err)
	}
	return manifest, nil
}

// Verify reads and authenticates an archive without mutating a destination.
// It is required before an operator authorizes a restore/import operation.
func (s ArchiveService) Verify(ctx context.Context, archiveID string) (ArchiveManifest, error) {
	manifest, _, err := s.ReadVerified(ctx, archiveID)
	return manifest, err
}

// Inventory authenticates each archive in one read. Storage failures for a
// single archive leave the other verified backups available for recovery.
func (s ArchiveService) Inventory(ctx context.Context) (ready []ArchiveManifest, unavailable []string, err error) {
	if err := s.validateExportDependencies(); err != nil {
		return nil, nil, err
	}
	ids, err := s.Target.ListIDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	key, keyID, err := s.Keys.ConfigurationArchiveKey(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("configuration: resolve archive key: %w", err)
	}
	ready = make([]ArchiveManifest, 0, len(ids))
	for _, id := range ids {
		manifest, _, _, err := s.readArchive(ctx, id, key, keyID)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			unavailable = append(unavailable, id)
			continue
		}
		ready = append(ready, manifest)
	}
	sort.Slice(ready, func(i, j int) bool {
		if ready[i].CreatedAt.Equal(ready[j].CreatedAt) {
			return ready[i].ArchiveID < ready[j].ArchiveID
		}
		return ready[i].CreatedAt.After(ready[j].CreatedAt)
	})
	sort.Strings(unavailable)
	return ready, unavailable, nil
}

// ReadVerified returns the original sealed archive bytes only after their
// manifest and ciphertext authenticate with the configured archive key. It is
// used for an explicit operator download; callers must not expose bytes from
// an unverified target object.
func (s ArchiveService) ReadVerified(ctx context.Context, archiveID string) (ArchiveManifest, []byte, error) {
	manifest, data, _, err := s.readVerified(ctx, archiveID)
	return manifest, data, err
}

// ReadPayload returns the desired-state payload from an authenticated archive.
func (s ArchiveService) ReadPayload(ctx context.Context, archiveID string) (ArchiveManifest, []byte, error) {
	manifest, _, payload, err := s.readVerified(ctx, archiveID)
	return manifest, payload, err
}

func (s ArchiveService) readVerified(ctx context.Context, archiveID string) (ArchiveManifest, []byte, []byte, error) {
	if err := s.validateExportDependencies(); err != nil {
		return ArchiveManifest{}, nil, nil, err
	}
	key, keyID, err := s.Keys.ConfigurationArchiveKey(ctx)
	if err != nil {
		return ArchiveManifest{}, nil, nil, fmt.Errorf("configuration: resolve archive key: %w", err)
	}
	return s.readArchive(ctx, archiveID, key, keyID)
}

func (s ArchiveService) readArchive(ctx context.Context, archiveID string, key []byte, keyID string) (ArchiveManifest, []byte, []byte, error) {
	data, err := s.Target.Get(ctx, archiveID)
	if err != nil {
		return ArchiveManifest{}, nil, nil, fmt.Errorf("configuration: read archive: %w", err)
	}
	manifest, payload, err := Open(data, key, keyID)
	if err != nil {
		return ArchiveManifest{}, nil, nil, err
	}
	if manifest.ArchiveID != archiveID {
		return ArchiveManifest{}, nil, nil, fmt.Errorf("configuration: archive identity does not match requested archive")
	}
	return manifest, data, payload, nil
}

// Import verifies/decrypts an archive before sending its canonical payload to
// the configuration import service. replace is explicit because applying an
// archive over an active appliance replaces desired state.
func (s ArchiveService) Import(ctx context.Context, archiveID, actorID string, replace bool) (storage.ConfigurationRevision, error) {
	if s.Config == nil {
		return storage.ConfigurationRevision{}, fmt.Errorf("configuration: archive import service is required")
	}
	_, payload, err := s.ReadPayload(ctx, archiveID)
	if err != nil {
		return storage.ConfigurationRevision{}, err
	}
	if replace {
		return s.Config.ReplaceAndReconcile(ctx, payload, actorID)
	}
	return s.Config.Import(ctx, payload, actorID)
}
