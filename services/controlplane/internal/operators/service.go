// Package operators owns operator-account business logic above storage.OperatorStore:
// creation, profile updates, disable/enable, self-service password change,
// and administrator-initiated password reset, including the invariants that
// keep the appliance from ever losing its last enabled administrator.
package operators

import (
	"context"
	"errors"
	"fmt"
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

// PasswordResetTTL is the fixed ADR 0010 lifetime for an
// administrator-issued password-reset credential.
const PasswordResetTTL = 15 * time.Minute

// Service implements the operator lifecycle business logic described above.
type Service struct {
	db        storage.DB
	operators storage.OperatorStore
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
	operators storage.OperatorStore,
	roles storage.RoleStore,
	tokens storage.TokenStore,
	sessions storage.SessionStore,
	throttle storage.ThrottleStore,
	recorder *audit.Recorder,
	keyMaterial *keys.Material,
) *Service {
	return &Service{db: db, operators: operators, roles: roles, tokens: tokens, sessions: sessions, throttle: throttle, audit: recorder, keys: keyMaterial}
}

// Create validates and creates a new local operator with a password credential.
// It does not assign any role; callers assign roles separately (bootstrap
// assigns administrator directly).
func (s *Service) Create(ctx context.Context, actor audit.Actor, username, displayName, password string) (storage.Operator, error) {
	return s.CreateInTenant(ctx, actor, storage.DefaultTenantID, username, displayName, password)
}

// CreateInTenant validates and creates a local operator bound to exactly one
// tenant. The tenant is supplied by trusted server-side authorization context;
// callers must not take it from a browser request body or header.
func (s *Service) CreateInTenant(ctx context.Context, actor audit.Actor, tenantID, username, displayName, password string) (storage.Operator, error) {
	if tenantID == "" {
		tenantID = storage.DefaultTenantID
	}
	normalized, err := authn.NormalizeUsername(username)
	if err != nil {
		return storage.Operator{}, err
	}
	if err := authn.ValidatePasswordPolicy(password); err != nil {
		return storage.Operator{}, err
	}

	salt, hash, err := authn.HashPassword(password, authn.DefaultArgon2idParams)
	if err != nil {
		return storage.Operator{}, err
	}
	paramsJSON, err := authn.EncodeParams(authn.DefaultArgon2idParams)
	if err != nil {
		return storage.Operator{}, err
	}

	now := time.Now().UTC()
	operator := storage.Operator{
		ID: uuid.Must(uuid.NewV7()).String(), Username: normalized, DisplayName: displayName, TenantID: tenantID,
		State: storage.OperatorStateActive, CredentialVersion: 1, CreatedAt: now, UpdatedAt: now,
	}

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.operators.Create(ctx, operator); err != nil {
			return err
		}
		if err := s.operators.SetPassword(ctx, storage.PasswordCredential{
			OperatorID: operator.ID, Algorithm: authn.PasswordAlgorithmArgon2id, Params: paramsJSON, Salt: salt, Hash: hash, UpdatedAt: now,
		}); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "operators.create", TargetType: "operator", TargetID: operator.ID, Outcome: storage.AuditOutcomeSuccess,
			Details: map[string]any{"username": normalized},
		})
	})
	if errors.Is(err, storage.ErrConflict) {
		return storage.Operator{}, fmt.Errorf("operators: username %q is already in use", normalized)
	}
	if err != nil {
		return storage.Operator{}, err
	}
	return operator, nil
}

func (s *Service) Get(ctx context.Context, id string) (storage.Operator, error) {
	return s.operators.Get(ctx, id)
}

// GetInTenant returns an operator only when it belongs to tenantID. A tenant
// mismatch is reported as not found so callers cannot use this API to probe
// operator accounts owned by another tenant.
func (s *Service) GetInTenant(ctx context.Context, id, tenantID string) (storage.Operator, error) {
	operator, err := s.operators.Get(ctx, id)
	if err != nil {
		return storage.Operator{}, err
	}
	if tenantID == "" {
		tenantID = storage.DefaultTenantID
	}
	if operator.TenantID != tenantID {
		return storage.Operator{}, storage.ErrNotFound
	}
	return operator, nil
}

