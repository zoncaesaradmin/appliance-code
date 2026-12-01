package geodata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"appliance-code/sdk/golang/geosnapshot"
)

// PostgresStore uses the Zone Studio API view and save function. ApplySchema
// brings an existing database up to this binary's schema. The chart init
// container applies the same script on a full install.
type PostgresStore struct{ DB *sql.DB }

var _ PagedStore = PostgresStore{}

func (s PostgresStore) Ready(ctx context.Context) error {
	if s.DB == nil {
		return errors.New("geo database is required")
	}
	var version string
	if err := s.DB.QueryRowContext(ctx, `SELECT version FROM public.zone_schema_migrations WHERE version = '005_zone_enrichment.sql'`).Scan(&version); err != nil {
		return fmt.Errorf("geo schema readiness: %w", err)
	}
	return nil
}

func (s PostgresStore) List(ctx context.Context) (json.RawMessage, error) {
	if s.DB == nil {
		return nil, errors.New("geo database is required")
	}
	var result []byte
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(json_agg(row_to_json(z) ORDER BY z.name, z.id), '[]'::json) FROM api.zones z`).Scan(&result)
	if err != nil {
		return nil, fmt.Errorf("list zones: %w", err)
	}
	return json.RawMessage(result), nil
}

func (s PostgresStore) Search(ctx context.Context, term string, limit, offset int) (json.RawMessage, int, error) {
	if s.DB == nil {
		return nil, 0, errors.New("geo database is required")
	}
	pattern := "%" + term + "%"
	var total int
	if err := s.DB.QueryRowContext(ctx, `
		SELECT count(*)
		FROM api.zones z
		WHERE $1 = '' OR z.name ILIKE $2 OR z.id::text ILIKE $2 OR z.description ILIKE $2`, term, pattern).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count zones: %w", err)
	}
	var result []byte
	if err := s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(json_agg(row_to_json(page) ORDER BY page.name, page.id), '[]'::json)
		FROM (
			SELECT z.*
			FROM api.zones z
			WHERE $1 = '' OR z.name ILIKE $2 OR z.id::text ILIKE $2 OR z.description ILIKE $2
			ORDER BY z.name, z.id
			LIMIT $3 OFFSET $4
		) page`, term, pattern, limit, offset).Scan(&result); err != nil {
		return nil, 0, fmt.Errorf("list zone page: %w", err)
	}
	return json.RawMessage(result), total, nil
}

func (s PostgresStore) Export(ctx context.Context) (json.RawMessage, error) {
	if s.DB == nil {
		return nil, errors.New("geo database is required")
	}
	var result []byte
	if err := s.DB.QueryRowContext(ctx, `SELECT api.export_zones()`).Scan(&result); err != nil {
		return nil, fmt.Errorf("export zones: %w", err)
	}
	return json.RawMessage(result), nil
}

func (s PostgresStore) ReplaceZones(ctx context.Context, zones []geosnapshot.Zone) (int, error) {
	return geosnapshot.PostgresLoader{DB: s.DB}.ReplaceZones(ctx, zones)
}

func (s PostgresStore) Save(ctx context.Context, request SaveRequest) (SavedZone, error) {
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
	err = tx.QueryRowContext(ctx, `SELECT api.save_zone($1, $2, $3::jsonb, $4::uuid, $5::integer)::text`, request.Name, request.Description, string(request.Geometry), request.ID, request.Revision).Scan(&id)
	if err != nil {
		return SavedZone{}, fmt.Errorf("save zone: %w", err)
	}
	var saved SavedZone
	err = tx.QueryRowContext(ctx, `
		SELECT id::text, name, center_latitude, center_longitude
		FROM public.zones
		WHERE id = $1::uuid`, id).Scan(&saved.ID, &saved.Name, &saved.Latitude, &saved.Longitude)
	if err != nil {
		return SavedZone{}, fmt.Errorf("save zone: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return SavedZone{}, fmt.Errorf("save zone: commit transaction: %w", err)
	}
	return saved, nil
}

func (s PostgresStore) Delete(ctx context.Context, id string) (bool, error) {
	if s.DB == nil {
		return false, errors.New("geo database is required")
	}
	result, err := s.DB.ExecContext(ctx, `DELETE FROM public.zones WHERE id = $1::uuid`, id)
	if err != nil {
		return false, fmt.Errorf("delete zone %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("delete zone %s result: %w", id, err)
	}
	return rows == 1, nil
}
