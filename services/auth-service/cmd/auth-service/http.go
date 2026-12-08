package main

import (
	"appliance-code/sdk/golang/servicehealth"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const (
	appSessionCookieName      = "__Host-app_session"
	providerSessionCookieName = "__Host-provider_session"
	appChannelID              = "customer-web"
	providerChannelID         = "provider-web"
)

type authFlow struct {
	PathPrefix string
	ChannelID  string
	Audience   string
	CookieName string
	Origin     string
}

type authHandler struct {
	store                    *authStore
	sender                   sender
	otpKey                   []byte
	origin                   string
	providerOrigin           string
	ready                    *atomic.Bool
	inbox                    *localInbox
	deliveryChannels         []string
	providerDeliveryChannels []string
	dependencyReady          func(context.Context) error
}

func (h authHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.URL.Path {
	case "/health/live":
		w.WriteHeader(http.StatusOK)
		return
	case "/health/ready":
		if h.ready == nil || !h.ready.Load() {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		if h.dependencyReady != nil {
			checkCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := h.dependencyReady(checkCtx); err != nil {
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		return
	case "/api/app/v1/auth/capabilities", "/api/provider/v1/auth/capabilities":
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
			return
		}
		channels := h.deliveryChannels
		if r.URL.Path == "/api/provider/v1/auth/capabilities" {
			channels = h.providerDeliveryChannels
		}
		writeJSON(w, http.StatusOK, map[string]any{"service": "auth-service", "authentication": map[string]any{"methods": []string{"otp"}, "deliveryChannels": channels}})
		return
	case "/internal/v1/auth/principal":
		h.principal(w, r)
		return
	case "/api/app/v1/auth/session":
		h.session(w, r, appFlow(h))
		return
	case "/api/provider/v1/auth/session":
		h.session(w, r, providerFlow(h))
		return
	}
	flow, ok := h.flowForPath(r.URL.Path)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "Authentication route not found.")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if flow.Origin == "" || r.Header.Get("Origin") != flow.Origin {
		authError(w, r, http.StatusForbidden, "Request origin is not allowed.")
		return
	}
	if r.URL.Path == flow.PathPrefix+"logout" {
		if err := h.store.revokeSession(r.Context(), cookieValue(r, flow.CookieName), flow.ChannelID, flow.Audience, time.Now()); err != nil {
			authError(w, r, 503, "Could not sign out. Try again.")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: flow.CookieName, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
		writeJSON(w, 200, struct{}{})
		return
	}
	client := r.RemoteAddr
	if host, _, err := net.SplitHostPort(client); err == nil {
		client = host
	}
	if r.URL.Path == flow.PathPrefix+"otp/challenges" {
		var in struct {
			Phone            string   `json:"phone"`
			DeliveryChannels []string `json:"delivery_channels,omitempty"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		id, err := h.begin(r.Context(), in.Phone, client, in.DeliveryChannels, flow)
		if errors.Is(err, errInvalidPhone) {
			authError(w, r, 400, "Enter a valid mobile number with country code.")
			return
		}
		if errors.Is(err, errRateLimited) {
			authError(w, r, 429, "Too many attempts. Try again later.")
			return
		}
		if err != nil {
			authError(w, r, 503, "Could not send a code. Try again.")
			return
		}
		writeJSON(w, 201, map[string]string{"challenge_id": id})
		return
	}
	if r.URL.Path != flow.PathPrefix+"otp/verify" {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "Authentication route not found.")
		return
	}
	var in struct {
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	token, err := h.verify(r.Context(), in.ChallengeID, in.Code, flow)
	if errors.Is(err, errInvalidChallenge) {
		authError(w, r, 401, "The code is invalid or expired.")
		return
	}
	if err != nil {
		authError(w, r, 503, "Could not verify the code. Try again.")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: flow.CookieName, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 60 * 60})
	writeJSON(w, 200, struct{}{})
}

func appFlow(h authHandler) authFlow {
	return authFlow{PathPrefix: "/api/app/v1/auth/", ChannelID: appChannelID, Audience: "customer", CookieName: appSessionCookieName, Origin: h.origin}
}

func providerFlow(h authHandler) authFlow {
	return authFlow{PathPrefix: "/api/provider/v1/auth/", ChannelID: providerChannelID, Audience: "provider", CookieName: providerSessionCookieName, Origin: h.providerOrigin}
}

func (h authHandler) flowForPath(path string) (authFlow, bool) {
	if strings.HasPrefix(path, "/api/app/v1/auth/") {
		return appFlow(h), true
	}
	if strings.HasPrefix(path, "/api/provider/v1/auth/") {
		return providerFlow(h), true
	}
	return authFlow{}, false
}

func (h authHandler) principal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	const prefix = "Bearer "
	authorization := r.Header.Get("Authorization")
	token := ""
	var cookieFlow *authFlow
	if strings.HasPrefix(authorization, prefix) {
		token = strings.TrimSpace(strings.TrimPrefix(authorization, prefix))
	} else {
		flow := providerFlow(h)
		token = cookieValue(r, providerSessionCookieName)
		if token == "" {
			flow = appFlow(h)
			token = cookieValue(r, appSessionCookieName)
		}
		cookieFlow = &flow
	}
	if token == "" {
		authError(w, r, http.StatusUnauthorized, "Sign in first.")
		return
	}
	principal, err := h.store.resolveSession(r.Context(), token, time.Now())
	if errors.Is(err, errInvalidChallenge) || (err == nil && cookieFlow != nil && !principal.matches(cookieFlow.ChannelID, cookieFlow.Audience)) {
		authError(w, r, http.StatusUnauthorized, "Sign in first.")
		return
	}
	if err != nil {
		authError(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"application_user_id": principal.UserID, "operator_account_id": principal.OperatorAccountID, "channel_id": principal.ChannelID, "audience": principal.Audience, "auth_method": principal.AuthMethod, "roles": []string{}, "permissions": []string{}, "zone_scopes": []string{}})
}
func (h authHandler) begin(ctx context.Context, phone, client string, channels []string, flow authFlow) (string, error) {
	if !phonePattern.MatchString(phone) {
		return "", errInvalidPhone
	}
	id, err := newChallengeID()
	if err != nil {
		return "", err
	}
	code, err := newCode()
	if err != nil {
		return "", err
	}
	expires := time.Now().Add(5 * time.Minute)
	if err := h.store.createChallenge(ctx, id, phone, createChallenge(h.otpKey, id, code), expires, client, flow.ChannelID, flow.Audience); err != nil {
		return "", err
	}
	if len(channels) == 0 {
		if flow.Audience == "provider" {
			channels = h.providerDeliveryChannels
		} else {
			channels = h.deliveryChannels
		}
	}
	if err := h.sender.SendOTP(ctx, otpRequest{ChallengeID: id, Phone: phone, Code: code, Factor: "otp", DeliveryChannels: channels, Purpose: "login", OriginChannel: flow.ChannelID, Audience: flow.Audience, OperatorAccountID: "default-operator-account", ExpiresAt: expires}); err != nil {
		_ = h.store.revokeChallenge(ctx, id)
		return "", errDelivery
	}
	return id, nil
}
func (h authHandler) verify(ctx context.Context, id, code string, flow authFlow) (string, error) {
	if !challengePattern.MatchString(id) || !codePattern.MatchString(code) {
		return "", errInvalidChallenge
	}
	return h.store.verify(ctx, id, createChallenge(h.otpKey, id, code), time.Now(), time.Now().Add(30*24*time.Hour), flow.ChannelID, flow.Audience)
}
func (h authHandler) session(w http.ResponseWriter, r *http.Request, flow authFlow) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		authError(w, r, 405, "Method not allowed.")
		return
	}
	principal, err := h.store.resolveSession(r.Context(), cookieValue(r, flow.CookieName), time.Now())
	if errors.Is(err, errInvalidChallenge) || (err == nil && !principal.matches(flow.ChannelID, flow.Audience)) {
		authError(w, r, 401, "Sign in first.")
		return
	}
	if err != nil {
		authError(w, r, 503, "Sign-in is unavailable.")
		return
	}
	writeJSON(w, 200, map[string]bool{"authenticated": true})
}
func cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}
func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || ct != "application/json" {
		authError(w, r, 415, "Send JSON content.")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		authError(w, r, 400, "Invalid sign-in request.")
		return false
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		authError(w, r, 400, "Invalid sign-in request.")
		return false
	}
	return true
}
func authError(w http.ResponseWriter, r *http.Request, status int, message string) {
	servicehealth.WriteHTTPProblem(w, r, status, message)
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
