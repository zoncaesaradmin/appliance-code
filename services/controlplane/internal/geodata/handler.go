// Package geodata exposes the Geo editor's narrowly scoped persistence API.
// The caller must authenticate with a target-generated internal token; browser
// authentication and role checks remain the control plane's responsibility.
package geodata

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
	"github.com/google/uuid"
)

const (
	InternalAuthHeader               = "X-Appliance-Internal-Auth"
	OperatorAccountHeader            = "X-Appliance-Operator-Account-ID"
	ApplicationOperatorAccountHeader = "X-Application-Operator-Account-ID"
	DefaultOperatorAccountID         = "default-operator-account"
	DefaultZoneType                  = "residential"
	DefaultAccessScope               = "operator"
	PlatformSharedAccessScope        = "platform_shared"
)

type SaveRequest struct {
	Name        string          `json:"p_name"`
	Description string          `json:"p_description"`
	Geometry    json.RawMessage `json:"p_geometry"`
	ID          *string         `json:"p_id"`
	Revision    *int            `json:"p_revision"`
	ZoneType    string          `json:"p_zone_type"`
	AccessScope string          `json:"p_access_scope"`
}

type SavedZone struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	OperatorAccountID string  `json:"operator_account_id"`
	ZoneType          string  `json:"zone_type"`
	AccessScope       string  `json:"access_scope"`
	Latitude          float64 `json:"latitude"`
	Longitude         float64 `json:"longitude"`
}

type NearbyZone struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	OperatorAccountID string  `json:"operator_account_id"`
	ZoneType          string  `json:"zone_type"`
	AccessScope       string  `json:"access_scope"`
	Latitude          float64 `json:"latitude"`
	Longitude         float64 `json:"longitude"`
	Distance          float64 `json:"distance_km"`
	InsideBoundary    bool    `json:"inside_boundary"`
}

type Store interface {
	List(context.Context, string) (json.RawMessage, error)
	Export(context.Context, string) (json.RawMessage, error)
	Save(context.Context, string, SaveRequest) (SavedZone, error)
	Delete(context.Context, string, string) (bool, error)
	Ready(context.Context) error
}

// PagedStore is implemented by stores that can apply the search and page
// window in the database. The optional interface keeps the original List
// contract available to small test stores and older integrations.
type PagedStore interface {
	Search(context.Context, string, string, int, int) (json.RawMessage, int, error)
}

// SnapshotObjectStore is the small object-storage contract needed for Geo
// snapshots. The Geo API uses local disk by default and an S3-compatible
// blob client when that target is configured. Keeping this interface here
// makes the export atomic and easy to test without coupling the Geo API to
// a storage implementation.
type SnapshotObjectStore = geosnapshot.Store
type SnapshotObject = geosnapshot.SnapshotObject
type SnapshotExport = geosnapshot.Manifest

type SnapshotList struct {
	Prefix    string           `json:"prefix"`
	Snapshots []SnapshotExport `json:"snapshots"`
}

func NewHandler(store Store, internalToken string) (http.Handler, error) {
	return NewHandlerWithSnapshotStoreAndIdentityToken(store, internalToken, nil, "", "")
}

func NewHandlerWithSnapshotStore(store Store, internalToken string, snapshots SnapshotObjectStore, snapshotPrefix string) (http.Handler, error) {
	return NewHandlerWithSnapshotStoreAndIdentityToken(store, internalToken, snapshots, snapshotPrefix, "")
}

