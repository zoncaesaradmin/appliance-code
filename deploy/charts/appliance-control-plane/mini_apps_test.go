package chart

import (
	"fmt"
	"strings"
	"testing"
)

func TestFreshMiniAppComposition(t *testing.T) {
	t.Parallel()
	const name = "mini-app-pilot-fixture"
	const workload = "pilot-fixture"
	const volumeName = name + "-data-ace-apps-mini"
	image := "registry.local/" + name + "@sha256:" + strings.Repeat("a", 64)
	descriptor := fmt.Sprintf(`[{"apiVersion":"zon.app/v1","id":"pilot-fixture","version":"0.1.0","title":"Pilot fixture","audiences":["customer","provider"],"runAsUser":12001,"storage":"stateless","replicaSafe":true,"imageReference":%q}]`, image)
	for _, tc := range []struct {
		name, capabilities string
		selected, active   bool
	}{
		{"with commerce", "commerce,provider-management,application-identity,application-auth", true, true},
		{"without commerce", "provider-management,application-identity,application-auth", true, true},
		{"omitted", "commerce,provider-management,application-identity,application-auth", false, false},
		{"core", "base", true, false},
		{"without application auth", "provider-management,application-identity", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			apps := "[]"
			if tc.selected {
				apps = descriptor
			}
			docs := renderChart(t, append(foundationArgs("ace-apps"),
				"--set", "config.enabledCapabilities={"+tc.capabilities+"}",
				"--set-json", "miniApps="+apps)...)
			cfg := findByKindAndName(docs, "ConfigMap", "ui-server-config")
			metadata := at(cfg, "data", "APPLIANCE_UI_MINI_APPS").(string)
			if strings.Contains(metadata, "pilot-fixture") != tc.active || strings.Contains(metadata, "imageReference") {
				t.Fatalf("unexpected workspace metadata %s", metadata)
			}
			offering := findByKindAndName(docs, "IngressRoute", "offering-svc")
			if strings.Contains(fmt.Sprint(at(offering, "spec", "routes")), "/applications/") {
				t.Fatal("offering service must leave app routes to the selected workloads")
			}
			for _, kind := range []string{"Service", "NetworkPolicy", "IngressRoute"} {
				resource := findByKindAndName(docs, kind, name)
				if (resource != nil) != tc.active {
					t.Fatalf("%s presence disagrees with the signed selection and profile", kind)
				}
				if tc.active && at(resource, "metadata", "namespace") != "ace-apps-mini" {
					t.Fatalf("%s must live in ace-apps-mini", kind)
				}
			}
			deployment := findByKindAndName(docs, "Deployment", workload)
			if (deployment != nil) != tc.active || findByKindAndName(docs, "Deployment", name) != nil {
				t.Fatal("the deployment must use the app ID as the pod prefix")
			}
			if findByKindAndName(docs, "PersistentVolume", volumeName) != nil ||
				findByKindAndName(docs, "PersistentVolumeClaim", name) != nil {
				t.Fatal("Zonapps must not attach local persistent volumes")
			}
			if !tc.active {
				return
			}
			container := foundationContainer(t, docs, workload)
			if container["image"] != image || container["imagePullPolicy"] != "Never" {
				t.Fatal("fresh workload must run the preloaded pinned image")
			}
			policy := findByKindAndName(docs, "NetworkPolicy", name)
			service := findByKindAndName(docs, "Service", name)
			if at(deployment, "metadata", "namespace") != "ace-apps-mini" ||
				at(deployment, "spec", "selector", "matchLabels", "app.kubernetes.io/name") != workload ||
				at(deployment, "spec", "template", "metadata", "labels", "app.kubernetes.io/name") != workload ||
				at(service, "spec", "selector", "app.kubernetes.io/name") != workload ||
				at(policy, "spec", "podSelector", "matchLabels", "app.kubernetes.io/name") != workload {
				t.Fatal("the deployment, service and network policy must select the renamed pods")
			}
			if !foundationAllows(policy, "ingress", "kube-system", "traefik", 8080) || fmt.Sprint(at(policy, "spec", "egress")) != "[]" {
				t.Fatal("unexpected app network policy")
			}
			if findByKindAndName(docs, "NetworkPolicy", "offering-svc-app-context") != nil {
				t.Fatal("an app without a context binding must leave the offering listener unchanged")
			}
			for _, audience := range []string{"customer", "provider"} {
				if findByKindAndName(docs, "Middleware", "controlplane-"+audience+"-forward-auth") == nil {
					t.Fatalf("standalone app API is missing %s authentication", audience)
				}
			}
			credentials := findByKindAndName(docs, "Middleware", name+"-strip-credentials")
			identity := findByKindAndName(docs, "Middleware", name+"-strip-identity")
			if at(credentials, "metadata", "namespace") != "ace-apps-mini" || at(identity, "metadata", "namespace") != "ace-apps-mini" ||
				at(credentials, "spec", "headers", "customRequestHeaders", "Cookie") != "" ||
				at(credentials, "spec", "headers", "customResponseHeaders", "Set-Cookie") != "" ||
				at(identity, "spec", "headers", "customRequestHeaders", "X-Appliance-Auth-Audience") != "" {
				t.Fatal("mini-app ingress must keep browser credentials and unverified identities off the workload boundary")
			}
			ingress := findByKindAndName(docs, "IngressRoute", name)
			matches := fmt.Sprint(at(ingress, "spec", "routes"))
			if strings.Count(matches, "Method(`GET`) || Method(`HEAD`)") != 2 {
				t.Fatal("each standalone UI route must only forward static reads")
			}
			for _, audience := range []string{"customer", "provider"} {
				if !strings.Contains(matches, "/api/"+audience+"/v1/applications/pilot-fixture/") {
					t.Fatalf("missing scoped app route for %s", audience)
				}
			}
			if at(deployment, "spec", "template", "spec", "nodeSelector", "kubernetes.io/hostname") != "prime" ||
				at(deployment, "spec", "template", "spec", "securityContext", "runAsUser") != 12001 ||
				at(container, "securityContext", "readOnlyRootFilesystem") != true {
				t.Fatal("app storage placement or numeric security context drifted")
			}
		})
	}
}

