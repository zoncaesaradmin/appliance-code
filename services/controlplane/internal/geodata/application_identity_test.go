package geodata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestApplicationIdentityProjectorUsesInternalKeyForUpsertAndDelete(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if got := r.Header.Get(applicationIdentityKeyHeader); got != "encoded-key" {
			t.Fatalf("identity key = %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	projector, err := NewApplicationIdentityProjector(server.URL, "encoded-key", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if err := projector.Upsert(context.Background(), SavedZone{ID: "zone-1", Name: "Local", Latitude: 12.72, Longitude: 77.71}); err != nil {
		t.Fatal(err)
	}
	if err := projector.Deactivate(context.Background(), "zone-1"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(paths, ","); got != "POST /internal/v1/geodata/zones,DELETE /internal/v1/geodata/zones/zone-1" {
		t.Fatalf("requests = %q", got)
	}
}

type synchronizationStore struct {
	payload json.RawMessage
}

func (s synchronizationStore) List(context.Context) (json.RawMessage, error) { return s.payload, nil }
func (s synchronizationStore) Export(context.Context) (json.RawMessage, error) {
	return json.RawMessage(`[]`), nil
}
func (s synchronizationStore) Save(context.Context, SaveRequest) (SavedZone, error) {
	return SavedZone{}, nil
}
func (s synchronizationStore) Delete(context.Context, string) (bool, error) { return false, nil }
func (s synchronizationStore) Ready(context.Context) error                  { return nil }

type synchronizationProjector struct {
	zones []SavedZone
}

func (p *synchronizationProjector) Upsert(_ context.Context, zone SavedZone) error {
	p.zones = append(p.zones, zone)
	return nil
}
func (p *synchronizationProjector) Deactivate(context.Context, string) error { return nil }

func TestSynchronizeZonesMapsGeoCenterFields(t *testing.T) {
	projector := &synchronizationProjector{}
	store := synchronizationStore{payload: json.RawMessage(`[{"id":"zone-1","name":"Local","center_latitude":12.72,"center_longitude":77.71}]`)}
	if err := SynchronizeZones(context.Background(), store, projector); err != nil {
		t.Fatal(err)
	}
	if len(projector.zones) != 1 {
		t.Fatalf("projected zones = %d, want 1", len(projector.zones))
	}
	zone := projector.zones[0]
	if zone.ID != "zone-1" || zone.Name != "Local" || zone.Latitude != 12.72 || zone.Longitude != 77.71 {
		t.Fatalf("projected zone = %+v", zone)
	}
}