func NewHandlerWithSnapshotStoreAndIdentityToken(store Store, internalToken string, snapshots SnapshotObjectStore, snapshotPrefix, identityToken string) (http.Handler, error) {
	if store == nil || strings.TrimSpace(internalToken) == "" {
		return nil, errors.New("geo data store and internal token are required")
	}
	if snapshots != nil {
		snapshotPrefix = strings.Trim(strings.TrimSpace(snapshotPrefix), "/")
	}
	expected := sha256.Sum256([]byte(internalToken))
	mux := http.NewServeMux()
	var snapshotOperations sync.Mutex
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := store.Ready(r.Context()); err != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	protect := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			actual := sha256.Sum256([]byte(r.Header.Get(InternalAuthHeader)))
			if subtle.ConstantTimeCompare(actual[:], expected[:]) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}
	identityProtect := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !validIdentityToken(r.Header.Get("X-Application-Identity-Key"), identityToken) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("GET /api/v1/geo/zones", protect(func(w http.ResponseWriter, r *http.Request) {
		operatorAccountID, err := operatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		zones, err := store.List(r.Context(), operatorAccountID)
		if err != nil {
			http.Error(w, "zone data unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(zones)
	}))
	mux.HandleFunc("GET /api/v1/geo/zones/search", protect(func(w http.ResponseWriter, r *http.Request) {
		term := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(term) > 120 {
			http.Error(w, "search text is too long", http.StatusBadRequest)
			return
		}
		limit, offset, err := pageParams(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		operatorAccountID, err := operatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var zones json.RawMessage
		var total int
		if paged, ok := store.(PagedStore); ok {
			zones, total, err = paged.Search(r.Context(), operatorAccountID, term, limit, offset)
		} else {
			zones, total, err = filterZonePage(store, r.Context(), operatorAccountID, term, limit, offset, false)
		}
		if err != nil {
			http.Error(w, "zone data unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Zones  json.RawMessage `json:"zones"`
			Total  int             `json:"total"`
			Limit  int             `json:"limit"`
			Offset int             `json:"offset"`
		}{Zones: zones, Total: total, Limit: limit, Offset: offset})
	}))
	mux.HandleFunc("GET /internal/v1/geodata/zones/search", identityProtect(func(w http.ResponseWriter, r *http.Request) {
		account, err := applicationOperatorAccountID(r)
		term := strings.TrimSpace(r.URL.Query().Get("q"))
		if err != nil || len(term) > 120 {
			http.Error(w, "invalid zone search", http.StatusBadRequest)
			return
		}
		limit, offset, err := pageParams(r)
		if err != nil {
			http.Error(w, "invalid zone page", http.StatusBadRequest)
			return
		}
		if r.URL.Query().Has("radius_km") {
			writeNearbyZonitySearch(w, r, store, account, limit, offset)
			return
		}
		if r.URL.Query().Has("ids") {
			http.Error(w, "zone ID filtering requires a radius", http.StatusBadRequest)
			return
		}
		var raw json.RawMessage
		var total int
		ownedOnly := r.URL.Query().Get("owned_only") == "true"
		if paged, ok := store.(PagedStore); ok && !ownedOnly {
			raw, total, err = paged.Search(r.Context(), account, term, limit, offset)
		} else {
			raw, total, err = filterZonePage(store, r.Context(), account, term, limit, offset, ownedOnly)
		}
		type zone struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		zones := []zone{}
		if err != nil || json.Unmarshal(raw, &zones) != nil {
			http.Error(w, "zone data unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"zonities": zones, "total": total})
	}))
	mux.HandleFunc("GET /internal/v1/geodata/zones/nearby", identityProtect(func(w http.ResponseWriter, r *http.Request) {
		latitude, longitude, radiusKM, limit, err := nearbyParams(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		operatorAccountID, err := applicationOperatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		offset, err := nearbyOffset(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		zones, err := listNearbyZones(r.Context(), store, operatorAccountID, latitude, longitude, radiusKM, limit, offset)
		if err != nil {
			http.Error(w, "zone data unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(zones)
	}))
	mux.HandleFunc("GET /internal/v1/geodata/zones/{id}", identityProtect(func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
		if err != nil {
			http.Error(w, "invalid zone ID", http.StatusBadRequest)
			return
		}
		operatorAccountID, err := applicationOperatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		zone, found, err := findZone(r.Context(), store, operatorAccountID, id.String())
		if err != nil {
			http.Error(w, "zone data unavailable", http.StatusServiceUnavailable)
			return
		}
		if !found {
			http.Error(w, "zone not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(zone)
	}))
	mux.HandleFunc("DELETE /api/v1/geo/zones/{id}", protect(func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(strings.TrimSpace(r.PathValue("id")))
		if err != nil {
			http.Error(w, "invalid zone ID", http.StatusBadRequest)
			return
		}
		operatorAccountID, err := operatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		deleted, err := store.Delete(r.Context(), operatorAccountID, id.String())
		if err != nil {
			http.Error(w, "could not delete zone", http.StatusServiceUnavailable)
			return
		}
		if !deleted {
			http.Error(w, "zone not found", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/v1/geo/snapshots", protect(func(w http.ResponseWriter, r *http.Request) {
		if snapshots == nil {
			http.Error(w, "snapshot export is not configured", http.StatusServiceUnavailable)
			return
		}
		account, err := operatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		snapshotOperations.Lock()
		defer snapshotOperations.Unlock()
		ctx, release, ok := lockSnapshots(w, r, store, false)
		if !ok {
			return
		}
		defer release()
		list, err := listSnapshots(ctx, snapshots, snapshotPrefix, account)
		if err != nil {
			http.Error(w, "could not list zone snapshots", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
	}))
	mux.HandleFunc("POST /api/v1/geo/snapshots/export", protect(func(w http.ResponseWriter, r *http.Request) {
		if snapshots == nil {
			http.Error(w, "snapshot export is not configured", http.StatusServiceUnavailable)
			return
		}
		operatorAccountID, err := operatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		snapshotOperations.Lock()
		defer snapshotOperations.Unlock()
		ctx, release, ok := lockSnapshots(w, r, store, false)
		if !ok {
			return
		}
		defer release()
		export, err := exportSnapshot(ctx, store, fencedSnapshotStore{snapshots}, snapshotPrefix, operatorAccountID, time.Now)
		if err != nil {
			http.Error(w, "could not export zone snapshot", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(export)
	}))
	mux.HandleFunc("DELETE /api/v1/geo/snapshots/{id}", protect(func(w http.ResponseWriter, r *http.Request) {
		deletable, ok := snapshots.(geosnapshot.DeleteStore)
		if !ok {
			http.Error(w, "snapshot deletion is unavailable", http.StatusServiceUnavailable)
			return
		}
		account, err := operatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !snapshotOperations.TryLock() {
			http.Error(w, "another snapshot operation is in progress", http.StatusConflict)
			return
		}
		defer snapshotOperations.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		ctx, release, acquired := lockSnapshots(w, r.WithContext(ctx), store, true)
		if !acquired {
			return
		}
		defer release()
		deleteSnapshot(w, r.WithContext(ctx), fencedDeleteStore{fencedSnapshotStore{deletable}, deletable}, snapshotPrefix, account)
	}))
	mux.HandleFunc("POST /api/v1/geo/snapshots/{id}/load", protect(func(w http.ResponseWriter, r *http.Request) {
		loader, ok := store.(snapshotLoader)
		if snapshots == nil || !ok {
			http.Error(w, "snapshot loading is unavailable", http.StatusServiceUnavailable)
			return
		}
		account, err := operatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !snapshotOperations.TryLock() {
			http.Error(w, "another snapshot is being loaded", http.StatusConflict)
			return
		}
		defer snapshotOperations.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		ctx, release, acquired := lockSnapshots(w, r.WithContext(ctx), store, true)
		if !acquired {
			return
		}
		defer release()
		loadSnapshot(w, r.WithContext(ctx), loader, snapshots, snapshotPrefix, account)
	}))
	mux.HandleFunc("POST /api/v1/geo/editor/rpc/save_zone", protect(func(w http.ResponseWriter, r *http.Request) {
		var request SaveRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			http.Error(w, "invalid zone request", http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			http.Error(w, "invalid zone request", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(request.Name) == "" || len(request.Name) > 120 || len(request.Geometry) == 0 || (request.ID == nil) != (request.Revision == nil) {
			http.Error(w, "invalid zone request", http.StatusBadRequest)
			return
		}
		operatorAccountID, err := operatorAccountID(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if request.ZoneType == "" {
			request.ZoneType = DefaultZoneType
		}
		if request.ZoneType != "residential" && request.ZoneType != "commercial" {
			http.Error(w, "invalid zone type", http.StatusBadRequest)
			return
		}
		if request.AccessScope == "" {
			request.AccessScope = DefaultAccessScope
			if operatorAccountID == DefaultOperatorAccountID {
				request.AccessScope = PlatformSharedAccessScope
			}
		}
		if request.AccessScope != DefaultAccessScope && request.AccessScope != PlatformSharedAccessScope {
			http.Error(w, "invalid access scope", http.StatusBadRequest)
			return
		}
		if request.AccessScope == PlatformSharedAccessScope && operatorAccountID != DefaultOperatorAccountID {
			http.Error(w, "platform-shared zones require the default operator account", http.StatusForbidden)
			return
		}
		saved, err := store.Save(r.Context(), operatorAccountID, request)
		if err != nil {
			http.Error(w, "could not save zone", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(saved.ID)
	}))
	return mux, nil
}

func operatorAccountIDFromHeader(r *http.Request, header string) (string, error) {
	operatorAccountID := strings.TrimSpace(r.Header.Get(header))
	if operatorAccountID == "" {
		return DefaultOperatorAccountID, nil
	}
	if len(operatorAccountID) > 63 {
		return "", errors.New("operator account ID is too long")
	}
	for index, char := range operatorAccountID {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' || char == '.' {
			if index == 0 && (char < 'a' || char > 'z') {
				return "", errors.New("operator account ID is invalid")
			}
			continue
		}
		return "", errors.New("operator account ID is invalid")
	}
	return operatorAccountID, nil
}

func operatorAccountID(r *http.Request) (string, error) {
	return operatorAccountIDFromHeader(r, OperatorAccountHeader)
}

func applicationOperatorAccountID(r *http.Request) (string, error) {
	return operatorAccountIDFromHeader(r, ApplicationOperatorAccountHeader)
}

func validIdentityToken(encoded, expected string) bool {
	if strings.TrimSpace(expected) == "" {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	return err == nil && subtle.ConstantTimeCompare(decoded, []byte(expected)) == 1
}

func nearbyParams(r *http.Request) (float64, float64, float64, int, error) {
	latitude, longitude, radiusKM, err := nearbyCoordinates(r, 10)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	limit := 5
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			return 0, 0, 0, 0, errors.New("limit must be between 1 and 100")
		}
	}
	return latitude, longitude, radiusKM, limit, nil
}

func nearbyOffset(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("offset"))
	if raw == "" {
		return 0, nil
	}
	offset, err := strconv.Atoi(raw)
	if err != nil || offset < 0 || offset > 100000 {
		return 0, errors.New("offset must be between 0 and 100000")
	}
	return offset, nil
}

func nearbyCoordinates(r *http.Request, maxRadiusKM float64) (float64, float64, float64, error) {
	latitude, err := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("latitude")), 64)
	if err != nil || math.IsNaN(latitude) || latitude < -90 || latitude > 90 {
		return 0, 0, 0, errors.New("latitude must be between -90 and 90")
	}
	longitude, err := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("longitude")), 64)
	if err != nil || math.IsNaN(longitude) || longitude < -180 || longitude > 180 {
		return 0, 0, 0, errors.New("longitude must be between -180 and 180")
	}
	radiusKM, err := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("radius_km")), 64)
	if err != nil || math.IsNaN(radiusKM) || radiusKM <= 0 || radiusKM > maxRadiusKM {
		return 0, 0, 0, fmt.Errorf("radius_km must be greater than 0 and no more than %g", maxRadiusKM)
	}
	return latitude, longitude, radiusKM, nil
}

func writeNearbyZonitySearch(w http.ResponseWriter, r *http.Request, store Store, account string, limit, offset int) {
	latitude, longitude, radiusKM, err := nearbyCoordinates(r, 100)
	var filterIDs []string
	if ids := r.URL.Query().Get("ids"); ids != "" {
		filterIDs = strings.Split(ids, ",")
	}
	var selectedIDs []string
	if ids := r.URL.Query().Get("selected"); ids != "" {
		selectedIDs = strings.Split(ids, ",")
	}
	if err != nil || len(selectedIDs) > 100 || len(filterIDs) > 100 {
		http.Error(w, "invalid nearby zonity search", http.StatusBadRequest)
		return
	}
	ownedOnly := r.URL.Query().Get("owned_only") == "true"
	filter := make(map[string]bool, len(filterIDs))
	for _, id := range filterIDs {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed.String() != id {
			http.Error(w, "invalid zone ID filter", http.StatusBadRequest)
			return
		}
		filter[id] = true
	}
	selected := make(map[string]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		// Missing or retired IDs never match an account-visible zonity.
		selected[id] = true
	}
	stored, err := readStoredZones(r.Context(), store, account)
	if err != nil {
		http.Error(w, "zone data unavailable", http.StatusServiceUnavailable)
		return
	}
	type option struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		DistanceKM float64 `json:"distance_km"`
	}
	nearby, included := []option{}, []option{}
	for _, zone := range stored {
		if ownedOnly && zone.OperatorAccountID != account {
			continue
		}
		distance := haversineKM(latitude, longitude, zone.CenterLatitude, zone.CenterLongitude)
		item := option{ID: zone.ID, Name: zone.Name, DistanceKM: distance}
		if distance <= radiusKM && (len(filter) == 0 || filter[zone.ID]) {
			nearby = append(nearby, item)
		}
		if selected[zone.ID] {
			included = append(included, item)
		}
	}
	sort.Slice(nearby, func(i, j int) bool {
		if nearby[i].DistanceKM == nearby[j].DistanceKM {
			return nearby[i].ID < nearby[j].ID
		}
		return nearby[i].DistanceKM < nearby[j].DistanceKM
	})
	total := len(nearby)
	start := min(offset, total)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Zonities []option `json:"zonities"`
		Selected []option `json:"selected"`
		Total    int      `json:"total"`
	}{nearby[start:min(start+limit, total)], included, total})
}

type storedGeoZone struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	OperatorAccountID string          `json:"operator_account_id"`
	ZoneType          string          `json:"zone_type"`
	AccessScope       string          `json:"access_scope"`
	CenterLatitude    float64         `json:"center_latitude"`
	CenterLongitude   float64         `json:"center_longitude"`
	Geometry          json.RawMessage `json:"geometry"`
}

func readStoredZones(ctx context.Context, store Store, operatorAccountID string) ([]storedGeoZone, error) {
	payload, err := store.List(ctx, operatorAccountID)
	if err != nil {
		return nil, fmt.Errorf("list zones: %w", err)
	}
	var stored []storedGeoZone
	if err := json.Unmarshal(payload, &stored); err != nil {
		return nil, fmt.Errorf("decode zones: %w", err)
	}
	return stored, nil
}

func findZone(ctx context.Context, store Store, operatorAccountID, id string) (NearbyZone, bool, error) {
	stored, err := readStoredZones(ctx, store, operatorAccountID)
	if err != nil {
		return NearbyZone{}, false, err
	}
	for _, zone := range stored {
		if zone.ID == id {
			return NearbyZone{ID: zone.ID, Name: zone.Name, OperatorAccountID: zone.OperatorAccountID, ZoneType: zone.ZoneType, AccessScope: zone.AccessScope, Latitude: zone.CenterLatitude, Longitude: zone.CenterLongitude}, true, nil
		}
	}
	return NearbyZone{}, false, nil
}

func listNearbyZones(ctx context.Context, store Store, operatorAccountID string, latitude, longitude, radiusKM float64, limit, offset int) ([]NearbyZone, error) {
	stored, err := readStoredZones(ctx, store, operatorAccountID)
	if err != nil {
		return nil, err
	}
	zones := make([]NearbyZone, 0, len(stored))
	for _, zone := range stored {
		distance := haversineKM(latitude, longitude, zone.CenterLatitude, zone.CenterLongitude)
		if distance <= radiusKM {
			insideBoundary, err := pointInsideGeometry(longitude, latitude, zone.Geometry)
			if err != nil {
				return nil, fmt.Errorf("check zone %s boundary: %w", zone.ID, err)
			}
			zones = append(zones, NearbyZone{ID: zone.ID, Name: zone.Name, OperatorAccountID: zone.OperatorAccountID, ZoneType: zone.ZoneType, AccessScope: zone.AccessScope, Latitude: zone.CenterLatitude, Longitude: zone.CenterLongitude, Distance: distance, InsideBoundary: insideBoundary})
		}
	}
	sort.Slice(zones, func(i, j int) bool {
		if zones[i].Distance == zones[j].Distance {
			return zones[i].ID < zones[j].ID
		}
		return zones[i].Distance < zones[j].Distance
	})
	start := min(offset, len(zones))
	return zones[start:min(start+limit, len(zones))], nil
}

func pointInsideGeometry(x, y float64, raw json.RawMessage) (bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return false, nil
	}
	var geometry struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	}
	if err := json.Unmarshal(raw, &geometry); err != nil {
		return false, err
	}
	switch geometry.Type {
	case "Polygon":
		var polygon [][][]float64
		if err := json.Unmarshal(geometry.Coordinates, &polygon); err != nil {
			return false, err
		}
		return pointInsidePolygon(x, y, polygon), nil
	case "MultiPolygon":
		var polygons [][][][]float64
		if err := json.Unmarshal(geometry.Coordinates, &polygons); err != nil {
			return false, err
		}
		for _, polygon := range polygons {
			if pointInsidePolygon(x, y, polygon) {
				return true, nil
			}
		}
		return false, nil
	default:
		return false, fmt.Errorf("unsupported boundary geometry %q", geometry.Type)
	}
}

func pointInsidePolygon(x, y float64, rings [][][]float64) bool {
	if len(rings) == 0 || !pointInsideRing(x, y, rings[0]) {
		return false
	}
	for _, hole := range rings[1:] {
		if pointInsideRing(x, y, hole) {
			return false
		}
	}
	return true
}

func pointInsideRing(x, y float64, ring [][]float64) bool {
	if len(ring) < 3 {
		return false
	}
	inside := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		if len(ring[i]) < 2 || len(ring[j]) < 2 {
			continue
		}
		xi, yi := ring[i][0], ring[i][1]
		xj, yj := ring[j][0], ring[j][1]
		if pointOnSegment(x, y, xi, yi, xj, yj) {
			return true
		}
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
	}
	return inside
}

func pointOnSegment(x, y, x1, y1, x2, y2 float64) bool {
	const epsilon = 1e-12
	cross := (y-y1)*(x2-x1) - (x-x1)*(y2-y1)
	if math.Abs(cross) > epsilon {
		return false
	}
	return x >= math.Min(x1, x2)-epsilon && x <= math.Max(x1, x2)+epsilon && y >= math.Min(y1, y2)-epsilon && y <= math.Max(y1, y2)+epsilon
}

func haversineKM(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKM = 6371.0088
	const degreesToRadians = 3.141592653589793 / 180
	lat1 *= degreesToRadians
	lat2 *= degreesToRadians
	dLat := lat2 - lat1
	dLon := (lon2 - lon1) * degreesToRadians
	a := min(1, math.Sin(dLat/2)*math.Sin(dLat/2)+math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2))
	return earthRadiusKM * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

const (
	defaultZonePageSize = 25
	maxZonePageSize     = 100
)

func pageParams(r *http.Request) (int, int, error) {
	limit := defaultZonePageSize
	offset := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxZonePageSize {
			return 0, 0, fmt.Errorf("limit must be between 1 and %d", maxZonePageSize)
		}
		limit = parsed
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return 0, 0, errors.New("offset must be zero or greater")
		}
		offset = parsed
	}
	return limit, offset, nil
}

func filterZonePage(store Store, ctx context.Context, operatorAccountID, term string, limit, offset int, ownedOnly bool) (json.RawMessage, int, error) {
	payload, err := store.List(ctx, operatorAccountID)
	if err != nil {
		return nil, 0, err
	}
	var all []map[string]any
	if err := json.Unmarshal(payload, &all); err != nil {
		return nil, 0, fmt.Errorf("decode zones: %w", err)
	}
	term = strings.ToLower(term)
	matches := make([]map[string]any, 0, len(all))
	for _, zone := range all {
		if owner, _ := zone["operator_account_id"].(string); ownedOnly && owner != operatorAccountID {
			continue
		}
		name, _ := zone["name"].(string)
		id, _ := zone["id"].(string)
		description, _ := zone["description"].(string)
		if term == "" || strings.Contains(strings.ToLower(name), term) || strings.Contains(strings.ToLower(id), term) || strings.Contains(strings.ToLower(description), term) {
			matches = append(matches, zone)
		}
	}
	if offset >= len(matches) {
		return json.RawMessage("[]"), len(matches), nil
	}
	end := offset + limit
	if end > len(matches) {
		end = len(matches)
	}
	page, err := json.Marshal(matches[offset:end])
	if err != nil {
		return nil, 0, fmt.Errorf("encode zones: %w", err)
	}
	return page, len(matches), nil
}

func lockSnapshots(w http.ResponseWriter, r *http.Request, store Store, try bool) (context.Context, func(), bool) {
	locker, ok := store.(interface {
		LockSnapshots(context.Context, bool) (context.Context, func(), bool, error)
	})
	if !ok {
		return r.Context(), func() {}, true
	}
	ctx, release, acquired, err := locker.LockSnapshots(r.Context(), try)
	if err != nil {
		http.Error(w, "snapshot coordination is unavailable", http.StatusServiceUnavailable)
		return r.Context(), nil, false
	}
	if !acquired {
		http.Error(w, "another snapshot operation is in progress", http.StatusConflict)
		return r.Context(), nil, false
	}
	return ctx, release, true
}

func exportSnapshot(ctx context.Context, store Store, snapshots SnapshotObjectStore, prefix, operatorAccountID string, now func() time.Time) (SnapshotExport, error) {
	content, err := store.Export(ctx, operatorAccountID)
	if err != nil {
		return SnapshotExport{}, err
	}
	return geosnapshot.WriteForAccount(ctx, snapshots, prefix, content, now(), operatorAccountID)
}

func listSnapshots(ctx context.Context, snapshots SnapshotObjectStore, prefix, account string) (SnapshotList, error) {
	keys, err := snapshots.List(ctx, prefix)
	if err != nil {
		return SnapshotList{}, fmt.Errorf("list snapshot objects: %w", err)
	}
	result := SnapshotList{Prefix: prefix, Snapshots: make([]SnapshotExport, 0)}
	for _, key := range keys {
		if !geosnapshot.IsManifestKey(key) {
			continue
		}
		body, err := snapshots.Get(ctx, key)
		if err != nil {
			return SnapshotList{}, fmt.Errorf("read snapshot manifest: %w", err)
		}
		payload, readErr := io.ReadAll(io.LimitReader(body, 1<<20+1))
		closeErr := body.Close()
		if readErr != nil {
			return SnapshotList{}, fmt.Errorf("read snapshot manifest: %w", readErr)
		}
		if closeErr != nil {
			return SnapshotList{}, fmt.Errorf("close snapshot manifest: %w", closeErr)
		}
		if len(payload) > 1<<20 {
			return SnapshotList{}, errors.New("snapshot manifest is too large")
		}
		var snapshot SnapshotExport
		if err := json.Unmarshal(payload, &snapshot); err != nil {
			return SnapshotList{}, fmt.Errorf("decode snapshot manifest: %w", err)
		}
		if snapshot.SchemaVersion != 1 || snapshot.SnapshotID == "" || snapshot.ContentKey == "" || snapshot.ManifestKey != key {
			return SnapshotList{}, fmt.Errorf("invalid snapshot manifest %q", key)
		}
		if snapshot.OperatorAccount == "" || snapshot.OperatorAccount == account {
			result.Snapshots = append(result.Snapshots, snapshot)
		}
	}
	sort.Slice(result.Snapshots, func(i, j int) bool {
		if result.Snapshots[i].ExportedAt == result.Snapshots[j].ExportedAt {
			return result.Snapshots[i].SnapshotID > result.Snapshots[j].SnapshotID
		}
		return result.Snapshots[i].ExportedAt > result.Snapshots[j].ExportedAt
	})
	return result, nil
}
