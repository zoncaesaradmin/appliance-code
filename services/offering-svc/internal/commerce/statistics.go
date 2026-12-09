package commerce

import (
	"context"
	"fmt"
	"time"
)

type OrderStatusCounts struct {
	Submitted    int64 `json:"submitted"`
	Acknowledged int64 `json:"acknowledged"`
	Accepted     int64 `json:"accepted"`
	Fulfilled    int64 `json:"fulfilled"`
	Declined     int64 `json:"declined"`
	Cancelled    int64 `json:"cancelled"`
}

type OfferingOrderStatistics struct {
	CatalogSlug       string            `json:"catalog_slug"`
	ReceivedToday     int64             `json:"received_today"`
	ReceivedThisMonth int64             `json:"received_this_month"`
	Total             int64             `json:"total"`
	ByStatus          OrderStatusCounts `json:"by_status"`
}

// ProviderOrderStatistics aggregates one row per order and catalog slug,
// including historical orders for listings that have since been archived.
// Account and provider come from an authorized provider context.
func (s *PostgresStore) ProviderOrderStatistics(ctx context.Context, account, provider string) ([]OfferingOrderStatistics, error) {
	now := time.Now().UTC()
	day := now.Truncate(24 * time.Hour)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	rows, err := s.db.QueryContext(ctx, `
		WITH catalog_orders AS (
			SELECT DISTINCT f.catalog_slug, o.id, o.created_at, o.status
			FROM offering_orders o
			JOIN offering_order_lines l ON l.order_id = o.id
			JOIN offering_offerings f ON f.id = l.offering_id AND f.provider_id = o.provider_id
			WHERE o.operator_account_id = $1 AND o.provider_id = $2
		)
		SELECT catalog_slug,
			count(*) FILTER (WHERE created_at >= $3 AND created_at < $4),
			count(*) FILTER (WHERE created_at >= $5 AND created_at < $6),
			count(*),
			count(*) FILTER (WHERE status = 'submitted'),
			count(*) FILTER (WHERE status = 'acknowledged'),
			count(*) FILTER (WHERE status = 'accepted'),
			count(*) FILTER (WHERE status = 'fulfilled'),
			count(*) FILTER (WHERE status = 'declined'),
			count(*) FILTER (WHERE status = 'cancelled')
		FROM catalog_orders
		GROUP BY catalog_slug
		ORDER BY catalog_slug
	`, account, provider, day, day.AddDate(0, 0, 1), month, month.AddDate(0, 1, 0))
	if err != nil {
		return nil, fmt.Errorf("read provider order statistics: %w", err)
	}
	defer rows.Close()

	items := []OfferingOrderStatistics{}
	for rows.Next() {
		var item OfferingOrderStatistics
		counts := &item.ByStatus
		if err := rows.Scan(
			&item.CatalogSlug, &item.ReceivedToday, &item.ReceivedThisMonth, &item.Total,
			&counts.Submitted, &counts.Acknowledged, &counts.Accepted, &counts.Fulfilled, &counts.Declined, &counts.Cancelled,
		); err != nil {
			return nil, fmt.Errorf("scan provider order statistics: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
