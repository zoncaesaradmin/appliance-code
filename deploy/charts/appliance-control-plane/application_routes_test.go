package chart

import (
	"fmt"
	"strings"
	"testing"
)

func compiledApplicationArgs() []string {
	return append(defaultRenderArgs(), "--set", "config.compiledApplications={synthetic-app}", "--set", "config.enabledCapabilities={base,provider-management,application-identity,application-auth,channel-integrations}", "--set", "applicationServices.providerSvc.enabled=true", "--set", "applicationServices.offeringSvc.enabled=true", "--set", "applicationServices.identity.enabled=true", "--set", "applicationServices.auth.enabled=true")
}

func applicationRoute(t *testing.T, docs []map[string]any, prefix string) map[string]any {
	t.Helper()
	for _, doc := range findByKind(docs, "IngressRoute") {
		routes, _ := at(doc, "spec", "routes").([]any)
		for _, raw := range routes {
			route := raw.(map[string]any)
			if route["match"] == "PathPrefix(`"+prefix+"`)" {
				return route
			}
		}
	}
	return nil
}

func TestCompiledApplicationPrefixesWithoutCommerceOrGeo(t *testing.T) {
	docs := renderChart(t, compiledApplicationArgs()...)
	for _, audience := range []string{"provider", "customer"} {
		route := applicationRoute(t, docs, "/api/"+audience+"/v1/applications/")
		if route == nil {
			t.Fatalf("missing %s application route", audience)
		}
		if route["priority"] != 105 {
			t.Fatal("application route loses to broad provider route", route)
		}
		services, _ := route["services"].([]any)
		if len(services) != 1 || services[0].(map[string]any)["name"] != "offering-svc" {
			t.Fatal("application prefix does not reach runtime", route)
		}
		middlewares, _ := route["middlewares"].([]any)
		if len(middlewares) != 1 {
			t.Fatal("application route must authenticate", route)
		}
		middleware := findByKindAndName(docs, "Middleware", middlewares[0].(map[string]any)["name"].(string))
		if middleware == nil {
			t.Fatal("missing application auth middleware")
		}
		if at(middleware, "spec", "forwardAuth", "trustForwardHeader") != false {
			t.Fatal("browser may forge original target/method")
		}
		address, _ := at(middleware, "spec", "forwardAuth", "address").(string)
		if !strings.HasSuffix(address, "/internal/v1/"+audience+"-auth/check") {
			t.Fatal("application route fell back to bearer auth", address)
		}
		for _, header := range []string{"Cookie", "Origin", "X-Forwarded-Method", "X-Forwarded-Uri"} {
			if !strings.Contains(fmt.Sprint(at(middleware, "spec", "forwardAuth", "authRequestHeaders")), header) {
				t.Fatal("auth request metadata missing", header)
			}
		}
		for _, header := range []string{"X-Appliance-Operator-Account-ID", "X-Appliance-Auth-Audience", "X-Appliance-Scopes", "X-Appliance-Roles", "X-Appliance-Channel-Id"} {
			if !strings.Contains(fmt.Sprint(at(middleware, "spec", "forwardAuth", "authResponseHeaders")), header) {
				t.Fatal("trusted response header missing", header)
			}
		}
	}
	identityEnv := foundationEnv(foundationContainer(t, docs, "identity"))
	if identityEnv["APPLICATION_IDENTITY_PROVIDER_ORIGIN"] == nil || identityEnv["APPLICATION_IDENTITY_PROVIDER_ORIGIN"]["value"] == "" {
		t.Fatal("generic provider mutation origin not configured")
	}
	if applicationRoute(t, docs, "/api/offering/") != nil {
		t.Fatal("foundation-only profile exposed commerce")
	}
	dep := findByKindAndName(docs, "Deployment", "offering-svc")
	containers, _ := at(dep, "spec", "template", "spec", "containers").([]any)
	if len(containers) != 1 {
		t.Fatal("foundation deployment missing")
	}
	env := fmt.Sprint(containers[0].(map[string]any)["env"])
	if strings.Contains(env, "OFFERING_SVC_GEO_URL") {
		t.Fatal("foundation requires Geo")
	}
	values, _ := containers[0].(map[string]any)["env"].([]any)
	found := false
	for _, v := range values {
		e := v.(map[string]any)
		if e["name"] == "OFFERING_SVC_COMMERCE_ENABLED" {
			found = true
			if e["value"] != "false" {
				t.Fatal("commerce enabled in foundation profile")
			}
		}
	}
	if !found {
		t.Fatal("commerce flag omitted")
	}
}

func TestCompiledApplicationPrefixesFailClosedWithoutPrerequisites(t *testing.T) {
	for _, setting := range []string{"applicationServices.identity.enabled=false", "applicationServices.auth.enabled=false", "applicationServices.providerSvc.enabled=false", "applicationServices.offeringSvc.enabled=false", "config.enabledCapabilities={base,provider-management}"} {
		t.Run(setting, func(t *testing.T) {
			docs := renderChart(t, append(compiledApplicationArgs(), "--set", setting)...)
			for _, audience := range []string{"provider", "customer"} {
				if applicationRoute(t, docs, "/api/"+audience+"/v1/applications/") != nil {
					t.Fatal("application route without prerequisite", setting)
				}
			}
		})
	}
}
