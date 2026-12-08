package testdb

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTraceHTTP(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			path := ""
			if enabled {
				path = filepath.Join(t.TempDir(), "exchanges.ndjson")
			}
			t.Setenv("API_CONTRACT_TRACE_FILE", path)
			const input = `{"enabled":true,"token":"fixture-secret"}`
			r := httptest.NewRequest("PATCH", "/api/provider/test?enabled=true", strings.NewReader(input))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer credential")
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, err := io.ReadAll(r.Body)
				if err != nil || string(got) != input {
					t.Fatalf("changed request body: %s %v", got, err)
				}
				w.Header().Set("Content-Type", "application/problem+json")
				w.Header().Set("Set-Cookie", "private-cookie")
				w.WriteHeader(409)
				_, _ = io.WriteString(w, `{"status":409,"code":"version_conflict","secret":"response-secret"}`)
			})
			w := TraceHTTP(t, h, r)
			if w.Code != 409 || !strings.Contains(w.Body.String(), "response-secret") {
				t.Fatal("changed actual response")
			}
			if !enabled {
				return
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"fixture-secret", "response-secret", "credential", "private-cookie"} {
				if strings.Contains(string(data), secret) {
					t.Fatalf("leaked %s", secret)
				}
			}
			var exchange struct {
				Method, Path                    string
				Status                          int
				RequestHeaders, ResponseHeaders http.Header
				RequestBody, ResponseBody       map[string]any
			}
			if err := json.Unmarshal(data, &exchange); err != nil {
				t.Fatal(err)
			}
			if exchange.Method != "PATCH" || exchange.Path != "/api/provider/test?enabled=true" || exchange.Status != 409 || exchange.ResponseBody["code"] != "version_conflict" || len(exchange.ResponseHeaders["Content-Type"]) != 1 || exchange.RequestBody["enabled"] != true {
				t.Fatalf("invalid exchange: %+v", exchange)
			}
		})
	}
}
