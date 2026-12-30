// Package payments owns direct-payment requests, receipts and reconciliation.
// A trusted application supplies its payable context and consumes receipt effects.
package payments

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed schema.sql
var schema string

var (
	ErrInvalid       = errors.New("invalid payment details")
	ErrForbidden     = errors.New("payment access denied")
	ErrNotFound      = errors.New("payment not found")
	ErrConflict      = errors.New("payment conflicts with existing records")
	appPattern       = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	upiPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}@[A-Za-z0-9][A-Za-z0-9.-]{0,63}$`)
	referencePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,119}$`)
	idPattern        = regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,256}$`)
)

const MaxAmount = int64(100_000_000_000)
const MaxEvidence = 2 << 20

type Scope struct {
	Account string `json:"-"`
	Kind    string `json:"payee_kind"`
	Payee   string `json:"payee_id"`
}

func (s Scope) valid() bool {
	return idPattern.MatchString(s.Account) && idPattern.MatchString(s.Payee) && (s.Kind == "provider" || s.Kind == "office")
}

type Option struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Recipient string   `json:"recipient_name"`
	UPI       string   `json:"upi_id"`
	Apps      []string `json:"apps"`
	Enabled   bool     `json:"enabled"`
	Revision  int64    `json:"revision"`
}

type Payable struct {
	Scope
	App       string `json:"app"`
	Reference string `json:"business_ref"`
	Customer  string `json:"customer_id"`
	Purpose   string `json:"purpose"`
	PayeeName string `json:"payee_name"`
	Due       int64  `json:"due_minor"`
	Partial   bool   `json:"partial"`
}

type Context struct {
	ID string `json:"id"`
	Payable
}

type Receipt struct {
	ID           string     `json:"id"`
	ContextID    string     `json:"context_id"`
	Amount       int64      `json:"amount_minor"`
	Method       string     `json:"method"`
	OptionID     string     `json:"option_id,omitempty"`
	UPI          string     `json:"upi_id,omitempty"`
	Recipient    string     `json:"recipient_name,omitempty"`
	State        string     `json:"state"`
	Origin       string     `json:"origin"`
	InitiatedBy  string     `json:"initiated_by"`
	InitiatedAt  time.Time  `json:"initiated_at"`
	Reference    string     `json:"reference,omitempty"`
	ConfirmedBy  string     `json:"confirmed_by,omitempty"`
	Confirmation string     `json:"confirmation,omitempty"`
	ReceivedAt   *time.Time `json:"received_at,omitempty"`
	ConfirmedAt  *time.Time `json:"confirmed_at,omitempty"`
	HasEvidence  bool       `json:"has_evidence"`
}

type View struct {
	Context  Context   `json:"context"`
	Options  []Option  `json:"options"`
	Receipts []Receipt `json:"receipts"`
}

// Effect applies an app's financial effect in the same transaction when the
// app shares this database. Other apps read the durable receipt via the API.
type Effect func(context.Context, *sql.Tx, Context, Receipt) error

type Store struct {
	db      *sql.DB
	effects map[string]Effect
}

func New(db *sql.DB, effects map[string]Effect) (*Store, error) {
	if db == nil {
		return nil, errors.New("payments database required")
	}
	return &Store{db: db, effects: effects}, nil
}

func EnsureSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('zon:offering-schema', 0));`+"\n"+schema)
	return err
}

func newID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func validText(value string, max int) bool {
	return strings.TrimSpace(value) != "" && utf8.ValidString(value) && utf8.RuneCountInString(value) <= max && !strings.ContainsAny(value, "\x00\r\n")
}

func validPaymentReference(method, value string) bool {
	if method == "upi" {
		return validRef(value)
	}
	return value == "" || validText(value, 120)
}
func validRef(value string) bool { return value == "" || referencePattern.MatchString(value) }
func ValidApp(value string) bool { return len(value) <= 64 && appPattern.MatchString(value) }

