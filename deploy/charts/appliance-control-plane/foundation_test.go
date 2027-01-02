package chart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestFoundationOfferingGeoReadWiring(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, release                 string
		geo, identity, offering, want bool
	}{
		{"geo enabled", "appliance-ace-apps", true, true, true, true},
		{"provider only", "appliance-ace-apps", false, true, true, false},
		{"no identity key authority", "appliance-ace-apps", true, false, true, false},
		{"other rollout", "appliance", true, true, true, false},
		{"offering disabled", "appliance-ace-apps", true, true, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			docs := renderChartAs(t, tt.release, append(foundationArgs("ace-apps"),
				"--set", "geo.enabled="+fmt.Sprint(tt.geo),
				"--set", "applicationServices.identity.enabled="+fmt.Sprint(tt.identity),
				"--set", "applicationServices.offeringSvc.enabled="+fmt.Sprint(tt.offering),
				"--set", "database.postgres.local.image.digest=sha256:"+strings.Repeat("a", 64))...)
			deployment := findByKindAndName(docs, "Deployment", "offering-svc")
			if tt.offering {
				env := foundationEnv(foundationContainer(t, docs, "offering-svc"))
				if (env["OFFERING_SVC_GEO_URL"] != nil) != tt.want || (env["OFFERING_SVC_GEO_KEY"] != nil) != tt.want {
					t.Fatal("Geo env does not match available authenticated Geo runtime")
				}
				if tt.want {
					if env["OFFERING_SVC_GEO_URL"]["value"] != "http://geo-data-api.ace-app-geo.svc.cluster.local:8080" {
						t.Fatalf("incorrect Geo API origin: %v", env["OFFERING_SVC_GEO_URL"])
					}
					identity := foundationEnv(foundationContainer(t, docs, "identity"))
					ref := at(env["OFFERING_SVC_GEO_KEY"], "valueFrom", "secretKeyRef")
					if fmt.Sprint(ref) != fmt.Sprint(at(identity["APPLICATION_IDENTITY_INTERNAL_KEY"], "valueFrom", "secretKeyRef")) {
						t.Fatal("Geo read key must reuse the existing identity key")
					}
					if fmt.Sprint(ref) != "map[key:internal-key name:application-identity-secrets]" {
						t.Fatalf("wrong API key source: %v", ref)
					}
				}
			} else if deployment != nil {
				t.Fatal("offering disabled but deployment rendered")
			}
			policy := findByKindAndName(docs, "NetworkPolicy", "offering-svc-allow")
			if foundationAllows(policy, "egress", "ace-app-geo", "geo-data-api", 8080) != tt.want {
				t.Fatal("Geo egress rule does not match configuration")
			}
		})
	}
}

