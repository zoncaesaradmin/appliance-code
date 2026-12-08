package chart

import (
	"regexp"
	"strings"
	"testing"
)

// Evaluate the rendered fallback's Path/PathPrefix conjunctions. This is a
// focused chart-policy assertion, not a replacement for installed Traefik tests.
func uiFallbackMatches(t *testing.T, rule, path string) bool {
	t.Helper()
	matcher := regexp.MustCompile("^(!?)(Path|PathPrefix)\\(`([^`]+)`\\)$")
	allowed := true
	for _, clause := range strings.Split(rule, " && ") {
		if strings.HasPrefix(clause, "Host(`") {
			continue // Host scope is asserted separately below.
		}
		parts := matcher.FindStringSubmatch(clause)
		if parts == nil {
			t.Fatalf("unsupported UI fallback expression: %s", clause)
		}
		matches := path == parts[3]
		if parts[2] == "PathPrefix" {
			matches = strings.HasPrefix(path, parts[3])
		}
		if parts[1] == "!" {
			matches = !matches
		}
		allowed = allowed && matches
	}
	return allowed
}

func TestUIFallbackUsesNamespaceBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, host string
		args       []string
		routes     int
	}{
		{name: "LAN IP", routes: 1},
		{name: "application host", host: "app.fixture.test", routes: 1},
		{name: "plaintext", args: []string{"--set", "config.enabledCapabilities[0]=plaintext-http"}, routes: 2},
		{name: "cloudflare origin", host: "app.fixture.test", args: []string{"--set", "ingress.tlsTermination=cloudflare"}, routes: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append(defaultRenderArgs(), tc.args...)
			if tc.host != "" {
				args = append(args, "--set", "ingress.host="+tc.host)
			}
			docs := renderChart(t, args...)
			found := 0
			for _, resource := range findByKind(docs, "IngressRoute") {
				name, _ := at(resource, "metadata", "name").(string)
				if name != controlPlaneDeploymentName && name != controlPlaneDeploymentName+"-http" {
					continue
				}
				routes, _ := at(resource, "spec", "routes").([]any)
				for _, raw := range routes {
					route := raw.(map[string]any)
					services, _ := route["services"].([]any)
					if len(services) != 1 || at(services[0].(map[string]any), "name") != controlPlaneUIName {
						continue
					}
					found++
					if middleware, ok := route["middlewares"].([]any); ok && len(middleware) != 0 {
						t.Fatal("public UI assets must not require an authentication middleware")
					}
					rule := route["match"].(string)
					if tc.host != "" && !strings.HasPrefix(rule, "Host(`"+tc.host+"`) && ") {
						t.Fatalf("UI fallback lost configured host: %s", rule)
					}
					for _, path := range []string{"/", "/app/login", "/provider/login", "/operator/login", "/api-contract-v1.json", "/api-contracts/v1/common.openapi.json", "/api-contracts/v1/provider.openapi.json", "/api-contracts/v1/bundled/operator.openapi.json", "/api-docs/logo.png"} {
						if !uiFallbackMatches(t, rule, path) {
							t.Errorf("%s blocks public UI asset/document %s", name, path)
						}
					}
					for _, namespace := range []string{"api", "mcp", "ai", "inference", "video", "webui", "v2"} {
						for _, path := range []string{"/" + namespace, "/" + namespace + "/", "/" + namespace + "/unknown"} {
							if uiFallbackMatches(t, rule, path) {
								t.Errorf("%s sends reserved protocol path %s into the SPA", name, path)
							}
						}
						wantLookalike := namespace == "api"
						if uiFallbackMatches(t, rule, "/"+namespace+"-icon.png") != wantLookalike {
							t.Errorf("%s changed the lookalike-path policy for %s", name, namespace)
						}
					}
				}
			}
			if found != tc.routes {
				t.Fatalf("UI fallback routes = %d, want %d", found, tc.routes)
			}
		})
	}
}
