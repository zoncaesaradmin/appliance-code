package geodata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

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

// LockSnapshots serializes snapshot pointer and object mutations across every
// Geo replica. Transaction-scoped locks are released automatically on a lost
// connection. Callers keep local concurrency bounded so this dedicated
// transaction does not exhaust the pool needed by the snapshot operation.
func (s PostgresStore) LockSnapshots(ctx context.Context, try bool) (func(), bool, error) {
	if s.DB == nil {
		return nil, false, errors.New("geo database is required")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	if try {
		var acquired bool
		err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended('zon:geo-snapshots', 0))").Scan(&acquired)
		if err != nil || !acquired {
			_ = tx.Rollback()
			return nil, acquired, err
		}
	} else if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('zon:geo-snapshots', 0))"); err != nil {
		_ = tx.Rollback()
		return nil, false, err
	}
	return func() { _ = tx.Rollback() }, true, nil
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
	var result []byte
	if err := s.DB.QueryRowContext(ctx, `SELECT api.export_zones($1)`, operatorAccountID).Scan(&result); err != nil {
		return nil, fmt.Errorf("export zones: %w", err)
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
	if _, err := tx.ExecContext(ctx, `LOCK TABLE public.zones IN SHARE ROW EXCLUSIVE MODE NOWAIT`); err != nil {
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "55P03" {
			return errRestoreBusy
		}
		return fmt.Errorf("lock zones for restore: %w", err)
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
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit zone restore: %w", err)
	}
	return nil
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
	if err := tx.Commit(); err != nil {
		return SavedZone{}, fmt.Errorf("save zone: commit transaction: %w", err)
	}
	return saved, nil
}

func (s PostgresStore) Delete(ctx context.Context, operatorAccountID, id string) (bool, error) {
	if s.DB == nil {
		return false, errors.New("geo database is required")
	}
	result, err := s.DB.ExecContext(ctx, `DELETE FROM public.zones WHERE id = $1::uuid AND operator_account_id = $2`, id, operatorAccountID)
	if err != nil {
		return false, fmt.Errorf("delete zone %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("delete zone %s result: %w", id, err)
	}
	return rows == 1, nil
}
