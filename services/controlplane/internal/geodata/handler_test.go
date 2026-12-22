package geodata

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
)

type fakeStore struct {
	saved   SaveRequest
	deleted string
}

func (s *fakeStore) List(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`[{"name":"test","operator_account_id":"default-operator-account","zone_type":"residential"}]`), nil
}
func (s *fakeStore) Export(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`{"type":"FeatureCollection","features":[{"type":"Feature","id":"zone-id","properties":{"name":"test","operator_account_id":"default-operator-account","zone_type":"residential"},"geometry":{"type":"Polygon","coordinates":[]}}]}`), nil
}
func (s *fakeStore) Save(_ context.Context, _ string, r SaveRequest) (SavedZone, error) {
	s.saved = r
	return SavedZone{ID: "zone-id", Name: r.Name, Latitude: 12.72, Longitude: 77.71}, nil
}
func (s *fakeStore) Delete(_ context.Context, _ string, id string) (bool, error) {
	s.deleted = id
	return id == "5d50c6e5-2217-47e5-b3e3-02d0d9eeea52", nil
}
func (s *fakeStore) Ready(context.Context) error { return nil }

type searchableFakeStore struct{}

func (searchableFakeStore) List(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`[{"id":"a","name":"Alpha"},{"id":"b","name":"Beta"},{"id":"c","name":"Gamma"}]`), nil
}
func (searchableFakeStore) Export(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`{"type":"FeatureCollection","features":[]}`), nil
}
func (searchableFakeStore) Save(context.Context, string, SaveRequest) (SavedZone, error) {
	return SavedZone{}, nil
}
func (searchableFakeStore) Delete(context.Context, string, string) (bool, error) { return false, nil }
func (searchableFakeStore) Ready(context.Context) error                          { return nil }

type nearbyFakeStore struct{}

func (nearbyFakeStore) List(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`[
		{"id":"11111111-1111-4111-8111-111111111111","name":"Nearby","operator_account_id":"default-operator-account","zone_type":"residential","center_latitude":12.72,"center_longitude":77.71,"geometry":{"type":"Polygon","coordinates":[[[77.70,12.70],[77.72,12.70],[77.72,12.73],[77.70,12.73],[77.70,12.70]]]}},
		{"id":"22222222-2222-4222-8222-222222222222","name":"Far","operator_account_id":"default-operator-account","zone_type":"residential","center_latitude":13.20,"center_longitude":77.71}
	]`), nil
}
func (nearbyFakeStore) Export(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`[]`), nil
}
func (nearbyFakeStore) Save(context.Context, string, SaveRequest) (SavedZone, error) {
	return SavedZone{}, nil
}
func (nearbyFakeStore) Delete(context.Context, string, string) (bool, error) { return false, nil }
func (nearbyFakeStore) Ready(context.Context) error                          { return nil }

func TestNearbyEndpointReadsGeoCentersAndRequiresIdentityKey(t *testing.T) {
	identityKey := strings.Repeat("i", 32)
	h, err := NewHandlerWithSnapshotStoreAndIdentityToken(nearbyFakeStore{}, "test-internal-token", nil, "", identityKey)
	if err != nil {
		t.Fatal(err)
	}
	path := "/internal/v1/geodata/zones/nearby?latitude=12.7184&longitude=77.7139&radius_km=10&limit=5"
	request := httptest.NewRequest(http.MethodGet, path, nil)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing identity key status = %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(identityKey)))
	response = httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var zones []NearbyZone
	if err := json.NewDecoder(response.Body).Decode(&zones); err != nil {
		t.Fatal(err)
	}
	if len(zones) != 1 || zones[0].ID != "11111111-1111-4111-8111-111111111111" || zones[0].Latitude != 12.72 || zones[0].Longitude != 77.71 || !zones[0].InsideBoundary {
		t.Fatalf("nearby zones = %+v", zones)
	}

	request = httptest.NewRequest(http.MethodGet, "/internal/v1/geodata/zones/11111111-1111-4111-8111-111111111111", nil)
	request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(identityKey)))
	response = httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"name":"Nearby"`) {
		t.Fatalf("zone lookup status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestPointInsideGeometryHandlesHolesAndMultiPolygons(t *testing.T) {
	geometry := json.RawMessage(`{"type":"MultiPolygon","coordinates":[[[[0,0],[10,0],[10,10],[0,10],[0,0]],[[2,2],[8,2],[8,8],[2,8],[2,2]]],[[[20,20],[30,20],[30,30],[20,30],[20,20]]]]}`)
	inside, err := pointInsideGeometry(1, 1, geometry)
	if err != nil || !inside {
		t.Fatalf("outer polygon point: inside=%v err=%v", inside, err)
	}
	hole, err := pointInsideGeometry(5, 5, geometry)
	if err != nil || hole {
		t.Fatalf("hole point: inside=%v err=%v", hole, err)
	}
	multi, err := pointInsideGeometry(25, 25, geometry)
	if err != nil || !multi {
		t.Fatalf("second polygon point: inside=%v err=%v", multi, err)
	}
}

func TestDeleteZoneEndpointUsesStableID(t *testing.T) {
	store := &fakeStore{}
	h, err := NewHandler(store, "test-internal-token")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, id string
		want     int
	}{
		{"deleted", "5d50c6e5-2217-47e5-b3e3-02d0d9eeea52", http.StatusNoContent},
		{"not found", "1ffcf700-13e8-4ef4-89d6-6037024d33c1", http.StatusNotFound},
		{"invalid ID", "not-a-zone-id", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodDelete, "/api/v1/geo/zones/"+tc.id, nil)
			req.Header.Set(InternalAuthHeader, "test-internal-token")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status %d, want %d", rec.Code, tc.want)
			}
		})
	}
	if store.deleted != "1ffcf700-13e8-4ef4-89d6-6037024d33c1" {
		t.Fatalf("last deleted ID %q was not passed to the store", store.deleted)
	}
}

func TestZoneSearchEndpointReturnsFilteredPage(t *testing.T) {
	h, err := NewHandler(searchableFakeStore{}, "test-internal-token")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones/search?q=a&limit=1&offset=1", nil)
	req.Header.Set(InternalAuthHeader, "test-internal-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want %d", rec.Code, http.StatusOK)
	}
	var result struct {
		Zones  []map[string]any `json:"zones"`
		Total  int              `json:"total"`
		Limit  int              `json:"limit"`
		Offset int              `json:"offset"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Total != 3 || result.Limit != 1 || result.Offset != 1 || len(result.Zones) != 1 || result.Zones[0]["id"] != "b" {
		t.Fatalf("unexpected search result: %+v", result)
	}
}

