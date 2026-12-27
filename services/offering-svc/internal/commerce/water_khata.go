package commerce

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"appliance-code/services/offering-svc/internal/foundation"
)

const waterOrderSlug = `COALESCE((SELECT p.catalog_slug FROM offering_purchase_orders p WHERE p.order_id=o.id),
	(SELECT CASE WHEN count(DISTINCT f.catalog_slug)=1 THEN min(f.catalog_slug) END
	 FROM offering_order_lines l JOIN offering_offerings f ON f.id=l.offering_id WHERE l.order_id=o.id),'')`
const maxWaterDeliveryQuantity = 1000

var khataTime = time.FixedZone("IST", 5*60*60+30*60)

type DeliveredLine struct {
	Number int  `json:"line_number"`
	Count  *int `json:"quantity"`
}

type WaterKhataPayment struct {
	ProviderID string `json:"provider_id"`
	OrderID    string `json:"order_id"`
	Amount     int64  `json:"amount_minor"`
	Reference  string `json:"reference"`
}

type WaterKhataAccount struct {
	ProviderID   string `json:"provider_id"`
	ProviderName string `json:"provider_name"`
	Currency     string `json:"currency"`
	Opening      int64  `json:"opening_minor"`
	Cans         int64  `json:"cans"`
	Charges      int64  `json:"charges_minor"`
	Payments     int64  `json:"payments_minor"`
	Balance      int64  `json:"balance_minor"`
}

type WaterKhata struct {
	PaymentsEnabled bool                `json:"payments_enabled,omitempty"`
	Month           string              `json:"month"`
	CurrentMonth    string              `json:"current_month"`
	Accounts        []WaterKhataAccount `json:"accounts"`
	CanInventory    []WaterCanInventory `json:"can_inventory"`
}

type khataScope struct {
	account, user, provider, currency, name string
}

type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readWaterOrder(ctx context.Context, db rowReader, provider, id string, lock bool) (khataScope, string, error) {
	scope := khataScope{account: foundation.OperatorAccount(ctx), provider: provider}
	if scope.account == "" || !idPattern.MatchString(provider) || !idPattern.MatchString(id) {
		return scope, "", foundation.ErrInvalid
	}
	query := `SELECT o.user_id,o.currency,COALESCE(p.provider_name,''),o.status FROM offering_orders o
		LEFT JOIN offering_purchase_orders m ON m.order_id=o.id LEFT JOIN offering_purchases p ON p.id=m.purchase_id
		WHERE o.id=$1 AND o.operator_account_id=$2 AND o.provider_id=$3 AND ` + waterOrderSlug + `=$4`
	if lock {
		query += ` FOR UPDATE OF o`
	}
	var status string
	err := db.QueryRowContext(ctx, query, id, scope.account, provider, waterCanSlug).Scan(&scope.user, &scope.currency, &scope.name, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return scope, "", foundation.ErrNotFound
	}
	return scope, status, err
}

func (s khataScope) lock(ctx context.Context, tx *sql.Tx) error {
	// Serialize payments and deliveries only for this supplier/customer account.
	key := "water-khata:" + s.account + ":" + s.provider + ":" + s.user + ":" + s.currency
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key)
	return err
}

