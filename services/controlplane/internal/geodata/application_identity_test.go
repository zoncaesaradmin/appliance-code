package geodata

import (
	"context"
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
