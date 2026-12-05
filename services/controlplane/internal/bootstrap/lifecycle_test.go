package bootstrap_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/authz"
	"appliance-code/services/controlplane/internal/bootstrap"
	"appliance-code/services/controlplane/internal/keys"
	"appliance-code/services/controlplane/internal/operators"
	"appliance-code/services/controlplane/internal/roles"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
	"appliance-code/services/controlplane/internal/tokens"
)

type harness struct {
	db        *sqlstore.DB
	operators *operators.Service
	roles     *roles.Service
	tokens    *tokens.Service
	sessions  *authn.SessionService
	authz     *authz.Service
	audit     storage.AuditStore
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()

	db, err := sqlstore.OpenSQLite(filepath.Join(t.TempDir(), "appliance.db"))
	if err != nil {
		t.Fatalf("sqlstore.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.EnsureSchema(ctx); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	roleStore := sqlstore.NewRoleStore(db)
	if err := roles.Seed(ctx, roleStore); err != nil {
		t.Fatalf("roles.Seed: %v", err)
	}

	keyMaterial, err := keys.LoadOrGenerate(filepath.Join(t.TempDir(), "keys"))
	if err != nil {
		t.Fatalf("keys.LoadOrGenerate: %v", err)
	}

	auditStore := sqlstore.NewAuditStore(db)
	recorder := audit.NewRecorder(auditStore)

	operatorStore := sqlstore.NewOperatorUserStore(db)
	tokenStore := sqlstore.NewTokenStore(db)
	sessionStore := sqlstore.NewSessionStore(db)
	throttleStore := sqlstore.NewThrottleStore(db)

	operatorsSvc := operators.NewService(db, operatorStore, sqlstore.NewOperatorAccountStore(db), roleStore, tokenStore, sessionStore, throttleStore, recorder, keyMaterial)
	rolesSvc := roles.NewService(db, roleStore, operatorStore, recorder)
	tokensSvc := tokens.NewService(db, tokenStore, recorder, keyMaterial)
	sessionSvc := authn.NewSessionService(db, operatorStore, sessionStore, throttleStore, recorder, keyMaterial, "https://appliance.local", "appliance-api")
	authzSvc := authz.NewService(roleStore)

	return &harness{db: db, operators: operatorsSvc, roles: rolesSvc, tokens: tokensSvc, sessions: sessionSvc, authz: authzSvc, audit: auditStore}
}

func systemActor() audit.Actor {
	return audit.Actor{Type: storage.AuditActorSystem, AuthMethod: "test"}
}

func TestBootstrapCreatesAdministrator(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	result, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator")
	if err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}
	if result.Username != "admin" {
		t.Errorf("Username = %q, want admin", result.Username)
	}
	accountStore := sqlstore.NewOperatorAccountStore(h.db)
	account, err := accountStore.Get(ctx, storage.DefaultOperatorAccountID)
	if err != nil {
		t.Fatalf("default operator account: %v", err)
	}
	if account.CreatedByUserID != result.AdminUserID {
		t.Errorf("default account creator = %q, want admin %q", account.CreatedByUserID, result.AdminUserID)
	}
	if _, err := accountStore.GetForUser(ctx, result.AdminUserID); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("bootstrap administrator membership error = %v, want not found", err)
	}
	users, err := accountStore.ListUsers(ctx, storage.DefaultOperatorAccountID)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 0 {
		t.Fatalf("operator users after bootstrap = %d, want 0", len(users))
	}

	perms, err := h.authz.EffectivePermissions(ctx, result.AdminUserID)
	if err != nil {
		t.Fatalf("EffectivePermissions: %v", err)
	}
	if !perms[roles.PermOperatorsCreate] || !perms[roles.PermSystemOperate] {
		t.Errorf("administrator should have full permissions, got %v", perms)
	}
}

func TestOperatorAccountStoreRejectsInvalidIdentity(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	store := sqlstore.NewOperatorAccountStore(h.db)
	if err := store.Create(ctx, storage.OperatorAccount{ID: "bad account", DisplayName: "Invalid"}); err == nil {
		t.Fatal("operator account store accepted an invalid account ID")
	}
	if err := store.Create(ctx, storage.OperatorAccount{ID: storage.DefaultOperatorAccountID, DisplayName: ""}); err == nil {
		t.Fatal("operator account store accepted an empty display name")
	}
}

