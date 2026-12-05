// Package operators owns operator-user lifecycle business logic above
// storage.OperatorUserStore, plus the account-membership link created for
// operator workspace users:
// creation, profile updates, disable/enable, self-service password change,
// and administrator-initiated password reset, including the invariants that
// keep the appliance from ever losing its last enabled administrator.
package operators

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/keys"
	"appliance-code/services/controlplane/internal/roles"
	"appliance-code/services/controlplane/internal/storage"
)

// ErrLastAdministrator is returned when an operation would leave the
// appliance without an enabled effective administrator.
var ErrLastAdministrator = errors.New("operators: cannot remove the last enabled administrator")

// ErrOperatorAccountResolution is returned when the current account-routing
// policy cannot resolve exactly one operator organization.
var ErrOperatorAccountResolution = errors.New("operators: expected exactly one operator account")

// ResolveSingleOperatorAccountID resolves the current appliance's operator
// organization from its candidate account IDs. V1 has one account, so one
// distinct non-empty ID is required. Operator user IDs are deliberately not
// accepted here: multiple human users share this organization ID.
//
// The candidate-list shape keeps the routing seam explicit for the later
// operational-area policy, where a location may produce one or more eligible
// operator accounts before routing is applied.
func ResolveSingleOperatorAccountID(accountIDs []string) (string, error) {
	resolved := ""
	for _, raw := range accountIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if resolved == "" {
			resolved = id
			continue
		}
		if id != resolved {
			return "", ErrOperatorAccountResolution
		}
	}
	if resolved == "" {
		return "", ErrOperatorAccountResolution
	}
	return resolved, nil
}

// PasswordResetTTL is the fixed ADR 0010 lifetime for an
// administrator-issued password-reset credential.
const PasswordResetTTL = 15 * time.Minute

// Service implements operator-user lifecycle business logic and account
// membership creation described above.
type Service struct {
	db        storage.DB
	operators storage.OperatorUserStore
	accounts  storage.OperatorAccountStore
	roles     storage.RoleStore
	tokens    storage.TokenStore
	sessions  storage.SessionStore
	throttle  storage.ThrottleStore
	audit     *audit.Recorder
	keys      *keys.Material
}

// NewService wires a Service from its storage and shared-secret
// dependencies.
func NewService(
	db storage.DB,
	operators storage.OperatorUserStore,
	accounts storage.OperatorAccountStore,
	roles storage.RoleStore,
	tokens storage.TokenStore,
	sessions storage.SessionStore,
	throttle storage.ThrottleStore,
	recorder *audit.Recorder,
	keyMaterial *keys.Material,
) *Service {
	return &Service{db: db, operators: operators, accounts: accounts, roles: roles, tokens: tokens, sessions: sessions, throttle: throttle, audit: recorder, keys: keyMaterial}
}

// Create validates and creates a new local operator with a password credential.
// It does not assign any role; callers assign roles separately (bootstrap
// assigns administrator directly).
func (s *Service) Create(ctx context.Context, actor audit.Actor, username, displayName, password string) (storage.OperatorUser, error) {
	normalized, err := authn.NormalizeUsername(username)
	if err != nil {
		return storage.OperatorUser{}, err
	}
	if err := authn.ValidatePasswordPolicy(password); err != nil {
		return storage.OperatorUser{}, err
	}

	salt, hash, err := authn.HashPassword(password, authn.DefaultArgon2idParams)
	if err != nil {
		return storage.OperatorUser{}, err
	}
	paramsJSON, err := authn.EncodeParams(authn.DefaultArgon2idParams)
	if err != nil {
		return storage.OperatorUser{}, err
	}

	now := time.Now().UTC()
	operator := storage.OperatorUser{
		ID: uuid.Must(uuid.NewV7()).String(), Username: normalized, DisplayName: displayName,
		State: storage.OperatorUserStateActive, CredentialVersion: 1, CreatedAt: now, UpdatedAt: now,
	}

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.operators.Create(ctx, operator); err != nil {
			return err
		}
		if err := s.operators.SetPassword(ctx, storage.PasswordCredential{
			OperatorUserID: operator.ID, Algorithm: authn.PasswordAlgorithmArgon2id, Params: paramsJSON, Salt: salt, Hash: hash, UpdatedAt: now,
		}); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "operators.create", TargetType: "operator", TargetID: operator.ID, Outcome: storage.AuditOutcomeSuccess,
			Details: map[string]any{"username": normalized},
		})
	})
	if errors.Is(err, storage.ErrConflict) {
		return storage.OperatorUser{}, fmt.Errorf("operators: username %q is already in use", normalized)
	}
	if err != nil {
		return storage.OperatorUser{}, err
	}
	return operator, nil
}

