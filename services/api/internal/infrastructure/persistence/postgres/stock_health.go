package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/ports/repositories"
)

// StockHealth counts stock of the variants of the given stores and
// products (empty = all).
// Like the HPP page, shared stock counts for every store that lists the SKU.
func (s *CostStore) StockHealth(ctx context.Context, merchantID string, storeUUIDs, productIDs []string, asOf time.Time) (repositories.StockHealth, error) {
	var h repositories.StockHealth
	if storeUUIDs == nil {
		storeUUIDs = []string{}
	}
	if productIDs == nil {
		productIDs = []string{}
	}
	err := s.pool.QueryRow(ctx, `
		WITH stock AS (
		    SELECT b.variant_id, SUM(GREATEST(b.on_hand, 0))::bigint AS on_hand, SUM(GREATEST(b.on_hand - b.reserved, 0))::bigint AS available
		    FROM inventory.inventory_balances b
		    WHERE b.merchant_id = $1 AND (b.seller_store_id IS NULL OR cardinality($2::uuid[]) = 0 OR b.seller_store_id = ANY($2::uuid[]))
		    GROUP BY b.variant_id
		), sold AS (
		    SELECT f.variant_id, SUM(f.quantity) / 30.0 AS per_day
		    FROM insight.fact_order_lines f
		    WHERE f.merchant_id = $1 AND f.variant_id IS NOT NULL AND f.order_status NOT IN ('CANCELLED', 'UNPAID')
		      AND f.created_at_wib >= $3::date - 29 AND f.created_at_wib < $3::date + 1
		      AND (cardinality($2::uuid[]) = 0 OR f.seller_store_id = ANY($2::uuid[]))
		    GROUP BY f.variant_id HAVING SUM(f.quantity) > 0
		)
		SELECT COALESCE(SUM(st.on_hand), 0)::bigint,
		       COUNT(*) FILTER (WHERE st.on_hand > 0),
		       COUNT(*) FILTER (WHERE sold.per_day IS NOT NULL AND COALESCE(st.available, 0) = 0),
		       COUNT(*) FILTER (WHERE st.available > 0 AND st.available / sold.per_day <= 14)
		FROM inventory.product_variants pv
		JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		LEFT JOIN stock st ON st.variant_id = pv.id
		LEFT JOIN sold ON sold.variant_id = pv.id
		WHERE pv.merchant_id = $1 AND p.status <> 'ARCHIVED' AND pv.status <> 'ARCHIVED'
		  AND (cardinality($4::uuid[]) = 0 OR p.id = ANY($4::uuid[]))
		  AND `+variantInStoreScopeSQL("$2::uuid[]"), merchantID, storeUUIDs, asOf, productIDs).
		Scan(&h.Units, &h.SKUsInStock, &h.SoldOutSKUs, &h.AtRiskSKUs)
	if err != nil {
		return h, fmt.Errorf("stock health: %w", err)
	}
	return h, nil
}

// StoreProducts lists the products of the given stores (empty = all), the best
// selling of the last 30 days first.
func (s *CostStore) StoreProducts(ctx context.Context, merchantID string, storeUUIDs []string) ([]repositories.StoreProduct, error) {
	if storeUUIDs == nil {
		storeUUIDs = []string{}
	}
	rows, err := s.pool.Query(ctx, `
		WITH sold AS (
		    SELECT f.product_id, SUM(f.quantity)::bigint AS units
		    FROM insight.fact_order_lines f
		    WHERE f.merchant_id = $1 AND f.product_id IS NOT NULL AND f.order_status NOT IN ('CANCELLED', 'UNPAID')
		      AND f.created_at_wib >= (now() AT TIME ZONE 'Asia/Jakarta')::date - 30
		      AND (cardinality($2::uuid[]) = 0 OR f.seller_store_id = ANY($2::uuid[]))
		    GROUP BY f.product_id
		)
		SELECT p.id::text, COALESCE(p.internal_sku, ''), p.name, COALESCE(NULLIF(p.image_url, ''), (
		           SELECT cp.image_url FROM channel_products cp
		           WHERE cp.merchant_id = $1 AND cp.master_product_id = p.id AND NULLIF(cp.image_url, '') IS NOT NULL LIMIT 1), ''),
		       COALESCE(sold.units, 0)
		FROM products p LEFT JOIN sold ON sold.product_id = p.id
		WHERE p.merchant_id = $1 AND p.status <> 'ARCHIVED'
		  AND (sold.units IS NOT NULL OR p.id IN (
		      SELECT pv.product_id FROM product_variants pv
		      WHERE pv.merchant_id = $1 AND pv.status <> 'ARCHIVED' AND `+variantInStoreScopeSQL("$2::uuid[]")+`))
		ORDER BY COALESCE(sold.units, 0) DESC, p.name, p.internal_sku`, merchantID, storeUUIDs)
	if err != nil {
		return nil, fmt.Errorf("store products: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p repositories.StoreProduct, err error) {
		return p, r.Scan(&p.ID, &p.SKU, &p.Name, &p.ImageURL, &p.Sold30d)
	})
	if err != nil {
		return nil, fmt.Errorf("store products: %w", err)
	}
	return out, nil
}
