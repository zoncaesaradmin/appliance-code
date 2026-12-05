// Package bootstrap implements the one-time day-0 initialization the plan
// requires: create the first administrator and mark bootstrap consumed
// atomically. It succeeds only when no user exists yet, and it is not a
// normal administrative workflow once the control plane is healthy.
package bootstrap

import (
	"context"
	"errors"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/operators"
	"appliance-code/services/controlplane/internal/roles"
	"appliance-code/services/controlplane/internal/storage"
)

// ErrAlreadyInitialized is returned when Init is called against a database
// that already has at least one user.
var ErrAlreadyInitialized = errors.New("bootstrap: appliance is already initialized")

// Result reports the created appliance administrator's identity. This user is
// deliberately not an operator staff member.
type Result struct {
	AdminUserID string
	Username    string
}

// Initialized reports whether a non-system user exists, meaning the appliance
// has completed first-admin setup.
func Initialized(ctx context.Context, operatorStore storage.OperatorUserStore) (bool, error) {
	existing, err := operatorStore.List(ctx)
	if err != nil {
		return false, err
	}
	for _, user := range existing {
		if user.Username != authn.GuestUsername {
			return true, nil
		}
	}
	return false, nil
}

// Init creates the first administrator user and its administrator role
// assignment in one transaction, refusing to run if any user already
// exists. It never overwrites or reinitializes an already-initialized
// appliance.
func Init(ctx context.Context, db storage.DB, operatorStore storage.OperatorUserStore, accountStore storage.OperatorAccountStore, roleStore storage.RoleStore, operatorsSvc *operators.Service, adminUsername, adminPassword, displayName string) (Result, error) {
	var result Result
	err := db.WithTx(ctx, func(ctx context.Context) error {
		existing, err := operatorStore.List(ctx)
		if err != nil {
			return err
		}
		for _, user := range existing {
			if user.Username != authn.GuestUsername {
				return ErrAlreadyInitialized
			}
		}

		user, err := operatorsSvc.Create(ctx, audit.Actor{Type: storage.AuditActorSystem, AuthMethod: "bootstrap"}, adminUsername, displayName, adminPassword)
		if err != nil {
			return err
		}

		if err := accountStore.Create(ctx, storage.OperatorAccount{
			ID: storage.DefaultOperatorAccountID, DisplayName: "Default operator",
			State: storage.OperatorAccountStateActive, CreatedByUserID: user.ID,
		}); err != nil {
			return err
		}

		if err := roleStore.AssignOperatorRole(ctx, user.ID, roles.AdministratorRoleID); err != nil {
			return err
		}

		result = Result{AdminUserID: user.ID, Username: user.Username}
		return nil
	})
	return result, err
}