// CreateOperatorUser creates a login and links it to the existing operator
// business account in the same transaction. The operator-member role is also
// assigned here so the new credential can never exist without the staff link
// and login audience required by the operator application.
func (s *Service) CreateOperatorUser(ctx context.Context, actor audit.Actor, accountID, username, displayName, password string) (storage.OperatorUser, error) {
	if s.accounts == nil {
		return storage.OperatorUser{}, errors.New("operators: operator account store is required")
	}
	account, err := s.accounts.Get(ctx, accountID)
	if err != nil {
		return storage.OperatorUser{}, err
	}
	if account.State != storage.OperatorAccountStateActive {
		return storage.OperatorUser{}, errors.New("operators: operator account is disabled")
	}

	normalized, err := authn.NormalizeUsername(username)
	if err != nil {
		return storage.OperatorUser{}, err
	}
	if err := authn.ValidatePasswordPolicy(password); err != nil {
		return storage.OperatorUser{}, err
	}
	salt, hash, err := authn.HashPassword(password, authn.DefaultArgon2idParams)
	if err != nil {
		return storage.OperatorUser{}, err
	}
	paramsJSON, err := authn.EncodeParams(authn.DefaultArgon2idParams)
	if err != nil {
		return storage.OperatorUser{}, err
	}
	now := time.Now().UTC()
	user := storage.OperatorUser{
		ID: uuid.Must(uuid.NewV7()).String(), Username: normalized, DisplayName: displayName,
		State: storage.OperatorUserStateActive, CredentialVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.operators.Create(ctx, user); err != nil {
			return err
		}
		if err := s.operators.SetPassword(ctx, storage.PasswordCredential{
			OperatorUserID: user.ID, Algorithm: authn.PasswordAlgorithmArgon2id, Params: paramsJSON,
			Salt: salt, Hash: hash, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if err := s.accounts.AddMembership(ctx, storage.OperatorAccountMembership{
			OperatorAccountID: accountID, OperatorUserID: user.ID,
			State: storage.OperatorAccountMembershipStateActive, CreatedByUserID: actor.OperatorUserID,
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if err := s.roles.AssignOperatorRole(ctx, user.ID, roles.OperatorMemberRoleID); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "operator_users.create", TargetType: "operator_user", TargetID: user.ID,
			Outcome: storage.AuditOutcomeSuccess,
			Details: map[string]any{"username": normalized, "operatorAccountID": accountID},
		})
	})
	if errors.Is(err, storage.ErrConflict) {
		return storage.OperatorUser{}, fmt.Errorf("operators: username %q is already in use", normalized)
	}
	if err != nil {
		return storage.OperatorUser{}, err
	}
	return user, nil
}

func (s *Service) Get(ctx context.Context, id string) (storage.OperatorUser, error) {
	return s.operators.Get(ctx, id)
}

func (s *Service) GetByUsername(ctx context.Context, username string) (storage.OperatorUser, error) {
	return s.operators.GetByUsername(ctx, username)
}

func (s *Service) List(ctx context.Context) ([]storage.OperatorUser, error) {
	return s.operators.List(ctx)
}

// ListOperatorUsers returns only users admitted to the default operator
// account. General control-plane users remain in the central user store but
// are not reported as operator staff.
func (s *Service) ListOperatorUsers(ctx context.Context, accountID string) ([]storage.OperatorUser, error) {
	if s.accounts == nil {
		return nil, errors.New("operators: operator account store is required")
	}
	return s.accounts.ListUsers(ctx, accountID)
}

func (s *Service) UpdateDisplayName(ctx context.Context, actor audit.Actor, id, displayName string) error {
	return s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.operators.UpdateDisplayName(ctx, id, displayName); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "operators.update", TargetType: "operator", TargetID: id, Outcome: storage.AuditOutcomeSuccess,
		})
	})
}

