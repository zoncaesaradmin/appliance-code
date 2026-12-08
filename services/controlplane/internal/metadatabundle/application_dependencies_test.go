package metadatabundle_test

import (
	"slices"
	"testing"

	"appliance-code/services/controlplane/internal/metadatabundle"
)

func TestApplicationRuntimeCapabilityDependencies(t *testing.T) {
	b, err := metadatabundle.LoadDevelopment()
	if err != nil {
		t.Fatal(err)
	}
	if err := metadatabundle.ValidateBundle(b); err != nil {
		t.Fatal(err)
	}
	for capability, dependency := range map[string]string{"commerce": "provider-management", "provider-management": "application-identity", "application-identity": "application-auth"} {
		if !slices.Contains(b.Capabilities.Capabilities[capability].Requires, dependency) {
			t.Fatalf("%s must require %s", capability, dependency)
		}
	}
	if !slices.Contains(b.Capabilities.Capabilities["provider-management"].Requires, "channel-integrations") {
		t.Fatal("provider management must require the shipped OTP consumer")
	}
	for _, name := range []string{"provider-core", "application-core"} {
		t.Run(name, func(t *testing.T) {
			profile := b.Profiles.Profiles[name]
			for _, c := range []string{"base", "provider-management", "application-identity", "application-auth", "channel-integrations"} {
				if !slices.Contains(profile.Capabilities, c) {
					t.Fatalf("%s is missing %s", name, c)
				}
			}
			if name == "provider-core" && slices.Contains(profile.Capabilities, "commerce") {
				t.Fatal("provider-core must not enable customer commerce")
			}
			packs := map[string]bool{}
			artifacts := map[string]bool{}
			for _, capability := range profile.Capabilities {
				for pack, pkg := range b.Packages.Packages {
					if slices.Contains(pkg.Capabilities, capability) {
						packs[pack] = true
					}
				}
				for _, artifact := range b.Capabilities.Capabilities[capability].Artifacts.Required {
					artifacts[artifact] = true
				}
			}
			for _, pack := range []string{"foundation", "provider-stack", "app-stack"} {
				if !packs[pack] {
					t.Fatalf("%s missing required delivery pack %s", name, pack)
				}
			}
			for _, artifact := range []string{"postgis-image", "offering-svc-image", "provider-svc-image", "application-identity-image", "auth-service-image", "channel-integration-image"} {
				if !artifacts[artifact] {
					t.Fatalf("%s missing runtime artifact %s", name, artifact)
				}
			}
		})
	}
}

func TestApplicationProfilesRejectMissingRuntimeDependencies(t *testing.T) {
	for _, tt := range []struct{ name, profile, remove string }{
		{"provider missing identity", "provider-core", "application-identity"},
		{"commerce missing provider", "application-core", "provider-management"},
		{"identity missing auth", "provider-core", "application-auth"},
		{"provider missing OTP consumer", "provider-core", "channel-integrations"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, err := metadatabundle.LoadDevelopment()
			if err != nil {
				t.Fatal(err)
			}
			profile := b.Profiles.Profiles[tt.profile]
			profile.Capabilities = slices.DeleteFunc(profile.Capabilities, func(c string) bool { return c == tt.remove })
			b.Profiles.Profiles[tt.profile] = profile
			if err := metadatabundle.ValidateBundle(b); err == nil {
				t.Fatalf("partial profile %s accepted without %s", tt.profile, tt.remove)
			}
		})
	}
}
