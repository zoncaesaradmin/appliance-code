package apiverify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstalledMiniAppSmoke(t *testing.T) {
	for _, tc := range []struct {
		name, failure string
		apps          []string
		sessions      bool
		checks, unrun int
	}{
		{"both apps", "", []string{"water-can", "monthly-fee"}, true, 9, 0},
		{"one signed app", "", []string{"water-can"}, true, 4, 0},
		{"missing sessions", "", []string{"water-can", "monthly-fee"}, false, 4, 5},
		{"missing installed route", "missing", []string{"water-can"}, true, 1, 0},
		{"public route leaked data", "anonymous", []string{"water-can"}, true, 1, 0},
		{"invalid app response", "shape", []string{"water-can"}, true, 2, 0},
		{"scope denial regressed", "scope", []string{"monthly-fee"}, true, 5, 0},
		{"session origin mismatch", "origin", []string{"water-can"}, true, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				provider := strings.HasPrefix(r.URL.Path, "/api/provider/")
				billing := strings.Contains(r.URL.Path, "/monthly-fee/")
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" ||
					provider != strings.HasPrefix(r.Host, "provider.fixture.test:") {
					t.Error("request used the wrong method, authority or host")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if tc.failure == "missing" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				if r.Header.Get("Cookie") == "" {
					if tc.failure != "anonymous" {
						w.WriteHeader(http.StatusUnauthorized)
					}
					return
				}
				cookie := "__Host-app_session=customer-fixture"
				if provider && !billing {
					cookie = "__Host-provider_session=provider-fixture"
				}
				if provider && billing {
					cookie = "__Host-provider_session=billing-fixture"
					if r.URL.Query().Get("month") == "" || r.URL.Query().Get("zonity_id") == "" {
						t.Error("billing probe omitted the Admin Team scope or month")
					}
					if r.URL.Query().Get("zonity_id") == "outside" && tc.failure != "scope" {
						w.WriteHeader(http.StatusForbidden)
						return
					}
				}
				if r.Header.Get("Cookie") != cookie {
					t.Error("request sent a different audience's session")
				}
				w.Header().Set("Content-Type", "application/json")
				switch {
				case tc.failure == "shape":
					_, _ = w.Write([]byte(`{"offering_slug":"water-can","fixture":true}`))
				case billing && provider:
					_, _ = w.Write([]byte(`{"bills":[],"zonities":[],"can_record":true}`))
				case billing:
					_, _ = w.Write([]byte(`{"bills":[],"due_count":0}`))
				default:
					_, _ = w.Write([]byte(`{"offering_slug":"water-can","fixture":false}`))
				}
			}))
			defer server.Close()
			target, _ := url.Parse(server.URL)
			origin := "https://customer.fixture.test:" + target.Port()
			provider := "https://provider.fixture.test:" + target.Port()
			client, err := New(origin)
			if err != nil {
				t.Fatal(err)
			}
			client.ReadOnly, client.TraceFile = true, filepath.Join(t.TempDir(), "trace.jsonl")
			if err := client.ConfigureConnection(target.Hostname(), true); err != nil {
				t.Fatal(err)
			}
			file := ""
			if tc.sessions {
				sessions := map[string]any{
					"customer":     map[string]string{"origin": origin, "session": "customer-fixture"},
					"provider":     map[string]string{"origin": provider, "session": "provider-fixture"},
					"monthlyBills": map[string]string{"origin": provider, "session": "billing-fixture", "zonityId": "within", "deniedScopeId": "outside"},
				}
				if tc.failure == "origin" {
					sessions["customer"] = map[string]string{"origin": provider, "session": "customer-fixture"}
				}
				data, err := json.Marshal(sessions)
				if err != nil {
					t.Fatal(err)
				}
				file = filepath.Join(t.TempDir(), "sessions.json")
				if err := os.WriteFile(file, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			report := ProductReport{Status: "passed", ProviderOrigin: provider}
			err = client.MiniAppSmoke(context.Background(), &report, tc.apps, file)
			if _, err := os.Stat(client.TraceFile); !os.IsNotExist(err) {
				t.Fatal("mini-app requests must stay out of the contract trace")
			}
			if (err != nil) != (tc.failure != "") || len(report.Checks) != tc.checks || len(report.UnrunChecks) != tc.unrun {
				t.Fatalf("outcome = %+v, %v", report, err)
			}
			status := "passed"
			if tc.failure != "" {
				status = "failed"
			} else if tc.unrun != 0 {
				status = "warning"
			}
			if report.Status != status {
				t.Fatalf("status = %q, want %q", report.Status, status)
			}
		})
	}
}