// Exercise the data-owned supported profile matrix rather than assuming commerce
// accompanies provider-management. Partial manual Helm selections must not expose
// routes without authentication; installation validates metadata prerequisites.
func TestFoundationSupportedProfileResourceGates(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(chartDir(t), "../../../metadata-bundle/base/profiles/catalog.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Profiles map[string]struct {
			Capabilities []string `yaml:"capabilities"`
		} `yaml:"profiles"`
	}
	if err := yaml.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	profiles := map[string][]string{}
	for name, profile := range catalog.Profiles {
		profiles[name] = profile.Capabilities
	}
	profiles["incomplete-commerce-only"] = []string{"base", "commerce"}
	profiles["incomplete-provider-no-identity"] = []string{"base", "provider-management"}
	profiles["commerce-identity-no-auth"] = []string{"base", "commerce", "application-identity"}
	profiles["disabled-capabilities"] = []string{"base"}
	for name, caps := range profiles {
		t.Run(name, func(t *testing.T) {
			has := func(cap string) bool {
				for _, c := range caps {
					if c == cap {
						return true
					}
				}
				return false
			}
			offering := has("commerce") || has("provider-management")
			provider := has("provider-management")
			customer := has("commerce") && has("application-identity") && has("application-auth")
			// Leave raw flags on to prove capabilities govern resource selection.
			docs := renderChart(t, append(defaultRenderArgs(),
				"--set", "config.dnsReadyURL=http://appliance-dns.dns.svc.cluster.local:8181/ready",
				"--set", "config.inferenceGatewayBaseURL=http://inference-gateway.inference.svc.cluster.local:8000",
				"--set", "config.inferenceArchitecture=amd64",
				"--set", "config.inferenceEngine=ollama",
				"--set", "config.inferenceRuntimePackage=std-llm",
				"--set", "config.enabledCapabilities={"+strings.Join(caps, ",")+"}",
				"--set", "applicationServices.offeringSvc.enabled=true",
				"--set", "applicationServices.providerSvc.enabled=true",
				"--set", "applicationServices.identity.enabled=true",
				"--set", "applicationServices.auth.enabled=true")...)
			for _, kind := range []string{"Deployment", "Service", "NetworkPolicy"} {
				resource := "offering-svc"
				if kind == "NetworkPolicy" {
					resource += "-allow"
				}
				if (findByKindAndName(docs, kind, resource) != nil) != offering {
					t.Fatalf("%s offering resource gate disagrees for %v", kind, caps)
				}
			}
			if (findByKindAndName(docs, "Secret", "provider-internal-auth") != nil) != (offering || provider) {
				t.Fatal("API secret does not match consumers")
			}
			applications := offering && provider && has("application-identity") && has("application-auth")
			middleware := findByKindAndName(docs, "Middleware", "controlplane-customer-forward-auth")
			if (middleware != nil) != (customer || applications) {
				t.Fatal("customer middleware gate disagrees with commerce and identity/auth")
			}
			route := findByKindAndName(docs, "IngressRoute", "offering-svc")
			if (route != nil) != (provider || customer) {
				t.Fatal("offering ingress route gate disagrees")
			}
			if route != nil {
				foundCustomer := false
				for _, raw := range at(route, "spec", "routes").([]any) {
					match := raw.(map[string]any)["match"].(string)
					if strings.Contains(match, "/api/offering/") {
						foundCustomer = true
					}
				}
				if foundCustomer != customer {
					t.Fatal("customer route does not match auth prerequisites")
				}
			}
		})
	}
}

