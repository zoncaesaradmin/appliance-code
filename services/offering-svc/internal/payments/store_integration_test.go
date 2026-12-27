//go:build integration

package payments

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestDirectPaymentsWorkflow(t *testing.T) {
	cluster := testdb.Start(t)
	db := cluster.Open(t, "")
	ctx := t.Context()
	if e := EnsureSchema(ctx, db); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Exec(`CREATE TABLE payment_test_effect(id text primary key, amount bigint not null)`); e != nil {
		t.Fatal(e)
	}
	effect := func(ctx context.Context, tx *sql.Tx, c Context, r Receipt) error {
		if r.State == "reversed" {
			_, e := tx.ExecContext(ctx, `UPDATE payment_test_effect SET amount=0 WHERE id=$1`, r.ID)
			return e
		}
		_, e := tx.ExecContext(ctx, `INSERT INTO payment_test_effect(id,amount) VALUES($1,$2)`, r.ID, r.Amount)
		return e
	}
	s, e := New(db, map[string]Effect{"water-can": effect})
	if e != nil {
		t.Fatal(e)
	}
	scope := Scope{"account", "provider", "supplier"}
	other := Scope{"account", "office", "community"}
	o, e := s.PutOption(ctx, scope, "admin", Option{Label: "Business", Recipient: "Supplier", UPI: "business@upi", Apps: []string{"water-can", "laundry"}, Enabled: true})
	if e != nil {
		t.Fatal(e)
	}
	second, e := s.PutOption(ctx, scope, "admin", Option{Label: "Second", Recipient: "Supplier", UPI: "second@upi", Apps: []string{"water-can"}, Enabled: true})
	if e != nil {
		t.Fatal(e)
	}
	p := Payable{Scope: scope, App: "water-can", Reference: "balance", Customer: "member", Purpose: "Water balance", PayeeName: "Supplier", Due: 45000, Partial: true}
	c, e := s.Open(ctx, p)
	if e != nil {
		t.Fatal(e)
	}
	view, e := s.View(ctx, c, false)
	if e != nil || len(view.Options) != 2 {
		t.Fatalf("choices: %+v %v", view, e)
	}
	if _, e = s.Start(ctx, c.ID, "another-member", StartInput{"first", o.ID, 20000}); !errors.Is(e, ErrForbidden) {
		t.Fatalf("customer isolation: %v", e)
	}
	r, e := s.Start(ctx, c.ID, "member", StartInput{"first", o.ID, 20000})
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(UPIURI(o, &r), "am=200.00") {
		t.Fatal("UPI amount missing")
	}
	r, e = s.Report(ctx, c.ID, r.ID, "member", Evidence{Reference: "012345678901"})
	if e != nil || r.State != "reported" {
		t.Fatalf("report: %+v %v", r, e)
	}
	credits, e := s.Import(ctx, scope, "admin", o.ID, []Credit{{Reference: r.Reference, Amount: r.Amount, ReceivedAt: time.Now().UTC().Truncate(time.Second)}})
	if e != nil || credits[0].ReceiptID != r.ID {
		t.Fatalf("report matching: %+v %v", credits, e)
	}
	c, e = s.Context(ctx, c.ID)
	if e != nil || c.Due != 25000 {
		t.Fatalf("due: %+v %v", c, e)
	}
	cash, e := s.Record(ctx, c, "staff", RecordInput{StartInput: StartInput{Key: "cash-payment", Amount: 10000}, Method: "cash"})
	if e != nil || cash.Origin != "provider" || cash.Confirmation != "provider" {
		t.Fatalf("cash: %+v %v", cash, e)
	}
	if _, e = s.Record(ctx, c, "staff", RecordInput{StartInput: StartInput{Key: "cash-payment", Amount: 10000}, Method: "cash"}); e != nil {
		t.Fatal(e)
	}
	r2, e := s.Start(ctx, c.ID, "member", StartInput{"no-report", second.ID, 15000})
	if e != nil {
		t.Fatal(e)
	}
	r2, e = s.Confirm(ctx, c, r2.ID, "staff", "", nil)
	if e != nil || r2.Origin != "customer" || r2.ConfirmedBy != "staff" {
		t.Fatalf("confirm without evidence: %+v %v", r2, e)
	}
	c, e = s.Context(ctx, c.ID)
	if e != nil || c.Due != 0 {
		t.Fatalf("due after collection: %+v %v", c, e)
	}
	c2, e := s.Open(ctx, Payable{Scope: scope, App: "laundry", Reference: "order", Customer: "member", Purpose: "Laundry", PayeeName: "Supplier", Due: 20000})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Record(ctx, c2, "admin", RecordInput{StartInput: StartInput{Key: "duplicate", OptionID: o.ID, Amount: 20000}, Method: "upi", Reference: r.Reference}); !errors.Is(e, ErrConflict) {
		t.Fatalf("cross-app duplicate: %v", e)
	}
	if _, e = s.Options(ctx, other); e != nil {
		t.Fatal(e)
	}
	foreign := c
	foreign.Scope = other
	if _, e = s.Confirm(ctx, foreign, r.ID, "staff", "", nil); !errors.Is(e, ErrForbidden) {
		t.Fatalf("scope isolation: %v", e)
	}
	if _, e = s.Reverse(ctx, c, cash.ID, "admin"); e != nil {
		t.Fatal(e)
	}
	var sum int64
	if e = db.QueryRow(`SELECT SUM(amount) FROM payment_test_effect`).Scan(&sum); e != nil || sum != 35000 {
		t.Fatalf("ledger effect %d %v", sum, e)
	}
	png, e := QRCode(o)
	if e != nil {
		t.Fatal(e)
	}
	upi, name, e := ReadQR(png)
	if e != nil || upi != o.UPI || name != o.Recipient {
		t.Fatalf("generic QR: %s %s %v", upi, name, e)
	}
}
