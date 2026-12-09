package apiverify

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestProductSmokeWorkspaceOrigins(t *testing.T) {
	for _, tc := range []struct {
		name, public, provider, operator, broken string
		providerOverride, operatorOverride       string
		explicit                                 bool
	}{
		{name: "custom origins and independent ports", public: "customer.custom.test", provider: "partners.other.test", operator: "staff.other.test", explicit: true},
		{name: "installed derived hosts", public: "app.custom.test", provider: "provider.custom.test", operator: "operator.custom.test"},
		{name: "runtime nonstandard hosts without flags", public: "customer.custom.test", provider: "partners.other.test", operator: "staff.other.test"},
		{name: "shared LAN", public: "127.0.0.1"},
		{name: "explicit shared LAN and independent ports", public: "127.0.0.1", explicit: true},
		{name: "explicit different IPv4 audiences use paths", public: "app.custom.test", providerOverride: "127.0.0.2", operatorOverride: "127.0.0.3", explicit: true},
		{name: "explicit IPv6 audience uses path", public: "app.custom.test", providerOverride: "::1", explicit: true},
		{name: "explicit appliance LAN identity uses path", public: "app.custom.test", providerOverride: "fixture.appliance.internal", operatorOverride: "fixture.appliance.internal", explicit: true},
		{name: "default appliance FQDN", public: "fixture.appliance.internal"},
		{name: "mixed shared provider and distinct operator", public: "app.custom.test", operator: "desk.other.test"},
		{name: "missing runtime policy", public: "app.custom.test", broken: "metadata404"},
		{name: "malformed runtime policy", public: "app.custom.test", broken: "metadataJSON"},
		{name: "missing host key", public: "app.custom.test", broken: "missingKey"},
		{name: "null host key", public: "app.custom.test", broken: "nullHost"},
		{name: "invalid host", public: "app.custom.test", broken: "invalidHost"},
		{name: "wrong metadata MIME", public: "app.custom.test", broken: "metadataMIME"},
		{name: "explicit override disagrees", public: "app.custom.test", provider: "partners.other.test", operator: "desk.other.test", explicit: true, broken: "mismatch"},
		{name: "login redirect", public: "app.custom.test", provider: "partners.other.test", broken: "redirect"},
		{name: "wrong provider document", public: "app.custom.test", broken: "document"},
		{name: "wrong operator document", public: "app.custom.test", broken: "operatorDocument"},
		{name: "provider audience API missing", public: "app.custom.test", provider: "partners.other.test", broken: "provider404"},
		{name: "operator request wrong host", public: "app.custom.test", operator: "desk.other.test", broken: "operator404"},
		{name: "console authority accepted as operator", public: "app.custom.test", operator: "desk.other.test", broken: "authority"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contract := []byte(`{"openapi":"3.1.0"}`)
			var baseOrigin, providerOrigin, operatorOrigin string
			providerPath, operatorPath := "/", "/"
			if tc.provider == "" {
				providerPath = "/provider/login"
			}
			if tc.operator == "" {
				operatorPath = "/operator/login"
			}
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("mutation: %s", r.Method)
				}
				actualHost, _, _ := net.SplitHostPort(r.Host)
				if actualHost == "" {
					actualHost = r.Host
				}
				expectedSNI := actualHost
				if net.ParseIP(actualHost) != nil {
					expectedSNI = ""
				}
				if r.TLS.ServerName != expectedSNI {
					t.Errorf("SNI=%q host=%q", r.TLS.ServerName, r.Host)
				}
				base, _ := url.Parse(baseOrigin)
				provider, _ := url.Parse(providerOrigin)
				operator, _ := url.Parse(operatorOrigin)
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api-contract-v1.json":
					if r.Host != base.Host || r.Header.Get("Authorization") != "" {
						t.Errorf("contract leaked authority or changed host")
					}
					_, _ = w.Write(contract)
				case "/version":
					_, _ = fmt.Fprintf(w, `{"commit":%q}`, strings.Repeat("a", 40))
				case "/api/v1/capabilities":
					_, _ = w.Write([]byte(`{"profile":"fixture","capabilities":["base","commerce","provider-management"]}`))
				case "/host-metadata.js":
					if r.Header.Get("Authorization") != "" {
						t.Error("metadata received credentials")
					}
					w.Header().Set("Content-Type", "application/javascript")
					if tc.broken == "metadata404" {
						w.WriteHeader(404)
						return
					}
					if tc.broken == "metadataMIME" {
						w.Header().Set("Content-Type", "text/html")
					}
					if tc.broken == "metadataJSON" {
						_, _ = w.Write([]byte(`window.ZON_WORKSPACE_HOSTS={"provider":`))
						return
					}
					if tc.broken == "nullHost" {
						_, _ = w.Write([]byte(`window.ZON_WORKSPACE_HOSTS={"provider":null,"operator":""};`))
						return
					}
					hosts := map[string]string{"customer": tc.public, "provider": tc.provider, "operator": tc.operator}
					if tc.broken == "missingKey" {
						delete(hosts, "provider")
					}
					if tc.broken == "invalidHost" {
						hosts["provider"] = "secret@evil.test"
					}
					data, _ := json.Marshal(hosts)
					_, _ = fmt.Fprintf(w, "window.ZON_WORKSPACE_HOSTS=%s;\n/* no JS evaluation */", data)
				case "/", "/provider/login", "/operator/login":
					if r.Header.Get("Authorization") != "" {
						t.Error("login document received credentials")
					}
					if !((r.Host == provider.Host && r.URL.Path == providerPath) || (r.Host == operator.Host && r.URL.Path == operatorPath)) {
						w.WriteHeader(404)
						return
					}
					if tc.broken == "redirect" {
						http.Redirect(w, r, "/provider/login", 302)
						return
					}
					w.Header().Set("Content-Type", "text/html")
					manifest := "/manifest.webmanifest"
					if r.Host == provider.Host && r.URL.Path == providerPath {
						manifest = "/provider-manifest.webmanifest"
					}
					if tc.broken == "operatorDocument" {
						manifest = "/provider-manifest.webmanifest"
					}
					doc := `<html><script src="/host-metadata.js"></script><link rel="manifest" href="` + manifest + `"></html>`
					if tc.broken == "document" {
						doc = `<html>wrong document</html>`
					}
					_, _ = w.Write([]byte(doc))
				case "/api/provider/v1/provider/me":
					if r.Header.Get("Authorization") != "" {
						t.Error("provider API received credentials")
					}
					code := 401
					if r.Host != provider.Host || tc.broken == "provider404" {
						code = 404
					}
					w.WriteHeader(code)
				case "/api/offering/v1/offerings":
					if r.Host != base.Host || r.Header.Get("Authorization") != "" {
						t.Error("commerce check changed audience")
					}
					w.WriteHeader(401)
				case "/api/v1/auth/session":
					if r.Host != base.Host || r.Header.Get("Authorization") != "Bearer console" {
						t.Error("console session changed audience")
					}
					_, _ = w.Write([]byte(`{"username":"admin"}`))
				case "/api/v1/operator/providers", "/api/v1/operator/offerings", "/api/v1/operator/overview":
					if r.Host != operator.Host {
						t.Errorf("operator authority sent to %q, want %q", r.Host, operator.Host)
						w.WriteHeader(404)
						return
					}
					if tc.broken == "operator404" {
						w.WriteHeader(404)
						return
					}
					if r.Header.Get("Authorization") == "Bearer console" && tc.broken != "authority" {
						w.WriteHeader(403)
						return
					}
					if r.Header.Get("Authorization") != "Bearer operator" && tc.broken != "authority" {
						t.Error("operator credential missing")
					}
					_, _ = w.Write([]byte(`{"providers":[],"offerings":[],"pending_request_count":0,"enabled_offering_count":0,"provider_count":null,"provider_statistics_available":false,"recent_pending_requests":[]}`))
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(404)
				}
			})
			server := httptest.NewTLSServer(handler)
			defer server.Close()
			providerServer := httptest.NewTLSServer(handler)
			defer providerServer.Close()
			operatorServer := httptest.NewTLSServer(handler)
			defer operatorServer.Close()
			endpoint, _ := url.Parse(server.URL)
			baseOrigin = "https://" + net.JoinHostPort(tc.public, endpoint.Port())
			providerOrigin, operatorOrigin = baseOrigin, baseOrigin
			if tc.provider != "" {
				providerOrigin = "https://" + net.JoinHostPort(tc.provider, endpoint.Port())
			}
			if tc.operator != "" {
				operatorOrigin = "https://" + net.JoinHostPort(tc.operator, endpoint.Port())
			}
			input := AudienceOrigins{}
			if tc.explicit {
				p, _ := url.Parse(providerServer.URL)
				o, _ := url.Parse(operatorServer.URL)
				providerHost, operatorHost := tc.provider, tc.operator
				if providerHost == "" {
					providerHost = tc.public
				}
				if operatorHost == "" {
					operatorHost = tc.public
				}
				if tc.providerOverride != "" {
					providerHost = tc.providerOverride
				}
				if tc.operatorOverride != "" {
					operatorHost = tc.operatorOverride
				}
				providerOrigin = "https://" + net.JoinHostPort(providerHost, p.Port())
				operatorOrigin = "https://" + net.JoinHostPort(operatorHost, o.Port())
				input = AudienceOrigins{ProviderOrigin: providerOrigin, OperatorOrigin: operatorOrigin}
				if tc.broken == "mismatch" {
					input.ProviderOrigin = "https://wrong.other.test:" + p.Port()
				}
			}
			client, err := New(baseOrigin)
			if err != nil {
				t.Fatal(err)
			}
			client.ReadOnly = true
			client.TraceFile = ""
			if err := client.ConfigureConnection("127.0.0.1", true); err != nil {
				t.Fatal(err)
			}
			report, err := client.ProductSmoke(t.Context(), contract, "fixture", strings.Repeat("a", 40), "console", "operator", input)
			if (err != nil) != (tc.broken != "") {
				t.Fatalf("error=%v report=%+v", err, report)
			}
			if err == nil && (report.Status != "passed" || report.ProviderOrigin != providerOrigin || report.OperatorOrigin != operatorOrigin) {
				t.Fatalf("wrong resolved origins: %+v", report)
			}
			if err != nil && (report.Status != "failed" || report.FailureCode == "" || len(report.Checks) == 0 || report.Checks[len(report.Checks)-1].OK) {
				t.Fatalf("dishonest failure: %+v", report)
			}
		})
	}
}