func TestFoundationForwardAuthAlwaysReplacesIdentityHeaders(t *testing.T) {
	t.Parallel()
	docs := renderChart(t, append(foundationArgs("ace-apps"),
		"--set", "config.enabledCapabilities={commerce,provider-management,application-identity,application-auth}",
		"--set", "ingress.forwardAuth.responseHeaders={X-Custom-Header}")...)
	for _, name := range []string{"controlplane-forward-auth", "controlplane-provider-forward-auth", "controlplane-customer-forward-auth"} {
		middleware := findByKindAndName(docs, "Middleware", name)
		if middleware == nil {
			t.Fatalf("missing %s", name)
		}
		headers := at(middleware, "spec", "forwardAuth", "authResponseHeaders").([]any)
		for _, required := range []string{"X-Appliance-Operator-User-ID", "X-Appliance-Operator-Account-ID", "X-Appliance-Auth-Domain", "X-Appliance-Auth-Method", "X-Appliance-Auth-Audience", "X-Appliance-Roles", "X-Appliance-Scopes"} {
			count := 0
			for _, header := range headers {
				if header == required {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("%s must replace %s exactly once, got %v", name, required, headers)
			}
		}
	}
}

func foundationArgs(namespace string) []string {
	return append(defaultRenderArgs(),
		"--set", "config.enabledCapabilities={provider-management,application-identity,application-auth,channel-integrations}",
		"--set", "applicationServices.offeringSvc.enabled=true",
		"--set", "applicationServices.providerSvc.enabled=true",
		"--set", "applicationServices.identity.enabled=true",
		"--set", "applicationServices.auth.enabled=true",
		"--set", "channelIntegration.enabled=true",
		"--set", "appsNamespace.name="+namespace,
		"--set", "placement.nodeName=prime")
}

func foundationContainer(t *testing.T, docs []map[string]any, name string) map[string]any {
	t.Helper()
	d := findByKindAndName(docs, "Deployment", name)
	if d == nil {
		t.Fatalf("missing Deployment/%s", name)
	}
	return at(d, "spec", "template", "spec", "containers").([]any)[0].(map[string]any)
}

func TestChannelIntegrationSingletonDeploymentAndReadiness(t *testing.T) {
	t.Parallel()
	docs := renderChartAs(t, "appliance-ace-apps", foundationArgs("ace-apps")...)
	deployment := findByKindAndName(docs, "Deployment", "channel-integration")
	if deployment == nil {
		t.Fatal("missing channel-integration Deployment")
	}
	if replicas := at(deployment, "spec", "replicas"); replicas != 1 {
		t.Fatalf("replicas = %v, want 1", replicas)
	}
	strategy, ok := at(deployment, "spec", "strategy").(map[string]any)
	if !ok || strategy["type"] != "Recreate" {
		t.Fatalf("strategy = %v, want Recreate for the singleton resource budget", strategy)
	}
	if rollingUpdate, present := strategy["rollingUpdate"]; !present || rollingUpdate != nil {
		t.Fatal("strategy must explicitly clear the previous RollingUpdate settings on upgrade")
	}
	probe := foundationContainer(t, docs, "channel-integration")["readinessProbe"].(map[string]any)
	if probe["periodSeconds"] != 3 || probe["failureThreshold"] != 2 || probe["timeoutSeconds"] != 2 || at(probe, "httpGet", "path") != "/health/ready" {
		t.Fatalf("invalid HTTP dependency readiness policy: %v", probe)
	}
}

func TestSharedDependencyReadinessAvailability(t *testing.T) {
	for _, policy := range []struct {
		availability     string
		period, failures int
	}{{"standard", 3, 2}, {"ha", 2, 3}} {
		t.Run(policy.availability, func(t *testing.T) {
			args := append(cnpgRenderArgs(3), foundationArgs("ace-apps")...)
			docs := renderChart(t, append(args, "--set", "availability="+policy.availability)...)
			for _, name := range []string{"controlplane", "auth-service", "identity", "provider-svc", "offering-svc", "channel-integration"} {
				probe := foundationContainer(t, docs, name)["readinessProbe"].(map[string]any)
				if probe["periodSeconds"] != policy.period || probe["timeoutSeconds"] != 2 || probe["failureThreshold"] != policy.failures {
					t.Fatalf("%s has unexpected %s dependency readiness: %v", name, policy.availability, probe)
				}
			}
		})
	}
}

func foundationEnv(container map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, raw := range container["env"].([]any) {
		e := raw.(map[string]any)
		out[e["name"].(string)] = e
	}
	return out
}
func TestFoundationAPISecretsAndDurableLogs(t *testing.T) {
	t.Parallel()
	docs := renderChart(t, foundationArgs("ace-apps")...)
	if findByKindAndName(docs, "Secret", "provider-internal-auth") == nil {
		t.Fatal("missing provider API secret")
	}
	if findByKindAndName(docs, "Secret", "provider-channel-internal-auth") != nil {
		t.Fatal("obsolete channel secret")
	}
	provider := foundationEnv(foundationContainer(t, docs, "provider-svc"))
	offering := foundationEnv(foundationContainer(t, docs, "offering-svc"))
	for _, tt := range []struct {
		name, prefix string
		env          map[string]map[string]any
		uid          int
	}{
		{"provider-svc", "PROVIDER_SVC", provider, 10017}, {"offering-svc", "OFFERING_SVC", offering, 10014},
	} {
		ref := at(tt.env[tt.prefix+"_INTERNAL_AUTH"], "valueFrom", "secretKeyRef")
		if fmt.Sprint(ref) != "map[key:auth name:provider-internal-auth]" {
			t.Fatalf("%s auth ref=%v", tt.name, ref)
		}
		path := "/data/zon/logs/" + tt.name
		if tt.env[tt.prefix+"_APPLICATION_LOG_PATH"]["value"] != path+"/application.log" {
			t.Fatal("incorrect durable log environment")
		}
		d := findByKindAndName(docs, "Deployment", tt.name)
		pod := at(d, "spec", "template", "spec").(map[string]any)
		if at(pod, "securityContext", "runAsUser") != tt.uid || at(pod, "securityContext", "runAsGroup") != tt.uid {
			t.Fatal("numeric identity changed")
		}
		if at(pod, "nodeSelector", "kubernetes.io/hostname") != "prime" {
			t.Fatal("host log path not pinned to prime")
		}
		volumes := pod["volumes"].([]any)
		if tt.name == "provider-svc" && (len(volumes) != 1 || at(volumes[0].(map[string]any), "hostPath", "path") != path || at(volumes[0].(map[string]any), "hostPath", "type") != "Directory") {
			t.Fatal("service log must mount prepared service-only host directory")
		}
		mounts := foundationContainer(t, docs, tt.name)["volumeMounts"].([]any)
		if tt.name == "provider-svc" && (len(mounts) != 1 || mounts[0].(map[string]any)["mountPath"] != path) {
			t.Fatal("service may mount only its own log directory")
		}
		if tt.name == "offering-svc" {
			if len(volumes) != 2 || at(volumes[0].(map[string]any), "configMap", "name") != "approval-policy" || at(volumes[1].(map[string]any), "hostPath", "path") != path {
				t.Fatal("offering service must mount approval policy and its prepared log directory")
			}
			if len(mounts) != 2 || mounts[0].(map[string]any)["mountPath"] != "/etc/zon/approval-policy" || mounts[1].(map[string]any)["mountPath"] != path {
				t.Fatal("offering service must mount approval policy read-only and its own log directory")
			}
		}
	}
	policy := findByKindAndName(docs, "ConfigMap", "approval-policy")
	if policy == nil || !strings.Contains(fmt.Sprint(at(policy, "data", "approval-policy.json")), "offering-participation") || !strings.Contains(fmt.Sprint(at(policy, "data", "approval-policy.json")), "zone-membership") {
		t.Fatal("approval policy ConfigMap is missing workflow defaults")
	}
	for _, name := range []string{"identity", "offering-svc"} {
		env := foundationEnv(foundationContainer(t, docs, name))
		key := "ZON_APPROVAL_POLICY_PATH"
		if env[key] == nil || env[key]["value"] != "/etc/zon/approval-policy/approval-policy.json" {
			t.Fatalf("%s approval policy path=%v", name, env[key])
		}
	}
	if offering["OFFERING_SVC_PROVIDER_URL"]["value"] != "http://provider-svc.ace-apps.svc.cluster.local:8080" {
		t.Fatalf("provider URL=%v", offering["OFFERING_SVC_PROVIDER_URL"])
	}
	channel := foundationEnv(foundationContainer(t, docs, "channel-integration"))
	for key := range channel {
		if strings.Contains(key, "PROVIDER_SERVICE") {
			t.Fatalf("obsolete channel provider env: %s", key)
		}
	}
	auth := foundationEnv(foundationContainer(t, docs, "auth-service"))
	if auth["AUTH_SERVICE_PROVIDER_DELIVERY_CHANNELS"] == nil {
		t.Fatal("provider OTP channels were removed")
	}
}
func TestApprovalPolicyChangeRollsConsumers(t *testing.T) {
	t.Parallel()
	defaults := renderChart(t, foundationArgs("ace-apps")...)
	changed := renderChart(t, append(foundationArgs("ace-apps"), "--set", "approvalPolicy.workflows.unit-membership=manual")...)
	for _, name := range []string{"identity", "offering-svc"} {
		oldDeployment := findByKindAndName(defaults, "Deployment", name)
		newDeployment := findByKindAndName(changed, "Deployment", name)
		oldChecksum, _ := at(oldDeployment, "spec", "template", "metadata", "annotations", "checksum/approval-policy").(string)
		newChecksum, _ := at(newDeployment, "spec", "template", "metadata", "annotations", "checksum/approval-policy").(string)
		if len(oldChecksum) != 64 || len(newChecksum) != 64 || oldChecksum == newChecksum {
			t.Fatalf("%s did not change approval policy checksum: %q -> %q", name, oldChecksum, newChecksum)
		}
	}
}

func TestFoundationCustomerForwardAuthAndLANRoutes(t *testing.T) {
	t.Parallel()
	docs := renderChart(t, append(foundationArgs("ace-apps"),
		"--set", "config.enabledCapabilities={commerce,provider-management,application-identity,application-auth,channel-integrations}")...)
	middleware := findByKindAndName(docs, "Middleware", "controlplane-customer-forward-auth")
	if middleware == nil {
		t.Fatal("customer middleware missing")
	}
	auth := at(middleware, "spec", "forwardAuth").(map[string]any)
	if auth["address"] != "http://identity.ace-apps.svc.cluster.local:8080/internal/v1/customer-auth/check" {
		t.Fatalf("incorrect customer auth target: %v", auth["address"])
	}
	if auth["trustForwardHeader"] != false || auth["forwardBody"] != nil || auth["maxBodySize"] != nil {
		t.Fatal("customer auth must reconstruct method/URI without unsupported body forwarding")
	}
	headers := fmt.Sprint(auth["authResponseHeaders"])
	for _, h := range []string{"X-Appliance-Operator-User-ID", "X-Appliance-Operator-Account-ID", "X-Appliance-Auth-Audience"} {
		if !strings.Contains(headers, h) {
			t.Fatalf("missing trusted %s", h)
		}
	}
	if strings.Contains(fmt.Sprint(auth["authRequestHeaders"]), "Authorization") {
		t.Fatal("customer auth must not accept appliance bearer auth")
	}
	route := findByKindAndName(docs, "IngressRoute", "offering-svc")
	matches := map[string]map[string]any{}
	for _, raw := range at(route, "spec", "routes").([]any) {
		r := raw.(map[string]any)
		matches[r["match"].(string)] = r
	}
	customer := matches["PathPrefix(`/api/offering/`)"]
	provider := matches["PathPrefix(`/api/provider/v1/offering/`)"]
	if customer == nil || provider == nil {
		t.Fatal("host-independent LAN routes missing")
	}
	if at(customer["middlewares"].([]any)[0].(map[string]any), "name") != "controlplane-customer-forward-auth" {
		t.Fatal("customer uses wrong audience")
	}
	if at(provider["middlewares"].([]any)[0].(map[string]any), "name") != "controlplane-provider-forward-auth" {
		t.Fatal("provider auth boundary changed")
	}
}

func foundationAllows(policy map[string]any, direction, namespace, name string, port int) bool {
	key := "to"
	if direction == "ingress" {
		key = "from"
	}
	rules, _ := at(policy, "spec", direction).([]any)
	for _, raw := range rules {
		rule := raw.(map[string]any)
		hasPort := false
		for _, p := range rule["ports"].([]any) {
			v := p.(map[string]any)
			if v["port"] == port && v["protocol"] == "TCP" {
				hasPort = true
			}
		}
		if !hasPort {
			continue
		}
		peers, _ := rule[key].([]any)
		for _, p := range peers {
			peer := p.(map[string]any)
			if at(peer, "podSelector", "matchLabels", "app.kubernetes.io/name") != name {
				continue
			}
			ns, _ := at(peer, "namespaceSelector", "matchLabels", "kubernetes.io/metadata.name").(string)
			if ns == "" {
				ns, _ = at(policy, "metadata", "namespace").(string)
			}
			if ns == namespace {
				return true
			}
		}
	}
	return false
}
func TestFoundationNetworkPolicyContract(t *testing.T) {
	t.Parallel()
	for _, ns := range []string{"", "ace-apps"} {
		t.Run("apps_namespace_"+ns, func(t *testing.T) {
			docs := renderChart(t, foundationArgs(ns)...)
			appsNS := ns
			if appsNS == "" {
				appsNS = "appliance"
			}
			cp := findByKindAndName(docs, "NetworkPolicy", "controlplane-allow")
			offering := findByKindAndName(docs, "NetworkPolicy", "offering-svc-allow")
			provider := findByKindAndName(docs, "NetworkPolicy", "provider-svc-allow")
			channel := findByKindAndName(docs, "NetworkPolicy", "channel-integration-allow")
			if offering == nil || provider == nil || channel == nil {
				t.Fatal("foundation network policies missing without commerce capability")
			}
			if !foundationAllows(cp, "egress", appsNS, "offering-svc", 8080) || !foundationAllows(offering, "ingress", "appliance", "controlplane", 8080) {
				t.Fatal("operator proxy blocked")
			}
			if !foundationAllows(cp, "egress", appsNS, "provider-svc", 8080) || !foundationAllows(provider, "ingress", "appliance", "controlplane", 8080) {
				t.Fatal("operator provider administration blocked")
			}
			if !foundationAllows(offering, "egress", appsNS, "provider-svc", 8080) || !foundationAllows(provider, "ingress", appsNS, "offering-svc", 8080) {
				t.Fatal("provider directory blocked")
			}
			if foundationAllows(channel, "egress", appsNS, "provider-svc", 8080) || foundationAllows(provider, "ingress", appsNS, "channel-integration", 8080) {
				t.Fatal("obsolete channel-to-provider API allowed")
			}
			for _, p := range []map[string]any{offering, provider} {
				for _, raw := range at(p, "spec", "egress").([]any) {
					for _, peer := range raw.(map[string]any)["to"].([]any) {
						if peer.(map[string]any)["ipBlock"] != nil {
							t.Fatal("foundation services may not have internet egress")
						}
					}
				}
			}
		})
	}
}

func TestFoundationCustomerAccessTransportAndOTPComposition(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, caps string
		geo        bool
	}{
		{"application services without Geo", "base,channel-integrations,application-auth,application-identity,provider-management", false},
		{"application-core", "base,commerce,channel-integrations,application-auth,application-identity,provider-management,geo-data-api", true},
		{"billing without commerce", "base,channel-integrations,application-auth,application-identity,provider-management,geo-data-api", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			docs := renderChartAs(t, "appliance-ace-apps", append(foundationArgs("ace-apps"),
				"--set", "config.enabledCapabilities={"+tt.caps+"}", "--set", "applicationServices.auth.deliveryMode=event",
				"--set-json", "miniApps="+billsDescriptor(),
				"--set", "geo.enabled="+fmt.Sprint(tt.geo), "--set", "database.postgres.local.image.digest=sha256:"+strings.Repeat("a", 64))...)
			offering := foundationEnv(foundationContainer(t, docs, "offering-svc"))
			if offering["OFFERING_SVC_IDENTITY_URL"]["value"] != "http://identity.ace-apps.svc.cluster.local:8080" {
				t.Fatal("wrong identity origin")
			}
			if fmt.Sprint(at(offering["OFFERING_SVC_IDENTITY_KEY"], "valueFrom", "secretKeyRef")) != "map[key:internal-key name:application-identity-secrets]" {
				t.Fatal("identity credential differs from identity's base64 internal key")
			}
			if (offering["OFFERING_SVC_GEO_URL"] != nil) != tt.geo {
				t.Fatal("Geo client configuration does not match the deployed Geo workload")
			}
			offeringPolicy := findByKindAndName(docs, "NetworkPolicy", "offering-svc-allow")
			identityPolicy := findByKindAndName(docs, "NetworkPolicy", "identity-allow")
			if !foundationAllows(offeringPolicy, "egress", "ace-apps", "identity", 8080) || !foundationAllows(identityPolicy, "ingress", "ace-apps", "offering-svc", 8080) {
				t.Fatal("customer admission API blocked")
			}
			if findByKindAndName(docs, "Deployment", "channel-integration") == nil {
				t.Fatal("default event mode missing OTP delivery consumer")
			}
			auth := foundationEnv(foundationContainer(t, docs, "auth-service"))
			if auth["AUTH_SERVICE_OTP_DELIVERY_MODE"]["value"] != "event" {
				t.Fatal("default event delivery changed")
			}
			for _, raw := range docs {
				if raw["kind"] != "IngressRoute" {
					continue
				}
				routes := fmt.Sprint(at(raw, "spec", "routes"))
				if strings.Contains(routes, "/internal/v1/customer-access/") || strings.Contains(routes, "/internal/v1/member-roster") {
					t.Fatal("private identity API exposed to browser")
				}
			}
			local := renderChart(t, append(foundationArgs("ace-apps"), "--set", "config.enabledCapabilities={"+tt.caps+"}", "--set", "applicationServices.auth.deliveryMode=local")...)
			localAuth := foundationEnv(foundationContainer(t, local, "auth-service"))
			if localAuth["AUTH_SERVICE_OTP_DELIVERY_MODE"]["value"] != "local" {
				t.Fatal("explicit local code bootstrap changed")
			}
		})
	}
}
