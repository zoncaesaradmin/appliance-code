package identity

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

const unitDirectoryBodyLimit = 2 << 20

func (h HTTPHandler) manageUnits(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPatch {
		w.Header().Set("Allow", "GET, PATCH")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	actor := unitDirectoryActor{zone: r.URL.Query().Get("zonity_id"), audience: "operator"}
	if r.URL.Path == "/internal/v1/provider-zonities/unit-directory" {
		if !h.providerZonityServiceAuthorized(w, r) {
			return
		}
		actor.account = r.URL.Query().Get("operator_account_id")
		actor.user = r.URL.Query().Get("actor_id")
	} else {
		principal, ok := h.providerBrowserPrincipal(w, r)
		if !ok {
			return
		}
		if principal.ChannelID != "provider-web" {
			authError(w, r, http.StatusForbidden, "Sign in to the Zonity Admin Team.")
			return
		}
		if r.Method == http.MethodPatch && !unitWriteOrigin(w, r, h.ProviderAllowedOrigin) {
			return
		}
		actor.account, actor.user, actor.audience = principal.OperatorAccountID, principal.ApplicationUserID, "office"
	}
	store, ok := h.unitStore(w, r, &actor)
	if !ok {
		return
	}
	var input *unitDirectory
	if r.Method == http.MethodPatch {
		input = &unitDirectory{}
		if !readUnitJSON(w, r, input, unitDirectoryBodyLimit) {
			return
		}
	}
	directory, err := store.manageUnitDirectory(r.Context(), actor, input)
	if err == nil {
		err = directory.includePublishedNames()
	}
	if err != nil {
		unitDirectoryError(w, r, err)
		return
	}
	writeAuthJSON(w, http.StatusOK, directory)
}

func (h HTTPHandler) memberUnits(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if h.Service == nil {
		unitDirectoryError(w, r, errors.New("identity unavailable"))
		return
	}
	token := h.sessionCookie(r)
	if token == "" {
		unitDirectoryError(w, r, ErrUnauthenticated)
		return
	}
	principal, err := h.Service.Principal(r.Context(), token)
	if err != nil {
		unitDirectoryError(w, r, err)
		return
	}
	if principal.Audience != CustomerAudience || principal.ChannelID != CustomerWebChannelID || principal.AuthMethod != "mobile_otp" {
		authError(w, r, http.StatusForbidden, "Member sign-in required.")
		return
	}
	actor := unitDirectoryActor{account: principal.OperatorAccountID, zone: r.URL.Query().Get("zonity_id"), user: principal.ApplicationUserID}
	store, ok := h.unitStore(w, r, &actor)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		directory, err := store.getMemberUnitDirectory(r.Context(), actor)
		if errors.Is(err, sql.ErrNoRows) {
			latitude, latErr := strconv.ParseFloat(r.URL.Query().Get("latitude"), 64)
			longitude, lonErr := strconv.ParseFloat(r.URL.Query().Get("longitude"), 64)
			if latErr == nil && lonErr == nil && validCoordinates(latitude, longitude) && haversineKM(latitude, longitude, actor.latitude, actor.longitude) <= onboardingRadiusKM {
				directory, err = store.getDiscoverableUnitDirectory(r.Context(), actor)
			}
		}
		if err != nil {
			unitDirectoryError(w, r, err)
			return
		}
		if err := filterMemberUnits(r, &directory); err != nil {
			unitDirectoryError(w, r, err)
			return
		}
		writeAuthJSON(w, http.StatusOK, directory)
		return
	}
	if r.Method == http.MethodPost {
		var input unitPair
		if !unitWriteOrigin(w, r, h.AllowedOrigin) || !readUnitJSON(w, r, &input, 4096) {
			return
		}
		result, err := store.reportMemberUnit(r.Context(), actor, input)
		if err != nil {
			unitDirectoryError(w, r, err)
			return
		}
		writeAuthJSON(w, http.StatusOK, result)
		return
	}
}

