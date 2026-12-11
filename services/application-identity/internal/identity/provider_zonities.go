package identity

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	providerClaimUserIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	zonityIDPattern            = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	errOwnedZonityNotFound     = errors.New("owned Zonity not found")
	errZonityMembershipNeeded  = errors.New("an active membership in this Zonity is required")
)

type managedZonity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type providerZonityPage struct {
	Zonities       []managedZonity `json:"zonities"`
	NextOffset     *int            `json:"next_offset,omitempty"`
	PreviousOffset *int            `json:"previous_offset,omitempty"`
}

type providerZonityMemberStore interface {
	GetOnboardingState(context.Context, string) (string, error)
	ListActiveMemberships(context.Context, string, string) ([]ActiveMembership, error)
}

func (h HTTPHandler) providerZonityMemberships(w http.ResponseWriter, r *http.Request, account, userID string) ([]ActiveMembership, bool) {
	if !providerClaimUserIDPattern.MatchString(userID) {
		authError(w, r, http.StatusBadRequest, "Invalid application user.")
		return nil, false
	}
	store, ok := h.Service.store.(providerZonityMemberStore)
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return nil, false
	}
	state, err := store.GetOnboardingState(r.Context(), userID)
	if errors.Is(err, sql.ErrNoRows) || state == "suspended" {
		authError(w, r, http.StatusNotFound, "This account is unavailable for provider setup.")
		return nil, false
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return nil, false
	}
	memberships, err := store.ListActiveMemberships(r.Context(), userID, account)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return nil, false
	}
	return memberships, true
}

func hasProviderZonityMembership(memberships []ActiveMembership, zonityID string) bool {
	return slices.ContainsFunc(memberships, func(membership ActiveMembership) bool {
		return membership.ZoneID == zonityID
	})
}

func (h HTTPHandler) providerZonityAccount(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return "", false
	}
	if !h.providerZonityServiceAuthorized(w, r) {
		return "", false
	}
	account := r.URL.Query().Get("operator_account_id")
	if !operatorAccountIDPattern.MatchString(account) {
		authError(w, r, http.StatusBadRequest, "Invalid Zonity scope.")
		return "", false
	}
	if h.Service == nil || h.Service.geoZoneReader == nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return "", false
	}
	return account, true
}

func (h HTTPHandler) getProviderZonity(w http.ResponseWriter, r *http.Request) {
	account, ok := h.providerZonityAccount(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	id, actor := query.Get("zonity_id"), query.Get("application_user_id")
	if !zonityIDPattern.MatchString(id) {
		authError(w, r, http.StatusBadRequest, "Invalid request to manage a Zonity.")
		return
	}
	memberships, ok := h.providerZonityMemberships(w, r, account, actor)
	if !ok {
		return
	}
	zone, err := h.Service.ownedZonity(r.Context(), account, id)
	switch {
	case errors.Is(err, errOwnedZonityNotFound):
		authError(w, r, http.StatusNotFound, "This Zonity is unavailable for provider setup.")
	case err != nil:
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
	case !hasProviderZonityMembership(memberships, id):
		authError(w, r, http.StatusUnprocessableEntity, errZonityMembershipNeeded.Error())
	default:
		writeAuthJSON(w, http.StatusOK, managedZonity{ID: zone.ID, Name: zone.Name})
	}
}

func (h HTTPHandler) nearbyProviderZonities(w http.ResponseWriter, r *http.Request) {
	account, ok := h.providerZonityAccount(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	latitude, latErr := strconv.ParseFloat(query.Get("latitude"), 64)
	longitude, lonErr := strconv.ParseFloat(query.Get("longitude"), 64)
	if latErr != nil || lonErr != nil || !validCoordinates(latitude, longitude) {
		authError(w, r, http.StatusBadRequest, "Choose a valid location.")
		return
	}
	offset := 0
	if query.Has("offset") {
		value, err := strconv.Atoi(query.Get("offset"))
		if err != nil || value < 0 {
			authError(w, r, http.StatusBadRequest, "Choose a valid Zonity page.")
			return
		}
		offset = value
	}
	memberships, ok := h.providerZonityMemberships(w, r, account, query.Get("application_user_id"))
	if !ok {
		return
	}
	var memberZonities []string
	for _, membership := range memberships {
		if zonityIDPattern.MatchString(membership.ZoneID) {
			memberZonities = append(memberZonities, membership.ZoneID)
		}
	}
	if len(memberZonities) == 0 {
		writeAuthJSON(w, http.StatusOK, providerZonityPage{Zonities: []managedZonity{}})
		return
	}
	reader, ok := h.Service.geoZoneReader.(interface {
		nearbyOwnedZonities(context.Context, string, float64, float64, []string, int) (providerZonityPage, error)
	})
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return
	}
	page, err := reader.nearbyOwnedZonities(r.Context(), account, latitude, longitude, memberZonities, offset)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return
	}
	page.Zonities = slices.DeleteFunc(page.Zonities, func(zone managedZonity) bool {
		return !hasProviderZonityMembership(memberships, zone.ID)
	})
	writeAuthJSON(w, http.StatusOK, page)
}

func (s *Service) ownedZonity(ctx context.Context, account, id string) (Zone, error) {
	zone, err := s.geoZoneReader.GetZone(ctx, account, id)
	if errors.Is(err, ErrGeoZoneNotFound) {
		return Zone{}, errOwnedZonityNotFound
	}
	if err != nil {
		return Zone{}, err
	}
	// Platform sharing grants visibility. Management follows the owning tenant.
	if zone.ID != id || zone.OperatorAccountID != account || strings.TrimSpace(zone.Name) == "" || !zone.ZoneType.Valid() {
		return Zone{}, errOwnedZonityNotFound
	}
	return zone, nil
}

func (h HTTPHandler) providerZonityServiceAuthorized(w http.ResponseWriter, r *http.Request) bool {
	if len(h.ProviderInternalKey) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Appliance-Internal-Auth")), []byte(h.ProviderInternalKey)) != 1 {
		authError(w, r, http.StatusForbidden, "Provider service authentication required.")
		return false
	}
	return true
}
