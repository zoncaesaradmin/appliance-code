package monthlyfee

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/identityclient"
)

//go:embed schema.sql
var schema string

const Slug = "monthly-fee"

var zoneID = regexp.MustCompile(`^[A-Za-z0-9_-]{2,128}$`)
var memberID = regexp.MustCompile(`^[0-9a-f-]{32,36}$`)

type Scope struct {
	Account         string
	Provider        string
	ManagedZonities []foundation.ManagedZonity
}

func (s Scope) managedZonityName(id string) string {
	for _, zone := range s.ManagedZonities {
		if zone.ID == id {
			return zone.Name
		}
	}
	return ""
}

type Zonity struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type Recipient struct {
	identityclient.BillingMember
	Excluded bool `json:"excluded"`
}

type Bill struct {
	ID          int64      `json:"id"`
	Month       string     `json:"month"`
	DueDate     string     `json:"due_date"`
	Amount      int64      `json:"amount_minor"`
	Description string     `json:"description"`
	Provider    string     `json:"provider_name"`
	Zonity      string     `json:"zonity_name"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	Reference   *string    `json:"payment_reference,omitempty"`
	PhoneSuffix string     `json:"phone_suffix,omitempty"`
	MemberRef   string     `json:"member_ref,omitempty"`
}

type Preview struct {
	CanIssue   bool        `json:"can_issue"`
	Recipients []Recipient `json:"recipients"`
	Revision   string      `json:"revision"`
	Bills      []Bill      `json:"bills"`
}

type IssueInput struct {
	Zonity      string   `json:"zonity_id"`
	Month       string   `json:"month"`
	DueDate     string   `json:"due_date"`
	Amount      int64    `json:"amount_minor"`
	Description string   `json:"description"`
	Revision    string   `json:"revision"`
	Excluded    []string `json:"excluded"`
}

func monthDate(month string) (string, error) {
	date, err := time.Parse("2006-01", month)
	if err != nil || date.Format("2006-01") != month || date.Year() < 2000 || date.Year() > 9999 {
		return "", foundation.ErrInvalid
	}
	return month + "-01", nil
}

func (s *Service) zonities(ctx context.Context, scope Scope) ([]Zonity, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT ON (zonity_id) zonity_id,zonity_name FROM monthly_fee_batches
		WHERE account_id=$1 AND provider_id=$2 ORDER BY zonity_id,id DESC`, scope.Account, scope.Provider)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[string]Zonity{}
	for rows.Next() {
		var z Zonity
		if err := rows.Scan(&z.ID, &z.Name); err != nil {
			return nil, err
		}
		byID[z.ID] = z
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, zone := range scope.ManagedZonities {
		byID[zone.ID] = Zonity{ID: zone.ID, Name: zone.Name, Active: true}
	}
	zones := make([]Zonity, 0, len(byID))
	for _, zone := range byID {
		zones = append(zones, zone)
	}
	sort.Slice(zones, func(i, j int) bool {
		if zones[i].Name == zones[j].Name {
			return zones[i].ID < zones[j].ID
		}
		return zones[i].Name < zones[j].Name
	})
	return zones, nil
}

const billColumns = `r.id,to_char(b.month,'YYYY-MM'),b.due_date::text,b.amount_minor,b.description,b.provider_name,b.zonity_name,r.paid_at,r.payment_reference`
const billFrom = ` FROM monthly_fee_bills r JOIN monthly_fee_batches b ON b.id=r.batch_id AND b.account_id=r.account_id `

