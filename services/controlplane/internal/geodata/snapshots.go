package geodata

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"appliance-code/sdk/golang/geosnapshot"
	"github.com/google/uuid"
)

type snapshotLoader interface {
	RestoreZones(context.Context, string, []geosnapshot.Zone) error
}

func loadSnapshot(w http.ResponseWriter, r *http.Request, loader snapshotLoader, store SnapshotObjectStore, prefix, account string) {
	snapshot, err := geosnapshot.ReadByID(r.Context(), store, prefix, r.PathValue("id"))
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
