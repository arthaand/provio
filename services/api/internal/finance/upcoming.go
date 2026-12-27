package finance

import (
	"context"
	"fmt"
	"math"
	"time"
)

// UpcomingFees estimates what Shopee will still take off the orders of a period. The
// affiliate commission is only known once an order is completed and the shipping program
// fee some days after it was placed, so a recent day always looks better than it ends.
type UpcomingFees struct {
	Orders          int     `json:"orders"` // not completed yet
	Affiliate       float64 `json:"affiliate"`
	ShippingProgram float64 `json:"shipping_program"`
	Sample          int     `json:"sample"` // completed orders it is based on
}

const (
	upcomingSample    = 200 // latest completed orders per store
	upcomingMinSample = 20
)

// upcomingFees returns nil when nothing is expected or too little is known.
func (m *Module) upcomingFees(ctx context.Context, merchantID string, from, to time.Time, filterStores bool, stores []string) (*UpcomingFees, error) {
	var u UpcomingFees
	if err := m.pool.QueryRow(ctx, `
		WITH open_orders AS MATERIALIZED (
			SELECT o.id, o.seller_store_id, f.affiliate_fee, f.shipping_program_fee
			FROM inventory.orders o JOIN inventory.marketplace_fee_details f ON f.order_id = o.id AND f.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1 AND o.order_date >= $2 AND o.order_date < $3 AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID', 'COMPLETED', 'TO_RETURN') AND f.escrow_amount IS NOT NULL AND f.processing_fee IS NOT NULL
		), completed AS MATERIALIZED (
			SELECT s.store AS seller_store_id, c.*
			FROM (SELECT DISTINCT seller_store_id AS store FROM open_orders) s
			CROSS JOIN LATERAL (
				SELECT o.id, f.affiliate_fee, f.shipping_program_fee
				FROM inventory.orders o JOIN inventory.marketplace_fee_details f ON f.order_id = o.id AND f.merchant_id = o.merchant_id
				WHERE o.merchant_id = $1 AND o.seller_store_id = s.store AND o.order_status = 'COMPLETED'
				  AND f.shipping_program_fee IS NOT NULL AND f.refund_amount = 0 AND f.escrow_amount > 0
				ORDER BY o.order_date DESC LIMIT $6
			) c
		), sales AS MATERIALIZED (
			SELECT order_id, SUM(quantity * COALESCE(deal_price, 0)) AS amount FROM inventory.order_items
			WHERE merchant_id = $1 AND order_id IN (SELECT id FROM open_orders UNION ALL SELECT id FROM completed) GROUP BY order_id
		), usual AS (
			SELECT c.seller_store_id, COUNT(*) AS n, SUM(c.affiliate_fee) / NULLIF(SUM(s.amount), 0) AS affiliate_rate, AVG(c.shipping_program_fee) AS program
			FROM completed c JOIN sales s ON s.order_id = c.id GROUP BY 1 HAVING COUNT(*) >= $7
		)
		SELECT COUNT(*)::int,
		       COALESCE(SUM(CASE WHEN COALESCE(o.affiliate_fee, 0) = 0 THEN u.affiliate_rate * s.amount END), 0)::float8,
		       COALESCE(SUM(CASE WHEN COALESCE(o.shipping_program_fee, 0) = 0 THEN u.program END), 0)::float8,
		       COALESCE((SELECT SUM(n) FROM usual), 0)::int
		FROM open_orders o JOIN usual u ON u.seller_store_id = o.seller_store_id JOIN sales s ON s.order_id = o.id`,
		merchantID, from, to, filterStores, stores, upcomingSample, upcomingMinSample).
		Scan(&u.Orders, &u.Affiliate, &u.ShippingProgram, &u.Sample); err != nil {
		return nil, fmt.Errorf("upcoming fees: %w", err)
	}
	u.Affiliate, u.ShippingProgram = math.Round(u.Affiliate), math.Round(u.ShippingProgram)
	if u.Affiliate+u.ShippingProgram < 1 {
		return nil, nil
	}
	return &u, nil
}
