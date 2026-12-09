package operators

import (
	"context"
	"errors"
	"strings"

	"appliance-code/services/controlplane/internal/storage"
)

// ResolveActiveAccount validates an account selected by provisioning or trusted
// authentication. It never chooses an account from a browser preference.
func ResolveActiveAccount(ctx context.Context, accounts storage.OperatorAccountStore, id string) (storage.OperatorAccount, error) {
	if accounts == nil {
		return storage.OperatorAccount{}, errors.New("operators: operator account store is required")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return storage.OperatorAccount{}, ErrOperatorAccountResolution
	}
	account, err := accounts.Get(ctx, id)
	if err != nil {
		return storage.OperatorAccount{}, err
	}
	if account.ID != id || account.State != storage.OperatorAccountStateActive {
		return storage.OperatorAccount{}, errors.New("operators: operator account is unavailable")
	}
	return account, nil
}
