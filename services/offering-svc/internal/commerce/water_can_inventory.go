package commerce

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
)

const maxCanMovement = maxWaterDeliveryQuantity * maxCartLines

type WaterCanInventory struct {
	ProviderID   string `json:"provider_id"`
	ProviderName string `json:"provider_name"`
	Tracked      bool   `json:"tracked"`
	Opening      int64  `json:"opening_cans"`
	Delivered    int64  `json:"delivered_cans"`
	Returned     int64  `json:"returned_cans"`
	Held         int64  `json:"cans_with_customer"`
}

type WaterCanBalance struct {
	Tracked bool  `json:"tracked"`
	Held    int64 `json:"cans_with_customer"`
}

type WaterCanReturn struct {
	ProviderID string `json:"provider_id"`
	OrderID    string `json:"order_id"`
	Returned   int64  `json:"empty_cans_returned"`
	Opening    *int64 `json:"opening_cans,omitempty"`
}

func canCount(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func validCanCount(value *int64) bool {
	return value == nil || (*value >= 0 && *value <= maxCanMovement)
}

// Read and compare the immutable movement for a retry. A new event may not
// alter delivered amounts or counts posted by an earlier request.
func (s khataScope) checkCanMovement(ctx context.Context, tx *sql.Tx, key, order string, delivered, returned, opening int64) error {
	var savedOrder string
	var savedDelivered, savedReturned, savedOpening int64
	err := tx.QueryRowContext(ctx, `SELECT order_id,delivered_cans,returned_cans,opening_cans
		FROM offering_water_can_movements WHERE account_id=$1 AND user_id=$2 AND provider_id=$3 AND movement_key=$4`,
		s.account, s.user, s.provider, key).Scan(&savedOrder, &savedDelivered, &savedReturned, &savedOpening)
	if err != nil {
		return err
	}
	if savedOrder != order || savedDelivered != delivered || savedReturned != returned || savedOpening != opening {
		return foundation.ErrConflict
	}
	return nil
}

// Serialize physical movements across currencies while preserving the existing
// monetary lock used by delivery and payment transactions.
func (s khataScope) recordCanMovement(ctx context.Context, tx *sql.Tx, key, order, actor string, delivered, returned int64, opening *int64, at time.Time) error {
	lockKey := "water-cans:" + s.account + ":" + s.provider + ":" + s.user
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, lockKey); err != nil {
		return err
	}
	if err := s.checkCanMovement(ctx, tx, key, order, delivered, returned, canCount(opening)); !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var tracked bool
	var held int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*)>0, COALESCE(SUM(opening_cans+delivered_cans-returned_cans),0)::bigint
		FROM offering_water_can_movements WHERE account_id=$1 AND user_id=$2 AND provider_id=$3`, s.account, s.user, s.provider).Scan(&tracked, &held); err != nil {
		return err
	}
	if tracked && opening != nil {
		return foundation.ErrConflict
	}
	available, ok := safeAdd(held, canCount(opening)+delivered)
	if !ok || returned > available {
		return foundation.ErrConflict
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO offering_water_can_movements
		(account_id,user_id,provider_id,movement_key,order_id,provider_name,opening_cans,delivered_cans,returned_cans,recorded_by,recorded_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		s.account, s.user, s.provider, key, order, s.name, canCount(opening), delivered, returned, actor, at)
	return err
}

func (s *PostgresStore) RecordWaterCanReturn(ctx context.Context, actor, key string, in WaterCanReturn) error {
	if in.Returned <= 0 || !validCanCount(&in.Returned) || !validCanCount(in.Opening) || !keyPattern.MatchString(key) {
		return foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, in.ProviderID, false, true); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Lock the anchor order before the physical account, in the same order as
	// delivery confirmation. The movement's foreign key also uses this order.
	scope, _, err := readWaterOrder(ctx, tx, in.ProviderID, in.OrderID, true)
	if err != nil {
		return err
	}
	if err := scope.recordCanMovement(ctx, tx, "return:"+key, in.OrderID, actor, 0, in.Returned, in.Opening, time.Now()); err != nil {
		return err
	}
	return tx.Commit()
}

func readCanInventory(ctx context.Context, tx *sql.Tx, scope khataScope, month string) ([]WaterCanInventory, error) {
	start, err := time.ParseInLocation("2006-01", month, khataTime)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 1, 0)
	rows, err := tx.QueryContext(ctx, `SELECT provider_id,(array_agg(provider_name ORDER BY recorded_at DESC))[1],
		(COALESCE(SUM(opening_cans),0)+COALESCE(SUM(delivered_cans-returned_cans) FILTER (WHERE recorded_at<$4),0))::bigint,
		COALESCE(SUM(delivered_cans) FILTER (WHERE recorded_at>=$4),0)::bigint,
		COALESCE(SUM(returned_cans) FILTER (WHERE recorded_at>=$4),0)::bigint,
		SUM(opening_cans+delivered_cans-returned_cans)::bigint
		FROM offering_water_can_movements WHERE account_id=$1 AND user_id=$2 AND ($3='' OR provider_id=$3) AND recorded_at<$5
		GROUP BY provider_id ORDER BY provider_id`, scope.account, scope.user, scope.provider, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []WaterCanInventory{}
	for rows.Next() {
		row := WaterCanInventory{Tracked: true}
		if err := rows.Scan(&row.ProviderID, &row.ProviderName, &row.Opening, &row.Delivered, &row.Returned, &row.Held); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if scope.provider != "" && len(result) == 0 {
		result = append(result, WaterCanInventory{ProviderID: scope.provider, ProviderName: scope.name})
	}
	return result, rows.Err()
}
