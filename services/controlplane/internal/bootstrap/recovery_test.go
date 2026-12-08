package bootstrap_test

import (
	"errors"
	"testing"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/bootstrap"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
	"appliance-code/services/controlplane/internal/tokens"
)

// The node-local recovery command delegates password replacement and credential
// revocation to SetPasswordDirect. Keep that behavior in the active test lane.
func TestRecoveryPasswordResetRevokesCredentials(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	const oldPassword = "old-recovery-password-123"
	const newPassword = "new-recovery-password-456"
	admin, err := bootstrap.Init(ctx, h.db, sqlstore.NewOperatorUserStore(h.db), sqlstore.NewOperatorAccountStore(h.db), sqlstore.NewRoleStore(h.db), h.operators, "admin", oldPassword, "Admin")
	if err != nil {
		t.Fatal(err)
	}
	login, err := h.sessions.Login(ctx, "127.0.0.1", "login", authn.AuthDomainLocal, "admin", oldPassword)
	if err != nil {
		t.Fatal(err)
	}
	apiToken, _, err := h.tokens.Create(ctx, systemActor(), admin.AdminUserID, "recovery-test", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	actor := audit.Actor{Type: storage.AuditActorSystem, AuthMethod: "break_glass"}
	if err := h.operators.SetPasswordDirect(ctx, actor, admin.AdminUserID, "short"); err == nil {
		t.Fatal("recovery bypassed password policy")
	}
	if _, _, err := h.sessions.ValidateAccessToken(ctx, login.AccessToken); err != nil {
		t.Fatal("rejected recovery revoked valid session", err)
	}
	if _, err := h.tokens.Authenticate(ctx, apiToken); err != nil {
		t.Fatal("rejected recovery revoked valid API token", err)
	}
	if err := h.operators.SetPasswordDirect(ctx, actor, admin.AdminUserID, newPassword); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.sessions.ValidateAccessToken(ctx, login.AccessToken); err == nil {
		t.Fatal("recovery preserved old access token")
	}
	if _, err := h.sessions.Refresh(ctx, "127.0.0.1", "refresh", login.RefreshToken); !errors.Is(err, authn.ErrInvalidRefreshToken) {
		t.Fatalf("recovery preserved refresh family: %v", err)
	}
	if _, err := h.tokens.Authenticate(ctx, apiToken); !errors.Is(err, tokens.ErrInvalidToken) {
		t.Fatalf("recovery preserved API token: %v", err)
	}
	if _, err := h.sessions.Login(ctx, "127.0.0.1", "old-password", authn.AuthDomainLocal, "admin", oldPassword); !errors.Is(err, authn.ErrInvalidCredentials) {
		t.Fatalf("recovery preserved old password: %v", err)
	}
	if _, err := h.sessions.Login(ctx, "127.0.0.1", "new-password", authn.AuthDomainLocal, "admin", newPassword); err != nil {
		t.Fatal("recovery password does not work", err)
	}
}
