package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"appliance-code/sdk/golang/approval"
)

type unitDirectoryActor struct {
	account, owner, zone, user, audience string
	zoneType                             ZoneType
	latitude, longitude                  float64
}

type unitDirectoryStore interface {
	manageUnitDirectory(context.Context, unitDirectoryActor, *unitDirectory) (unitDirectory, error)
	getMemberUnitDirectory(context.Context, unitDirectoryActor) (memberUnitDirectory, error)
	getDiscoverableUnitDirectory(context.Context, unitDirectoryActor) (memberUnitDirectory, error)
	reportMemberUnit(context.Context, unitDirectoryActor, unitPair) (unitReportResult, error)
}

func lockUnitDirectory(ctx context.Context, tx *sql.Tx, a unitDirectoryActor) error {
	// The directory and all member selections in this Zonity share the
	// existing reference lock so a retirement cannot race with a selection.
	var zoneID string
	return tx.QueryRowContext(ctx, `
		SELECT id FROM identity_zones WHERE id=$1 AND operator_account_id=$2 FOR UPDATE
	`, a.zone, a.owner).Scan(&zoneID)
}

func readUnitDirectory(ctx context.Context, tx *sql.Tx, a unitDirectoryActor) (unitDirectory, error) {
	directory := unitDirectory{Premises: []unitPremise{}}
	var payload []byte
	err := tx.QueryRowContext(ctx, `
		SELECT directory FROM identity_unit_directories WHERE operator_account_id=$1 AND zone_id=$2
	`, a.owner, a.zone).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return directory, nil
	}
	if err != nil {
		return unitDirectory{}, err
	}
	err = json.Unmarshal(payload, &directory)
	return directory, err
}

