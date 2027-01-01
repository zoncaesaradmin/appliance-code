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
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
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
		{"id":"11111111-1111-4111-8111-111111111111","name":"Nearby","operator_account_id":"default-operator-account","zone_type":"residential","access_scope":"operator","center_latitude":12.72,"center_longitude":77.71,"geometry":{"type":"Polygon","coordinates":[[[77.70,12.70],[77.72,12.70],[77.72,12.73],[77.70,12.73],[77.70,12.70]]]}},
		{"id":"22222222-2222-4222-8222-222222222222","name":"Far","operator_account_id":"default-operator-account","zone_type":"residential","access_scope":"operator","center_latitude":13.20,"center_longitude":77.71}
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
	path := "/api/v1/geo/zones?view=summary&latitude=12.7184&longitude=77.7139&radius_km=10&limit=5"
	request := httptest.NewRequest(http.MethodGet, path, nil)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing identity key status = %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set(ApplicationOperatorAccountHeader, DefaultOperatorAccountID)
	request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(identityKey)))
	response = httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var page struct{ Zones []NearbyZone }
	if err := json.NewDecoder(response.Body).Decode(&page); err != nil {
		t.Fatal(err)
	}
	zones := page.Zones
	if len(zones) != 1 || zones[0].ID != "11111111-1111-4111-8111-111111111111" || zones[0].Latitude != 12.72 || zones[0].Longitude != 77.71 || !zones[0].InsideBoundary {
		t.Fatalf("nearby zones = %+v", zones)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones/11111111-1111-4111-8111-111111111111?view=summary", nil)
	request.Header.Set(ApplicationOperatorAccountHeader, DefaultOperatorAccountID)
	request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(identityKey)))
	response = testdb.TraceHTTP(t, h, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"name":"Nearby"`) {
		t.Fatalf("zone lookup status = %d, body = %s", response.Code, response.Body.String())
	}
}

type nearbyPagingStore struct{ nearbyFakeStore }

func (nearbyPagingStore) List(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`[
		{"id":"33333333-3333-4333-8333-333333333333","name":"Far","operator_account_id":"default-operator-account","zone_type":"residential","access_scope":"operator","center_latitude":13.20,"center_longitude":77.71},
		{"id":"22222222-2222-4222-8222-222222222222","name":"Second","operator_account_id":"default-operator-account","zone_type":"residential","access_scope":"operator","center_latitude":12.75,"center_longitude":77.71},
		{"id":"11111111-1111-4111-8111-111111111111","name":"First","operator_account_id":"default-operator-account","zone_type":"residential","access_scope":"operator","center_latitude":12.72,"center_longitude":77.71}
	]`), nil
}

func TestNearbyEndpointPagesWithinRadius(t *testing.T) {
	key := strings.Repeat("g", 32)
	h, err := NewHandlerWithSnapshotStoreAndIdentityToken(nearbyPagingStore{}, "internal", nil, "", key)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/geo/zones?view=summary&latitude=12.72&longitude=77.71&radius_km=10&limit=1"
	for _, scenario := range []struct{ offset, want string }{{"0", "First"}, {"1", "Second"}, {"2", ""}} {
		r := httptest.NewRequest(http.MethodGet, path+"&offset="+scenario.offset, nil)
		r.Header.Set(ApplicationOperatorAccountHeader, DefaultOperatorAccountID)
		r.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(key)))
		w := testdb.TraceHTTP(t, h, r)
		var page struct{ Zones []NearbyZone }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatalf("offset %s returned %d %s", scenario.offset, w.Code, w.Body)
		}
		zones := page.Zones
		if scenario.want == "" {
			if len(zones) != 0 {
				t.Fatalf("expected an empty final page, got %+v", zones)
			}
		} else if len(zones) != 1 || zones[0].Name != scenario.want || zones[0].AccessScope != "operator" {
			t.Fatalf("offset %s returned %+v, want %s", scenario.offset, zones, scenario.want)
		}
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
	req := httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones?q=a&limit=1&offset=1", nil)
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
		return nil, fs.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(content)), nil
}

type restoreTestStore struct {
	fakeStore
	account string
	zones   []geosnapshot.Zone
	calls   int
	err     error
}

func (s *restoreTestStore) RestoreZones(_ context.Context, account string, zones []geosnapshot.Zone) error {
	s.account, s.zones = account, zones
	s.calls++
	return s.err
}

func TestLoadSelectedSnapshotVerifiesContentAndScope(t *testing.T) {
	const id = "2ddd1784-e279-4767-a247-79ec8ad46454"
	const account = DefaultOperatorAccountID
	const olderContent = `{"type":"FeatureCollection","features":[{"type":"Feature","id":"` + id + `","properties":{"name":"Original boundary","operator_account_id":"` + account + `","access_scope":"platform_shared"},"geometry":{"type":"Polygon","coordinates":[[[77,12],[78,12],[78,13],[77,12]]]}}]}`
	const emptyContent = `{"type":"FeatureCollection","features":[]}`
	store := &restoreTestStore{}
	snapshots := &fakeSnapshotStore{}
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	older, err := geosnapshot.Write(t.Context(), snapshots, "", []byte(olderContent), now)
	if err != nil {
		t.Fatal(err)
	}
	newer, err := geosnapshot.WriteForAccount(t.Context(), snapshots, "", []byte(emptyContent), now.Add(time.Hour), account)
	if err != nil {
		t.Fatal(err)
	}
	other, err := geosnapshot.WriteForAccount(t.Context(), snapshots, "", []byte(emptyContent), now.Add(time.Hour), "another-operator")
	if err != nil || newer.SnapshotID == other.SnapshotID {
		t.Fatalf("account exports must have separate keys: %+v, %+v, %v", newer, other, err)
	}
	h, err := NewHandlerWithSnapshotStore(store, "test-internal-token", snapshots, "")
	if err != nil {
		t.Fatal(err)
	}
	load := func(id, operator, token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/api/v1/geo/snapshots/apply", strings.NewReader(`{"snapshotId":"`+id+`"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(InternalAuthHeader, token)
		r.Header.Set(OperatorAccountHeader, operator)
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != status {
			t.Fatalf("load %s returned %d, want %d: %s", id, w.Code, status, w.Body)
		}
		return w
	}
	load(older.SnapshotID, account, "", 401)
	load(other.SnapshotID, account, "test-internal-token", 404)
	load(older.SnapshotID, "another-operator", "test-internal-token", 422)
	load("not-a-snapshot", account, "test-internal-token", 400)
	load("20261219T100000Z-0000000000000000", account, "test-internal-token", 404)
	if store.calls != 0 {
		t.Fatal("a rejected request attempted a restore")
	}
	w := load(older.SnapshotID, account, "test-internal-token", 200)
	var result geosnapshot.LoadResult
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil || result.SnapshotID != older.SnapshotID || result.ZoneCount != 1 ||
		store.account != account || len(store.zones) != 1 || store.zones[0].ID != id {
		t.Fatalf("did not restore the selected older copy: %+v, %+v, %v", result, store.zones, err)
	}
	store.err = errRestoreBusy
	load(newer.SnapshotID, account, "test-internal-token", 409)
	store.err = nil
	load(newer.SnapshotID, account, "test-internal-token", 200)
	if store.calls != 3 || len(store.zones) != 0 {
		t.Fatalf("scoped empty snapshot did not load: %+v", store)
	}
	snapshots.objects[older.ContentKey] = []byte("invalid gzip")
	load(older.SnapshotID, account, "test-internal-token", 502)
	if store.calls != 3 {
		t.Fatal("corrupt snapshot reached the restore transaction")
	}
	list := httptest.NewRequest(http.MethodGet, "/api/v1/geo/snapshots", nil)
	list.Header.Set(InternalAuthHeader, "test-internal-token")
	list.Header.Set(OperatorAccountHeader, account)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, list)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), other.SnapshotID) ||
		!strings.Contains(rec.Body.String(), older.SnapshotID) || !strings.Contains(rec.Body.String(), newer.SnapshotID) {
		t.Fatalf("snapshot list did not retain account history: %d %s", rec.Code, rec.Body)
	}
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/zones", strings.NewReader(`{"name":"zone","description":"","geometry":{"type":"Polygon","coordinates":[]},"revision":null}`))
	req.Header.Set(InternalAuthHeader, "test-internal-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || strings.TrimSpace(rec.Body.String()) != `{"id":"zone-id"}` || store.saved.Name != "zone" || store.saved.ZoneType != DefaultZoneType || store.saved.AccessScope != PlatformSharedAccessScope {
		t.Fatalf("status %d body %q request %+v", rec.Code, rec.Body.String(), store.saved)
	}
	invalid := httptest.NewRequest(http.MethodPost, "/api/v1/geo/zones", strings.NewReader(`{"name":"zone","description":"","geometry":{"type":"Polygon","coordinates":[]},"revision":null,"access_scope":"unknown"}`))
	invalid.Header.Set(InternalAuthHeader, "test-internal-token")
	invalidRec := httptest.NewRecorder()
	h.ServeHTTP(invalidRec, invalid)
	if invalidRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid access scope status %d, want 400", invalidRec.Code)
	}
	shared := httptest.NewRequest(http.MethodPost, "/api/v1/geo/zones", strings.NewReader(`{"name":"zone","description":"","geometry":{"type":"Polygon","coordinates":[]},"revision":null,"access_scope":"platform_shared"}`))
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
	unauthorized := testdb.TraceHTTP(t, h, httptest.NewRequest(http.MethodPost, "/api/v1/geo/snapshots", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatal("expected unauthorized snapshot publication")
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/snapshots", nil)
	req.Header.Set(InternalAuthHeader, "test-internal-token")
	rec := testdb.TraceHTTP(t, h, req)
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/snapshots", nil)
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/snapshots", nil)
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
		r := httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones?view=summary&q=nearby&limit=25", nil)
		r.Header.Set("X-Application-Operator-Account-ID", DefaultOperatorAccountID)
		want := http.StatusUnauthorized
		if authorized {
			r.Header.Set(ApplicationOperatorAccountHeader, DefaultOperatorAccountID)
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
	base := "/api/v1/geo/zones?view=summary&latitude=12.72&longitude=77.71&limit=1&radius_km="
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
			r.Header.Set(ApplicationOperatorAccountHeader, DefaultOperatorAccountID)
			r.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(key)))
			w := testdb.TraceHTTP(t, h, r)
			var page struct {
				Zonities []struct{ Name string } `json:"zones"`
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
		request := httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones?view=summary&limit=1"+tt.query, nil)
		request.Header.Set(ApplicationOperatorAccountHeader, DefaultOperatorAccountID)
		request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString([]byte(key)))
		request.Header.Set("X-Application-Operator-Account-ID", "operator-a")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var result struct {
			Zonities []struct{ Name string } `json:"zones"`
			Total    int
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); response.Code != http.StatusOK || err != nil ||
			result.Total != tt.total || len(result.Zonities) != 1 || result.Zonities[0].Name != tt.name {
			t.Fatalf("query %q: got %d %s, %v", tt.query, response.Code, response.Body, err)
		}
	}
}

