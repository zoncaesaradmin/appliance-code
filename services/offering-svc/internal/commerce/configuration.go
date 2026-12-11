package commerce

import (
	"appliance-code/services/offering-svc/internal/foundation"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func (s *PostgresStore) ListProviderOfferings(ctx context.Context, actorID, providerID string, operator bool) ([]Offering, error) {
	if err := s.policy.AuthorizeProvider(ctx, actorID, providerID, operator, false); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,provider_id,catalog_slug,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at FROM offering_offerings WHERE provider_id=$1 AND NOT EXISTS (SELECT 1 FROM offering_menu_variants m WHERE m.item_id=offering_offerings.id) ORDER BY created_at,id`, providerID)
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
	if err := s.policy.AuthorizeProvider(ctx, actorID, input.ProviderID, operator, true); err != nil {
		return Offering{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Offering{}, err
	}
	defer tx.Rollback()
	if err := s.policy.CheckCommerce(ctx, tx, input.ProviderID, input.CatalogSlug); err != nil {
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
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_provider_refs(provider_id) VALUES($1) ON CONFLICT(provider_id) DO NOTHING`, input.ProviderID); err != nil {
		return Offering{}, fmt.Errorf("ensure offering provider reference: %w", err)
	}
	var item Offering
	err = scanOfferingRow(tx.QueryRowContext(ctx, `INSERT INTO offering_offerings(id,provider_id,catalog_slug,name,description,price_minor,currency,status,capabilities,availability) VALUES($1,$2,$3,$4,$5,$6,$7,'draft',$8,$9) RETURNING id,provider_id,catalog_slug,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at`, id, input.ProviderID, input.CatalogSlug, strings.TrimSpace(input.Name), strings.TrimSpace(input.Description), input.PriceMinor, strings.ToUpper(strings.TrimSpace(input.Currency)), capabilities, availability), &item)
	if err != nil {
		return Offering{}, fmt.Errorf("create offering: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return item, err
	}
	return item, nil
}

func (s *PostgresStore) GetOffering(ctx context.Context, actorID, offeringID string, operator bool) (Offering, error) {
	var item Offering
	var providerID string
	err := s.db.QueryRowContext(ctx, `SELECT provider_id FROM offering_offerings WHERE id=$1 AND ($2 OR NOT EXISTS (SELECT 1 FROM offering_menu_variants m WHERE m.item_id=offering_offerings.id))`, offeringID, operator).Scan(&providerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Offering{}, foundation.ErrNotFound
	}
	if err != nil {
		return Offering{}, fmt.Errorf("find offering: %w", err)
	}
	if err := s.policy.AuthorizeProvider(ctx, actorID, providerID, operator, false); err != nil {
		return Offering{}, err
	}
	err = scanOfferingRow(s.db.QueryRowContext(ctx, `SELECT id,provider_id,catalog_slug,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at FROM offering_offerings WHERE id=$1`, offeringID), &item)
	if errors.Is(err, sql.ErrNoRows) {
		return Offering{}, foundation.ErrNotFound
	}
	if err != nil {
		return Offering{}, fmt.Errorf("get offering: %w", err)
	}
	return item, nil
}

func (s *PostgresStore) UpdateOffering(ctx context.Context, actorID, offeringID string, input OfferingInput, operator bool) (Offering, error) {
	if err := validateOfferingInput(input); err != nil {
		return Offering{}, err
	}
	current, err := s.GetOffering(ctx, actorID, offeringID, operator)
	if err != nil {
		return Offering{}, err
	}
	if input.ProviderID != current.ProviderID || input.CatalogSlug != current.CatalogSlug {
		return Offering{}, foundation.ErrForbidden
	}
	if err := s.policy.AuthorizeProvider(ctx, actorID, current.ProviderID, operator, true); err != nil {
		return Offering{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Offering{}, err
	}
	defer tx.Rollback()
	if err := s.policy.CheckCommerce(ctx, tx, input.ProviderID, input.CatalogSlug); err != nil {
		return Offering{}, err
	}
	capabilities, _ := json.Marshal(input.Capabilities)
	availability, _ := json.Marshal(input.Availability)
	var item Offering
	err = scanOfferingRow(tx.QueryRowContext(ctx, `UPDATE offering_offerings SET catalog_slug=$2,name=$3,description=$4,price_minor=$5,currency=$6,capabilities=$7,availability=$8,version=version+1,updated_at=now() WHERE id=$1 RETURNING id,provider_id,catalog_slug,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at`, offeringID, input.CatalogSlug, strings.TrimSpace(input.Name), strings.TrimSpace(input.Description), input.PriceMinor, strings.ToUpper(strings.TrimSpace(input.Currency)), capabilities, availability), &item)
	if err != nil {
		return Offering{}, fmt.Errorf("update offering: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return item, err
	}
	return item, nil
}

func (s *PostgresStore) SetOfferingStatus(ctx context.Context, actorID, offeringID, status string, operator bool) (Offering, error) {
	if status != "published" && status != "archived" && status != "draft" {
		return Offering{}, fmt.Errorf("%w: invalid offering status", foundation.ErrInvalid)
	}
	current, err := s.GetOffering(ctx, actorID, offeringID, operator)
	if err != nil {
		return Offering{}, err
	}
	if err := s.policy.AuthorizeProvider(ctx, actorID, current.ProviderID, operator, true); err != nil {
		return Offering{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Offering{}, err
	}
	defer tx.Rollback()
	if status == "published" {
		if err := s.policy.CheckCommerce(ctx, tx, current.ProviderID, current.CatalogSlug); err != nil {
			return Offering{}, err
		}
	}
	var item Offering
	err = scanOfferingRow(tx.QueryRowContext(ctx, `UPDATE offering_offerings SET status=$2,active=($2 <> 'archived'),version=version+1,updated_at=now() WHERE id=$1 RETURNING id,provider_id,catalog_slug,name,description,price_minor,currency,active,status,version,capabilities,availability,created_at,updated_at`, current.ID, status), &item)
	if err != nil {
		return Offering{}, fmt.Errorf("set offering status: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return item, err
	}
	return item, nil
}

// Legacy coverage remains optional outside this commerce module. Provider
// deactivation and operator restrictions are independent retained preferences.
func (s *PostgresStore) ListCoverage(ctx context.Context, actor, id string, operator bool) ([]Coverage, error) {
	current, err := s.GetOffering(ctx, actor, id, operator)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT offering_id,geo_zone_id,active,restricted FROM offering_zonity_coverage WHERE offering_id=$1 ORDER BY geo_zone_id`, current.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Coverage{}
	for rows.Next() {
		var item Coverage
		if err := rows.Scan(&item.OfferingID, &item.GeoZoneID, &item.Active, &item.Restricted); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	writable := s.policy.AuthorizeProvider(ctx, actor, current.ProviderID, operator, true)
	if writable != nil && !errors.Is(writable, foundation.ErrForbidden) {
		return nil, writable
	}
	for i := range items {
		items[i].AuthorizedActions = []string{}
		if writable != nil {
			continue
		}
		if operator {
			items[i].AuthorizedActions = []string{"restrict", "unrestrict"}
		} else {
			items[i].AuthorizedActions = []string{"deactivate"}
			if !items[i].Restricted {
				items[i].AuthorizedActions = append(items[i].AuthorizedActions, "activate")
			}
		}
	}
	return items, nil
}

func (s *PostgresStore) SetCoverage(ctx context.Context, actor, id, zone string, operator bool) (Coverage, error) {
	if !geoZonePattern.MatchString(zone) {
		return Coverage{}, foundation.ErrInvalid
	}
	current, err := s.GetOffering(ctx, actor, id, operator)
	if err != nil {
		return Coverage{}, err
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, current.ProviderID, operator, true); err != nil {
		return Coverage{}, err
	}
	if err := s.zones.Validate(ctx, foundation.OperatorAccount(ctx), zone); err != nil {
		return Coverage{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Coverage{}, err
	}
	defer tx.Rollback()
	if !operator {
		if err := s.policy.CheckCommerce(ctx, tx, current.ProviderID, current.CatalogSlug); err != nil {
			return Coverage{}, err
		}
	}
	query := `INSERT INTO offering_zonity_coverage(offering_id,geo_zone_id) VALUES($1,$2) ON CONFLICT(offering_id,geo_zone_id) DO UPDATE SET active=true WHERE NOT offering_zonity_coverage.restricted RETURNING offering_id,geo_zone_id,active,restricted`
	if operator {
		query = `INSERT INTO offering_zonity_coverage(offering_id,geo_zone_id,active)
			VALUES($1,$2,NOT EXISTS(SELECT 1 FROM offering_menu_variants WHERE item_id=$1))
			ON CONFLICT(offering_id,geo_zone_id) DO UPDATE SET restricted=false RETURNING offering_id,geo_zone_id,active,restricted`
	}
	var item Coverage
	err = tx.QueryRowContext(ctx, query, id, zone).Scan(&item.OfferingID, &item.GeoZoneID, &item.Active, &item.Restricted)
	if errors.Is(err, sql.ErrNoRows) {
		return item, foundation.ErrForbidden
	}
	if err != nil {
		return item, err
	}
	if err := tx.Commit(); err != nil {
		return item, err
	}
	item.AuthorizedActions = []string{}
	return item, nil
}

func (s *PostgresStore) DeleteCoverage(ctx context.Context, actor, id, zone string, operator bool) error {
	if !geoZonePattern.MatchString(zone) {
		return foundation.ErrInvalid
	}
	current, err := s.GetOffering(ctx, actor, id, operator)
	if err != nil {
		return err
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, current.ProviderID, operator, true); err != nil {
		return err
	}
	// Removal must work even if availability/participation or the external zone
	// was disabled. Operator restrictions retain a tombstone against re-creation.
	if operator {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		// Menu admission locks the item even when it inherits coverage and has no zone row.
		if _, err := tx.ExecContext(ctx, `SELECT id FROM offering_offerings WHERE id=$1 FOR UPDATE`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO offering_zonity_coverage(offering_id,geo_zone_id,active,restricted)
			VALUES($1,$2,NOT EXISTS(SELECT 1 FROM offering_menu_variants WHERE item_id=$1),true) ON CONFLICT(offering_id,geo_zone_id) DO UPDATE SET restricted=true`, id, zone); err != nil {
			return err
		}
		return tx.Commit()
	} else {
		_, err = s.db.ExecContext(ctx, `UPDATE offering_zonity_coverage SET active=false WHERE offering_id=$1 AND geo_zone_id=$2`, id, zone)
	}
	return err
}

func validateOfferingInput(input OfferingInput) error {
	if !idPattern.MatchString(input.ProviderID) || !foundation.ValidCatalogSlug(input.CatalogSlug) || strings.TrimSpace(input.Name) == "" || len(input.Name) > 160 || len(input.Description) > 2000 || input.PriceMinor < 0 || !currencyPattern.MatchString(strings.ToUpper(strings.TrimSpace(input.Currency))) {
		return fmt.Errorf("%w: invalid offering", foundation.ErrInvalid)
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scanOfferingRow(row scanner, item *Offering) error {
	var capabilities, availability []byte
	if err := row.Scan(&item.ID, &item.ProviderID, &item.CatalogSlug, &item.Name, &item.Description, &item.PriceMinor, &item.Currency, &item.Active, &item.Status, &item.Version, &capabilities, &availability, &item.CreatedAt, &item.UpdatedAt); err != nil {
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
	if item.Capabilities == nil {
		item.Capabilities = []string{}
	}
	if item.Availability == nil {
		item.Availability = map[string]any{}
	}
}
