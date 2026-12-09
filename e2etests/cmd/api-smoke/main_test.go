package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIChild(t *testing.T) {
	if os.Getenv("API_SMOKE_TEST_CHILD") != "1" {
		return
	}
	var args []string
	if err := json.Unmarshal([]byte(os.Getenv("API_SMOKE_TEST_ARGS")), &args); err != nil {
		panic(err)
	}
	os.Args = append([]string{"api-smoke"}, args...)
	flag.CommandLine = flag.NewFlagSet("api-smoke", flag.ExitOnError)
	main()
	os.Exit(0)
}

func TestCLIProductAudienceFlags(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			contract := []byte(`{"openapi":"3.1.0"}`)
			var port string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.Header.Get("Authorization") != "" {
					t.Error("CLI smoke changed state or used credentials")
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api-contract-v1.json":
					_, _ = w.Write(contract)
				case "/version":
					_, _ = fmt.Fprintf(w, `{"commit":%q}`, strings.Repeat("a", 40))
				case "/api/v1/capabilities":
					_, _ = w.Write([]byte(`{"profile":"fixture","capabilities":["base","provider-management"]}`))
				case "/host-metadata.js":
					w.Header().Set("Content-Type", "application/javascript")
					_, _ = w.Write([]byte(`window.ZON_WORKSPACE_HOSTS={"provider":"partners.fixture.test","operator":"staff.fixture.test","customer":""};`))
				case "/":
					manifest := "/manifest.webmanifest"
					if r.Host == "partners.fixture.test:"+port {
						manifest = "/provider-manifest.webmanifest"
					} else if r.Host != "staff.fixture.test:"+port {
						t.Errorf("wrong login host %s", r.Host)
					}
					w.Header().Set("Content-Type", "text/html")
					_, _ = fmt.Fprintf(w, `<html><script src="/host-metadata.js"></script><link rel="manifest" href="%s"></html>`, manifest)
				case "/api/provider/v1/provider/me":
					if r.Host == "partners.fixture.test:"+port {
						w.WriteHeader(401)
					} else {
						w.WriteHeader(404)
					}
				case "/api/offering/v1/offerings":
					w.WriteHeader(404)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			endpoint, _ := url.Parse(server.URL)
			port = endpoint.Port()
			path := filepath.Join(t.TempDir(), "contract.json")
			if err := os.WriteFile(path, contract, 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"--product-smoke", "--base-url", server.URL, "--contract-file", path, "--expected-profile", "fixture", "--expected-revision", strings.Repeat("a", 40), "--connect-ip", "127.0.0.1", "--insecure"}
			if explicit {
				args = append(args, "--provider-origin", "http://partners.fixture.test:"+port, "--operator-origin", "http://staff.fixture.test:"+port)
			}
			data, _ := json.Marshal(args)
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			command := exec.Command(binary, "-test.run=^TestCLIChild$")
			command.Env = append(os.Environ(), "API_SMOKE_TEST_CHILD=1", "API_SMOKE_TEST_ARGS="+string(data), "API_CONTRACT_TRACE_FILE=", "APPLIANCE_ACCESS_TOKEN=", "APPLIANCE_OPERATOR_TOKEN=")
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("CLI: %v %s", err, output)
			}
			var report struct {
				Status, ProviderOrigin, OperatorOrigin string
				UnrunChecks                            []string
			}
			if err := json.Unmarshal(output, &report); err != nil {
				t.Fatalf("output=%s error=%v", output, err)
			}
			if report.Status != "warning" || report.ProviderOrigin != "http://partners.fixture.test:"+port || report.OperatorOrigin != "http://staff.fixture.test:"+port || len(report.UnrunChecks) != 5 {
				t.Fatalf("incomplete CLI report: %+v", report)
			}
		})
	}
}
