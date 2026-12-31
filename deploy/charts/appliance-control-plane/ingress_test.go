package chart

import (
	"fmt"
	"reflect"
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

func TestIngressFailoverPolicyFollowsBackendReplicas(t *testing.T) {
	t.Parallel()
	bills := strings.Replace(billsDescriptor(), "0.1.0", "0.1.22", 1)
	water := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(billsDescriptor(), "bills", "water-can"), "Bills", "Water Can"), "12003", "12004")
	apps := strings.TrimSuffix(bills, "]") + "," + strings.TrimPrefix(water, "[")
	common := append(foundationArgs("ace-apps"),
		"--set", "config.enabledCapabilities={provider-management,application-identity,application-auth,customer-offering,channel-integrations}",
		"--set", "ingress.tlsTermination=cloudflare,ui.operatorHost=operator.fixture.test,applicationServices.providerSvc.ingress.host=provider.fixture.test",
		"--set-json", "miniApps="+apps)
	single := renderChart(t, common...)
	haArgs := append(cnpgRenderArgs(3), common...)
	haArgs = append(haArgs, "--set", "placement.replicaNodes={prime,peer-a,peer-b},blobStorage.distributed=true,messaging.replicas=3,applicationServices.auth.deliveryMode=event,miniAppReplicas=2,workloads.controlplane.replicas=2,workloads.ui-server.replicas=2,workloads.application-identity.replicas=2,workloads.auth-service.replicas=2,workloads.offering-svc.replicas=2,workloads.provider-svc.replicas=2,workloads.channel-integration.replicas=2")
	ha := renderChart(t, haArgs...)
	const retryName = "controlplane-read-retry"
	const fastRetryName = "controlplane-fast-read-retry"
	const fastTransportName = "controlplane-fast-read"
	if findByKindAndName(single, "Middleware", retryName) != nil || findByKindAndName(single, "Middleware", fastRetryName) != nil || findByKindAndName(single, "ServersTransport", fastTransportName) != nil {
		t.Fatal("singleton backend should not create read-retry middleware")
	}
	middleware := findByKindAndName(ha, "Middleware", retryName)
	if at(middleware, "spec", "retry", "attempts") != 3 || at(middleware, "spec", "retry", "timeout") != "6s" || at(middleware, "spec", "retry", "retryNonIdempotentMethod") != false {
		t.Fatalf("missing bounded retry policy: %v", middleware)
	}
	fastMiddleware := findByKindAndName(ha, "Middleware", fastRetryName)
	if at(fastMiddleware, "spec", "retry", "attempts") != 3 || at(fastMiddleware, "spec", "retry", "timeout") != "2500ms" || at(fastMiddleware, "spec", "retry", "retryNonIdempotentMethod") != false || !reflect.DeepEqual(at(fastMiddleware, "spec", "retry", "status"), []any{"504"}) {
		t.Fatalf("missing bounded fast read retry policy: %v", fastMiddleware)
	}
	transport := findByKindAndName(ha, "ServersTransport", fastTransportName)
	if at(transport, "spec", "forwardingTimeouts", "dialTimeout") != "750ms" || at(transport, "spec", "forwardingTimeouts", "responseHeaderTimeout") != "1s" {
		t.Fatalf("missing fast read transport: %v", transport)
	}
	fastTransportRef := fmt.Sprintf("%s-%s@kubernetescrd", at(transport, "metadata", "namespace"), fastTransportName)
	routesByMatch := func(doc map[string]any) map[string]map[string]any {
		result := map[string]map[string]any{}
		for _, raw := range at(doc, "spec", "routes").([]any) {
			r := raw.(map[string]any)
			result[r["match"].(string)] = r
		}
		return result
	}
	middlewareList := func(r map[string]any) []any {
		m, _ := r["middlewares"].([]any)
		return m
	}
	checkPassive := func(r map[string]any, want bool) {
		t.Helper()
		for _, svc := range r["services"].([]any) {
			policy := at(svc.(map[string]any), "passiveHealthCheck")
			if want {
				if at(svc.(map[string]any), "passiveHealthCheck", "failureWindow") != "10s" || at(svc.(map[string]any), "passiveHealthCheck", "maxFailedAttempts") != 2 {
					t.Fatalf("missing passive health policy: %v", svc)
				}
			} else if policy != nil {
				t.Fatalf("singleton route has passive health policy: %v", svc)
			}
		}
	}
	const readMethods = "(Method(`GET`) || Method(`HEAD`))"
	seen := map[string]bool{}
	for _, doc := range findByKind(single, "IngressRoute") {
		name := at(doc, "metadata", "name").(string)
		updated := findByKindAndName(ha, "IngressRoute", name)
		if updated == nil {
			t.Fatalf("HA lost ingress %s", name)
		}
		baseline := routesByMatch(doc)
		next := routesByMatch(updated)
		for match, original := range baseline {
			checkPassive(original, false)
			got := next[match]
			if got == nil {
				t.Fatalf("HA lost original route %s/%s", name, match)
			}
			checkPassive(got, true)
			if !strings.Contains(match, readMethods) && !reflect.DeepEqual(middlewareList(original), middlewareList(got)) {
				t.Fatalf("original write route middleware changed: %s/%s", name, match)
			}
		}
		for match, route := range next {
			mw := middlewareList(route)
			var lastMiddleware any
			if len(mw) > 0 {
				lastMiddleware = at(mw[len(mw)-1].(map[string]any), "name")
			}
			fastRead := lastMiddleware == fastRetryName
			for _, raw := range route["services"].([]any) {
				svc := raw.(map[string]any)
				ref := at(svc, "serversTransport")
				if fastRead && ref != fastTransportRef || !fastRead && ref != nil {
					t.Fatalf("incorrect fast transport scope on %s/%s: %v", name, match, svc)
				}
			}
			if lastMiddleware != retryName && !fastRead {
				continue
			}
			if !strings.Contains(match, readMethods) {
				t.Fatalf("retry on non-read route %s/%s", name, match)
			}
			var original map[string]any
			for originalMatch, candidate := range baseline {
				if originalMatch == match || strings.HasPrefix(match, "("+originalMatch+") && "+readMethods) {
					original = candidate
					break
				}
			}
			if original == nil {
				t.Fatalf("read route has no original authorization chain: %s", match)
			}
			if fmt.Sprint(middlewareList(original)) != fmt.Sprint(mw[:len(mw)-1]) {
				t.Fatalf("retry changed existing middleware order: %s", match)
			}
			if strings.Contains(match, "PathPrefix(`/api/v1`)") && !strings.Contains(match, "Path(`/api/v1/auth/session`)") {
				t.Fatalf("retry must not cover generic controlplane writes/transfers: %s", match)
			}
			allowedFastRead := strings.Contains(match, "Path(`/api/v1/auth/session`)") || strings.Contains(match, "/mini-apps/") || strings.Contains(match, "PathPrefix(`/`)") || strings.Contains(match, "PathPrefix(`/provider`)")
			if fastRead != allowedFastRead {
				t.Fatalf("incorrect fast read retry scope: %s/%s", name, match)
			}
			checkPassive(route, true)
			seen[name] = true
		}
	}
	for _, name := range []string{"controlplane", "controlplane-http", "controlplane-operator-ui", "controlplane-provider-ui", "provider-svc", "offering-svc", "identity-work", "mini-app-bills", "mini-app-water-can"} {
		if !seen[name] {
			t.Fatalf("expected read retry on HA route %s", name)
		}
	}
	if seen["channel-integration"] {
		t.Fatal("webhooks must not be replayed")
	}
}
