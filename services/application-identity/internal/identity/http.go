package identity

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
)

const (
	SessionCookieName         = "__Host-app_session"
	ProviderSessionCookieName = "__Host-provider_session"
)

// RequestLimiter must enforce an independent limit for each action and key.
type RequestLimiter interface {
	Allow(context.Context, string, string) (bool, error)
}

// ClientKey obtains a rate-limit key from a trusted transport boundary. It
// must not trust browser-supplied forwarding headers without a trusted proxy.
type ClientKey func(*http.Request) (string, error)

type HTTPHandler struct {
	Service               *Service
	Limiter               RequestLimiter
	ClientKey             ClientKey
	AllowedOrigin         string
	ProviderAllowedOrigin string
	InternalKey           []byte
	ProviderInternalKey   string
	ProviderApps          zonappgrant.Bindings
	// AuthServiceURL is the configured authentication boundary. Authentication
	// routes are forwarded without reimplementing OTP or session behavior in
	// this service. It may be an in-cluster URL or a deployment-time external
	// URL.
	AuthServiceURL string
	AuthClient     *http.Client
}

func (h HTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/internal/v1/application-principal/resolve" {
		h.resolveChannelPrincipal(w, r)
		return
	}
	switch r.URL.Path {
	case "/api/app/v1/onboarding/workflows":
		h.approvalWorkflows(w, r, false)
		return
	case "/api/provider/v1/office/workflows":
		h.approvalWorkflows(w, r, true)
		return
	case "/api/app/v1/onboarding/units":
		h.memberUnits(w, r)
		return
	case "/internal/v1/provider-zonities/operator-app-grant":
		h.operatorOfficeAppGrant(w, r)
		return
	case "/internal/v1/provider-zonities/zone-creation-requests":
		h.operatorZoneCreation(w, r)
		return
	case "/internal/v1/provider-zonities/operator-office":
		h.operatorOffice(w, r)
		return
	case "/api/provider/v1/office/unit-directory", "/internal/v1/provider-zonities/unit-directory":
		h.manageUnits(w, r)
		return
	case "/internal/v1/zonapps/office-context":
		h.officeAppContext(w, r)
		return
	case "/internal/v1/work/enroll-service-provider":
		h.enrollServiceProvider(w, r)
		return
	case "/api/provider/v1/auth/session", "/api/provider/v1/office", "/api/provider/v1/office/setup", "/api/provider/v1/office/members":
		h.workEndpoint(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/provider-auth/check" {
		h.providerForwardAuth(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/customer-access/check" {
		h.customerAccess(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/provider-zonities/memberships" {
		h.listMemberProviderZonities(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/provider-zonities/operator" {
		h.operatorProviderZonities(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/provider-zonities" {
		h.getProviderZonity(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/member-roster" {
		h.memberRoster(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/customer-auth/check" {
		h.customerForwardAuth(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/channel/registrations" {
		h.channelRegistration(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/channel/interactions" {
		h.channelInteraction(w, r)
		return
	}
	if r.URL.Path == "/internal/v1/channel/outreach/onboarding" {
		h.channelOutreach(w, r)
		return
	}
	if r.URL.Path == "/api/app/v1/onboarding/nearby" {
		h.nearbyZones(w, r)
		return
	}
	if r.URL.Path == "/api/app/v1/onboarding/memberships" {
		h.activeMemberships(w, r)
		return
	}
	if r.URL.Path == "/api/app/v1/onboarding/join" {
		h.joinZone(w, r)
		return
	}
	if r.URL.Path == "/api/app/v1/onboarding/zone-requests" {
		h.requestZoneCreation(w, r)
		return
	}
	if !isAuthProxyPath(r.URL.Path) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "Identity route not found.")
		return
	}
	if h.AuthServiceURL == "" {
		authError(w, r, http.StatusServiceUnavailable, "Authentication service is unavailable.")
		return
	}
	h.proxyAuth(w, r)
}

func (h HTTPHandler) channelRegistration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if len(h.InternalKey) < 32 || !validInternalKey(r.Header.Get("X-Application-Identity-Key"), h.InternalKey) {
		authError(w, r, http.StatusUnauthorized, "Internal identity authentication required.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Channel registration is unavailable.")
		return
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		authError(w, r, http.StatusUnsupportedMediaType, "Send JSON content.")
		return
	}
	var input ChannelRegistrationRequest
	if !readAuthJSON(w, r, &input) {
		return
	}
	normalized, err := normalizeChannelRegistration(input)
	if errors.Is(err, ErrInvalidChannelRegistration) {
		authError(w, r, http.StatusBadRequest, "The channel registration is invalid.")
		return
	}
	if err := h.Service.EnsureChannelRegistration(r.Context(), normalized); errors.Is(err, ErrChannelRegistrationConflict) {
		authError(w, r, http.StatusConflict, "The channel is already registered to another operator account or audience.")
		return
	} else if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Channel registration is unavailable.")
		return
	}
	writeAuthJSON(w, http.StatusOK, struct {
		OperatorAccountID string `json:"operator_account_id"`
		ChannelID         string `json:"channel_id"`
		Audience          string `json:"audience"`
		AutoRegister      bool   `json:"auto_register"`
		Enabled           bool   `json:"enabled"`
	}{normalized.OperatorAccountID, normalized.ChannelID, normalized.Audience, normalized.AutoRegister, normalized.Enabled})
}

func isAuthProxyPath(path string) bool {
	switch path {
	case "/api/app/v1/auth/capabilities", "/api/app/v1/auth/otp/challenges", "/api/app/v1/auth/otp/verify", "/api/app/v1/auth/logout", "/api/app/v1/auth/session", "/api/provider/v1/auth/capabilities", "/api/provider/v1/auth/otp/challenges", "/api/provider/v1/auth/otp/verify", "/api/provider/v1/auth/logout", "/api/provider/v1/auth/session":
		return true
	default:
		return false
	}
}

// providerForwardAuth is the only public-provider authentication bridge. It
// accepts the provider-only session cookie, resolves it through Auth Service,
// and emits the trusted identity headers consumed by provider and offering
// services. Operator bearer sessions are deliberately not accepted here.
func (h HTTPHandler) providerForwardAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	principal, ok := h.providerBrowserPrincipal(w, r)
	if !ok {
		return
	}
	var workType string
	if h.Service != nil {
		if store, ok := h.Service.store.(workEnrollmentStore); ok {
			var err error
			workType, err = store.WorkType(r.Context(), principal.ApplicationUserID)
			if err != nil {
				workError(w, r, err)
				return
			}

		}
	}
	application := false
	if raw := r.Header.Get("X-Forwarded-Uri"); raw != "" {
		uri, err := url.ParseRequestURI(raw)
		if err != nil || uri.IsAbs() || uri.Host != "" {
			authError(w, r, http.StatusBadRequest, "Invalid request target.")
			return
		}
		if !strings.HasPrefix(uri.Path, "/api/provider/v1/") {
			authError(w, r, http.StatusForbidden, "Provider route is not available.")
			return
		}
		application, err = applicationTarget(uri, "provider")
		if err != nil {
			authError(w, r, http.StatusBadRequest, "Invalid request target.")
			return
		}
		method := r.Header.Get("X-Forwarded-Method")
		providerCreation := uri.Path == "/api/provider/v1/provider/providers" && method == http.MethodPost
		waterKhata := uri.Path == "/api/provider/v1/offering/water-khata"
		if waterKhata && method != http.MethodGet && method != http.MethodPost && method != http.MethodPatch {
			authError(w, r, http.StatusForbidden, "Provider route is not available.")
			return
		}
		if application || providerCreation || waterKhata || uri.Path == "/api/provider/v1/offering/menu-items" || uri.Path == "/api/provider/v1/offering/work" {
			if !applicationMethod(method) {
				authError(w, r, http.StatusForbidden, "Provider route is not available.")
				return
			}
			if !operatorAccountIDPattern.MatchString(principal.OperatorAccountID) || principal.ChannelID != "provider-web" {
				authError(w, r, http.StatusForbidden, "Provider access is not available for this session.")
				return
			}
			if method != http.MethodGet && method != http.MethodHead && (h.ProviderAllowedOrigin == "" || r.Header.Get("Origin") != h.ProviderAllowedOrigin) {
				authError(w, r, http.StatusForbidden, "Request origin is not allowed.")
				return
			}
		}
		if application {
			app, _, _ := strings.Cut(strings.TrimPrefix(uri.Path, "/api/provider/v1/applications/"), "/")
			providers := uri.Query()["provider_id"]
			binding := h.ProviderApps[app]
			if workType == WorkOffice {
				zones := uri.Query()["zonity_id"]
				if !binding.Installed || !binding.Office || len(providers) != 0 || len(zones) != 1 || !zonityIDPattern.MatchString(zones[0]) {
					authError(w, r, http.StatusForbidden, "Choose a Zonity where you have Admin Team access.")
					return
				}
				grant := zonappgrant.Provider{App: app, Account: principal.OperatorAccountID,
					User: principal.ApplicationUserID, Provider: zones[0], Method: method}
				token := grant.SignOffice(h.InternalKey, time.Now())
				if token == "" {
					authError(w, r, http.StatusForbidden, "Zonity Admin Team app access is unavailable.")
					return
				}
				w.Header().Set(zonappgrant.Header, token)
			} else if binding.Installed && len(providers) == 1 {
				grant := zonappgrant.Provider{
					App: app, Account: principal.OperatorAccountID, User: principal.ApplicationUserID,
					Provider: providers[0], Method: method,
				}
				if token := grant.Sign(h.InternalKey, time.Now()); token != "" {
					w.Header().Set(zonappgrant.Header, token)
				}
			}
		}

	}
	if workType == WorkOffice && !application {
		authError(w, r, http.StatusForbidden, "This number is registered for Zonity Admin Team.")
		return
	}
	w.Header().Set("X-Appliance-Operator-User-ID", principal.ApplicationUserID)
	w.Header().Set("X-Appliance-Operator-Account-ID", principal.OperatorAccountID)
	w.Header().Set("X-Appliance-Username", principal.ApplicationUserID)
	w.Header().Set("X-Appliance-Auth-Domain", "application")
	w.Header().Set("X-Appliance-Auth-Method", principal.AuthMethod)
	w.Header().Set("X-Appliance-Auth-Audience", principal.Audience)
	if application {
		w.Header().Set("X-Appliance-Scopes", "")
		w.Header().Set("X-Appliance-Roles", "")
		w.Header().Set("X-Appliance-Channel-Id", principal.ChannelID)
	} else {
		w.Header().Set("X-Appliance-Scopes", strings.Join(principal.Permissions, ","))
		w.Header().Set("X-Appliance-Roles", strings.Join(principal.Roles, ","))
	}
	w.WriteHeader(http.StatusOK)
}

// providerBrowserPrincipal uses the existing Provider OTP cookie as proof of
// identity. Each work endpoint separately authorizes its registered type.
func (h HTTPHandler) providerBrowserPrincipal(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	if h.AuthServiceURL == "" {
		authError(w, r, http.StatusServiceUnavailable, "Authentication service is unavailable.")
		return Principal{}, false
	}
	cookie, err := r.Cookie(ProviderSessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		authError(w, r, http.StatusUnauthorized, "Sign in first.")
		return Principal{}, false
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, strings.TrimRight(h.AuthServiceURL, "/")+"/internal/v1/auth/principal", nil)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable.")
		return Principal{}, false
	}
	request.Header.Set("Cookie", (&http.Cookie{Name: ProviderSessionCookieName, Value: cookie.Value}).String())
	client := h.AuthClient
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable.")
		return Principal{}, false
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		authError(w, r, http.StatusUnauthorized, "Sign in first.")
		return Principal{}, false
	}
	if response.StatusCode/100 != 2 {
		authError(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable.")
		return Principal{}, false
	}
	var principal Principal
	if err := json.NewDecoder(response.Body).Decode(&principal); err != nil || principal.ApplicationUserID == "" || principal.Audience != "provider" || principal.AuthMethod != "mobile_otp" {
		authError(w, r, http.StatusForbidden, "Provider access is not available for this session.")
		return Principal{}, false
	}
	return principal, true
}

func (h HTTPHandler) proxyAuth(w http.ResponseWriter, r *http.Request) {
	base := strings.TrimRight(h.AuthServiceURL, "/")
	requestURL := base + r.URL.Path
	if r.URL.RawQuery != "" {
		requestURL += "?" + r.URL.RawQuery
	}
	request, err := http.NewRequestWithContext(r.Context(), r.Method, requestURL, r.Body)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable.")
		return
	}
	request.Header = r.Header.Clone()
	request.Host = ""
	client := h.AuthClient
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable.")
		return
	}
	defer response.Body.Close()
	for key, values := range response.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, response.Body)
}

