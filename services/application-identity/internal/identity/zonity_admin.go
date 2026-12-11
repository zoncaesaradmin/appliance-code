package identity

import (
	"cmp"
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	zonityIDPattern          = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	zonityAdminUserIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	errZonityAdminNotFound   = errors.New("eligible Zonity or application user not found")
	errInitialZonityAdminSet = errors.New("initial Zonity administrator already assigned")
)

type initialZonityAdmin struct {
	ZonityID string `json:"zonity_id"`
	UserID   string `json:"application_user_id"`
}

type zonityAdminStore interface {
	provisionInitialZonityAdmin(context.Context, string, Zone, string, time.Time) error
	activeZonityManagementIDs(context.Context, string, string, string) ([]string, error)
}

func validZonityAdminScope(account string, input initialZonityAdmin) bool {
	return operatorAccountIDPattern.MatchString(account) &&
		zonityIDPattern.MatchString(input.ZonityID) && zonityAdminUserIDPattern.MatchString(input.UserID)
}

func (h HTTPHandler) provisionInitialZonityAdmin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if !matchesZonityServiceKey(r, h.ZonitySetupKey) {
		authError(w, r, http.StatusForbidden, "Zonity setup proxy authentication required.")
		return
	}
	audience := r.Header.Get("X-Appliance-Auth-Audience")
	account := r.Header.Get("X-Appliance-Operator-Account-ID")
	scopes := strings.Split(r.Header.Get("X-Appliance-Scopes"), ",")
	roles := strings.Split(r.Header.Get("X-Appliance-Roles"), ",")
	if (audience != "console") ||
		strings.TrimSpace(r.Header.Get("X-Appliance-Operator-User-ID")) == "" ||
		!operatorAccountIDPattern.MatchString(account) || !slices.Contains(scopes, "geo.write") ||
		!slices.Contains(roles, "administrator") {
		authError(w, r, http.StatusForbidden, "Appliance administrator authority required for Zonity setup.")
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		authError(w, r, http.StatusUnsupportedMediaType, "Send JSON content.")
		return
	}
	var input initialZonityAdmin
	if !readAuthJSON(w, r, &input) {
		return
	}
	if !validZonityAdminScope(account, input) {
		authError(w, r, http.StatusBadRequest, "A valid Zonity ID and application user ID are required.")
		return
	}
	store, ok := h.zonityAdminStore()
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Zonity setup is unavailable.")
		return
	}
	zone, err := h.Service.ownedZonity(r.Context(), account, input.ZonityID)
	if err == nil {
		err = store.provisionInitialZonityAdmin(r.Context(), account, zone, input.UserID, h.Service.now())
	}
	switch {
	case errors.Is(err, errZonityAdminNotFound):
		authError(w, r, http.StatusNotFound, "The Zonity or eligible application user was not found in this scope.")
	case errors.Is(err, errInitialZonityAdminSet):
		authError(w, r, http.StatusConflict, "The initial Zonity administrator has already been assigned.")
	case err != nil:
		authError(w, r, http.StatusServiceUnavailable, "Zonity setup is unavailable.")
	default:
		writeAuthJSON(w, http.StatusOK, input)
	}
}

func (h HTTPHandler) verifyZonityAdmin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if !matchesZonityServiceKey(r, h.ProviderInternalKey) {
		authError(w, r, http.StatusForbidden, "Provider service authentication required.")
		return
	}
	query := r.URL.Query()
	account := query.Get("operator_account_id")
	input := initialZonityAdmin{ZonityID: query.Get("zonity_id"), UserID: query.Get("application_user_id")}
	if !validZonityAdminScope(account, input) {
		authError(w, r, http.StatusBadRequest, "Invalid Zonity administrator scope.")
		return
	}
	store, ok := h.zonityAdminStore()
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Zonity verification is unavailable.")
		return
	}
	ids, err := store.activeZonityManagementIDs(r.Context(), account, input.UserID, input.ZonityID)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonity verification is unavailable.")
		return
	}
	if len(ids) == 0 {
		authError(w, r, http.StatusNotFound, "No active Zonity administrator assignment was found.")
		return
	}
	zone, err := h.Service.ownedZonity(r.Context(), account, input.ZonityID)
	switch {
	case errors.Is(err, errZonityAdminNotFound):
		authError(w, r, http.StatusNotFound, "No active Zonity administrator assignment was found.")
	case err != nil:
		authError(w, r, http.StatusServiceUnavailable, "Zonity verification is unavailable.")
	default:
		writeAuthJSON(w, http.StatusOK, managedZonity{ID: zone.ID, Name: zone.Name})
	}
}

func matchesZonityServiceKey(r *http.Request, key string) bool {
	return len(key) >= 32 && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Appliance-Internal-Auth")), []byte(key)) == 1
}

func (h HTTPHandler) zonityAdminStore() (zonityAdminStore, bool) {
	if h.Service == nil || h.Service.geoZoneReader == nil {
		return nil, false
	}
	store, ok := h.Service.store.(zonityAdminStore)
	return store, ok
}

func (s *Service) ownedZonity(ctx context.Context, account, id string) (Zone, error) {
	zone, err := s.geoZoneReader.GetZone(ctx, account, id)
	if errors.Is(err, ErrGeoZoneNotFound) {
		return Zone{}, errZonityAdminNotFound
	}
	if err != nil {
		return Zone{}, err
	}
	// Platform sharing grants visibility. Setup follows the owning tenant.
	if zone.ID != id || zone.OperatorAccountID != account || strings.TrimSpace(zone.Name) == "" || !zone.ZoneType.Valid() {
		return Zone{}, errZonityAdminNotFound
	}
	return zone, nil
}

