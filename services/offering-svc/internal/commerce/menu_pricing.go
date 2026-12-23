package commerce

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
)

const waterCanSlug = "water-can"

var pricingOrderReference = regexp.MustCompile(`^[0-9a-f]{8,32}$`)

type PricingCustomer struct {
	OrderID   string    `json:"order_id"`
	Reference string    `json:"order_reference"`
	Currency  string    `json:"currency"`
	Details   string    `json:"fulfillment_details"`
	OrderedAt time.Time `json:"ordered_at"`
}

func (s *PostgresStore) PricingCustomers(ctx context.Context, actor, provider, reference string) ([]PricingCustomer, error) {
	account := foundation.OperatorAccount(ctx)
	reference = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(reference)), "order ")
	if account == "" || !idPattern.MatchString(provider) || (reference != "" && !pricingOrderReference.MatchString(reference)) {
		return nil, foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, true); err != nil {
		return nil, err
	}
	// Bound the recent list before grouping by customer and currency. An
	// explicit order reference can also find customers outside that window.
	rows, err := s.db.QueryContext(ctx, `WITH checkout AS (
		SELECT p.id AS receipt,m.order_id,p.user_id,p.currency,p.fulfillment_details AS details,p.created_at
		FROM offering_purchases p JOIN offering_purchase_orders m ON m.purchase_id=p.id AND m.catalog_slug=$4
		WHERE p.account_id=$1 AND p.provider_id=$2 AND ($3='' OR (p.id>=$3 AND p.id<($3||'g')))
		ORDER BY p.created_at DESC,p.id DESC LIMIT 100
	), legacy AS (
		SELECT o.id AS receipt,o.id AS order_id,o.user_id,o.currency,'' AS details,o.created_at
		FROM offering_orders o WHERE o.operator_account_id=$1 AND o.provider_id=$2
		AND $3<>'' AND o.id>=$3 AND o.id<($3||'g')
		AND NOT EXISTS (SELECT 1 FROM offering_purchase_orders m WHERE m.order_id=o.id)
		AND `+waterOrderSlug+`=$4 ORDER BY o.created_at DESC,o.id DESC LIMIT 100
	), latest AS (
		SELECT DISTINCT ON (user_id,currency) * FROM (SELECT * FROM checkout UNION ALL SELECT * FROM legacy) orders
		ORDER BY user_id,currency,created_at DESC,receipt DESC
	)
	SELECT order_id,receipt,currency,details,created_at FROM latest ORDER BY created_at DESC,receipt DESC LIMIT 25`,
		account, provider, reference, waterCanSlug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	customers := []PricingCustomer{}
	for rows.Next() {
		var customer PricingCustomer
		if err := rows.Scan(&customer.OrderID, &customer.Reference, &customer.Currency, &customer.Details, &customer.OrderedAt); err != nil {
			return nil, err
		}
		customers = append(customers, customer)
	}
	return customers, rows.Err()
}

type MenuPricingKey struct {
	ProviderID string `json:"provider_id"`
	ItemID     string `json:"item_id,omitempty"`
	ZoneID     string `json:"geo_zone_id,omitempty"`
	OrderID    string `json:"order_id,omitempty"`
}

type MenuPricing struct {
	Amount   *int64 `json:"amount_minor"`
	Currency string `json:"currency"`
	Default  *int64 `json:"default_price_minor,omitempty"`
}

type ZonityPriceOverride struct {
	ZoneID   string `json:"geo_zone_id"`
	Name     string `json:"name"`
	Amount   int64  `json:"amount_minor"`
	Currency string `json:"currency"`
	Editable bool   `json:"editable"`
}

type ZonityPricePage struct {
	Overrides []ZonityPriceOverride `json:"overrides"`
	Next      string                `json:"next_cursor,omitempty"`
}