// resolveChannelPrincipal is deliberately outside the public /api/app
// surface. It requires a target-generated key and accepts only the generic
// channel contract; provider-specific validation remains in the adapter.
func (h HTTPHandler) resolveChannelPrincipal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if len(h.InternalKey) < 32 || !validInternalKey(r.Header.Get("X-Application-Identity-Key"), h.InternalKey) {
		authError(w, r, http.StatusUnauthorized, "Internal identity authentication required.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Identity resolution is unavailable.")
		return
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		authError(w, r, http.StatusUnsupportedMediaType, "Send JSON content.")
		return
	}
	var input ChannelSessionRequest
	if !readAuthJSON(w, r, &input) {
		return
	}
	token, principal, discoveryURL, err := h.Service.ResolveChannelDiscovery(r.Context(), input)
	if errors.Is(err, ErrUnknownChannel) || errors.Is(err, ErrSubjectNotLinked) {
		authError(w, r, http.StatusForbidden, "The channel subject is not eligible.")
		return
	}
	if errors.Is(err, ErrSubjectBlocked) {
		authError(w, r, http.StatusForbidden, "The channel subject is blocked.")
		return
	}
	if errors.Is(err, ErrInvalidPhone) {
		authError(w, r, http.StatusBadRequest, "The identity phone is invalid.")
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Identity resolution is unavailable.")
		return
	}
	writeAuthJSON(w, http.StatusCreated, struct {
		SessionToken string    `json:"session_token"`
		Principal    Principal `json:"principal"`
		DiscoveryURL string    `json:"discovery_url,omitempty"`
	}{SessionToken: token, Principal: principal, DiscoveryURL: discoveryURL})
}

