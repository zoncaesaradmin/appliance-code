package identity

import (
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"slices"
)

const (
	workSessionPath = "/api/provider/v1/auth/session"
	officePath      = "/api/provider/v1/office"
)

func (h HTTPHandler) workEndpoint(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == workSessionPath && r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	principal, ok := h.providerBrowserPrincipal(w, r)
	if !ok {
		return
	}
	if principal.ChannelID != "provider-web" || !operatorAccountIDPattern.MatchString(principal.OperatorAccountID) {
		authError(w, r, http.StatusForbidden, "Work access requires a Provider sign-in.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Work access is unavailable.")
		return
	}
	store, ok := h.Service.store.(officeStore)
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Work access is unavailable.")
		return
	}
	workType, err := store.WorkType(r.Context(), principal.ApplicationUserID)
	if err != nil {
		workError(w, r, err)
		return
	}
	if r.URL.Path == workSessionPath {
		writeAuthJSON(w, http.StatusOK, map[string]any{"authenticated": true, "work_type": workType})
		return
	}
	if workType == WorkProvider {
		workError(w, r, ErrWorkTypeConflict)
		return
	}
	if h.Service.geoZoneReader == nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonity Admin Team is unavailable.")
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == officePath {
		h.listOffice(w, r, principal, store, workType)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if h.ProviderAllowedOrigin == "" || r.Header.Get("Origin") != h.ProviderAllowedOrigin {
		authError(w, r, http.StatusForbidden, "Request origin is not allowed.")
		return
	}
	var input struct {
		Zonity string `json:"zonity_id"`
		Phone  string `json:"phone,omitempty"`
		Role   string `json:"role,omitempty"`
	}
	if !readWorkJSON(w, r, &input) {
		return
	}
	if !zonityIDPattern.MatchString(input.Zonity) {
		authError(w, r, http.StatusBadRequest, "Choose a valid Zonity.")
		return
	}
	switch r.URL.Path {
	case officePath + "/setup":
		if input.Phone != "" || input.Role != "" {
			authError(w, r, http.StatusBadRequest, "Only the Zonity is required for setup.")
			return
		}
		input.Role = "admin"
	case officePath + "/members":
		if workType != WorkOffice || !phonePattern.MatchString(input.Phone) || (input.Role != "admin" && input.Role != "staff") {
			authError(w, r, http.StatusBadRequest, "Enter a verified number and select Admin or Staff.")
			return
		}
	default:
		authError(w, r, http.StatusNotFound, "Admin Team route not found.")
		return
	}
	account := principal.OperatorAccountID
	if _, err := h.Service.ownedZonity(r.Context(), account, input.Zonity); err != nil {
		workError(w, r, err)
		return
	}
	status, err := store.AppointOfficeMember(r.Context(), account, input.Zonity, principal.ApplicationUserID, input.Phone, input.Role)
	if err != nil {
		workError(w, r, err)
		return
	}
	writeAuthJSON(w, http.StatusOK, map[string]string{"status": status})
}

