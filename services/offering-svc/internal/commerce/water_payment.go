package commerce

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/payments"
)

// WaterPaymentContext resolves either the signed-in customer's balance or the
// customer identified by a provider-owned order. The engine sees an opaque
// balance reference and never reads commerce tables.
func (s *PostgresStore) WaterPaymentContext(ctx context.Context, actor, provider, order, currency string, customer bool) (payments.Payable, error) {
	account := foundation.OperatorAccount(ctx)
	if account == "" || !idPattern.MatchString(provider) {
		return payments.Payable{}, foundation.ErrForbidden
	}
	scope := khataScope{account: account, provider: provider, user: actor, currency: currency}
	if !customer {
		if e := s.policy.AuthorizeProvider(ctx, actor, provider, false, false); e != nil {
			return payments.Payable{}, e
		}
		var e error
		scope, _, e = readWaterOrder(ctx, s.db, provider, order, false)
		if e != nil {
			return payments.Payable{}, e
		}
	}
	if scope.currency != "INR" {
		return payments.Payable{}, foundation.ErrInvalid
	}
	var due int64
	var name string
	e := s.db.QueryRowContext(ctx, `SELECT SUM(charges_minor-payments_minor),MAX(provider_name) FROM offering_water_khata_months WHERE account_id=$1 AND user_id=$2 AND provider_id=$3 AND currency=$4 GROUP BY account_id,user_id,provider_id,currency`, scope.account, scope.user, scope.provider, scope.currency).Scan(&due, &name)
	if errors.Is(e, sql.ErrNoRows) {
		return payments.Payable{}, foundation.ErrNotFound
	}
	if e != nil {
		return payments.Payable{}, e
	}
	if due < 0 {
		due = 0
	}
	if name == "" {
		name = scope.name
	}
	if name == "" {
		return payments.Payable{}, foundation.ErrNotFound
	}
	return payments.Payable{Scope: payments.Scope{Account: scope.account, Kind: "provider", Payee: scope.provider}, App: waterCanSlug, Reference: scope.currency, Customer: scope.user, Purpose: "Water Can balance", PayeeName: name, Due: due, Partial: true}, nil
}

// ApplyWaterPayment runs inside the engine confirmation/reversal transaction.
// The existing ledger lock protects the balance even if the request snapshot
// became stale because another payment or delivery was posted.
func (s *PostgresStore) ApplyWaterPayment(ctx context.Context, tx *sql.Tx, c payments.Context, r payments.Receipt) error {
	scope := khataScope{account: c.Account, user: c.Customer, provider: c.Payee, currency: c.Reference, name: c.PayeeName}
	if scope.currency != "INR" || c.Kind != "provider" || c.App != waterCanSlug {
		return payments.ErrInvalid
	}
	if e := scope.lock(ctx, tx); e != nil {
		return e
	}
	if r.State == "reversed" {
		if r.ConfirmedAt == nil {
			return payments.ErrConflict
		}
		result, err := tx.ExecContext(ctx, `UPDATE offering_water_khata_months SET payments_minor=payments_minor-$1 WHERE account_id=$2 AND user_id=$3 AND provider_id=$4 AND currency=$5 AND month=$6::date AND payments_minor >= $1`, r.Amount, scope.account, scope.user, scope.provider, scope.currency, r.ConfirmedAt.In(khataTime).Format("2006-01")+"-01")
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows != 1 {
			return payments.ErrConflict
		}
		return nil
	}
	var due int64
	if e := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(charges_minor-payments_minor),0)::bigint FROM offering_water_khata_months WHERE account_id=$1 AND user_id=$2 AND provider_id=$3 AND currency=$4`, scope.account, scope.user, scope.provider, scope.currency).Scan(&due); e != nil {
		return e
	}
	if r.Amount > due {
		return payments.ErrConflict
	}
	at := time.Now()
	if r.ConfirmedAt != nil {
		at = *r.ConfirmedAt
	}
	if _, e := tx.ExecContext(ctx, `INSERT INTO offering_water_khata_payments(account_id,user_id,provider_id,currency,request_key,amount_minor,reference,recorded_by,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, scope.account, scope.user, scope.provider, scope.currency, r.ID, r.Amount, r.Reference, r.ConfirmedBy, at); e != nil {
		return e
	}
	return scope.post(ctx, tx, at, 0, 0, r.Amount)
}
