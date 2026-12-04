package identity

import (
	"context"
	"testing"
	"time"
)

type fixedPrincipalResolver struct {
	principal Principal
}

func (r fixedPrincipalResolver) ResolvePrincipal(context.Context, string) (Principal, error) {
	return r.principal, nil
}

type fixedGeoZoneReader struct {
	zone Zone
}

func (r fixedGeoZoneReader) NearbyZones(context.Context, string, float64, float64, float64, int) ([]Zone, error) {
	return nil, nil
}

func (r fixedGeoZoneReader) GetZone(context.Context, string, string) (Zone, error) {
	return r.zone, nil
}

type capturedJoinStore struct {
	*principalTestStore
	zoneID                string
	zoneOperatorAccountID string
	zoneType              string
	zoneLatitude          float64
	zoneLongitude         float64
	submittedLatitude     float64
	submittedLongitude    float64
}

func (s *capturedJoinStore) EnsureZoneReference(_ context.Context, zoneOperatorAccountID, zoneID, zoneType string) error {
	s.zoneOperatorAccountID = zoneOperatorAccountID
	s.zoneID = zoneID
	s.zoneType = zoneType
	return nil
}

func (s *capturedJoinStore) CreateZoneJoinRequest(_ context.Context, _, _, zoneID string, zoneLatitude, zoneLongitude, latitude, longitude float64, _ time.Time) (JoinRequest, error) {
	s.zoneID = zoneID
	s.zoneLatitude = zoneLatitude
	s.zoneLongitude = zoneLongitude
	s.submittedLatitude = latitude
	s.submittedLongitude = longitude
	return JoinRequest{ZoneID: zoneID, Status: "approved", ApprovalMode: "auto_no_admin"}, nil
}

func TestRequestJoinUsesSubmittedSearchLocation(t *testing.T) {
	store := &capturedJoinStore{principalTestStore: &principalTestStore{}}
	service := NewOnboardingService(store, "https://app.example", fixedPrincipalResolver{principal: Principal{
		ApplicationUserID: "user-1",
		OperatorAccountID: "operator-1",
	}})
	service.SetGeoZoneReader(fixedGeoZoneReader{zone: Zone{
		ID:                "zone-1",
		Name:              "Local",
		OperatorAccountID: "default-operator-account",
		ZoneType:          ZoneTypeCommercial,
		Latitude:          12.7000,
		Longitude:         77.7000,
	}})

	const selectedLatitude = 12.705
	const selectedLongitude = 77.706
	if _, _, err := service.RequestJoin(context.Background(), "session", "zone-1", selectedLatitude, selectedLongitude); err != nil {
		t.Fatal(err)
	}
	if store.zoneID != "zone-1" {
		t.Fatalf("zone ID = %q", store.zoneID)
	}
	if store.zoneOperatorAccountID != "default-operator-account" {
		t.Fatalf("zone owner operator account ID = %q", store.zoneOperatorAccountID)
	}
	if store.zoneType != string(ZoneTypeCommercial) {
		t.Fatalf("zone type = %q", store.zoneType)
	}
	if store.zoneLatitude != 12.7000 || store.zoneLongitude != 77.7000 {
		t.Fatalf("GeoData center = %f, %f", store.zoneLatitude, store.zoneLongitude)
	}
	if store.submittedLatitude != selectedLatitude || store.submittedLongitude != selectedLongitude {
		t.Fatalf("submitted join location = %f, %f", store.submittedLatitude, store.submittedLongitude)
	}
}
