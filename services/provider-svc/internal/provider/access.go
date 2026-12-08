package provider

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Access is the provider-owned authorization projection consumed by other services.
// It contains no credentials or storage-specific membership records.
type Access struct {
	ProviderID        string `json:"provider_id"`
	OperatorAccountID string `json:"operator_account_id"`
	Name              string `json:"name"`
	Role              string `json:"role,omitempty"`
	Active            bool   `json:"active"`
}

func (s *PostgresStore) ResolveAccess(ctx context.Context, providerID, actorID string) (Access, error) {
	if !idPattern.MatchString(providerID) || (actorID != "" && !actorIDPattern.MatchString(actorID)) {
		return Access{}, ErrForbidden
	}
	var a Access
	err := s.db.QueryRowContext(ctx, `SELECT id,operator_account_id,name,active FROM provider_providers WHERE id=$1`, providerID).Scan(&a.ProviderID, &a.OperatorAccountID, &a.Name, &a.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return Access{}, ErrNotFound
	}
	if err != nil {
		return Access{}, fmt.Errorf("resolve provider: %w", err)
	}
	if actorID != "" {
		if !a.Active {
			return Access{}, ErrForbidden
		}
		err = s.db.QueryRowContext(ctx, `SELECT role FROM provider_memberships WHERE provider_id=$1 AND user_id=$2 AND active`, providerID, actorID).Scan(&a.Role)
		if errors.Is(err, sql.ErrNoRows) {
			return Access{}, ErrForbidden
		}
		if err != nil {
			return Access{}, fmt.Errorf("resolve membership: %w", err)
		}
	}
	return a, nil
}

func (s *PostgresStore) ListOperator(ctx context.Context, accountID string) ([]Provider, error) {
	if !operatorAccountIDPattern.MatchString(accountID) {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,operator_account_id,name,description,active,created_at,updated_at FROM provider_providers WHERE operator_account_id=$1 ORDER BY created_at,id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Provider, 0)
	for rows.Next() {
		var p Provider
		if err := rows.Scan(&p.ID, &p.OperatorAccountID, &p.Name, &p.Description, &p.Active, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