// wouldRemoveLastAdministrator reports whether disabling/demoting operatorUserID
// would leave zero enabled administrators.
func (s *Service) wouldRemoveLastAdministrator(ctx context.Context, operatorUserID string) (bool, error) {
	_, err := s.operators.Get(ctx, operatorUserID)
	if err != nil {
		return false, err
	}
	userRoles, err := s.roles.ListOperatorRoles(ctx, operatorUserID)
	if err != nil {
		return false, err
	}
	isAdmin := false
	for _, r := range userRoles {
		if r.ID == roles.AdministratorRoleID {
			isAdmin = true
			break
		}
	}
	if !isAdmin {
		return false, nil
	}
	count, err := s.operators.CountEnabledAdministrators(ctx, roles.AdministratorRoleID)
	if err != nil {
		return false, err
	}
	return count <= 1, nil
}

// Disable soft-disables an operator, immediately revoking every interactive
// session and API token they own, and refuses to leave the appliance
// without an enabled effective administrator.
func (s *Service) Disable(ctx context.Context, actor audit.Actor, id string) error {
	if blocked, err := s.wouldRemoveLastAdministrator(ctx, id); err != nil {
		return err
	} else if blocked {
		return ErrLastAdministrator
	}

	return s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.operators.SetState(ctx, id, storage.OperatorUserStateDisabled); err != nil {
			return err
		}
		if err := s.operators.BumpCredentialVersion(ctx, id); err != nil {
			return err
		}
		if err := s.sessions.RevokeAllFamiliesForOperator(ctx, id, "operator disabled"); err != nil {
			return err
		}
		if err := s.tokens.RevokeAllForOperator(ctx, id); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "operators.disable", TargetType: "operator", TargetID: id, Outcome: storage.AuditOutcomeSuccess,
		})
	})
}

// Enable re-enables a previously disabled operator. It does not restore any
// revoked session or API token.
func (s *Service) Enable(ctx context.Context, actor audit.Actor, id string) error {
	return s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.operators.SetState(ctx, id, storage.OperatorUserStateActive); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "operators.enable", TargetType: "operator", TargetID: id, Outcome: storage.AuditOutcomeSuccess,
		})
	})
}

// InitiatePasswordReset issues a single-use, 15-minute password-reset
// credential for id, returned once as raw. Administrators never choose or
// view the operator's new password.
func (s *Service) InitiatePasswordReset(ctx context.Context, actor audit.Actor, id string) (raw string, err error) {
	raw, lookupID, secret, err := authn.GenerateResetCredential()
	if err != nil {
		return "", err
	}
	digest := authn.DigestOpaqueCredential(secret, s.keys.RefreshPepper)

	now := time.Now().UTC()
	cred := storage.PasswordResetCredential{
		ID: uuid.Must(uuid.NewV7()).String(), OperatorUserID: id, LookupID: lookupID, Digest: digest,
		CreatedAt: now, ExpiresAt: now.Add(PasswordResetTTL),
	}

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.operators.CreatePasswordReset(ctx, cred); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "operators.password_reset.initiate", TargetType: "operator", TargetID: id, Outcome: storage.AuditOutcomeSuccess,
		})
	})
	if err != nil {
		return "", err
	}
	return raw, nil
}

// ErrInvalidResetCredential covers every way a presented reset credential
// can fail: not found, expired, already used, or a digest mismatch. The
// specific cause is deliberately not distinguished to callers.
var ErrInvalidResetCredential = errors.New("operators: invalid or expired reset credential")

// CompletePasswordReset validates raw against a previously issued
// credential and, if valid, sets newPassword, revokes every session and API
// token the operator owns, and marks the credential used.
func (s *Service) CompletePasswordReset(ctx context.Context, raw, newPassword string) error {
	lookupID, secret, err := authn.ParseResetCredential(raw)
	if err != nil {
		return ErrInvalidResetCredential
	}
	cred, err := s.operators.GetPasswordResetByLookupID(ctx, lookupID)
	if errors.Is(err, storage.ErrNotFound) {
		return ErrInvalidResetCredential
	}
	if err != nil {
		return err
	}
	if cred.UsedAt != nil || time.Now().UTC().After(cred.ExpiresAt) {
		return ErrInvalidResetCredential
	}
	if !authn.VerifyOpaqueCredential(secret, s.keys.RefreshPepper, cred.Digest) {
		return ErrInvalidResetCredential
	}

	if err := s.db.WithTx(ctx, func(ctx context.Context) error {
		return s.operators.MarkPasswordResetUsed(ctx, cred.ID)
	}); err != nil {
		return err
	}

	return s.setPasswordAndRevoke(ctx, audit.Actor{OperatorUserID: cred.OperatorUserID, Type: storage.AuditActorOperator, AuthMethod: "password_reset"}, cred.OperatorUserID, newPassword, "operators.password_reset.complete", "password reset")
}

