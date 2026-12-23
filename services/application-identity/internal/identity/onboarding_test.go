package identity

import (
	"context"
	"errors"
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

func (r fixedGeoZoneReader) NearbyZones(context.Context, string, float64, float64, float64, int, int) ([]Zone, error) {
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
	latitude, longitude   float64
	requestedAt           time.Time
}

func (s *capturedJoinStore) EnsureZoneReference(_ context.Context, zoneOperatorAccountID, zoneID, zoneType string) error {
	s.zoneOperatorAccountID = zoneOperatorAccountID
	s.zoneID = zoneID
	s.zoneType = zoneType
	return nil
}

func (s *capturedJoinStore) CreateZoneJoinRequest(_ context.Context, _, _, zoneID string, membershipType MembershipType, latitude, longitude float64, requestedAt time.Time) (JoinRequest, error) {
	s.zoneID = zoneID
	s.latitude, s.longitude = latitude, longitude
	s.requestedAt = requestedAt
	return JoinRequest{ZoneID: zoneID, MembershipType: membershipType, Status: "approved", ApprovalMode: "auto_no_admin"}, nil
}

func TestRequestJoinUsesSubmittedSearchLocation(t *testing.T) {
	store := &capturedJoinStore{principalTestStore: &principalTestStore{}}
	service := NewOnboardingService(store, "https://app.example", fixedPrincipalResolver{principal: Principal{
		ApplicationUserID: "user-1",
		OperatorAccountID: "operator-1",
	}})
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	service.SetGeoZoneReader(fixedGeoZoneReader{zone: Zone{
		ID:                "zone-1",
		Name:              "Local",
		OperatorAccountID: "default-operator-account",
		ZoneType:          ZoneTypeCommercial,
		Latitude:          12.7000,
		Longitude:         77.7000,
	}})

	// Use the submitted point near the authoritative Geo center, including a
	// location that previously appeared in discovery but failed the 1 km check.
	request, _, err := service.RequestJoin(t.Context(), "session", "zone-1", MembershipTypeResident, 12.728, 77.7000)
	if err != nil {
		t.Fatal(err)
	}
	if request.DistanceKM < 3.1 || request.DistanceKM > 3.2 {
		t.Fatalf("join distance = %f km, want about 3.1 km", request.DistanceKM)
	}
	if store.zoneID != "zone-1" || store.zoneOperatorAccountID != DefaultOperatorAccountID || store.zoneType != string(ZoneTypeCommercial) {
		t.Fatalf("wrong zone reference: %q %q %q", store.zoneID, store.zoneOperatorAccountID, store.zoneType)
	}
	if store.latitude != 12.728 || store.longitude != 77.7000 || !store.requestedAt.Equal(now) {
		t.Fatalf("wrong join record: point=(%f, %f) requested_at=%v", store.latitude, store.longitude, store.requestedAt)
	}

	store.zoneID = ""
	_, _, err = service.RequestJoin(t.Context(), "session", "zone-1", MembershipTypeResident, 12.791, 77.7000)
	if !errors.Is(err, ErrJoinTooFar) || store.zoneID != "" {
		t.Fatalf("outside-radius request: err=%v, wrote zone reference=%q", err, store.zoneID)
	}
}