type fakeSnapshotStore struct {
	objects     map[string][]byte
	contentType map[string]string
}

func (s *fakeSnapshotStore) Put(_ context.Context, key string, body io.Reader, size int64, contentType string) (SnapshotObject, error) {
	if s.objects == nil {
		s.objects = make(map[string][]byte)
	}
	if s.contentType == nil {
		s.contentType = make(map[string]string)
	}
	content, err := io.ReadAll(body)
	if err != nil {
		return SnapshotObject{}, err
	}
	if int64(len(content)) != size {
		return SnapshotObject{}, io.ErrShortBuffer
	}
	s.objects[key] = content
	s.contentType[key] = contentType
	return SnapshotObject{Key: key, Size: size}, nil
}

func (s *fakeSnapshotStore) List(_ context.Context, _ string) ([]string, error) {
	keys := make([]string, 0, len(s.objects))
	for key := range s.objects {
		keys = append(keys, key)
	}
	return keys, nil
}

func (s *fakeSnapshotStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	content, ok := s.objects[key]
	if !ok {
		return nil, errors.New("object not found")
	}
	return io.NopCloser(bytes.NewReader(content)), nil
}

func TestEditorEndpointsRequireInternalAuthentication(t *testing.T) {
	store := &fakeStore{}
	h, err := NewHandler(store, "test-internal-token")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, token string
		want        int
	}{
		{"missing", "", http.StatusUnauthorized},
		{"wrong", "wrong", http.StatusUnauthorized},
		{"valid", "test-internal-token", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones?order=name.asc", nil)
			req.Header.Set(InternalAuthHeader, tc.token)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status %d, want %d", rec.Code, tc.want)
			}
		})
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/editor/rpc/save_zone", strings.NewReader(`{"p_name":"zone","p_description":"","p_geometry":{"type":"Polygon","coordinates":[]},"p_id":null,"p_revision":null}`))
	req.Header.Set(InternalAuthHeader, "test-internal-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `"zone-id"` || store.saved.Name != "zone" || store.saved.ZoneType != DefaultZoneType || store.saved.AccessScope != PlatformSharedAccessScope {
		t.Fatalf("status %d body %q request %+v", rec.Code, rec.Body.String(), store.saved)
	}
	invalid := httptest.NewRequest(http.MethodPost, "/api/v1/geo/editor/rpc/save_zone", strings.NewReader(`{"p_name":"zone","p_description":"","p_geometry":{"type":"Polygon","coordinates":[]},"p_id":null,"p_revision":null,"p_access_scope":"unknown"}`))
	invalid.Header.Set(InternalAuthHeader, "test-internal-token")
	invalidRec := httptest.NewRecorder()
	h.ServeHTTP(invalidRec, invalid)
	if invalidRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid access scope status %d, want 400", invalidRec.Code)
	}
	shared := httptest.NewRequest(http.MethodPost, "/api/v1/geo/editor/rpc/save_zone", strings.NewReader(`{"p_name":"zone","p_description":"","p_geometry":{"type":"Polygon","coordinates":[]},"p_id":null,"p_revision":null,"p_access_scope":"platform_shared"}`))
	shared.Header.Set(InternalAuthHeader, "test-internal-token")
	shared.Header.Set(OperatorAccountHeader, "operator-a")
	sharedRec := httptest.NewRecorder()
	h.ServeHTTP(sharedRec, shared)
	if sharedRec.Code != http.StatusForbidden {
		t.Fatalf("non-default platform-shared status %d, want 403", sharedRec.Code)
	}
}

