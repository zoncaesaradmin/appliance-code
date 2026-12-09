package apiverify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestConfigureConnectionPreservesPublicOrigin(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/offering/v1/offerings" ||
			!strings.HasPrefix(r.Host, "application.fixture.test:") || r.TLS.ServerName != "application.fixture.test" {
			t.Errorf("lost public origin: method=%s path=%s host=%s SNI=%s", r.Method, r.URL.Path, r.Host, r.TLS.ServerName)
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"unauthorized"}`))
	}))
	defer server.Close()
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New("https://application.fixture.test:" + address.Port())
	if err != nil {
		t.Fatal(err)
	}
	client.ReadOnly = true
	client.TraceFile = ""
	if err := client.ConfigureConnection(address.Hostname(), true); err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(t.Context(), http.MethodGet, "/api/offering/v1/offerings", nil, nil)
	if err != nil || response.Status != http.StatusUnauthorized {
		t.Fatalf("host-scoped API did not reject anonymous access: %+v %v", response, err)
	}
}

func TestProductSmoke(t *testing.T) {
	for _, tc := range []struct {
		name       string
		management bool
		operator   string
		anonymous  bool
		broken     string
		wantErr    bool
	}{
		{name: "core"}, {name: "enabled", management: true, operator: "operator"},
		{name: "optional operator", management: true},
		{name: "no bootstrap core", anonymous: true},
		{name: "no bootstrap application", management: true, anonymous: true},
		{name: "operator token only", management: true, anonymous: true, operator: "operator"},
		{name: "anonymous contract still required", anonymous: true, broken: "missing-contract", wantErr: true},
		{name: "supplied invalid operator", management: true, operator: "operator", broken: "invalid-operator", wantErr: true},
		{name: "supplied invalid console", broken: "invalid-console", wantErr: true},
		{name: "contract mismatch", broken: "contract", wantErr: true},
		{name: "contract missing at ingress", broken: "missing-contract", wantErr: true},
		{name: "wrong profile", broken: "profile", wantErr: true},
		{name: "invalid overview counts", management: true, operator: "operator", broken: "overview-count", wantErr: true},
		{name: "unbounded overview rows", management: true, operator: "operator", broken: "overview-bound", wantErr: true},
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
					if tc.broken == "missing-contract" {
						w.WriteHeader(http.StatusNotFound)
						return
					}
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
				case "/host-metadata.js":
					w.Header().Set("Content-Type", "application/javascript")
					_, _ = w.Write([]byte(`window.ZON_WORKSPACE_HOSTS={"provider":"","operator":"","customer":""};`))
				case "/provider/login", "/operator/login":
					w.Header().Set("Content-Type", "text/html")
					manifest := "/manifest.webmanifest"
					if r.URL.Path == "/provider/login" {
						manifest = "/provider-manifest.webmanifest"
					}
					_, _ = w.Write([]byte(`<html><script src="/host-metadata.js"></script><link rel="manifest" href="` + manifest + `"></html>`))
				case "/api/v1/auth/session":
					if tc.anonymous {
						t.Error("attempted console check without credentials")
					}
					if tc.broken == "invalid-console" {
						w.WriteHeader(http.StatusUnauthorized)
					}
					_, _ = w.Write([]byte(`{"username":"admin"}`))
				case "/api/provider/v1/provider/me":
					code := http.StatusNotFound
					if tc.management {
						code = http.StatusUnauthorized
					}
					if tc.broken == "disabled" {
						code = http.StatusOK
					}
					w.WriteHeader(code)
					_, _ = w.Write([]byte(`{}`))
				case "/api/offering/v1/offerings":
					code := 404
					if tc.management {
						code = 401
					}
					if tc.broken == "disabled" {
						code = 200
					}
					w.WriteHeader(code)
					_, _ = w.Write([]byte(`{}`))
				case "/api/v1/operator/overview":
					if r.Header.Get("Authorization") != "Bearer operator" {
						t.Error("overview requires supplied operator authority")
					}
					body := `{"pending_request_count":0,"enabled_offering_count":0,"provider_count":null,"provider_statistics_available":false,"recent_pending_requests":[]}`
					if tc.broken == "overview-count" {
						body = `{"pending_request_count":-1,"enabled_offering_count":0,"provider_count":null,"provider_statistics_available":false,"recent_pending_requests":[]}`
					}
					if tc.broken == "overview-bound" {
						body = `{"pending_request_count":6,"enabled_offering_count":0,"provider_count":null,"provider_statistics_available":false,"recent_pending_requests":[{},{},{},{},{},{}]}`
					}
					_, _ = w.Write([]byte(body))
				case "/api/v1/operator/providers", "/api/v1/operator/offerings":
					if r.Header.Get("Authorization") == "" {
						t.Error("attempted operator check without credentials")
					}
					if tc.broken == "invalid-operator" {
						w.WriteHeader(http.StatusUnauthorized)
					}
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
			console := "console"
			if tc.anonymous {
				console = ""
			}
			report, err := client.ProductSmoke(t.Context(), contract, "fixture", strings.Repeat("a", 40), console, tc.operator, AudienceOrigins{})
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%v report=%+v", err, report)
			}
			if tc.wantErr && (len(report.Checks) == 0 || report.Checks[len(report.Checks)-1].OK) {
				t.Fatalf("failure did not retain a failed check: %+v", report)
			}
			if tc.wantErr && report.FailureCode == "" {
				t.Fatal("failure code missing")
			}
			if tc.broken == "missing-contract" {
				failed := report.Checks[len(report.Checks)-1]
				if report.FailureCode != "unexpected_status" || failed.Name != "public-contract" || failed.Status != 404 {
					t.Fatalf("missing contract lost its exact failure evidence: %+v", report)
				}
			}
			if !tc.wantErr {
				wantUnrun := 0
				if tc.anonymous {
					wantUnrun++
					if tc.management {
						wantUnrun++
					}
				}
				if tc.management && tc.operator == "" {
					wantUnrun += 3
				}
				wantStatus := "passed"
				if wantUnrun > 0 {
					wantStatus = "warning"
				}
				if report.Status != wantStatus || len(report.UnrunChecks) != wantUnrun || report.ContractSHA256 == "" || len(report.Checks) < 5 {
					t.Fatalf("incomplete report %+v", report)
				}
			}
		})
	}
}

func TestProductSmokeFailureEvidenceExcludesRawResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream-body-secret"))
	}))
	defer server.Close()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.ReadOnly = true
	client.TraceFile = ""
	report, err := client.ProductSmoke(t.Context(), []byte(`{"openapi":"3.1.0"}`), "fixture", strings.Repeat("a", 40), "console-secret", "operator-secret", AudienceOrigins{})
	if err == nil || report.FailureCode != "unexpected_status" || len(report.Checks) != 1 || report.Checks[0].Status != 502 || report.Checks[0].OK {
		t.Fatalf("missing failed HTTP evidence: %+v %v", report, err)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"upstream-body-secret", "console-secret", "operator-secret"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("verification report contains sensitive input or response data")
		}
	}
}