func (s *PostgresStore) provisionInitialZonityAdmin(ctx context.Context, account string, zone Zone, user string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin initial Zonity administrator assignment: %w", err)
	}
	defer tx.Rollback()

	var eligible string
	err = tx.QueryRowContext(ctx, `
		SELECT u.id FROM identity_users u
		JOIN identity_operator_accounts a ON a.id=$2 AND a.status='active'
		WHERE u.id=$1 AND u.onboarding_state<>'suspended'
		FOR SHARE OF u,a`, user, account).Scan(&eligible)
	if errors.Is(err, sql.ErrNoRows) {
		return errZonityAdminNotFound
	}
	if err != nil {
		return fmt.Errorf("validate Zonity administrator: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO identity_zones (id, operator_account_id, zone_type, created_at)
		VALUES ($1,$2,$3,$4) ON CONFLICT (id) DO NOTHING`, zone.ID, account, zone.ZoneType, now); err != nil {
		return fmt.Errorf("ensure administrator Zonity reference: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO identity_zonity_management_admins (user_id,operator_account_id,zone_id,status,assigned_at)
		SELECT $1,$2,z.id,'active',$4 FROM identity_zones z WHERE z.id=$3 AND z.operator_account_id=$2
		ON CONFLICT (zone_id) DO NOTHING`, user, account, zone.ID, now)
	if err != nil {
		return fmt.Errorf("assign initial Zonity administrator: %w", err)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check initial Zonity administrator insert: %w", err)
	}
	if inserted == 0 {
		var assignedUser, status string
		err := tx.QueryRowContext(ctx, `
			SELECT user_id,status FROM identity_zonity_management_admins WHERE zone_id=$1 AND operator_account_id=$2`,
			zone.ID, account).Scan(&assignedUser, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return errZonityAdminNotFound
		}
		if err != nil {
			return fmt.Errorf("check initial Zonity administrator assignment: %w", err)
		}
		if assignedUser == user && status == "active" {
			return nil
		}
		return errInitialZonityAdminSet
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit initial Zonity administrator: %w", err)
	}
	return nil
}

func (s *PostgresStore) activeZonityManagementIDs(ctx context.Context, account, user, zonityID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.zone_id FROM identity_zonity_management_admins a
		JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
		JOIN identity_operator_accounts o ON o.id=a.operator_account_id AND o.status='active'
		JOIN identity_zones z ON z.id=a.zone_id AND z.operator_account_id=a.operator_account_id
		WHERE a.operator_account_id=$1 AND a.user_id=$2 AND a.status='active' AND ($3='' OR a.zone_id=$3)
		ORDER BY a.zone_id`, account, user, zonityID)
	if err != nil {
		return nil, fmt.Errorf("check active Zonity administrator: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read managed Zonity ID: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type managedZonity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (h HTTPHandler) listVerifiedProviderZonities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if !matchesZonityServiceKey(r, h.ProviderInternalKey) {
		authError(w, r, http.StatusForbidden, "Provider service authentication required.")
		return
	}
	query := r.URL.Query()
	account, user := query.Get("operator_account_id"), query.Get("application_user_id")
	if !operatorAccountIDPattern.MatchString(account) || !zonityAdminUserIDPattern.MatchString(user) {
		authError(w, r, http.StatusBadRequest, "Invalid Zonity administrator scope.")
		return
	}
	nearby := query.Has("latitude") || query.Has("longitude")
	var latitude, longitude float64
	if nearby {
		var latErr, lonErr error
		latitude, latErr = strconv.ParseFloat(query.Get("latitude"), 64)
		longitude, lonErr = strconv.ParseFloat(query.Get("longitude"), 64)
		if latErr != nil || lonErr != nil || !validCoordinates(latitude, longitude) {
			authError(w, r, http.StatusBadRequest, "Choose a valid location.")
			return
		}
	}
	store, ok := h.zonityAdminStore()
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Zonity verification is unavailable.")
		return
	}
	ids, err := store.activeZonityManagementIDs(r.Context(), account, user, "")
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonity verification is unavailable.")
		return
	}
	matches := make([]Zone, 0, len(ids))
	for _, id := range ids {
		zone, err := h.Service.ownedZonity(r.Context(), account, id)
		if errors.Is(err, errZonityAdminNotFound) {
			continue
		}
		if err != nil {
			authError(w, r, http.StatusServiceUnavailable, "Zonity verification is unavailable.")
			return
		}
		if nearby {
			zone.Distance = haversineKM(latitude, longitude, zone.Latitude, zone.Longitude)
			if zone.Distance > onboardingRadiusKM {
				continue
			}
		}
		matches = append(matches, zone)
	}
	if nearby {
		slices.SortStableFunc(matches, func(a, b Zone) int { return cmp.Compare(a.Distance, b.Distance) })
	}
	zones := make([]managedZonity, 0, len(matches))
	for _, zone := range matches {
		zones = append(zones, managedZonity{ID: zone.ID, Name: zone.Name})
	}
	writeAuthJSON(w, http.StatusOK, map[string][]managedZonity{"zonities": zones})
}
