package provider

import "context"

type Statistics struct {
	OperatorAccountID string `json:"operator_account_id"`
	ProviderCount     int64  `json:"provider_count"`
}

// Count active provider organizations by their authoritative owning account.
// No membership or participation tables from another service are consulted.
func (s *PostgresStore) Statistics(ctx context.Context, account string) (Statistics, error) {
	result := Statistics{OperatorAccountID: account}
	if !operatorAccountIDPattern.MatchString(account) {
		return result, ErrForbidden
	}
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM provider_providers WHERE operator_account_id=$1 AND active`, account).Scan(&result.ProviderCount)
	return result, err
}