func (s khataScope) post(ctx context.Context, tx *sql.Tx, at time.Time, cans, charges, payments int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO offering_water_khata_months(account_id,user_id,provider_id,currency,month,provider_name,cans,charges_minor,payments_minor)
		VALUES($1,$2,$3,$4,$5::date,$6,$7,$8,$9) ON CONFLICT (account_id,user_id,provider_id,currency,month) DO UPDATE SET
		cans=offering_water_khata_months.cans+excluded.cans,
		charges_minor=offering_water_khata_months.charges_minor+excluded.charges_minor,
		payments_minor=offering_water_khata_months.payments_minor+excluded.payments_minor,
		provider_name=COALESCE(NULLIF(excluded.provider_name,''),offering_water_khata_months.provider_name)`,
		s.account, s.user, s.provider, s.currency, at.In(khataTime).Format("2006-01")+"-01", s.name, cans, charges, payments)
	return err
}

func (s *PostgresStore) ConfirmWaterDelivery(ctx context.Context, actor, provider, id string, counts []DeliveredLine, returned, opening *int64) error {
	if len(counts) == 0 || len(counts) > maxCartLines {
		return foundation.ErrInvalid
	}
	if !validCanCount(returned) || !validCanCount(opening) {
		return foundation.ErrInvalid
	}
	delivered := make(map[int]int, len(counts))
	for _, line := range counts {
		if _, seen := delivered[line.Number]; seen || line.Number < 1 || line.Count == nil || *line.Count < 0 || *line.Count > maxWaterDeliveryQuantity {
			return foundation.ErrInvalid
		}
		delivered[line.Number] = *line.Count
	}
	if err := s.authorizeFulfillment(ctx, actor, provider); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	scope, status, err := readWaterOrder(ctx, tx, provider, id, true)
	if err != nil {
		return err
	}
	if status != "accepted" && status != "fulfilled" {
		return foundation.ErrConflict
	}
	rows, err := tx.QueryContext(ctx, `SELECT l.line_number,l.unit_price_minor,d.delivered_quantity FROM offering_order_lines l
		LEFT JOIN offering_water_delivery_lines d USING(order_id,line_number) WHERE l.order_id=$1`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var cans, amount int64
	lineCount := 0
	for rows.Next() {
		var number int
		var unit int64
		var saved sql.NullInt64
		if err := rows.Scan(&number, &unit, &saved); err != nil {
			return err
		}
		count, ok := delivered[number]
		if !ok {
			return foundation.ErrInvalid
		}
		if status == "fulfilled" && (!saved.Valid || saved.Int64 != int64(count)) {
			return foundation.ErrConflict
		}
		cost, ok := safeMultiply(unit, int64(count))
		if !ok {
			return foundation.ErrInvalid
		}
		if amount, ok = safeAdd(amount, cost); !ok {
			return foundation.ErrInvalid
		}
		cans += int64(count)
		lineCount++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if lineCount != len(counts) || cans == 0 {
		return foundation.ErrInvalid
	}
	if status == "fulfilled" {
		if returned == nil && opening == nil {
			return nil // Legacy retry has no inventory information to compare.
		}
		err := scope.checkCanMovement(ctx, tx, "delivery:"+id, id, cans, canCount(returned), canCount(opening))
		if errors.Is(err, sql.ErrNoRows) {
			return foundation.ErrConflict
		}
		return err
	}
	if err := scope.lock(ctx, tx); err != nil {
		return err
	}
	at := time.Now()
	if err := scope.recordCanMovement(ctx, tx, "delivery:"+id, id, actor, cans, canCount(returned), opening, at); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_water_deliveries(order_id,delivered_by,delivered_at,amount_minor) VALUES($1,$2,$3,$4)`, id, actor, at, amount); err != nil {
		return err
	}
	for _, line := range counts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO offering_water_delivery_lines(order_id,line_number,delivered_quantity) VALUES($1,$2,$3)`, id, line.Number, delivered[line.Number]); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE offering_orders SET status='fulfilled',updated_at=$2 WHERE id=$1`, id, at); err != nil {
		return err
	}
	if err := scope.post(ctx, tx, at, cans, amount, 0); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresStore) CustomerWaterKhata(ctx context.Context, user, month string) (WaterKhata, error) {
	if foundation.OperatorAccount(ctx) == "" || !actorIDPattern.MatchString(user) {
		return WaterKhata{}, foundation.ErrForbidden
	}
	return s.readWaterKhata(ctx, khataScope{account: foundation.OperatorAccount(ctx), user: user}, month)
}

func (s *PostgresStore) ProviderWaterKhata(ctx context.Context, actor, provider, order, month string) (WaterKhata, error) {
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, false); err != nil {
		return WaterKhata{}, err
	}
	scope, _, err := readWaterOrder(ctx, s.db, provider, order, false)
	if err != nil {
		return WaterKhata{}, err
	}
	return s.readWaterKhata(ctx, scope, month)
}

func normalizeKhataMonth(month string) (string, string, error) {
	current := time.Now().In(khataTime).Format("2006-01")
	if month == "" {
		month = current
	}
	if _, err := time.Parse("2006-01", month); err != nil || month > current || month[:4] == "0000" {
		return "", "", foundation.ErrInvalid
	}
	return month, current, nil
}

