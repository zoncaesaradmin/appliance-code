package identity

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

var (
	providerClaimUserIDPattern  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	zonityIDPattern             = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	errOwnedZonityNotFound      = errors.New("owned Zonity not found")
	errZonityMembershipNeeded   = errors.New("an active membership in this Zonity is required")
	errResidentMembershipNeeded = errors.New("You must be an active resident of this Zonity to set it up.")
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

type memberProviderZonities struct {
	Zonities            []managedZonity `json:"zonities"`
	HasActiveMembership bool            `json:"has_active_membership"`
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
	requiredType := MembershipType(query.Get("membership_type"))
	if !zonityIDPattern.MatchString(id) {
		authError(w, r, http.StatusBadRequest, "Invalid request to manage a Zonity.")
		return
	}
	if query.Has("membership_type") && requiredType != MembershipTypeResident {
		authError(w, r, http.StatusBadRequest, "Invalid membership type for Zonity setup.")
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
	case !slices.ContainsFunc(memberships, func(membership ActiveMembership) bool {
		return membership.ZoneID == id && (requiredType == "" || membership.MembershipType == requiredType)
	}):
		detail := errZonityMembershipNeeded.Error()
		if requiredType == MembershipTypeResident {
			detail = errResidentMembershipNeeded.Error()
		}
		authError(w, r, http.StatusUnprocessableEntity, detail)
	default:
		writeAuthJSON(w, http.StatusOK, managedZonity{ID: zone.ID, Name: zone.Name})
	}
}

func (h HTTPHandler) listMemberProviderZonities(w http.ResponseWriter, r *http.Request) {
	account, ok := h.providerZonityAccount(w, r)
	if !ok {
		return
	}
	memberships, ok := h.providerZonityMemberships(w, r, account, r.URL.Query().Get("application_user_id"))
	if !ok {
		return
	}
	result := memberProviderZonities{Zonities: make([]managedZonity, 0, len(memberships)), HasActiveMembership: len(memberships) > 0}
	for _, membership := range memberships {
		if membership.MembershipType != MembershipTypeResident || !zonityIDPattern.MatchString(membership.ZoneID) {
			continue
		}
		zone, err := h.Service.ownedZonity(r.Context(), account, membership.ZoneID)
		if errors.Is(err, errOwnedZonityNotFound) {
			continue
		}
		if err != nil {
			authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
			return
		}
		result.Zonities = append(result.Zonities, managedZonity{ID: zone.ID, Name: zone.Name})
	}
	writeAuthJSON(w, http.StatusOK, result)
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
