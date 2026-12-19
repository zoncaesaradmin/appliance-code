package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
)

type claimUserStore struct {
	DomainStore
	memberZones []ActiveMembership
}

func (claimUserStore) GetOnboardingState(_ context.Context, actor string) (string, error) {
	if actor == strings.Repeat("9", 32) {
		return "suspended", nil
	}
	return "identified", nil
}

func (s claimUserStore) ListActiveMemberships(_ context.Context, actor, account string) ([]ActiveMembership, error) {
	if actor == strings.Repeat("1", 32) && account == "operator-a" {
		return s.memberZones, nil
	}
	return nil, nil
}

func TestProviderZonitiesUseAuthoritativeAccountScope(t *testing.T) {
	const (
		account   = "operator-a"
		ownedID   = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
		anotherID = "44444444-4444-4444-4444-444444444444"
		sharedID  = "55555555-5555-5555-5555-555555555555"
		path      = "/internal/v1/provider-zonities"
	)
	owned := Zone{ID: ownedID, Name: "Terrace Commons", ZoneType: ZoneTypeResidential, OperatorAccountID: account, Latitude: 12.9, Longitude: 77.6}
	another := owned
	another.ID, another.Name = anotherID, "Park Court"
	shared := owned
	shared.ID, shared.OperatorAccountID, shared.AccessScope = sharedID, "operator-b", "platform_shared"
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		switch r.URL.Path {
		case "/internal/v1/geodata/zones/" + ownedID:
			data = owned
		case "/internal/v1/geodata/zones/" + anotherID:
			data = another
		case "/internal/v1/geodata/zones/" + sharedID:
			data = shared
		default:
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(data); err != nil {
			t.Error(err)
		}
	}))
	defer geo.Close()
	reader, err := NewHTTPGeoZoneReader(geo.URL, []byte(strings.Repeat("g", 32)), geo.Client())
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("p", 48)
	memberships := []ActiveMembership{
		{ZoneID: ownedID, MembershipType: MembershipTypeResident},
		{ZoneID: anotherID, MembershipType: MembershipTypeNonResident},
		{ZoneID: sharedID, MembershipType: MembershipTypeResident},
	}
	handler := HTTPHandler{Service: &Service{geoZoneReader: reader, store: claimUserStore{memberZones: memberships}}, ProviderInternalKey: key}
	call := func(endpoint string, query url.Values, credential string, want int) *httptest.ResponseRecorder {
		t.Helper()
		query.Set("operator_account_id", account)
		request := httptest.NewRequest(http.MethodGet, endpoint+"?"+query.Encode(), nil)
		request.Header.Set("X-Appliance-Internal-Auth", credential)
		response := testdb.TraceHTTP(t, handler, request)
		if response.Code != want {
			t.Fatalf("%s status=%d, want %d: %s", endpoint, response.Code, want, response.Body)
		}
		return response
	}
	call(path, url.Values{"zonity_id": {ownedID}, "application_user_id": {strings.Repeat("1", 32)}}, "unauthenticated", http.StatusForbidden)
	call(path, url.Values{"zonity_id": {sharedID}, "application_user_id": {strings.Repeat("1", 32)}}, key, http.StatusNotFound)
	nonResident := url.Values{"zonity_id": {anotherID}, "application_user_id": {strings.Repeat("1", 32)}}
	call(path, nonResident, key, http.StatusOK)
	nonResident.Set("membership_type", "resident")
	denied := call(path, nonResident, key, http.StatusUnprocessableEntity)
	if !strings.Contains(denied.Body.String(), "active resident") {
		t.Fatalf("setup denial should explain the Resident requirement: %s", denied.Body)
	}
	nonResident.Set("membership_type", "unknown")
	call(path, nonResident, key, http.StatusBadRequest)
	call(path, url.Values{"zonity_id": {ownedID}, "application_user_id": {strings.Repeat("2", 32)}}, key, http.StatusUnprocessableEntity)
	call(path, url.Values{"zonity_id": {ownedID}, "application_user_id": {strings.Repeat("9", 32)}}, key, http.StatusNotFound)
	resolved := call(path, url.Values{"zonity_id": {ownedID}, "application_user_id": {strings.Repeat("1", 32)}, "membership_type": {"resident"}}, key, http.StatusOK)
	var zone managedZonity
	if err := json.Unmarshal(resolved.Body.Bytes(), &zone); err != nil || zone.ID != ownedID || zone.Name != owned.Name {
		t.Fatalf("unexpected authoritative Zonity: %+v, %v", zone, err)
	}
	memberPath := path + "/memberships"
	memberQuery := url.Values{"application_user_id": {strings.Repeat("1", 32)}}
	call(memberPath, memberQuery, "unauthenticated", http.StatusForbidden)
	call(memberPath, url.Values{}, key, http.StatusBadRequest)
	call(memberPath, url.Values{"application_user_id": {strings.Repeat("9", 32)}}, key, http.StatusNotFound)
	assertMembership := func(query url.Values, active bool, count int) memberProviderZonities {
		t.Helper()
		recorder := call(memberPath, query, key, http.StatusOK)
		var result memberProviderZonities
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil || result.Zonities == nil ||
			len(result.Zonities) != count || result.HasActiveMembership != active {
			t.Fatalf("unexpected membership result: %s (%v)", recorder.Body, err)
		}
		return result
	}
	result := assertMembership(memberQuery, true, 1)
	if result.Zonities[0] != (managedZonity{ID: ownedID, Name: owned.Name}) {
		t.Fatalf("unexpected owned Zonity: %+v", result.Zonities[0])
	}
	assertMembership(url.Values{"application_user_id": {strings.Repeat("2", 32)}}, false, 0)
	handler.Service.store = claimUserStore{memberZones: []ActiveMembership{{ZoneID: sharedID, MembershipType: MembershipTypeResident}}}
	assertMembership(memberQuery, true, 0)
	handler.Service.store = claimUserStore{memberZones: []ActiveMembership{{ZoneID: anotherID, MembershipType: MembershipTypeNonResident}}}
	assertMembership(memberQuery, true, 0)
}
