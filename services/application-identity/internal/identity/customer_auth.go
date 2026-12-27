package identity

import (
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// customerForwardAuth is called only by Traefik, which reconstructs the original
// method/URI without forwarding a request body. Authentication uses only the
// customer cookie; Authorization and provider cookies never select a principal.
func (h HTTPHandler) customerForwardAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable.")
		return
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		authError(w, r, http.StatusUnauthorized, "Sign in first.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	principal, err := h.Service.Principal(ctx, cookie.Value)
	if errors.Is(err, ErrUnauthenticated) {
		authError(w, r, http.StatusUnauthorized, "Sign in first.")
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable.")
		return
	}
	if principal.ApplicationUserID == "" || !operatorAccountIDPattern.MatchString(principal.OperatorAccountID) || principal.Audience != CustomerAudience || principal.ChannelID != CustomerWebChannelID || principal.AuthMethod != "mobile_otp" {
		authError(w, r, http.StatusForbidden, "Customer access is required.")
		return
	}
	method := r.Header.Get("X-Forwarded-Method")
	uri, err := url.ParseRequestURI(r.Header.Get("X-Forwarded-Uri"))
	if err != nil || uri.IsAbs() || uri.Host != "" {
		authError(w, r, http.StatusBadRequest, "Invalid request target.")
		return
	}
	if method != http.MethodGet && method != http.MethodHead {
		if h.AllowedOrigin == "" || r.Header.Get("Origin") != h.AllowedOrigin {
			authError(w, r, http.StatusForbidden, "Request origin is not allowed.")
			return
		}
	}
	application, err := applicationTarget(uri, CustomerAudience)
	if err != nil {
		authError(w, r, http.StatusBadRequest, "Invalid request target.")
		return
	}
	orderID, orderPath := strings.CutPrefix(uri.Path, "/api/offering/v1/orders/")
	switch {
	case application && applicationMethod(method):
		// Session-only application gate. The mounted module owns record,
		// participation and domain authorization; no order scope is granted.
	case (uri.Path == "/api/offering/v1/offerings" || uri.Path == "/api/offering/v1/menus" || uri.Path == "/api/offering/v1/advertisements") && method == http.MethodGet:
	case strings.HasPrefix(uri.Path, "/api/offering/v1/advertisements/") && strings.HasSuffix(uri.Path, "/image") && method == http.MethodGet &&
		strings.TrimSuffix(strings.TrimPrefix(uri.Path, "/api/offering/v1/advertisements/"), "/image") != "" &&
		!strings.Contains(strings.TrimSuffix(strings.TrimPrefix(uri.Path, "/api/offering/v1/advertisements/"), "/image"), "/"):
	case uri.Path == "/api/offering/v1/cart" && (method == http.MethodGet || method == http.MethodPut):
	case uri.Path == "/api/offering/v1/purchases" && (method == http.MethodGet || method == http.MethodPost || method == http.MethodPatch):
	case uri.Path == "/api/offering/v1/water-khata/payment-context" && method == http.MethodPost:
	case strings.HasPrefix(uri.Path, "/api/offering/v1/payments/") && (method == http.MethodGet || method == http.MethodPost):
	case uri.Path == "/api/offering/v1/water-khata" && method == http.MethodGet:
		// Historical statements remain available without current Zonity membership.
	case uri.Path == "/api/offering/v1/orders" && method == http.MethodPost:
	case orderPath && orderID != "" && !strings.Contains(orderID, "/") && (method == http.MethodGet || method == http.MethodPatch):
		// The offering service checks ownership and eligibility for cancellation.
	case uri.Path == "/api/offering/v1/release" && (method == http.MethodGet || method == http.MethodHead):
	default:
		authError(w, r, http.StatusForbidden, "Customer route is not available.")
		return
	}
	if application {
		app, _, _ := strings.Cut(strings.TrimPrefix(uri.Path, "/api/customer/v1/applications/"), "/")
		binding := h.ProviderApps[app]
		if binding.Installed && slices.Contains(binding.Audiences, "customer") {
			grant := zonappgrant.Provider{App: app, Account: principal.OperatorAccountID, User: principal.ApplicationUserID, Method: method}
			if token := grant.SignCustomer(h.InternalKey, time.Now()); token != "" {
				w.Header().Set(zonappgrant.Header, token)
			}
		}
	}
	w.Header().Set("X-Appliance-Operator-User-ID", principal.ApplicationUserID)
	w.Header().Set("X-Appliance-Operator-Account-ID", principal.OperatorAccountID)
	w.Header().Set("X-Appliance-Username", principal.ApplicationUserID)
	w.Header().Set("X-Appliance-Auth-Domain", "application")
	w.Header().Set("X-Appliance-Auth-Method", principal.AuthMethod)
	w.Header().Set("X-Appliance-Auth-Audience", CustomerAudience)
	w.Header().Set("X-Appliance-Channel-Id", CustomerWebChannelID)
	w.Header().Set("X-Appliance-Scopes", "")
	w.Header().Set("X-Appliance-Roles", "")
	w.WriteHeader(http.StatusOK)
}

var (
	ErrCustomerAccessDenied      = errors.New("customer zone access denied")
	ErrCustomerAccessUnavailable = errors.New("customer zone verification unavailable")
)

// CheckCustomerAccess is the identity-owned admission policy for new discovery
// and order requests. Historical order reads deliberately do not call it.
func (s *Service) CheckCustomerAccess(ctx context.Context, userID, accountID, zoneID string) error {
	if userID == "" || len(userID) > 256 || !operatorAccountIDPattern.MatchString(accountID) || zoneID == "" || len(zoneID) > 256 || strings.Contains(zoneID, "/") {
		return ErrInvalidZone
	}
	if s.store == nil || s.geoZoneReader == nil {
		return ErrCustomerAccessUnavailable
	}
	memberships, err := s.store.ListActiveMemberships(ctx, userID, accountID)
	if err != nil {
		return ErrCustomerAccessUnavailable
	}
	member := false
	for _, m := range memberships {
		if m.ZoneID == zoneID && m.OperatorAccountID == accountID {
			member = true
			break
		}
	}
	if !member {
		return ErrCustomerAccessDenied
	}
	zone, err := s.geoZoneReader.GetZone(ctx, accountID, zoneID)
	if errors.Is(err, ErrGeoZoneNotFound) || (err == nil && (zone.ID != zoneID || zone.OperatorAccountID != accountID)) {
		return ErrCustomerAccessDenied
	}
	if err != nil {
		return ErrCustomerAccessUnavailable
	}
	return nil
}

// customerAccess accepts only a private service credential and explicit trusted
// actor/scope. Cookies and browser identity headers have no authority here.
func (h HTTPHandler) customerAccess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if len(h.InternalKey) < 32 || !validInternalKey(r.Header.Get("X-Application-Identity-Key"), h.InternalKey) {
		authError(w, r, http.StatusForbidden, "Internal identity authentication required.")
		return
	}
	var input struct {
		UserID            string `json:"user_id"`
		OperatorAccountID string `json:"operator_account_id"`
		GeoZoneID         string `json:"geo_zone_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		authError(w, r, http.StatusBadRequest, "Invalid customer access request.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Membership verification is unavailable.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	err := h.Service.CheckCustomerAccess(ctx, strings.TrimSpace(input.UserID), strings.TrimSpace(input.OperatorAccountID), strings.TrimSpace(input.GeoZoneID))
	switch {
	case errors.Is(err, ErrInvalidZone):
		authError(w, r, http.StatusBadRequest, "Invalid customer access request.")
	case errors.Is(err, ErrCustomerAccessDenied):
		authError(w, r, http.StatusForbidden, "Active membership in this geo zone is required.")
	case err != nil:
		authError(w, r, http.StatusServiceUnavailable, "Membership verification is unavailable.")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