func billsDescriptor() string {
	const name = "mini-app-bills"
	image := "registry.local/" + name + "@sha256:" + strings.Repeat("a", 64)
	return fmt.Sprintf(`[{"apiVersion":"zon.app/v1","id":"bills","version":"0.1.0","title":"Bills","audiences":["customer","provider"],"runAsUser":12003,"storage":"stateless","replicaSafe":true,"imageReference":%q}]`, image)
}

func TestBillsOnlyReachesItsContextPort(t *testing.T) {
	t.Parallel()
	const name = "mini-app-bills"
	const workload = "bills"
	docs := renderChart(t, append(foundationArgs("ace-apps"),
		"--set", "rollout.aceSystem.enabled=false", "--set", "namespace.name=ace-control",
		"--set", "networkPolicy.enabled=false",
		"--set", "config.enabledCapabilities={provider-management,application-identity,application-auth}",
		"--set-json", "miniApps="+billsDescriptor())...)
	if findByKindAndName(docs, "NetworkPolicy", "offering-svc-allow") != nil {
		t.Fatal("the application rollout must own the private context policy independently")
	}
	app := findByKindAndName(docs, "NetworkPolicy", name)
	offering := findByKindAndName(docs, "NetworkPolicy", "offering-svc-app-context")
	if app == nil || offering == nil ||
		!foundationAllows(app, "egress", "ace-apps", "offering-svc", 8081) ||
		!foundationAllows(offering, "ingress", "ace-apps-mini", workload, 8081) ||
		foundationAllows(offering, "ingress", "ace-apps-mini", name, 8081) ||
		foundationAllows(offering, "ingress", "ace-apps", workload, 8081) ||
		!foundationAllows(offering, "ingress", "ace-control", "controlplane", 8080) ||
		foundationAllows(offering, "ingress", "ace-control", "controlplane", 8081) ||
		foundationAllows(app, "egress", "ace-apps", "offering-svc", 8080) ||
		foundationAllows(offering, "ingress", "ace-apps-mini", workload, 8080) {
		t.Fatal("Bills context transport overlaps the normal offering listener")
	}
	env := foundationEnv(foundationContainer(t, docs, "offering-svc"))
	if env["OFFERING_SVC_APP_CONTEXT_ADDR"]["value"] != ":8081" || env["OFFERING_SVC_IDENTITY_KEY"] == nil {
		t.Fatal("the placement of Bills did not enable the scoped context listener")
	}
	service := findByKindAndName(docs, "Service", "offering-svc")
	servicePorts := at(service, "spec", "ports").([]any)
	contextPort := servicePorts[1].(map[string]any)
	target, ok := contextPort["targetPort"].(string)
	if !ok || len(target) > 15 || target != "app-context" || contextPort["name"] != target {
		t.Fatalf("invalid named provider app context Service port: %v", contextPort)
	}
	container := foundationContainer(t, docs, "offering-svc")
	containerPorts := container["ports"].([]any)
	if containerPorts[1].(map[string]any)["name"] != target {
		t.Fatalf("provider app context Service port %q is missing from the container", target)
	}
	appEnv := foundationEnv(foundationContainer(t, docs, workload))
	if appEnv["ZONAPP_PLATFORM_CONTEXT_ORIGIN"]["value"] != "http://offering-svc.ace-apps.svc.cluster.local:8081" {
		t.Fatal("Bills is missing its private context origin")
	}
	auth := findByKindAndName(docs, "Middleware", "controlplane-provider-forward-auth")
	if !strings.Contains(fmt.Sprint(at(auth, "spec", "forwardAuth", "authResponseHeaders")), "X-Zonapp-Provider-Grant") {
		t.Fatal("the provider grant does not reach the workload")
	}
}

