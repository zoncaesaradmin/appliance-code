package foundation

import (
	"context"
	"database/sql"
)

const RecentPendingLimit = 5

type ProviderStatistics struct {
	OperatorAccountID string `json:"operator_account_id"`
	ProviderCount     int64  `json:"provider_count"`
}

// ProviderStatisticsReader is an optional owner projection, separate from
// membership/admission. Its failure never converts a missing count into zero.
type ProviderStatisticsReader interface {
	Statistics(context.Context, string) (ProviderStatistics, error)
}

type OperatorOverview struct {
	PendingRequestCount         int64           `json:"pending_request_count"`
	EnabledOfferingCount        int64           `json:"enabled_offering_count"`
	ProviderCount               *int64          `json:"provider_count"`
	ProviderStatisticsAvailable bool            `json:"provider_statistics_available"`
	RecentPendingRequests       []AccessRequest `json:"recent_pending_requests"`
}

// Overview uses two fixed owner queries, returns at most five request rows, and
// makes at most one provider-owner count call. It does not traverse queue pages
// or enrich each row. This informational projection deliberately omits provider
// names and actions; detail endpoints resolve live permissions for mutations.
func (s *PostgresStore) Overview(ctx context.Context, actor string) (OperatorOverview, error) {
	result := OperatorOverview{RecentPendingRequests: []AccessRequest{}}
	account := OperatorAccount(ctx)
	if !actorIDPattern.MatchString(actor) || account == "" {
		return result, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM offering_access_requests r JOIN offering_participations p ON p.current_request_id=r.id AND p.operator_account_id=r.operator_account_id AND p.provider_id=r.provider_id AND p.catalog_slug=r.catalog_slug WHERE r.operator_account_id=$1 AND r.status='pending'),
 (SELECT count(DISTINCT c.catalog_slug) FROM offering_operator_catalog c JOIN offering_catalog d ON d.slug=c.catalog_slug AND c.provider_type=ANY(d.provider_types) WHERE c.operator_account_id=$1 AND c.enabled)`, account).Scan(&result.PendingRequestCount, &result.EnabledOfferingCount)
	if err != nil {
		return result, err
	}
	rows, err := tx.QueryContext(ctx, accessSelect+` WHERE r.operator_account_id=$1 AND r.status='pending' AND p.current_request_id=r.id ORDER BY r.requested_at DESC,r.id DESC LIMIT $2`, account, RecentPendingLimit)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		item, err := scanAccess(rows)
		if err != nil {
			rows.Close()
			return result, err
		}
		item.AuthorizedActions = []string{}
		result.RecentPendingRequests = append(result.RecentPendingRequests, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	if err = tx.Commit(); err != nil {
		return result, err
	}
	if owner, ok := s.providers.(ProviderStatisticsReader); ok {
		statistics, err := owner.Statistics(ctx, account)
		if err == nil && statistics.OperatorAccountID == account && statistics.ProviderCount >= 0 {
			result.ProviderCount = &statistics.ProviderCount
			result.ProviderStatisticsAvailable = true
		}
	}
	return result, nil
}
