package offering

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"
)

var (
	ErrConflict        = errors.New("idempotency key conflicts with a previous request")
	ErrNotFound        = errors.New("order not found")
	ErrCatalogDisabled = errors.New("offering catalog entry is disabled")
	ErrUnavailable     = errors.New("offering store unavailable")
	idPattern          = regexp.MustCompile(`^[0-9a-f]{32}$`)
	actorIDPattern     = regexp.MustCompile(`^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	geoZonePattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{2,128}$`)
	catalogSlugPattern = regexp.MustCompile(`^[a-z0-9-]{2,64}$`)
	keyPattern         = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,128}$`)
	contextPattern     = regexp.MustCompile(`^[A-Za-z0-9._:-]{2,256}$`)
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

type CatalogOffering struct {
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Enabled     bool      `json:"enabled"`
	UpdatedAt   time.Time `json:"updated_at"`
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
	OfferingID string `json:"offering_id"`
	GeoZoneID  string `json:"geo_zone_id"`
}

type OrderLine struct {
	LineNumber     int    `json:"line_number"`
	OfferingID     string `json:"offering_id"`
	OfferingName   string `json:"offering_name"`
	UnitPriceMinor int64  `json:"unit_price_minor"`
	Quantity       int    `json:"quantity"`
	LineTotalMinor int64  `json:"line_total_minor"`
}

type Order struct {
	ID             string      `json:"id"`
	UserID         string      `json:"user_id"`
	ProviderID     string      `json:"provider_id"`
	GeoZoneID      string      `json:"geo_zone_id"`
	ChannelID      string      `json:"channel_id"`
	ConversationID string      `json:"conversation_id,omitempty"`
	CorrelationID  string      `json:"correlation_id"`
	Status         string      `json:"status"`
	Currency       string      `json:"currency"`
	TotalMinor     int64       `json:"total_minor"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
	Lines          []OrderLine `json:"lines"`
}

type Store interface {
	ListOfferings(context.Context, string, int) ([]Offering, error)
	ListProviderOfferings(context.Context, string, string, bool) ([]Offering, error)
	CreateOffering(context.Context, string, OfferingInput, bool) (Offering, error)
	GetOffering(context.Context, string, string, bool) (Offering, error)
	UpdateOffering(context.Context, string, string, OfferingInput, bool) (Offering, error)
	SetOfferingStatus(context.Context, string, string, string, bool) (Offering, error)
	ListCoverage(context.Context, string, string, bool) ([]Coverage, error)
	SetCoverage(context.Context, string, string, string, bool) (Coverage, error)
	DeleteCoverage(context.Context, string, string, string, bool) error
	CreateOrder(context.Context, string, CreateInput) (Order, error)
	GetOrder(context.Context, string, string) (Order, error)
	ListCatalog(context.Context, string, bool) ([]CatalogOffering, error)
	SetCatalogEnabledBulk(context.Context, string, []CatalogUpdate, bool) ([]CatalogOffering, error)
	ListOperatorOfferings(context.Context) ([]CatalogOffering, error)
}

type CatalogUpdate struct {
	Slug    string
	Enabled bool
}

type PostgresStore struct{ db *sql.DB }

func NewPostgresStore(db *sql.DB) (*PostgresStore, error) {
	if db == nil {
		return nil, errors.New("missing offering database")
	}
	return &PostgresStore{db: db}, nil
}