// SetPasswordDirect sets operatorUserID's password without a reset-credential
// round trip, for the node-local break-glass recovery command. It applies
// the same policy validation and session/token revocation as
// CompletePasswordReset.
func (s *Service) SetPasswordDirect(ctx context.Context, actor audit.Actor, operatorUserID, newPassword string) error {
	return s.setPasswordAndRevoke(ctx, actor, operatorUserID, newPassword, "operators.password_reset.break_glass", "password reset")
}

// ChangePassword verifies currentPassword for operatorUserID and, on success, sets
// newPassword, bumps credential version, and revokes every session and API
// token the operator owns. Callers must already have authenticated as operatorUserID
// (interactive session). Wrong current passwords return
// authn.ErrInvalidCredentials without revealing whether the account exists.
func (s *Service) ChangePassword(ctx context.Context, actor audit.Actor, operatorUserID, currentPassword, newPassword string) error {
	if currentPassword == "" || newPassword == "" {
		return fmt.Errorf("operators: currentPassword and newPassword are required")
	}
	if currentPassword == newPassword {
		return fmt.Errorf("operators: new password must differ from the current password")
	}

	cred, err := s.operators.GetPasswordCredential(ctx, operatorUserID)
	if errors.Is(err, storage.ErrNotFound) {
		return authn.ErrInvalidCredentials
	}
	if err != nil {
		return err
	}
	params, err := authn.DecodeParams(cred.Params)
	if err != nil {
		return err
	}
	if !authn.VerifyPassword(currentPassword, cred.Salt, cred.Hash, params) {
		return authn.ErrInvalidCredentials
	}

	return s.setPasswordAndRevoke(ctx, actor, operatorUserID, newPassword, "operators.password.change", "password change")
}

// setPasswordAndRevoke validates newPassword, sets it, bumps the operator's
// credential version, and revokes every session and API token they own, all
// in one transaction, then records a high-severity audit event under
// action.
func (s *Service) setPasswordAndRevoke(ctx context.Context, actor audit.Actor, operatorUserID, newPassword, action, revokeReason string) error {
	if err := authn.ValidatePasswordPolicy(newPassword); err != nil {
		return err
	}
	salt, hash, err := authn.HashPassword(newPassword, authn.DefaultArgon2idParams)
	if err != nil {
		return err
	}
	paramsJSON, err := authn.EncodeParams(authn.DefaultArgon2idParams)
	if err != nil {
		return err
	}

	return s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.operators.SetPassword(ctx, storage.PasswordCredential{
			OperatorUserID: operatorUserID, Algorithm: authn.PasswordAlgorithmArgon2id, Params: paramsJSON, Salt: salt, Hash: hash,
		}); err != nil {
			return err
		}
		if err := s.operators.BumpCredentialVersion(ctx, operatorUserID); err != nil {
			return err
		}
		if err := s.sessions.RevokeAllFamiliesForOperator(ctx, operatorUserID, revokeReason); err != nil {
			return err
		}
		if err := s.tokens.RevokeAllForOperator(ctx, operatorUserID); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: action, TargetType: "operator", TargetID: operatorUserID,
			Outcome: storage.AuditOutcomeSuccess, Severity: storage.AuditSeverityHigh,
		})
	})
}

// Unlock clears any durable login-throttle lockout for username, used by
// the node-local break-glass recovery command.
func (s *Service) Unlock(ctx context.Context, actor audit.Actor, username string) error {
	return s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.throttle.Reset(ctx, username); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "operators.unlock", TargetType: "operator", TargetID: username, Outcome: storage.AuditOutcomeSuccess,
		})
	})
}
