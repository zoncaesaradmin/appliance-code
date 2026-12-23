package commerce

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"appliance-code/services/offering-svc/internal/foundation"
	catalog "github.com/bkielbasa/go-ecommerce/backend/productcatalog/domain"
)

type MenuItem struct {
	ID                 string   `json:"id"`
	ProductID          string   `json:"product_id"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	Variant            string   `json:"variant"`
	ProviderID         string   `json:"provider_id"`
	Slug               string   `json:"offering_slug"`
	Price              int64    `json:"price_minor"`
	BasePrice          *int64   `json:"base_price_minor,omitempty"`
	CustomerAdjustment int64    `json:"customer_adjustment_minor,omitempty"`
	Currency           string   `json:"currency"`
	Published          bool     `json:"published"`
	Version            int64    `json:"version"`
	Zones              []string `json:"zonities,omitempty"`
	HasCoverage        *bool    `json:"has_coverage,omitempty"`
}

type MenuUpdate struct {
	MenuItem
}

type MenuSummary struct {
	ProviderID    string             `json:"provider_id"`
	ProviderName  string             `json:"provider_name"`
	Slug          string             `json:"offering_slug"`
	Name          string             `json:"name"`
	WaterDelivery *WaterAvailability `json:"water_delivery,omitempty"`
}

type MenuPage struct {
	Menus    []MenuSummary `json:"menus"`
	Next     string        `json:"next_cursor,omitempty"`
	Items    []MenuItem    `json:"items"`
	NextItem string        `json:"next_item,omitempty"`
}

type ZonityOption struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	DistanceKM *float64 `json:"distance_km,omitempty"`
}

type ZonityPage struct {
	Zonities []ZonityOption `json:"zonities"`
	Total    int            `json:"total"`
	Selected []ZonityOption `json:"selected,omitempty"`
	RadiusKM int            `json:"radius_km,omitempty"`
}

func (s *PostgresStore) NearbyMenuZonities(ctx context.Context, actor, provider string, offset int, selected []string) (ZonityPage, error) {
	if offset < 0 || offset > 100000 || len(selected) > 100 {
		return ZonityPage{}, foundation.ErrInvalid
	}
	for _, id := range selected {
		if !geoZonePattern.MatchString(id) {
			return ZonityPage{}, foundation.ErrInvalid
		}
	}
	account, settings, err := s.resolveZonitySearch(ctx, actor, provider)
	if err != nil {
		return ZonityPage{}, err
	}
	if settings == nil {
		return ZonityPage{Zonities: []ZonityOption{}}, nil
	}
	return s.nearbyMenuZonities(ctx, account, *settings, offset, selected)
}

func (s *PostgresStore) resolveZonitySearch(ctx context.Context, actor, provider string) (string, *foundation.ZonitySearch, error) {
	profiles, ok := s.policy.(interface {
		ResolveProviderZonitySearch(context.Context, string, string) (string, *foundation.ZonitySearch, error)
	})
	if !ok {
		return "", nil, foundation.ErrUnavailable
	}
	return profiles.ResolveProviderZonitySearch(ctx, actor, provider)
}

func (s *PostgresStore) nearbyMenuZonities(ctx context.Context, account string, settings foundation.ZonitySearch, offset int, selected []string) (ZonityPage, error) {
	geo, ok := s.zones.(interface {
		Nearby(context.Context, string, foundation.ZonitySearch, int, []string) (ZonityPage, error)
	})
	if !ok {
		return ZonityPage{}, foundation.ErrUnavailable
	}
	page, err := geo.Nearby(ctx, account, settings, offset, selected)
	page.RadiusKM = int(settings.RadiusKM)
	return page, err
}

func (s *PostgresStore) MenuZonities(ctx context.Context, actor, provider, query string, offset int) (ZonityPage, error) {
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, true); err != nil {
		return ZonityPage{}, err
	}
	if len(query) > 120 || offset < 0 || offset > 100000 {
		return ZonityPage{}, foundation.ErrInvalid
	}
	search, ok := s.zones.(interface {
		Search(context.Context, string, string, int) (ZonityPage, error)
	})
	if !ok {
		return ZonityPage{}, foundation.ErrUnavailable
	}
	return search.Search(ctx, foundation.OperatorAccount(ctx), query, offset)
}

const menuColumns = `o.id,p.id,p.name,p.description,v.label,p.provider_id,p.catalog_slug,o.price_minor,o.currency,(o.status='published'),o.version`
const menuTables = ` offering_menu_products p JOIN offering_menu_variants v ON v.product_id=p.id JOIN offering_offerings o ON o.id=v.item_id `

func scanMenuItem(row interface{ Scan(...any) error }, item *MenuItem) error {
	return row.Scan(&item.ID, &item.ProductID, &item.Name, &item.Description, &item.Variant, &item.ProviderID, &item.Slug, &item.Price, &item.Currency, &item.Published, &item.Version)
}

func (s *PostgresStore) menuOfferingName(ctx context.Context, slug string) (string, error) {
	if !foundation.ValidCatalogSlug(slug) {
		return "", foundation.ErrInvalid
	}
	catalog, ok := s.policy.(interface {
		MenuOfferingName(context.Context, string) (string, error)
	})
	if !ok {
		return "", foundation.ErrUnavailable
	}
	return catalog.MenuOfferingName(ctx, slug)
}

func (s *PostgresStore) ProviderMenu(ctx context.Context, actor, provider, slug, after string) ([]MenuItem, string, error) {
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, true); err != nil {
		return nil, "", err
	}
	if _, err := s.menuOfferingName(ctx, slug); err != nil {
		return nil, "", err
	}
	return s.menuItems(ctx, provider, slug, "", after)
}

func (s *PostgresStore) menuItems(ctx context.Context, provider, slug, zone, after string) ([]MenuItem, string, error) {
	if foundation.OperatorAccount(ctx) == "" || !idPattern.MatchString(provider) || slug == "" || (after != "" && !idPattern.MatchString(after)) {
		return nil, "", foundation.ErrInvalid
	}
	const pageSize = 40
	rows, err := s.db.QueryContext(ctx, `SELECT `+menuColumns+`,(SELECT COALESCE(json_agg(z.geo_zone_id ORDER BY z.geo_zone_id),'[]'::json) FROM offering_zonity_coverage z WHERE z.offering_id=o.id AND z.active AND $4=''),
		CASE WHEN $4='' THEN EXISTS(SELECT 1 FROM offering_effective_menu_coverage c WHERE c.item_id=o.id) END FROM `+menuTables+`
		WHERE p.operator_account_id=$1 AND p.provider_id=$2 AND p.catalog_slug=$3 AND o.id>$5 AND o.active
		AND ($4='' OR (o.active AND o.status='published' AND EXISTS(SELECT 1 FROM offering_effective_menu_coverage c WHERE c.item_id=o.id AND c.geo_zone_id=$4)))
		ORDER BY o.id LIMIT $6`, foundation.OperatorAccount(ctx), provider, slug, zone, after, pageSize+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	items := []MenuItem{}
	for rows.Next() {
		var m MenuItem
		var zones []byte
		if err := rows.Scan(&m.ID, &m.ProductID, &m.Name, &m.Description, &m.Variant, &m.ProviderID, &m.Slug, &m.Price, &m.Currency, &m.Published, &m.Version, &zones, &m.HasCoverage); err != nil {
			return nil, "", err
		}
		if err := json.Unmarshal(zones, &m.Zones); err != nil {
			return nil, "", err
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(items) > pageSize {
		return items[:pageSize], items[pageSize-1].ID, nil
	}
	return items, "", nil
}

func (s *PostgresStore) SaveMenuItem(ctx context.Context, actor string, input MenuUpdate) (MenuItem, error) {
	m := input.MenuItem
	m.Name, m.Description, m.Variant = strings.TrimSpace(m.Name), strings.TrimSpace(m.Description), strings.TrimSpace(m.Variant)
	if err := validateOfferingInput(OfferingInput{ProviderID: m.ProviderID, CatalogSlug: m.Slug, Name: m.Name, Description: m.Description, PriceMinor: m.Price, Currency: m.Currency}); err != nil {
		return m, err
	}
	if foundation.OperatorAccount(ctx) == "" || m.Price > 1_000_000_000 || utf8.RuneCountInString(m.Variant) > 80 || len(m.Zones) > 100 || (m.ProductID != "" && !idPattern.MatchString(m.ProductID)) || (m.ID != "" && !idPattern.MatchString(m.ID)) || (m.ID == "" && m.Version != 0) {
		return m, foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, m.ProviderID, false, true); err != nil {
		return m, err
	}
	if _, err := s.menuOfferingName(ctx, m.Slug); err != nil {
		return m, err
	}
	m.Zones = slices.Clone(m.Zones)
	slices.Sort(m.Zones)
	m.Zones = slices.Compact(m.Zones)
	for _, zone := range m.Zones {
		if !geoZonePattern.MatchString(zone) {
			return m, foundation.ErrInvalid
		}
	}
	m.Currency = strings.ToUpper(strings.TrimSpace(m.Currency))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return m, err
	}
	defer tx.Rollback()
	var old MenuItem
	isNew := m.ID == ""
	if m.Published || isNew {
		if err := s.policy.CheckCommerce(ctx, tx, m.ProviderID, m.Slug); err != nil {
			return m, err
		}
	}
	var name, description string
	if m.ProductID != "" {
		name, description, err = lockMenuProduct(ctx, tx, m.ProviderID, m.Slug, m.ProductID)
		if err != nil {
			return m, err
		}
	}
	if isNew {
		m.ID, err = newID()
		if err != nil {
			return m, err
		}
		if m.ProductID == "" {
			m.ProductID = m.ID
		}
	} else {
		err = scanMenuItem(tx.QueryRowContext(ctx, `SELECT `+menuColumns+` FROM `+menuTables+` WHERE o.id=$1 AND p.operator_account_id=$2 AND p.provider_id=$3 AND p.catalog_slug=$4 FOR UPDATE OF o`, m.ID, foundation.OperatorAccount(ctx), m.ProviderID, m.Slug), &old)
		if errors.Is(err, sql.ErrNoRows) {
			return m, foundation.ErrNotFound
		}
		if err != nil {
			return m, err
		}
		if m.Version != old.Version || m.ProductID != old.ProductID {
			return m, foundation.ErrConflict
		}
	}
	// Existing coverage does not need a Geo lookup for a price edit or pause.
	// Validate newly added zones and the complete selection when publishing again.
	if !isNew {
		var raw []byte
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(json_agg(geo_zone_id), '[]'::json) FROM offering_zonity_coverage WHERE offering_id=$1 AND active`, m.ID).Scan(&raw); err != nil {
			return m, err
		}
		if err := json.Unmarshal(raw, &old.Zones); err != nil {
			return m, err
		}
	}
	for _, zone := range m.Zones {
		if (m.Published && !old.Published) || !slices.Contains(old.Zones, zone) {
			if err := s.zones.Validate(ctx, foundation.OperatorAccount(ctx), zone); err != nil {
				return m, err
			}
		}
	}

	switch {
	case isNew && m.ProductID == m.ID:
		if _, err = tx.ExecContext(ctx, `INSERT INTO offering_menu_products(id,operator_account_id,provider_id,catalog_slug,name,description) VALUES($1,$2,$3,$4,$5,$6)`, m.ProductID, foundation.OperatorAccount(ctx), m.ProviderID, m.Slug, m.Name, m.Description); err != nil {
			return m, err
		}
	case m.ID == m.ProductID:
		if _, err = tx.ExecContext(ctx, `UPDATE offering_menu_products SET name=$2,description=$3 WHERE id=$1`, m.ProductID, m.Name, m.Description); err != nil {
			return m, err
		}
	default:
		m.Name, m.Description = name, description
	}
	if err := persistMenuVariant(ctx, tx, actor, &m, old); err != nil {
		return m, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE offering_zonity_coverage SET active=false WHERE offering_id=$1 AND NOT (geo_zone_id=ANY($2))`, m.ID, append([]string{}, m.Zones...)); err != nil {
		return m, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO offering_zonity_coverage(offering_id,geo_zone_id) SELECT $1,unnest($2::text[]) ON CONFLICT (offering_id,geo_zone_id) DO UPDATE SET active=true`, m.ID, append([]string{}, m.Zones...)); err != nil {
		return m, err
	}
	hasCoverage, err := menuItemHasCoverage(ctx, tx, m.ID)
	if err != nil {
		return m, err
	}
	if m.Published && !old.Published && !hasCoverage {
		return m, foundation.ErrInvalid
	}
	m.HasCoverage = &hasCoverage
	return m, tx.Commit()
}

