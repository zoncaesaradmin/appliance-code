package chart

import (
	"fmt"
	"strings"
	"testing"
)

func TestFreshMiniAppComposition(t *testing.T) {
	t.Parallel()
	const name = "mini-app-pilot-fixture"
	image := "registry.local/" + name + "@sha256:" + strings.Repeat("a", 64)
	descriptor := fmt.Sprintf(`[{"apiVersion":"zon.app/v1","id":"pilot-fixture","version":"0.1.0","title":"Pilot fixture","audiences":["customer","provider"],"runAsUser":12001,"imageReference":%q}]`, image)
	for _, tc := range []struct {
		name, capabilities           string
		compiled, standalone, active bool
	}{
		{"both apps", "commerce,provider-management,application-identity,application-auth", true, true, true},
		{"compiled only", "commerce,provider-management,application-identity,application-auth", true, false, false},
		{"standalone only", "provider-management,application-identity,application-auth", false, true, true},
		{"neither", "commerce,provider-management,application-identity,application-auth", false, false, false},
		{"core", "base", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compiled, apps := "[]", "[]"
			if tc.compiled {
				compiled = `["monthly-fee"]`
			}
			if tc.standalone {
				apps = descriptor
			}
			docs := renderChart(t, append(foundationArgs("ace-apps"),
				"--set", "config.enabledCapabilities={"+tc.capabilities+"}",
				"--set-json", "config.compiledApplications="+compiled,
				"--set-json", "miniApps="+apps)...)
			cfg := findByKindAndName(docs, "ConfigMap", "ui-server-config")
			metadata := at(cfg, "data", "APPLIANCE_UI_MINI_APPS").(string)
			if strings.Contains(metadata, "pilot-fixture") != tc.active || strings.Contains(metadata, "imageReference") {
				t.Fatalf("unexpected workspace metadata %s", metadata)
			}
			for _, kind := range []string{"PersistentVolume", "PersistentVolumeClaim", "Deployment", "Service", "NetworkPolicy", "IngressRoute"} {
				if (findByKindAndName(docs, kind, name) != nil) != tc.active {
					t.Fatalf("%s presence disagrees with the signed selection and profile", kind)
				}
			}
			if !tc.active {
				return
			}
			volume := findByKindAndName(docs, "PersistentVolume", name)
			claim := findByKindAndName(docs, "PersistentVolumeClaim", name)
			if at(volume, "spec", "local", "path") != "/data/zon/mini-apps/pilot-fixture" ||
				at(volume, "spec", "claimRef", "namespace") != at(claim, "metadata", "namespace") ||
				at(volume, "spec", "claimRef", "name") != name || at(claim, "spec", "volumeName") != name ||
				at(volume, "spec", "persistentVolumeReclaimPolicy") != "Retain" ||
				!strings.Contains(fmt.Sprint(at(volume, "spec", "nodeAffinity")), "values:[prime]") {
				t.Fatal("app claim must bind only to its retained bootstrap volume")
			}
			container := foundationContainer(t, docs, name)
			if container["image"] != image || container["imagePullPolicy"] != "Never" {
				t.Fatal("fresh workload must run the preloaded pinned image")
			}
			policy := findByKindAndName(docs, "NetworkPolicy", name)
			if !foundationAllows(policy, "ingress", "kube-system", "traefik", 8080) || fmt.Sprint(at(policy, "spec", "egress")) != "[]" {
				t.Fatal("unexpected app network policy")
			}
			for _, audience := range []string{"customer", "provider"} {
				if findByKindAndName(docs, "Middleware", "controlplane-"+audience+"-forward-auth") == nil {
					t.Fatalf("standalone app API is missing %s authentication", audience)
				}
			}
			credentials := findByKindAndName(docs, "Middleware", name+"-strip-credentials")
			identity := findByKindAndName(docs, "Middleware", name+"-strip-identity")
			if at(credentials, "spec", "headers", "customRequestHeaders", "Cookie") != "" ||
				at(credentials, "spec", "headers", "customResponseHeaders", "Set-Cookie") != "" ||
				at(identity, "spec", "headers", "customRequestHeaders", "X-Appliance-Auth-Audience") != "" {
				t.Fatal("mini-app ingress must keep browser credentials and unverified identities off the workload boundary")
			}
			ingress := findByKindAndName(docs, "IngressRoute", name)
			if matches := fmt.Sprint(at(ingress, "spec", "routes")); strings.Count(matches, "Method(`GET`) || Method(`HEAD`)") != 2 {
				t.Fatal("each standalone UI route must only forward static reads")
			}
			deployment := findByKindAndName(docs, "Deployment", name)
			if at(deployment, "spec", "template", "spec", "nodeSelector", "kubernetes.io/hostname") != "prime" ||
				at(deployment, "spec", "template", "spec", "securityContext", "runAsUser") != 12001 ||
				at(container, "securityContext", "readOnlyRootFilesystem") != true {
				t.Fatal("app storage placement or numeric security context drifted")
			}
		})
	}
}
