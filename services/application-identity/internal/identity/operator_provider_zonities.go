package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

var errSuspendedZonityAdministrator = errors.New("account is suspended")

func (h HTTPHandler) operatorProviderZonities(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.searchOperatorProviderZonities(w, r)
	case http.MethodPost:
		h.resolveOperatorZonityAdministrator(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
	}
}

func (h HTTPHandler) searchOperatorProviderZonities(w http.ResponseWriter, r *http.Request) {
	account, ok := h.providerZonityAccount(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	term := strings.TrimSpace(q.Get("q"))
	offset := 0
	var err error
	if q.Has("offset") {
		offset, err = strconv.Atoi(q.Get("offset"))
	}
	if err != nil || offset < 0 || len(term) > 120 {
		authError(w, r, http.StatusBadRequest, "Choose a valid Zonity search.")
		return
	}
	reader, ok := h.Service.geoZoneReader.(interface {
		searchOwnedZonities(context.Context, string, url.Values, int) (providerZonityPage, error)
	})
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return
	}
	page, err := reader.searchOwnedZonities(r.Context(), account, url.Values{"q": {term}}, offset)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return
	}
	writeAuthJSON(w, http.StatusOK, page)
}

func (h HTTPHandler) resolveOperatorZonityAdministrator(w http.ResponseWriter, r *http.Request) {
	if !h.providerZonityServiceAuthorized(w, r) {
		return
	}
	var input struct {
		Account string `json:"operator_account_id"`
		Zonity  string `json:"zonity_id"`
		Phone   string `json:"phone"`
	}
	if !readAuthJSON(w, r, &input) {
		return
	}
	if !operatorAccountIDPattern.MatchString(input.Account) || !zonityIDPattern.MatchString(input.Zonity) || !phonePattern.MatchString(input.Phone) {
		authError(w, r, http.StatusBadRequest, "Choose a Zonity and enter a mobile number with its country code.")
		return
	}
	if h.Service == nil || h.Service.geoZoneReader == nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonities are unavailable.")
		return
	}
	zone, err := h.Service.ownedZonity(r.Context(), input.Account, input.Zonity)
	if errors.Is(err, errOwnedZonityNotFound) {
		authError(w, r, http.StatusNotFound, "This Zonity is unavailable for administrator assignment.")
		return
	}
	store, ok := h.Service.store.(interface {
		resolveZonityAdministrator(context.Context, string, string, string) (string, error)
	})
	if err != nil || !ok {
		authError(w, r, http.StatusServiceUnavailable, "Administrator assignment is unavailable.")
		return
	}
	userID, err := store.resolveZonityAdministrator(r.Context(), input.Account, zone.ID, input.Phone)
	switch {
	case errors.Is(err, errSuspendedZonityAdministrator):
		authError(w, r, http.StatusConflict, "This account is suspended.")
	case errors.Is(err, errZonityMembershipNeeded):
		authError(w, r, http.StatusUnprocessableEntity, errZonityMembershipNeeded.Error())
	case err != nil:
		authError(w, r, http.StatusServiceUnavailable, "Administrator assignment is unavailable.")
	default:
		writeAuthJSON(w, http.StatusOK, struct {
			Zonity managedZonity `json:"zonity"`
			UserID string        `json:"application_user_id"`
		}{Zonity: managedZonity{ID: zone.ID, Name: zone.Name}, UserID: userID})
	}
}

func (s *PostgresStore) resolveZonityAdministrator(ctx context.Context, account, zonityID, phone string) (string, error) {
	var userID, state string
	var member bool
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.onboarding_state, EXISTS (
			SELECT 1 FROM identity_zone_memberships m
			WHERE m.user_id=u.id AND m.operator_account_id=a.id AND m.zone_id=$2 AND m.status='active'
		)
		FROM identity_users u
		JOIN identity_operator_accounts a ON a.id=$1 AND a.status='active'
		WHERE u.phone=$3`, account, zonityID, phone).Scan(&userID, &state, &member)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errZonityMembershipNeeded
	}
	if err != nil {
		return "", fmt.Errorf("resolve administrator membership: %w", err)
	}
	if !member {
		return "", errZonityMembershipNeeded
	}
	if state == "suspended" {
		return "", errSuspendedZonityAdministrator
	}
	return userID, nil
}
