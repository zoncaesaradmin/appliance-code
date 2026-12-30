// Package auditops owns audit export jobs, checkpoints, and retention prune.
package auditops

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/logging"
	"appliance-code/services/controlplane/internal/storage"
)

const (
	OperationKindAuditExport storage.OperationKind = "audit.export"
	exportSchemaVersion                            = 1
)

var ErrNotReady = errors.New("auditops: export not ready")

type Service struct {
	store       storage.AuditStore
	operations  storage.OperationsStore
	dataDir     string
	retention   time.Duration
	logger      logging.Logger
	now         func() time.Time
	objectStore *blobstore.Client
	db          storage.DB
	maintenance storage.MaintenanceStore
	incomplete  interface {
		IncompleteOperations(context.Context, storage.OperationKind) ([]string, error)
	}
}

func NewService(store storage.AuditStore, operations storage.OperationsStore, dataDir string, retentionDays int, logger logging.Logger) (*Service, error) {
	if store == nil {
		return nil, errors.New("auditops: audit store is required")
	}
	if operations == nil {
		return nil, errors.New("auditops: operations store is required")
	}
	if logger == nil {
		return nil, errors.New("auditops: logger is required")
	}
	if retentionDays < 90 {
		retentionDays = 90
	}
	if retentionDays > 3650 {
		retentionDays = 3650
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "audit-exports"), 0o750); err != nil {
		return nil, fmt.Errorf("auditops: creating export directory: %w", err)
	}
	return &Service{
		store:      store,
		operations: operations,
		dataDir:    dataDir,
		retention:  time.Duration(retentionDays) * 24 * time.Hour,
		logger:     logger,
		now:        time.Now,
	}, nil
}

// UseSharedStorage enables recoverable export jobs and an object store that
// every control-plane replica can read.
func (s *Service) UseSharedStorage(db storage.DB, client *blobstore.Client, maintenance storage.MaintenanceStore) error {
	incomplete, ok := s.operations.(interface {
		IncompleteOperations(context.Context, storage.OperationKind) ([]string, error)
	})
	if !ok || db == nil || client == nil {
		return errors.New("auditops: shared exports require durable operations and object storage")
	}
	s.db, s.objectStore, s.incomplete, s.maintenance = db, client, incomplete, maintenance
	return nil
}

func (s *Service) StartExport(ctx context.Context, ownerID string) (storage.Operation, error) {
	op := storage.Operation{
		ID:        uuid.Must(uuid.NewV7()).String(),
		Kind:      OperationKindAuditExport,
		OwnerID:   ownerID,
		Status:    storage.OperationStatusPending,
		CreatedAt: s.now().UTC(),
		UpdatedAt: s.now().UTC(),
	}
	if err := s.operations.Create(ctx, op); err != nil {
		return storage.Operation{}, err
	}
	if s.objectStore == nil {
		go func() {
			if err := s.runExport(context.Background(), op.ID); err != nil {
				s.failExport(context.Background(), op.ID, err)
			}
		}()
	}
	return op, nil
}

func (s *Service) GetExport(ctx context.Context, id string) (storage.Operation, error) {
	op, err := s.operations.Get(ctx, id)
	if err != nil {
		return storage.Operation{}, err
	}
	if op.Kind != OperationKindAuditExport {
		return storage.Operation{}, storage.ErrNotFound
	}
	return op, nil
}

func (s *Service) ExportContentPath(ctx context.Context, id string) (string, error) {
	op, err := s.GetExport(ctx, id)
	if err != nil {
		return "", err
	}
	if op.Status != storage.OperationStatusSucceeded {
		return "", ErrNotReady
	}
	var result struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(op.ResultBody, &result); err != nil || result.Path == "" {
		return "", fmt.Errorf("auditops: invalid export result")
	}
	return result.Path, nil
}