func TestWorkspaceOriginInputValidationBeforeRequests(t *testing.T) {
	for _, raw := range []string{"https://user:secret@example.test", "https://example.test/path", "https://example.test?", "https://example.test#", "ftp://example.test", "https://example.test:0", "https://example.test:65536"} {
		t.Run(raw, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("invalid input made a request") }))
			defer server.Close()
			client, _ := New(server.URL)
			client.ReadOnly = true
			client.TraceFile = ""
			report, err := client.ProductSmoke(t.Context(), []byte(`{}`), "fixture", strings.Repeat("a", 40), "console", "operator", AudienceOrigins{ProviderOrigin: raw})
			if err == nil || report.FailureCode != "invalid_inputs" {
				t.Fatalf("accepted invalid origin: %+v %v", report, err)
			}
			data, _ := json.Marshal(report)
			if strings.Contains(string(data), "secret") {
				t.Fatal("origin credentials leaked")
			}
		})
	}
}

func TestAudienceOriginCanonicalHostAndPort(t *testing.T) {
	for raw, want := range map[string]string{
		"https://Partners.Example.Test.:8443/": "https://partners.example.test:8443",
		"https://[::1]:9443/":                  "https://[::1]:9443",
		"http://127.0.0.1:8080":                "http://127.0.0.1:8080",
	} {
		got, err := parseAudienceOrigin(raw)
		if err != nil || got.String() != want {
			t.Fatalf("origin=%q got=%v err=%v", raw, got, err)
		}
	}
}
