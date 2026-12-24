package commerce

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"appliance-code/services/offering-svc/internal/foundation"
)

type OrderFeedback struct {
	Rating    *int   `json:"rating,omitempty"`
	NotServed bool   `json:"not_served"`
	Comment   string `json:"comment"`
}
type FeedbackInput struct {
	OrderID string `json:"order_id"`
	OrderFeedback
}

var ErrFeedbackAlreadySubmitted = errors.New("feedback already submitted")

type WorkOrder struct {
	ID                string               `json:"id"`
	PurchaseID        string               `json:"purchase_id"`
	ProviderID        string               `json:"provider_id"`
	ProviderName      string               `json:"provider_name,omitempty"`
	Zone              string               `json:"geo_zone_id"`
	Slug              string               `json:"offering_slug"`
	Offering          string               `json:"offering_name"`
	Status            string               `json:"status"`
	Currency          string               `json:"currency"`
	Total             int64                `json:"total_minor"`
	DeliveredTotal    *int64               `json:"delivered_total_minor,omitempty"`
	EmptyCansReturned *int64               `json:"empty_cans_returned,omitempty"`
	CanBalance        *WaterCanBalance     `json:"can_balance,omitempty"`
	Details           string               `json:"fulfillment_details"`
	Created           time.Time            `json:"created_at"`
	Lines             []OrderLine          `json:"lines"`
	Feedback          *OrderFeedback       `json:"feedback,omitempty"`
	WaterDelivery     *WaterWindow         `json:"water_delivery,omitempty"`
	DeliveryChange    *WaterDeliveryChange `json:"delivery_change,omitempty"`
}

type CustomerOrderSummary struct {
	Total      int64 `json:"total"`
	InProgress int64 `json:"in_progress"`
	Completed  int64 `json:"completed"`
}

type WorkPage struct {
	Orders  []WorkOrder           `json:"orders"`
	Next    string                `json:"next_cursor,omitempty"`
	Summary *CustomerOrderSummary `json:"summary,omitempty"`
}

type WorkQuery struct {
	Cursor          string
	Slug            string
	Status          string
	Run             *WaterRunFilter
	DeliveryUpdates bool
}

type WaterRunFilter struct {
	Zone string
	WaterWindow
}

func (s *PostgresStore) Work(ctx context.Context, actor, provider string, q WorkQuery) (WorkPage, error) {
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, false); err != nil {
		return WorkPage{}, err
	}
	return s.purchaseOrders(ctx, "", provider, q)
}