func TestSnapshotExportPublishesVerifiableCurrentSnapshot(t *testing.T) {
	store := &fakeStore{}
	snapshots := &fakeSnapshotStore{}
	h, err := NewHandlerWithSnapshotStore(store, "test-internal-token", snapshots, "geo/zones")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/snapshots/export", nil)
	req.Header.Set(InternalAuthHeader, "test-internal-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d, want %d", rec.Code, http.StatusCreated)
	}
	var result SnapshotExport
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != 1 || result.ZoneCount != 1 || result.ContentBytes == 0 || result.CompressedBytes == 0 {
		t.Fatalf("unexpected export result: %+v", result)
	}
	content, ok := snapshots.objects[result.ContentKey]
	if !ok {
		t.Fatalf("snapshot content %q was not uploaded", result.ContentKey)
	}
	if snapshots.contentType[result.ContentKey] != "application/gzip" {
		t.Fatalf("content type %q, want application/gzip", snapshots.contentType[result.ContentKey])
	}
	reader, err := gzip.NewReader(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(plain)
	if got := hex.EncodeToString(digest[:]); got != result.ContentSHA256 {
		t.Fatalf("content digest %q, want %q", result.ContentSHA256, got)
	}
	var collection struct {
		Type     string            `json:"type"`
		Features []json.RawMessage `json:"features"`
	}
	if err := json.Unmarshal(plain, &collection); err != nil {
		t.Fatal(err)
	}
	if collection.Type != "FeatureCollection" || len(collection.Features) != 1 {
		t.Fatalf("unexpected snapshot content: %s", plain)
	}
	for _, key := range []string{result.ManifestKey, result.CurrentKey} {
		if _, ok := snapshots.objects[key]; !ok {
			t.Fatalf("snapshot pointer %q was not uploaded", key)
		}
	}
	var current SnapshotExport
	if err := json.Unmarshal(snapshots.objects[result.CurrentKey], &current); err != nil {
		t.Fatal(err)
	}
	if current != result {
		t.Fatalf("current pointer %+v does not match response %+v", current, result)
	}
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/geo/snapshots", nil)
	listReq.Header.Set(InternalAuthHeader, "test-internal-token")
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status %d, want %d", listRec.Code, http.StatusOK)
	}
	var listed SnapshotList
	if err := json.NewDecoder(listRec.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Snapshots) != 1 || listed.Snapshots[0] != result {
		t.Fatalf("listed snapshots %+v, want %+v", listed.Snapshots, result)
	}
}

func TestSnapshotExportUsesLocalSnapshotIDDirectories(t *testing.T) {
	store := &fakeStore{}
	snapshots := &fakeSnapshotStore{}
	h, err := NewHandlerWithSnapshotStore(store, "test-internal-token", snapshots, "")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/snapshots/export", nil)
	req.Header.Set(InternalAuthHeader, "test-internal-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d, want %d", rec.Code, http.StatusCreated)
	}
	var result SnapshotExport
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.ContentKey != result.SnapshotID+"/zones.geojson.gz" || result.ManifestKey != result.SnapshotID+"/manifest.json" || result.CurrentKey != "current.json" {
		t.Fatalf("local snapshot keys %+v, want snapshot-id directories", result)
	}
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/geo/snapshots", nil)
	listReq.Header.Set(InternalAuthHeader, "test-internal-token")
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status %d, want %d", listRec.Code, http.StatusOK)
	}
	var listed SnapshotList
	if err := json.NewDecoder(listRec.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	if listed.Prefix != "" || len(listed.Snapshots) != 1 || listed.Snapshots[0] != result {
		t.Fatalf("listed snapshots %+v, want local snapshot %+v", listed, result)
	}
}

func TestSnapshotExportRequiresStorageConfiguration(t *testing.T) {
	h, err := NewHandler(&fakeStore{}, "test-internal-token")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/snapshots/export", nil)
	req.Header.Set(InternalAuthHeader, "test-internal-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/geo/snapshots", nil)
	listReq.Header.Set(InternalAuthHeader, "test-internal-token")
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("list status %d, want %d", listRec.Code, http.StatusServiceUnavailable)
	}
}