func lockMenuProduct(ctx context.Context, tx *sql.Tx, provider, slug, id string) (string, string, error) {
	var name, description string
	err := tx.QueryRowContext(ctx, `SELECT name,description FROM offering_menu_products
		WHERE id=$1 AND operator_account_id=$2 AND provider_id=$3 AND catalog_slug=$4 FOR UPDATE`,
		id, foundation.OperatorAccount(ctx), provider, slug).Scan(&name, &description)
	if errors.Is(err, sql.ErrNoRows) {
		err = foundation.ErrNotFound
	}
	return name, description, err
}

func persistMenuVariant(ctx context.Context, tx *sql.Tx, actor string, m *MenuItem, old MenuItem) error {
	if _, err := catalog.NewProductId(m.ProductID); err != nil {
		return foundation.ErrInvalid
	}
	price, err := catalog.NewPrice(m.Price, catalog.Currency(m.Currency))
	if err != nil {
		return foundation.ErrInvalid
	}
	itemName := m.Name
	if m.Variant != "" {
		itemName += " · " + m.Variant
	}
	if utf8.RuneCountInString(itemName) > 160 {
		return foundation.ErrInvalid
	}
	state := "draft"
	if m.Published {
		state = "published"
	}
	if old.ID == "" {
		if _, err = tx.ExecContext(ctx, `INSERT INTO offering_provider_refs(provider_id) VALUES($1) ON CONFLICT DO NOTHING`, m.ProviderID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO offering_offerings(id,provider_id,catalog_slug,name,description,price_minor,currency,status) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, m.ID, m.ProviderID, m.Slug, itemName, m.Description, price.Amount(), m.Currency, state); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO offering_menu_variants(item_id,product_id,label) VALUES($1,$2,$3)`, m.ID, m.ProductID, m.Variant); err != nil {
			return err
		}
		m.Version = 1
	} else {
		if err = tx.QueryRowContext(ctx, `UPDATE offering_offerings SET name=$2,description=$3,price_minor=$4,currency=$5,status=$6,version=version+1,updated_at=now() WHERE id=$1 RETURNING version`, m.ID, itemName, m.Description, price.Amount(), m.Currency, state).Scan(&m.Version); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE offering_menu_variants SET label=$2 WHERE item_id=$1`, m.ID, m.Variant); err != nil {
			return err
		}
		if old.Price != m.Price || old.Currency != m.Currency {
			if _, err = tx.ExecContext(ctx, `INSERT INTO offering_menu_price_history(item_id,version,actor_id,old_price,new_price,old_currency,new_currency) VALUES($1,$2,$3,$4,$5,$6,$7)`, m.ID, m.Version, actor, old.Price, m.Price, old.Currency, m.Currency); err != nil {
				return err
			}
		}
	}
	return nil
}

