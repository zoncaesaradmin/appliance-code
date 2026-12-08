package identity

import (
	"appliance-code/sdk/golang/servicehealth"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestPrivateIdentityProblemBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, allow, code string
		status                          int
	}{
		{"access method", "GET", "/internal/v1/customer-access/check", "POST", "method_not_allowed", 405},
		{"access credential", "POST", "/internal/v1/customer-access/check", "", "forbidden", 403},
		{"provider method", "POST", "/internal/v1/provider-auth/check", "GET, HEAD", "method_not_allowed", 405},
		{"principal credential", "POST", "/internal/v1/application-principal/resolve", "", "unauthorized", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, nil)
			r.Header.Set("X-Request-ID", "identity-request")
			w := httptest.NewRecorder()
			(HTTPHandler{}).ServeHTTP(w, r)
			var p servicehealth.Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || p.Status != tc.status || p.Code != tc.code || p.RequestID != "identity-request" || w.Header().Get("Content-Type") != "application/problem+json" || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("bad boundary: %d %+v %v", w.Code, p, w.Header())
			}
		})
	}
}

func TestPublicIdentityProblemBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, code, detail, allow string
		status                                  int
	}{
		{"nearby method", "GET", "/api/app/v1/onboarding/nearby", "method_not_allowed", "Method not allowed.", "POST", 405},
		{"nearby origin", "POST", "/api/app/v1/onboarding/nearby", "forbidden", "Request origin is not allowed.", "", 403},
		{"memberships unavailable", "GET", "/api/app/v1/onboarding/memberships", "service_unavailable", "Memberships are unavailable.", "", 503},
		{"auth unavailable", "POST", "/api/app/v1/auth/otp/challenges", "service_unavailable", "Authentication service is unavailable.", "", 503},
		{"missing", "GET", "/api/app/v1/onboarding/missing", "not_found", "Identity route not found.", "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, nil)
			r.Header.Set("X-Request-ID", "public-identity-request")
			w := httptest.NewRecorder()
			(HTTPHandler{}).ServeHTTP(w, r)
			var p servicehealth.Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || p.Status != tc.status || p.Code != tc.code || p.Detail != tc.detail || p.RequestID != "public-identity-request" || p.Instance != tc.path || w.Header().Get("Content-Type") != "application/problem+json" || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("wrong Problem: %d %+v %v", w.Code, p, w.Header())
			}
		})
	}
}