func (s *PostgresStore) manageUnitDirectory(ctx context.Context, a unitDirectoryActor, input *unitDirectory) (unitDirectory, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return unitDirectory{}, err
	}
	defer tx.Rollback()
	if input != nil && !input.Preview {
		if a.audience == "operator" {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO identity_zones (id,operator_account_id,zone_type,created_at)
				VALUES ($1,$2,$3,now()) ON CONFLICT (id) DO NOTHING
			`, a.zone, a.owner, a.zoneType); err != nil {
				return unitDirectory{}, err
			}
		}
		if err := lockUnitDirectory(ctx, tx, a); err != nil {
			return unitDirectory{}, err
		}
	}
	if a.audience == "office" {
		if err := checkActiveOfficeAdmin(ctx, tx, a.account, a.zone, a.user); err != nil {
			return unitDirectory{}, err
		}
	}
	current, err := readUnitDirectory(ctx, tx, a)
	if err != nil {
		return current, err
	}
	if input == nil {
		current.Reports, err = readUnitReports(ctx, tx, a)
		return current, err
	}
	directory, err := prepareUnitDirectory(current, *input)
	if err != nil {
		return unitDirectory{}, err
	}
	if input.Preview {
		directory = directory.previewFrom(current)
		directory.Reports, err = readUnitReports(ctx, tx, a)
		return directory, err
	}
	payload, err := json.Marshal(directory)
	if err != nil {
		return unitDirectory{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO identity_unit_directories (operator_account_id,zone_id,directory)
		VALUES ($1,$2,$3::jsonb)
		ON CONFLICT (operator_account_id,zone_id) DO UPDATE SET directory=EXCLUDED.directory
	`, a.account, a.zone, payload); err != nil {
		return unitDirectory{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO identity_unit_directory_audit (operator_account_id,zone_id,revision,audience,actor_id)
		VALUES ($1,$2,$3,$4,$5)
	`, a.account, a.zone, directory.Revision, a.audience, a.user); err != nil {
		return unitDirectory{}, err
	}
	view, err := directory.memberView("")
	if err != nil {
		return unitDirectory{}, err
	}
	activeIDs := make([]string, 0, len(view.Units))
	for _, unit := range view.Units {
		activeIDs = append(activeIDs, unit.ID)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE identity_unit_associations SET active=false,changed_at=now() WHERE owner_account_id=$1 AND zone_id=$2 AND active AND NOT(unit_id=ANY($3))`, a.owner, a.zone, activeIDs); err != nil {
		return unitDirectory{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE identity_unit_admin_assignments SET active=false WHERE owner_account_id=$1 AND zone_id=$2 AND active AND NOT(unit_id=ANY($3))`, a.owner, a.zone, activeIDs); err != nil {
		return unitDirectory{}, err
	}
	if err = s.closeUnitRequests(ctx, tx, a.owner, a.zone, "", a.user, "unit retired", activeIDs); err != nil {
		return unitDirectory{}, err
	}
	if err = s.resolveUnitReports(ctx, tx, a, directory); err != nil {
		return unitDirectory{}, err
	}
	directory.Reports, err = readUnitReports(ctx, tx, a)
	if err != nil {
		return unitDirectory{}, err
	}
	return directory, tx.Commit()
}

func (s *PostgresStore) getMemberUnitDirectory(ctx context.Context, a unitDirectoryActor) (memberUnitDirectory, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return memberUnitDirectory{}, err
	}
	defer tx.Rollback()
	var selected string
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE((SELECT a.unit_id FROM identity_unit_associations a WHERE a.operator_account_id=m.operator_account_id AND a.zone_id=m.zone_id AND a.user_id=m.user_id AND a.relationship='occupancy' AND a.active ORDER BY a.changed_at DESC,a.unit_id LIMIT 1),'')
 FROM identity_zone_memberships m WHERE m.operator_account_id=$1 AND m.zone_id=$2 AND m.user_id=$3 AND m.status='active'
	`, a.account, a.zone, a.user).Scan(&selected)
	if err != nil {
		return memberUnitDirectory{}, err
	}
	directory, err := readUnitDirectory(ctx, tx, a)
	if err != nil {
		return memberUnitDirectory{}, err
	}
	view, err := directory.memberView(selected)
	if err != nil {
		return memberUnitDirectory{}, err
	}
	if err := unitDirectoryContext(ctx, tx, a, &view); err != nil {
		return view, err
	}
	return view, tx.Commit()
}

func (s *PostgresStore) getDiscoverableUnitDirectory(ctx context.Context, a unitDirectoryActor) (memberUnitDirectory, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return memberUnitDirectory{}, err
	}
	defer tx.Rollback()
	d, err := readUnitDirectory(ctx, tx, a)
	if err != nil {
		return memberUnitDirectory{}, err
	}
	view, err := d.memberView("")
	if err != nil {
		return view, err
	}
	if err = unitDirectoryContext(ctx, tx, a, &view); err != nil {
		return view, err
	}
	return view, tx.Commit()
}

func unitDirectoryContext(ctx context.Context, tx *sql.Tx, a unitDirectoryActor, view *memberUnitDirectory) error {
	if err := tx.QueryRowContext(ctx, activeOfficeAdminSQL, a.owner, a.zone).Scan(&view.HasZonityAdmin); err != nil {
		return err
	}
	var err error
	view.CanRequestZonityAdmin, err = canRequestZonityAdmin(ctx, tx, a.account, a.owner, a.zone, a.user, true)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT unit_id FROM identity_unit_associations WHERE owner_account_id=$1 AND zone_id=$2 AND active AND relationship='ownership' GROUP BY unit_id`, a.owner, a.zone)
	if err != nil {
		return err
	}
	owners := map[string]bool{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		owners[id] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, `SELECT DISTINCT a.unit_id FROM identity_unit_admin_assignments a
 JOIN identity_unit_associations o ON o.owner_account_id=a.owner_account_id AND o.zone_id=a.zone_id AND o.unit_id=a.unit_id AND o.user_id=a.user_id AND o.relationship='occupancy' AND o.active
 JOIN identity_zone_memberships m ON m.operator_account_id=o.operator_account_id AND m.zone_id=o.zone_id AND m.user_id=o.user_id AND m.status='active' AND m.membership_type='resident'
 JOIN identity_users u ON u.id=a.user_id AND u.onboarding_state<>'suspended'
 WHERE a.owner_account_id=$1 AND a.zone_id=$2 AND a.active`, a.owner, a.zone)
	if err != nil {
		return err
	}
	admins := map[string]bool{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		admins[id] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for i := range view.Units {
		u := &view.Units[i]
		u.HasOwner = owners[u.ID]
		u.HasAdmin = u.HasOwner && admins[u.ID]
	}
	return nil
}

// readUnitReports exposes one pending correction per name, without exposing
// residents or their contact information in the directory editor.
func readUnitReports(ctx context.Context, tx *sql.Tx, a unitDirectoryActor) ([]unitReport, error) {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT ON (prefix_key,suffix_key) id,prefix,suffix FROM identity_unit_reports WHERE operator_account_id=$1 AND zone_id=$2 AND resolved_at IS NULL ORDER BY prefix_key,suffix_key,created_at,id`, a.owner, a.zone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var reports []unitReport
	for rows.Next() {
		var report unitReport
		if err = rows.Scan(&report.ID, &report.Prefix, &report.Suffix); err != nil {
			return nil, err
		}
		report.Name = report.Prefix + "-" + report.Suffix
		reports = append(reports, report)
	}
	return reports, rows.Err()
}

func (s *PostgresStore) resolveUnitReports(ctx context.Context, tx *sql.Tx, a unitDirectoryActor, d unitDirectory) error {
	view, err := d.memberView("")
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(view.Units))
	for _, u := range view.Units {
		keys = append(keys, strings.ToUpper(u.Name))
	}
	rows, err := tx.QueryContext(ctx, `UPDATE identity_unit_reports SET resolved_at=now(),resolved_by=$3,resolved_revision=$4 WHERE operator_account_id=$1 AND zone_id=$2 AND resolved_at IS NULL AND (prefix_key||'-'||suffix_key)=ANY($5) RETURNING id`, a.owner, a.zone, a.user, d.Revision, keys)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		w, err := approval.LoadWorkflow(ctx, tx, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		before := w.Version
		w, _, err = w.Review(a.user, approval.Decision{Version: before, Status: approval.Approved, Reason: "Reported unit published"}, time.Now())
		if err != nil {
			return err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return err
		}
		before = w.Version
		w, _, err = w.Activate(before)
		if err != nil {
			return err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) reportMemberUnit(ctx context.Context, a unitDirectoryActor, input unitPair) (unitReportResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return unitReportResult{}, err
	}
	defer tx.Rollback()
	if err = lockUnitDirectory(ctx, tx, a); err != nil {
		return unitReportResult{}, err
	}
	var user string
	if err = tx.QueryRowContext(ctx, `SELECT user_id FROM identity_zone_memberships WHERE operator_account_id=$1 AND zone_id=$2 AND user_id=$3 AND status='active' FOR UPDATE`, a.account, a.zone, a.user).Scan(&user); err != nil {
		return unitReportResult{}, err
	}
	d, err := readUnitDirectory(ctx, tx, a)
	if err != nil {
		return unitReportResult{}, err
	}
	if d.Revision == 0 {
		return unitReportResult{}, errUnitUnavailable
	}
	var premise *unitPremise
	for i := range d.Premises {
		if strings.EqualFold(d.Premises[i].Code, strings.TrimSpace(input.Prefix)) {
			premise = &d.Premises[i]
			break
		}
	}
	if premise == nil || d.prefixExcluded(premise.Code) {
		return unitReportResult{}, errInvalidUnitDirectory
	}
	suffix, err := normalizeSuffix(d.SuffixFormat, input.Suffix)
	if err != nil {
		return unitReportResult{}, err
	}
	for _, u := range premise.Units {
		existing := u.Portion
		if d.SuffixFormat == "numeric" {
			if normalized, e := numericSuffix(existing); e == nil {
				existing = normalized
			}
		}
		if !u.Retired && strings.EqualFold(existing, suffix) {
			choice, e := premise.memberUnit(u)
			return unitReportResult{Unit: &choice}, e
		}
	}
	// Bound pending corrections per resident; open duplicates are idempotent.
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM identity_unit_reports WHERE operator_account_id=$1 AND zone_id=$2 AND user_id=$3 AND resolved_at IS NULL AND (prefix_key<>$4 OR suffix_key<>$5)`, a.owner, a.zone, a.user, strings.ToUpper(premise.Code), strings.ToUpper(suffix)).Scan(&count); err != nil {
		return unitReportResult{}, err
	}
	if count >= 20 {
		return unitReportResult{}, errInvalidUnitDirectory
	}
	var reportID string
	err = tx.QueryRowContext(ctx, `INSERT INTO identity_unit_reports(id,operator_account_id,zone_id,user_id,prefix,suffix,prefix_key,suffix_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(operator_account_id,zone_id,user_id,prefix_key,suffix_key) DO UPDATE SET id=EXCLUDED.id,created_at=now(),resolved_at=NULL,resolved_by=NULL,resolved_revision=NULL WHERE identity_unit_reports.resolved_at IS NOT NULL RETURNING id`, rand.Text(), a.owner, a.zone, a.user, premise.Code, suffix, strings.ToUpper(premise.Code), strings.ToUpper(suffix)).Scan(&reportID)
	if errors.Is(err, sql.ErrNoRows) {
		return unitReportResult{Reported: true}, tx.Commit()
	}
	if err != nil {
		return unitReportResult{}, err
	}
	payload, err := json.Marshal(map[string]string{"member_account": a.account, "prefix": premise.Code, "suffix": suffix})
	if err != nil {
		return unitReportResult{}, err
	}
	w, err := approval.NewWorkflow(reportID, a.user, a.user, approval.Scope{AccountID: a.owner, Kind: "zonity", ID: a.zone}, s.approvalRules["unit-directory-correction"], payload, time.Now())
	if err != nil {
		return unitReportResult{}, err
	}
	if err = s.approvalRepo.Insert(ctx, tx, w); err != nil {
		return unitReportResult{}, err
	}
	return unitReportResult{Reported: true}, tx.Commit()
}
