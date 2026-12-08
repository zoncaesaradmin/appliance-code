package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/foundation"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfferingProblemBoundary(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"invalid", foundation.ErrInvalid, 400, "validation_error"},
		{"forbidden", foundation.ErrForbidden, 403, "forbidden"},
		{"not found", foundation.ErrNotFound, 404, "not_found"},
		{"version", foundation.ErrConflict, 409, "version_conflict"},
		{"disabled", foundation.ErrCatalogDisabled, 409, "catalog_disabled"},
		{"unavailable", foundation.ErrUnavailable, 503, "service_unavailable"},
		{"unexpected", errors.New("SQL secret"), 503, "service_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/operator/v1/offerings", nil)
			r.Header.Set("X-Request-ID", "offering-request")
			w := httptest.NewRecorder()
			if !writeOfferingError(w, r, fmt.Errorf("wrapped: %w", tc.err)) {
				t.Fatal("not handled")
			}
			var p servicehealth.Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || p.Status != tc.status || p.Code != tc.code || p.RequestID != "offering-request" || p.Instance != r.URL.Path || p.Detail == "SQL secret" || w.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("bad problem: %d %+v", w.Code, p)
			}
		})
	}
	w := httptest.NewRecorder()
	if writeOfferingError(w, httptest.NewRequest("GET", "/", nil), nil) || w.Body.Len() != 0 {
		t.Fatal("nil error wrote response")
	}
}

func TestOfferingTransportProblems(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, audience, body, allow string
		status                                    int
	}{
		{"release method", "POST", "/api/offering/v1/release", "", "", "GET, HEAD", 405},
		{"participation collection method", "POST", "/api/provider/v1/offering/offering-access/provider-1", "provider", "", "GET", 405},
		{"participation item method", "DELETE", "/api/provider/v1/offering/offering-access/provider-1/water-can", "provider", "", "PATCH", 405},
		{"operator catalog method", "POST", "/api/operator/v1/offerings", "operator", "", "GET, PUT", 405},
		{"invalid catalog JSON", "PUT", "/api/operator/v1/offerings", "operator", "{", "", 400},
		{"coverage collection method", "POST", "/api/operator/v1/offering-coverage/offering-1", "operator", "", "GET", 405},
		{"missing route", "GET", "/missing", "", "", "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &routesStore{}
			h, err := New(Handler{CustomerAccess: allowCustomerAccess{}, Catalog: s, Listings: s, Orders: s, Participation: s, ChannelID: "test-web"})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Appliance-Auth-Audience", tc.audience)
			r.Header.Set("X-Appliance-Operator-User-ID", "actor")
			r.Header.Set("X-Appliance-Scopes", "providers.manage")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var p servicehealth.Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || p.Status != tc.status || w.Header().Get("Content-Type") != "application/problem+json" || w.Header().Get("Allow") != tc.allow || s.called {
				t.Fatalf("invalid transport rejection: %d %+v %v", w.Code, p, w.Header())
			}
		})
	}
}
