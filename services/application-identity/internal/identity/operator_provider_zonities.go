package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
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
		resolveZonityAdministrator(context.Context, string, string, time.Time) (string, error)
	})
	if err != nil || !ok {
		authError(w, r, http.StatusServiceUnavailable, "Administrator assignment is unavailable.")
		return
	}
	userID, err := store.resolveZonityAdministrator(r.Context(), input.Account, input.Phone, h.Service.now())
	switch {
	case errors.Is(err, errSuspendedZonityAdministrator):
		authError(w, r, http.StatusConflict, "This account is suspended.")
	case err != nil:
		authError(w, r, http.StatusServiceUnavailable, "Administrator assignment is unavailable.")
	default:
		writeAuthJSON(w, http.StatusOK, struct {
			Zonity managedZonity `json:"zonity"`
			UserID string        `json:"application_user_id"`
		}{Zonity: managedZonity{ID: zone.ID, Name: zone.Name}, UserID: userID})
	}
}

// This reserves the same identity used by mobile OTP. It does not create an
// authenticated session or membership.
func (s *PostgresStore) resolveZonityAdministrator(ctx context.Context, account, phone string, now time.Time) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin administrator identity lookup: %w", err)
	}
	defer tx.Rollback()
	var activeAccount string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM identity_operator_accounts WHERE id=$1 AND status='active' FOR SHARE`, account).Scan(&activeAccount); err != nil {
		return "", fmt.Errorf("verify administrator account scope: %w", err)
	}
	userID, err := findOrCreateUser(ctx, tx, phone, now)
	if err != nil {
		return "", err
	}
	var state string
	if err := tx.QueryRowContext(ctx, `SELECT onboarding_state FROM identity_users WHERE id=$1`, userID).Scan(&state); err != nil {
		return "", fmt.Errorf("check administrator identity: %w", err)
	}
	if state == "suspended" {
		return "", errSuspendedZonityAdministrator
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit administrator identity lookup: %w", err)
	}
	return userID, nil
}
