package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
)

// attachUnifiedOrderDetails fills in every line of the listed orders (with
// the catalog image, the unit HPP and the stock left) and how each ships: carrier, package, logistics status
// and ship-by time. It is a function, not a store method, so the store type
// does not grow (archtest TestTypesStaySmall).
func attachUnifiedOrderDetails(ctx context.Context, pool *pgxpool.Pool, sellerID string, orders []channelintegration.UnifiedOrderView) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]string, len(orders))
	index := make(map[string]int, len(orders))
	for i := range orders {
		ids[i] = orders[i].ID
		index[orders[i].ID] = i
		orders[i].Items = []channelintegration.UnifiedOrderItem{}
	}

	rows, err := pool.Query(ctx, `
		SELECT o.id::text,
		       COALESCE(NULLIF(o.shipping_carrier, ''), o.raw_payload->>'shipping_carrier', ''),
		       COALESCE(o.raw_payload->'package_list'->0->>'package_number', ''),
		       COALESCE(o.raw_payload->'package_list'->0->>'logistics_status', ''),
		       o.ship_by_at,
		       COALESCE(NULLIF(o.cancel_reason, ''), NULLIF(o.raw_payload->>'buyer_cancel_reason', ''), NULLIF(o.raw_payload->>'cancel_reason', ''), ''),
		       COALESCE(NULLIF(o.cancelled_by, ''), NULLIF(o.raw_payload->>'cancel_by', ''), '')
		FROM commerce.orders o
		WHERE o.merchant_id = $1 AND o.id = ANY($2::uuid[])`, sellerID, ids)
	if err != nil {
		return fmt.Errorf("query order shipping: %w", err)
	}
	for rows.Next() {
		var id string
		var shipBy *time.Time
		var carrier, pkg, logistics, cancelReason, cancelledBy string
		if err := rows.Scan(&id, &carrier, &pkg, &logistics, &shipBy, &cancelReason, &cancelledBy); err != nil {
			rows.Close()
			return fmt.Errorf("scan order shipping: %w", err)
		}
		o := &orders[index[id]]
		o.Carrier, o.PackageNumber, o.LogisticsStatus = carrier, pkg, logistics
		if o.CanonicalStatus == "CANCELLED" || o.CanonicalStatus == "IN_CANCEL" {
			o.CancelReason, o.CancelledBy = cancelReason, cancelledBy
		}
		if shipBy != nil {
			o.ShipBy = shipBy.UTC().Format(time.RFC3339)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read order shipping: %w", err)
	}

	// Demand defaults of the merchant (lead time, safety stock policy).
	def := demandPolicy{LeadTimeDays: 14, SafetyMethod: "DAYS_OF_SUPPLY", DaysOfSupply: 7}
	_ = pool.QueryRow(ctx, `
		SELECT default_lead_time_days, default_safety_method, days_of_supply_safety, fixed_safety_units
		FROM inventory.demand_settings WHERE merchant_id = $1`, sellerID).
		Scan(&def.LeadTimeDays, &def.SafetyMethod, &def.DaysOfSupply, &def.FixedSafety)

	rows, err = pool.Query(ctx, `
		SELECT oi.order_id::text,
		       COALESCE(NULLIF(oi.internal_sku, ''), ''), COALESCE(oi.external_sku, ''),
		       COALESCE(oi.product_name, ''), COALESCE(oi.variation_name, ''), COALESCE(oi.quantity, 0),
		       COALESCE(oi.original_price, 0)::float8, COALESCE(oi.deal_price, 0)::float8,
		       COALESCE(NULLIF(pv.image_url, ''), NULLIF(p.image_url, ''), ''),
		       COALESCE(NULLIF(pv.cost_price, 0), NULLIF(d.last_purchase_cost, 0), 0)::float8,
		       st.available,
		       COALESCE(pv.reorder_point, 0), COALESCE(pv.safety_stock, 0),
		       fc.rate, cfg.lead_time_days, cfg.safety_method, cfg.days_of_supply_safety, cfg.fixed_safety_units
		FROM commerce.order_items oi
		LEFT JOIN inventory.product_variants pv ON pv.id = oi.variant_id AND pv.merchant_id = oi.merchant_id
		LEFT JOIN inventory.products p ON p.id = COALESCE(oi.product_id, pv.product_id) AND p.merchant_id = oi.merchant_id
		LEFT JOIN insight.dim_products d ON d.variant_id = oi.variant_id AND d.merchant_id = oi.merchant_id
		LEFT JOIN LATERAL (
			SELECT SUM(b.on_hand - b.reserved - COALESCE(b.damaged, 0) - COALESCE(b.quarantined, 0))::int AS available
			FROM inventory.inventory_balances b
			WHERE b.merchant_id = oi.merchant_id AND b.variant_id = oi.variant_id
		) st ON oi.variant_id IS NOT NULL
		LEFT JOIN LATERAL (
			-- Latest forecast of the variant, one horizon (30 days if stored),
			-- summed over stores, warehouses and marketplaces.
			SELECT SUM(s.daily_forecast_rate)::float8 AS rate
			FROM inventory.demand_forecast_snapshots s
			WHERE s.merchant_id = oi.merchant_id AND s.variant_id = oi.variant_id
			  AND (s.snapshot_date, s.horizon_days) = (
			      SELECT s2.snapshot_date, s2.horizon_days FROM inventory.demand_forecast_snapshots s2
			      WHERE s2.merchant_id = oi.merchant_id AND s2.variant_id = oi.variant_id
			      ORDER BY s2.snapshot_date DESC, (s2.horizon_days = 30) DESC, s2.horizon_days
			      LIMIT 1)
		) fc ON oi.variant_id IS NOT NULL
		LEFT JOIN LATERAL (
			SELECT c.lead_time_days, c.safety_method, c.days_of_supply_safety, c.fixed_safety_units
			FROM inventory.demand_sku_configs c
			WHERE c.merchant_id = oi.merchant_id AND c.variant_id = oi.variant_id
			ORDER BY (c.warehouse_id IS NULL) DESC
			LIMIT 1
		) cfg ON oi.variant_id IS NOT NULL
		WHERE oi.merchant_id = $1 AND oi.order_id = ANY($2::uuid[])
		ORDER BY oi.order_id, oi.created_at, oi.id`, sellerID, ids)
	if err != nil {
		return fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var it channelintegration.UnifiedOrderItem
		var variantROP, variantSafety int
		var rate *float64
		var cfgLead, cfgDays, cfgFixed *int
		var cfgMethod *string
		if err := rows.Scan(&id, &it.SKU, &it.ExternalSKU, &it.ProductName, &it.VariationName, &it.Quantity,
			&it.OriginalPrice, &it.DealPrice, &it.ImageURL, &it.UnitCost, &it.StockLeft,
			&variantROP, &variantSafety, &rate, &cfgLead, &cfgMethod, &cfgDays, &cfgFixed); err != nil {
			return fmt.Errorf("scan order item: %w", err)
		}
		pol := def
		pol.VariantROP, pol.VariantSafety = variantROP, variantSafety
		if cfgLead != nil && *cfgLead > 0 {
			pol.LeadTimeDays = *cfgLead
		}
		if cfgMethod != nil && *cfgMethod != "" {
			pol.SafetyMethod = *cfgMethod
		}
		if cfgDays != nil && *cfgDays > 0 {
			pol.DaysOfSupply = *cfgDays
		}
		if cfgFixed != nil {
			pol.FixedSafety = *cfgFixed
		}
		plan := computeReorderPlan(rate, pol)
		it.DailyDemand, it.SafetyStock, it.ReorderPoint, it.LeadTimeDays = plan.DailyDemand, plan.SafetyStock, plan.ReorderPoint, plan.LeadTimeDays
		if i, ok := index[id]; ok {
			orders[i].Items = append(orders[i].Items, it)
		}
	}
	return rows.Err()
}