func TestIdentityZoneSearch(t *testing.T) {
	key := strings.Repeat("g", 32)
	h, err := NewHandlerWithSnapshotStoreAndIdentityToken(nearbyFakeStore{}, "internal", nil, "", key)
	if err != nil {
		t.Fatal(err)
	}
	for _, authorized := range []bool{true, false} {
		r := httptest.NewRequest(http.MethodGet, "/internal/v1/geodata/zones/search?q=nearby&limit=25", nil)
		r.Header.Set("X-Application-Operator-Account-ID", DefaultOperatorAccountID)
		want := http.StatusUnauthorized
		if authorized {
			r.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(key)))
			want = http.StatusOK
		}
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != want {
			t.Fatalf("status %d, %s", w.Code, w.Body)
		}
		if authorized && (!strings.Contains(w.Body.String(), `"name":"Nearby"`) || strings.Contains(w.Body.String(), "geometry")) {
			t.Fatalf("unexpected result: %s", w.Body)
		}
	}
}

func TestIdentityZonitySearchUsesProviderRangeAndPagesByDistance(t *testing.T) {
	key := strings.Repeat("g", 32)
	h, err := NewHandlerWithSnapshotStoreAndIdentityToken(nearbyFakeStore{}, "internal", nil, "", key)
	if err != nil {
		t.Fatal(err)
	}
	base := "/internal/v1/geodata/zones/search?latitude=12.72&longitude=77.71&limit=1&radius_km="
	for _, scenario := range []struct {
		name, query, result string
		total               int
	}{
		{"20 km filters distant rows", "20&selected=22222222-2222-4222-8222-222222222222", "Nearby", 1},
		{"60 km sorts nearest first", "60", "Nearby", 2},
		{"offset returns the next nearest", "60&offset=1", "Far", 2},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, base+scenario.query, nil)
			r.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(key)))
			w := testdb.TraceHTTP(t, h, r)
			var page struct {
				Zonities []struct{ Name string }
				Selected []struct{ Name string }
				Total    int
			}
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &page) != nil ||
				len(page.Zonities) != 1 || page.Zonities[0].Name != scenario.result || page.Total != scenario.total {
				t.Fatalf("unexpected result: %d %s", w.Code, w.Body)
			}
			if strings.Contains(scenario.query, "selected=") && (len(page.Selected) != 1 || page.Selected[0].Name != "Far") {
				t.Fatalf("existing zonity outside the range was not returned: %s", w.Body)
			}
		})
	}
}

type ownedNearbyFixture struct{ nearbyFakeStore }

func (ownedNearbyFixture) List(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`[
		{"id":"11111111-1111-4111-8111-111111111111","name":"Shared","operator_account_id":"operator-b","access_scope":"platform_shared","center_latitude":12.9,"center_longitude":77.6},
		{"id":"22222222-2222-4222-8222-222222222222","name":"Nearest owned","operator_account_id":"operator-a","center_latitude":12.91,"center_longitude":77.6},
		{"id":"33333333-3333-4333-8333-333333333333","name":"Next owned","operator_account_id":"operator-a","center_latitude":12.92,"center_longitude":77.6}
	]`), nil
}

func TestOwnedZonitySearchFiltersBeforePagination(t *testing.T) {
	key := strings.Repeat("i", 32)
	handler, err := NewHandlerWithSnapshotStoreAndIdentityToken(ownedNearbyFixture{}, "test-internal-token", nil, "", key)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		query string
		name  string
		total int
	}{
		{"&latitude=12.9&longitude=77.6&radius_km=10", "Shared", 3},
		{"&latitude=12.9&longitude=77.6&radius_km=10&owned_only=true", "Nearest owned", 2},
		{"&latitude=12.9&longitude=77.6&radius_km=10&owned_only=true&offset=1", "Next owned", 2},
		{"&latitude=12.9&longitude=77.6&radius_km=10&owned_only=true&ids=33333333-3333-4333-8333-333333333333,11111111-1111-4111-8111-111111111111", "Next owned", 1},
		{"&owned_only=true&q=Next", "Next owned", 1},
	} {
		request := httptest.NewRequest(http.MethodGet, "/internal/v1/geodata/zones/search?limit=1"+tt.query, nil)
		request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(key)))
		request.Header.Set("X-Application-Operator-Account-ID", "operator-a")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var result struct {
			Zonities []struct{ Name string }
			Total    int
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); response.Code != http.StatusOK || err != nil ||
			result.Total != tt.total || len(result.Zonities) != 1 || result.Zonities[0].Name != tt.name {
			t.Fatalf("query %q: got %d %s, %v", tt.query, response.Code, response.Body, err)
		}
	}
}
