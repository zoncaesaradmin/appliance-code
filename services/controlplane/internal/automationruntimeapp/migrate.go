package automationruntimeapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"appliance-code/services/controlplane/internal/auditops"
	"appliance-code/services/controlplane/internal/automationruntimeconfig"
	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/metadatabundle"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
	"github.com/google/uuid"
)

// MigrateLegacyState is called only after the legacy runtime has been stopped.
// Source files are mounted read-only. The shared checkpoint commits with the
// imported records, so a retry can never overwrite post-cutover state.
func MigrateLegacyState(ctx context.Context, cfg automationruntimeconfig.Config) error {
	if cfg.DatabaseDSN == "" {
		return fmt.Errorf("automation migration requires shared storage")
	}
	db, err := sqlstore.OpenPostgres(ctx, cfg.DatabaseDSN, 4, 2, time.Minute)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.EnsureSchema(ctx); err != nil {
		return err
	}
	objects, err := blobstore.New(cfg.BlobEndpoint, "appliance-internal", cfg.BlobAccessKey, cfg.BlobSecretKey, cfg.BlobRegion)
	if err != nil {
		return err
	}
	if err := objects.EnsureBucket(ctx); err != nil {
		return err
	}
	sourceCtx := ctx
	return storage.WithLockedTask(ctx, db, "controlplane-metadata", func(ctx context.Context) error {
		checkpoints := sqlstore.NewMaintenanceStore(db)
		const task = "automation-runtime-migration-v1"
		if _, err := checkpoints.Get(ctx, task); err == nil {
			return nil
		} else if !errors.Is(err, storage.ErrNotFound) {
			return err
		}
		tmp, err := os.MkdirTemp("", "automation-migration-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		source := automationruntimeconfig.SQLitePath(cfg.DataDir)
		local := filepath.Join(tmp, "appliance.db")
		for _, suffix := range []string{"", "-wal"} {
			if err := copyFile(source+suffix, local+suffix); err != nil {
				if suffix != "" && errors.Is(err, os.ErrNotExist) {
					continue
				}
				return err
			}
		}
		legacy, err := sqlstore.OpenSQLite(local)
		if err != nil {
			return err
		}
		defer legacy.Close()
		if err := legacy.EnsureSchema(sourceCtx); err != nil {
			return err
		}
		backup := filepath.Join(tmp, "legacy.db")
		if err := legacy.Backup(sourceCtx, backup); err != nil {
			return err
		}
		digest, err := fileHash(backup)
		if err != nil {
			return err
		}
		archiveKey := "automation-legacy/" + digest + ".db"
		if err := publishVerifiedFile(ctx, objects, backup, archiveKey); err != nil {
			return err
		}
		metadata := sqlstore.NewMetadataBundleStore(legacy)
		if err := metadatabundle.MigrateLegacyArchives(sourceCtx, metadata, objects, cfg.DataDir); err != nil {
			return err
		}
		sharedMetadata := sqlstore.NewMetadataBundleStore(db)
		for _, slot := range []string{"active", "previous"} {
			rec, err := metadata.GetMetadataBundle(sourceCtx, slot)
			if errors.Is(err, storage.ErrNotFound) {
				if slot == "previous" {
					if err := sharedMetadata.ClearMetadataBundle(ctx, slot); err != nil {
						return err
					}
				}
				continue
			}
			if err != nil {
				return err
			}
			if err := sharedMetadata.PutMetadataBundle(ctx, rec); err != nil {
				return err
			}
		}
		sourceOps := sqlstore.NewOperationsStore(legacy)
		targetOps := sqlstore.NewOperationsStore(db)
		ids, err := sourceOps.OperationIDs(sourceCtx, auditops.OperationKindAuditExport)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := uuid.Parse(id); err != nil {
				return fmt.Errorf("invalid legacy export ID")
			}
			op, err := sourceOps.Get(sourceCtx, id)
			if err != nil {
				return err
			}
			if op.Status == storage.OperationStatusSucceeded {
				var result map[string]any
				if err := json.Unmarshal(op.ResultBody, &result); err != nil {
					return err
				}
				path := filepath.Join(cfg.DataDir, "audit-exports", id+".jsonl")
				if result["path"] != path {
					return fmt.Errorf("invalid legacy export path for %s", id)
				}
				key := "audit-exports/" + id + ".jsonl"
				if err := publishVerifiedFile(ctx, objects, path, key); err != nil {
					return err
				}
				delete(result, "path")
				result["objectKey"] = key
				op.ResultBody, err = json.Marshal(result)
				if err != nil {
					return err
				}
			}
			if op.Status == storage.OperationStatusRunning {
				op.Status = storage.OperationStatusPending
			}
			if err := targetOps.Create(ctx, op); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		return checkpoints.Save(ctx, storage.MaintenanceCheckpoint{TaskName: task, LastRunAt: now, UpdatedAt: now, Cursor: archiveKey})
	})
}

func copyFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func fileHash(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	return hex.EncodeToString(hash.Sum(nil)), err
}

func publishVerifiedFile(ctx context.Context, objects *blobstore.Client, path, key string) error {
	digest, err := fileHash(path)
	if err != nil {
		return err
	}
	verify := func() error {
		response, _, err := objects.Get(ctx, key, "")
		if err != nil {
			return err
		}
		defer response.Body.Close()
		hash := sha256.New()
		if _, err := io.Copy(hash, response.Body); err != nil {
			return err
		}
		if hex.EncodeToString(hash.Sum(nil)) != digest {
			return fmt.Errorf("migration object checksum mismatch: %s", key)
		}
		return nil
	}
	if err := verify(); err == nil {
		return nil
	} else if !errors.Is(err, blobstore.ErrNotFound) {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if _, err := objects.Put(ctx, key, file, info.Size(), "application/octet-stream"); err != nil {
		return err
	}
	return verify()
}
