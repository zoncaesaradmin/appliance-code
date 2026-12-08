package forwardauth

import (
	"net/http"
	"testing"

	"appliance-code/services/controlplane/internal/appliance"
	"appliance-code/services/controlplane/internal/roles"
)

func TestRequiredPermissionMCP(t *testing.T) {
	decision := RequiredPermission("appliance.example.internal", http.MethodPost, "/mcp")
	if !decision.Allowed {
		t.Fatalf("decision.Allowed = false, want true")
	}
	if decision.Permission != roles.PermMCPInvoke {
		t.Errorf("permission = %q, want %q", decision.Permission, roles.PermMCPInvoke)
	}
	if decision.Capability != appliance.CapabilityBase {
		t.Errorf("capability = %q, want %q", decision.Capability, appliance.CapabilityBase)
	}
}

func TestRequiredPermissionRegistry(t *testing.T) {
	tests := []struct {
		method      string
		want        string
		wantAllowed bool
	}{
		{method: http.MethodGet, want: roles.PermArtifactsRead, wantAllowed: true},
		{method: http.MethodHead, want: roles.PermArtifactsRead, wantAllowed: true},
		{method: http.MethodPost, want: roles.PermArtifactsWrite, wantAllowed: true},
		{method: http.MethodPut, want: roles.PermArtifactsWrite, wantAllowed: true},
		{method: http.MethodPatch, want: roles.PermArtifactsWrite, wantAllowed: true},
		{method: http.MethodDelete, want: roles.PermArtifactsDelete, wantAllowed: true},
		{method: http.MethodOptions, wantAllowed: false},
	}

	for _, tc := range tests {
		t.Run(tc.method, func(t *testing.T) {
			decision := RequiredPermission("registry.example.internal", tc.method, "/v2/library/nginx/manifests/latest")
			if decision.Allowed != tc.wantAllowed {
				t.Fatalf("Allowed = %v, want %v", decision.Allowed, tc.wantAllowed)
			}
			if tc.wantAllowed && decision.Permission != tc.want {
				t.Errorf("permission = %q, want %q", decision.Permission, tc.want)
			}
			if tc.wantAllowed && decision.Capability != appliance.CapabilityArtifact {
				t.Errorf("capability = %q, want %q", decision.Capability, appliance.CapabilityArtifact)
			}
		})
	}
}

func TestRequiredPermissionFailsClosedForUnknownRoute(t *testing.T) {
	decision := RequiredPermission("grafana.example.internal", http.MethodGet, "/")
	if decision.Allowed {
		t.Fatal("Allowed = true, want false")
	}
	if decision.ReasonCode == "" {
		t.Error("ReasonCode should be set for a denied decision")
	}
}

func TestRequiredPermissionProviderServiceDelegatesProviderAuthorization(t *testing.T) {
	decision := RequiredPermission("provider.zonited.com", http.MethodPost, "/api/provider/v1/provider/providers")
	if !decision.Allowed {
		t.Fatal("provider route should be authenticated at the ingress boundary")
	}
	if decision.Capability != appliance.CapabilityProviderManagement {
		t.Errorf("capability = %q, want %q", decision.Capability, appliance.CapabilityProviderManagement)
	}
	if decision.Permission != "" {
		t.Fatalf("permission = %q, want empty provider-service authorization", decision.Permission)
	}
}

func TestRequiredPermissionOperatorProviderManagement(t *testing.T) {
	decision := RequiredPermission("appliance.example.internal", http.MethodGet, "/api/v1/operator/offering-access-requests")
	if !decision.Allowed {
		t.Fatal("operator provider route should be authenticated at the ingress boundary")
	}
	if decision.Permission != roles.PermProvidersManage {
		t.Fatalf("permission = %q, want %q", decision.Permission, roles.PermProvidersManage)
	}
	if decision.Audience != "operator" {
		t.Fatalf("audience = %q, want operator", decision.Audience)
	}
}

func TestAudienceForOperatorProviderRoute(t *testing.T) {
	if got := AudienceFor("provider.example.internal", "/api/v1/outreach/zonity-onboarding"); got != "operator" {
		t.Fatalf("operator outreach audience = %q, want operator", got)
	}
	decision := RequiredPermission("appliance.example.internal", http.MethodPost, "/api/v1/outreach/zonity-onboarding")
	if !decision.Allowed || decision.Audience != "operator" || decision.Permission != roles.PermOutreachSend {
		t.Fatalf("outreach policy = %+v", decision)
	}
	if got := AudienceFor("provider.example.internal", "/api/v1/operator/offerings"); got != "operator" {
		t.Fatalf("explicit operator API audience = %q, want operator", got)
	}
	if got := AudienceFor("appliance.example.internal", "/api/v1/operator/offerings"); got != "operator" {
		t.Fatalf("AudienceFor operator route = %q, want operator", got)
	}
}
