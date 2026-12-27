package finance

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/settlement"
)

// orderAds is the ad spend charged to one order, including PPN.
type orderAds struct {
	Spend       float64
	ProductDay  float64 // that day's spend on the order's products
	ProductSold int     // that day's orders of those products, sharing it
}

// productDaysSQL sets the spend of every campaign against that day's orders of the
// product it promotes. Shopee does not tell which order came from an ad, so a product's
// orders of the day share its spend by the value sold. $1 merchant, $2 from, $3 to
// (exclusive), $4 filter stores, $5 stores.
const productDaysSQL = `
	WITH lines AS MATERIALIZED (
		SELECT o.id AS order_id, o.channel_account_id AS account, (o.order_date AT TIME ZONE 'Asia/Jakarta')::date AS day, oi.product_id AS product,
		       SUM(oi.quantity * COALESCE(oi.deal_price, 0)) AS amount
		FROM inventory.orders o JOIN inventory.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1 AND o.order_date >= $2 AND o.order_date < $3 AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND o.channel_account_id IS NOT NULL AND oi.product_id IS NOT NULL AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		GROUP BY 1, 2, 3, 4
	), spent AS MATERIALIZED (
		SELECT a.channel_account_id AS account, a.date AS day, cp.master_product_id AS product, SUM(a.expense) AS expense
		FROM insight.shopee_ads_campaign_daily a
		JOIN insight.shopee_ads_campaigns c ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
		JOIN LATERAL (
			SELECT master_product_id FROM inventory.channel_products
			WHERE merchant_id = a.merchant_id AND channel_account_id = a.channel_account_id AND external_product_id = c.item_ids[1]::text LIMIT 1
		) cp ON cp.master_product_id IS NOT NULL
		WHERE a.merchant_id = $1 AND a.date >= ($2::timestamptz AT TIME ZONE 'Asia/Jakarta')::date AND a.date < ($3::timestamptz AT TIME ZONE 'Asia/Jakarta')::date AND a.expense > 0
		GROUP BY 1, 2, 3
	), product_days AS (
		SELECT l.account, l.day, l.product, SUM(l.amount) AS sold, COUNT(*)::int AS orders, s.expense
		FROM lines l JOIN spent s USING (account, day, product)
		GROUP BY l.account, l.day, l.product, s.expense HAVING SUM(l.amount) > 0
	)`

// adsPerOrder returns the ad spend of the given orders, and how much of the period's
// spend belongs to an order at all, computed in a single SQL pass over productDaysSQL.
func (m *Module) adsPerOrder(ctx context.Context, merchantID string, from, to time.Time, filter bool, stores, orderIDs []string) (map[string]orderAds, float64, error) {
	if stores == nil {
		stores = []string{}
	}
	if orderIDs == nil {
		orderIDs = []string{}
	}
	out := map[string]orderAds{}
	rows, err := m.pool.Query(ctx, productDaysSQL+`,
		per_order AS (
			SELECT l.order_id::text AS oid,
			       SUM(p.expense * l.amount / p.sold)::float8 AS spend,
			       SUM(p.expense)::float8 AS pday,
			       MAX(p.orders)::int AS porders
			FROM lines l
			JOIN product_days p USING (account, day, product)
			WHERE l.order_id = ANY($6::uuid[])
			GROUP BY 1
		)
		SELECT '' AS oid, COALESCE((SELECT SUM(expense) FROM product_days), 0)::float8 AS spend, 0::float8 AS pday, 0 AS porders
		UNION ALL
		SELECT oid, spend, pday, porders FROM per_order`,
		merchantID, from, to, filter, stores, orderIDs)
	if err != nil {
		return nil, 0, fmt.Errorf("ads per order: %w", err)
	}
	var id string
	var a orderAds
	var charged float64
	if _, err := pgx.ForEachRow(rows, []any{&id, &a.Spend, &a.ProductDay, &a.ProductSold}, func() error {
		if id == "" {
			charged = a.Spend
			return nil
		}
		a.Spend, a.ProductDay = math.Round(settlement.AdsCost(a.Spend)), math.Round(settlement.AdsCost(a.ProductDay))
		out[id] = a
		return nil
	}); err != nil {
		return nil, 0, fmt.Errorf("ads per order: %w", err)
	}
	return out, settlement.AdsCost(charged), nil
}
