package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"appliance-code/services/controlplane/internal/configuration"
	"appliance-code/services/controlplane/internal/storage"
)

const configurationBackupScope = "configuration"

type configurationBackup struct {
	ID      string                        `json:"id"`
	Scope   string                        `json:"scope"`
	Status  string                        `json:"status"`
	Archive configuration.ArchiveManifest `json:"archive"`
}

func readyConfigurationBackup(manifest configuration.ArchiveManifest) configurationBackup {
	return configurationBackup{ID: manifest.ArchiveID, Scope: configurationBackupScope, Status: "ready", Archive: manifest}
}

func (h *ConfigurationHandlers) CreateBackup(w http.ResponseWriter, r *http.Request) {
	principal, _ := PrincipalFromContext(r.Context())
	revision, err := h.Configuration.Capture(r.Context(), principal.OperatorUserID)
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "configuration_capture_failed", "Configuration capture failed", "")
		return
	}
	manifest, err := h.Archives.Export(r.Context(), revision.ID)
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "configuration_backup_failed", "Configuration backup could not be stored", "")
		return
	}
	verified, err := h.Archives.Verify(r.Context(), manifest.ArchiveID)
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "configuration_backup_verification_failed", "Stored configuration backup could not be verified", "")
		return
	}
	writeJSON(w, http.StatusCreated, readyConfigurationBackup(verified))
}

func (h *ConfigurationHandlers) ListBackups(w http.ResponseWriter, r *http.Request) {
	manifests, unavailable, err := h.Archives.Inventory(r.Context())
	if err != nil {
		WriteProblem(w, r, http.StatusConflict, "configuration_backup_list_failed", "Configuration backup listing failed", "")
		return
	}
	backups := make([]configurationBackup, 0, len(manifests))
	for _, manifest := range manifests {
		backups = append(backups, readyConfigurationBackup(manifest))
	}
	writeJSON(w, http.StatusOK, struct {
		Backups     []configurationBackup `json:"backups"`
		Unavailable []string              `json:"unavailable,omitempty"`
	}{backups, unavailable})
}

func (h *ConfigurationHandlers) InspectBackup(w http.ResponseWriter, r *http.Request) {
	manifest, err := h.Archives.Verify(r.Context(), r.PathValue("archiveID"))
	if err != nil {
		writeConfigurationBackupSourceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, readyConfigurationBackup(manifest))
}

// ExportBackup supplies one verified revision for portable encryption by the
// client. The client generates and retains the external recovery key.
func (h *ConfigurationHandlers) ExportBackup(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ArchiveID string `json:"archiveId,omitempty"`
	}
	if r.ContentLength != 0 && decodeJSON(w, r, &request) != nil {
		writeInvalidConfigurationRestore(w, r)
		return
	}
	if request.ArchiveID == "" {
		h.Capture(w, r)
		return
	}
	manifest, payload, err := h.Archives.ReadPayload(r.Context(), request.ArchiveID)
	if err != nil {
		writeConfigurationBackupSourceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, configurationRevisionResponse{
		ID: manifest.RevisionID, SchemaVersion: manifest.SchemaVersion, Payload: payload,
		PayloadDigest: manifest.PayloadDigest, CreatedAt: manifest.CreatedAt.Format(time.RFC3339Nano),
		Status: "archived",
	})
}

type configurationRestoreSource struct {
	ArchiveID string          `json:"archiveId,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

func (h *ConfigurationHandlers) PreviewBackupRestore(w http.ResponseWriter, r *http.Request) {
	var request configurationRestoreSource
	if err := decodeJSON(w, r, &request); err != nil {
		writeInvalidConfigurationRestore(w, r)
		return
	}
	payload, ok := h.backupRestorePayload(w, r, request)
	if !ok {
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	preview, err := h.Configuration.PreviewRestore(r.Context(), payload, request.ArchiveID, principal.OperatorUserID)
	if err != nil {
		writeConfigurationBackupRestoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (h *ConfigurationHandlers) RestoreBackup(w http.ResponseWriter, r *http.Request) {
	var request struct {
		configurationRestoreSource
		Confirmation string `json:"confirmation"`
	}
	if err := decodeJSON(w, r, &request); err != nil || request.Confirmation == "" {
		writeInvalidConfigurationRestore(w, r)
		return
	}
	payload, ok := h.backupRestorePayload(w, r, request.configurationRestoreSource)
	if !ok {
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	revision, err := h.Configuration.Restore(r.Context(), payload, request.ArchiveID, principal.OperatorUserID, request.Confirmation)
	if err != nil {
		if revision.ID != "" {
			WriteProblem(w, r, http.StatusInternalServerError, "configuration_backup_reconciliation_failed",
				"Configuration was saved but could not be reconciled", "Review the configuration status before attempting another restore.")
			return
		}
		writeConfigurationBackupRestoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Scope        string `json:"scope"`
		RevisionID   string `json:"revisionId"`
		Status       string `json:"status"`
		ApplyMessage string `json:"applyMessage"`
	}{configurationBackupScope, revision.ID, revision.Status, revision.ApplyMessage})
}

func (h *ConfigurationHandlers) backupRestorePayload(w http.ResponseWriter, r *http.Request, source configurationRestoreSource) ([]byte, bool) {
	if (source.ArchiveID == "") == (len(source.Payload) == 0) {
		writeInvalidConfigurationRestore(w, r)
		return nil, false
	}
	if source.ArchiveID == "" {
		return source.Payload, true
	}
	_, payload, err := h.Archives.ReadPayload(r.Context(), source.ArchiveID)
	if err != nil {
		writeConfigurationBackupSourceError(w, r, err)
		return nil, false
	}
	return payload, true
}

func writeInvalidConfigurationRestore(w http.ResponseWriter, r *http.Request) {
	WriteProblem(w, r, http.StatusBadRequest, "configuration_backup_restore_invalid", "Invalid configuration restore request", "")
}

func writeConfigurationBackupSourceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, configuration.ErrArchiveNotFound) {
		WriteProblem(w, r, http.StatusNotFound, "configuration_backup_not_found", "Configuration backup not found", "")
		return
	}
	WriteProblem(w, r, http.StatusConflict, "configuration_backup_unavailable", "Configuration backup could not be verified", "")
}

func writeConfigurationBackupRestoreError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, configuration.ErrInvalidSnapshot):
		writeInvalidConfigurationRestore(w, r)
	case errors.Is(err, configuration.ErrRestorePreviewChanged), errors.Is(err, storage.ErrConflict):
		WriteProblem(w, r, http.StatusConflict, "configuration_backup_preview_changed", "Review a new restore preview", "")
	case errors.Is(err, configuration.ErrIncompatibleSnapshot):
		WriteProblem(w, r, http.StatusConflict, "configuration_backup_incompatible", "Configuration backup is incompatible with this appliance", "")
	default:
		WriteProblem(w, r, http.StatusInternalServerError, "configuration_backup_restore_failed", "Configuration restore failed", "")
	}
}