func (h HTTPHandler) unitStore(w http.ResponseWriter, r *http.Request, actor *unitDirectoryActor) (unitDirectoryStore, bool) {
	if !zonityIDPattern.MatchString(actor.zone) || !operatorAccountIDPattern.MatchString(actor.account) ||
		actor.user == "" || len(actor.user) > 128 {
		authError(w, r, http.StatusBadRequest, "Choose a valid Zonity.")
		return nil, false
	}
	if h.Service == nil || h.Service.geoZoneReader == nil {
		unitDirectoryError(w, r, errors.New("Zonity catalog unavailable"))
		return nil, false
	}
	store, ok := h.Service.store.(unitDirectoryStore)
	if !ok {
		unitDirectoryError(w, r, errors.New("unit directory unavailable"))
		return nil, false
	}
	var zone Zone
	var err error
	if actor.audience == "" {
		zone, err = h.Service.geoZoneReader.GetZone(r.Context(), actor.account, actor.zone)
	} else {
		zone, err = h.Service.ownedZonity(r.Context(), actor.account, actor.zone)
	}
	if errors.Is(err, ErrGeoZoneNotFound) || (err == nil && (zone.ID != actor.zone || !operatorAccountIDPattern.MatchString(zone.OperatorAccountID))) {
		err = errOwnedZonityNotFound
	}
	if err != nil {
		unitDirectoryError(w, r, err)
		return nil, false
	}
	actor.owner = zone.OperatorAccountID
	actor.zoneType = zone.ZoneType
	actor.latitude, actor.longitude = zone.Latitude, zone.Longitude
	return store, true
}

func unitWriteOrigin(w http.ResponseWriter, r *http.Request, origin string) bool {
	if origin != "" && r.Header.Get("Origin") == origin {
		return true
	}
	authError(w, r, http.StatusForbidden, "Request origin is not allowed.")
	return false
}

func readUnitJSON(w http.ResponseWriter, r *http.Request, out any, limit int64) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		authError(w, r, http.StatusUnsupportedMediaType, "Send JSON content.")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err == nil && decoder.Decode(&struct{}{}) == io.EOF {
		return true
	}
	authError(w, r, http.StatusBadRequest, "Invalid unit directory request.")
	return false
}

func unitDirectoryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrUnauthenticated):
		authError(w, r, http.StatusUnauthorized, "Sign in first.")
	case errors.Is(err, ErrWorkIneligible), errors.Is(err, errZonityMembershipNeeded), errors.Is(err, errResidentMembershipNeeded), errors.Is(err, sql.ErrNoRows):
		authError(w, r, http.StatusForbidden, "You cannot access units in this Zonity.")
	case errors.Is(err, errOwnedZonityNotFound):
		authError(w, r, http.StatusNotFound, "This Zonity is unavailable.")
	case errors.Is(err, ErrUnitApprovalPending):
		authError(w, r, http.StatusConflict, "Your unit association is awaiting approval.")
	case errors.Is(err, errUnitDirectoryChanged):
		authError(w, r, http.StatusConflict, "The unit directory changed. Reload it and review your edits.")
	case errors.Is(err, errUnitUnavailable):
		authError(w, r, http.StatusConflict, "This unit is unavailable. Reload the unit list and pick again.")
	case errors.Is(err, errInvalidUnitDirectory):
		authError(w, r, http.StatusBadRequest, "Check the unit prefixes, suffixes, ranges and directory size. Unit names must be unique and follow the numbering template.")
	default:
		authError(w, r, http.StatusServiceUnavailable, "The unit directory is unavailable.")
	}
}

func filterMemberUnits(r *http.Request, view *memberUnitDirectory) error {
	q := r.URL.Query()
	term := strings.TrimSpace(q.Get("q"))
	prefix := q.Get("prefix")
	if len(term) > 128 || len(prefix) > 64 {
		return errInvalidUnitDirectory
	}
	if term != "" || prefix != "" {
		filtered := make([]memberUnit, 0)
		for _, u := range view.Units {
			if (prefix == "" || strings.EqualFold(prefix, u.Prefix)) && strings.Contains(strings.ToUpper(u.Name), strings.ToUpper(term)) {
				filtered = append(filtered, u)
			}
		}
		view.Units = filtered
	}
	if !q.Has("limit") && !q.Has("offset") {
		return nil
	}
	limit, err := strconv.Atoi(q.Get("limit"))
	if err != nil || limit < 1 || limit > 200 {
		return errInvalidUnitDirectory
	}
	offset := 0
	if q.Has("offset") {
		offset, err = strconv.Atoi(q.Get("offset"))
		if err != nil || offset < 0 {
			return errInvalidUnitDirectory
		}
	}
	total := len(view.Units)
	view.Total = &total
	if offset > total {
		offset = total
	}
	end := offset + min(limit, total-offset)
	if end < total {
		view.NextOffset = &end
	}
	view.Units = view.Units[offset:end]
	return nil
}
