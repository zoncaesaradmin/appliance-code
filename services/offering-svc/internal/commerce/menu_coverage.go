package commerce

import (
	"context"
	"database/sql"
	"slices"

	"appliance-code/services/offering-svc/internal/foundation"
)

type MenuCoverageKey struct {
	ZonityID string `json:"zonity_id"`
	Slug     string `json:"offering_slug"`
}

type MenuCoverageChange struct {
	MenuCoverageKey
	ProviderID string `json:"provider_id"`
	Enabled    *bool  `json:"enabled"`
	Serving    *bool  `json:"serving,omitempty"`
}

type ZonityServing struct {
	ZonityID string `json:"zonity_id"`
	Serving  bool   `json:"serving"`
}

type MenuCoverageSettings struct {
	Enabled      []MenuCoverageKey `json:"enabled"`
	OutsideRange []ZonityOption    `json:"outside_range"`
	Zonities     []ZonityServing   `json:"zonities"`
}

func (s *PostgresStore) ProviderMenuCoverage(ctx context.Context, actor, provider string) (MenuCoverageSettings, error) {
	result := MenuCoverageSettings{Enabled: []MenuCoverageKey{}, OutsideRange: []ZonityOption{}, Zonities: []ZonityServing{}}
	account, settings, err := s.resolveZonitySearch(ctx, actor, provider)
	if err != nil {
		return result, err
	}
	result.Enabled, err = s.enabledMenuCoverage(ctx, account, provider)
	if err != nil {
		return result, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT geo_zone_id,serving FROM offering_provider_zonities WHERE operator_account_id=$1 AND provider_id=$2 ORDER BY geo_zone_id`, account, provider)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var z ZonityServing
		if err := rows.Scan(&z.ZonityID, &z.Serving); err != nil {
			rows.Close()
			return result, err
		}
		result.Zonities = append(result.Zonities, z)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || settings == nil {
		return result, err
	}
	ids := make([]string, 0, len(result.Enabled))
	for _, setting := range result.Enabled {
		ids = append(ids, setting.ZonityID)
	}
	for _, z := range result.Zonities {
		ids = append(ids, z.ZonityID)
	}
	slices.Sort(ids)
	for batch := range slices.Chunk(slices.Compact(ids), 100) {
		page, err := s.nearbyMenuZonities(ctx, account, *settings, 0, batch)
		if err != nil {
			return result, err
		}
		for _, zone := range page.Selected {
			if zone.DistanceKM != nil && *zone.DistanceKM > settings.RadiusKM {
				result.OutsideRange = append(result.OutsideRange, zone)
			}
		}
	}
	return result, nil
}

func (s *PostgresStore) enabledMenuCoverage(ctx context.Context, account, provider string) ([]MenuCoverageKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT geo_zone_id,catalog_slug FROM offering_menu_zonity_coverage WHERE operator_account_id=$1 AND provider_id=$2 AND enabled
		UNION
		SELECT z.geo_zone_id,p.catalog_slug FROM offering_zonity_coverage z
		JOIN offering_menu_variants v ON v.item_id=z.offering_id
		JOIN offering_menu_products p ON p.id=v.product_id
		WHERE p.operator_account_id=$1 AND p.provider_id=$2 AND z.active AND NOT z.restricted
		AND NOT EXISTS (SELECT 1 FROM offering_menu_zonity_coverage c WHERE c.operator_account_id=p.operator_account_id AND c.provider_id=p.provider_id AND c.catalog_slug=p.catalog_slug AND c.geo_zone_id=z.geo_zone_id)
		ORDER BY geo_zone_id,catalog_slug`, account, provider)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	configured := []MenuCoverageKey{}
	for rows.Next() {
		var key MenuCoverageKey
		if err := rows.Scan(&key.ZonityID, &key.Slug); err != nil {
			return nil, err
		}
		configured = append(configured, key)
	}
	return configured, rows.Err()
}

func (s *PostgresStore) SetProviderMenuCoverage(ctx context.Context, actor string, change MenuCoverageChange) error {
	account := foundation.OperatorAccount(ctx)
	if change.Serving != nil {
		return s.setZonityServing(ctx, actor, change)
	}
	if account == "" || change.Enabled == nil || !geoZonePattern.MatchString(change.ZonityID) || !foundation.ValidCatalogSlug(change.Slug) {
		return foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, change.ProviderID, false, true); err != nil {
		return err
	}
	if _, err := s.menuOfferingName(ctx, change.Slug); err != nil {
		return err
	}
	if *change.Enabled {
		if err := s.zones.Validate(ctx, account, change.ZonityID); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if *change.Enabled {
		if err := s.checkEligibilityTx(ctx, tx, change.ProviderID, change.Slug); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, menuCoverageLockKey(account, change.ProviderID, change.Slug, change.ZonityID)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_provider_refs(provider_id) VALUES($1) ON CONFLICT DO NOTHING`, change.ProviderID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_menu_zonity_coverage(operator_account_id,provider_id,catalog_slug,geo_zone_id,enabled)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT (operator_account_id,provider_id,catalog_slug,geo_zone_id) DO UPDATE SET enabled=excluded.enabled`,
		account, change.ProviderID, change.Slug, change.ZonityID, *change.Enabled); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresStore) setZonityServing(ctx context.Context, actor string, change MenuCoverageChange) error {
	account := foundation.OperatorAccount(ctx)
	if account == "" || change.Enabled != nil || change.Slug != "" || !geoZonePattern.MatchString(change.ZonityID) {
		return foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, change.ProviderID, false, true); err != nil {
		return err
	}
	if *change.Serving {
		if err := s.zones.Validate(ctx, account, change.ZonityID); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, zonityServingLockKey(account, change.ProviderID, change.ZonityID)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_provider_refs(provider_id) VALUES($1) ON CONFLICT DO NOTHING`, change.ProviderID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_provider_zonities(operator_account_id,provider_id,geo_zone_id,serving) VALUES($1,$2,$3,$4) ON CONFLICT(operator_account_id,provider_id,geo_zone_id) DO UPDATE SET serving=excluded.serving`, account, change.ProviderID, change.ZonityID, *change.Serving); err != nil {
		return err
	}
	return tx.Commit()
}

func zonityServingLockKey(account, provider, zone string) string {
	return "offering-zonity-serving:" + account + ":" + provider + ":" + zone
}

func menuCoverageLockKey(account, provider, slug, zone string) string {
	return "offering-menu-coverage:" + account + ":" + provider + ":" + slug + ":" + zone
}

func menuItemHasCoverage(ctx context.Context, tx *sql.Tx, itemID string) (bool, error) {
	var available bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM offering_effective_menu_coverage WHERE item_id=$1)`, itemID).Scan(&available)
	return available, err
}