func (s *PostgresStore) readWaterKhata(ctx context.Context, scope khataScope, month string) (WaterKhata, error) {
	month, current, err := normalizeKhataMonth(month)
	if err != nil {
		return WaterKhata{}, err
	}
	statement := WaterKhata{Month: month, CurrentMonth: current, Accounts: []WaterKhataAccount{}, CanInventory: []WaterCanInventory{}}
	// The money and physical inventories must use the same snapshot when a
	// delivery finishes concurrently with reading the statement.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return statement, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT provider_id,currency,(array_agg(provider_name ORDER BY month DESC))[1],
		COALESCE(SUM(charges_minor-payments_minor) FILTER (WHERE month<$5::date),0)::bigint,
		COALESCE(SUM(cans) FILTER (WHERE month=$5::date),0)::bigint,
		COALESCE(SUM(charges_minor) FILTER (WHERE month=$5::date),0)::bigint,
		COALESCE(SUM(payments_minor) FILTER (WHERE month=$5::date),0)::bigint,
		SUM(charges_minor-payments_minor)::bigint
		FROM offering_water_khata_months WHERE account_id=$1 AND user_id=$2
		AND ($3='' OR provider_id=$3) AND ($4='' OR currency=$4) AND month<=$5::date
		GROUP BY provider_id,currency HAVING $3<>'' OR bool_or(month=$5::date) OR SUM(charges_minor-payments_minor)<>0
		ORDER BY provider_id,currency`, scope.account, scope.user, scope.provider, scope.currency, month+"-01")
	if err != nil {
		return statement, err
	}
	defer rows.Close()
	for rows.Next() {
		var row WaterKhataAccount
		if err := rows.Scan(&row.ProviderID, &row.Currency, &row.ProviderName, &row.Opening, &row.Cans,
			&row.Charges, &row.Payments, &row.Balance); err != nil {
			return statement, err
		}
		statement.Accounts = append(statement.Accounts, row)
	}
	if scope.provider != "" && len(statement.Accounts) == 0 {
		statement.Accounts = append(statement.Accounts, WaterKhataAccount{ProviderID: scope.provider, ProviderName: scope.name, Currency: scope.currency})
	}
	if err := rows.Err(); err != nil {
		return statement, err
	}
	if err := rows.Close(); err != nil {
		return statement, err
	}
	statement.CanInventory, err = readCanInventory(ctx, tx, scope, month)
	if err != nil {
		return statement, err
	}
	return statement, tx.Commit()
}

func (s *PostgresStore) RecordWaterKhataPayment(ctx context.Context, actor, key string, payment WaterKhataPayment) error {
	payment.Reference = strings.TrimSpace(payment.Reference)
	if payment.Amount <= 0 || !keyPattern.MatchString(key) || utf8.RuneCountInString(payment.Reference) > 120 {
		return foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, payment.ProviderID, false, true); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	scope, _, err := readWaterOrder(ctx, tx, payment.ProviderID, payment.OrderID, false)
	if err != nil {
		return err
	}
	if err := scope.lock(ctx, tx); err != nil {
		return err
	}
	var savedAmount int64
	var savedReference string
	err = tx.QueryRowContext(ctx, `SELECT amount_minor,reference FROM offering_water_khata_payments
		WHERE account_id=$1 AND user_id=$2 AND provider_id=$3 AND currency=$4 AND request_key=$5`,
		scope.account, scope.user, scope.provider, scope.currency, key).Scan(&savedAmount, &savedReference)
	if err == nil {
		if savedAmount != payment.Amount || savedReference != payment.Reference {
			return foundation.ErrConflict
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var due int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(charges_minor-payments_minor),0)::bigint FROM offering_water_khata_months
		WHERE account_id=$1 AND user_id=$2 AND provider_id=$3 AND currency=$4`, scope.account, scope.user, scope.provider, scope.currency).Scan(&due); err != nil {
		return err
	}
	if payment.Amount > due {
		return foundation.ErrConflict
	}
	at := time.Now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_water_khata_payments(account_id,user_id,provider_id,currency,request_key,amount_minor,reference,recorded_by,recorded_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, scope.account, scope.user, scope.provider, scope.currency, key, payment.Amount, payment.Reference, actor, at); err != nil {
		return err
	}
	if err := scope.post(ctx, tx, at, 0, 0, payment.Amount); err != nil {
		return err
	}
	return tx.Commit()
}