func TestOfficeSharesWorkIngressAndOnlyBoundAppCanReachContext(t *testing.T) {
	t.Parallel()
	base := foundationArgs("ace-apps")
	withoutProvider := renderChart(t, append(append([]string{}, base...),
		"--set", "config.enabledCapabilities={application-identity,application-auth}",
		"--set", "applicationServices.providerSvc.enabled=false")...)
	work := findByKindAndName(withoutProvider, "IngressRoute", "identity-work")
	if work == nil || findByKindAndName(withoutProvider, "Deployment", "provider-svc") != nil {
		t.Fatal("shared login and Office API should exist without provider-svc")
	}
	routes := fmt.Sprint(at(work, "spec", "routes"))
	if !strings.Contains(routes, "/api/provider/v1/office") || !strings.Contains(routes, "/api/provider/v1/auth/") {
		t.Fatalf("missing shared work routes: %s", routes)
	}
	const appName = "mini-app-bills"
	const appWorkload = "bills"
	previous := renderChart(t, append(append([]string{}, base...), "--set-json", "miniApps="+billsDescriptor())...)
	if env := foundationEnv(foundationContainer(t, previous, appWorkload)); env["ZONAPP_OFFICE_CONTEXT_ORIGIN"] != nil {
		t.Fatal("previous Bills artifacts require the legacy billing context")
	}
	officeDescriptor := strings.Replace(billsDescriptor(), "0.1.0", "0.1.6", 1)
	docs := renderChart(t, append(base, "--set-json", "miniApps="+officeDescriptor)...)
	env := foundationEnv(foundationContainer(t, docs, appWorkload))
	if origin := fmt.Sprint(env["ZONAPP_OFFICE_CONTEXT_ORIGIN"]["value"]); !strings.HasPrefix(origin, "http://identity.ace-apps.") {
		t.Fatalf("unexpected Office context origin: %s", origin)
	}
	app := findByKindAndName(docs, "NetworkPolicy", appName)
	identity := findByKindAndName(docs, "NetworkPolicy", "identity-allow")
	if app == nil || identity == nil ||
		!foundationAllows(app, "egress", "ace-apps", "identity", 8080) ||
		!foundationAllows(identity, "ingress", "ace-apps-mini", appWorkload, 8080) ||
		foundationAllows(identity, "ingress", "ace-apps-mini", appName, 8080) ||
		foundationAllows(identity, "ingress", "ace-apps", appWorkload, 8080) ||
		foundationAllows(identity, "ingress", "ace-apps-mini", "mini-app-another", 8080) {
		t.Fatal("Office app context requires a scoped network path")
	}
}

