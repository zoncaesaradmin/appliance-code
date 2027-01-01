package geodata

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"appliance-code/sdk/golang/geosnapshot"
	"github.com/google/uuid"
)

type snapshotLoader interface {
	RestoreZones(context.Context, string, []geosnapshot.Zone) error
}

func snapshotSelection(w http.ResponseWriter, r *http.Request) (string, bool) {
	var selection struct {
		SnapshotID string `json:"snapshotId"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&selection); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid snapshot selection", http.StatusBadRequest)
		return "", false
	}
	return selection.SnapshotID, true
}

func applyPublishedSnapshot(w http.ResponseWriter, r *http.Request, consumer *SnapshotConsumer, account string) {
	id, ok := snapshotSelection(w, r)
	if !ok {
		return
	}
	result, err := consumer.Apply(r.Context(), account, id)
	switch {
	case errors.Is(err, geosnapshot.ErrInvalidSnapshotID):
		http.Error(w, "invalid snapshot ID", http.StatusBadRequest)
	case errors.Is(err, geosnapshot.ErrSnapshotNotFound):
		http.Error(w, "snapshot not found", http.StatusNotFound)
	case errors.Is(err, errSnapshotWouldRetire), errors.Is(err, errOlderSnapshot), errors.Is(err, errRestoreBusy):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		http.Error(w, "could not verify or apply published snapshot", http.StatusBadGateway)
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}

func loadSnapshot(w http.ResponseWriter, r *http.Request, loader snapshotLoader, store SnapshotObjectStore, prefix, account string) {
	id, ok := snapshotSelection(w, r)
	if !ok {
		return
	}
	var snapshot geosnapshot.Snapshot
	var err error
	if id == "" {
		snapshot, err = geosnapshot.Read(r.Context(), store, prefix)
	} else {
		snapshot, err = geosnapshot.ReadByID(r.Context(), store, prefix, id)
	}
	switch {
	case errors.Is(err, geosnapshot.ErrInvalidSnapshotID):
		http.Error(w, "invalid snapshot ID", http.StatusBadRequest)
		return
	case errors.Is(err, geosnapshot.ErrSnapshotNotFound):
		http.Error(w, "snapshot not found", http.StatusNotFound)
		return
	case err != nil:
		http.Error(w, "could not read or verify the selected snapshot", http.StatusBadGateway)
		return
	}
	if snapshot.Manifest.OperatorAccount != "" && snapshot.Manifest.OperatorAccount != account {
		http.Error(w, "snapshot not found", http.StatusNotFound)
		return
	}
	zones, err := ownedSnapshotZones(snapshot, account)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if err := loader.RestoreZones(r.Context(), account, zones); err != nil {
		if errors.Is(err, errRestoreBusy) {
			http.Error(w, "another Geo write is in progress", http.StatusConflict)
		} else {
			http.Error(w, "could not apply the snapshot to the zone registry", http.StatusServiceUnavailable)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(geosnapshot.LoadResult{SnapshotID: snapshot.Manifest.SnapshotID, ZoneCount: len(zones)})
}

func deleteSnapshot(w http.ResponseWriter, r *http.Request, store geosnapshot.DeleteStore, prefix, account string) {
	err := geosnapshot.DeleteForAccount(r.Context(), store, prefix, r.PathValue("id"), account)
	switch {
	case errors.Is(err, geosnapshot.ErrInvalidSnapshotID):
		http.Error(w, "invalid snapshot ID", http.StatusBadRequest)
	case errors.Is(err, geosnapshot.ErrSnapshotNotFound):
		http.Error(w, "snapshot not found", http.StatusNotFound)
	case err != nil:
		http.Error(w, "could not delete the selected snapshot", http.StatusBadGateway)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func ownedSnapshotZones(snapshot geosnapshot.Snapshot, account string) ([]geosnapshot.Zone, error) {
	zones := make([]geosnapshot.Zone, 0, len(snapshot.Zones))
	for _, zone := range snapshot.Zones {
		id, err := uuid.Parse(zone.ID)
		if err != nil || id.String() != zone.ID {
			return nil, errors.New("snapshot zone IDs must be canonical UUIDs")
		}
		shared := zone.AccessScope == "platform_shared" && zone.OperatorAccountID == DefaultOperatorAccountID
		if zone.AccessScope == "platform_shared" && !shared {
			return nil, errors.New("snapshot contains an invalid shared zone owner")
		}
		if zone.OperatorAccountID == account {
			zones = append(zones, zone)
		} else if !shared {
			return nil, errors.New("snapshot contains private zones outside this operator account")
		}
	}
	if snapshot.Manifest.OperatorAccount == "" && len(zones) == 0 {
		return nil, errors.New("this older snapshot does not identify any zones owned by this operator account")
	}
	return zones, nil
}