func TestOperatorUserCreationCreatesAccountMembership(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator")
	if err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}

	operatorUser, err := h.operators.CreateOperatorUser(ctx, audit.Actor{OperatorUserID: admin.AdminUserID, Type: storage.AuditActorOperator, AuthMethod: "test"}, storage.DefaultOperatorAccountID, "op1", "Operator 1", "another-long-password")
	if err != nil {
		t.Fatalf("CreateOperatorUser: %v", err)
	}
	account, err := sqlstore.NewOperatorAccountStore(h.db).GetForUser(ctx, operatorUser.ID)
	if err != nil {
		t.Fatalf("GetForUser: %v", err)
	}
	if account.ID != storage.DefaultOperatorAccountID {
		t.Fatalf("account ID = %q, want %q", account.ID, storage.DefaultOperatorAccountID)
	}
	users, err := sqlstore.NewOperatorAccountStore(h.db).ListUsers(ctx, storage.DefaultOperatorAccountID)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 1 || users[0].ID != operatorUser.ID {
		t.Fatalf("operator users = %#v, want only %q", users, operatorUser.ID)
	}
	assigned, err := h.roles.ListOperatorRoles(ctx, operatorUser.ID)
	if err != nil {
		t.Fatalf("ListOperatorRoles: %v", err)
	}
	if len(assigned) != 1 || assigned[0].ID != roles.OperatorMemberRoleID {
		t.Fatalf("operator roles = %#v, want operator-member only", assigned)
	}
}

func TestBootstrapRefusesSecondCall(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	operatorStore := sqlstore.NewOperatorUserStore(h.db)
	roleStore := sqlstore.NewRoleStore(h.db)

	if _, err := bootstrap.Init(ctx, h.db, operatorStore, sqlstore.NewOperatorAccountStore(h.db), roleStore, h.operators, "admin", "a-very-long-bootstrap-password", "Administrator"); err != nil {
		t.Fatalf("first Init: %v", err)
	}
	if _, err := bootstrap.Init(ctx, h.db, operatorStore, sqlstore.NewOperatorAccountStore(h.db), roleStore, h.operators, "admin2", "another-long-password-here", "Second"); !errors.Is(err, bootstrap.ErrAlreadyInitialized) {
		t.Errorf("second Init error = %v, want ErrAlreadyInitialized", err)
	}
}

func TestLoginRefreshLogoutLifecycle(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	result, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator")
	if err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}

	login, err := h.sessions.Login(ctx, "127.0.0.1", "req-1", authn.AuthDomainLocal, "admin", "a-very-long-bootstrap-password")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if login.AccessToken == "" || login.RefreshToken == "" {
		t.Fatal("Login should return both an access token and a refresh token")
	}

	user, claims, err := h.sessions.ValidateAccessToken(ctx, login.AccessToken)
	if err != nil {
		t.Fatalf("ValidateAccessToken: %v", err)
	}
	if user.ID != result.AdminUserID || claims.FamilyID != login.FamilyID {
		t.Errorf("validated token doesn't match issued session: user=%+v claims=%+v", user, claims)
	}

	refreshed, err := h.sessions.Refresh(ctx, "127.0.0.1", "req-2", login.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if refreshed.FamilyID != login.FamilyID {
		t.Errorf("refresh should keep the same family id")
	}

	// Reusing the original (now rotated-out) refresh token must be rejected
	// and must revoke the whole family.
	if _, err := h.sessions.Refresh(ctx, "127.0.0.1", "req-3", login.RefreshToken); !errors.Is(err, authn.ErrInvalidRefreshToken) {
		t.Errorf("reused refresh token error = %v, want ErrInvalidRefreshToken", err)
	}
	if _, err := h.sessions.Refresh(ctx, "127.0.0.1", "req-4", refreshed.RefreshToken); !errors.Is(err, authn.ErrInvalidRefreshToken) {
		t.Errorf("refresh after reuse-triggered revocation should also fail, got %v", err)
	}

	// A fresh login should still work after the previous family was revoked.
	login2, err := h.sessions.Login(ctx, "127.0.0.1", "req-5", authn.AuthDomainLocal, "admin", "a-very-long-bootstrap-password")
	if err != nil {
		t.Fatalf("second Login: %v", err)
	}
	if err := h.sessions.Logout(ctx, audit.Actor{OperatorUserID: result.AdminUserID, Type: storage.AuditActorOperator}, login2.FamilyID); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := h.sessions.Refresh(ctx, "127.0.0.1", "req-6", login2.RefreshToken); !errors.Is(err, authn.ErrInvalidRefreshToken) {
		t.Errorf("refresh after logout should fail, got %v", err)
	}
}