func (h HTTPHandler) channelInteraction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if len(h.InternalKey) < 32 || !validInternalKey(r.Header.Get("X-Application-Identity-Key"), h.InternalKey) {
		authError(w, r, http.StatusUnauthorized, "Internal identity authentication required.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Channel interaction is unavailable.")
		return
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		authError(w, r, http.StatusUnsupportedMediaType, "Send JSON content.")
		return
	}
	var input ChannelInteractionRequest
	if !readAuthJSON(w, r, &input) {
		return
	}
	result, err := h.Service.HandleChannelInteraction(r.Context(), input)
	if errors.Is(err, ErrUnknownChannel) || errors.Is(err, ErrSubjectNotLinked) || errors.Is(err, ErrSubjectBlocked) {
		authError(w, r, http.StatusForbidden, "The channel subject is not eligible.")
		return
	}
	if errors.Is(err, ErrInvalidPhone) {
		authError(w, r, http.StatusBadRequest, "The identity phone is invalid.")
		return
	}
	if errors.Is(err, ErrInvalidLocation) {
		authError(w, r, http.StatusBadRequest, "Send a valid location.")
		return
	}
	if errors.Is(err, ErrInvalidChannelInteraction) {
		authError(w, r, http.StatusBadRequest, "Send a supported channel interaction.")
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Channel interaction is unavailable.")
		return
	}
	writeAuthJSON(w, http.StatusOK, result)
}

