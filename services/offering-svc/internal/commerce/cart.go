package commerce

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"appliance-code/services/offering-svc/internal/foundation"
	cartlib "github.com/bkielbasa/go-ecommerce/backend/cart/domain"
)

const maxCartLines = 50

type CartLine struct {
	MenuItem
	Quantity  int  `json:"quantity"`
	Available bool `json:"available"`
}

type CartView struct {
	Version int64       `json:"version"`
	Lines   []CartLine  `json:"lines"`
	Groups  []CartGroup `json:"groups"`
}

type CartGroup struct {
	ProviderID    string             `json:"provider_id"`
	ProviderName  string             `json:"provider_name,omitempty"`
	Currency      string             `json:"currency"`
	Total         int64              `json:"total_minor"`
	Quote         string             `json:"quote"`
	Available     bool               `json:"available"`
	WaterDelivery *WaterAvailability `json:"water_delivery,omitempty"`
}

type CartChange struct {
	Zone     string `json:"geo_zone_id"`
	Item     string `json:"item_id"`
	Quantity int    `json:"quantity"`
	Version  int64  `json:"version"`
}

type PurchaseInput struct {
	Zone     string `json:"geo_zone_id"`
	Provider string `json:"provider_id"`
	Currency string `json:"currency"`
	Quote    string `json:"quote"`
	Details  string `json:"fulfillment_details"`
}

type PurchaseReceipt struct {
	ID string `json:"id"`
}

func cartScope(ctx context.Context, user, zone string) ([]any, error) {
	account := foundation.OperatorAccount(ctx)
	if account == "" {
		return nil, foundation.ErrForbidden
	}
	if !actorIDPattern.MatchString(user) || !geoZonePattern.MatchString(zone) {
		return nil, foundation.ErrInvalid
	}
	return []any{account, user, zone}, nil
}

func lockCart(ctx context.Context, tx *sql.Tx, scope []any) (int64, error) {
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_menu_carts(account_id,user_id,zone_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, scope...); err != nil {
		return 0, err
	}
	var version int64
	err := tx.QueryRowContext(ctx, `SELECT version FROM offering_menu_carts WHERE account_id=$1 AND user_id=$2 AND zone_id=$3 FOR UPDATE`, scope...).Scan(&version)
	return version, err
}

func (s *PostgresStore) Cart(ctx context.Context, user, zone string) (CartView, error) {
	scope, err := cartScope(ctx, user, zone)
	if err != nil {
		return CartView{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return CartView{}, err
	}
	defer tx.Rollback()
	var version int64
	err = tx.QueryRowContext(ctx, `SELECT version FROM offering_menu_carts WHERE account_id=$1 AND user_id=$2 AND zone_id=$3`, scope...).Scan(&version)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return CartView{}, err
	}
	lines, err := readCartLines(ctx, tx, scope)
	if err != nil {
		return CartView{}, err
	}
	if err := priceCartLines(ctx, tx, user, zone, lines); err != nil {
		return CartView{}, err
	}
	if err = tx.Commit(); err != nil {
		return CartView{}, err
	}
	for i, m := range lines {
		if !m.Available {
			continue
		}
		if err = s.policy.CheckCommerce(ctx, nil, m.ProviderID, m.Slug); err != nil {
			if !errors.Is(err, foundation.ErrForbidden) && !errors.Is(err, foundation.ErrNotFound) && !errors.Is(err, foundation.ErrCatalogDisabled) {
				return CartView{}, err
			}
			lines[i].Available = false
		}
	}
	out, err := cartView(version, lines)
	if err != nil {
		return out, err
	}
	waterProviders := make(map[string]bool)
	for _, line := range lines {
		if line.Slug == waterCanSlug {
			waterProviders[line.ProviderID] = true
		}
	}
	if len(waterProviders) > 0 {
		deliveries, err := s.waterAvailability(ctx, foundation.OperatorAccount(ctx), zone, slices.Sorted(maps.Keys(waterProviders)))
		if err != nil {
			return out, err
		}
		for i := range out.Groups {
			group := &out.Groups[i]
			for _, line := range lines {
				if line.ProviderID == group.ProviderID && line.Currency == group.Currency && line.Slug == waterCanSlug {
					group.applyWaterDelivery(deliveries[group.ProviderID])
					break
				}
			}
		}
	}
	if lookup, ok := s.policy.(interface {
		ProviderDisplayName(context.Context, string) (string, error)
	}); ok {
		for i, g := range out.Groups {
			if name, e := lookup.ProviderDisplayName(ctx, g.ProviderID); e == nil {
				out.Groups[i].ProviderName = name
			}
		}
	}
	return out, nil
}