func TestLoginRejectsWrongPasswordAndUnknownUser(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator"); err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}

	if _, err := h.sessions.Login(ctx, "127.0.0.1", "req-1", authn.AuthDomainLocal, "admin", "wrong-password-entirely"); !errors.Is(err, authn.ErrInvalidCredentials) {
		t.Errorf("wrong password error = %v, want ErrInvalidCredentials", err)
	}
	if _, err := h.sessions.Login(ctx, "127.0.0.1", "req-2", authn.AuthDomainLocal, "nonexistent-user", "whatever-password-here"); !errors.Is(err, authn.ErrInvalidCredentials) {
		t.Errorf("unknown user error = %v, want ErrInvalidCredentials", err)
	}
}

func TestDisableRevokesSessionsAndTokens(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	admin, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator")
	if err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}
	dev, err := h.operators.Create(ctx, systemActor(), "developer", "Dev", "a-very-long-developer-password")
	if err != nil {
		t.Fatalf("creating developer: %v", err)
	}
	if err := h.roles.SetOperatorRoles(ctx, systemActor(), dev.ID, []string{roles.DeveloperRoleID}); err != nil {
		t.Fatalf("SetOperatorRoles: %v", err)
	}

	login, err := h.sessions.Login(ctx, "127.0.0.1", "req-1", authn.AuthDomainLocal, "developer", "a-very-long-developer-password")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	_, tok, err := h.tokens.Create(ctx, systemActor(), dev.ID, "ci-token", 0, nil)
	if err != nil {
		t.Fatalf("Create token: %v", err)
	}

	if err := h.operators.Disable(ctx, audit.Actor{OperatorUserID: admin.AdminUserID, Type: storage.AuditActorOperator}, dev.ID); err != nil {
		t.Fatalf("Disable: %v", err)
	}

	if _, _, err := h.sessions.ValidateAccessToken(ctx, login.AccessToken); err == nil {
		t.Error("access token should be rejected after disable (credential version bump)")
	}
	if _, err := h.sessions.Refresh(ctx, "127.0.0.1", "req-2", login.RefreshToken); !errors.Is(err, authn.ErrInvalidRefreshToken) {
		t.Errorf("refresh after disable error = %v, want ErrInvalidRefreshToken", err)
	}

	got, err := h.tokens.Get(ctx, tok.ID)
	if err != nil {
		t.Fatalf("Get token: %v", err)
	}
	if got.RevokedAt == nil {
		t.Error("api token should be revoked after user disable")
	}
}

func TestLastAdministratorInvariant(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator")
	if err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}

	if err := h.operators.Disable(ctx, systemActor(), admin.AdminUserID); !errors.Is(err, operators.ErrLastAdministrator) {
		t.Errorf("disabling the last administrator error = %v, want ErrLastAdministrator", err)
	}
	if err := h.roles.SetOperatorRoles(ctx, systemActor(), admin.AdminUserID, []string{roles.ViewerRoleID}); !errors.Is(err, roles.ErrLastAdministrator) {
		t.Errorf("demoting the last administrator error = %v, want ErrLastAdministrator", err)
	}

	// Adding a second administrator must make both operations succeed now.
	second, err := h.operators.Create(ctx, systemActor(), "admin2", "Second Admin", "another-long-admin-password")
	if err != nil {
		t.Fatalf("creating second admin: %v", err)
	}
	if err := h.roles.SetOperatorRoles(ctx, systemActor(), second.ID, []string{roles.AdministratorRoleID}); err != nil {
		t.Fatalf("promoting second admin: %v", err)
	}
	if err := h.operators.Disable(ctx, systemActor(), admin.AdminUserID); err != nil {
		t.Errorf("disabling the first admin should now succeed: %v", err)
	}
}