func (h HTTPHandler) channelOutreach(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if len(h.InternalKey) < 32 || !validInternalKey(r.Header.Get("X-Application-Identity-Key"), h.InternalKey) {
		authError(w, r, http.StatusUnauthorized, "Internal identity authentication required.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Channel outreach is unavailable.")
		return
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		authError(w, r, http.StatusUnsupportedMediaType, "Send JSON content.")
		return
	}
	var input ChannelOutreachRequest
	if !readAuthJSON(w, r, &input) {
		return
	}
	result, err := h.Service.PrepareChannelOnboarding(r.Context(), input)
	if errors.Is(err, ErrChannelOutreachOptInRequired) || errors.Is(err, ErrInvalidPhone) {
		authError(w, r, http.StatusBadRequest, "A valid outreach opt-in and phone number are required.")
		return
	}
	if errors.Is(err, ErrUnknownChannel) || errors.Is(err, ErrSubjectBlocked) {
		authError(w, r, http.StatusForbidden, "The channel subject is not eligible.")
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Channel outreach is unavailable.")
		return
	}
	writeAuthJSON(w, http.StatusOK, result)
}

func (h HTTPHandler) onboardingRequest(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return false
	}
	if h.Service == nil || h.AllowedOrigin == "" || r.Header.Get("Origin") != h.AllowedOrigin {
		authError(w, r, http.StatusForbidden, "Request origin is not allowed.")
		return false
	}
	if h.Limiter == nil || h.ClientKey == nil {
		authError(w, r, http.StatusServiceUnavailable, "Onboarding is unavailable.")
		return false
	}
	key, err := h.ClientKey(r)
	if err != nil || key == "" {
		authError(w, r, http.StatusServiceUnavailable, "Onboarding is unavailable.")
		return false
	}
	allowed, err := h.Limiter.Allow(r.Context(), key, r.URL.Path)
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Onboarding is unavailable.")
		return false
	}
	if !allowed {
		authError(w, r, http.StatusTooManyRequests, "Too many requests. Try again later.")
		return false
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		authError(w, r, http.StatusUnsupportedMediaType, "Send JSON content.")
		return false
	}
	return true
}

