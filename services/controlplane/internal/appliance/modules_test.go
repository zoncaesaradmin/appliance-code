package appliance_test

import (
	"strings"
	"testing"

	"appliance-code/services/controlplane/internal/appliance"
)

func TestOfferingOperatorRoutesFollowProviderCapability(t *testing.T) {
	resolved, err := appliance.ResolveProfile("application-core")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := appliance.DevelopmentModuleCatalog()
	if err != nil {
		t.Fatal(err)
	}
	modules := appliance.ResolveModules(resolved, appliance.AlwaysEntitled{}, catalog)
	offering, ok := appliance.ModuleNamed(modules, "offering-svc")
	if !ok || offering.EntitlementKey != "provider-management" {
		t.Fatalf("operator offering routes unavailable: %+v", offering)
	}
	required := map[string]bool{
		"GET /api/v1/operator/overview":                               true,
		"GET /api/v1/operator/offering-access-requests":               true,
		"POST /api/v1/operator/offering-access-requests/{id}":         true,
		"GET /api/v1/operator/offerings":                              true,
		"PUT /api/v1/operator/offerings":                              true,
		"GET /api/v1/operator/offering-coverage/{path...}":            true,
		"PUT /api/v1/operator/offering-coverage/{path...}":            true,
		"DELETE /api/v1/operator/offering-coverage/{path...}":         true,
		"GET /api/v1/operator/advertisements":                         true,
		"POST /api/v1/operator/advertisements":                        true,
		"GET /api/v1/operator/advertisements/{advertisementID}":       true,
		"PATCH /api/v1/operator/advertisements/{advertisementID}":     true,
		"DELETE /api/v1/operator/advertisements/{advertisementID}":    true,
		"GET /api/v1/operator/advertisements/{advertisementID}/image": true,
		"PUT /api/v1/operator/advertisements/{advertisementID}/image": true,
		"GET /api/v1/operator/zonities/{zonityID}/advertisements":     true,
		"PUT /api/v1/operator/zonities/{zonityID}/advertisements":     true,
	}
	for _, route := range offering.Routes {
		key := route.Method + " " + route.ExternalPath
		if !required[key] || route.Permission != "providers.manage" || route.UpstreamPath != strings.Replace(route.ExternalPath, "/api/v1/operator/", "/api/operator/v1/", 1) {
			t.Fatalf("invalid operator offering route: %+v", route)
		}
		delete(required, key)
	}
	if len(required) != 0 {
		t.Fatalf("missing operator offering routes: %v", required)
	}
	providers, ok := appliance.ModuleNamed(modules, "provider-svc")
	providerRequired := map[string]bool{
		"GET /api/v1/operator/providers":                          true,
		"GET /api/v1/operator/providers/zonity-administrators":    true,
		"PUT /api/v1/operator/providers/zonity-administrators":    true,
		"GET /api/v1/operator/providers/unit-directory":           true,
		"PATCH /api/v1/operator/providers/unit-directory":         true,
		"GET /api/v1/operator/providers/zone-creation-requests":   true,
		"PATCH /api/v1/operator/providers/zone-creation-requests": true,
	}
	if !ok || len(providers.Routes) != len(providerRequired) {
		t.Fatalf("unexpected provider routes: %+v", providers)
	}
	for _, route := range providers.Routes {
		key := route.Method + " " + route.ExternalPath
		if !providerRequired[key] || route.Permission != "providers.manage" || route.UpstreamPath != strings.Replace(route.ExternalPath, "/api/v1/operator/", "/api/operator/v1/", 1) {
			t.Fatalf("invalid operator provider route: %+v", route)
		}
		delete(providerRequired, key)
	}
	if len(providerRequired) != 0 {
		t.Fatalf("missing operator provider routes: %v", providerRequired)
	}
}

func TestResolveModulesIncludesFilesForTraining(t *testing.T) {
	resolved, err := appliance.ResolveProfile("training")
	if err != nil {
		t.Fatalf("ResolveProfile(core): %v", err)
	}
	modules, err := appliance.DevelopmentModuleCatalog()
	if err != nil {
		t.Fatalf("DevelopmentModuleCatalog: %v", err)
	}
	modules = appliance.ResolveModules(resolved, appliance.AlwaysEntitled{}, modules)
	if len(modules) != 1 {
		t.Fatalf("ResolveModules(training) returned %d modules, want 1", len(modules))
	}
	if !appliance.ModuleEnabled(modules, appliance.ModuleNameFiles) {
		t.Fatal("training modules should include files")
	}
}

func TestResolveModulesIncludesChannelIntegrationForApplicationCore(t *testing.T) {
	resolved, err := appliance.ResolveProfile("application-core")
	if err != nil {
		t.Fatalf("ResolveProfile(application-core): %v", err)
	}
	modules, err := appliance.DevelopmentModuleCatalog()
	if err != nil {
		t.Fatalf("DevelopmentModuleCatalog: %v", err)
	}
	modules = appliance.ResolveModules(resolved, appliance.AlwaysEntitled{}, modules)
	module, ok := appliance.ModuleNamed(modules, appliance.ModuleNameChannelIntegration)
	if !ok {
		t.Fatal("application-core modules should include channel-integration")
	}
	if module.BaseURL != "http://channel-integration.ace-apps.svc.cluster.local:8080" || len(module.Routes) != 1 {
		t.Fatalf("channel-integration module = %+v", module)
	}
	route := module.Routes[0]
	if route.Method != "POST" || route.ExternalPath != "/api/v1/outreach/zonity-onboarding" || route.UpstreamPath != "/internal/v1/channel/outreach/operator" || route.Permission != "outreach.send" {
		t.Fatalf("channel-integration route = %+v", route)
	}
}