// Include the reviewed occurrence in the quote. Preserve the existing quote
// for providers using unscheduled ordering.
func (group *CartGroup) applyWaterDelivery(delivery *WaterAvailability) {
	if delivery == nil {
		return
	}
	group.WaterDelivery = delivery
	if len(delivery.Windows) == 0 {
		group.Available = false
		return
	}
	window := delivery.Windows[0]
	quote := group.Quote + ":" + window.Start.Format(time.RFC3339) + ":" + window.End.Format(time.RFC3339)
	hash := sha256.Sum256([]byte(quote))
	group.Quote = hex.EncodeToString(hash[:])
}

func readCartLines(ctx context.Context, tx *sql.Tx, scope []any) ([]CartLine, error) {
	q := `SELECT ` + menuColumns + `,c.quantity,(o.active AND o.status='published' AND EXISTS(SELECT 1 FROM offering_effective_menu_coverage z WHERE z.item_id=o.id AND z.geo_zone_id=$3)) FROM ` + menuTables + ` JOIN offering_menu_cart_lines c ON c.item_id=o.id WHERE c.account_id=$1 AND p.operator_account_id=$1 AND c.user_id=$2 AND c.zone_id=$3 ORDER BY o.id`
	rows, err := tx.QueryContext(ctx, q, scope...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := []CartLine{}
	for rows.Next() {
		var l CartLine
		if err = rows.Scan(&l.ID, &l.ProductID, &l.Name, &l.Description, &l.Variant, &l.ProviderID, &l.Slug, &l.Price, &l.Currency, &l.Published, &l.Version, &l.Quantity, &l.Available); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

func priceCartLines(ctx context.Context, tx *sql.Tx, user, zone string, lines []CartLine) error {
	items := make([]*MenuItem, len(lines))
	for i := range lines {
		items[i] = &lines[i].MenuItem
	}
	return resolveMenuPrices(ctx, tx, user, zone, items)
}

func cartView(version int64, lines []CartLine) (CartView, error) {
	view := CartView{Version: version, Lines: lines, Groups: []CartGroup{}}
	groups := map[[2]string][]CartLine{}
	var keys [][2]string
	for _, l := range lines {
		k := [2]string{l.ProviderID, l.Currency}
		if groups[k] == nil {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], l)
	}
	for _, k := range keys {
		group := CartGroup{ProviderID: k[0], Currency: k[1], Available: true}
		for _, l := range groups[k] {
			group.Available = group.Available && l.Available
			line, ok := safeMultiply(l.Price, int64(l.Quantity))
			if !ok {
				return view, foundation.ErrInvalid
			}
			group.Total, ok = safeAdd(group.Total, line)
			if !ok {
				return view, foundation.ErrInvalid
			}
		}
		encoded, err := json.Marshal(struct {
			Version int64
			Items   []CartLine
		}{version, groups[k]})
		if err != nil {
			return view, err
		}
		hash := sha256.Sum256(encoded)
		group.Quote = hex.EncodeToString(hash[:])
		view.Groups = append(view.Groups, group)
	}
	return view, nil
}

func (s *PostgresStore) ChangeCart(ctx context.Context, user string, in CartChange) error {
	scope, err := cartScope(ctx, user, in.Zone)
	if err != nil {
		return err
	}
	if !idPattern.MatchString(in.Item) || in.Quantity < 0 || in.Quantity > 1000 || in.Version < 0 {
		return foundation.ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	version, err := lockCart(ctx, tx, scope)
	if err != nil {
		return err
	}
	if version != in.Version {
		return foundation.ErrConflict
	}
	var chosen MenuItem
	if in.Quantity > 0 {
		chosen, err = lockOrderableItem(ctx, tx, in.Zone, in.Item)
		if err != nil {
			return err
		}
		if err = s.policy.CheckCommerce(ctx, tx, chosen.ProviderID, chosen.Slug); err != nil {
			return err
		}
	}
	lines, err := readCartLines(ctx, tx, scope)
	if err != nil {
		return err
	}
	cart := cartlib.NewCart(cartlib.NewUser(user))
	for _, line := range lines {
		if line.ID == in.Item && in.Quantity == 0 {
			chosen = line.MenuItem
		}
		if line.ProviderID != chosen.ProviderID || line.Currency != chosen.Currency {
			continue
		}
		if err := cart.Add(cartProduct(line.MenuItem), line.Quantity); err != nil {
			return err
		}
	}
	before := cart.Quantity(in.Item)
	if before == in.Quantity {
		return tx.Commit()
	}
	if before == 0 && len(lines) >= maxCartLines {
		return foundation.ErrInvalid
	}
	if err = cart.Add(cartProduct(chosen), in.Quantity-before); err != nil {
		return err
	}
	qty := cart.Quantity(in.Item)
	if qty == 0 {
		_, err = tx.ExecContext(ctx, `DELETE FROM offering_menu_cart_lines WHERE account_id=$1 AND user_id=$2 AND zone_id=$3 AND item_id=$4`, append(scope, in.Item)...)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO offering_menu_cart_lines(account_id,user_id,zone_id,item_id,quantity) VALUES($1,$2,$3,$4,$5) ON CONFLICT (account_id,user_id,zone_id,item_id) DO UPDATE SET quantity=excluded.quantity`, append(scope, in.Item, qty)...)
	}
	if err != nil {
		return err
	}
	if err = bumpCart(ctx, tx, scope); err != nil {
		return err
	}
	return tx.Commit()
}

func cartProduct(item MenuItem) cartlib.Product {
	return cartlib.NewProduct(item.ID, item.Name, item.Price, cartlib.Currency(item.Currency))
}

func bumpCart(ctx context.Context, tx *sql.Tx, scope []any) error {
	_, err := tx.ExecContext(ctx, `UPDATE offering_menu_carts SET version=version+1 WHERE account_id=$1 AND user_id=$2 AND zone_id=$3`, scope...)
	return err
}

func lockOrderableItem(ctx context.Context, tx *sql.Tx, zone, id string) (MenuItem, error) {
	var item MenuItem
	account := foundation.OperatorAccount(ctx)
	err := scanMenuItem(tx.QueryRowContext(ctx, `SELECT `+menuColumns+` FROM `+menuTables+` WHERE p.operator_account_id=$1 AND o.active AND o.status='published' AND o.id=$2 FOR SHARE OF p,o,v`, account, id), &item)
	if errors.Is(err, sql.ErrNoRows) {
		return item, foundation.ErrNotFound
	}
	if err != nil {
		return item, err
	}
	// Serialize admission with a coverage toggle even when the toggle creates
	// the first stored setting for this offering and zonity.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))`, menuCoverageLockKey(account, item.ProviderID, item.Slug, zone)); err != nil {
		return item, err
	}
	var covered bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM offering_effective_menu_coverage WHERE item_id=$1 AND geo_zone_id=$2)`, id, zone).Scan(&covered); err != nil {
		return item, err
	}
	if !covered {
		return item, foundation.ErrNotFound
	}
	return item, nil
}

// CheckoutReplay returns an account-owned completed request without consulting
// current membership. A new purchase must still pass membership admission.
func (s *PostgresStore) CheckoutReplay(ctx context.Context, user, key string, in PurchaseInput) (PurchaseReceipt, error) {
	if _, err := cartScope(ctx, user, in.Zone); err != nil {
		return PurchaseReceipt{}, err
	}
	if !validPurchaseInput(key, in) {
		return PurchaseReceipt{}, foundation.ErrInvalid
	}
	return checkoutReplay(ctx, s.db, user, key, in)
}

func validPurchaseInput(key string, in PurchaseInput) bool {
	details := strings.TrimSpace(in.Details)
	return utf8.RuneCountInString(details) <= 300 && keyPattern.MatchString(key) && idPattern.MatchString(in.Provider) && currencyPattern.MatchString(in.Currency) && len(in.Quote) == 64
}

func checkoutReplay(ctx context.Context, db queryRow, user, key string, in PurchaseInput) (PurchaseReceipt, error) {
	var receipt PurchaseReceipt
	var provider, zone, quote, currency, details string
	err := db.QueryRowContext(ctx, `SELECT id,provider_id,zone_id,quote,currency,fulfillment_details FROM offering_purchases WHERE account_id=$1 AND user_id=$2 AND request_key=$3`, foundation.OperatorAccount(ctx), user, key).Scan(&receipt.ID, &provider, &zone, &quote, &currency, &details)
	if errors.Is(err, sql.ErrNoRows) {
		return PurchaseReceipt{}, foundation.ErrNotFound
	}
	if err != nil {
		return PurchaseReceipt{}, err
	}
	if provider != in.Provider || zone != in.Zone || quote != in.Quote || currency != in.Currency || details != strings.TrimSpace(in.Details) {
		return PurchaseReceipt{}, foundation.ErrConflict
	}
	return receipt, nil
}

func (s *PostgresStore) Checkout(ctx context.Context, user, key, channel, correlation string, in PurchaseInput) (PurchaseReceipt, error) {
	scope, err := cartScope(ctx, user, in.Zone)
	if err != nil {
		return PurchaseReceipt{}, err
	}
	if !validPurchaseInput(key, in) || !metadataPattern.MatchString(channel) || !metadataPattern.MatchString(correlation) {
		return PurchaseReceipt{}, foundation.ErrInvalid
	}
	in.Details = strings.TrimSpace(in.Details)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PurchaseReceipt{}, err
	}
	defer tx.Rollback()
	version, err := lockCart(ctx, tx, scope)
	if err != nil {
		return PurchaseReceipt{}, err
	}
	receipt, err := checkoutReplay(ctx, tx, user, key, in)
	if !errors.Is(err, foundation.ErrNotFound) {
		return receipt, err
	}
	lines, err := readCartLines(ctx, tx, scope)
	if err != nil {
		return receipt, err
	}
	eligibility := map[string]struct{}{}
	for _, line := range lines {
		if line.ProviderID == in.Provider && line.Currency == in.Currency {
			eligibility[line.Slug] = struct{}{}
		}
	}
	for _, slug := range slices.Sorted(maps.Keys(eligibility)) {
		if err := s.policy.CheckCommerce(ctx, tx, in.Provider, slug); err != nil {
			if errors.Is(err, foundation.ErrForbidden) || errors.Is(err, foundation.ErrNotFound) || errors.Is(err, foundation.ErrCatalogDisabled) {
				return receipt, foundation.ErrConflict
			}
			return receipt, err
		}
	}
	chosen := []CartLine{}
	for _, line := range lines {
		if line.ProviderID != in.Provider || line.Currency != in.Currency {
			continue
		}
		item, err := lockOrderableItem(ctx, tx, in.Zone, line.ID)
		if err != nil {
			if errors.Is(err, foundation.ErrNotFound) || errors.Is(err, foundation.ErrForbidden) || errors.Is(err, foundation.ErrCatalogDisabled) {
				return receipt, foundation.ErrConflict
			}
			return receipt, err
		}
		if item.Currency != in.Currency || item.ProviderID != in.Provider || item.Slug != line.Slug {
			return receipt, foundation.ErrConflict
		}
		chosen = append(chosen, CartLine{MenuItem: item, Quantity: line.Quantity, Available: true})
	}
	if _, water := eligibility[waterCanSlug]; water {
		if err := lockWaterPricing(ctx, tx, foundation.OperatorAccount(ctx), in.Provider, user, in.Currency); err != nil {
			return receipt, err
		}
	}
	if err := priceCartLines(ctx, tx, user, in.Zone, chosen); err != nil {
		return receipt, err
	}
	view, err := cartView(version, chosen)
	if err != nil {
		return receipt, err
	}
	if len(view.Groups) != 1 {
		return receipt, foundation.ErrConflict
	}
	group := &view.Groups[0]
	if _, water := eligibility[waterCanSlug]; water {
		account := foundation.OperatorAccount(ctx)
		if err := lockWaterSchedule(ctx, tx, account, in.Provider, in.Zone); err != nil {
			return receipt, err
		}
		schedule, err := readWaterSchedule(ctx, tx, account, in.Provider, in.Zone)
		if err != nil {
			return receipt, err
		}
		group.applyWaterDelivery(schedule.availability(time.Now()))
	}
	if !group.Available || group.Quote != in.Quote {
		return receipt, foundation.ErrConflict
	}
	receipt.ID, err = newID()
	if err != nil {
		return receipt, err
	}
	lookup, ok := s.policy.(interface {
		ProviderDisplayName(context.Context, string) (string, error)
	})
	if !ok {
		return receipt, foundation.ErrUnavailable
	}
	providerName, err := lookup.ProviderDisplayName(ctx, in.Provider)
	if err != nil {
		return receipt, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO offering_purchases(id,account_id,user_id,provider_id,zone_id,request_key,quote,currency,provider_name,fulfillment_details) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT (account_id,user_id,request_key) DO NOTHING`, receipt.ID, scope[0], user, in.Provider, in.Zone, key, in.Quote, in.Currency, providerName, in.Details)
	if err != nil {
		return receipt, err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return receipt, err
	}
	if inserted != 1 {
		return receipt, foundation.ErrConflict
	}
	orders := map[string]*Order{}
	var slugs []string
	for _, line := range chosen {
		o := orders[line.Slug]
		if o == nil {
			id, err := newID()
			if err != nil {
				return receipt, err
			}
			o = &Order{ID: id, OperatorAccountID: foundation.OperatorAccount(ctx), UserID: user, ProviderID: in.Provider, GeoZoneID: in.Zone, ChannelID: channel, CorrelationID: correlation, Status: "submitted", Currency: in.Currency}
			orders[line.Slug] = o
			slugs = append(slugs, line.Slug)
		}
		name := line.Name
		if line.Variant != "" {
			name += " · " + line.Variant
		}
		// cartView has validated every line and the combined total.
		total := line.Price * int64(line.Quantity)
		o.TotalMinor += total
		orderLine := OrderLine{LineNumber: len(o.Lines) + 1, OfferingID: line.ID, OfferingName: name, UnitPriceMinor: line.Price, Quantity: line.Quantity, LineTotalMinor: total}
		if line.Slug == waterCanSlug {
			base := line.Price - line.CustomerAdjustment
			orderLine.waterBasePrice = &base
		}
		o.Lines = append(o.Lines, orderLine)
	}
	for _, slug := range slugs {
		o := orders[slug]
		if err = insertOrder(ctx, tx, o); err != nil {
			return receipt, err
		}
		if slug == waterCanSlug && group.WaterDelivery != nil {
			window := group.WaterDelivery.Windows[0]
			if _, err = tx.ExecContext(ctx, `INSERT INTO offering_water_order_windows(order_id,window_start,window_end) VALUES($1,$2,$3)`, o.ID, window.Start, window.End); err != nil {
				return receipt, err
			}
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO offering_purchase_orders(order_id,purchase_id,catalog_slug) VALUES($1,$2,$3)`, o.ID, receipt.ID, slug); err != nil {
			return receipt, err
		}
	}
	ids := make([]string, 0, len(chosen))
	for _, line := range chosen {
		ids = append(ids, line.ID)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM offering_menu_cart_lines WHERE account_id=$1 AND user_id=$2 AND zone_id=$3 AND item_id=ANY($4)`, append(scope, ids)...); err != nil {
		return receipt, fmt.Errorf("consume cart: %w", err)
	}
	if err = bumpCart(ctx, tx, scope); err != nil {
		return receipt, err
	}
	return receipt, tx.Commit()
}
