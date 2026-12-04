// Package reqauth resolves the plan's one authentication model — an
// opaque API token or a session access JWT presented as a bearer
// credential — into a Principal, identically for every transport. REST
// (internal/httpapi) and MCP (internal/mcp) both call Authenticate so the
// same credential always resolves to the same identity and permission set,
// per the plan's "consistent RBAC everywhere" requirement.
package reqauth

import (
	"context"
	"errors"
	"strings"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/authz"
	"appliance-code/services/controlplane/internal/operators"
	rolesvc "appliance-code/services/controlplane/internal/roles"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/tokens"
)

// Principal is the authenticated identity and resolved permission set for
// one request.
type Principal struct {
	OperatorUserID    string
	Username          string
	DisplayName       string
	OperatorAccountID string
	Domain            string // authentication domain (e.g. authn.AuthDomainLocal); never assume empty means local at call sites — Authenticate always sets it
	RoleNames         []string
	Permissions       map[string]bool
	AuthMethod        string // "session" | "api_token"
	FamilyID          string // set for AuthMethod == "session"
	TokenID           string // set for AuthMethod == "api_token"
}

// Actor builds the audit.Actor for this principal, for handlers that need
// to record a security-relevant mutation.
func (p Principal) Actor(requestID, sourceAddr string) audit.Actor {
	credentialID := p.FamilyID
	if p.AuthMethod == "api_token" {
		credentialID = p.TokenID
	}
	return audit.Actor{
		OperatorUserID: p.OperatorUserID, Type: storage.AuditActorOperator, AuthMethod: p.AuthMethod,
		CredentialID: credentialID, RequestID: requestID, SourceAddr: sourceAddr,
	}
}

// ErrUnauthenticated is returned when no usable bearer credential is
// present. ErrInvalidCredential is returned when one is present but does
// not authenticate. Callers map both to their transport's "unauthenticated"
// response; the distinction exists only so callers never need to inspect
// error text.
var (
	ErrUnauthenticated   = errors.New("reqauth: no credential presented")
	ErrInvalidCredential = errors.New("reqauth: invalid or expired credential")
)

// Deps bundles the services Authenticate needs to resolve either credential
// type in the plan's v1 identity model.
type Deps struct {
	Sessions  *authn.SessionService
	Tokens    *tokens.Service
	Authz     *authz.Service
	Operators *operators.Service
	Roles     *rolesvc.Service
}

// BearerToken extracts the bearer credential from an Authorization header
// value (e.g. r.Header.Get("Authorization")), the only location the plan
// allows a credential to be presented from.
func BearerToken(authorizationHeader string) (string, bool) {
	const prefix = "Bearer "
	if !strings.HasPrefix(authorizationHeader, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(authorizationHeader, prefix))
	if token == "" {
		return "", false
	}
	return token, true
}

// Authenticate resolves raw (as extracted by BearerToken) into a Principal,
// dispatching on its format: an opaque API token (apt_...) or a session
// access JWT.
func Authenticate(ctx context.Context, deps Deps, raw string) (Principal, error) {
	if raw == "" {
		return Principal{}, ErrUnauthenticated
	}

	if strings.HasPrefix(raw, authn.APITokenPrefix) {
		tok, err := deps.Tokens.Authenticate(ctx, raw)
		if err != nil {
			return Principal{}, ErrInvalidCredential
		}
		effective, err := deps.Authz.EffectivePermissions(ctx, tok.OperatorUserID)
		if err != nil {
			return Principal{}, err
		}
		user, roleNames, err := principalIdentity(ctx, deps, tok.OperatorUserID)
		if err != nil {
			return Principal{}, err
		}
		return Principal{
			OperatorUserID: tok.OperatorUserID, Username: user.Username, DisplayName: user.DisplayName, OperatorAccountID: storage.DefaultOperatorAccountID, Domain: authn.AuthDomainLocal, RoleNames: roleNames,
			Permissions: authz.IntersectScopes(effective, tok.Scopes),
			AuthMethod:  "api_token", TokenID: tok.ID,
		}, nil
	}

	user, claims, err := deps.Sessions.ValidateAccessToken(ctx, raw)
	if err != nil {
		return Principal{}, ErrInvalidCredential
	}
	effective, err := deps.Authz.EffectivePermissions(ctx, user.ID)
	if err != nil {
		return Principal{}, err
	}
	roleNames, err := principalRoleNames(ctx, deps, user.ID)
	if err != nil {
		return Principal{}, err
	}
	domain := claims.AuthDomain
	if domain == "" {
		domain = authn.AuthDomainLocal
	}
	return Principal{
		OperatorUserID: user.ID, Username: user.Username, DisplayName: claims.DisplayName, OperatorAccountID: storage.DefaultOperatorAccountID, Domain: domain, RoleNames: roleNames, Permissions: effective,
		AuthMethod: "session", FamilyID: claims.FamilyID,
	}, nil
}

func principalIdentity(ctx context.Context, deps Deps, operatorUserID string) (storage.Operator, []string, error) {
	if deps.Operators == nil {
		return storage.Operator{}, nil, errors.New("reqauth: operators service is required")
	}
	user, err := deps.Operators.Get(ctx, operatorUserID)
	if err != nil {
		return storage.Operator{}, nil, err
	}
	roleNames, err := principalRoleNames(ctx, deps, operatorUserID)
	if err != nil {
		return storage.Operator{}, nil, err
	}
	return user, roleNames, nil
}

func principalRoleNames(ctx context.Context, deps Deps, operatorUserID string) ([]string, error) {
	if deps.Roles == nil {
		return nil, errors.New("reqauth: roles service is required")
	}
	userRoles, err := deps.Roles.ListOperatorRoles(ctx, operatorUserID)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(userRoles))
	for _, role := range userRoles {
		names = append(names, role.Name)
	}
	return names, nil
}
