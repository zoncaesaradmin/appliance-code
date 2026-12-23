package commerce

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
)

type WaterDeliveryChange struct {
	Previous WaterWindow `json:"previous"`
	Changed  time.Time   `json:"changed_at"`
}

func (schedule WaterSchedule) replacementWindow(now, previousStart time.Time, pending bool) *WaterWindow {
	cutoff := previousStart.Add(-waterCutoff)
	if pending {
		// A restored window can serve a waiting order if its cutoff is still open.
		cutoff = cutoff.Add(-time.Nanosecond)
	}
	if now.Before(cutoff) {
		now = cutoff
	}
	available := schedule.availability(now)
	if available == nil || len(available.Windows) == 0 {
		return nil
	}
	return &available.Windows[0]
}

// updateWaterAssignments runs under the provider and Zonity schedule lock. A
// nil source resolves orders already waiting for a new window.
func updateWaterAssignments(ctx context.Context, tx *sql.Tx, account, provider, zone string, schedule WaterSchedule, source *WaterWindow, now time.Time) error {
	var start, end *time.Time
	if source != nil {
		start, end = &source.Start, &source.End
	}
	rows, err := tx.QueryContext(ctx, `SELECT o.id, COALESCE(w.window_start,c.previous_start), COALESCE(w.window_end,c.previous_end)
		FROM offering_orders o
		LEFT JOIN offering_water_order_windows w ON w.order_id=o.id
		LEFT JOIN offering_water_delivery_changes c ON c.order_id=o.id
		WHERE o.operator_account_id=$1 AND o.provider_id=$2 AND o.geo_zone_id=$3
		AND o.status IN ('submitted','acknowledged','accepted')
		AND (($4::timestamptz IS NULL AND w.order_id IS NULL AND c.order_id IS NOT NULL)
		  OR (w.window_start=$4 AND w.window_end=$5))
		ORDER BY o.id FOR UPDATE OF o`, account, provider, zone, start, end)
	if err != nil {
		return err
	}
	type affectedOrder struct {
		id       string
		previous WaterWindow
	}
	var orders []affectedOrder
	for rows.Next() {
		var order affectedOrder
		if err := rows.Scan(&order.id, &order.previous.Start, &order.previous.End); err != nil {
			rows.Close()
			return err
		}
		orders = append(orders, order)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, order := range orders {
		next := schedule.replacementWindow(now, order.previous.Start, source == nil)
		if next == nil && source == nil {
			continue
		}
		if next == nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM offering_water_order_windows WHERE order_id=$1`, order.id); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `INSERT INTO offering_water_order_windows (order_id,window_start,window_end)
			VALUES($1,$2,$3) ON CONFLICT(order_id) DO UPDATE SET window_start=excluded.window_start,window_end=excluded.window_end`,
			order.id, next.Start, next.End); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO offering_water_delivery_changes (order_id,previous_start,previous_end,changed_at)
			VALUES ($1,$2,$3,$4) ON CONFLICT(order_id) DO UPDATE SET
			previous_start=excluded.previous_start,previous_end=excluded.previous_end,changed_at=excluded.changed_at`,
			order.id, order.previous.Start, order.previous.End, now); err != nil {
			return err
		}
	}
	return nil
}

// CancelChangedWaterOrder lets customers decline a changed delivery for an
// open order they own, including an order still waiting for a new window.
func (s *PostgresStore) CancelChangedWaterOrder(ctx context.Context, customer, id string) error {
	account := foundation.OperatorAccount(ctx)
	if account == "" || !actorIDPattern.MatchString(customer) || !idPattern.MatchString(id) {
		return foundation.ErrInvalid
	}
	var saved string
	err := s.db.QueryRowContext(ctx, `UPDATE offering_orders o SET status='cancelled',
		updated_at=CASE WHEN o.status='cancelled' THEN o.updated_at ELSE now() END
		WHERE o.id=$1 AND o.operator_account_id=$2 AND o.user_id=$3
		AND o.status IN ('submitted','acknowledged','accepted','cancelled')
		AND EXISTS (SELECT 1 FROM offering_water_delivery_changes c WHERE c.order_id=o.id)
		RETURNING o.id`, id, account, customer).Scan(&saved)
	if errors.Is(err, sql.ErrNoRows) {
		return foundation.ErrNotFound
	}
	return err
}
