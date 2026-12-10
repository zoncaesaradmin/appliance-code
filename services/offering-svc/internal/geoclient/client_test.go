package geoclient

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/services/offering-svc/internal/foundation"
)

func TestOptionalCoverageOwner(t *testing.T) {
	c, err := New("", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(t.Context(), "account", "zone"); !errors.Is(err, foundation.ErrUnavailable) {
		t.Fatalf("unconfigured validation: %v", err)
	}
	if _, err := New("http://geo.test", "bad-key"); err == nil {
		t.Fatal("bad key accepted")
	}
}

func TestZoneOwnerValidation(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("s", 32)))
	for _, tc := range []struct {
		name string
		code int
		body string
		want error
	}{
		{"owned zone", 200, `{"id":"zone","name":"Zone","zone_type":"residential","operator_account_id":"account"}`, nil},
		{"shared zone", 200, `{"id":"zone","name":"Zone","zone_type":"commercial","operator_account_id":"other","access_scope":"platform_shared"}`, nil},
		{"other account", 200, `{"id":"zone","name":"Zone","zone_type":"residential","operator_account_id":"other"}`, foundation.ErrForbidden},
		{"wrong zone", 200, `{"id":"other","name":"Zone","zone_type":"residential","operator_account_id":"account"}`, foundation.ErrUnavailable},
		{"invalid zone type", 200, `{"id":"zone","name":"Zone","zone_type":"invalid","operator_account_id":"account"}`, foundation.ErrUnavailable},
		{"missing", 404, ``, foundation.ErrNotFound}, {"unavailable", 503, ``, foundation.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/internal/v1/geodata/zones/zone" || r.Header.Get("X-Application-Identity-Key") != key || r.Header.Get("X-Application-Operator-Account-ID") != "account" {
					t.Error("wrong owner contract")
				}
				w.WriteHeader(tc.code)
				io.WriteString(w, tc.body)
			}))
			defer s.Close()
			c, err := New(s.URL, key)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Validate(t.Context(), "account", "zone"); !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
		})
	}
}

func TestSearchScopesZonityNames(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("g", 32)))
	for _, scenario := range []struct {
		name, body string
		want       error
	}{
		{"visible page", `{"zonities":[{"id":"zone-a","name":"North Court"}],"total":30}`, nil},
		{"invalid count", `{"zonities":[{"id":"zone-a","name":"North Court"}],"total":0}`, foundation.ErrUnavailable},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/internal/v1/geodata/zones/search" || r.URL.Query().Get("q") != "north court" || r.URL.Query().Get("offset") != "25" || r.Header.Get("X-Application-Operator-Account-ID") != "account" || r.Header.Get("X-Application-Identity-Key") != key {
					t.Error("incorrect search query or account")
				}
				_, _ = io.WriteString(w, scenario.body)
			}))
			defer server.Close()
			client, err := New(server.URL, key)
			if err != nil {
				t.Fatal(err)
			}
			page, err := client.Search(t.Context(), "account", "north court", 25)
			if !errors.Is(err, scenario.want) || err == nil && (len(page.Zonities) != 1 || page.Zonities[0].Name != "North Court") {
				t.Fatalf("page %+v, error %v", page, err)
			}
		})
	}
}
