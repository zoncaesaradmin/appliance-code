package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderJSONMediaType(t *testing.T) {
	for _, tc := range []struct {
		name, media string
		want        int
	}{
		{"missing", "", 415},
		{"plain text", "text/plain", 415},
		{"problem is not input JSON", "application/problem+json", 415},
		{"vendor JSON is not supported", "application/vnd.example+json", 415},
		{"invalid parameter", "application/json; charset", 415},
		{"JSON", "application/json", 200},
		{"JSON with charset", "application/json; charset=utf-8", 200},
		{"case normalized", "Application/JSON", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/provider/v1/provider/providers", strings.NewReader(`{"name":"Fixture"}`))
			if tc.media != "" {
				r.Header.Set("Content-Type", tc.media)
			}
			r.Header.Set("X-Request-ID", "provider-media")
			w := httptest.NewRecorder()
			var input struct {
				Name string `json:"name"`
			}
			accepted := decodeJSON(w, r, &input)
			if accepted != (tc.want == 200) || w.Code != tc.want {
				t.Fatalf("accepted=%v status=%d body=%s", accepted, w.Code, w.Body)
			}
			if accepted {
				if input.Name != "Fixture" {
					t.Fatal("changed JSON input")
				}
				return
			}
			var p servicehealth.Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if p.Status != 415 || p.Code != "unsupported_media_type" || p.Detail != "Content-Type must be application/json" || p.RequestID != "provider-media" || w.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("bad media Problem: %+v", p)
			}
		})
	}
}
