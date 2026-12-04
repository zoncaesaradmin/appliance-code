package offering

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrForbidden = errors.New("offering access forbidden")

func (s *PostgresStore) ListCatalog(ctx context.Context, actorID string, operator bool) ([]CatalogOffering, error) {
	if !operator || !idPattern.MatchString(actorID) {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT slug,name,description,enabled,updated_at FROM offering_catalog ORDER BY slug`)
	if err != nil {
		return nil, fmt.Errorf("list offering catalog: %w", err)
	}
	defer rows.Close()
	items := make([]CatalogOffering, 0)
	for rows.Next() {
		var item CatalogOffering
		if err := rows.Scan(&item.Slug, &item.Name, &item.Description, &item.Enabled, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan offering catalog: %w", err)
		}
		item.UpdatedAt = item.UpdatedAt.UTC()
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) SetCatalogEnabled(ctx context.Context, actorID, slug string, enabled, operator bool) (CatalogOffering, error) {
	if !operator || !idPattern.MatchString(actorID) || !catalogSlugPattern.MatchString(slug) {
		return CatalogOffering{}, ErrForbidden
	}
	var item CatalogOffering
	err := s.db.QueryRowContext(ctx, `UPDATE offering_catalog SET enabled=$2,updated_at=now() WHERE slug=$1 RETURNING slug,name,description,enabled,updated_at`, slug, enabled).Scan(&item.Slug, &item.Name, &item.Description, &item.Enabled, &item.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return CatalogOffering{}, ErrNotFound
	}
	if err != nil {
		return CatalogOffering{}, fmt.Errorf("set offering catalog state: %w", err)
	}
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

func (s *PostgresStore) ListProviderOfferings(ctx context.Context, actorID, providerID string, operator bool) ([]Offering, error) {
	if err := s.authorizeProvider(ctx, actorID, providerID, operator, false); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,provider_id,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at FROM offering_offerings WHERE provider_id=$1 ORDER BY created_at,id`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list provider offerings: %w", err)
	}
	defer rows.Close()
	items := make([]Offering, 0)
	for rows.Next() {
		item, err := scanOffering(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) CreateOffering(ctx context.Context, actorID string, input OfferingInput, operator bool) (Offering, error) {
	if err := validateOfferingInput(input); err != nil {
		return Offering{}, err
	}
	if err := s.authorizeProvider(ctx, actorID, input.ProviderID, operator, true); err != nil {
		return Offering{}, err
	}
	id, err := newID()
	if err != nil {
		return Offering{}, err
	}
	capabilities, _ := json.Marshal(input.Capabilities)
	availability, _ := json.Marshal(input.Availability)
	// Provider master data is owned by provider-svc. This local row is only an
	// opaque reference used for relational integrity inside the offering DB.
	if _, err := s.db.ExecContext(ctx, `INSERT INTO offering_provider_refs(provider_id) VALUES($1) ON CONFLICT(provider_id) DO UPDATE SET active=true,updated_at=now()`, input.ProviderID); err != nil {
		return Offering{}, fmt.Errorf("ensure offering provider reference: %w", err)
	}
	var item Offering
	err = scanOfferingRow(s.db.QueryRowContext(ctx, `INSERT INTO offering_offerings(id,provider_id,name,description,price_minor,currency,status,capabilities,availability) VALUES($1,$2,$3,$4,$5,$6,'draft',$7,$8) RETURNING id,provider_id,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at`, id, input.ProviderID, strings.TrimSpace(input.Name), strings.TrimSpace(input.Description), input.PriceMinor, strings.ToUpper(strings.TrimSpace(input.Currency)), capabilities, availability), &item)
	if err != nil {
		return Offering{}, fmt.Errorf("create offering: %w", err)
	}
	normalizeOffering(&item)
	return item, nil
}

func (s *PostgresStore) GetOffering(ctx context.Context, actorID, offeringID string, operator bool) (Offering, error) {
	var item Offering
	var providerID string
	err := s.db.QueryRowContext(ctx, `SELECT provider_id FROM offering_offerings WHERE id=$1`, offeringID).Scan(&providerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Offering{}, ErrNotFound
	}
	if err != nil {
		return Offering{}, fmt.Errorf("find offering: %w", err)
	}
	if err := s.authorizeProvider(ctx, actorID, providerID, operator, false); err != nil {
		return Offering{}, err
	}
	err = scanOfferingRow(s.db.QueryRowContext(ctx, `SELECT id,provider_id,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at FROM offering_offerings WHERE id=$1`, offeringID), &item)
	if errors.Is(err, sql.ErrNoRows) {
		return Offering{}, ErrNotFound
	}
	if err != nil {
		return Offering{}, fmt.Errorf("get offering: %w", err)
	}
	normalizeOffering(&item)
	return item, nil
}

func (s *PostgresStore) UpdateOffering(ctx context.Context, actorID, offeringID string, input OfferingInput, operator bool) (Offering, error) {
	if err := validateOfferingInput(input); err != nil {
		return Offering{}, err
	}
	if _, err := s.GetOffering(ctx, actorID, offeringID, operator); err != nil {
		return Offering{}, err
	}
	capabilities, _ := json.Marshal(input.Capabilities)
	availability, _ := json.Marshal(input.Availability)
	var item Offering
	err := scanOfferingRow(s.db.QueryRowContext(ctx, `UPDATE offering_offerings SET name=$2,description=$3,price_minor=$4,currency=$5,capabilities=$6,availability=$7,version=version+1,updated_at=now() WHERE id=$1 RETURNING id,provider_id,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at`, offeringID, strings.TrimSpace(input.Name), strings.TrimSpace(input.Description), input.PriceMinor, strings.ToUpper(strings.TrimSpace(input.Currency)), capabilities, availability), &item)
	if err != nil {
		return Offering{}, fmt.Errorf("update offering: %w", err)
	}
	normalizeOffering(&item)
	return item, nil
}

func (s *PostgresStore) SetOfferingStatus(ctx context.Context, actorID, offeringID, status string, operator bool) (Offering, error) {
	if status != "published" && status != "archived" && status != "draft" {
		return Offering{}, errors.New("invalid offering status")
	}
	current, err := s.GetOffering(ctx, actorID, offeringID, operator)
	if err != nil {
		return Offering{}, err
	}
	var item Offering
	err = scanOfferingRow(s.db.QueryRowContext(ctx, `UPDATE offering_offerings SET status=$2,active=($2 <> 'archived'),version=version+1,updated_at=now() WHERE id=$1 RETURNING id,provider_id,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at`, current.ID, status), &item)
	if err != nil {
		return Offering{}, fmt.Errorf("set offering status: %w", err)
	}
	normalizeOffering(&item)
	return item, nil
}

func (s *PostgresStore) ListCoverage(ctx context.Context, actorID, offeringID string, operator bool) ([]Coverage, error) {
	current, err := s.GetOffering(ctx, actorID, offeringID, operator)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT offering_id,geo_zone_id FROM offering_zonity_coverage WHERE offering_id=$1 ORDER BY geo_zone_id`, current.ID)
	if err != nil {
		return nil, fmt.Errorf("list offering coverage: %w", err)
	}
	defer rows.Close()
	items := make([]Coverage, 0)
	for rows.Next() {
		var item Coverage
		if err := rows.Scan(&item.OfferingID, &item.GeoZoneID); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) SetCoverage(ctx context.Context, actorID, offeringID, geoZoneID string, operator bool) (Coverage, error) {
	if !geoZonePattern.MatchString(geoZoneID) {
		return Coverage{}, errors.New("invalid geo zone")
	}
	if _, err := s.GetOffering(ctx, actorID, offeringID, operator); err != nil {
		return Coverage{}, err
	}
	var item Coverage
	if err := s.db.QueryRowContext(ctx, `INSERT INTO offering_zonity_coverage(offering_id,geo_zone_id) VALUES($1,$2) ON CONFLICT DO NOTHING RETURNING offering_id,geo_zone_id`, offeringID, geoZoneID).Scan(&item.OfferingID, &item.GeoZoneID); errors.Is(err, sql.ErrNoRows) {
		item = Coverage{OfferingID: offeringID, GeoZoneID: geoZoneID}
	} else if err != nil {
		return Coverage{}, fmt.Errorf("set offering coverage: %w", err)
	}
	return item, nil
}

func (s *PostgresStore) DeleteCoverage(ctx context.Context, actorID, offeringID, geoZoneID string, operator bool) error {
	if _, err := s.GetOffering(ctx, actorID, offeringID, operator); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM offering_zonity_coverage WHERE offering_id=$1 AND geo_zone_id=$2`, offeringID, geoZoneID); err != nil {
		return fmt.Errorf("delete offering coverage: %w", err)
	}
	return nil
}

func (s *PostgresStore) authorizeProvider(ctx context.Context, actorID, providerID string, operator, write bool) error {
	if !idPattern.MatchString(actorID) || !idPattern.MatchString(providerID) {
		return ErrForbidden
	}
	if operator {
		return nil
	}
	var role string
	if err := s.db.QueryRowContext(ctx, `SELECT role FROM offering_provider_memberships WHERE provider_id=$1 AND user_id=$2 AND active`, providerID, actorID).Scan(&role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}
		return fmt.Errorf("authorize offering provider: %w", err)
	}
	if write && role != "manager" && role != "provider-admin" && role != "admin" {
		return ErrForbidden
	}
	return nil
}