func (s *Store) PutOption(ctx context.Context, scope Scope, actor string, option Option) (Option, error) {
	option.Label = strings.TrimSpace(option.Label)
	option.Recipient = strings.TrimSpace(option.Recipient)
	option.UPI = strings.ToLower(strings.TrimSpace(option.UPI))
	if !scope.valid() || !idPattern.MatchString(actor) || !validText(option.Label, 100) || !validText(option.Recipient, 100) || !upiPattern.MatchString(option.UPI) || len(option.Apps) > 100 {
		return Option{}, ErrInvalid
	}
	apps := append([]string{}, option.Apps...)
	slices.Sort(apps)
	apps = slices.Compact(apps)
	for _, app := range apps {
		if !ValidApp(app) {
			return Option{}, ErrInvalid
		}
	}
	option.Apps = apps
	encoded, err := json.Marshal(apps)
	if err != nil {
		return Option{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Option{}, err
	}
	defer tx.Rollback()
	if option.ID == "" {
		if option.Revision != 0 {
			return Option{}, ErrInvalid
		}
		option.ID, err = newID()
		if err != nil {
			return Option{}, err
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO payment_options(id,account_id,payee_kind,payee_id,label,recipient_name,upi_id,apps,enabled,updated_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING revision`, option.ID, scope.Account, scope.Kind, scope.Payee, option.Label, option.Recipient, option.UPI, string(encoded), option.Enabled, actor).Scan(&option.Revision)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE payment_options SET label=$1,recipient_name=$2,upi_id=$3,apps=$4,enabled=$5,revision=revision+1,updated_by=$6,updated_at=now() WHERE id=$7 AND account_id=$8 AND payee_kind=$9 AND payee_id=$10 AND revision=$11 RETURNING revision`, option.Label, option.Recipient, option.UPI, string(encoded), option.Enabled, actor, option.ID, scope.Account, scope.Kind, scope.Payee, option.Revision).Scan(&option.Revision)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Option{}, ErrConflict
	}
	if err != nil {
		return Option{}, err
	}
	snapshot, err := json.Marshal(option)
	if err != nil {
		return Option{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO payment_option_events(option_id,snapshot,actor) VALUES($1,$2,$3)`, option.ID, string(snapshot), actor); err != nil {
		return Option{}, err
	}
	return option, tx.Commit()
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type scanner interface{ Scan(...any) error }

func scanOption(row scanner) (Option, error) {
	var option Option
	var raw []byte
	err := row.Scan(&option.ID, &option.Label, &option.Recipient, &option.UPI, &raw, &option.Enabled, &option.Revision)
	if err == nil {
		err = json.Unmarshal(raw, &option.Apps)
	}
	return option, err
}

const optionColumns = `id,label,recipient_name,upi_id,apps,enabled,revision`

func options(ctx context.Context, q queryer, scope Scope, app string) ([]Option, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+optionColumns+` FROM payment_options WHERE account_id=$1 AND payee_kind=$2 AND payee_id=$3 ORDER BY label,id`, scope.Account, scope.Kind, scope.Payee)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Option{}
	for rows.Next() {
		o, e := scanOption(rows)
		if e != nil {
			return nil, e
		}
		if app == "" || (o.Enabled && slices.Contains(o.Apps, app)) {
			result = append(result, o)
		}
	}
	return result, rows.Err()
}

func (s *Store) Options(ctx context.Context, scope Scope) ([]Option, error) {
	if !scope.valid() {
		return nil, ErrInvalid
	}
	return options(ctx, s.db, scope, "")
}

// Open is called only by a trusted application after resolving the payable.
// Fixed obligations keep their original due after initial registration. A
// balance-based application refreshes its current amount from its own ledger.
func (s *Store) Open(ctx context.Context, p Payable) (Context, error) {
	if !p.Scope.valid() || !ValidApp(p.App) || !idPattern.MatchString(p.Customer) || !validText(p.Reference, 256) || !validText(p.Purpose, 200) || !validText(p.PayeeName, 100) || p.Due < 0 || p.Due > MaxAmount {
		return Context{}, ErrInvalid
	}
	id, err := newID()
	if err != nil {
		return Context{}, err
	}
	row := s.db.QueryRowContext(ctx, `INSERT INTO payment_contexts(id,account_id,payee_kind,payee_id,app,business_ref,customer_id,purpose,payee_name,due_minor,partial)
        VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(account_id,payee_kind,payee_id,app,business_ref,customer_id)
        DO UPDATE SET purpose=EXCLUDED.purpose,payee_name=EXCLUDED.payee_name,due_minor=CASE WHEN payment_contexts.partial THEN EXCLUDED.due_minor ELSE payment_contexts.due_minor END
        WHERE payment_contexts.partial=EXCLUDED.partial RETURNING `+contextColumns, id, p.Account, p.Kind, p.Payee, p.App, p.Reference, p.Customer, p.Purpose, p.PayeeName, p.Due, p.Partial)
	return scanContext(row)
}

const contextColumns = `id,account_id,payee_kind,payee_id,app,business_ref,customer_id,purpose,payee_name,due_minor,partial`

func scanContext(row scanner) (Context, error) {
	var c Context
	err := row.Scan(&c.ID, &c.Account, &c.Kind, &c.Payee, &c.App, &c.Reference, &c.Customer, &c.Purpose, &c.PayeeName, &c.Due, &c.Partial)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return c, err
}
func (s *Store) Context(ctx context.Context, id string) (Context, error) {
	return scanContext(s.db.QueryRowContext(ctx, `SELECT `+contextColumns+` FROM payment_contexts WHERE id=$1`, id))
}
func lockContext(ctx context.Context, tx *sql.Tx, id string) (Context, error) {
	return scanContext(tx.QueryRowContext(ctx, `SELECT `+contextColumns+` FROM payment_contexts WHERE id=$1 FOR UPDATE`, id))
}

const receiptColumns = `id,context_id,amount_minor,method,COALESCE(option_id,''),upi_id,recipient_name,state,origin,initiated_by,initiated_at,reference,confirmed_by,confirmation,received_at,confirmed_at,evidence IS NOT NULL`

func scanReceipt(row scanner) (Receipt, error) {
	var r Receipt
	err := row.Scan(&r.ID, &r.ContextID, &r.Amount, &r.Method, &r.OptionID, &r.UPI, &r.Recipient, &r.State, &r.Origin, &r.InitiatedBy, &r.InitiatedAt, &r.Reference, &r.ConfirmedBy, &r.Confirmation, &r.ReceivedAt, &r.ConfirmedAt, &r.HasEvidence)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return r, err
}
func receipts(ctx context.Context, q queryer, id string) ([]Receipt, error) {
	rows, e := q.QueryContext(ctx, `SELECT `+receiptColumns+` FROM payment_receipts WHERE context_id=$1 ORDER BY initiated_at,id`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Receipt{}
	for rows.Next() {
		r, e := scanReceipt(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) View(ctx context.Context, c Context, provider bool) (View, error) {
	app := c.App
	if provider {
		app = ""
	}
	opts, e := options(ctx, s.db, c.Scope, app)
	if e != nil {
		return View{}, e
	}
	items, e := receipts(ctx, s.db, c.ID)
	if !provider {
		for i := range items {
			if items[i].Origin == "provider" {
				items[i].InitiatedBy = ""
			}
			items[i].ConfirmedBy = ""
		}
	}
	return View{Context: c, Options: opts, Receipts: items}, e
}

// SelectOption snapshots an enabled destination for this particular app.
func selectOption(ctx context.Context, tx *sql.Tx, c Context, id string) (Option, error) {
	o, e := scanOption(tx.QueryRowContext(ctx, `SELECT `+optionColumns+` FROM payment_options WHERE id=$1 AND account_id=$2 AND payee_kind=$3 AND payee_id=$4 FOR SHARE`, id, c.Account, c.Kind, c.Payee))
	if errors.Is(e, sql.ErrNoRows) {
		return Option{}, ErrNotFound
	}
	if e != nil {
		return Option{}, e
	}
	if !o.Enabled || !slices.Contains(o.Apps, c.App) {
		return Option{}, ErrForbidden
	}
	return o, nil
}

type StartInput struct {
	Key      string `json:"key"`
	OptionID string `json:"option_id"`
	Amount   int64  `json:"amount_minor"`
}
type RecordInput struct {
	StartInput
	Method     string     `json:"method"`
	Reference  string     `json:"reference"`
	ReceivedAt *time.Time `json:"received_at,omitempty"`
}
type Evidence struct {
	Reference string `json:"reference"`
	Image     []byte `json:"image,omitempty"`
	ImageType string `json:"image_type,omitempty"`
}

func acceptable(c Context, amount int64) bool {
	return amount > 0 && amount <= c.Due && amount <= MaxAmount && (c.Partial || amount == c.Due)
}

func insertReceipt(ctx context.Context, tx *sql.Tx, c Context, in RecordInput, origin, actor string) (Receipt, error) {
	if !idPattern.MatchString(in.Key) || !idPattern.MatchString(actor) || !validPaymentReference(in.Method, in.Reference) || (in.Method != "upi" && in.Method != "cash" && !(in.Method == "external" && origin == "provider")) {
		return Receipt{}, ErrInvalid
	}
	saved, e := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptColumns+` FROM payment_receipts WHERE context_id=$1 AND client_key=$2`, c.ID, in.Key))
	if e == nil {
		if saved.Amount != in.Amount || saved.OptionID != in.OptionID || saved.Method != in.Method || saved.Origin != origin || saved.InitiatedBy != actor || (origin == "provider" && in.Reference != "" && saved.Reference != in.Reference) {
			return Receipt{}, ErrConflict
		}
		return saved, nil
	}
	if !errors.Is(e, ErrNotFound) {
		return Receipt{}, e
	}
	if !acceptable(c, in.Amount) {
		return Receipt{}, ErrConflict
	}
	var o Option
	if in.Method == "upi" && (in.OptionID != "" || origin == "customer") {
		o, e = selectOption(ctx, tx, c, in.OptionID)
		if e != nil {
			return Receipt{}, e
		}
	} else if in.Method == "cash" && in.OptionID != "" {
		return Receipt{}, ErrInvalid
	}
	id, e := newID()
	if e != nil {
		return Receipt{}, e
	}
	r, e := scanReceipt(tx.QueryRowContext(ctx, `INSERT INTO payment_receipts(id,context_id,client_key,amount_minor,method,option_id,upi_id,recipient_name,state,origin,initiated_by,reference) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,'started',$9,$10,$11) RETURNING `+receiptColumns, id, c.ID, in.Key, in.Amount, in.Method, o.ID, o.UPI, o.Recipient, origin, actor, in.Reference))
	if e != nil {
		return Receipt{}, e
	}
	return r, event(ctx, tx, r.ID, "started", actor, origin)
}
func event(ctx context.Context, tx *sql.Tx, id, kind, actor, source string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO payment_events(receipt_id,kind,actor,source) VALUES($1,$2,$3,$4)`, id, kind, actor, source)
	return err
}

func (s *Store) Start(ctx context.Context, id, customer string, in StartInput) (Receipt, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Receipt{}, e
	}
	defer tx.Rollback()
	c, e := lockContext(ctx, tx, id)
	if e != nil {
		return Receipt{}, e
	}
	if c.Customer != customer {
		return Receipt{}, ErrForbidden
	}
	r, e := insertReceipt(ctx, tx, c, RecordInput{StartInput: in, Method: "upi"}, "customer", customer)
	if e != nil {
		return Receipt{}, e
	}
	return r, tx.Commit()
}

func (s *Store) Report(ctx context.Context, id, receipt, customer string, in Evidence) (Receipt, error) {
	in.Reference = strings.TrimSpace(in.Reference)
	if !validRef(in.Reference) || len(in.Image) > MaxEvidence || (in.Reference == "" && len(in.Image) == 0) || (len(in.Image) > 0 && in.ImageType != "image/png" && in.ImageType != "image/jpeg" && in.ImageType != "image/webp") {
		return Receipt{}, ErrInvalid
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Receipt{}, e
	}
	defer tx.Rollback()
	c, e := lockContext(ctx, tx, id)
	if e != nil {
		return Receipt{}, e
	}
	if c.Customer != customer {
		return Receipt{}, ErrForbidden
	}
	r, e := scanReceipt(tx.QueryRowContext(ctx, `UPDATE payment_receipts SET state='reported',reference=CASE WHEN $3='' THEN reference ELSE $3 END,evidence=COALESCE($4,evidence),evidence_type=CASE WHEN $4 IS NULL THEN evidence_type ELSE $5 END WHERE context_id=$1 AND id=$2 AND origin='customer' AND state IN ('started','reported') RETURNING `+receiptColumns, id, receipt, in.Reference, nonempty(in.Image), in.ImageType))
	if e != nil {
		return Receipt{}, e
	}
	if e = event(ctx, tx, r.ID, "reported", customer, "customer"); e != nil {
		return Receipt{}, e
	}
	if e = tx.Commit(); e != nil {
		return Receipt{}, e
	}
	if r.Reference != "" {
		var creditID, importer string
		e = s.db.QueryRowContext(ctx, `SELECT id,imported_by FROM payment_report_credits WHERE account_id=$1 AND payee_kind=$2 AND payee_id=$3 AND upi_id=$4 AND reference=$5 AND amount_minor=$6 AND receipt_id IS NULL`, c.Account, c.Kind, c.Payee, r.UPI, r.Reference, r.Amount).Scan(&creditID, &importer)
		if errors.Is(e, sql.ErrNoRows) {
			return r, nil
		}
		if e != nil {
			return r, e
		}
		var matches int
		if e = s.db.QueryRowContext(ctx, `SELECT count(*) FROM payment_receipts x JOIN payment_contexts p ON p.id=x.context_id WHERE p.account_id=$1 AND p.payee_kind=$2 AND p.payee_id=$3 AND x.upi_id=$4 AND x.reference=$5 AND x.amount_minor=$6 AND x.state='reported'`, c.Account, c.Kind, c.Payee, r.UPI, r.Reference, r.Amount).Scan(&matches); e != nil {
			return r, e
		}
		if matches == 1 {
			if _, e = s.Match(ctx, c, creditID, r.ID, importer); e == nil {
				return scanReceipt(s.db.QueryRowContext(ctx, `SELECT `+receiptColumns+` FROM payment_receipts WHERE id=$1`, r.ID))
			}
			if !errors.Is(e, ErrConflict) {
				return r, e
			}
		}
	}
	return r, nil
}
func nonempty(b []byte) []byte {
	if len(b) == 0 {
		return nil
	}
	return b
}

// Claim the bank reference once across all apps and receiving aliases in this account.
func claimReference(ctx context.Context, tx *sql.Tx, c Context, r Receipt) error {
	if r.Reference == "" || r.Method != "upi" {
		return nil
	}
	var owner string
	e := tx.QueryRowContext(ctx, `INSERT INTO payment_credit_refs(account_id,reference,receipt_id) VALUES($1,$2,$3) ON CONFLICT(account_id,reference) DO UPDATE SET reference=EXCLUDED.reference RETURNING receipt_id`, c.Account, r.Reference, r.ID).Scan(&owner)
	if e != nil {
		return e
	}
	if owner != r.ID {
		return ErrConflict
	}
	return nil
}

func (s *Store) confirm(ctx context.Context, tx *sql.Tx, c Context, r Receipt, actor, source, reference string, received *time.Time) (Receipt, error) {
	if r.State == "confirmed" {
		return r, nil
	}
	if r.State == "reversed" || !acceptable(c, r.Amount) {
		return Receipt{}, ErrConflict
	}
	if reference != "" {
		if r.Reference != "" && r.Reference != reference {
			return Receipt{}, ErrConflict
		}
		r.Reference = reference
	}
	if !validPaymentReference(r.Method, r.Reference) {
		return Receipt{}, ErrInvalid
	}
	if e := claimReference(ctx, tx, c, r); e != nil {
		return Receipt{}, e
	}
	if received == nil {
		now := time.Now().UTC()
		received = &now
	}
	if received.After(time.Now().Add(5 * time.Minute)) {
		return Receipt{}, ErrInvalid
	}
	out, e := scanReceipt(tx.QueryRowContext(ctx, `UPDATE payment_receipts SET state='confirmed',reference=$1,confirmed_by=$2,confirmation=$3,received_at=$4,confirmed_at=now() WHERE id=$5 RETURNING `+receiptColumns, r.Reference, actor, source, *received, r.ID))
	if e != nil {
		return Receipt{}, e
	}
	if effect := s.effects[c.App]; effect != nil {
		if e = effect(ctx, tx, c, out); e != nil {
			return Receipt{}, e
		}
	}
	if _, e = tx.ExecContext(ctx, `UPDATE payment_contexts SET due_minor=due_minor-$1 WHERE id=$2`, r.Amount, c.ID); e != nil {
		return Receipt{}, e
	}
	if e = event(ctx, tx, r.ID, "confirmed", actor, source); e != nil {
		return Receipt{}, e
	}
	return out, nil
}

func (s *Store) Record(ctx context.Context, c Context, actor string, in RecordInput) (Receipt, error) {
	in.Reference = strings.TrimSpace(in.Reference)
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
	r, e := insertReceipt(ctx, tx, current, in, "provider", actor)
	if e != nil {
		return Receipt{}, e
	}
	out, e := s.confirm(ctx, tx, current, r, actor, "provider", in.Reference, in.ReceivedAt)
	if e != nil {
		return Receipt{}, e
	}
	return out, tx.Commit()
}

func (s *Store) Confirm(ctx context.Context, c Context, receipt, actor, reference string, received *time.Time) (Receipt, error) {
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
	r, e := scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptColumns+` FROM payment_receipts WHERE id=$1 AND context_id=$2 FOR UPDATE`, receipt, c.ID))
	if e != nil {
		return Receipt{}, e
	}
	out, e := s.confirm(ctx, tx, current, r, actor, "provider", strings.TrimSpace(reference), received)
	if e != nil {
		return Receipt{}, e
	}
	return out, tx.Commit()
}