func (s *PostgresStore) ListOfferings(ctx context.Context, geoZoneID string, limit int) ([]Offering, error) {
	if !geoZonePattern.MatchString(geoZoneID) || limit < 1 || limit > 100 {
		return nil, errors.New("invalid offering query")
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id, o.provider_id, o.catalog_slug, o.name, o.description, o.price_minor, o.currency, o.active, o.status, o.version, o.capabilities, o.availability, o.created_at, o.updated_at
		FROM offering_offerings o
		JOIN offering_catalog c ON c.slug = o.catalog_slug AND c.enabled
		JOIN offering_provider_refs p ON p.provider_id = o.provider_id AND p.active
		JOIN offering_zonity_coverage z ON z.offering_id = o.id AND z.geo_zone_id = $1
		WHERE o.active AND COALESCE(o.status,'published')='published' ORDER BY o.created_at, o.id LIMIT $2`, geoZoneID, limit)
	if err != nil {
		return nil, fmt.Errorf("list offerings: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]Offering, 0, limit)
	for rows.Next() {
		var item Offering
		var capabilities, availability []byte
		if err := rows.Scan(&item.ID, &item.ProviderID, &item.Name, &item.Description, &item.PriceMinor, &item.Currency, &item.Active, &item.Status, &item.Version, &capabilities, &availability, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan offering: %w", err)
		}
		if err := json.Unmarshal(capabilities, &item.Capabilities); err != nil {
			return nil, fmt.Errorf("scan offering capabilities: %w", err)
		}
		if err := json.Unmarshal(availability, &item.Availability); err != nil {
			return nil, fmt.Errorf("scan offering availability: %w", err)
		}
		normalizeOffering(&item)
		item.CreatedAt = item.CreatedAt.UTC()
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read offerings: %w", err)
	}
	return items, nil
}

func (s *PostgresStore) CreateOrder(ctx context.Context, userID string, input CreateInput) (Order, error) {
	if !actorIDPattern.MatchString(userID) || !geoZonePattern.MatchString(input.GeoZoneID) || !contextPattern.MatchString(input.ChannelID) || (input.ConversationID != "" && !contextPattern.MatchString(input.ConversationID)) || !contextPattern.MatchString(input.CorrelationID) || !keyPattern.MatchString(input.IdempotencyKey) || len(input.Lines) == 0 || len(input.Lines) > 50 {
		return Order{}, errors.New("invalid order")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return Order{}, errors.New("invalid order")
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
		if !equalBytes(hash[:], previous) {
			return Order{}, ErrConflict
		}
		if !orderID.Valid {
			return Order{}, ErrUnavailable
		}
		return s.getOrderTx(ctx, tx, userID, orderID.String)
	}

	if len(input.Lines) == 0 {
		return Order{}, errors.New("order needs at least one line")
	}
	orderID, err := newID()
	if err != nil {
		return Order{}, err
	}
	order := Order{ID: orderID, UserID: userID, GeoZoneID: input.GeoZoneID, ChannelID: input.ChannelID, ConversationID: input.ConversationID, CorrelationID: input.CorrelationID, Status: "submitted"}
	var providerID, currency string
	for i, line := range input.Lines {
		if !idPattern.MatchString(line.OfferingID) || line.Quantity < 1 || line.Quantity > 1000 {
			return Order{}, errors.New("invalid order line")
		}
		var item Offering
		err := tx.QueryRowContext(ctx, `
			SELECT o.id,o.provider_id,o.name,o.price_minor,o.currency
			FROM offering_offerings o
			JOIN offering_catalog c ON c.slug=o.catalog_slug AND c.enabled
			JOIN offering_provider_refs p ON p.provider_id=o.provider_id AND p.active
			JOIN offering_zonity_coverage z ON z.offering_id=o.id AND z.geo_zone_id=$2
			WHERE o.id=$1 AND o.active AND COALESCE(o.status,'published')='published'`, line.OfferingID, input.GeoZoneID).Scan(&item.ID, &item.ProviderID, &item.Name, &item.PriceMinor, &item.Currency)
		if errors.Is(err, sql.ErrNoRows) {
			return Order{}, ErrNotFound
		}
		if err != nil {
			return Order{}, fmt.Errorf("read offering: %w", err)
		}
		if i == 0 {
			providerID, currency = item.ProviderID, item.Currency
		} else if providerID != item.ProviderID || currency != item.Currency {
			return Order{}, errors.New("all order lines must belong to one provider and currency")
		}
		lineTotal, ok := safeMultiply(item.PriceMinor, int64(line.Quantity))
		if !ok {
			return Order{}, errors.New("order total is too large")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO offering_order_lines(order_id,line_number,offering_id,offering_name,unit_price_minor,quantity,line_total_minor) VALUES($1,$2,$3,$4,$5,$6,$7)`, orderID, i+1, item.ID, item.Name, item.PriceMinor, line.Quantity, lineTotal); err != nil {
			return Order{}, fmt.Errorf("insert order line: %w", err)
		}
		order.TotalMinor, ok = safeAdd(order.TotalMinor, lineTotal)
		if !ok {
			return Order{}, errors.New("order total is too large")
		}
	}
	order.ProviderID, order.Currency = providerID, currency
	if err := tx.QueryRowContext(ctx, `INSERT INTO offering_orders(id,user_id,provider_id,geo_zone_id,channel_id,conversation_id,correlation_id,status,currency,total_minor) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,$9,$10) RETURNING created_at,updated_at`, order.ID, order.UserID, order.ProviderID, order.GeoZoneID, order.ChannelID, order.ConversationID, order.CorrelationID, order.Status, order.Currency, order.TotalMinor).Scan(&order.CreatedAt, &order.UpdatedAt); err != nil {
		return Order{}, fmt.Errorf("insert order: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE offering_idempotency_keys SET order_id=$3 WHERE user_id=$1 AND request_key=$2`, userID, input.IdempotencyKey, order.ID); err != nil {
		return Order{}, fmt.Errorf("complete order reservation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Order{}, fmt.Errorf("commit order: %w", err)
	}
	order.CreatedAt, order.UpdatedAt = order.CreatedAt.UTC(), order.UpdatedAt.UTC()
	return s.getOrder(ctx, userID, order.ID)
}

func (s *PostgresStore) GetOrder(ctx context.Context, userID, orderID string) (Order, error) {
	if !actorIDPattern.MatchString(userID) || !idPattern.MatchString(orderID) {
		return Order{}, errors.New("invalid order lookup")
	}
	return s.getOrder(ctx, userID, orderID)
}

func (s *PostgresStore) getOrder(ctx context.Context, userID, orderID string) (Order, error) {
	return s.getOrderTx(ctx, nil, userID, orderID)
}

type queryRow interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *PostgresStore) getOrderTx(ctx context.Context, tx *sql.Tx, userID, orderID string) (Order, error) {
	var row queryRow = s.db
	if tx != nil {
		row = tx
	}
	var order Order
	if err := row.QueryRowContext(ctx, `SELECT id,user_id,provider_id,geo_zone_id,channel_id,COALESCE(conversation_id,''),correlation_id,status,currency,total_minor,created_at,updated_at FROM offering_orders WHERE id=$1 AND user_id=$2`, orderID, userID).Scan(&order.ID, &order.UserID, &order.ProviderID, &order.GeoZoneID, &order.ChannelID, &order.ConversationID, &order.CorrelationID, &order.Status, &order.Currency, &order.TotalMinor, &order.CreatedAt, &order.UpdatedAt); errors.Is(err, sql.ErrNoRows) {
		return Order{}, ErrNotFound
	} else if err != nil {
		return Order{}, fmt.Errorf("read order: %w", err)
	}
	rows, err := queryRowsFrom(ctx, row, `SELECT line_number,offering_id,offering_name,unit_price_minor,quantity,line_total_minor FROM offering_order_lines WHERE order_id=$1 ORDER BY line_number`, order.ID)
	if err != nil {
		return Order{}, fmt.Errorf("read order lines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var line OrderLine
		if err := rows.Scan(&line.LineNumber, &line.OfferingID, &line.OfferingName, &line.UnitPriceMinor, &line.Quantity, &line.LineTotalMinor); err != nil {
			return Order{}, fmt.Errorf("scan order line: %w", err)
		}
		order.Lines = append(order.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return Order{}, fmt.Errorf("read order lines: %w", err)
	}
	order.CreatedAt, order.UpdatedAt = order.CreatedAt.UTC(), order.UpdatedAt.UTC()
	return order, nil
}

type queryRows interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func queryRowsFrom(ctx context.Context, q queryRows, query string, args ...any) (*sql.Rows, error) {
	return q.QueryContext(ctx, query, args...)
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", errors.New("cannot generate order identifier")
	}
	return hex.EncodeToString(b[:]), nil
}
func equalBytes(a, b []byte) bool {
	return bytes.Equal(a, b)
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
