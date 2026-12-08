package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfferingJSONMediaType(t *testing.T) {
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
			r := httptest.NewRequest("PUT", "/api/operator/v1/offerings", strings.NewReader(`{"enabled":true}`))
			if tc.media != "" {
				r.Header.Set("Content-Type", tc.media)
			}
			r.Header.Set("X-Request-ID", "offering-media")
			w := httptest.NewRecorder()
			var input struct {
				Enabled bool `json:"enabled"`
			}
			err := decodeJSON(w, r, &input, 4096)
			if (err == nil) != (tc.want == 200) || w.Code != tc.want {
				t.Fatalf("error=%v status=%d body=%s", err, w.Code, w.Body)
			}
			if err == nil {
				if !input.Enabled {
					t.Fatal("changed JSON input")
				}
				return
			}
			var p servicehealth.Problem
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if p.Status != 415 || p.Code != "unsupported_media_type" || p.Detail != "Content-Type must be application/json" || p.RequestID != "offering-media" || w.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("bad media Problem: %+v", p)
			}
		})
	}
}
