package postgres

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
)

type InventoryIntelligenceRow struct {
	ID               string  `json:"id"`
	ProductID        string  `json:"product_id"`
	ParentSKU        string  `json:"parent_sku"`
	SKU              string  `json:"sku"`
	ProductName      string  `json:"product_name"`
	ImageURL         string  `json:"image_url"` // variant image, else product image
	Variant          string  `json:"variant"`
	Category         string  `json:"category"`
	Brand            string  `json:"brand"`
	WarehouseID      string  `json:"warehouse_id"`
	Warehouse        string  `json:"warehouse"`
	PhysicalStock    int     `json:"physical_stock"`
	ReservedStock    int     `json:"reserved_stock"`
	DamagedStock     int     `json:"damaged_stock"`
	QuarantinedStock int     `json:"quarantined_stock"`
	IncomingStock    int     `json:"incoming_stock"`
	SafetyStock      int     `json:"safety_stock"`
	AvailableStock   int     `json:"available_stock"`
	CostPrice        float64 `json:"cost_price"`
	SellingPrice     float64 `json:"selling_price"`
	Sold90d          int     `json:"sold_90d"`
	DailyVelocity    float64 `json:"daily_velocity"`
	DaysWithoutSale  int     `json:"days_without_sale"`
	TurnoverRatio    float64 `json:"turnover_ratio"`
	Status           string  `json:"status"`
}

type InventoryIntelligenceSummary struct {
	TotalSKUs          int     `json:"total_skus"`
	LowStockSKUs       int     `json:"low_stock_skus"`
	DeadStockSKUs      int     `json:"dead_stock_skus"`
	ActiveVelocitySKUs int     `json:"active_velocity_skus"`
	TotalBookValue     float64 `json:"total_book_value"`
	TotalRetailValue   float64 `json:"total_retail_value"`
	TotalDamagedValue  float64 `json:"total_damaged_value"`
	DeadStockCapital   float64 `json:"dead_stock_capital"`
	Projected30dDemand int     `json:"projected_30d_demand"`
	ReorderSKUs        int     `json:"reorder_skus"`
	// Unit totals over every matching SKU (not only the current page).
	TotalPhysical    int `json:"total_physical"`
	TotalAvailable   int `json:"total_available"`
	TotalReserved    int `json:"total_reserved"`
	TotalNonSellable int `json:"total_non_sellable"` // damaged + quarantined
	OutOfStockSKUs   int `json:"out_of_stock_skus"`
}

type InventoryIntelligenceResult struct {
	Items   []InventoryIntelligenceRow   `json:"items"`
	Total   int                          `json:"total"`
	Summary InventoryIntelligenceSummary `json:"summary"`
}