func TestResolveModulesIncludesArtifactWhenEnabled(t *testing.T) {
	resolved, err := appliance.ResolveProfile("storage-landns")
	if err != nil {
		t.Fatalf("ResolveProfile(storage-landns): %v", err)
	}
	modules, err := appliance.DevelopmentModuleCatalog()
	if err != nil {
		t.Fatalf("DevelopmentModuleCatalog: %v", err)
	}
	modules = appliance.ResolveModules(resolved, appliance.AlwaysEntitled{}, modules)
	if !appliance.ModuleEnabled(modules, appliance.ModuleNameArtifactRegistry) {
		t.Fatal("storage-landns modules should include artifact-registry")
	}
}

func TestResolveModulesIncludesDNSWhenEnabled(t *testing.T) {
	resolved, err := appliance.ResolveProfile("storage-landns")
	if err != nil {
		t.Fatalf("ResolveProfile(landns): %v", err)
	}
	modules, err := appliance.DevelopmentModuleCatalog()
	if err != nil {
		t.Fatalf("DevelopmentModuleCatalog: %v", err)
	}
	modules = appliance.ResolveModules(resolved, appliance.AlwaysEntitled{}, modules)
	if !appliance.ModuleEnabled(modules, appliance.ModuleNameLANDNS) {
		t.Fatal("landns modules should include lan-dns")
	}
}

func TestResolveModulesIncludesVideoCapabilityWithoutRuntimeModule(t *testing.T) {
	resolved, err := appliance.ResolveProfile("training")
	if err != nil {
		t.Fatalf("ResolveProfile(training): %v", err)
	}
	modules, err := appliance.DevelopmentModuleCatalog()
	if err != nil {
		t.Fatalf("DevelopmentModuleCatalog: %v", err)
	}
	modules = appliance.ResolveModules(resolved, appliance.AlwaysEntitled{}, modules)
	if !appliance.ModuleEnabled(modules, appliance.ModuleNameFiles) {
		t.Fatal("training modules should include files")
	}
	if appliance.ModuleEnabled(modules, appliance.ModuleNameInferenceRuntime) {
		t.Fatal("training profile should not include inference-runtime")
	}
	if !resolved.Capabilities.Enabled(appliance.CapabilityVideo) {
		t.Fatal("training profile should enable the video capability")
	}
	if !resolved.Capabilities.Enabled(appliance.CapabilityPlaintextHTTP) {
		t.Fatal("training profile should enable the plaintext-http capability")
	}
}

func TestResolveModulesSuppressesModuleWhenNotEntitled(t *testing.T) {
	resolved, err := appliance.ResolveProfile("training")
	if err != nil {
		t.Fatalf("ResolveProfile(core): %v", err)
	}
	modules, err := appliance.DevelopmentModuleCatalog()
	if err != nil {
		t.Fatalf("DevelopmentModuleCatalog: %v", err)
	}
	modules = appliance.ResolveModules(resolved, denyAllEntitlements{}, modules)
	if len(modules) != 0 {
		t.Fatalf("ResolveModules(core) with deny-all entitlements returned %d modules, want 0", len(modules))
	}
}

func TestResolveModulesSkipsHostAgentWithoutHostCapability(t *testing.T) {
	resolved, err := appliance.ResolveProfile("storage-landns")
	if err != nil {
		t.Fatalf("ResolveProfile(storage-landns): %v", err)
	}
	hostless := appliance.ModuleDescriptor{
		Name:                 "host-agent",
		RequiredCapabilities: []appliance.Capability{"missing"},
		BaseURL:              "http://example.invalid",
		Routes:               []appliance.ModuleRoute{{Method: "GET", ExternalPath: "/api/v1/host/info", UpstreamPath: "/internal/v1/host/info", Permission: "host.read"}},
	}
	modules := appliance.ResolveModules(resolved, appliance.AlwaysEntitled{}, []appliance.ModuleDescriptor{hostless})
	if len(modules) != 0 {
		t.Fatalf("ResolveModules with missing capability returned %d modules, want 0", len(modules))
	}
}

type denyAllEntitlements struct{}

func (denyAllEntitlements) IsEntitled(appliance.ModuleDescriptor, appliance.EntitlementContext) bool {
	return false
}

func TestInferenceRuntimeUsesSharedGateway(t *testing.T) {
	resolved, err := appliance.ResolveProfile("private-ai")
	if err != nil {
		t.Fatal(err)
	}
	if !resolved.Capabilities.Enabled(appliance.Capability("inference")) {
		t.Fatalf("unexpected capabilities: %v", resolved.Capabilities)
	}
	catalog, err := appliance.DevelopmentModuleCatalog()
	if err != nil {
		t.Fatal(err)
	}
	modules := appliance.ResolveModules(resolved, appliance.AlwaysEntitled{}, catalog)
	module, ok := appliance.ModuleNamed(modules, appliance.ModuleNameInferenceRuntime)
	if !ok || module.PrimaryCapability() != appliance.CapabilityInference {
		t.Fatalf("standard inference module = %+v", module)
	}
	if module.BaseURL != "http://inference-gateway.inference.svc.cluster.local:8080" || len(module.Routes) != 1 {
		t.Fatalf("inference gateway contract changed: %+v", module)
	}
	route := module.Routes[0]
	if route.Method != "ANY" ||
		route.ExternalPath != "/inference/{path...}" ||
		route.StripPrefix != "/inference" ||
		route.UpstreamPath != "" ||
		route.Permission != "inference.use" {
		t.Fatalf("inference OpenAI catch-all route changed: %+v", route)
	}
}