func validateOfferingInput(input OfferingInput) error {
	if !idPattern.MatchString(input.ProviderID) || strings.TrimSpace(input.Name) == "" || len(input.Name) > 160 || len(input.Description) > 2000 || input.PriceMinor < 0 || len(input.Currency) != 3 {
		return errors.New("invalid offering")
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scanOfferingRow(row scanner, item *Offering) error {
	var capabilities, availability []byte
	if err := row.Scan(&item.ID, &item.ProviderID, &item.Name, &item.Description, &item.PriceMinor, &item.Currency, &item.Active, &item.Status, &item.Version, &capabilities, &availability, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return err
	}
	if err := json.Unmarshal(capabilities, &item.Capabilities); err != nil {
		return err
	}
	if err := json.Unmarshal(availability, &item.Availability); err != nil {
		return err
	}
	normalizeOffering(item)
	return nil
}

func scanOffering(rows scanner) (Offering, error) {
	var item Offering
	if err := scanOfferingRow(rows, &item); err != nil {
		return Offering{}, fmt.Errorf("scan offering: %w", err)
	}
	return item, nil
}

func normalizeOffering(item *Offering) {
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	if item.Status == "" {
		if item.Active {
			item.Status = "published"
		} else {
			item.Status = "archived"
		}
	}
	if item.Capabilities == nil {
		item.Capabilities = []string{}
	}
	if item.Availability == nil {
		item.Availability = map[string]any{}
	}
}

var _ = time.Time{}