const intelligenceCTE = `
WITH sales AS (
    SELECT oi.variant_id,
           SUM(CASE WHEN o.created_at >= now() - interval '90 days' THEN oi.quantity ELSE 0 END)::int AS sold_90d,
           MAX(o.created_at) AS last_sale_at
    FROM order_items oi
    JOIN orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
    WHERE oi.merchant_id = $1
      AND oi.variant_id IS NOT NULL
      AND UPPER(COALESCE(o.order_status, '')) NOT IN ('CANCELLED', 'IN_CANCEL', 'UNPAID')
    GROUP BY oi.variant_id
),
base AS (
    SELECT pv.id::text AS id,
           p.id::text AS product_id,
           p.internal_sku AS parent_sku,
           pv.sku,
           p.name AS product_name,
           COALESCE(NULLIF(pv.image_url, ''), NULLIF(p.image_url, ''), '') AS image_url,
           COALESCE(NULLIF(pv.variant_name, ''), NULLIF(pv.attributes->>'variation', ''), 'Default') AS variant,
           COALESCE(NULLIF(p.category, ''), 'General') AS category,
           COALESCE(NULLIF(p.brand, ''), '—') AS brand,
           COALESCE(w.id::text, '') AS warehouse_id,
           COALESCE(w.code, 'WH-UTAMA') AS warehouse,
           COALESCE(ib.on_hand, 0) AS on_hand,
           COALESCE(ib.reserved, 0) AS reserved_stock,
           COALESCE(ib.damaged, 0) AS damaged_stock,
           COALESCE(ib.quarantined, 0) AS quarantined_stock,
           COALESCE(ib.incoming, 0) AS incoming_stock,
           GREATEST(COALESCE(ib.safety_stock, 0), COALESCE(pv.safety_stock, 0)) AS safety_stock,
           GREATEST(0, COALESCE(ib.on_hand, 0) - COALESCE(ib.damaged, 0) - COALESCE(ib.quarantined, 0) - COALESCE(ib.reserved, 0) - GREATEST(COALESCE(ib.safety_stock, 0), COALESCE(pv.safety_stock, 0))) AS available_stock,
           COALESCE(pv.cost_price::float8, 0) AS cost_price,
           COALESCE(
               CASE WHEN (pv.attributes->>'selling_price') ~ '^[0-9]+(\.[0-9]+)?$' THEN (pv.attributes->>'selling_price')::float8 END,
               CASE WHEN (pv.attributes->>'original_price') ~ '^[0-9]+(\.[0-9]+)?$' THEN (pv.attributes->>'original_price')::float8 END,
               0
           ) AS selling_price,
           COALESCE(s.sold_90d, 0) AS sold_90d,
           CASE
               WHEN s.last_sale_at IS NOT NULL THEN GREATEST(0, EXTRACT(DAY FROM (now() - s.last_sale_at))::int)
               ELSE GREATEST(60, EXTRACT(DAY FROM (now() - pv.created_at))::int)
           END AS days_without_sale,
           pv.status AS var_status
    FROM product_variants pv
    JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
    LEFT JOIN inventory_balances ib ON ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id AND ib.seller_store_id IS NULL
    LEFT JOIN warehouses w ON w.id = ib.warehouse_id AND w.merchant_id = ib.merchant_id
    LEFT JOIN sales s ON s.variant_id = pv.id
    WHERE pv.merchant_id = $1
      AND p.status <> 'ARCHIVED'
      AND pv.status <> 'ARCHIVED'
      AND ($2 = '' OR w.id::text = $2 OR w.code = $2)
      AND (
          $3 = '%%'
          OR lower(pv.sku) LIKE $3
          OR lower(p.internal_sku) LIKE $3
          OR lower(p.name) LIKE $3
          OR lower(COALESCE(pv.variant_name, pv.attributes->>'variation', '')) LIKE $3
          OR lower(COALESCE(p.category, '')) LIKE $3
      )
      AND __STORE_SCOPE__
)`