func (h HTTPHandler) onboardingCredentials(r *http.Request, input struct {
	DiscoveryToken string `json:"discovery_token"`
}) string {
	if input.DiscoveryToken != "" {
		return input.DiscoveryToken
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (h HTTPHandler) nearbyZones(w http.ResponseWriter, r *http.Request) {
	if !h.onboardingRequest(w, r) {
		return
	}
	var input struct {
		DiscoveryToken string  `json:"discovery_token"`
		Latitude       float64 `json:"latitude"`
		Longitude      float64 `json:"longitude"`
		RadiusKM       float64 `json:"radius_km"`
		Offset         int     `json:"offset"`
	}
	if !readAuthJSON(w, r, &input) {
		return
	}
	if input.RadiusKM == 0 {
		input.RadiusKM = onboardingRadiusKM
	}
	zones, principal, err := h.Service.nearby(r.Context(), h.onboardingCredentials(r, struct {
		DiscoveryToken string `json:"discovery_token"`
	}{input.DiscoveryToken}), input.DiscoveryToken, input.Latitude, input.Longitude, input.RadiusKM, maxNearbyResults+1, input.Offset)
	if errors.Is(err, ErrInvalidLocation) {
		authError(w, r, http.StatusBadRequest, "Send a valid location within the search radius.")
		return
	}
	if errors.Is(err, ErrUnauthenticated) {
		authError(w, r, http.StatusUnauthorized, "This link has expired. Start again from your channel.")
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Nearby zone discovery is unavailable.")
		return
	}
	var nextOffset int
	if len(zones) > maxNearbyResults {
		zones = zones[:maxNearbyResults]
		if input.Offset+len(zones) <= 100000 {
			nextOffset = input.Offset + len(zones)
		}
	}
	writeAuthJSON(w, http.StatusOK, struct {
		Zones           []Zone `json:"zones"`
		ApplicationUser string `json:"application_user_id"`
		Audience        string `json:"audience"`
		NextOffset      int    `json:"next_offset,omitempty"`
	}{Zones: zones, ApplicationUser: principal.ApplicationUserID, Audience: principal.Audience, NextOffset: nextOffset})
}

func (h HTTPHandler) activeMemberships(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Memberships are unavailable.")
		return
	}
	memberships, _, err := h.Service.ActiveMemberships(r.Context(), h.sessionCookie(r))
	if errors.Is(err, ErrUnauthenticated) {
		authError(w, r, http.StatusUnauthorized, "Sign in first.")
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Memberships are unavailable.")
		return
	}
	writeAuthJSON(w, http.StatusOK, struct {
		Memberships []ActiveMembership `json:"memberships"`
	}{Memberships: memberships})
}

func (h HTTPHandler) joinZone(w http.ResponseWriter, r *http.Request) {
	if !h.onboardingRequest(w, r) {
		return
	}
	var input struct {
		DiscoveryToken string                `json:"discovery_token"`
		ZoneID         string                `json:"zone_id"`
		Latitude       *float64              `json:"latitude"`
		Longitude      *float64              `json:"longitude"`
		MembershipType MembershipType        `json:"membership_type"`
		Association    *AssociationSelection `json:"association,omitempty"`
	}
	if !readAuthJSON(w, r, &input) {
		return
	}
	if input.Latitude == nil || input.Longitude == nil {
		authError(w, r, http.StatusBadRequest, "Choose a valid zone and share your location.")
		return
	}
	// A discovery link is enough to inspect nearby public zones, but joining
	// requires an application login session. This keeps channel identity and
	// authenticated membership requests separate.
	request, _, err := h.Service.requestJoinSelection(r.Context(), h.sessionCookie(r), input.ZoneID, input.MembershipType, *input.Latitude, *input.Longitude, input.Association)
	if errors.Is(err, ErrInvalidZone) {
		authError(w, r, http.StatusBadRequest, "Choose a valid zone and share your location.")
		return
	}
	if errors.Is(err, errUnitUnavailable) || errors.Is(err, approval.ErrConflict) {
		authError(w, r, http.StatusConflict, "The unit or requested association changed. Reload and choose again.")
		return
	}
	if errors.Is(err, ErrJoinTooFar) {
		authError(w, r, http.StatusForbidden, "You are outside this zonity's join radius.")
		return
	}
	if errors.Is(err, ErrAlreadyMember) {
		servicehealth.WriteProblem(w, r, http.StatusConflict, "already_member", "Conflict", "You are already a member of this Zonity.")
		return
	}
	if errors.Is(err, ErrJoinInactive) {
		authError(w, r, http.StatusForbidden, "Your membership in this zonity is no longer active.")
		return
	}
	if errors.Is(err, ErrMembershipType) {
		authError(w, r, http.StatusBadRequest, "Choose a membership type.")
		return
	}
	if message := membershipConflictMessage(err); message != "" {
		authError(w, r, http.StatusConflict, message)
		return
	}
	if errors.Is(err, ErrUnauthenticated) {
		authError(w, r, http.StatusUnauthorized, "This link has expired. Start again from your channel.")
		return
	}
	if errors.Is(err, ErrJoinExists) {
		writeAuthJSON(w, http.StatusOK, request)
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Could not submit the zone request.")
		return
	}
	writeAuthJSON(w, http.StatusCreated, request)
}

func (h HTTPHandler) requestZoneCreation(w http.ResponseWriter, r *http.Request) {
	if !h.onboardingRequest(w, r) {
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if !readAuthJSON(w, r, &input) {
		return
	}
	request, _, err := h.Service.RequestZoneCreation(r.Context(), h.sessionCookie(r), input.Name)
	if errors.Is(err, ErrInvalidZoneName) {
		authError(w, r, http.StatusBadRequest, "Enter a zone name between 2 and 100 characters.")
		return
	}
	if errors.Is(err, ErrUnauthenticated) {
		authError(w, r, http.StatusUnauthorized, "Sign in before requesting a new zonity.")
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Could not submit the zonity request.")
		return
	}
	writeAuthJSON(w, http.StatusCreated, request)
}

func (h HTTPHandler) sessionCookie(r *http.Request) string {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func validInternalKey(encoded string, expected []byte) bool {
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	return err == nil && subtle.ConstantTimeCompare(decoded, expected) == 1
}

func readAuthJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		authError(w, r, http.StatusBadRequest, "Invalid sign-in request.")
		return false
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		authError(w, r, http.StatusBadRequest, "Invalid sign-in request.")
		return false
	}
	return true
}

func authError(w http.ResponseWriter, r *http.Request, status int, message string) {
	servicehealth.WriteHTTPProblem(w, r, status, message)
}

func writeAuthJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