func (s *PostgresStore) Activity(ctx context.Context, user, after string, deliveryUpdates bool) (WorkPage, error) {
	if !actorIDPattern.MatchString(user) {
		return WorkPage{}, foundation.ErrInvalid
	}
	page, err := s.purchaseOrders(ctx, user, "", WorkQuery{Cursor: after, DeliveryUpdates: deliveryUpdates})
	if err != nil || after != "" || deliveryUpdates {
		return page, err
	}
	// Count checkout groups, like Activity, rather than individual offering orders.
	var summary CustomerOrderSummary
	err = s.db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE pending), count(*) FILTER (WHERE completed)
		FROM (SELECT COALESCE(m.purchase_id,o.id) AS purchase_id,
			bool_or(o.status IN ('submitted','acknowledged','accepted')) AS pending,
			bool_and(o.status='fulfilled') AS completed
			FROM offering_orders o LEFT JOIN offering_purchase_orders m ON m.order_id=o.id
			WHERE o.operator_account_id=$1 AND o.user_id=$2
			GROUP BY COALESCE(m.purchase_id,o.id)) grouped`, foundation.OperatorAccount(ctx), user).Scan(&summary.Total, &summary.InProgress, &summary.Completed)
	if err != nil {
		return WorkPage{}, err
	}
	page.Summary = &summary
	return page, nil
}

func (s *PostgresStore) purchaseOrders(ctx context.Context, user, provider string, q WorkQuery) (WorkPage, error) {
	out := WorkPage{Orders: []WorkOrder{}}
	account := foundation.OperatorAccount(ctx)
	if account == "" {
		return out, foundation.ErrForbidden
	}
	if (q.Cursor != "" && !idPattern.MatchString(q.Cursor)) || (q.Slug != "" && !foundation.ValidCatalogSlug(q.Slug)) {
		return out, foundation.ErrInvalid
	}
	switch q.Status {
	case "", "open", "submitted", "acknowledged", "accepted", "fulfilled", "declined", "cancelled":
	default:
		return out, foundation.ErrInvalid
	}
	var runStart, runEnd *time.Time
	runZone := ""
	if q.Run != nil {
		if provider == "" || !geoZonePattern.MatchString(q.Run.Zone) || !q.Run.Start.Before(q.Run.End) {
			return out, foundation.ErrInvalid
		}
		runStart, runEnd, runZone = &q.Run.Start, &q.Run.End, q.Run.Zone
	}
	const size = 30
	const statusMatches = `($7='' OR o.status=$7 OR ($7='open' AND o.status IN ('submitted','acknowledged','accepted')))`
	const deliveryMatches = `(NOT $11::boolean OR EXISTS (SELECT 1 FROM offering_water_delivery_changes c WHERE c.order_id=o.id))`
	// Page by checkout reference so that a purchase's sibling orders stay together.
	// An order placed through the original API acts as its own checkout reference.
	rows, err := s.db.QueryContext(ctx, `WITH notices AS (
		SELECT COALESCE(m.purchase_id,o.id) AS id,max(c.changed_at) AS changed_at
		FROM offering_water_delivery_changes c JOIN offering_orders o ON o.id=c.order_id
		LEFT JOIN offering_purchase_orders m ON m.order_id=o.id
		WHERE $11::boolean AND o.operator_account_id=$1 AND o.user_id=$2
		GROUP BY COALESCE(m.purchase_id,o.id)
	), position AS (
		SELECT COALESCE(n.changed_at,b.created_at),b.id FROM offering_purchases b LEFT JOIN notices n ON n.id=b.id
		WHERE b.id=$4 AND b.account_id=$1 AND ($2='' OR b.user_id=$2) AND ($3='' OR b.provider_id=$3)
		UNION ALL
		SELECT COALESCE(n.changed_at,o.created_at),o.id FROM offering_orders o LEFT JOIN notices n ON n.id=o.id
		WHERE o.id=$4 AND o.operator_account_id=$1 AND ($2='' OR o.user_id=$2) AND ($3='' OR o.provider_id=$3)
		AND NOT EXISTS(SELECT 1 FROM offering_purchase_orders m WHERE m.order_id=o.id)
	), recent AS (
		SELECT b.id, COALESCE(n.changed_at,b.created_at) AS created_at, true AS combined, b.provider_name, b.fulfillment_details AS details
		FROM offering_purchases b LEFT JOIN notices n ON n.id=b.id
		WHERE b.account_id=$1 AND ($2='' OR b.user_id=$2) AND ($3='' OR b.provider_id=$3)
		AND ($4='' OR (COALESCE(n.changed_at,b.created_at),b.id)<(SELECT * FROM position))
		AND EXISTS (SELECT 1 FROM offering_purchase_orders m JOIN offering_orders o ON o.id=m.order_id
			WHERE ($8='' OR (o.geo_zone_id=$8 AND EXISTS(SELECT 1 FROM offering_water_order_windows w
				WHERE w.order_id=o.id AND w.window_start=$9 AND w.window_end=$10))) AND m.purchase_id=b.id AND ($6='' OR m.catalog_slug=$6) AND `+statusMatches+` AND `+deliveryMatches+`)
		UNION ALL
		SELECT o.id, COALESCE(n.changed_at,o.created_at), false, '', ''
		FROM offering_orders o LEFT JOIN notices n ON n.id=o.id
		WHERE $8='' AND o.operator_account_id=$1 AND ($2='' OR o.user_id=$2) AND ($3='' OR o.provider_id=$3)
		AND ($4='' OR (COALESCE(n.changed_at,o.created_at),o.id)<(SELECT * FROM position)) AND `+statusMatches+` AND `+deliveryMatches+`
		AND NOT EXISTS(SELECT 1 FROM offering_purchase_orders m WHERE m.order_id=o.id)
		AND ($6='' OR EXISTS (SELECT 1 FROM offering_order_lines l JOIN offering_offerings f ON f.id=l.offering_id
			WHERE l.order_id=o.id AND f.catalog_slug=$6))
		ORDER BY created_at DESC,id DESC LIMIT $5
	)
	SELECT o.id,o.provider_id,b.provider_name,o.geo_zone_id,o.status,o.currency,COALESCE(d.amount_minor,o.total_minor),o.created_at,b.id,p.catalog_slug,b.details,
		l.line_number,l.offering_id,l.offering_name,l.unit_price_minor,l.quantity,l.line_total_minor,d.amount_minor,dl.delivered_quantity,
		inventory.tracked,inventory.held,inventory.returned,
 f.order_id,f.rating,f.not_served,f.comment,w.window_start,w.window_end,c.previous_start,c.previous_end,c.changed_at
	FROM recent b
	JOIN LATERAL (
		SELECT order_id,catalog_slug FROM offering_purchase_orders WHERE b.combined AND purchase_id=b.id AND ($6='' OR catalog_slug=$6)
		UNION ALL
		SELECT b.id,COALESCE(CASE WHEN count(DISTINCT f.catalog_slug)=1 THEN min(f.catalog_slug) END,'')
		FROM offering_order_lines l JOIN offering_offerings f ON f.id=l.offering_id WHERE NOT b.combined AND l.order_id=b.id HAVING count(*)>0
	) p ON true
	JOIN offering_orders o ON o.id=p.order_id AND `+statusMatches+`
	JOIN offering_order_lines l ON l.order_id=o.id
	LEFT JOIN offering_water_deliveries d ON d.order_id=o.id
	LEFT JOIN offering_water_delivery_lines dl ON dl.order_id=l.order_id AND dl.line_number=l.line_number
	LEFT JOIN LATERAL (
		SELECT count(*)>0 AS tracked, COALESCE(SUM(opening_cans+delivered_cans-returned_cans),0)::bigint AS held,
		MAX(returned_cans) FILTER (WHERE movement_key='delivery:'||o.id) AS returned
		FROM offering_water_can_movements WHERE account_id=o.operator_account_id AND user_id=o.user_id AND provider_id=o.provider_id
	) inventory ON p.catalog_slug='water-can'
 LEFT JOIN offering_order_feedback f ON f.order_id=o.id
 LEFT JOIN offering_water_order_windows w ON w.order_id=o.id
 LEFT JOIN offering_water_delivery_changes c ON c.order_id=o.id
	WHERE ($8='' OR (o.geo_zone_id=$8 AND w.window_start=$9 AND w.window_end=$10)) AND (NOT $11::boolean OR c.order_id IS NOT NULL)
	ORDER BY b.created_at DESC,b.id DESC,o.created_at DESC,o.id DESC,l.line_number`, account, user, provider, q.Cursor, size+1, q.Slug, q.Status, runZone, runStart, runEnd, q.DeliveryUpdates)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	count, lastGroup := 0, ""
	for rows.Next() {
		var o WorkOrder
		var l OrderLine
		var feedbackID, comment sql.NullString
		var rating sql.NullInt64
		var notServed sql.NullBool
		var tracking sql.NullBool
		var held sql.NullInt64
		var start, end, previousStart, previousEnd, changed sql.NullTime
		if err = rows.Scan(&o.ID, &o.ProviderID, &o.ProviderName, &o.Zone, &o.Status, &o.Currency, &o.Total, &o.Created, &o.PurchaseID, &o.Slug, &o.Details, &l.LineNumber, &l.OfferingID, &l.OfferingName, &l.UnitPriceMinor, &l.Quantity, &l.LineTotalMinor, &o.DeliveredTotal, &l.DeliveredQuantity, &tracking, &held, &o.EmptyCansReturned, &feedbackID, &rating, &notServed, &comment, &start, &end, &previousStart, &previousEnd, &changed); err != nil {
			return out, err
		}
		if o.PurchaseID != lastGroup {
			if count == size {
				out.Next = lastGroup
				return out, rows.Close()
			}
			count++
			lastGroup = o.PurchaseID
		}
		if len(out.Orders) == 0 || out.Orders[len(out.Orders)-1].ID != o.ID {
			if tracking.Valid && held.Valid {
				o.CanBalance = &WaterCanBalance{Tracked: tracking.Bool, Held: held.Int64}
			}
			if start.Valid && end.Valid {
				o.WaterDelivery = &WaterWindow{start.Time.UTC(), end.Time.UTC()}
			}
			if changed.Valid {
				o.DeliveryChange = &WaterDeliveryChange{Previous: WaterWindow{previousStart.Time.UTC(), previousEnd.Time.UTC()}, Changed: changed.Time.UTC()}
			}
			if feedbackID.Valid {
				o.Feedback = &OrderFeedback{NotServed: notServed.Bool, Comment: comment.String}
				if rating.Valid {
					value := int(rating.Int64)
					o.Feedback.Rating = &value
				}
			}
			o.Offering = foundation.OfferingName(o.Slug)
			if o.Offering == "" {
				o.Offering = "Order details"
			}
			out.Orders = append(out.Orders, o)
		}
		last := &out.Orders[len(out.Orders)-1]
		l.applyDelivery(l.DeliveredQuantity)
		last.Lines = append(last.Lines, l)
	}
	return out, rows.Err()
}

// SaveFeedback accepts one report for the customer's own completed order.
func (s *PostgresStore) SaveFeedback(ctx context.Context, user string, in FeedbackInput) error {
	account := foundation.OperatorAccount(ctx)
	in.Comment = strings.TrimSpace(in.Comment)
	if account == "" || !actorIDPattern.MatchString(user) || !idPattern.MatchString(in.OrderID) ||
		(in.Rating != nil && (*in.Rating < 1 || *in.Rating > 5)) || utf8.RuneCountInString(in.Comment) > 500 ||
		(in.Rating == nil && !in.NotServed && in.Comment == "") {
		return foundation.ErrInvalid
	}
	var eligible, inserted bool
	err := s.db.QueryRowContext(ctx, `WITH eligible_order AS (
 SELECT id FROM offering_orders
 WHERE id=$1 AND operator_account_id=$2 AND user_id=$3 AND status='fulfilled'
 ), submitted_feedback AS (
 INSERT INTO offering_order_feedback(order_id,rating,not_served,comment)
 SELECT id,$4,$5,$6 FROM eligible_order
 ON CONFLICT(order_id) DO NOTHING RETURNING order_id
 )
 SELECT EXISTS (SELECT 1 FROM eligible_order), EXISTS (SELECT 1 FROM submitted_feedback)`,
		in.OrderID, account, user, in.Rating, in.NotServed, in.Comment).Scan(&eligible, &inserted)
	if err != nil {
		return err
	}
	if !eligible {
		return foundation.ErrNotFound
	}
	if !inserted {
		return ErrFeedbackAlreadySubmitted
	}
	return nil
}

func (s *PostgresStore) SetWorkStatus(ctx context.Context, actor, provider, id, from, to string) error {
	if !idPattern.MatchString(id) || !workTransition(from, to) {
		return foundation.ErrInvalid
	}
	if err := s.authorizeFulfillment(ctx, actor, provider); err != nil {
		return err
	}
	var saved string
	err := s.db.QueryRowContext(ctx, `UPDATE offering_orders o SET status=$5,updated_at=now()
		WHERE operator_account_id=$1 AND provider_id=$2 AND id=$3 AND status=$4
		AND ($5<>'fulfilled' OR `+waterOrderSlug+`<>$6) RETURNING id`, foundation.OperatorAccount(ctx), provider, id, from, to, waterCanSlug).Scan(&saved)
	if errors.Is(err, sql.ErrNoRows) {
		return foundation.ErrConflict
	}
	return err
}

func (s *PostgresStore) authorizeFulfillment(ctx context.Context, actor, provider string) error {
	roles, ok := s.policy.(interface {
		AuthorizeFulfillment(context.Context, string, string) error
	})
	if !ok {
		return foundation.ErrForbidden
	}
	return roles.AuthorizeFulfillment(ctx, actor, provider)
}

func workTransition(from, to string) bool {
	switch from {
	case "submitted":
		return to == "acknowledged" || to == "accepted" || to == "declined"
	case "acknowledged":
		return to == "accepted" || to == "declined"
	case "accepted":
		return to == "fulfilled" || to == "cancelled"
	default:
		return false
	}
}
