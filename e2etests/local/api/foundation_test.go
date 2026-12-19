//go:build integration

package api_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"appliance-code/e2etests/apiverify"
	"appliance-code/sdk/golang/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// This is the real upstream HTTP boundary. Trusted headers are fixture inputs;
// Traefik, ForwardAuth and public-to-upstream routing are NOT simulated here.
func TestFoundationHTTP(t *testing.T) {
	t.Run("manual-policy", func(t *testing.T) { foundationHTTP(t, true) })
	t.Run("default-auto-policy", func(t *testing.T) { foundationHTTP(t, false) })
}

func foundationHTTP(t *testing.T, manual bool) {
	cluster := testdb.Start(t)
	providerDB := cluster.Open(t, "")
	offeringDB := cluster.Open(t, "")
	provider := startService(t, "provider-svc", "PROVIDER_SVC", providerDB, map[string]string{"PROVIDER_SVC_INTERNAL_AUTH": strings.Repeat("f", 48)})
	settings := map[string]string{"OFFERING_SVC_PROVIDER_URL": provider, "OFFERING_SVC_INTERNAL_AUTH": strings.Repeat("f", 48)}
	if manual {
		policy := filepath.Join(t.TempDir(), "approval-policy.json")
		if err := os.WriteFile(policy, []byte(`{"workflows":{"offering-participation":"manual"}}`), 0600); err != nil {
			t.Fatal(err)
		}
		settings["ZON_APPROVAL_POLICY_PATH"] = policy
	}
	offering := startService(t, "offering-svc", "OFFERING_SVC", offeringDB, settings)
	p, _ := apiverify.New(provider)
	o, _ := apiverify.New(offering)
	actor := "11111111111111111111111111111111"
	headers := func(audience, user string) http.Header {
		return http.Header{"X-Appliance-Operator-User-Id": {user}, "X-Appliance-Operator-Account-Id": {"operator-fixture"}, "X-Appliance-Auth-Audience": {audience}, "X-Appliance-Scopes": {"providers.manage"}}
	}
	ph := headers("provider", actor)
	ph.Set("Origin", "https://provider.example.test")
	oh := headers("operator", "22222222222222222222222222222222")
	call := func(c *apiverify.Client, method, path string, h http.Header, body any, want int) map[string]any {
		t.Helper()
		r, err := c.Do(t.Context(), method, path, h, body)
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != want {
			t.Fatalf("%s %s status=%d want=%d body=%s", method, path, r.Status, want, r.Body)
		}
		var value map[string]any
		if err := json.Unmarshal(r.Body, &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	root := "/api/provider/v1/provider"
	call(p, "POST", root+"/providers", headers("appliance", actor), map[string]any{"name": "Fixture business"}, 403)
	created := call(p, "POST", root+"/providers", ph, map[string]any{"name": "Fixture business"}, 201)
	id, ok := created["id"].(string)
	if !ok || id == "" {
		t.Fatal("missing provider id")
	}
	resource := root + "/providers/" + id
	call(p, "GET", root+"/me", ph, nil, 200)
	call(p, "GET", "/internal/v1/provider-statistics?operator_account_id=operator-fixture", nil, nil, 403)
	call(p, "GET", "/internal/v1/provider-statistics?operator_account_id=operator-fixture", http.Header{"X-Appliance-Internal-Auth": {strings.Repeat("f", 48)}}, nil, 200)
	call(p, "PATCH", resource, ph, map[string]any{"description": "Updated through HTTP"}, 200)
	call(p, "GET", resource, headers("provider", "33333333333333333333333333333333"), nil, 404)
	call(p, "POST", resource+"/users", ph, map[string]any{"user_id": "33333333333333333333333333333333", "role": "provider-viewer"}, 201)
	call(p, "GET", resource+"/users", ph, nil, 200)
	call(p, "PATCH", resource, headers("provider", "33333333333333333333333333333333"), map[string]any{"name": "Forbidden"}, 403)
	call(p, "POST", resource+"/users", ph, map[string]any{"user_id": actor, "role": "provider-viewer"}, 409)
	call(p, "GET", root+"/tools", ph, nil, 200)
	call(p, "PATCH", resource+"/tools/service-planning", ph, map[string]any{"enabled": true}, 200)
	tools := call(p, "GET", resource+"/tools", ph, nil, 200)
	found := false
	for _, raw := range tools["tools"].([]any) {
		item := raw.(map[string]any)
		if item["tool_id"] == "service-planning" && item["enabled"] == true {
			found = true
		}
	}
	if !found {
		t.Fatal("enabled preference not persisted")
	}
	call(p, "PATCH", resource+"/tools/unknown", ph, map[string]any{"enabled": true}, 400)
	catPath := "/api/operator/v1/offerings"
	catalog := call(o, "GET", catPath, oh, nil, 200)
	items, ok := catalog["offerings"].([]any)
	if !ok || len(items) == 0 {
		t.Fatal("catalog empty")
	}
	updates := make([]map[string]any, 0, len(items))
	const slug = "water-can" // The fixture profile is an external provider.
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["enabled"] != false {
			t.Fatal("catalog default enabled")
		}
		updates = append(updates, map[string]any{"slug": item["slug"], "version": item["version"], "enabled": item["slug"] == slug})
	}
	call(o, "PUT", catPath, oh, map[string]any{"offerings": updates}, 200)
	call(o, "PUT", catPath, oh, map[string]any{"offerings": updates}, 409)
	call(o, "GET", "/api/operator/v1/overview", ph, nil, 403)
	overview := call(o, "GET", "/api/operator/v1/overview", oh, nil, 200)
	if overview["provider_count"] != float64(1) || overview["enabled_offering_count"] != float64(1) {
		t.Fatalf("overview = %+v", overview)
	}
	call(o, "GET", "/api/provider/v1/offering/operator-offerings?provider_id="+id, ph, nil, 200)
	requestPath := "/api/provider/v1/offering/operator-offerings/" + slug + "/request"
	request := call(o, "POST", requestPath, ph, map[string]any{"provider_id": id, "reason": "Fixture request"}, 201)
	requestID := request["id"].(string)
	decisionPath := "/api/operator/v1/offering-access-requests/" + requestID
	call(o, "GET", "/api/operator/v1/offering-access-requests", oh, nil, 200)
	call(o, "POST", decisionPath, oh, map[string]any{"status": "approved", "version": 999}, 409)
	decision := map[string]any{"status": "approved", "version": request["version"], "reason": "Fixture approved"}
	if manual {
		if request["status"] != "pending" || request["enabled"] != false {
			t.Fatal("manual policy bypassed operator review")
		}
		call(o, "POST", decisionPath, oh, decision, 200)
		call(o, "POST", decisionPath, oh, decision, 200)
	} else {
		if request["status"] != "approved" || request["enabled"] != true {
			t.Fatal("default policy did not approve and enable atomically")
		}
		call(o, "POST", decisionPath, oh, decision, 409)
	}
	access := "/api/provider/v1/offering/offering-access/" + id
	approved := call(o, "GET", access, ph, nil, 200)
	if len(approved["requests"].([]any)) != 1 {
		t.Fatal("approved access missing")
	}
	call(o, "PATCH", access+"/"+slug, ph, map[string]any{"enabled": false}, 200)
	call(o, "PATCH", access+"/"+slug, ph, map[string]any{"enabled": true}, 200)
	wrong := oh.Clone()
	wrong.Set("X-Appliance-Operator-Account-ID", "different-account")
	call(o, "POST", decisionPath, wrong, decision, 404)
}

func privateDSN(t *testing.T, db *sql.DB) string {
	t.Helper()
	var socket, schema string
	if err := db.QueryRowContext(t.Context(), `SELECT current_setting('unix_socket_directories'), current_schema()`).Scan(&socket, &schema); err != nil {
		t.Fatal(err)
	}
	return "host=" + socket + " user=postgres dbname=postgres sslmode=disable search_path=" + schema
}

func startService(t *testing.T, name, prefix string, db *sql.DB, extra map[string]string) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	logs := filepath.Join(dir, "logs")
	if err := os.Mkdir(logs, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(logs, os.ModeSetgid|0755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, name)
	build := exec.CommandContext(t.Context(), "go", "build", "-mod=vendor", "-o", binary, "./cmd/"+name)
	build.Dir = filepath.Join(root, "services", name)
	build.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	if data, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", name, err, data)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	logFile, err := os.OpenFile(filepath.Join(dir, "process.log"), os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logFile.Close() })
	command := exec.Command(binary)
	// Never let a developer's runtime DB, policy file, or service URL enter a
	// fixture process. Only these test-generated product settings are used.
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "APPLIANCE_") || strings.HasPrefix(name, "ZON_") || strings.HasPrefix(name, "PROVIDER_SVC_") || strings.HasPrefix(name, "OFFERING_SVC_") || strings.HasPrefix(name, "AUTH_SERVICE_") || strings.HasPrefix(name, "APPLICATION_IDENTITY_") {
			continue
		}
		command.Env = append(command.Env, entry)
	}
	command.Env = append(command.Env, prefix+"_DATABASE_URL="+privateDSN(t, db), prefix+"_LISTEN_ADDR="+addr, prefix+"_APPLICATION_LOG_PATH="+filepath.Join(logs, "application.log"))
	for k, v := range extra {
		command.Env = append(command.Env, k+"="+v)
	}
	command.Stdout = logFile
	command.Stderr = logFile
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = command.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = command.Process.Signal(os.Interrupt)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = command.Process.Kill()
			<-done
		}
		if t.Failed() {
			if data, err := os.ReadFile(logFile.Name()); err == nil {
				if len(data) > 16384 {
					data = data[len(data)-16384:]
				}
				t.Logf("%s fixture diagnostics:\n%s", name, data)
			}
		}
	})
	client := &http.Client{Timeout: time.Second}
	origin := "http://" + addr
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			t.Fatalf("%s exited before ready; inspect %s", name, logFile.Name())
		case <-deadline.C:
			t.Fatalf("%s readiness timed out; inspect %s", name, logFile.Name())
		case <-ticker.C:
			req, _ := http.NewRequestWithContext(context.Background(), "GET", origin+"/health/ready", nil)
			res, err := client.Do(req)
			if err == nil {
				_ = res.Body.Close()
				if res.StatusCode == 200 {
					return origin
				}
			}
		}
	}
}
