package apiverify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProductSmoke(t *testing.T) {
	for _, tc := range []struct {
		name       string
		management bool
		operator   string
		broken     string
		wantErr    bool
	}{
		{name: "core"}, {name: "enabled", management: true, operator: "operator"},
		{name: "missing operator", management: true, wantErr: true},
		{name: "contract mismatch", broken: "contract", wantErr: true},
		{name: "wrong profile", broken: "profile", wantErr: true},
		{name: "enabled route missing", management: true, operator: "operator", broken: "route", wantErr: true},
		{name: "wrong audience accepted", management: true, operator: "operator", broken: "audience", wantErr: true},
		{name: "disabled route exposed", broken: "disabled", wantErr: true},
		{name: "invalid successful shape", management: true, operator: "operator", broken: "shape", wantErr: true},
		{name: "catalog wrong items field", management: true, operator: "operator", broken: "items", wantErr: true},
		{name: "runtime mismatch with same contract", broken: "revision", wantErr: true},
		{name: "contract wrong MIME", broken: "mime", wantErr: true},
		{name: "contract redirect", broken: "redirect", wantErr: true},
		{name: "missing base capability", broken: "base", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contract := []byte(`{"openapi":"3.1.0"}`)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Error("product smoke mutated state")
					w.WriteHeader(500)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api-contract-v1.json":
					if tc.broken == "mime" {
						w.Header().Set("Content-Type", "text/html")
					}
					if tc.broken == "redirect" {
						http.Redirect(w, r, "/api-contract-v1.json", http.StatusFound)
						return
					}
					if tc.broken == "contract" {
						_, _ = w.Write([]byte(`{}`))
						return
					}
					_, _ = w.Write(contract)
				case "/version":
					commit := "aaaaaaa"
					if tc.broken == "revision" {
						commit = "bbbbbbb"
					}
					_ = json.NewEncoder(w).Encode(struct {
						Commit string `json:"commit"`
					}{commit})
				case "/api/v1/capabilities":
					profile := "fixture"
					if tc.broken == "profile" {
						profile = "wrong"
					}
					capabilities := []string{"base"}
					if tc.broken == "base" {
						capabilities = []string{"something"}
					}
					if tc.management {
						capabilities = append(capabilities, "provider-management", "commerce")
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"profile": profile, "capabilities": capabilities})
				case "/api/v1/auth/session":
					_, _ = w.Write([]byte(`{"username":"admin"}`))
				case "/api/provider/v1/provider/me", "/api/offering/v1/offerings":
					code := 404
					if tc.management {
						code = 401
					}
					if tc.broken == "disabled" {
						code = 200
					}
					w.WriteHeader(code)
					_, _ = w.Write([]byte(`{}`))
				case "/api/v1/operator/providers", "/api/v1/operator/offerings":
					if tc.broken == "route" {
						w.WriteHeader(404)
					} else if r.Header.Get("Authorization") == "Bearer console" && tc.broken != "audience" {
						w.WriteHeader(403)
					}
					if tc.broken == "shape" {
						_, _ = w.Write([]byte(`{"error":"wrong"}`))
					} else if r.URL.Path == "/api/v1/operator/providers" {
						_, _ = w.Write([]byte(`{"providers":[]}`))
					} else if tc.broken == "items" {
						_, _ = w.Write([]byte(`{"items":[]}`))
					} else {
						_, _ = w.Write([]byte(`{"offerings":[]}`))
					}
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			client, err := New(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			client.ReadOnly = true
			// Synthetic negative fixtures must not become production conformance evidence.
			client.TraceFile = ""
			if err := client.ConfigureConnection("", false); err != nil {
				t.Fatal(err)
			}
			report, err := client.ProductSmoke(t.Context(), contract, "fixture", strings.Repeat("a", 40), "console", tc.operator)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%v report=%+v", err, report)
			}
			if !tc.wantErr && (report.Status != "passed" || report.ContractSHA256 == "" || len(report.Checks) < 5) {
				t.Fatalf("incomplete report %+v", report)
			}
		})
	}
}