func TestDeleteGeoSnapshotPreservesLiveZonesAndRepointsCurrent(t *testing.T) {
	const account = DefaultOperatorAccountID
	const otherAccount = "another-operator"
	const content = `{"type":"FeatureCollection","features":[]}`
	ctx := t.Context()
	archive, err := geosnapshot.NewDirStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	save := func(offset time.Duration, owner string) geosnapshot.Manifest {
		t.Helper()
		manifest, err := geosnapshot.WriteForAccount(ctx, archive, "", []byte(content), now.Add(offset), owner)
		if err != nil {
			t.Fatal(err)
		}
		return manifest
	}
	older := save(0, account)
	foreign := save(time.Hour, otherAccount)
	legacy, err := geosnapshot.Write(ctx, archive, "", []byte(content), now.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	current := save(3*time.Hour, account)
	live := &restoreTestStore{}
	handler, err := NewHandlerWithSnapshotStore(live, "test-internal-token", archive, "")
	if err != nil {
		t.Fatal(err)
	}
	deleteCopy := func(id, token string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/geo/snapshots/"+id, nil)
		req.Header.Set(InternalAuthHeader, token)
		req.Header.Set(OperatorAccountHeader, account)
		rec := testdb.TraceHTTP(t, handler, req)
		if rec.Code != status {
			t.Fatalf("delete %s returned %d, want %d: %s", id, rec.Code, status, rec.Body)
		}
	}
	deleteCopy(current.SnapshotID, "", 401)
	deleteCopy(foreign.SnapshotID, "test-internal-token", 404)
	deleteCopy(legacy.SnapshotID, "test-internal-token", 404)
	deleteCopy("invalid-id", "test-internal-token", 400)
	deleteCopy(current.SnapshotID, "test-internal-token", 204)
	deleteCopy(current.SnapshotID, "test-internal-token", 404)
	snapshot, err := geosnapshot.Read(ctx, archive, "")
	if err != nil || snapshot.Manifest.SnapshotID != older.SnapshotID {
		t.Fatalf("replacement current = %+v, %v", snapshot.Manifest, err)
	}
	deleteCopy(older.SnapshotID, "test-internal-token", 204)
	for _, key := range []string{current.ContentKey, current.ManifestKey, older.ContentKey, older.ManifestKey, current.CurrentKey} {
		if body, err := archive.Get(ctx, key); !errors.Is(err, fs.ErrNotExist) {
			if body != nil {
				_ = body.Close()
			}
			t.Fatalf("deleted object %s remains: %v", key, err)
		}
	}
	for _, manifest := range []geosnapshot.Manifest{foreign, legacy} {
		if _, err := geosnapshot.ReadByID(ctx, archive, "", manifest.SnapshotID); err != nil {
			t.Fatalf("unrelated snapshot was changed: %v", err)
		}
	}
	if live.calls != 0 {
		t.Fatalf("snapshot deletion tried to restore live zones %d times", live.calls)
	}
}

type canonicalWriteStore struct{ fakeStore }

func (s *canonicalWriteStore) Save(ctx context.Context, account string, r SaveRequest) (SavedZone, error) {
	_, err := s.fakeStore.Save(ctx, account, r)
	id := "11111111-1111-4111-8111-111111111111"
	if r.ID != nil {
		id = *r.ID
	}
	return SavedZone{ID: id, Name: r.Name}, err
}

func TestCanonicalGeoWrites(t *testing.T) {
	store := &canonicalWriteStore{}
	handler, err := NewHandler(store, "proxy-key")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/geo/zones", `{"name":"Garden","geometry":{"type":"Polygon","coordinates":[[[77,12],[78,12],[78,13],[77,12]]]}}`},
		{http.MethodPut, "/api/v1/geo/zones/11111111-1111-4111-8111-111111111111", `{"name":"Garden","revision":1,"geometry":{"type":"Polygon","coordinates":[[[77,12],[78,12],[78,13],[77,12]]]}}`},
	} {
		for _, authorized := range []bool{false, true} {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			want := http.StatusUnauthorized
			if authorized {
				r.Header.Set(InternalAuthHeader, "proxy-key")
				want = http.StatusOK
				if tc.method == http.MethodPost {
					want = http.StatusCreated
				}
			}
			w := testdb.TraceHTTP(t, handler, r)
			if w.Code != want {
				t.Fatalf("%s %s returned %d %s", tc.method, tc.path, w.Code, w.Body)
			}
		}
	}
	if store.saved.ID == nil || *store.saved.ID != "11111111-1111-4111-8111-111111111111" || store.saved.Revision == nil || *store.saved.Revision != 1 {
		t.Fatalf("update scope was not propagated: %+v", store.saved)
	}
}