func TestPasswordResetInvalidatesSessionsAndSetsNewPassword(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator")
	if err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}

	login, err := h.sessions.Login(ctx, "127.0.0.1", "req-1", authn.AuthDomainLocal, "admin", "a-very-long-bootstrap-password")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	raw, err := h.operators.InitiatePasswordReset(ctx, systemActor(), admin.AdminUserID)
	if err != nil {
		t.Fatalf("InitiatePasswordReset: %v", err)
	}

	if err := h.operators.CompletePasswordReset(ctx, raw, "brand-new-long-password-1"); err != nil {
		t.Fatalf("CompletePasswordReset: %v", err)
	}
	// Single-use: replaying the same credential must fail.
	if err := h.operators.CompletePasswordReset(ctx, raw, "another-new-long-password"); !errors.Is(err, operators.ErrInvalidResetCredential) {
		t.Errorf("replayed reset credential error = %v, want ErrInvalidResetCredential", err)
	}

	if _, _, err := h.sessions.ValidateAccessToken(ctx, login.AccessToken); err == nil {
		t.Error("prior session should be invalidated after password reset")
	}

	if _, err := h.sessions.Login(ctx, "127.0.0.1", "req-2", authn.AuthDomainLocal, "admin", "a-very-long-bootstrap-password"); !errors.Is(err, authn.ErrInvalidCredentials) {
		t.Errorf("old password should no longer work, error = %v", err)
	}
	if _, err := h.sessions.Login(ctx, "127.0.0.1", "req-3", authn.AuthDomainLocal, "admin", "brand-new-long-password-1"); err != nil {
		t.Errorf("new password should work: %v", err)
	}
}

func TestAPITokenCreateAuthenticateRevoke(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	admin, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator")
	if err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}

	raw, tok, err := h.tokens.Create(ctx, systemActor(), admin.AdminUserID, "test-token", 0, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if tok.ExpiresAt.Sub(tok.CreatedAt) != tokens.DefaultLifetime {
		t.Errorf("default lifetime = %v, want %v", tok.ExpiresAt.Sub(tok.CreatedAt), tokens.DefaultLifetime)
	}

	authenticated, err := h.tokens.Authenticate(ctx, raw)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if authenticated.ID != tok.ID {
		t.Errorf("authenticated token id = %s, want %s", authenticated.ID, tok.ID)
	}

	if err := h.tokens.Revoke(ctx, systemActor(), tok.ID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, err := h.tokens.Authenticate(ctx, raw); !errors.Is(err, tokens.ErrInvalidToken) {
		t.Errorf("authenticating a revoked token error = %v, want ErrInvalidToken", err)
	}

	if _, _, err := h.tokens.Create(ctx, systemActor(), admin.AdminUserID, "bad-ttl", time.Minute, nil); !errors.Is(err, tokens.ErrInvalidLifetime) {
		t.Errorf("creating a token below MinLifetime error = %v, want ErrInvalidLifetime", err)
	}
}

func TestAuditChainVerifies(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", "a-very-long-bootstrap-password", "Administrator"); err != nil {
		t.Fatalf("bootstrap.Init: %v", err)
	}
	if _, err := h.sessions.Login(ctx, "127.0.0.1", "req-1", authn.AuthDomainLocal, "admin", "a-very-long-bootstrap-password"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if _, err := h.sessions.Login(ctx, "127.0.0.1", "req-2", authn.AuthDomainLocal, "admin", "wrong-password"); err == nil {
		t.Fatal("expected login failure")
	}

	if err := h.audit.VerifyChain(ctx); err != nil {
		t.Errorf("VerifyChain: %v", err)
	}
}