func (s *PostgresStore) ListZonityPrices(ctx context.Context, actor, provider, item, cursor string) (ZonityPricePage, error) {
	account := foundation.OperatorAccount(ctx)
	if account == "" || !idPattern.MatchString(provider) || !idPattern.MatchString(item) || (cursor != "" && !geoZonePattern.MatchString(cursor)) {
		return ZonityPricePage{}, foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, true); err != nil {
		return ZonityPricePage{}, err
	}
	const size = 20
	rows, err := s.db.QueryContext(ctx, `SELECT z.geo_zone_id,z.price_minor,o.currency,
		EXISTS (SELECT 1 FROM offering_effective_menu_coverage c WHERE c.item_id=o.id AND c.geo_zone_id=z.geo_zone_id)
		FROM `+menuTables+` LEFT JOIN offering_menu_zonity_prices z ON z.item_id=o.id AND z.currency=o.currency AND z.geo_zone_id>$5
		WHERE p.operator_account_id=$1 AND p.provider_id=$2 AND p.catalog_slug=$3 AND o.id=$4 AND o.active
		ORDER BY z.geo_zone_id LIMIT $6`, account, provider, waterCanSlug, item, cursor, size+1)
	if err != nil {
		return ZonityPricePage{}, err
	}
	defer rows.Close()
	foundItem := false
	page := ZonityPricePage{Overrides: []ZonityPriceOverride{}}
	for rows.Next() {
		foundItem = true
		var zone sql.NullString
		var amount sql.NullInt64
		var price ZonityPriceOverride
		if err := rows.Scan(&zone, &amount, &price.Currency, &price.Editable); err != nil {
			return ZonityPricePage{}, err
		}
		if zone.Valid {
			price.ZoneID, price.Amount = zone.String, amount.Int64
			page.Overrides = append(page.Overrides, price)
		}
	}
	if err := rows.Err(); err != nil {
		return ZonityPricePage{}, err
	}
	if !foundItem {
		return ZonityPricePage{}, foundation.ErrNotFound
	}
	if len(page.Overrides) > size {
		page.Overrides = page.Overrides[:size]
		page.Next = page.Overrides[size-1].ZoneID
	}
	if len(page.Overrides) == 0 {
		return page, nil
	}
	directory, ok := s.zones.(interface {
		Zonity(context.Context, string, string) (ZonityOption, error)
	})
	if !ok {
		return ZonityPricePage{}, foundation.ErrUnavailable
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for i := range page.Overrides {
		price := &page.Overrides[i]
		zone, err := directory.Zonity(lookupCtx, account, price.ZoneID)
		if errors.Is(err, foundation.ErrNotFound) || errors.Is(err, foundation.ErrForbidden) {
			price.Editable = false
			continue
		}
		if err != nil {
			return ZonityPricePage{}, err
		}
		price.Name = zone.Name
	}
	return page, nil
}

func (s *PostgresStore) PricingZonities(ctx context.Context, actor, provider, item string, offset int) (ZonityPage, error) {
	if !idPattern.MatchString(provider) || !idPattern.MatchString(item) || offset < 0 || offset > 100000 {
		return ZonityPage{}, foundation.ErrInvalid
	}
	account, settings, err := s.resolveZonitySearch(ctx, actor, provider)
	if err != nil {
		return ZonityPage{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.geo_zone_id FROM `+menuTables+`
		LEFT JOIN offering_effective_menu_coverage c ON c.item_id=o.id AND NOT EXISTS (
			SELECT 1 FROM offering_menu_zonity_prices z WHERE z.item_id=o.id AND z.geo_zone_id=c.geo_zone_id AND z.currency=o.currency
		)
		WHERE p.operator_account_id=$1 AND p.provider_id=$2 AND p.catalog_slug=$3 AND o.id=$4 AND o.active`,
		account, provider, waterCanSlug, item)
	if err != nil {
		return ZonityPage{}, err
	}
	defer rows.Close()
	found := false
	var ids []string
	for rows.Next() {
		found = true
		var id sql.NullString
		if err := rows.Scan(&id); err != nil {
			return ZonityPage{}, err
		}
		if id.Valid {
			ids = append(ids, id.String)
		}
	}
	if err := rows.Err(); err != nil {
		return ZonityPage{}, err
	}
	if !found {
		return ZonityPage{}, foundation.ErrNotFound
	}
	zones, err := s.pricingZoneDetails(ctx, account, ids, settings)
	if err != nil {
		return ZonityPage{}, err
	}
	slices.SortFunc(zones, func(a, b ZonityOption) int {
		if a.DistanceKM != nil && b.DistanceKM != nil {
			if byDistance := cmp.Compare(*a.DistanceKM, *b.DistanceKM); byDistance != 0 {
				return byDistance
			}
		} else if a.DistanceKM != nil {
			return -1
		} else if b.DistanceKM != nil {
			return 1
		}
		if byName := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); byName != 0 {
			return byName
		}
		return strings.Compare(a.ID, b.ID)
	})
	const pageSize = 12
	start := min(offset, len(zones))
	page := ZonityPage{Zonities: zones[start:min(start+pageSize, len(zones))], Total: len(zones)}
	if settings != nil {
		page.RadiusKM = int(settings.RadiusKM)
	}
	return page, nil
}

func (s *PostgresStore) pricingZoneDetails(ctx context.Context, account string, ids []string, settings *foundation.ZonitySearch) ([]ZonityOption, error) {
	zones := make([]ZonityOption, 0, len(ids))
	if len(ids) == 0 {
		return zones, nil
	}
	if settings != nil {
		for batch := range slices.Chunk(ids, 100) {
			page, err := s.nearbyMenuZonities(ctx, account, *settings, 0, batch)
			if err != nil {
				return nil, err
			}
			// Selected coverage includes any still-served Zonities beyond the radius.
			zones = append(zones, page.Selected...)
		}
		return zones, nil
	}
	directory, ok := s.zones.(interface {
		Zonity(context.Context, string, string) (ZonityOption, error)
	})
	if !ok {
		return nil, foundation.ErrUnavailable
	}
	for _, id := range ids {
		zone, err := directory.Zonity(ctx, account, id)
		if errors.Is(err, foundation.ErrNotFound) || errors.Is(err, foundation.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		zones = append(zones, zone)
	}
	return zones, nil
}

type pricingTarget struct {
	account, currency, user string
	defaultPrice            *int64
}

func (s *PostgresStore) resolvePricingTarget(ctx context.Context, tx *sql.Tx, actor string, key MenuPricingKey, requireCoverage bool) (pricingTarget, error) {
	target := pricingTarget{account: foundation.OperatorAccount(ctx)}
	if target.account == "" || !idPattern.MatchString(key.ProviderID) {
		return target, foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, key.ProviderID, false, true); err != nil {
		return target, err
	}
	if key.OrderID != "" {
		if key.ItemID != "" || key.ZoneID != "" {
			return target, foundation.ErrInvalid
		}
		order, _, err := readWaterOrder(ctx, tx, key.ProviderID, key.OrderID, false)
		target.user, target.currency = order.user, order.currency
		return target, err
	}
	if !idPattern.MatchString(key.ItemID) || !geoZonePattern.MatchString(key.ZoneID) {
		return target, foundation.ErrInvalid
	}
	var price int64
	err := tx.QueryRowContext(ctx, `SELECT o.currency,o.price_minor FROM `+menuTables+`
		WHERE p.operator_account_id=$1 AND p.provider_id=$2 AND p.catalog_slug=$3 AND o.id=$4 AND o.active
		AND (NOT $6::boolean OR EXISTS (SELECT 1 FROM offering_effective_menu_coverage c WHERE c.item_id=o.id AND c.geo_zone_id=$5))
		FOR UPDATE OF o`, target.account, key.ProviderID, waterCanSlug, key.ItemID, key.ZoneID, requireCoverage).Scan(&target.currency, &price)
	target.defaultPrice = &price
	if errors.Is(err, sql.ErrNoRows) {
		return target, foundation.ErrNotFound
	}
	return target, err
}

func (s *PostgresStore) MenuPricing(ctx context.Context, actor string, key MenuPricingKey) (MenuPricing, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MenuPricing{}, err
	}
	defer tx.Rollback()
	target, err := s.resolvePricingTarget(ctx, tx, actor, key, true)
	if err != nil {
		return MenuPricing{}, err
	}
	result := MenuPricing{Currency: target.currency, Default: target.defaultPrice}
	if key.OrderID != "" {
		err = tx.QueryRowContext(ctx, `SELECT amount_minor FROM offering_menu_customer_adjustments
			WHERE operator_account_id=$1 AND provider_id=$2 AND catalog_slug=$3 AND user_id=$4 AND currency=$5`,
			target.account, key.ProviderID, waterCanSlug, target.user, target.currency).Scan(&result.Amount)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT price_minor FROM offering_menu_zonity_prices WHERE item_id=$1 AND geo_zone_id=$2 AND currency=$3`,
			key.ItemID, key.ZoneID, target.currency).Scan(&result.Amount)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return MenuPricing{}, err
	}
	return result, tx.Commit()
}

func (s *PostgresStore) SetMenuPricing(ctx context.Context, actor string, key MenuPricingKey, amount *int64) error {
	if amount != nil && (*amount < -1_000_000_000 || *amount > 1_000_000_000 || key.OrderID == "" && *amount < 0) {
		return foundation.ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	target, err := s.resolvePricingTarget(ctx, tx, actor, key, amount != nil)
	if err != nil {
		return err
	}
	if key.OrderID != "" {
		if err := lockWaterPricing(ctx, tx, target.account, key.ProviderID, target.user, target.currency); err != nil {
			return err
		}
		var adjustment int64
		if amount == nil || *amount == 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM offering_menu_customer_adjustments WHERE operator_account_id=$1 AND provider_id=$2 AND catalog_slug=$3 AND user_id=$4 AND currency=$5`,
				target.account, key.ProviderID, waterCanSlug, target.user, target.currency)
		} else {
			adjustment = *amount
			_, err = tx.ExecContext(ctx, `INSERT INTO offering_menu_customer_adjustments(operator_account_id,provider_id,catalog_slug,user_id,currency,amount_minor,updated_by)
				VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(operator_account_id,provider_id,catalog_slug,user_id,currency)
				DO UPDATE SET amount_minor=excluded.amount_minor,updated_by=excluded.updated_by,updated_at=now()`,
				target.account, key.ProviderID, waterCanSlug, target.user, target.currency, *amount, actor)
		}
		if err == nil {
			err = repriceOpenWaterOrders(ctx, tx, target, key.ProviderID, adjustment)
		}
	} else if amount == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM offering_menu_zonity_prices WHERE item_id=$1 AND geo_zone_id=$2`, key.ItemID, key.ZoneID)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO offering_menu_zonity_prices(item_id,geo_zone_id,currency,price_minor,updated_by)
			VALUES($1,$2,$3,$4,$5) ON CONFLICT(item_id,geo_zone_id)
			DO UPDATE SET currency=excluded.currency,price_minor=excluded.price_minor,updated_by=excluded.updated_by,updated_at=now()`,
			key.ItemID, key.ZoneID, target.currency, *amount, actor)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func lockWaterPricing(ctx context.Context, tx *sql.Tx, account, provider, user, currency string) error {
	// Checkout and rate edits serialize for this customer, so a new order cannot miss a rate update.
	key := "water-pricing:" + account + ":" + provider + ":" + user + ":" + currency
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key)
	return err
}

func priceLegacyWaterOrder(ctx context.Context, tx *sql.Tx, order *Order) error {
	if err := lockWaterPricing(ctx, tx, order.OperatorAccountID, order.ProviderID, order.UserID, order.Currency); err != nil {
		return err
	}
	var adjustment int64
	err := tx.QueryRowContext(ctx, `SELECT amount_minor FROM offering_menu_customer_adjustments
		WHERE operator_account_id=$1 AND provider_id=$2 AND catalog_slug=$3 AND user_id=$4 AND currency=$5`,
		order.OperatorAccountID, order.ProviderID, waterCanSlug, order.UserID, order.Currency).Scan(&adjustment)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	order.TotalMinor = 0
	for i := range order.Lines {
		line := &order.Lines[i]
		base := line.UnitPriceMinor
		line.waterBasePrice = &base
		unit, ok := safeAdd(base, adjustment)
		if !ok {
			return foundation.ErrInvalid
		}
		line.UnitPriceMinor = max(0, unit)
		if line.LineTotalMinor, ok = safeMultiply(line.UnitPriceMinor, int64(line.Quantity)); !ok {
			return foundation.ErrInvalid
		}
		if order.TotalMinor, ok = safeAdd(order.TotalMinor, line.LineTotalMinor); !ok {
			return foundation.ErrInvalid
		}
	}
	return nil
}

func repriceOpenWaterOrders(ctx context.Context, tx *sql.Tx, target pricingTarget, provider string, adjustment int64) error {
	// Lock the same order rows fulfillment uses before changing any line prices.
	// Earlier orders lacked a stored base, so capture the current same-currency
	// Zonity or supplier base the first time they are repriced.
	_, err := tx.ExecContext(ctx, `WITH open_orders AS MATERIALIZED (
		SELECT o.id,o.geo_zone_id,o.currency FROM offering_orders o
		WHERE o.operator_account_id=$1 AND o.provider_id=$2 AND o.user_id=$3 AND o.currency=$4
			AND o.status IN ('submitted','acknowledged','accepted') AND `+waterOrderSlug+`=$5
		ORDER BY o.id FOR UPDATE OF o
	), bases AS (
		SELECT l.order_id,l.line_number,l.quantity,
			COALESCE(l.water_base_price_minor,z.price_minor,f.price_minor,l.unit_price_minor) AS base
		FROM open_orders o JOIN offering_order_lines l ON l.order_id=o.id
		LEFT JOIN offering_offerings f ON f.id=l.offering_id AND f.currency=o.currency
		LEFT JOIN offering_menu_zonity_prices z ON z.item_id=l.offering_id AND z.geo_zone_id=o.geo_zone_id AND z.currency=o.currency
	), priced AS (
		SELECT *,GREATEST(0,base+$6) AS unit FROM bases
	), updated AS (
		UPDATE offering_order_lines l SET water_base_price_minor=p.base,unit_price_minor=p.unit,line_total_minor=p.unit*p.quantity
		FROM priced p WHERE l.order_id=p.order_id AND l.line_number=p.line_number
		RETURNING l.order_id,l.line_total_minor
	)
	UPDATE offering_orders o SET total_minor=t.total,updated_at=now()
	FROM (SELECT order_id,sum(line_total_minor) AS total FROM updated GROUP BY order_id) t
	WHERE o.id=t.order_id`, target.account, provider, target.user, target.currency, waterCanSlug, adjustment)
	return err
}

type menuPriceReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// resolveMenuPrices reads only the two sparse exceptions for each Water Can
// variant in the requested page or cart using one database round trip.
func resolveMenuPrices(ctx context.Context, db menuPriceReader, user, zone string, items []*MenuItem) error {
	byID := make(map[string]*MenuItem, len(items))
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if item.Slug == waterCanSlug {
			byID[item.ID] = item
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := db.QueryContext(ctx, `SELECT o.id,z.price_minor,COALESCE(a.amount_minor,0) FROM `+menuTables+`
		LEFT JOIN offering_menu_zonity_prices z ON z.item_id=o.id AND z.geo_zone_id=$2 AND z.currency=o.currency
		LEFT JOIN offering_menu_customer_adjustments a ON a.operator_account_id=p.operator_account_id AND a.provider_id=p.provider_id
			AND a.catalog_slug=p.catalog_slug AND a.user_id=$3 AND a.currency=o.currency
		WHERE p.operator_account_id=$1 AND o.id=ANY($4)`, foundation.OperatorAccount(ctx), zone, user, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var zonity *int64
		var adjustment int64
		if err = rows.Scan(&id, &zonity, &adjustment); err != nil {
			return err
		}
		applyMenuPrice(byID[id], zonity, adjustment)
	}
	return rows.Err()
}

func applyMenuPrice(item *MenuItem, zonity *int64, adjustment int64) {
	base := item.Price
	if zonity != nil {
		base = *zonity
	}
	item.Price = max(0, base+adjustment)
	if item.Price != base {
		item.BasePrice = &base
		item.CustomerAdjustment = item.Price - base
	}
}
