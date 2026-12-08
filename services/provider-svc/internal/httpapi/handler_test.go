package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/provider-svc/internal/provider"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

type problemStore struct {
	Store
	err error
}

func (s problemStore) Get(context.Context, string, string) (provider.Provider, error) {
	return provider.Provider{}, s.err
}

func TestProviderProblemBoundary(t *testing.T) {
	for _, tc := range []struct {
		name         string
		err          error
		status       int
		code, detail string
	}{
		{"invalid", provider.ErrInvalid, 400, "validation_error", "invalid provider input"},
		{"forbidden", provider.ErrForbidden, 403, "forbidden", "provider access forbidden"},
		{"missing", provider.ErrNotFound, 404, "not_found", "provider not found"},
		{"duplicate", provider.ErrConflict, 409, "provider_exists", "provider profile already exists"},
		{"last admin", provider.ErrLastAdministrator, 409, "last_administrator", "provider must retain an active administrator"},
		{"dependency", errors.New("SQL private credential"), 503, "service_unavailable", "provider service unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := New(Handler{Store: problemStore{err: fmt.Errorf("wrapped: %w", tc.err)}, InternalAuth: strings.Repeat("k", 32)})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("GET", "/api/provider/v1/provider/providers/11111111111111111111111111111111", nil)
			r.Header.Set("X-Appliance-Auth-Audience", "provider")
			r.Header.Set("X-Appliance-Operator-User-ID", "actor")
			r.Header.Set("X-Request-ID", "provider-request")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var p servicehealth.Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || p.Status != tc.status || p.Code != tc.code || p.Detail != tc.detail || p.RequestID != "provider-request" || p.Instance != r.URL.Path || w.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("bad boundary: %d %+v", w.Code, p)
			}
		})
	}
}

func TestProviderTransportProblems(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body, allow string
		status                          int
	}{
		{"method", "DELETE", "/api/provider/v1/provider/providers/11111111111111111111111111111111", "", "GET, PATCH", 405},
		{"unknown", "GET", "/missing", "", "", 404},
		{"json", "POST", "/api/provider/v1/provider/providers", "{", "", 400},
		{"unknown field", "POST", "/api/provider/v1/provider/providers", `{"name":"Business","active":false}`, "", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := New(Handler{Store: problemStore{}, InternalAuth: strings.Repeat("k", 32)})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Appliance-Auth-Audience", "provider")
			r.Header.Set("X-Appliance-Operator-User-ID", "actor")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || w.Header().Get("Allow") != tc.allow || w.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
			}
		})
	}
}
