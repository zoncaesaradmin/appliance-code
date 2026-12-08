package main

import (
	"appliance-code/sdk/golang/servicehealth"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthProblemBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, origin, media, body, code, detail, allow string
		status                                                       int
	}{
		{"customer capabilities method", "POST", "/api/app/v1/auth/capabilities", "", "", "", "method_not_allowed", "Method not allowed.", "GET", 405},
		{"provider capabilities method", "POST", "/api/provider/v1/auth/capabilities", "", "", "", "method_not_allowed", "Method not allowed.", "GET", 405},
		{"customer method", "GET", "/api/app/v1/auth/otp/challenges", "", "", "", "method_not_allowed", "Method not allowed.", "POST", 405},
		{"provider origin", "POST", "/api/provider/v1/auth/otp/challenges", "https://wrong.invalid", "", "", "forbidden", "Request origin is not allowed.", "", 403},
		{"media", "POST", "/api/app/v1/auth/otp/challenges", "https://app.invalid", "text/plain", "{}", "unsupported_media_type", "Send JSON content.", "", 415},
		{"JSON", "POST", "/api/app/v1/auth/otp/challenges", "https://app.invalid", "application/json", "{", "validation_error", "Invalid sign-in request.", "", 400},
		{"session", "GET", "/api/app/v1/auth/session", "", "", "", "unauthorized", "Sign in first.", "", 401},
		{"principal", "GET", "/internal/v1/auth/principal", "", "", "", "unauthorized", "Sign in first.", "", 401},
		{"missing", "POST", "/api/app/v1/auth/missing", "https://app.invalid", "", "", "not_found", "Authentication route not found.", "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Content-Type", tc.media)
			r.Header.Set("X-Request-ID", "public-auth-request")
			w := httptest.NewRecorder()
			(authHandler{origin: "https://app.invalid", providerOrigin: "https://provider.invalid"}).ServeHTTP(w, r)
			var p servicehealth.Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || p.Status != tc.status || p.Code != tc.code || p.Detail != tc.detail || p.RequestID != "public-auth-request" || p.Instance != tc.path || w.Header().Get("Content-Type") != "application/problem+json" || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("wrong Problem: %d %+v %v", w.Code, p, w.Header())
			}
			if strings.Contains(w.Body.String(), `"message"`) {
				t.Fatal("legacy envelope")
			}
		})
	}
}