// CustomerMenus pages distinct provider menus independently of the number of items.
func (s *PostgresStore) CustomerMenus(ctx context.Context, user, zone, slug, provider, after, itemAfter string) (MenuPage, error) {
	out := MenuPage{Menus: []MenuSummary{}, Items: []MenuItem{}}
	if !geoZonePattern.MatchString(zone) || len(slug) > 100 || len(after) > 160 || (provider != "" && (!idPattern.MatchString(provider) || slug == "")) {
		return out, foundation.ErrInvalid
	}
	const size = 25
	cursor := after
	for {
		rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT p.catalog_slug,p.provider_id,(p.catalog_slug||':'||p.provider_id) AS cursor FROM `+menuTables+` JOIN offering_effective_menu_coverage z ON z.item_id=o.id
		WHERE p.operator_account_id=$1 AND z.geo_zone_id=$2 AND o.active AND o.status='published'
		AND ($3='' OR p.catalog_slug=$3) AND ($4='' OR p.provider_id=$4) AND (p.catalog_slug||':'||p.provider_id)>$5 ORDER BY cursor LIMIT $6`, foundation.OperatorAccount(ctx), zone, slug, provider, cursor, size)
		if err != nil {
			return out, err
		}
		batch := []MenuSummary{}
		for rows.Next() {
			var m MenuSummary
			if err = rows.Scan(&m.Slug, &m.ProviderID, &cursor); err != nil {
				rows.Close()
				return out, err
			}
			batch = append(batch, m)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		for _, m := range batch {
			if err = s.policy.CheckCommerce(ctx, nil, m.ProviderID, m.Slug); err != nil {
				if errors.Is(err, foundation.ErrForbidden) || errors.Is(err, foundation.ErrNotFound) || errors.Is(err, foundation.ErrCatalogDisabled) {
					continue
				}
				return out, err
			}
			if len(out.Menus) == size {
				last := out.Menus[size-1]
				out.Next = last.Slug + ":" + last.ProviderID
				break
			}
			lookup, ok := s.policy.(interface {
				ProviderDisplayName(context.Context, string) (string, error)
			})
			if !ok {
				return out, fmt.Errorf("provider display directory unavailable")
			}
			m.ProviderName, err = lookup.ProviderDisplayName(ctx, m.ProviderID)
			if err != nil {
				return out, err
			}
			m.Name, err = s.menuOfferingName(ctx, m.Slug)
			if errors.Is(err, foundation.ErrNotFound) {
				continue
			}
			if err != nil {
				return out, err
			}
			out.Menus = append(out.Menus, m)
		}
		if out.Next != "" || len(batch) < size {
			break
		}
	}
	var waterProviders []string
	for _, menu := range out.Menus {
		if menu.Slug == waterCanSlug {
			waterProviders = append(waterProviders, menu.ProviderID)
		}
	}
	if len(waterProviders) > 0 {
		deliveries, err := s.waterAvailability(ctx, foundation.OperatorAccount(ctx), zone, waterProviders)
		if err != nil {
			return out, err
		}
		for i := range out.Menus {
			if out.Menus[i].Slug == waterCanSlug {
				out.Menus[i].WaterDelivery = deliveries[out.Menus[i].ProviderID]
			}
		}
	}
	if len(out.Menus) == 1 && out.Next == "" && slug != "" && after == "" {
		var err error
		out.Items, out.NextItem, err = s.menuItems(ctx, out.Menus[0].ProviderID, slug, zone, itemAfter)
		if err != nil {
			return out, err
		}
		items := make([]*MenuItem, len(out.Items))
		for i := range out.Items {
			items[i] = &out.Items[i]
		}
		return out, resolveMenuPrices(ctx, s.db, user, zone, items)
	}
	return out, nil
}
