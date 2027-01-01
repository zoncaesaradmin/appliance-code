package geodata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
)

// PostgresStore uses the Zone Studio API view and save function. The chart and
// Geo process initialize the same latest schema on a clean database.
type PostgresStore struct{ DB *sql.DB }

var _ PagedStore = PostgresStore{}

func (s PostgresStore) Ready(ctx context.Context) error {
	if s.DB == nil {
		return errors.New("geo database is required")
	}
	return s.DB.PingContext(ctx)
}

func (s PostgresStore) List(ctx context.Context, operatorAccountID string) (json.RawMessage, error) {
	if s.DB == nil {
		return nil, errors.New("geo database is required")
	}
	var result []byte
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(json_agg(row_to_json(z) ORDER BY z.name, z.id), '[]'::json) FROM api.zones z WHERE z.operator_account_id = $1 OR z.access_scope = 'platform_shared'`, operatorAccountID).Scan(&result)
	if err != nil {
		return nil, fmt.Errorf("list zones: %w", err)
	}
	return json.RawMessage(result), nil
}

func (s PostgresStore) Search(ctx context.Context, operatorAccountID, term string, limit, offset int) (json.RawMessage, int, error) {
	if s.DB == nil {
		return nil, 0, errors.New("geo database is required")
	}
	pattern := "%" + term + "%"
	var total int
	if err := s.DB.QueryRowContext(ctx, `
		SELECT count(*)
		FROM api.zones z
		WHERE (z.operator_account_id = $1 OR z.access_scope = 'platform_shared') AND ($2 = '' OR z.name ILIKE $3 OR z.id::text ILIKE $3 OR z.description ILIKE $3)`, operatorAccountID, term, pattern).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count zones: %w", err)
	}
	var result []byte
	if err := s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(json_agg(row_to_json(page) ORDER BY page.name, page.id), '[]'::json)
		FROM (
			SELECT z.*
			FROM api.zones z
			WHERE (z.operator_account_id = $1 OR z.access_scope = 'platform_shared') AND ($2 = '' OR z.name ILIKE $3 OR z.id::text ILIKE $3 OR z.description ILIKE $3)
			ORDER BY z.name, z.id
			LIMIT $4 OFFSET $5
		) page`, operatorAccountID, term, pattern, limit, offset).Scan(&result); err != nil {
		return nil, 0, fmt.Errorf("list zone page: %w", err)
	}
	return json.RawMessage(result), total, nil
}

