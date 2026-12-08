package apiverify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadOnlySmokeAndTrace(t *testing.T) {
	var calls int
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" {
			t.Error("unexpected mutation")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "secret-cookie")
		_, _ = w.Write([]byte(`{"items":[],"accessToken":"secret-token"}`))
	}))
	defer s.Close()
	c, err := New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	c.ReadOnly = true
	c.TraceFile = filepath.Join(t.TempDir(), "exchanges.jsonl")
	for _, method := range []string{"POST", "HEAD", "PUT", "PATCH", "DELETE"} {
		if _, err := c.Do(t.Context(), method, "/anything", nil, nil); err == nil {
			t.Fatalf("allowed %s", method)
		}
		r, _ := http.NewRequestWithContext(t.Context(), method, s.URL+"/anything", nil)
		if _, err := c.HTTPClient().Do(r); err == nil {
			t.Fatalf("typed SDK transport allowed %s", method)
		}
	}
	for _, path := range []string{"//elsewhere/test", "https://elsewhere/test", "/test#fragment"} {
		if _, err := c.Do(t.Context(), "GET", path, nil, nil); err == nil {
			t.Fatalf("allowed %s", path)
		}
	}
	got, err := c.Smoke(t.Context(), []Check{{Name: "catalog", Path: "/catalog?enabled=true", Status: 200, Headers: http.Header{"Authorization": []string{"Bearer secret-auth"}}}})
	if err != nil || len(got) != 1 || !got[0].OK || calls != 1 {
		t.Fatalf("smoke=%v err=%v calls=%d", got, err, calls)
	}
	data, err := os.ReadFile(c.TraceFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-auth", "secret-cookie", "secret-token"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("trace leaked credential")
		}
	}
	var exchange Exchange
	if err := json.Unmarshal(data, &exchange); err != nil {
		t.Fatal(err)
	}
	if exchange.Path != "/catalog?enabled=true" || exchange.Method != "GET" || exchange.Status != 200 {
		t.Fatal(exchange)
	}
}

func TestCredentialSanitizationPreservesWireShape(t *testing.T) {
	got := redactBody([]byte(`{"password":"private-password","code":"123456","nested":{"refreshToken":"private-refresh"},"version":9007199254740993,"error":{"code":"conflict"}}`)).(map[string]any)
	if got["password"] != strings.Repeat("x", len("private-password")) || got["code"] != "000000" || got["version"].(json.Number).String() != "9007199254740993" || got["error"].(map[string]any)["code"] != "conflict" {
		t.Fatal("sanitization changed schema shape", got)
	}
	if redactBody([]byte(`{} {}`)) != "[non-JSON body omitted]" {
		t.Fatal("invalid JSON accepted")
	}
}

func TestSmokeRejectsRedirectHTMLAndUnexpectedDenial(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		content string
	}{{"HTML", 200, "text/html"}, {"redirect", 302, "application/json"}, {"denied", 403, "application/json"}} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.content)
				w.Header().Set("Location", "https://unreachable.invalid")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{}`))
			}))
			defer s.Close()
			c, _ := New(s.URL)
			c.TraceFile = ""
			c.ReadOnly = true
			if _, err := c.Smoke(context.Background(), []Check{{Name: "required", Path: "/api", Status: 200}}); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}