func (s *Service) GetByUsername(ctx context.Context, username string) (storage.Operator, error) {
	return s.operators.GetByUsername(ctx, username)
}

func (s *Service) List(ctx context.Context) ([]storage.Operator, error) {
	return s.operators.List(ctx)
}

// ListInTenant returns only the operators in the authenticated tenant scope.
func (s *Service) ListInTenant(ctx context.Context, tenantID string) ([]storage.Operator, error) {
	if tenantID == "" {
		tenantID = storage.DefaultTenantID
	}
	operators, err := s.operators.List(ctx)
	if err != nil {
		return nil, err
	}
	filtered := operators[:0]
	for _, operator := range operators {
		if operator.TenantID == tenantID {
			filtered = append(filtered, operator)
		}
	}
	return filtered, nil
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

// wouldRemoveLastAdministrator reports whether disabling/demoting operatorID
// would leave zero enabled administrators.
func (s *Service) wouldRemoveLastAdministrator(ctx context.Context, operatorID string) (bool, error) {
	operator, err := s.operators.Get(ctx, operatorID)
	if err != nil {
		return false, err
	}
	userRoles, err := s.roles.ListOperatorRoles(ctx, operatorID)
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
	count, err := s.operators.CountEnabledAdministrators(ctx, operator.TenantID, roles.AdministratorRoleID)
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
		if err := s.operators.SetState(ctx, id, storage.OperatorStateDisabled); err != nil {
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
		if err := s.operators.SetState(ctx, id, storage.OperatorStateActive); err != nil {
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
		ID: uuid.Must(uuid.NewV7()).String(), OperatorID: id, LookupID: lookupID, Digest: digest,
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

	return s.setPasswordAndRevoke(ctx, audit.Actor{OperatorID: cred.OperatorID, Type: storage.AuditActorOperator, AuthMethod: "password_reset"}, cred.OperatorID, newPassword, "operators.password_reset.complete", "password reset")
}

// SetPasswordDirect sets operatorID's password without a reset-credential
// round trip, for the node-local break-glass recovery command. It applies
// the same policy validation and session/token revocation as
// CompletePasswordReset.
func (s *Service) SetPasswordDirect(ctx context.Context, actor audit.Actor, operatorID, newPassword string) error {
	return s.setPasswordAndRevoke(ctx, actor, operatorID, newPassword, "operators.password_reset.break_glass", "password reset")
}

// ChangePassword verifies currentPassword for operatorID and, on success, sets
// newPassword, bumps credential version, and revokes every session and API
// token the operator owns. Callers must already have authenticated as operatorID
// (interactive session). Wrong current passwords return
// authn.ErrInvalidCredentials without revealing whether the account exists.
func (s *Service) ChangePassword(ctx context.Context, actor audit.Actor, operatorID, currentPassword, newPassword string) error {
	if currentPassword == "" || newPassword == "" {
		return fmt.Errorf("operators: currentPassword and newPassword are required")
	}
	if currentPassword == newPassword {
		return fmt.Errorf("operators: new password must differ from the current password")
	}

	cred, err := s.operators.GetPasswordCredential(ctx, operatorID)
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

	return s.setPasswordAndRevoke(ctx, actor, operatorID, newPassword, "operators.password.change", "password change")
}

// setPasswordAndRevoke validates newPassword, sets it, bumps the operator's
// credential version, and revokes every session and API token they own, all
// in one transaction, then records a high-severity audit event under
// action.
func (s *Service) setPasswordAndRevoke(ctx context.Context, actor audit.Actor, operatorID, newPassword, action, revokeReason string) error {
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
			OperatorID: operatorID, Algorithm: authn.PasswordAlgorithmArgon2id, Params: paramsJSON, Salt: salt, Hash: hash,
		}); err != nil {
			return err
		}
		if err := s.operators.BumpCredentialVersion(ctx, operatorID); err != nil {
			return err
		}
		if err := s.sessions.RevokeAllFamiliesForOperator(ctx, operatorID, revokeReason); err != nil {
			return err
		}
		if err := s.tokens.RevokeAllForOperator(ctx, operatorID); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: action, TargetType: "operator", TargetID: operatorID,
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
