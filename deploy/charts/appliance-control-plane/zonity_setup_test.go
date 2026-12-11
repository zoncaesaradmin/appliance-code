package chart

import (
	"fmt"
	"strings"
	"testing"
)

func TestZonitySetupServiceBoundaries(t *testing.T) {
	t.Parallel()
	args := append(foundationArgs("ace-apps"),
		"--set", "config.enabledCapabilities={provider-management,application-identity,application-auth,geo-data-api}",
		"--set", "geo.enabled=true",
		"--set", "database.postgres.local.image.digest=sha256:"+strings.Repeat("a", 64))
	system := renderChartAs(t, "appliance", append(append([]string{}, args...), "--set", "rollout.aceApps.enabled=false")...)
	apps := renderChartAs(t, "appliance-ace-apps", append(append([]string{}, args...), "--set", "rollout.aceSystem.enabled=false")...)

	systemSecret := findByKindAndName(system, "Secret", "zonity-setup-auth")
	appsSecret := findByKindAndName(apps, "Secret", "zonity-setup-auth")
	systemNS, _ := at(systemSecret, "metadata", "namespace").(string)
	if systemNS == "" || at(appsSecret, "metadata", "namespace") != "ace-apps" ||
		at(systemSecret, "data", "token") == nil || at(appsSecret, "data", "token") == nil {
		t.Fatal("Zonity setup token missing in a rollout slice")
	}
	cp := findByKindAndName(system, "Deployment", "controlplane")
	if cp == nil {
		t.Fatal("missing control-plane deployment")
	}
	if !strings.Contains(fmt.Sprint(at(cp, "spec", "template", "spec", "volumes")), "secretName:zonity-setup-auth") {
		t.Fatal("control-plane setup credential mount missing")
	}
	idEnv := foundationEnv(foundationContainer(t, apps, "identity"))
	if got := fmt.Sprint(at(idEnv["APPLICATION_IDENTITY_ZONITY_SETUP_KEY"], "valueFrom", "secretKeyRef")); got != "map[key:token name:zonity-setup-auth]" {
		t.Fatalf("unexpected identity setup key source %s", got)
	}
	if got := fmt.Sprint(at(idEnv["APPLICATION_IDENTITY_PROVIDER_INTERNAL_KEY"], "valueFrom", "secretKeyRef")); got != "map[key:auth name:provider-internal-auth]" {
		t.Fatalf("unexpected identity verification key source %s", got)
	}
	providerEnv := foundationEnv(foundationContainer(t, apps, "provider-svc"))
	if got := providerEnv["PROVIDER_SVC_IDENTITY_URL"]["value"]; got != "http://identity.ace-apps.svc.cluster.local:8080" {
		t.Fatalf("unexpected provider identity origin %v", got)
	}
	if strings.Contains(fmt.Sprint(providerEnv), "zonity-setup-auth") {
		t.Fatal("provider service received the setup write credential")
	}
	identity := findByKindAndName(apps, "NetworkPolicy", "identity-allow")
	provider := findByKindAndName(apps, "NetworkPolicy", "provider-svc-allow")
	cpPolicy := findByKindAndName(system, "NetworkPolicy", "controlplane-allow")
	if !foundationAllows(identity, "ingress", systemNS, "controlplane", 8080) ||
		!foundationAllows(identity, "ingress", "ace-apps", "provider-svc", 8080) ||
		!foundationAllows(provider, "egress", "ace-apps", "identity", 8080) ||
		!foundationAllows(cpPolicy, "egress", "ace-apps", "identity", 8080) {
		t.Fatal("Zonity setup network policy is missing a scoped service rule")
	}
}
