package config

import (
	"os"
	"testing"
)

func TestExplicitEmptyHostPolicyDiffersFromUnconfiguredDevelopment(t *testing.T) {
	names := []string{"APPLIANCE_UI_CUSTOMER_HOST", "APPLIANCE_UI_PROVIDER_HOST", "APPLIANCE_UI_OPERATOR_HOST"}
	for _, name := range names {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	if FromEnv().WorkspaceHostsConfigured {
		t.Fatal("absent environment selected explicit host policy")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "")
			if !FromEnv().WorkspaceHostsConfigured {
				t.Fatal("explicit empty host policy was ignored")
			}
		})
	}
}