// OpenExportContent materializes a shared object into a request-scoped local
// file so the HTTP handler can preserve its existing range/download behavior.
func (s *Service) OpenExportContent(ctx context.Context, id string) (string, func(), error) {
	if s.objectStore == nil {
		path, err := s.ExportContentPath(ctx, id)
		return path, func() {}, err
	}
	op, err := s.GetExport(ctx, id)
	if err != nil {
		return "", nil, err
	}
	if op.Status != storage.OperationStatusSucceeded {
		return "", nil, ErrNotReady
	}
	var result struct {
		ObjectKey string `json:"objectKey"`
		Path      string `json:"path"`
	}
	if err := json.Unmarshal(op.ResultBody, &result); err != nil {
		return "", nil, fmt.Errorf("auditops: invalid shared export result")
	}
	if result.ObjectKey == "" && result.Path == filepath.Join(s.dataDir, "audit-exports", id+".jsonl") {
		result.ObjectKey = exportObjectKey(id)
	}
	attempt := strings.TrimSuffix(strings.TrimPrefix(result.ObjectKey, "audit-exports/"+id+"/"), ".jsonl")
	_, attemptErr := uuid.Parse(attempt)
	if result.ObjectKey != exportObjectKey(id) && (attemptErr != nil || result.ObjectKey != "audit-exports/"+id+"/"+attempt+".jsonl") {
		return "", nil, fmt.Errorf("auditops: invalid shared export result")
	}
	response, _, err := s.objectStore.Get(ctx, result.ObjectKey, "")
	if err != nil {
		if errors.Is(err, blobstore.ErrNotFound) && result.Path == filepath.Join(s.dataDir, "audit-exports", id+".jsonl") {
			if _, statErr := os.Stat(result.Path); statErr == nil {
				return result.Path, func() {}, nil
			}
		}
		return "", nil, err
	}
	defer response.Body.Close()
	file, err := os.CreateTemp(s.dataDir, "audit-download-*.jsonl")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(file.Name()) }
	_, err = io.Copy(file, response.Body)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return file.Name(), cleanup, nil
}

func exportObjectKey(id string) string { return "audit-exports/" + id + ".jsonl" }

func (s *Service) runExport(ctx context.Context, id string) error {
	if err := s.operations.UpdateStatus(ctx, id, storage.OperationStatusRunning, nil, nil); err != nil {
		return err
	}
	path := filepath.Join(s.dataDir, "audit-exports", id+".jsonl")
	var file *os.File
	var err error
	if s.objectStore != nil {
		file, err = os.CreateTemp(filepath.Dir(path), id+"-*.jsonl")
	} else {
		file, err = os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o640)
	}
	if err != nil {
		return err
	}
	defer file.Close()
	if s.objectStore != nil {
		defer os.Remove(file.Name())
	}

	lastSeq, lastHash, err := s.store.LatestSequence(ctx)
	if err != nil {
		return err
	}
	header := map[string]any{
		"schemaVersion": exportSchemaVersion,
		"exportedAt":    s.now().UTC().Format(time.RFC3339Nano),
		"lastSequence":  lastSeq,
		"chainHash":     hex.EncodeToString(lastHash),
	}
	if err := writeJSONLine(file, header); err != nil {
		return err
	}

	var since int64
	var count int
	for since < lastSeq {
		batch, err := s.store.ExportEvents(ctx, since, 500)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			break
		}
		for _, event := range batch {
			if event.Sequence > lastSeq {
				since = lastSeq
				break
			}
			row := map[string]any{
				"id": event.ID, "sequence": event.Sequence, "occurredAt": event.OccurredAt.UTC().Format(time.RFC3339Nano),
				"actorOperatorUserId": event.ActorOperatorUserID, "actorType": string(event.ActorType), "authMethod": event.AuthMethod,
				"credentialId": event.CredentialID, "action": event.Action, "targetType": event.TargetType,
				"targetId": event.TargetID, "outcome": string(event.Outcome), "reasonCode": event.ReasonCode,
				"requestId": event.RequestID, "sourceAddr": event.SourceAddr, "severity": string(event.Severity),
			}
			if len(event.Details) > 0 {
				var details any
				if json.Unmarshal(event.Details, &details) == nil {
					row["details"] = details
				}
			}
			if err := writeJSONLine(file, row); err != nil {
				return err
			}
			since = event.Sequence
			count++
		}
	}
	if err := file.Sync(); err != nil {
		return err
	}
	resultFields := map[string]any{
		"path":          path,
		"eventCount":    count,
		"lastSequence":  lastSeq,
		"chainHash":     hex.EncodeToString(lastHash),
		"schemaVersion": exportSchemaVersion,
	}
	if s.objectStore != nil {
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		objectKey := "audit-exports/" + id + "/" + uuid.NewString() + ".jsonl"
		if _, err := s.objectStore.Put(ctx, objectKey, file, info.Size(), "application/x-ndjson"); err != nil {
			return err
		}
		delete(resultFields, "path")
		resultFields["objectKey"] = objectKey
	}
	result, _ := json.Marshal(resultFields)
	return s.operations.UpdateStatus(ctx, id, storage.OperationStatusSucceeded, result, nil)
}