func (s *Service) bills(ctx context.Context, query string, staff bool, args ...any) ([]Bill, error) {
	fields := billColumns
	if staff {
		fields += ",r.phone_suffix,right(r.user_id,8)"
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+fields+billFrom+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Bill{}
	for rows.Next() {
		var b Bill
		dst := []any{&b.ID, &b.Month, &b.DueDate, &b.Amount, &b.Description, &b.Provider, &b.Zonity, &b.PaidAt, &b.Reference}
		if staff {
			dst = append(dst, &b.PhoneSuffix, &b.MemberRef)
		}
		if err := rows.Scan(dst...); err != nil {
			return nil, err
		}
		items = append(items, b)
	}
	return items, rows.Err()
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Service) recipients(ctx context.Context, q queryer, scope Scope, zone, period string) ([]Recipient, string, error) {
	members, err := s.roster.BillingRoster(ctx, scope.Account, zone)
	if err != nil {
		return nil, "", err
	}
	rows, err := q.QueryContext(ctx, `SELECT user_id FROM monthly_fee_exclusions
		WHERE account_id=$1 AND provider_id=$2 AND zonity_id=$3`, scope.Account, scope.Provider, zone)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	excluded := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, "", err
		}
		excluded[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	recipients := make([]Recipient, 0, len(members))
	hash := sha256.New()
	fmt.Fprintf(hash, "%q %q %q %q\n", scope.Account, scope.Provider, zone, period)
	seen := map[string]bool{}
	for _, member := range members {
		if !memberID.MatchString(member.ID) || seen[member.ID] {
			return nil, "", foundation.ErrUnavailable
		}
		seen[member.ID] = true
		recipients = append(recipients, Recipient{BillingMember: member, Excluded: excluded[member.ID]})
		fmt.Fprintf(hash, "%q %q %t\n", member.ID, member.PhoneSuffix, excluded[member.ID])
	}
	return recipients, hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *Service) Preview(ctx context.Context, scope Scope, zone, month string, canManage bool) (Preview, error) {
	out := Preview{Recipients: []Recipient{}, Bills: []Bill{}}
	period, err := monthDate(month)
	if err != nil || !zoneID.MatchString(zone) {
		return out, foundation.ErrInvalid
	}
	out.Bills, err = s.bills(ctx, `WHERE b.account_id=$1 AND b.provider_id=$2 AND b.zonity_id=$3 AND b.month=$4 ORDER BY r.id`, true,
		scope.Account, scope.Provider, zone, period)
	if err != nil || len(out.Bills) > 0 {
		return out, err
	}
	if scope.managedZonityName(zone) == "" {
		// A former Zonity can remain selectable for historical bills in other months.
		var historical bool
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM monthly_fee_batches WHERE account_id=$1 AND provider_id=$2 AND zonity_id=$3)`,
			scope.Account, scope.Provider, zone).Scan(&historical)
		if err == nil && !historical {
			err = foundation.ErrNotFound
		}
		return out, err
	}
	if !canManage {
		return out, nil
	}
	if err := s.policy.Check(ctx, scope.Provider, Slug); err != nil {
		if errors.Is(err, foundation.ErrForbidden) {
			return out, nil
		}
		return out, err
	}
	out.CanIssue = true
	out.Recipients, out.Revision, err = s.recipients(ctx, s.db, scope, zone, period)
	return out, err
}

func (s *Service) Issue(ctx context.Context, scope Scope, actor, providerName string, input IssueInput) error {
	period, err := monthDate(input.Month)
	due, dueErr := time.Parse(time.DateOnly, input.DueDate)
	input.Description = strings.TrimSpace(input.Description)
	if err != nil || dueErr != nil || due.Format(time.DateOnly) != input.DueDate || input.DueDate < period ||
		!zoneID.MatchString(input.Zonity) || len(input.Revision) != 64 || input.Amount < 1 || input.Amount > 1_000_000_000 ||
		input.Description == "" || strings.ContainsRune(input.Description, 0) || utf8.RuneCountInString(input.Description) > 200 || input.Excluded == nil || len(input.Excluded) > 2000 {
		return foundation.ErrInvalid
	}
	ctx = foundation.WithOperatorAccount(ctx, scope.Account)
	zoneName := scope.managedZonityName(input.Zonity)
	if providerName == "" || zoneName == "" {
		return foundation.ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.policy.CheckTx(ctx, tx, scope.Provider, Slug); err != nil {
		return err
	}
	// Serialize issue previews and saved exclusions across months for this provider and Zonity.
	lock := "monthly-fee:" + scope.Account + ":" + scope.Provider + ":" + input.Zonity
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, lock); err != nil {
		return err
	}
	var batch int64
	err = tx.QueryRowContext(ctx, `INSERT INTO monthly_fee_batches(account_id,provider_id,zonity_id,zonity_name,provider_name,month,due_date,amount_minor,description,issued_by)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(account_id,provider_id,zonity_id,month) DO NOTHING RETURNING id`,
		scope.Account, scope.Provider, input.Zonity, zoneName, providerName, period, input.DueDate, input.Amount, input.Description, actor).Scan(&batch)
	if errors.Is(err, sql.ErrNoRows) {
		return foundation.ErrConflict
	}
	if err != nil {
		return err
	}
	recipients, revision, err := s.recipients(ctx, tx, scope, input.Zonity, period)
	if err != nil {
		return err
	}
	if revision != input.Revision {
		return foundation.ErrConflict
	}
	skipped := map[string]bool{}
	for _, id := range input.Excluded {
		skipped[id] = true
	}
	payers, suffixes, excluded, included := []string{}, []string{}, []string{}, []string{}
	for _, member := range recipients {
		if skipped[member.ID] {
			excluded = append(excluded, member.ID)
		} else {
			payers = append(payers, member.ID)
			suffixes = append(suffixes, member.PhoneSuffix)
			if member.Excluded {
				included = append(included, member.ID)
			}
		}
	}
	if len(payers) == 0 || len(excluded) != len(skipped) || len(input.Excluded) != len(skipped) {
		return foundation.ErrInvalid
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM monthly_fee_exclusions WHERE account_id=$1 AND provider_id=$2 AND zonity_id=$3 AND user_id=ANY($4::text[])`,
		scope.Account, scope.Provider, input.Zonity, included); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO monthly_fee_exclusions(account_id,provider_id,zonity_id,user_id)
		SELECT $1,$2,$3,id FROM unnest($4::text[]) AS members(id) ON CONFLICT DO NOTHING`,
		scope.Account, scope.Provider, input.Zonity, excluded); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO monthly_fee_bills(batch_id,account_id,user_id,phone_suffix)
		SELECT $1,$2,member_id,phone_suffix FROM unnest($3::text[],$4::text[]) AS members(member_id,phone_suffix)`,
		batch, scope.Account, payers, suffixes); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) RecordPayment(ctx context.Context, scope Scope, actor string, id int64, ref string) error {
	ref = strings.TrimSpace(ref)
	if id < 1 || ref == "" || strings.ContainsRune(ref, 0) || utf8.RuneCountInString(ref) > 100 {
		return foundation.ErrInvalid
	}
	var recorded int64
	err := s.db.QueryRowContext(ctx, `UPDATE monthly_fee_bills r
		SET paid_at=COALESCE(r.paid_at,now()), recorded_by=COALESCE(r.recorded_by,$4), payment_reference=COALESCE(r.payment_reference,$5)
		FROM monthly_fee_batches b WHERE r.id=$3 AND r.batch_id=b.id AND r.account_id=b.account_id
		AND b.account_id=$1 AND b.provider_id=$2 AND (r.paid_at IS NULL OR r.payment_reference=$5)
		RETURNING r.id`, scope.Account, scope.Provider, id, actor, ref).Scan(&recorded)
	if errors.Is(err, sql.ErrNoRows) {
		return foundation.ErrConflict
	}
	return err
}
