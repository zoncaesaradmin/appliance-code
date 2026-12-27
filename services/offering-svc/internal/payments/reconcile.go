package payments

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
)

type Credit struct {
	ID         string    `json:"id"`
	OptionID   string    `json:"option_id"`
	Reference  string    `json:"reference"`
	Amount     int64     `json:"amount_minor"`
	ReceivedAt time.Time `json:"received_at"`
	ReceiptID  string    `json:"receipt_id,omitempty"`
}

// ParseReport accepts a deliberately small, documented normalized incoming-credit
// CSV. A provider exports/transforms their report with credit rows only.
func ParseReport(input io.Reader) ([]Credit, error) {
	reader := csv.NewReader(input)
	header, e := reader.Read()
	if e != nil || len(header) != 3 || strings.Join(header, ",") != "reference,amount_minor,received_at" {
		return nil, ErrInvalid
	}
	result := []Credit{}
	for {
		row, e := reader.Read()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil || len(result) >= 2000 {
			return nil, ErrInvalid
		}
		amount, e := strconv.ParseInt(row[1], 10, 64)
		date, de := time.Parse(time.RFC3339, row[2])
		ref := strings.TrimSpace(row[0])
		if e != nil || de != nil || amount <= 0 || amount > MaxAmount || ref == "" || !validRef(ref) || date.After(time.Now().Add(5*time.Minute)) {
			return nil, ErrInvalid
		}
		result = append(result, Credit{Reference: ref, Amount: amount, ReceivedAt: date})
	}
	if len(result) == 0 {
		return nil, ErrInvalid
	}
	return result, nil
}

func scanCredit(row scanner) (Credit, error) {
	var c Credit
	e := row.Scan(&c.ID, &c.OptionID, &c.Reference, &c.Amount, &c.ReceivedAt, &c.ReceiptID)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return c, e
}

const creditColumns = `id,option_id,reference,amount_minor,received_at,COALESCE(receipt_id,'')`

// Import saves each credit before trying to match a reported receipt. An
// unambiguous reference, matching account and amount are required. Reimports
// return the existing credit and never post it twice.
func (s *Store) Import(ctx context.Context, scope Scope, actor, optionID string, credits []Credit) ([]Credit, error) {
	if !scope.valid() || !idPattern.MatchString(actor) || len(credits) == 0 || len(credits) > 2000 {
		return nil, ErrInvalid
	}
	out := make([]Credit, 0, len(credits))
	for _, credit := range credits {
		if credit.Reference == "" || !validRef(credit.Reference) || credit.Amount <= 0 || credit.Amount > MaxAmount || credit.ReceivedAt.IsZero() || credit.ReceivedAt.After(time.Now().Add(5*time.Minute)) {
			return nil, ErrInvalid
		}
		saved, e := s.importOne(ctx, scope, actor, optionID, credit)
		if e != nil {
			return nil, e
		}
		out = append(out, saved)
	}
	return out, nil
}

func (s *Store) importOne(ctx context.Context, scope Scope, actor, optionID string, input Credit) (Credit, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Credit{}, e
	}
	defer tx.Rollback()
	var upi string
	e = tx.QueryRowContext(ctx, `SELECT upi_id FROM payment_options WHERE id=$1 AND account_id=$2 AND payee_kind=$3 AND payee_id=$4`, optionID, scope.Account, scope.Kind, scope.Payee).Scan(&upi)
	if errors.Is(e, sql.ErrNoRows) {
		return Credit{}, ErrNotFound
	}
	if e != nil {
		return Credit{}, e
	}
	id, e := newID()
	if e != nil {
		return Credit{}, e
	}
	credit, e := scanCredit(tx.QueryRowContext(ctx, `INSERT INTO payment_report_credits(id,account_id,payee_kind,payee_id,option_id,upi_id,reference,amount_minor,received_at,imported_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
      ON CONFLICT(account_id,reference) DO UPDATE SET reference=EXCLUDED.reference WHERE payment_report_credits.payee_kind=EXCLUDED.payee_kind AND payment_report_credits.payee_id=EXCLUDED.payee_id AND payment_report_credits.upi_id=EXCLUDED.upi_id AND payment_report_credits.amount_minor=EXCLUDED.amount_minor AND payment_report_credits.received_at=EXCLUDED.received_at RETURNING `+creditColumns, id, scope.Account, scope.Kind, scope.Payee, optionID, upi, input.Reference, input.Amount, input.ReceivedAt, actor))
	if errors.Is(e, ErrNotFound) {
		return Credit{}, ErrConflict
	}
	if e != nil {
		return Credit{}, e
	}
	if e = tx.Commit(); e != nil {
		return Credit{}, e
	}
	if credit.ReceiptID != "" {
		return credit, nil
	}
	rows, e := s.db.QueryContext(ctx, `SELECT r.id,r.context_id FROM payment_receipts r JOIN payment_contexts c ON c.id=r.context_id WHERE c.account_id=$1 AND c.payee_kind=$2 AND c.payee_id=$3 AND r.upi_id=$4 AND r.reference=$5 AND r.amount_minor=$6 AND r.state IN ('reported','confirmed') LIMIT 2`, scope.Account, scope.Kind, scope.Payee, upi, credit.Reference, credit.Amount)
	if e != nil {
		return Credit{}, e
	}
	var matches [][2]string
	for rows.Next() {
		var m [2]string
		if e = rows.Scan(&m[0], &m[1]); e != nil {
			rows.Close()
			return Credit{}, e
		}
		matches = append(matches, m)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return Credit{}, e
	}
	if len(matches) == 1 {
		c, e := s.Context(ctx, matches[0][1])
		if e != nil {
			return Credit{}, e
		}
		matched, e := s.Match(ctx, c, credit.ID, matches[0][0], actor)
		if errors.Is(e, ErrConflict) {
			return credit, nil
		}
		if e != nil {
			return Credit{}, e
		}
		return matched, nil
	}
	return credit, nil
}

