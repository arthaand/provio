package finance

import (
	"context"
	_ "embed"
	"strings"
	"time"
)

// scopedParentSKUSales computes matching distinct order count and net sales (total and per WIB day)
// for orders containing at least one item whose master product's internal_sku is in parentSKUs.
func (m *Module) scopedParentSKUSales(
	ctx context.Context,
	merchantID string,
	fromTime, toExcl time.Time,
	filterStores bool,
	storeUUIDs []string,
	ruleStore string,
	parentSKUs []string,
) (totalOrders, totalNet float64, daily map[string]*storeSales) {
	daily = map[string]*storeSales{}
	upperSKUs := make([]string, 0, len(parentSKUs))
	for _, s := range parentSKUs {
		if k := strings.ToUpper(strings.TrimSpace(s)); k != "" {
			upperSKUs = append(upperSKUs, k)
		}
	}
	if len(upperSKUs) == 0 {
		return 0, 0, daily
	}
	rows, err := m.pool.Query(ctx, `
		WITH matched_lines AS (
			SELECT
				o.id AS order_id,
				to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS day,
				GREATEST(0, (oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)) - COALESCE(oi.seller_discount, 0))::float8 AS line_net
			FROM commerce.orders o
			JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LEFT JOIN LATERAL (
				SELECT v.product_id
				FROM inventory.product_variants v
				WHERE v.merchant_id = $1
				  AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
				LIMIT 1
			) pv ON oi.product_id IS NULL
			JOIN inventory.products p ON p.id = COALESCE(oi.product_id, pv.product_id) AND p.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND ($6 = '' OR o.seller_store_id::text = $6)
			  AND UPPER(TRIM(COALESCE(p.internal_sku, ''))) = ANY($7::text[])
		)
		SELECT day, COUNT(DISTINCT order_id)::float8, COALESCE(SUM(line_net), 0)::float8
		FROM matched_lines
		GROUP BY day`,
		merchantID, fromTime, toExcl, filterStores, storeUUIDs, ruleStore, upperSKUs)
	if err != nil {
		return 0, 0, daily
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var orders, net float64
		if rows.Scan(&day, &orders, &net) == nil {
			daily[day] = &storeSales{orders: orders, net: net}
			totalOrders += orders
			totalNet += net
		}
	}
	return totalOrders, totalNet, daily
}

type ParentSKUOption struct {
	ProductID    string `json:"product_id"`
	ParentSKU    string `json:"parent_sku"`
	Name         string `json:"name"`
	ImageURL     string `json:"image_url"`
	VariantCount int    `json:"variant_count"`
}

// SearchParentSKUs searches master products (SKU Induk) for the merchant so Cost Management
// rules (e.g. Biaya Pengemasan) can optionally target specific SKU Induk.
func (m *Module) SearchParentSKUs(ctx context.Context, merchantID, q string, limit int) ([]ParentSKUOption, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	pattern := "%" + strings.TrimSpace(q) + "%"
	rows, err := m.pool.Query(ctx, `
		SELECT
			p.id::text,
			TRIM(p.internal_sku) AS parent_sku,
			COALESCE(p.name, '') AS name,
			COALESCE(p.image_url, '') AS image_url,
			COUNT(v.id)::int AS variant_count
		FROM inventory.products p
		LEFT JOIN inventory.product_variants v ON v.product_id = p.id AND v.merchant_id = p.merchant_id
		WHERE p.merchant_id = $1
		  AND TRIM(COALESCE(p.internal_sku, '')) <> ''
		  AND ($2 = '%%' OR p.internal_sku ILIKE $2 OR p.name ILIKE $2)
		GROUP BY p.id, p.internal_sku, p.name, p.image_url
		ORDER BY p.internal_sku ASC
		LIMIT $3`,
		merchantID, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ParentSKUOption, 0)
	for rows.Next() {
		var item ParentSKUOption
		if err := rows.Scan(&item.ProductID, &item.ParentSKU, &item.Name, &item.ImageURL, &item.VariantCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
