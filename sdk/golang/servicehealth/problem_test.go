package servicehealth

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteProblem(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		observed bool
	}{
		{"supplied", "request-123", false}, {"missing", "", false},
		{"invalid", strings.Repeat("x", 129), false}, {"observed", "observed-123", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/resource?secret=hidden", nil)
			r.Header.Set("X-Request-ID", tc.id)
			var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Allow", "GET")
				WriteProblem(w, r, 409, "version_conflict", "Conflict", "Resource changed")
			})
			if tc.observed {
				var err error
				h, err = ObserveRequests(h, slog.New(slog.NewTextHandler(io.Discard, nil)))
				if err != nil {
					t.Fatal(err)
				}
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var p Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if w.Code != 409 || p.Status != 409 || p.Code != "version_conflict" || p.Type != "https://appliance.local/problems/version_conflict" || p.Detail != "Resource changed" || p.Instance != "/resource" {
				t.Fatalf("invalid problem: %+v", p)
			}
			if !requestIDPattern.MatchString(p.RequestID) || p.RequestID != w.Header().Get("X-Request-ID") {
				t.Fatal("missing correlation")
			}
			if tc.id != "" && len(tc.id) <= 128 && p.RequestID != tc.id {
				t.Fatal("lost correlation")
			}
			for key, value := range map[string]string{"Content-Type": "application/problem+json", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Allow": "GET"} {
				if w.Header().Get(key) != value {
					t.Errorf("%s = %q", key, w.Header().Get(key))
				}
			}
		})
	}
}

func TestWriteHTTPProblem(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{
		{400, "validation_error"}, {401, "unauthorized"}, {403, "forbidden"}, {404, "not_found"},
		{405, "method_not_allowed"}, {409, "conflict"}, {413, "request_too_large"}, {415, "unsupported_media_type"},
		{429, "rate_limited"}, {500, "internal_error"}, {502, "upstream_error"}, {503, "service_unavailable"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			w := httptest.NewRecorder()
			WriteHTTPProblem(w, httptest.NewRequest("GET", "/test", nil), tc.status, "Safe message")
			var p Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if p.Code != tc.code || p.Title != http.StatusText(tc.status) || p.Status != tc.status || w.Code != tc.status {
				t.Fatalf("wrong mapping: %+v", p)
			}
		})
	}
}