func (h HTTPHandler) listOffice(w http.ResponseWriter, r *http.Request, principal Principal, store officeStore, workType string) {
	result := struct {
		WorkType      string             `json:"work_type"`
		Zonities      []officeAssignment `json:"zonities"`
		Eligible      []managedZonity    `json:"eligible_zonities"`
		Apps          []string           `json:"apps"`
		HasMembership bool               `json:"has_active_membership"`
		Requests      []officeRequest    `json:"requests"`
	}{WorkType: workType, Zonities: []officeAssignment{}, Eligible: []managedZonity{}, Apps: []string{}}
	result.Apps = h.officeApps()
	account, user := principal.OperatorAccountID, principal.ApplicationUserID
	memberships, err := h.Service.store.ListActiveMemberships(r.Context(), user, account)
	if err != nil {
		workError(w, r, err)
		return
	}
	result.HasMembership = len(memberships) != 0
	result.Requests, err = store.ListOfficeRequests(r.Context(), account, user)
	if err != nil {
		workError(w, r, err)
		return
	}
	for i := range result.Requests {
		zone, err := h.Service.ownedZonity(r.Context(), account, result.Requests[i].ZonityID)
		if err == nil {
			result.Requests[i].ZonityName = zone.Name
		} else if !errors.Is(err, errOwnedZonityNotFound) {
			workError(w, r, err)
			return
		}
	}
	assignments, err := store.ListOfficeAssignments(r.Context(), account, user)
	if err != nil {
		workError(w, r, err)
		return
	}
	for _, item := range assignments {
		zone, err := h.Service.ownedZonity(r.Context(), account, item.ZonityID)
		if errors.Is(err, errOwnedZonityNotFound) {
			continue
		}
		if err != nil {
			workError(w, r, err)
			return
		}
		item.Name = zone.Name
		result.Zonities = append(result.Zonities, item)
	}
	for _, membership := range memberships {
		if membership.MembershipType != MembershipTypeResident || !zonityIDPattern.MatchString(membership.ZoneID) {
			continue
		}
		exists, err := store.OfficeExists(r.Context(), account, membership.ZoneID)
		if err != nil {
			workError(w, r, err)
			return
		}
		if exists {
			continue
		}
		zone, err := h.Service.ownedZonity(r.Context(), account, membership.ZoneID)
		if errors.Is(err, errOwnedZonityNotFound) {
			continue
		}
		if err != nil {
			workError(w, r, err)
			return
		}
		result.Eligible = append(result.Eligible, managedZonity{ID: zone.ID, Name: zone.Name})
	}
	writeAuthJSON(w, http.StatusOK, result)
}

func (h HTTPHandler) enrollServiceProvider(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if !h.providerZonityServiceAuthorized(w, r) {
		return
	}
	var input struct {
		User string `json:"application_user_id"`
	}
	if !readWorkJSON(w, r, &input) {
		return
	}
	if !providerClaimUserIDPattern.MatchString(input.User) {
		authError(w, r, http.StatusBadRequest, "Invalid application user.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Work access is unavailable.")
		return
	}
	store, ok := h.Service.store.(workEnrollmentStore)
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Work access is unavailable.")
		return
	}
	if err := store.EnrollProvider(r.Context(), input.User); err != nil {
		workError(w, r, err)
		return
	}
	writeAuthJSON(w, http.StatusOK, map[string]string{"work_type": WorkProvider})
}

func workError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrWorkTypeConflict):
		authError(w, r, http.StatusConflict, "This number is registered for a different work type. Sign in with a different number.")
	case errors.Is(err, errOfficeDecisionChanged):
		authError(w, r, http.StatusConflict, "This appointment decision changed. Refresh the requests.")
	case errors.Is(err, ErrOfficeExists):
		authError(w, r, http.StatusConflict, "This Zonity already has an Admin Team. Ask an Admin to invite you.")
	case errors.Is(err, ErrWorkIneligible), errors.Is(err, sql.ErrNoRows):
		authError(w, r, http.StatusForbidden, "This account is unavailable for this Admin Team action.")
	case errors.Is(err, errZonityMembershipNeeded):
		authError(w, r, http.StatusUnprocessableEntity, "Admins must be active members of this Zonity.")
	case errors.Is(err, errResidentMembershipNeeded):
		authError(w, r, http.StatusUnprocessableEntity, errResidentMembershipNeeded.Error())
	case errors.Is(err, errOwnedZonityNotFound):
		authError(w, r, http.StatusNotFound, "This Zonity is unavailable.")
	default:
		authError(w, r, http.StatusServiceUnavailable, "Work access is unavailable.")
	}
}

func readWorkJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		authError(w, r, http.StatusUnsupportedMediaType, "Send JSON content.")
		return false
	}
	return readAuthJSON(w, r, out)
}

func (h HTTPHandler) officeApps() []string {
	apps := []string{}
	for id, binding := range h.ProviderApps {
		if binding.Installed && binding.Office {
			apps = append(apps, id)
		}
	}
	slices.Sort(apps)
	return apps
}
