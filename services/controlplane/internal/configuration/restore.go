package configuration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"appliance-code/services/controlplane/internal/storage"
)

var ErrRestorePreviewChanged = errors.New("configuration: restore preview is missing or has changed")

type RestoreSummary struct {
	CustomProfiles   int    `json:"customProfiles"`
	DNSRecords       int    `json:"dnsRecords"`
	DesiredProfileID string `json:"desiredProfileId,omitempty"`
	MetadataVersion  string `json:"metadataVersion,omitempty"`
}

type RestorePreview struct {
	Confirmation string         `json:"confirmation"`
	Current      RestoreSummary `json:"current"`
	Incoming     RestoreSummary `json:"incoming"`
}

// PreviewRestore validates target prerequisites without creating a revision or
// changing live configuration.
func (s *Service) PreviewRestore(ctx context.Context, payload []byte, archiveID, actorID string) (RestorePreview, error) {
	var preview RestorePreview
	err := s.withConfigurationTx(ctx, func(txCtx context.Context) error {
		var err error
		preview, err = s.restorePreview(txCtx, payload, archiveID, actorID)
		return err
	})
	return preview, err
}

// Restore confirms the reviewed source and destination state in the same
// transaction as the replacement. Runtime reconciliation uses committed state.
func (s *Service) Restore(ctx context.Context, payload []byte, archiveID, actorID, confirmation string) (storage.ConfigurationRevision, error) {
	var revision storage.ConfigurationRevision
	if confirmation == "" {
		return revision, ErrRestorePreviewChanged
	}
	err := s.withConfigurationTx(ctx, func(txCtx context.Context) error {
		preview, err := s.restorePreview(txCtx, payload, archiveID, actorID)
		if err != nil {
			return err
		}
		if preview.Confirmation != confirmation {
			return ErrRestorePreviewChanged
		}
		revision, err = s.Replace(txCtx, payload, actorID)
		return err
	})
	if err != nil {
		return storage.ConfigurationRevision{}, err
	}
	applied, err := s.reconcile(ctx, revision)
	if err != nil {
		return revision, err
	}
	return applied, nil
}

func (s *Service) restorePreview(ctx context.Context, payload []byte, archiveID, actorID string) (RestorePreview, error) {
	incoming, canonical, err := validateSnapshot(payload)
	if err != nil {
		return RestorePreview{}, err
	}
	if err := s.validateStagedMetadata(ctx, incoming.Metadata); err != nil {
		return RestorePreview{}, err
	}
	if err := s.validateDNSOwnership(ctx, incoming.DNSRecords); err != nil {
		return RestorePreview{}, err
	}
	current, err := s.snapshot(ctx)
	if err != nil {
		return RestorePreview{}, err
	}
	latest, err := s.Latest(ctx)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return RestorePreview{}, err
	}
	currentPayload, err := json.Marshal(current)
	if err != nil {
		return RestorePreview{}, err
	}
	contextBytes, err := json.Marshal([]string{s.previewID, archiveID, actorID, latest.ID, string(currentPayload), string(canonical)})
	if err != nil {
		return RestorePreview{}, err
	}
	digest := sha256.Sum256(contextBytes)
	return RestorePreview{
		Confirmation: hex.EncodeToString(digest[:]),
		Current:      summarizeConfiguration(current),
		Incoming:     summarizeConfiguration(incoming),
	}, nil
}

func summarizeConfiguration(snapshot Snapshot) RestoreSummary {
	summary := RestoreSummary{
		CustomProfiles: len(snapshot.CustomProfiles), DNSRecords: len(snapshot.DNSRecords),
		DesiredProfileID: snapshot.ProfileActivation.DesiredProfileID,
	}
	if snapshot.Metadata != nil {
		summary.MetadataVersion = snapshot.Metadata.Version
	}
	return summary
}

func (s *Service) validateDNSOwnership(ctx context.Context, incoming []DNSRecord) error {
	records, err := s.stores.DNS.List(ctx)
	if err != nil {
		return fmt.Errorf("configuration: inspect target DNS records: %w", err)
	}
	targetOwned := make(map[string]bool)
	for _, record := range records {
		targetOwned[record.Name] = record.Source != storage.DNSRecordSourceAdmin
	}
	for _, record := range incoming {
		if targetOwned[record.Name] {
			return fmt.Errorf("%w: DNS record %q is managed by the target", ErrIncompatibleSnapshot, record.Name)
		}
	}
	return nil
}