func TestOperatorOfficeAppIngressRequiresSupportedVersion(t *testing.T) {
	t.Parallel()
	const name = "mini-app-bills"
	for _, version := range []string{"0.1.21", "0.1.22"} {
		t.Run(version, func(t *testing.T) {
			descriptor := strings.Replace(billsDescriptor(), "0.1.0", version, 1)
			docs := renderChart(t, append(foundationArgs("ace-apps"), "--set-json", "miniApps="+descriptor)...)
			ingress := findByKindAndName(docs, "IngressRoute", name)
			routes := fmt.Sprint(at(ingress, "spec", "routes"))
			present := strings.Contains(routes, "/api/v1/operator/zonity-apps/bills/")
			if present != (version == "0.1.22") {
				t.Fatalf("unexpected operator route for %s: %s", version, routes)
			}
			if !present {
				return
			}
			for _, part := range []string{"-strip-identity", "-operator-office-app-auth", "-operator-api-path", "-strip-credentials", "/operator/mini-apps/bills/"} {
				if !strings.Contains(routes, part) {
					t.Fatalf("missing scoped route middleware %s", part)
				}
			}
			if path := findByKindAndName(docs, "Middleware", name+"-operator-api-path"); at(path, "spec", "replacePathRegex", "replacement") != "/api/provider/v1/applications/bills/${1}" {
				t.Fatal("incorrect operator app path rewrite")
			}
		})
	}
}

func TestSharedMiniAppAvailability(t *testing.T) {
	for _, storage := range []string{"stateless", "postgres"} {
		apps := strings.Replace(billsDescriptor(), `"storage":"stateless"`, fmt.Sprintf(`"storage":%q`, storage), 1)
		for _, policy := range []struct {
			availability            string
			count, period, failures int
		}{{"standard", 1, 3, 2}, {"standard", 2, 3, 2}, {"ha", 1, 2, 3}, {"ha", 2, 2, 3}} {
			count := policy.count
			t.Run(fmt.Sprintf("%s/%s/%d", policy.availability, storage, count), func(t *testing.T) {
				args := foundationArgs("ace-apps")
				if storage == "postgres" && count == 1 && policy.availability == "standard" {
					args = append(args, "--set", "database.postgres.local.enabled=true,database.postgres.connectionSecretName=controlplane-database-connection,database.postgres.local.image.digest=sha256:"+strings.Repeat("a", 64))
				}
				if count == 2 || policy.availability == "ha" {
					args = append(cnpgRenderArgs(3), args...)
					args = append(args, "--set", "placement.replicaNodes={prime,peer-a,peer-b}")
				}
				docs := renderChart(t, append(args, "--set", "availability="+policy.availability, "--set", fmt.Sprintf("miniAppReplicas=%d", count), "--set-json", "miniApps="+apps)...)
				deployment := findByKindAndName(docs, "Deployment", "bills")
				if deployment == nil || at(deployment, "spec", "replicas") != count {
					t.Fatalf("expected %d replicas, got %v", count, deployment)
				}
				probe := foundationContainer(t, docs, "bills")["readinessProbe"].(map[string]any)
				if probe["periodSeconds"] != policy.period || probe["timeoutSeconds"] != 2 || probe["failureThreshold"] != policy.failures {
					t.Fatalf("managed app dependency readiness differs from platform policy: %v", probe)
				}
				if findByKindAndName(docs, "PersistentVolumeClaim", "mini-app-bills") != nil ||
					findByKindAndName(docs, "PersistentVolume", "mini-app-bills-data-ace-apps-mini") != nil {
					t.Fatal("shared mini-app must not attach bootstrap storage")
				}
				if count == 2 {
					if !strings.Contains(fmt.Sprint(at(deployment, "spec", "template", "spec", "affinity")), "podAntiAffinity") ||
						findByKindAndName(docs, "PodDisruptionBudget", "bills") == nil {
						t.Fatal("replicas need anti-affinity and a disruption budget")
					}
				}
				env := foundationEnv(foundationContainer(t, docs, "bills"))
				if storage == "postgres" {
					if at(env["ZONAPP_DATABASE_DSN"], "valueFrom", "secretKeyRef", "name") != "mini-app-bills-database-connection" {
						t.Fatal("database DSN must use app-specific credentials")
					}
					if findByKindAndName(docs, "Secret", "mini-app-bills-database-connection") == nil {
						t.Fatal("managed app database credentials missing")
					}
					policy := findByKindAndName(docs, "NetworkPolicy", "platform-postgres-allow")
					ingress := fmt.Sprint(at(policy, "spec", "ingress"))
					if !strings.Contains(ingress, "kubernetes.io/metadata.name:ace-apps-mini") ||
						!strings.Contains(ingress, "app.kubernetes.io/name:bills") {

						t.Fatal("managed app needs scoped database access")
					}
				} else if env["ZONAPP_DATABASE_DSN"] != nil {
					t.Fatal("stateless app must not receive database credentials")
				}
			})
		}
	}
}
