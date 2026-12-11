package provider

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// Access is the provider-owned authorization projection consumed by other services.
// It contains no credentials or storage-specific membership records.
type Access struct {
	ProviderID        string          `json:"provider_id"`
	OperatorAccountID string          `json:"operator_account_id"`
	Name              string          `json:"name"`
	Role              string          `json:"role,omitempty"`
	Active            bool            `json:"active"`
	Settings          *Settings       `json:"settings,omitempty"`
	ProviderType      string          `json:"provider_type"`
	ManagedZonities   []ManagedZonity `json:"managed_zonities"`
}

func (s *PostgresStore) ResolveAccess(ctx context.Context, providerID, actorID string) (Access, error) {
	if !idPattern.MatchString(providerID) || (actorID != "" && !actorIDPattern.MatchString(actorID)) {
		return Access{}, ErrForbidden
	}
	var a Access
	var managedZonities []byte
	err := s.db.QueryRowContext(ctx, `SELECT id,operator_account_id,name,active,provider_type,managed_zonities FROM provider_providers WHERE id=$1`, providerID).Scan(&a.ProviderID, &a.OperatorAccountID, &a.Name, &a.Active, &a.ProviderType, &managedZonities)
	if errors.Is(err, sql.ErrNoRows) {
		return Access{}, ErrNotFound
	}
	if err != nil {
		return Access{}, fmt.Errorf("resolve provider: %w", err)
	}
	if err := json.Unmarshal(managedZonities, &a.ManagedZonities); err != nil {
		return Access{}, fmt.Errorf("decode managed Zonities: %w", err)
	}
	if actorID != "" {
		if !a.Active {
			return Access{}, ErrForbidden
		}
		var settings []byte
		err = s.db.QueryRowContext(ctx, `SELECT m.role, CASE WHEN m.role='provider-admin' THEN p.settings END
			FROM provider_memberships m JOIN provider_providers p ON p.id=m.provider_id
			WHERE m.provider_id=$1 AND m.user_id=$2 AND m.active AND p.active`, providerID, actorID).Scan(&a.Role, &settings)
		if errors.Is(err, sql.ErrNoRows) {
			return Access{}, ErrForbidden
		}
		if err != nil {
			return Access{}, fmt.Errorf("resolve membership: %w", err)
		}
		if len(settings) != 0 {
			if err := json.Unmarshal(settings, &a.Settings); err != nil {
				return Access{}, fmt.Errorf("decode provider settings: %w", err)
			}
		}
	}
	return a, nil
}

func (s *PostgresStore) ListOperator(ctx context.Context, accountID string) ([]Provider, error) {
	if !operatorAccountIDPattern.MatchString(accountID) {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,operator_account_id,name,description,active,created_at,updated_at,settings,provider_type,managed_zonities FROM provider_providers WHERE operator_account_id=$1 ORDER BY created_at,id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Provider, 0)
	for rows.Next() {
		var p Provider
		if err := scanProvider(rows, &p); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
