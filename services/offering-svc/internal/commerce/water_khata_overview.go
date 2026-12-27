package commerce

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
)

const waterKhataPageSize = 50

type WaterKhataTotals struct {
	Currency string `json:"currency"`
	Opening  int64  `json:"opening_minor"`
	Cans     int64  `json:"cans"`
	Charges  int64  `json:"charges_minor"`
	Payments int64  `json:"payments_minor"`
	Balance  int64  `json:"balance_minor"`
}

type WaterKhataCanTotals struct {
	Tracked   bool  `json:"tracked"`
	Opening   int64 `json:"opening_cans"`
	Delivered int64 `json:"delivered_cans"`
	Returned  int64 `json:"returned_cans"`
	Held      int64 `json:"cans_with_customer"`
}

type WaterKhataCustomerAccount struct {
	WaterKhataTotals
	OrderID string `json:"order_id"`
}

type WaterKhataCustomer struct {
	OrderID   string                      `json:"order_id"`
	Reference string                      `json:"order_reference"`
	Details   string                      `json:"fulfillment_details"`
	Accounts  []WaterKhataCustomerAccount `json:"accounts"`
	Inventory WaterKhataCanTotals         `json:"can_inventory"`
}

type WaterKhataItemTotal struct {
	ItemID   string `json:"item_id"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
	Cans     int64  `json:"cans"`
	Charges  int64  `json:"charges_minor"`
}

type WaterKhataOverview struct {
	Month             string                `json:"month"`
	CurrentMonth      string                `json:"current_month"`
	CustomerCount     int64                 `json:"customer_count"`
	MatchingCustomers int64                 `json:"matching_customers"`
	Totals            []WaterKhataTotals    `json:"totals"`
	Inventory         WaterKhataCanTotals   `json:"can_inventory"`
	Items             []WaterKhataItemTotal `json:"items"`
	Customers         []WaterKhataCustomer  `json:"customers"`
}

// Overview and individual statements use the same calendar, monetary ledger
// and physical movement records. Search and pagination affect customers only.
func (s *PostgresStore) ProviderWaterKhataOverview(ctx context.Context, actor, provider, month, search string, offset int) (WaterKhataOverview, error) {
	var out WaterKhataOverview
	account := foundation.OperatorAccount(ctx)
	search = strings.ToLower(strings.TrimSpace(search))
	if account == "" || !idPattern.MatchString(provider) || offset < 0 || offset > 1000000 || len(search) > 128 {
		return out, foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, false); err != nil {
		return out, err
	}
	month, current, err := normalizeKhataMonth(month)
	if err != nil {
		return out, err
	}
	start, err := time.ParseInLocation("2006-01", month, khataTime)
	if err != nil {
		return out, err
	}
	end := start.AddDate(0, 1, 0)
	out.Month, out.CurrentMonth = month, current
	// Match the individual Khata's repeatable read guarantee across totals and items.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var totals, inventory, customers []byte
	err = tx.QueryRowContext(ctx, `WITH monetary AS (
		SELECT user_id,currency,
			COALESCE(SUM(charges_minor-payments_minor) FILTER (WHERE month<$3::date),0)::bigint AS opening_minor,
			COALESCE(SUM(cans) FILTER (WHERE month=$3::date),0)::bigint AS cans,
			COALESCE(SUM(charges_minor) FILTER (WHERE month=$3::date),0)::bigint AS charges_minor,
			COALESCE(SUM(payments_minor) FILTER (WHERE month=$3::date),0)::bigint AS payments_minor,
			SUM(charges_minor-payments_minor)::bigint AS balance_minor,
			bool_or(month=$3::date) AS activity
		FROM offering_water_khata_months WHERE account_id=$1 AND provider_id=$2 AND month<=$3::date
		GROUP BY user_id,currency
	), physical AS (
		SELECT user_id,true AS tracked,
			(COALESCE(SUM(opening_cans),0)+COALESCE(SUM(delivered_cans-returned_cans) FILTER (WHERE recorded_at<$4),0))::bigint AS opening_cans,
			COALESCE(SUM(delivered_cans) FILTER (WHERE recorded_at>=$4),0)::bigint AS delivered_cans,
			COALESCE(SUM(returned_cans) FILTER (WHERE recorded_at>=$4),0)::bigint AS returned_cans,
			SUM(opening_cans+delivered_cans-returned_cans)::bigint AS cans_with_customer,
			bool_or(recorded_at>=$4) AS activity
		FROM offering_water_can_movements WHERE account_id=$1 AND provider_id=$2 AND recorded_at<$5
		GROUP BY user_id
	), active_users AS (
		SELECT user_id FROM monetary WHERE activity OR balance_minor<>0
		UNION SELECT user_id FROM physical WHERE activity OR cans_with_customer<>0
	), orders AS (
		SELECT o.user_id,o.id AS order_id,o.currency,COALESCE(p.id,o.id) AS order_reference,
			COALESCE(p.fulfillment_details,'') AS fulfillment_details,o.created_at
		FROM offering_orders o JOIN active_users u ON u.user_id=o.user_id
		LEFT JOIN offering_purchase_orders m ON m.order_id=o.id LEFT JOIN offering_purchases p ON p.id=m.purchase_id
		WHERE o.operator_account_id=$1 AND o.provider_id=$2 AND `+waterOrderSlug+`=$9
	), latest AS (
		SELECT DISTINCT ON (user_id) * FROM orders ORDER BY user_id,created_at DESC,order_id DESC
	), currency_orders AS (
		SELECT DISTINCT ON (user_id,currency) user_id,currency,order_id FROM orders
		ORDER BY user_id,currency,created_at DESC,order_id DESC
	), matching AS (
		SELECT * FROM latest WHERE $6='' OR strpos(lower(fulfillment_details),$6)>0 OR strpos(lower(order_reference),$7)>0
	), page AS (
		SELECT * FROM matching ORDER BY created_at DESC,order_id DESC LIMIT $10 OFFSET $8
	), overview_totals AS (
		SELECT currency,SUM(opening_minor)::bigint AS opening_minor,SUM(cans)::bigint AS cans,
			SUM(charges_minor)::bigint AS charges_minor,SUM(payments_minor)::bigint AS payments_minor,SUM(balance_minor)::bigint AS balance_minor
		FROM monetary GROUP BY currency
	), customer_rows AS (
		SELECT p.order_id,p.order_reference,p.fulfillment_details,p.created_at,
			COALESCE((SELECT jsonb_agg(jsonb_build_object('order_id',co.order_id,'currency',m.currency,'opening_minor',m.opening_minor,
				'cans',m.cans,'charges_minor',m.charges_minor,'payments_minor',m.payments_minor,'balance_minor',m.balance_minor) ORDER BY m.currency)
				FROM monetary m JOIN currency_orders co USING(user_id,currency) WHERE m.user_id=p.user_id AND (m.activity OR m.balance_minor<>0)), '[]'::jsonb) AS accounts,
			jsonb_build_object('tracked',COALESCE(c.tracked,false),'opening_cans',COALESCE(c.opening_cans,0),
				'delivered_cans',COALESCE(c.delivered_cans,0),'returned_cans',COALESCE(c.returned_cans,0),'cans_with_customer',COALESCE(c.cans_with_customer,0)) AS can_inventory
		FROM page p LEFT JOIN physical c USING(user_id)
	)
	SELECT (SELECT COUNT(*) FROM active_users),(SELECT COUNT(*) FROM matching),
		COALESCE((SELECT jsonb_agg(to_jsonb(t) ORDER BY currency) FROM overview_totals t),'[]'::jsonb),
		(SELECT jsonb_build_object('tracked',COUNT(*)>0,'opening_cans',COALESCE(SUM(opening_cans),0),
			'delivered_cans',COALESCE(SUM(delivered_cans),0),'returned_cans',COALESCE(SUM(returned_cans),0),'cans_with_customer',COALESCE(SUM(cans_with_customer),0)) FROM physical),
		COALESCE((SELECT jsonb_agg(to_jsonb(r)-'created_at' ORDER BY created_at DESC,order_id DESC) FROM customer_rows r),'[]'::jsonb)`,
		account, provider, month+"-01", start, end, search, strings.TrimPrefix(search, "order "), offset, waterCanSlug, waterKhataPageSize).
		Scan(&out.CustomerCount, &out.MatchingCustomers, &totals, &inventory, &customers)
	if err != nil {
		return out, err
	}
	for _, result := range []struct {
		data []byte
		dest any
	}{{totals, &out.Totals}, {inventory, &out.Inventory}, {customers, &out.Customers}} {
		if err := json.Unmarshal(result.data, result.dest); err != nil {
			return out, err
		}
	}
	// Use immutable fulfilled quantities and saved order prices, including
	// customer adjustments. Paused, renamed or deleted menu items still count.
	rows, err := tx.QueryContext(ctx, `SELECT l.offering_id,(array_agg(l.offering_name ORDER BY d.delivered_at DESC,d.order_id DESC,l.line_number DESC))[1],
		o.currency,SUM(dl.delivered_quantity)::bigint,SUM(dl.delivered_quantity*l.unit_price_minor)::bigint
		FROM offering_water_deliveries d JOIN offering_orders o ON o.id=d.order_id
		JOIN offering_water_delivery_lines dl ON dl.order_id=d.order_id JOIN offering_order_lines l ON l.order_id=dl.order_id AND l.line_number=dl.line_number
		WHERE o.operator_account_id=$1 AND o.provider_id=$2 AND d.delivered_at>=$3 AND d.delivered_at<$4 AND dl.delivered_quantity>0
		GROUP BY l.offering_id,o.currency ORDER BY 2,l.offering_id,o.currency`, account, provider, start, end)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Items = []WaterKhataItemTotal{}
	for rows.Next() {
		var item WaterKhataItemTotal
		if err := rows.Scan(&item.ItemID, &item.Name, &item.Currency, &item.Cans, &item.Charges); err != nil {
			return out, err
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if err := rows.Close(); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
