package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type unitDirectoryActor struct {
	account, owner, zone, user, audience string
}

type unitDirectoryStore interface {
	manageUnitDirectory(context.Context, unitDirectoryActor, *unitDirectory) (unitDirectory, error)
	getMemberUnitDirectory(context.Context, unitDirectoryActor) (memberUnitDirectory, error)
	setMemberUnit(context.Context, unitDirectoryActor, string) (memberUnit, error)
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
	if input != nil {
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
	if err != nil || input == nil {
		return current, err
	}
	directory, err := prepareUnitDirectory(current, *input)
	if err != nil {
		return unitDirectory{}, err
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