func (s PostgresStore) Export(ctx context.Context, operatorAccountID string) (json.RawMessage, error) {
	if s.DB == nil {
		return nil, errors.New("geo database is required")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := bindSnapshotFence(ctx, tx); err != nil {
		return nil, err
	}
	var result []byte
	if err := tx.QueryRowContext(ctx, `SELECT api.export_zones($1)`, operatorAccountID).Scan(&result); err != nil {
		return nil, fmt.Errorf("export zones: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return json.RawMessage(result), nil
}

func (s PostgresStore) ReplaceZones(ctx context.Context, zones []geosnapshot.Zone) (int, error) {
	return geosnapshot.PostgresLoader{DB: s.DB}.ReplaceZones(ctx, zones)
}

var errRestoreBusy = errors.New("zone data is being updated")

// RestoreZones replaces the account's full owned set. The lock conflicts
// with inserts, updates and deletes while allowing readers to see the old
// committed set until the restore commits.
func (s PostgresStore) RestoreZones(ctx context.Context, account string, zones []geosnapshot.Zone) error {
	return s.restoreZones(ctx, account, zones, nil)
}

func (s PostgresStore) restorePublished(ctx context.Context, account string, zones []geosnapshot.Zone, published *publishedSnapshot) error {
	return s.restoreZones(ctx, account, zones, published)
}

func (s PostgresStore) publishedStatus(ctx context.Context, account, source string) (SnapshotStatus, error) {
	status := SnapshotStatus{Consumer: true}
	var exported, applied time.Time
	err := s.DB.QueryRowContext(ctx, `SELECT snapshot_id,content_sha256,exported_at,applied_at FROM public.geo_snapshot_sync WHERE operator_account_id=$1 AND source=$2`, account, source).Scan(&status.SnapshotID, &status.ContentSHA256, &exported, &applied)
	if errors.Is(err, sql.ErrNoRows) {
		return status, nil
	}
	if err != nil {
		return status, err
	}
	status.ExportedAt = exported.UTC().Format(time.RFC3339Nano)
	status.AppliedAt = applied.UTC().Format(time.RFC3339Nano)
	return status, nil
}

func (s PostgresStore) restoreZones(ctx context.Context, account string, zones []geosnapshot.Zone, published *publishedSnapshot) error {
	if s.DB == nil {
		return errors.New("geo database is required")
	}
	for _, zone := range zones {
		if zone.OperatorAccountID != account {
			return errors.New("zone is outside the restore account")
		}
	}
	if zones == nil {
		zones = []geosnapshot.Zone{}
	}
	payload, err := json.Marshal(zones)
	if err != nil {
		return fmt.Errorf("encode zone restore: %w", err)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin zone restore: %w", err)
	}
	defer tx.Rollback()
	if err := bindSnapshotFence(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `LOCK TABLE public.zones IN SHARE ROW EXCLUSIVE MODE NOWAIT`); err != nil {
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "55P03" {
			return errRestoreBusy
		}
		return fmt.Errorf("lock zones for restore: %w", err)
	}
	if published != nil {
		var source, digest, snapshotID string
		var exported time.Time
		err := tx.QueryRowContext(ctx, `SELECT source, content_sha256, snapshot_id, exported_at FROM public.geo_snapshot_sync WHERE operator_account_id=$1`, account).Scan(&source, &digest, &snapshotID, &exported)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		incoming, parseErr := time.Parse(time.RFC3339Nano, published.Manifest.ExportedAt)
		if parseErr != nil {
			return parseErr
		}
		if err == nil && source != published.Source {
			return errors.New("published Geo source changed; reconcile the recorded dataset first")
		}
		if err == nil && published.Latest && incoming.Before(exported) {
			return errOlderSnapshot
		}
		if err == nil && digest == published.Manifest.ContentSHA256 {
			if snapshotID == published.Manifest.SnapshotID {
				return tx.Commit()
			}
			// Identical content does not advance zone revisions on each poll.
			if err := recordPublishedSnapshot(ctx, tx, account, published); err != nil {
				return err
			}
			return tx.Commit()
		}
		var missing bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.zones live WHERE live.operator_account_id=$2 AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements($1::jsonb) zone WHERE (zone->>'id')::uuid=live.id))`, string(payload), account).Scan(&missing); err != nil {
			return err
		}
		// An omitted ID may still have a membership, unit or commerce record in
		// another service. Defer retirement until those owners can reconcile it.
		if missing {
			return errSnapshotWouldRetire
		}
	}
	// Preserve UUIDs, and advance revisions of existing zones to invalidate
	// edits that were opened against the previous runtime view.
	var count int
	err = tx.QueryRowContext(ctx, `
		SELECT api.import_zones(COALESCE(jsonb_agg(
			CASE WHEN live.id IS NULL THEN zone
				ELSE jsonb_set(zone, '{revision}', to_jsonb(greatest(live.revision + 1, (zone->>'revision')::integer)))
			END ORDER BY ordinality), '[]'::jsonb))
		FROM jsonb_array_elements($1::jsonb) WITH ORDINALITY AS snapshot(zone, ordinality)
		LEFT JOIN public.zones live ON live.id = (zone->>'id')::uuid AND live.operator_account_id = $2`, string(payload), account).Scan(&count)
	if err != nil {
		return fmt.Errorf("import zones: %w", err)
	}
	if count != len(zones) {
		return fmt.Errorf("zone restore reported %d rows, expected %d", count, len(zones))
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM public.zones live WHERE live.operator_account_id = $2
		AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements($1::jsonb) zone WHERE (zone->>'id')::uuid = live.id)`,
		string(payload), account); err != nil {
		return fmt.Errorf("remove zones absent from snapshot: %w", err)
	}
	if published != nil {
		if err := recordPublishedSnapshot(ctx, tx, account, published); err != nil {
			return err
		}
	} else {
		// Local authoring restore invalidates a previously applied source receipt.
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.geo_snapshot_sync WHERE operator_account_id=$1`, account); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit zone restore: %w", err)
	}
	return nil
}

func recordPublishedSnapshot(ctx context.Context, tx *sql.Tx, account string, published *publishedSnapshot) error {
	m := published.Manifest
	_, err := tx.ExecContext(ctx, `INSERT INTO public.geo_snapshot_sync(operator_account_id,source,snapshot_id,content_sha256,exported_at) VALUES($1,$2,$3,$4,$5::timestamptz) ON CONFLICT(operator_account_id) DO UPDATE SET source=EXCLUDED.source,snapshot_id=EXCLUDED.snapshot_id,content_sha256=EXCLUDED.content_sha256,exported_at=EXCLUDED.exported_at,applied_at=now()`, account, published.Source, m.SnapshotID, m.ContentSHA256, m.ExportedAt)
	return err
}

func (s PostgresStore) Save(ctx context.Context, operatorAccountID string, request SaveRequest) (SavedZone, error) {
	if s.DB == nil {
		return SavedZone{}, errors.New("geo database is required")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return SavedZone{}, fmt.Errorf("save zone: begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Keep the function call and row lookup as separate statements. Calling the
	// mutating save function inside a CTE and joining public.zones in that same
	// statement can leave the SELECT on the pre-statement snapshot: the insert
	// commits, but database/sql receives sql.ErrNoRows while scanning. That
	// produced a 400 after a successful insert and made browser retries create
	// duplicate zones.
	var id string
	err = tx.QueryRowContext(ctx, `SELECT api.save_zone($1, $2, $3::jsonb, $4::uuid, $5::integer, $6, $7, $8)::text`, request.Name, request.Description, string(request.Geometry), request.ID, request.Revision, operatorAccountID, request.ZoneType, request.AccessScope).Scan(&id)
	if err != nil {
		return SavedZone{}, fmt.Errorf("save zone: %w", err)
	}
	var saved SavedZone
	err = tx.QueryRowContext(ctx, `
		SELECT id::text, name, operator_account_id, zone_type, access_scope, center_latitude, center_longitude
		FROM public.zones
		WHERE id = $1::uuid AND operator_account_id = $2`, id, operatorAccountID).Scan(&saved.ID, &saved.Name, &saved.OperatorAccountID, &saved.ZoneType, &saved.AccessScope, &saved.Latitude, &saved.Longitude)
	if err != nil {
		return SavedZone{}, fmt.Errorf("save zone: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.geo_snapshot_sync WHERE operator_account_id=$1`, operatorAccountID); err != nil {
		return SavedZone{}, err
	}
	if err := tx.Commit(); err != nil {
		return SavedZone{}, fmt.Errorf("save zone: commit transaction: %w", err)
	}
	return saved, nil
}

func (s PostgresStore) Delete(ctx context.Context, operatorAccountID, id string) (bool, error) {
	if s.DB == nil {
		return false, errors.New("geo database is required")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM public.zones WHERE id = $1::uuid AND operator_account_id = $2`, id, operatorAccountID)
	if err != nil {
		return false, fmt.Errorf("delete zone %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("delete zone %s result: %w", id, err)
	}
	if rows == 1 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.geo_snapshot_sync WHERE operator_account_id=$1`, operatorAccountID); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return rows == 1, nil
}
