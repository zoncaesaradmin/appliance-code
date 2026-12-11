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
	memberZone string
}

func (claimUserStore) GetOnboardingState(_ context.Context, actor string) (string, error) {
	if actor == strings.Repeat("9", 32) {
		return "suspended", nil
	}
	return "identified", nil
}

func (s claimUserStore) ListActiveMemberships(_ context.Context, actor, account string) ([]ActiveMembership, error) {
	if actor == strings.Repeat("1", 32) && account == "operator-a" {
		return []ActiveMembership{{ZoneID: s.memberZone}}, nil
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
		case "/internal/v1/geodata/zones/search":
			q := r.URL.Query()
			if q.Get("radius_km") != "10" || q.Get("latitude") != "12.9" || q.Get("longitude") != "77.6" || q.Get("owned_only") != "true" || q.Get("limit") != "25" {
				t.Errorf("unexpected nearby query: %s", r.URL)
			}
			options := []managedZonity{{ID: ownedID, Name: owned.Name}}
			if q.Get("offset") == "25" {
				options = []managedZonity{{ID: anotherID, Name: another.Name}}
			}
			data = map[string]any{"zonities": options, "total": 26}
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
	handler := HTTPHandler{Service: &Service{geoZoneReader: reader, store: claimUserStore{memberZone: ownedID}}, ProviderInternalKey: key}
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
	call(path, url.Values{"zonity_id": {anotherID}, "application_user_id": {strings.Repeat("1", 32)}}, key, http.StatusUnprocessableEntity)
	call(path, url.Values{"zonity_id": {ownedID}, "application_user_id": {strings.Repeat("2", 32)}}, key, http.StatusUnprocessableEntity)
	call(path, url.Values{"zonity_id": {ownedID}, "application_user_id": {strings.Repeat("9", 32)}}, key, http.StatusNotFound)
	resolved := call(path, url.Values{"zonity_id": {ownedID}, "application_user_id": {strings.Repeat("1", 32)}}, key, http.StatusOK)
	var zone managedZonity
	if err := json.Unmarshal(resolved.Body.Bytes(), &zone); err != nil || zone.ID != ownedID || zone.Name != owned.Name {
		t.Fatalf("unexpected authoritative Zonity: %+v, %v", zone, err)
	}
	call(path+"/nearby", url.Values{"latitude": {"12.9"}, "longitude": {"77.6"}}, "unauthenticated", http.StatusForbidden)
	call(path+"/nearby", url.Values{}, key, http.StatusBadRequest)
	call(path+"/nearby", url.Values{"latitude": {"12.9"}, "longitude": {"NaN"}}, key, http.StatusBadRequest)
	query := url.Values{"latitude": {"12.9"}, "longitude": {"77.6"}, "application_user_id": {strings.Repeat("1", 32)}}
	nearby := call(path+"/nearby", query, key, http.StatusOK)
	var first providerZonityPage
	if err := json.Unmarshal(nearby.Body.Bytes(), &first); err != nil || len(first.Zonities) != 1 ||
		first.Zonities[0].ID != ownedID || first.NextOffset == nil || *first.NextOffset != 25 || first.PreviousOffset != nil {
		t.Fatalf("unexpected first nearby page: %s (%v)", nearby.Body, err)
	}
	query.Set("offset", "25")
	nearby = call(path+"/nearby", query, key, http.StatusOK)
	var second providerZonityPage
	if err := json.Unmarshal(nearby.Body.Bytes(), &second); err != nil || second.Zonities == nil || len(second.Zonities) != 0 ||
		second.NextOffset != nil || second.PreviousOffset == nil || *second.PreviousOffset != 0 {
		t.Fatalf("unexpected second nearby page: %s (%v)", nearby.Body, err)
	}
}
