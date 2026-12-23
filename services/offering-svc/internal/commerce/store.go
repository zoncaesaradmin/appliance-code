package commerce

import (
	"appliance-code/services/offering-svc/internal/foundation"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	idPattern       = regexp.MustCompile(`^[0-9a-f]{32}$`)
	actorIDPattern  = regexp.MustCompile(`^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	geoZonePattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{2,128}$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	keyPattern      = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,128}$`)
	contextPattern  = regexp.MustCompile(`^[A-Za-z0-9._:-]{2,256}$`)
	metadataPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{2,128}$`)
)

type LineInput struct {
	OfferingID string `json:"offering_id"`
	Quantity   int    `json:"quantity"`
}

type CreateInput struct {
	GeoZoneID      string
	ChannelID      string
	ConversationID string
	CorrelationID  string
	IdempotencyKey string
	Lines          []LineInput
}

type Offering struct {
	ID           string         `json:"id"`
	ProviderID   string         `json:"provider_id"`
	CatalogSlug  string         `json:"catalog_slug"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	PriceMinor   int64          `json:"price_minor"`
	Currency     string         `json:"currency"`
	Active       bool           `json:"active"`
	Status       string         `json:"status"`
	Version      int64          `json:"version"`
	Capabilities []string       `json:"capabilities,omitempty"`
	Availability map[string]any `json:"availability,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type OfferingInput struct {
	ProviderID   string         `json:"provider_id"`
	CatalogSlug  string         `json:"catalog_slug"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	PriceMinor   int64          `json:"price_minor"`
	Currency     string         `json:"currency"`
	Capabilities []string       `json:"capabilities"`
	Availability map[string]any `json:"availability"`
}

type Coverage struct {
	OfferingID        string   `json:"offering_id"`
	GeoZoneID         string   `json:"geo_zone_id"`
	Active            bool     `json:"active"`
	Restricted        bool     `json:"restricted"`
	AuthorizedActions []string `json:"authorized_actions"`
}

// ZoneDirectory is a read-only contract with the authoritative zone owner.
// This is retained legacy coverage, not a foundation-wide scope requirement.
type ZoneDirectory interface {
	Validate(context.Context, string, string) error
}

type OrderLine struct {
	LineNumber        int    `json:"line_number"`
	OfferingID        string `json:"offering_id"`
	OfferingName      string `json:"offering_name"`
	UnitPriceMinor    int64  `json:"unit_price_minor"`
	Quantity          int    `json:"quantity"`
	OrderedQuantity   *int   `json:"ordered_quantity,omitempty"`
	LineTotalMinor    int64  `json:"line_total_minor"`
	DeliveredQuantity *int   `json:"delivered_quantity,omitempty"`
	waterBasePrice    *int64
}

func (line *OrderLine) applyDelivery(quantity *int) {
	if quantity != nil {
		// Confirmation validates the charge and freezes the unit price.
		ordered := line.Quantity
		line.OrderedQuantity = &ordered
		line.Quantity = *quantity
		line.LineTotalMinor = line.UnitPriceMinor * int64(line.Quantity)
	}
}