func (s *Store) Credits(ctx context.Context, scope Scope) ([]Credit, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT `+creditColumns+` FROM payment_report_credits WHERE account_id=$1 AND payee_kind=$2 AND payee_id=$3 ORDER BY received_at DESC,id LIMIT 500`, scope.Account, scope.Kind, scope.Payee)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Credit{}
	for rows.Next() {
		c, e := scanCredit(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Match explicitly associates a credit with an existing attempt or recorded
// receipt. A confirmed receipt is enriched rather than applied again.
func (s *Store) Match(ctx context.Context, c Context, creditID, receiptID, actor string) (Credit, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Credit{}, e
	}
	defer tx.Rollback()
	current, e := lockContext(ctx, tx, c.ID)
	if e != nil {
		return Credit{}, e
	}
	if current.Scope != c.Scope {
		return Credit{}, ErrForbidden
	}
	var upi string
	var credit Credit
	e = tx.QueryRowContext(ctx, `SELECT `+creditColumns+`,upi_id FROM payment_report_credits WHERE id=$1 AND account_id=$2 AND payee_kind=$3 AND payee_id=$4 FOR UPDATE`, creditID, c.Account, c.Kind, c.Payee).Scan(&credit.ID, &credit.OptionID, &credit.Reference, &credit.Amount, &credit.ReceivedAt, &credit.ReceiptID, &upi)
	if errors.Is(e, sql.ErrNoRows) {
		return Credit{}, ErrNotFound
	}
	if e != nil {
		return Credit{}, e
	}
	if credit.ReceiptID != "" {
		if credit.ReceiptID != receiptID {
			return Credit{}, ErrConflict
		}
		return credit, tx.Commit()
	}
	r, e := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptColumns+` FROM payment_receipts WHERE context_id=$1 AND id=$2 FOR UPDATE`, c.ID, receiptID))
	if e != nil {
		return Credit{}, e
	}
	if r.Method != "upi" || r.UPI != upi || r.Amount != credit.Amount || (r.Reference != "" && r.Reference != credit.Reference) || r.State == "reversed" {
		return Credit{}, ErrConflict
	}
	if r.State == "confirmed" {
		r.Reference = credit.Reference
		if e = claimReference(ctx, tx, current, r); e != nil {
			return Credit{}, e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE payment_receipts SET reference=$1 WHERE id=$2`, r.Reference, r.ID); e != nil {
			return Credit{}, e
		}
		if e = event(ctx, tx, r.ID, "matched", actor, "report"); e != nil {
			return Credit{}, e
		}
	} else {
		if _, e = s.confirm(ctx, tx, current, r, actor, "report", credit.Reference, &credit.ReceivedAt); e != nil {
			return Credit{}, e
		}
	}
	if _, e = tx.ExecContext(ctx, `UPDATE payment_report_credits SET receipt_id=$1 WHERE id=$2`, r.ID, credit.ID); e != nil {
		return Credit{}, e
	}
	credit.ReceiptID = r.ID
	return credit, tx.Commit()
}

func (s *Store) Contexts(ctx context.Context, scope Scope) ([]Context, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT `+contextColumns+` FROM payment_contexts WHERE account_id=$1 AND payee_kind=$2 AND payee_id=$3 ORDER BY id LIMIT 500`, scope.Account, scope.Kind, scope.Payee)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Context{}
	for rows.Next() {
		c, e := scanContext(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Reverse(ctx context.Context, c Context, receiptID, actor string) (Receipt, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Receipt{}, e
	}
	defer tx.Rollback()
	current, e := lockContext(ctx, tx, c.ID)
	if e != nil {
		return Receipt{}, e
	}
	if current.Scope != c.Scope {
		return Receipt{}, ErrForbidden
	}
	r, e := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptColumns+` FROM payment_receipts WHERE id=$1 AND context_id=$2 FOR UPDATE`, receiptID, c.ID))
	if e != nil {
		return Receipt{}, e
	}
	if r.State == "reversed" {
		return r, tx.Commit()
	}
	if r.State != "confirmed" {
		return Receipt{}, ErrConflict
	}
	r.State = "reversed"
	if effect := s.effects[c.App]; effect != nil {
		if e = effect(ctx, tx, current, r); e != nil {
			return Receipt{}, e
		}
	}
	if _, e = tx.ExecContext(ctx, `UPDATE payment_receipts SET state='reversed' WHERE id=$1`, r.ID); e != nil {
		return Receipt{}, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE payment_contexts SET due_minor=due_minor+$1 WHERE id=$2`, r.Amount, c.ID); e != nil {
		return Receipt{}, e
	}
	if e = event(ctx, tx, r.ID, "reversed", actor, "provider"); e != nil {
		return Receipt{}, e
	}
	return r, tx.Commit()
}

type Event struct {
	Kind   string    `json:"kind"`
	Actor  string    `json:"actor"`
	Source string    `json:"source"`
	At     time.Time `json:"at"`
}

func (s *Store) History(ctx context.Context, c Context, receipt string) ([]Event, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT e.kind,e.actor,e.source,e.created_at FROM payment_events e JOIN payment_receipts r ON r.id=e.receipt_id WHERE r.context_id=$1 AND r.id=$2 ORDER BY e.id`, c.ID, receipt)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var v Event
		if e = rows.Scan(&v.Kind, &v.Actor, &v.Source, &v.At); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
