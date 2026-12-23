package identity

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPGeoZoneReaderReadsAuthoritativeNearbyZones(t *testing.T) {
	key := []byte(strings.Repeat("g", 32))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/geodata/zones/nearby" || r.URL.Query().Get("latitude") != "12.72" || r.URL.Query().Get("longitude") != "77.71" || r.URL.Query().Get("radius_km") != "10" || r.URL.Query().Get("limit") != "5" {
			t.Fatalf("unexpected Geo request: %s", r.URL.String())
		}
		if r.Header.Get("X-Application-Identity-Key") != base64.StdEncoding.EncodeToString(key) {
			t.Fatalf("Geo key header = %q", r.Header.Get("X-Application-Identity-Key"))
		}
		if r.Header.Get("X-Application-Operator-Account-ID") != "default-operator-account" {
			t.Fatalf("Geo operator-account header = %q", r.Header.Get("X-Application-Operator-Account-ID"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"id":"zone-1","name":"Local","operator_account_id":"default-operator-account","zone_type":"residential","latitude":12.72,"longitude":77.71,"distance_km":0.1,"inside_boundary":true}]`)
	}))
	defer server.Close()

	reader, err := NewHTTPGeoZoneReader(server.URL, key, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	zones, err := reader.NearbyZones(context.Background(), "default-operator-account", 12.72, 77.71, 10, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(zones) != 1 || zones[0].ID != "zone-1" || zones[0].Latitude != 12.72 || zones[0].Longitude != 77.71 || !zones[0].InsideBoundary {
		t.Fatalf("nearby zones = %+v", zones)
	}
}

func TestHTTPGeoZoneReaderRejectsInvalidConfiguration(t *testing.T) {
	if _, err := NewHTTPGeoZoneReader("not-a-url", []byte(strings.Repeat("g", 32)), nil); err == nil {
		t.Fatal("invalid Geo URL was accepted")
	}
	if _, err := NewHTTPGeoZoneReader("http://geo.example", []byte("short"), nil); err == nil {
		t.Fatal("short Geo key was accepted")
	}
}

func TestZoneVisibleToOperatorAccountAllowsPlatformSharedOwnership(t *testing.T) {
	shared := Zone{OperatorAccountID: "default-operator-account", AccessScope: "platform_shared"}
	if !zoneVisibleToOperatorAccount(shared, "operator-a") {
		t.Fatal("platform-shared zone should be visible to another operator account")
	}
	private := Zone{OperatorAccountID: "default-operator-account", AccessScope: "operator"}
	if zoneVisibleToOperatorAccount(private, "operator-a") {
		t.Fatal("operator-only zone should not be visible to another operator account")
	}
}