func (s *Store) Evidence(ctx context.Context, c Context, receipt string) ([]byte, string, error) {
	var b []byte
	var kind string
	e := s.db.QueryRowContext(ctx, `SELECT evidence,evidence_type FROM payment_receipts WHERE id=$1 AND context_id=$2 AND evidence IS NOT NULL`, receipt, c.ID).Scan(&b, &kind)
	if errors.Is(e, sql.ErrNoRows) {
		e = ErrNotFound
	}
	return b, kind, e
}

// UPIURI uses the stored receiving destination and amount from the attempt.
func UPIURI(o Option, r *Receipt) string { return makeUPIURI(o, r) }

func (s *Store) Health(ctx context.Context) error {
	if e := s.db.PingContext(ctx); e != nil {
		return fmt.Errorf("payments database: %w", e)
	}
	return nil
}

// AppReceipts returns durable receipt effects scoped to the authenticated app
// account and the app's requested business references.
type AppReceipt struct {
	BusinessRef string `json:"business_ref"`
	Customer    string `json:"customer_id"`
	Receipt
}

func (s *Store) AppReceipts(ctx context.Context, account, app, customer string, scope *Scope, refs []string) ([]AppReceipt, error) {
	if len(refs) == 0 || len(refs) > 2000 {
		return []AppReceipt{}, nil
	}
	var rows *sql.Rows
	var e error
	query := `SELECT id,business_ref,customer_id FROM payment_contexts WHERE account_id=$1 AND app=$2 AND business_ref=ANY($3)`
	if scope != nil {
		rows, e = s.db.QueryContext(ctx, query+` AND payee_kind=$4 AND payee_id=$5`, account, app, refs, scope.Kind, scope.Payee)
	} else {
		rows, e = s.db.QueryContext(ctx, query+` AND customer_id=$4`, account, app, refs, customer)
	}
	if e != nil {
		return nil, e
	}
	type ref struct{ id, business, customer string }
	var contexts []ref
	for rows.Next() {
		var c ref
		if e = rows.Scan(&c.id, &c.business, &c.customer); e != nil {
			rows.Close()
			return nil, e
		}
		contexts = append(contexts, c)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	result := []AppReceipt{}
	for _, c := range contexts {
		items, e := receipts(ctx, s.db, c.id)
		if e != nil {
			return nil, e
		}
		for _, r := range items {
			result = append(result, AppReceipt{c.business, c.customer, r})
		}
	}
	return result, nil
}