func (s *StockStore) ListInventoryIntelligence(
	ctx context.Context,
	merchantID, search, warehouseID, filterMode string,
	limit, offset int,
) (InventoryIntelligenceResult, error) {
	if limit <= 0 || limit > 250 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	q := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
	wh := strings.TrimSpace(warehouseID)
	mode := strings.ToLower(strings.TrimSpace(filterMode))

	filterClause := "TRUE"
	orderClause := "available_stock DESC, sku ASC"
	switch mode {
	case "low_stock":
		filterClause = "available_stock <= safety_stock"
		orderClause = "available_stock ASC, sku ASC"
	case "dead_stock":
		filterClause = "days_without_sale >= 60 AND on_hand > 0"
		orderClause = "days_without_sale DESC, (on_hand * cost_price) DESC, sku ASC"
	case "active_velocity":
		filterClause = "sold_90d > 0"
		orderClause = "sold_90d DESC, sku ASC"
	// Row status filters; they match the Status each row is given below.
	case "status_active":
		filterClause = "var_status = 'ACTIVE' AND available_stock > 0 AND available_stock > safety_stock"
	case "status_low":
		filterClause = "var_status = 'ACTIVE' AND available_stock > 0 AND available_stock <= safety_stock"
	case "status_out":
		filterClause = "var_status = 'ACTIVE' AND available_stock <= 0"
	case "status_inactive":
		filterClause = "var_status <> 'ACTIVE'"
	}

	// $4 is the store scope (Seller Stores the request may see); the CTE filters SKUs by it.
	cte := strings.Replace(intelligenceCTE, "__STORE_SCOPE__", skuInStoreScopeSQL("pv.id", "pv.merchant_id", 4), 1)
	scope := storeScopeArg(ctx)

	var res InventoryIntelligenceResult
	err := s.pool.QueryRow(ctx, cte+`
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE available_stock <= safety_stock)::int,
		       COUNT(*) FILTER (WHERE days_without_sale >= 60 AND on_hand > 0)::int,
		       COUNT(*) FILTER (WHERE sold_90d > 0)::int,
		       COALESCE(SUM(on_hand * cost_price), 0)::float8,
		       COALESCE(SUM(available_stock * selling_price), 0)::float8,
		       COALESCE(SUM(damaged_stock * cost_price), 0)::float8,
		       COALESCE(SUM(CASE WHEN days_without_sale >= 60 AND on_hand > 0 THEN on_hand * cost_price ELSE 0 END), 0)::float8,
		       COALESCE(SUM(ROUND((sold_90d::numeric / 90.0) * 30.0)), 0)::int,
		       COUNT(*) FILTER (WHERE sold_90d > 0 AND ROUND((sold_90d::numeric / 90.0) * 45.0) - available_stock - incoming_stock > 0)::int,
		       COUNT(*) FILTER (WHERE `+filterClause+`)::int,
		       COALESCE(SUM(on_hand), 0)::int,
		       COALESCE(SUM(available_stock), 0)::int,
		       COALESCE(SUM(reserved_stock), 0)::int,
		       COALESCE(SUM(damaged_stock + quarantined_stock), 0)::int,
		       COUNT(*) FILTER (WHERE var_status = 'ACTIVE' AND available_stock <= 0)::int
		FROM base`,
		merchantID, wh, q, scope,
	).Scan(
		&res.Summary.TotalSKUs,
		&res.Summary.LowStockSKUs,
		&res.Summary.DeadStockSKUs,
		&res.Summary.ActiveVelocitySKUs,
		&res.Summary.TotalBookValue,
		&res.Summary.TotalRetailValue,
		&res.Summary.TotalDamagedValue,
		&res.Summary.DeadStockCapital,
		&res.Summary.Projected30dDemand,
		&res.Summary.ReorderSKUs,
		&res.Total,
		&res.Summary.TotalPhysical,
		&res.Summary.TotalAvailable,
		&res.Summary.TotalReserved,
		&res.Summary.TotalNonSellable,
		&res.Summary.OutOfStockSKUs,
	)
	if err != nil {
		return res, fmt.Errorf("query inventory intelligence summary: %w", err)
	}

	rows, err := s.pool.Query(ctx, cte+`
		SELECT id, product_id, parent_sku, sku, product_name, variant, category, brand,
		       warehouse_id, warehouse, on_hand, reserved_stock, damaged_stock, quarantined_stock,
		       incoming_stock, safety_stock, available_stock, cost_price, selling_price,
		       sold_90d, days_without_sale, var_status, image_url
		FROM base
		WHERE `+filterClause+`
		ORDER BY `+orderClause+`
		LIMIT $5 OFFSET $6`,
		merchantID, wh, q, scope, limit, offset,
	)
	if err != nil {
		return res, fmt.Errorf("query inventory intelligence rows: %w", err)
	}
	defer rows.Close()

	res.Items = make([]InventoryIntelligenceRow, 0, limit)
	for rows.Next() {
		var r InventoryIntelligenceRow
		var varStatus string
		if err := rows.Scan(
			&r.ID, &r.ProductID, &r.ParentSKU, &r.SKU, &r.ProductName, &r.Variant, &r.Category, &r.Brand,
			&r.WarehouseID, &r.Warehouse, &r.PhysicalStock, &r.ReservedStock, &r.DamagedStock, &r.QuarantinedStock,
			&r.IncomingStock, &r.SafetyStock, &r.AvailableStock, &r.CostPrice, &r.SellingPrice,
			&r.Sold90d, &r.DaysWithoutSale, &varStatus, &r.ImageURL,
		); err != nil {
			return res, fmt.Errorf("scan inventory intelligence row: %w", err)
		}
		if r.Sold90d > 0 {
			r.DailyVelocity = math.Round((float64(r.Sold90d)/90.0)*100) / 100
			if r.PhysicalStock > 0 {
				r.TurnoverRatio = math.Round((float64(r.Sold90d*4)/float64(r.PhysicalStock))*10) / 10
			}
		}
		switch {
		case varStatus != "ACTIVE":
			r.Status = "INACTIVE"
		case r.AvailableStock <= 0:
			r.Status = "OUT_OF_STOCK"
		case r.AvailableStock <= r.SafetyStock:
			r.Status = "LOW_STOCK"
		default:
			r.Status = "ACTIVE"
		}
		res.Items = append(res.Items, r)
	}
	_ = time.Now // keep time import if needed
	return res, rows.Err()
}

func (s *StockStore) ListInventoryIntelligenceAny(
	ctx context.Context,
	merchantID, search, warehouseID, filterMode string,
	limit, offset int,
) (any, error) {
	return s.ListInventoryIntelligence(ctx, merchantID, search, warehouseID, filterMode, limit, offset)
}