func (s *Service) failExport(ctx context.Context, id string, err error) {
	s.logger.Errorw("audit export failed", "exportId", id, "error", err)
	problem, _ := json.Marshal(map[string]any{"title": "Audit export failed", "detail": err.Error()})
	_ = s.operations.UpdateStatus(ctx, id, storage.OperationStatusFailed, nil, problem)
}

func writeJSONLine(file *os.File, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(b, '\n')); err != nil {
		return err
	}
	return nil
}

// RunCheckpoint records the current chain tip into audit_checkpoints.
func (s *Service) RunCheckpoint(ctx context.Context) error {
	seq, hash, err := s.store.LatestSequence(ctx)
	if err != nil {
		return err
	}
	if seq == 0 {
		return nil
	}
	if latest, err := s.store.LatestCheckpoint(ctx); err == nil && latest.LastSequence == seq {
		return nil
	} else if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return err
	}
	return s.store.CreateCheckpoint(ctx, storage.AuditCheckpoint{
		ID:           uuid.Must(uuid.NewV7()).String(),
		CreatedAt:    s.now().UTC(),
		LastSequence: seq,
		ChainHash:    hash,
	})
}

// RunRetention prunes events older than the configured retention window only
// after a covering checkpoint exists, and never shortens retention.
func (s *Service) RunRetention(ctx context.Context) error {
	cp, err := s.store.LatestCheckpoint(ctx)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	cutoff := s.now().UTC().Add(-s.retention)
	deleted, err := s.store.DeleteOlderThan(ctx, cutoff, cp.LastSequence)
	if err != nil {
		return err
	}
	if deleted > 0 {
		s.logger.Infow("pruned audit events", "deleted", deleted, "cutoff", cutoff, "maxSequence", cp.LastSequence)
	}
	return nil
}

// StartMaintenance runs checkpoint + retention on an interval until ctx ends.
func (s *Service) StartMaintenance(ctx context.Context, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	if interval <= 0 {
		interval = time.Hour
	}
	if s.objectStore != nil {
		workers.Add(1)
		go func() { defer workers.Done(); s.resumeExports(ctx) }()
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		s.runMaintenanceOnce(ctx, interval)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runMaintenanceOnce(ctx, interval)
			}
		}
	}()
	return func() { cancel(); workers.Wait() }
}

func (s *Service) resumeExports(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		ids, err := s.incomplete.IncompleteOperations(ctx, OperationKindAuditExport)
		if err != nil {
			s.logger.Warnw("list incomplete audit exports failed", "error", err)
		}
		for _, id := range ids {
			err := storage.TryLockedTask(ctx, s.db, "audit-export:"+id, func(ctx context.Context) error {
				op, err := s.GetExport(ctx, id)
				if err != nil {
					return err
				}
				if op.Status == storage.OperationStatusPending || op.Status == storage.OperationStatusRunning {
					return s.runExport(ctx, id)
				}
				return ctx.Err()
			})
			if err != nil {
				s.logger.Warnw("resume audit export failed", "exportId", id, "error", err)
			}
			if ctx.Err() != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) runMaintenanceOnce(ctx context.Context, interval time.Duration) {
	if s.db != nil {
		err := storage.WithLockedTask(ctx, s.db, "controlplane-audit-chain", func(ctx context.Context) error {
			now := s.now().UTC()
			if s.maintenance != nil {
				checkpoint, err := s.maintenance.Get(ctx, "audit-maintenance")
				if err != nil && !errors.Is(err, storage.ErrNotFound) {
					return err
				}
				if err == nil && now.Sub(checkpoint.LastRunAt) < interval {
					return nil
				}
			}
			if err := s.RunCheckpoint(ctx); err != nil {
				return err
			}
			if err := s.RunRetention(ctx); err != nil {
				return err
			}
			if s.maintenance != nil {
				return s.maintenance.Save(ctx, storage.MaintenanceCheckpoint{TaskName: "audit-maintenance", LastRunAt: now, UpdatedAt: now})
			}
			return nil
		})
		if err != nil {
			s.logger.Warnw("audit maintenance failed", "error", err)
		}
		return
	}
	if err := s.RunCheckpoint(ctx); err != nil {
		s.logger.Warnw("audit checkpoint failed", "error", err)
	}
	if err := s.RunRetention(ctx); err != nil {
		s.logger.Warnw("audit retention prune failed", "error", err)
	}
}
