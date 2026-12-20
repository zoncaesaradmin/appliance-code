package commerce

import (
	"context"
	"database/sql"
	"errors"

	"appliance-code/services/offering-svc/internal/foundation"
)

const waterCanSlug = "water-can"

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

type pricingTarget struct {
	account, currency, user string
	defaultPrice            *int64
}

func (s *PostgresStore) resolvePricingTarget(ctx context.Context, tx *sql.Tx, actor string, key MenuPricingKey) (pricingTarget, error) {
	target := pricingTarget{account: foundation.OperatorAccount(ctx)}
	if target.account == "" || !idPattern.MatchString(key.ProviderID) {
		return target, foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, key.ProviderID, false, true); err != nil {
		return target, err
	}
	var err error
	if key.OrderID != "" {
		if key.ItemID != "" || key.ZoneID != "" || !idPattern.MatchString(key.OrderID) {
			return target, foundation.ErrInvalid
		}
		err = tx.QueryRowContext(ctx, `SELECT o.user_id,o.currency FROM offering_orders o JOIN offering_purchase_orders link ON link.order_id=o.id
			WHERE o.id=$1 AND o.operator_account_id=$2 AND o.provider_id=$3 AND link.catalog_slug=$4`, key.OrderID, target.account, key.ProviderID, waterCanSlug).
			Scan(&target.user, &target.currency)
	} else {
		if !idPattern.MatchString(key.ItemID) || !geoZonePattern.MatchString(key.ZoneID) {
			return target, foundation.ErrInvalid
		}
		var price int64
		err = tx.QueryRowContext(ctx, `SELECT o.currency,o.price_minor FROM `+menuTables+`
			WHERE p.operator_account_id=$1 AND p.provider_id=$2 AND p.catalog_slug=$3 AND o.id=$4 AND o.active
			AND EXISTS (SELECT 1 FROM offering_effective_menu_coverage c WHERE c.item_id=o.id AND c.geo_zone_id=$5)
			FOR UPDATE OF o`, target.account, key.ProviderID, waterCanSlug, key.ItemID, key.ZoneID).Scan(&target.currency, &price)
		target.defaultPrice = &price
	}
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
	target, err := s.resolvePricingTarget(ctx, tx, actor, key)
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
	target, err := s.resolvePricingTarget(ctx, tx, actor, key)
	if err != nil {
		return err
	}
	if key.OrderID != "" {
		if amount == nil || *amount == 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM offering_menu_customer_adjustments WHERE operator_account_id=$1 AND provider_id=$2 AND catalog_slug=$3 AND user_id=$4 AND currency=$5`,
				target.account, key.ProviderID, waterCanSlug, target.user, target.currency)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO offering_menu_customer_adjustments(operator_account_id,provider_id,catalog_slug,user_id,currency,amount_minor,updated_by)
				VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(operator_account_id,provider_id,catalog_slug,user_id,currency)
				DO UPDATE SET amount_minor=excluded.amount_minor,updated_by=excluded.updated_by,updated_at=now()`,
				target.account, key.ProviderID, waterCanSlug, target.user, target.currency, *amount, actor)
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
