package finance

import (
	"context"
	"fmt"
	"math"
	"time"
)

// ShopeeSales is the sales figure Seller Center shows for the same days and what makes it
// differ from net sales: Shopee also counts confirmed orders (paid, or cash on delivery)
// that were cancelled later.
//
//	Sales - Cancelled + OtherChannels + Adjustment - refunds = net sales
type ShopeeSales struct {
	Orders          int             `json:"orders"`
	Sales           float64         `json:"sales"`
	Cancelled       float64         `json:"cancelled"`
	CancelledOrders int             `json:"cancelled_orders"`
	Reasons         []CancelledSale `json:"reasons"`        // of Cancelled, in a fixed order
	OtherChannels   float64         `json:"other_channels"` // sales outside Shopee
	OtherOrders     int             `json:"other_orders"`
	Adjustment      float64         `json:"adjustment"` // discounts given on the order as a whole
}

// CancelledSale is why confirmed orders were cancelled: OUT_OF_STOCK and NOT_SHIPPED are
// the shop's doing, BUYER, FAILED_DELIVERY and OTHER are not.
type CancelledSale struct {
	Reason string  `json:"reason"`
	Orders int     `json:"orders"`
	Amount float64 `json:"amount"`
}

// shopeeSales returns nil when the period has no confirmed Shopee order.
func (m *Module) shopeeSales(ctx context.Context, merchantID string, from, to time.Time, filterStores bool, stores []string, netSales, refunds float64) (*ShopeeSales, error) {
	rows, err := m.pool.Query(ctx, `
		WITH picked AS MATERIALIZED (
			SELECT o.id, sc.code = 'SHOPEE' AS shopee, CASE
				WHEN o.order_status <> 'CANCELLED' THEN ''
				WHEN o.cancelled_by = 'seller' AND o.cancel_reason ILIKE 'out of stock%' THEN 'OUT_OF_STOCK'
				WHEN o.cancel_reason ILIKE 'seller did not ship%' THEN 'NOT_SHIPPED'
				WHEN o.cancelled_by = 'buyer' THEN 'BUYER'
				WHEN o.cancel_reason ILIKE 'failed delivery%' OR o.cancel_reason ILIKE 'parcel lost%' THEN 'FAILED_DELIVERY'
				ELSE 'OTHER' END AS reason
			FROM inventory.orders o JOIN inventory.sales_channels sc ON sc.id = o.sales_channel_id
			WHERE o.merchant_id = $1 AND o.order_date >= $2 AND o.order_date < $3 AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND CASE o.order_status WHEN 'UNPAID' THEN false
			      WHEN 'CANCELLED' THEN sc.code = 'SHOPEE' AND (COALESCE(o.raw_payload->>'cod', '') = 'true' OR COALESCE(o.raw_payload->>'pay_time', '0') <> '0')
			      ELSE true END
		)
		SELECT p.shopee, p.reason, COUNT(*)::int, COALESCE(SUM(s.amount), 0)::float8
		FROM picked p LEFT JOIN LATERAL (
			SELECT SUM(quantity * COALESCE(deal_price, 0)) AS amount FROM inventory.order_items WHERE merchant_id = $1 AND order_id = p.id
		) s ON true
		GROUP BY 1, 2`, merchantID, from, to, filterStores, stores)
	if err != nil {
		return nil, fmt.Errorf("shopee sales: %w", err)
	}
	defer rows.Close()
	out := ShopeeSales{Reasons: []CancelledSale{}}
	byReason := map[string]CancelledSale{}
	for rows.Next() {
		var shopee bool
		var c CancelledSale
		if err := rows.Scan(&shopee, &c.Reason, &c.Orders, &c.Amount); err != nil {
			return nil, fmt.Errorf("shopee sales: %w", err)
		}
		c.Amount = math.Round(c.Amount)
		if !shopee {
			out.OtherChannels, out.OtherOrders = c.Amount, c.Orders
			continue
		}
		out.Orders += c.Orders
		out.Sales += c.Amount
		if c.Reason != "" {
			out.Cancelled += c.Amount
			out.CancelledOrders += c.Orders
			byReason[c.Reason] = c
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("shopee sales: %w", err)
	}
	if out.Orders == 0 {
		return nil, nil
	}
	for _, r := range []string{"OUT_OF_STOCK", "NOT_SHIPPED", "BUYER", "FAILED_DELIVERY", "OTHER"} {
		if c, ok := byReason[r]; ok {
			out.Reasons = append(out.Reasons, c)
		}
	}
	out.Adjustment = netSales + refunds - (out.Sales - out.Cancelled + out.OtherChannels)
	return &out, nil
}