type Order struct {
	OperatorAccountID string      `json:"-"`
	ID                string      `json:"id"`
	UserID            string      `json:"user_id"`
	ProviderID        string      `json:"provider_id"`
	GeoZoneID         string      `json:"geo_zone_id"`
	ChannelID         string      `json:"channel_id"`
	ConversationID    string      `json:"conversation_id,omitempty"`
	CorrelationID     string      `json:"correlation_id"`
	Status            string      `json:"status"`
	Currency          string      `json:"currency"`
	TotalMinor        int64       `json:"total_minor"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
	Lines             []OrderLine `json:"lines"`
}

type commercePolicy interface {
	AuthorizeProvider(context.Context, string, string, bool, bool) error
	ResolveProviderAccess(context.Context, string, string) (foundation.ProviderAccess, error)
	CheckCommerce(context.Context, *sql.Tx, string, string) error
}

type PostgresStore struct {
	db     *sql.DB
	policy commercePolicy
	zones  ZoneDirectory
}

func NewPostgresStore(db *sql.DB, policy commercePolicy, zones ZoneDirectory) (*PostgresStore, error) {
	if db == nil {
		return nil, errors.New("missing offering database")
	}
	if policy == nil {
		return nil, errors.New("missing foundation access policy")
	}
	if zones == nil {
		return nil, errors.New("missing coverage zone directory")
	}
	return &PostgresStore{db: db, policy: policy, zones: zones}, nil
}

func (s *PostgresStore) ListOfferings(ctx context.Context, geoZoneID string, limit int) ([]Offering, error) {
	if !geoZonePattern.MatchString(geoZoneID) || limit < 1 || limit > 100 {
		return nil, fmt.Errorf("%w: invalid offering query", foundation.ErrInvalid)
	}
	if foundation.OperatorAccount(ctx) == "" {
		return nil, foundation.ErrForbidden
	}
	visible := make([]Offering, 0, limit)
	var afterCreated time.Time
	var afterID string
	for {
		candidates, err := s.listOfferingCandidates(ctx, geoZoneID, limit, afterCreated, afterID)
		if err != nil {
			return nil, err
		}
		// Close each page's SQL rows before consulting another owner. This also
		// works with a single-connection pool and keeps candidate memory bounded.
		for _, item := range candidates {
			if err := s.policy.CheckCommerce(ctx, nil, item.ProviderID, item.CatalogSlug); err != nil {
				if errors.Is(err, foundation.ErrForbidden) || errors.Is(err, foundation.ErrCatalogDisabled) || errors.Is(err, foundation.ErrNotFound) {
					continue
				}
				return nil, fmt.Errorf("check offering eligibility: %w", err)
			}
			visible = append(visible, item)
			if len(visible) == limit {
				return visible, nil
			}
		}
		if len(candidates) < limit {
			return visible, nil
		}
		last := candidates[len(candidates)-1]
		afterCreated, afterID = last.CreatedAt, last.ID
	}
}

func (s *PostgresStore) listOfferingCandidates(ctx context.Context, geoZoneID string, limit int, afterCreated time.Time, afterID string) ([]Offering, error) {
	rows, err := s.db.QueryContext(ctx, `
  SELECT o.id,o.provider_id,o.catalog_slug,o.name,o.description,o.price_minor,o.currency,o.active,o.status,o.version,o.capabilities,o.availability,o.created_at,o.updated_at
  FROM offering_offerings o
  JOIN offering_zonity_coverage z ON z.offering_id=o.id AND z.geo_zone_id=$1 AND z.active AND NOT z.restricted
  WHERE o.active AND o.status='published' AND NOT EXISTS (SELECT 1 FROM offering_menu_variants m WHERE m.item_id=o.id)
   AND (o.catalog_slug <> $5 OR NOT EXISTS (
       SELECT 1 FROM offering_menu_zonity_coverage c WHERE c.operator_account_id=$6 AND c.provider_id=o.provider_id
       AND c.catalog_slug=o.catalog_slug AND c.geo_zone_id=$1 AND NOT c.enabled
   ))
   AND ($3='' OR (o.created_at,o.id)>($4,$3))
  ORDER BY o.created_at,o.id LIMIT $2`, geoZoneID, limit, afterID, afterCreated, waterCanSlug, foundation.OperatorAccount(ctx))
	if err != nil {
		return nil, fmt.Errorf("list offerings: %w", err)
	}
	defer rows.Close()
	items := make([]Offering, 0, limit)
	for rows.Next() {
		item, err := scanOffering(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read offerings: %w", err)
	}
	return items, nil
}

func (s *PostgresStore) CreateOrder(ctx context.Context, userID string, input CreateInput) (Order, error) {
	if foundation.OperatorAccount(ctx) == "" {
		return Order{}, foundation.ErrForbidden
	}
	if len(input.Lines) == 0 || len(input.Lines) > 50 {
		return Order{}, fmt.Errorf("%w: invalid order", foundation.ErrInvalid)
	}
	input.GeoZoneID = strings.TrimSpace(input.GeoZoneID)
	// Copy the lines so normalization never mutates the caller's request.
	input.Lines = append([]LineInput(nil), input.Lines...)
	for i := range input.Lines {
		input.Lines[i].OfferingID = strings.TrimSpace(input.Lines[i].OfferingID)
		if !idPattern.MatchString(input.Lines[i].OfferingID) || input.Lines[i].Quantity < 1 || input.Lines[i].Quantity > 1000 {
			return Order{}, fmt.Errorf("%w: invalid order line", foundation.ErrInvalid)
		}
	}
	if !actorIDPattern.MatchString(userID) || !geoZonePattern.MatchString(input.GeoZoneID) || !metadataPattern.MatchString(input.ChannelID) || (input.ConversationID != "" && !contextPattern.MatchString(input.ConversationID)) || !metadataPattern.MatchString(input.CorrelationID) || !keyPattern.MatchString(input.IdempotencyKey) {
		return Order{}, fmt.Errorf("%w: invalid order", foundation.ErrInvalid)
	}
	// The key is scoped separately by user. Transport metadata may change on
	// retries; only normalized business intent belongs in the request hash.
	body, err := json.Marshal(struct {
		GeoZoneID string      `json:"geo_zone_id"`
		Lines     []LineInput `json:"lines"`
	}{GeoZoneID: input.GeoZoneID, Lines: input.Lines})
	if err != nil {
		return Order{}, fmt.Errorf("%w: invalid order", foundation.ErrInvalid)
	}
	hash := sha256.Sum256(append([]byte("offering-order-create-v1\x00"), body...))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Order{}, fmt.Errorf("begin order: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `INSERT INTO offering_idempotency_keys(user_id,request_key,request_hash) VALUES($1,$2,$3) ON CONFLICT(user_id,request_key) DO NOTHING`, userID, input.IdempotencyKey, hash[:])
	if err != nil {
		return Order{}, fmt.Errorf("reserve order: %w", err)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return Order{}, fmt.Errorf("check order reservation: %w", err)
	}
	if inserted == 0 {
		var previous []byte
		var orderID sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT request_hash,order_id FROM offering_idempotency_keys WHERE user_id=$1 AND request_key=$2`, userID, input.IdempotencyKey).Scan(&previous, &orderID); err != nil {
			return Order{}, fmt.Errorf("read order reservation: %w", err)
		}
		if !bytes.Equal(hash[:], previous) {
			return Order{}, foundation.ErrConflict
		}
		if !orderID.Valid {
			return Order{}, foundation.ErrUnavailable
		}
		order, err := s.getOrderTx(ctx, tx, userID, orderID.String)
		if err != nil {
			return Order{}, err
		}
		return order, nil
	}

	orderID, err := newID()
	if err != nil {
		return Order{}, err
	}
	order := Order{OperatorAccountID: foundation.OperatorAccount(ctx), ID: orderID, UserID: userID, GeoZoneID: input.GeoZoneID, ChannelID: input.ChannelID, ConversationID: input.ConversationID, CorrelationID: input.CorrelationID, Status: "submitted"}
	var providerID, currency string
	slugs := map[string]struct{}{}
	for i, line := range input.Lines {
		var item Offering
		err := tx.QueryRowContext(ctx, `
			SELECT o.id,o.provider_id,o.catalog_slug,o.name,o.price_minor,o.currency
			FROM offering_offerings o
			JOIN offering_zonity_coverage z ON z.offering_id=o.id AND z.geo_zone_id=$2 AND z.active AND NOT z.restricted
			WHERE o.id=$1 AND o.active AND o.status='published' AND NOT EXISTS (SELECT 1 FROM offering_menu_variants m WHERE m.item_id=o.id) FOR SHARE OF o,z`, line.OfferingID, input.GeoZoneID).Scan(&item.ID, &item.ProviderID, &item.CatalogSlug, &item.Name, &item.PriceMinor, &item.Currency)
		if errors.Is(err, sql.ErrNoRows) {
			return Order{}, foundation.ErrNotFound
		}
		if err != nil {
			return Order{}, fmt.Errorf("read offering: %w", err)
		}
		slugs[item.CatalogSlug] = struct{}{}
		if i == 0 {
			providerID, currency = item.ProviderID, item.Currency
		} else if providerID != item.ProviderID || currency != item.Currency {
			return Order{}, fmt.Errorf("%w: all order lines must belong to one provider and currency", foundation.ErrInvalid)
		}
		lineTotal, ok := safeMultiply(item.PriceMinor, int64(line.Quantity))
		if !ok {
			return Order{}, fmt.Errorf("%w: order total is too large", foundation.ErrInvalid)
		}
		order.TotalMinor, ok = safeAdd(order.TotalMinor, lineTotal)
		if !ok {
			return Order{}, fmt.Errorf("%w: order total is too large", foundation.ErrInvalid)
		}
		order.Lines = append(order.Lines, OrderLine{LineNumber: i + 1, OfferingID: item.ID, OfferingName: item.Name, UnitPriceMinor: item.PriceMinor, Quantity: line.Quantity, LineTotalMinor: lineTotal})
	}
	for _, slug := range slices.Sorted(maps.Keys(slugs)) {
		if err := s.policy.CheckCommerce(ctx, tx, providerID, slug); err != nil {
			if errors.Is(err, foundation.ErrForbidden) || errors.Is(err, foundation.ErrCatalogDisabled) {
				return Order{}, foundation.ErrNotFound
			}
			return Order{}, err
		}
	}
	order.ProviderID, order.Currency = providerID, currency
	// Scheduled Water Can requires the shared cart, where the customer
	// confirms a quote that includes the delivery window.
	if _, water := slugs[waterCanSlug]; water {
		account, zone := order.OperatorAccountID, input.GeoZoneID
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))`, menuCoverageLockKey(account, providerID, waterCanSlug, zone)); err != nil {
			return Order{}, err
		}
		var disabled bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM offering_menu_zonity_coverage
			WHERE operator_account_id=$1 AND provider_id=$2 AND catalog_slug=$3 AND geo_zone_id=$4 AND NOT enabled)`,
			account, providerID, waterCanSlug, zone).Scan(&disabled); err != nil {
			return Order{}, err
		}
		if disabled {
			return Order{}, foundation.ErrNotFound
		}
		if err := lockWaterSchedule(ctx, tx, account, providerID, zone); err != nil {
			return Order{}, err
		}
		schedule, err := readWaterSchedule(ctx, tx, account, providerID, zone)
		if err != nil {
			return Order{}, err
		}
		if schedule.hasWindowsOnOrAfter(waterDay(time.Now(), schedule.location())) {
			return Order{}, foundation.ErrConflict
		}
	}
	if _, water := slugs[waterCanSlug]; water && len(slugs) == 1 {
		if err := priceLegacyWaterOrder(ctx, tx, &order); err != nil {
			return Order{}, err
		}
	}
	if err := insertOrder(ctx, tx, &order); err != nil {
		return Order{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE offering_idempotency_keys SET order_id=$3 WHERE user_id=$1 AND request_key=$2`, userID, input.IdempotencyKey, order.ID); err != nil {
		return Order{}, fmt.Errorf("complete order reservation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Order{}, fmt.Errorf("commit order: %w", err)
	}
	order.CreatedAt, order.UpdatedAt = order.CreatedAt.UTC(), order.UpdatedAt.UTC()
	return order, nil
}

func insertOrder(ctx context.Context, tx *sql.Tx, order *Order) error {
	if err := tx.QueryRowContext(ctx, `INSERT INTO offering_orders(id,user_id,operator_account_id,provider_id,geo_zone_id,channel_id,conversation_id,correlation_id,status,currency,total_minor) VALUES($1,$2,$11,$3,$4,$5,NULLIF($6,''),$7,$8,$9,$10) RETURNING created_at,updated_at`, order.ID, order.UserID, order.ProviderID, order.GeoZoneID, order.ChannelID, order.ConversationID, order.CorrelationID, order.Status, order.Currency, order.TotalMinor, order.OperatorAccountID).Scan(&order.CreatedAt, &order.UpdatedAt); err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	for _, line := range order.Lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO offering_order_lines(order_id,line_number,offering_id,offering_name,unit_price_minor,quantity,line_total_minor,water_base_price_minor) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, order.ID, line.LineNumber, line.OfferingID, line.OfferingName, line.UnitPriceMinor, line.Quantity, line.LineTotalMinor, line.waterBasePrice); err != nil {
			return fmt.Errorf("insert order line: %w", err)
		}
	}
	return nil
}

func (s *PostgresStore) GetOrder(ctx context.Context, userID, orderID string) (Order, error) {
	if foundation.OperatorAccount(ctx) == "" {
		return Order{}, foundation.ErrForbidden
	}
	if !actorIDPattern.MatchString(userID) || !idPattern.MatchString(orderID) {
		return Order{}, fmt.Errorf("%w: invalid order lookup", foundation.ErrInvalid)
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback()
	return s.getOrderTx(ctx, tx, userID, orderID)
}

type queryRow interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *PostgresStore) getOrderTx(ctx context.Context, row queryRow, userID, orderID string) (Order, error) {
	var order Order
	if err := row.QueryRowContext(ctx, `SELECT o.id,o.user_id,o.operator_account_id,o.provider_id,o.geo_zone_id,o.channel_id,COALESCE(o.conversation_id,''),o.correlation_id,o.status,o.currency,COALESCE(d.amount_minor,o.total_minor),o.created_at,o.updated_at
		FROM offering_orders o LEFT JOIN offering_water_deliveries d ON d.order_id=o.id
		WHERE o.id=$1 AND o.user_id=$2 AND o.operator_account_id=$3`, orderID, userID, foundation.OperatorAccount(ctx)).Scan(&order.ID, &order.UserID, &order.OperatorAccountID, &order.ProviderID, &order.GeoZoneID, &order.ChannelID, &order.ConversationID, &order.CorrelationID, &order.Status, &order.Currency, &order.TotalMinor, &order.CreatedAt, &order.UpdatedAt); errors.Is(err, sql.ErrNoRows) {
		return Order{}, foundation.ErrNotFound
	} else if err != nil {
		return Order{}, fmt.Errorf("read order: %w", err)
	}
	rows, err := row.QueryContext(ctx, `SELECT l.line_number,l.offering_id,l.offering_name,l.unit_price_minor,l.quantity,l.line_total_minor,d.delivered_quantity
		FROM offering_order_lines l LEFT JOIN offering_water_delivery_lines d USING(order_id,line_number)
		WHERE l.order_id=$1 ORDER BY l.line_number`, order.ID)
	if err != nil {
		return Order{}, fmt.Errorf("read order lines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var line OrderLine
		var deliveredQuantity *int
		if err := rows.Scan(&line.LineNumber, &line.OfferingID, &line.OfferingName, &line.UnitPriceMinor, &line.Quantity, &line.LineTotalMinor, &deliveredQuantity); err != nil {
			return Order{}, fmt.Errorf("scan order line: %w", err)
		}
		line.applyDelivery(deliveredQuantity)
		order.Lines = append(order.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return Order{}, fmt.Errorf("read order lines: %w", err)
	}
	order.CreatedAt, order.UpdatedAt = order.CreatedAt.UTC(), order.UpdatedAt.UTC()
	return order, nil
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", errors.New("cannot generate order identifier")
	}
	return hex.EncodeToString(b[:]), nil
}
func safeMultiply(a, b int64) (int64, bool) {
	if a < 0 || b < 0 || (a != 0 && b > int64(^uint64(0)>>1)/a) {
		return 0, false
	}
	return a * b, true
}
func safeAdd(a, b int64) (int64, bool) {
	if b > 0 && a > int64(^uint64(0)>>1)-b {
		return 0, false
	}
	return a + b, true
}
