package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

type unitDirectoryActor struct {
	account, owner, zone, user, audience string
}

type unitDirectoryStore interface {
	manageUnitDirectory(context.Context, unitDirectoryActor, *unitDirectory) (unitDirectory, error)
	getMemberUnitDirectory(context.Context, unitDirectoryActor) (memberUnitDirectory, error)
	setMemberUnit(context.Context, unitDirectoryActor, string) (memberUnit, error)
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
				VALUES ($1,$2,'residential',now()) ON CONFLICT (id) DO NOTHING
			`, a.zone, a.owner); err != nil {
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
	if err = resolveUnitReports(ctx, tx, a, directory); err != nil {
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
		SELECT COALESCE(unit_id,'') FROM identity_zone_memberships
		WHERE operator_account_id=$1 AND zone_id=$2 AND user_id=$3 AND status='active'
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
	return view, tx.Commit()
}

func (s *PostgresStore) setMemberUnit(ctx context.Context, a unitDirectoryActor, id string) (memberUnit, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return memberUnit{}, err
	}
	defer tx.Rollback()
	if err := lockUnitDirectory(ctx, tx, a); err != nil {
		return memberUnit{}, err
	}
	var user string
	if err := tx.QueryRowContext(ctx, `
		SELECT user_id FROM identity_zone_memberships
		WHERE operator_account_id=$1 AND zone_id=$2 AND user_id=$3 AND status='active' FOR UPDATE
	`, a.account, a.zone, a.user).Scan(&user); err != nil {
		return memberUnit{}, err
	}
	directory, err := readUnitDirectory(ctx, tx, a)
	if err != nil {
		return memberUnit{}, err
	}
	unit, err := directory.findActiveMemberUnit(id)
	if err != nil {
		return memberUnit{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE identity_zone_memberships SET unit_id=$4
		WHERE operator_account_id=$1 AND zone_id=$2 AND user_id=$3 AND status='active'
	`, a.account, a.zone, a.user, id); err != nil {
		return memberUnit{}, err
	}
	return unit, tx.Commit()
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

func resolveUnitReports(ctx context.Context, tx *sql.Tx, a unitDirectoryActor, d unitDirectory) error {
	view, err := d.memberView("")
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(view.Units))
	for _, u := range view.Units {
		keys = append(keys, strings.ToUpper(u.Name))
	}
	_, err = tx.ExecContext(ctx, `UPDATE identity_unit_reports SET resolved_at=now(),resolved_by=$3,resolved_revision=$4 WHERE operator_account_id=$1 AND zone_id=$2 AND resolved_at IS NULL AND (prefix_key||'-'||suffix_key)=ANY($5)`, a.owner, a.zone, a.user, d.Revision, keys)
	return err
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
	_, err = tx.ExecContext(ctx, `INSERT INTO identity_unit_reports(id,operator_account_id,zone_id,user_id,prefix,suffix,prefix_key,suffix_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(operator_account_id,zone_id,user_id,prefix_key,suffix_key) DO UPDATE SET resolved_at=NULL,resolved_by=NULL,resolved_revision=NULL WHERE identity_unit_reports.resolved_at IS NOT NULL`, rand.Text(), a.owner, a.zone, a.user, premise.Code, suffix, strings.ToUpper(premise.Code), strings.ToUpper(suffix))
	if err != nil {
		return unitReportResult{}, err
	}
	return unitReportResult{Reported: true}, tx.Commit()
}
