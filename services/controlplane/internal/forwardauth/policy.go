// Package forwardauth defines the stable request-to-permission mapping and
// trusted response-header contract for Traefik ForwardAuth checks. Keeping
// this mapping separate from the HTTP handler makes Phase 2's move to a
// dedicated auth service a deployment change rather than a policy rewrite.
package forwardauth

import (
	"net/http"
	"net/url"
	"strings"

	"appliance-code/services/controlplane/internal/appliance"
	"appliance-code/services/controlplane/internal/roles"
)

const (
	HeaderPrincipalID       = "X-Appliance-Operator-User-ID"
	HeaderOperatorAccountID = "X-Appliance-Operator-Account-ID"
	HeaderUsername          = "X-Appliance-Username"
	HeaderAuthDomain        = "X-Appliance-Auth-Domain"
	HeaderScopes            = "X-Appliance-Scopes"
	HeaderRoles             = "X-Appliance-Roles"
	HeaderAuthMethod        = "X-Appliance-Auth-Method"
	HeaderAuthAudience      = "X-Appliance-Auth-Audience"
)

// Decision describes the authorization requirement for one forwarded request.
type Decision struct {
	Allowed    bool
	Capability appliance.Capability
	Permission string
	ReasonCode string
	Audience   string
}

// RequiredPermission determines the current phase-1 application-level
// permission gate for a forwarded request using the original host, method,
// and URI Traefik provides. Unknown routes fail closed.
func RequiredPermission(host, method, rawURI string) Decision {
	_ = host // host-based routing is reserved for future application-specific rules.

	normalizedMethod := strings.ToUpper(strings.TrimSpace(method))
	path := normalizedPath(rawURI)

	switch {
	case path == "/mcp" || strings.HasPrefix(path, "/mcp/"):
		return Decision{Allowed: true, Capability: appliance.CapabilityBase, Permission: roles.PermMCPInvoke}
	case path == "/v2/" || path == "/v2" || strings.HasPrefix(path, "/v2/"):
		switch normalizedMethod {
		case http.MethodGet, http.MethodHead:
			return Decision{Allowed: true, Capability: appliance.CapabilityArtifact, Permission: roles.PermArtifactsRead}
		case http.MethodPost, http.MethodPut, http.MethodPatch:
			return Decision{Allowed: true, Capability: appliance.CapabilityArtifact, Permission: roles.PermArtifactsWrite}
		case http.MethodDelete:
			return Decision{Allowed: true, Capability: appliance.CapabilityArtifact, Permission: roles.PermArtifactsDelete}
		default:
			return Decision{Allowed: false, ReasonCode: "unsupported_method"}
		}
	case path == "/api/offering/v1/offerings":
		if normalizedMethod == http.MethodGet || normalizedMethod == http.MethodHead {
			return Decision{Allowed: true, Capability: appliance.CapabilityCommerce, Permission: roles.PermOrdersRead}
		}
		return Decision{Allowed: false, ReasonCode: "unsupported_method"}
	case path == "/api/offering/v1/release":
		if normalizedMethod == http.MethodGet || normalizedMethod == http.MethodHead {
			return Decision{Allowed: true, Capability: appliance.CapabilityCommerce, Permission: roles.PermOrdersRead}
		}
		return Decision{Allowed: false, ReasonCode: "unsupported_method"}
	case path == "/api/offering/v1/orders" || strings.HasPrefix(path, "/api/offering/v1/orders/"):
		switch normalizedMethod {
		case http.MethodGet, http.MethodHead:
			return Decision{Allowed: true, Capability: appliance.CapabilityCommerce, Permission: roles.PermOrdersRead}
		case http.MethodPost:
			if path == "/api/offering/v1/orders" {
				return Decision{Allowed: true, Capability: appliance.CapabilityCommerce, Permission: roles.PermOrdersWrite}
			}
		}
		return Decision{Allowed: false, ReasonCode: "unsupported_method"}
	case strings.HasPrefix(path, "/api/provider/v1/"):
		// The provider service performs provider-membership authorization from
		// the trusted identity headers. ForwardAuth still requires an
		// authenticated principal and the capability, but provider membership
		// must not be represented as an appliance operator permission.
		return Decision{Allowed: true, Capability: appliance.CapabilityProviderManagement, Audience: "provider"}
	case strings.HasPrefix(path, "/api/v1/operator/"):
		if normalizedMethod == http.MethodGet || normalizedMethod == http.MethodHead || normalizedMethod == http.MethodPost || normalizedMethod == http.MethodPatch || normalizedMethod == http.MethodPut || normalizedMethod == http.MethodDelete {
			return Decision{Allowed: true, Capability: appliance.CapabilityProviderManagement, Permission: roles.PermProvidersManage, Audience: "operator"}
		}
		return Decision{Allowed: false, ReasonCode: "unsupported_method"}
	case path == "/api/v1/outreach/zonity-onboarding":
		if normalizedMethod == http.MethodPost {
			return Decision{Allowed: true, Capability: appliance.CapabilityChannelIntegrations, Permission: roles.PermOutreachSend, Audience: "operator"}
		}
		return Decision{Allowed: false, ReasonCode: "unsupported_method"}
	default:
		return Decision{Allowed: false, ReasonCode: "no_matching_policy"}
	}
}

// AudienceFor returns the trusted application audience for an authenticated
// request. It is derived from the route, never accepted from a browser header.
func AudienceFor(host, rawURI string) string {
	if strings.HasPrefix(normalizedPath(rawURI), "/api/v1/zonity-setup/") {
		return "console"
	}
	if strings.HasPrefix(normalizedPath(rawURI), "/api/v1/operator/") || normalizedPath(rawURI) == "/api/v1/outreach/zonity-onboarding" {
		return "operator"
	}
	if strings.HasPrefix(normalizedPath(rawURI), "/api/provider/v1/") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(host)), "provider.") {
		return "provider"
	}
	return "customer"
}

func normalizedPath(rawURI string) string {
	if rawURI == "" {
		return "/"
	}
	if strings.HasPrefix(rawURI, "/") {
		if u, err := url.ParseRequestURI(rawURI); err == nil && u.Path != "" {
			return u.Path
		}
		return rawURI
	}
	if u, err := url.Parse(rawURI); err == nil && u.Path != "" {
		return u.Path
	}
	return rawURI
}
