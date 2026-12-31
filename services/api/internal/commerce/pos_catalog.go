package commerce

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
)

// ============================================================================
// 2. Mini POS Catalog, Registers, Stores, Warehouses & Customers
// ============================================================================

func (m *Module) ListPosCatalog(ctx context.Context, sc Scope, warehouseID, search string) (PosCatalogResponse, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	out := PosCatalogResponse{
		Stores:     []StoreOption{},
		Warehouses: []WarehouseOption{},
		Registers:  []PosRegisterView{},
		Customers:  []CustomerOption{},
		Items:      []CatalogVariant{},
	}
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}

	stRows, err := m.pool.Query(ctx, `
		SELECT id::text, store_code, store_name, COALESCE(default_warehouse_id::text, '')
		FROM commerce.seller_stores
		WHERE seller_id = $1 AND status = 'ACTIVE'
		  AND (NOT $2::bool OR id = ANY($3::uuid[]))
		ORDER BY store_name ASC`, sc.MerchantID, filterStores, storeUUIDs)
	if err != nil {
		return out, fmt.Errorf("list commerce stores: %w", err)
	}
	for stRows.Next() {
		var st StoreOption
		if err := stRows.Scan(&st.ID, &st.StoreCode, &st.StoreName, &st.DefaultWarehouseID); err != nil {
			stRows.Close()
			return out, err
		}
		out.Stores = append(out.Stores, st)
	}
	stRows.Close()

	whs, err := m.activeWarehouses(ctx, sc.MerchantID)
	if err != nil {
		return out, fmt.Errorf("list commerce warehouses: %w", err)
	}
	for _, w := range whs {
		out.Warehouses = append(out.Warehouses, WarehouseOption{ID: w.ID, Code: w.Code, Name: w.Name})
	}

	// Auto-seed default POS register in commerce.pos_registers if merchant has none yet
	if len(out.Stores) > 0 {
		defStoreID := out.Stores[0].ID
		defWhID := out.Stores[0].DefaultWarehouseID
		if defWhID == "" && len(out.Warehouses) > 0 {
			defWhID = out.Warehouses[0].ID
		}
		_, _ = m.pool.Exec(ctx, `
			INSERT INTO commerce.pos_registers (
				merchant_id, seller_store_id, warehouse_id, register_code, register_name,
				sub_channel, default_payment_method, default_mdr_pct, auto_deduct_stock
			) VALUES (
				$1::uuid, NULLIF($2,'')::uuid, NULLIF($3,'')::uuid, 'POS-01', 'Kasir Utama (Mini POS)',
				'WALK_IN', 'CASH', 0, true
			) ON CONFLICT (merchant_id, register_code) DO NOTHING`,
			sc.MerchantID, defStoreID, defWhID)
	}

	regRows, err := m.pool.Query(ctx, `
		SELECT
			id::text, register_code, register_name,
			COALESCE(seller_store_id::text, ''), COALESCE(warehouse_id::text, ''),
			sub_channel, default_payment_method, default_mdr_pct::float8, auto_deduct_stock
		FROM commerce.pos_registers
		WHERE merchant_id = $1 AND is_active = true
		  AND (NOT $2::bool OR seller_store_id IS NULL OR seller_store_id = ANY($3::uuid[]))
		ORDER BY register_code ASC`, sc.MerchantID, filterStores, storeUUIDs)
	if err == nil {
		for regRows.Next() {
			var rg PosRegisterView
			if regRows.Scan(&rg.ID, &rg.RegisterCode, &rg.RegisterName, &rg.SellerStoreID, &rg.WarehouseID,
				&rg.SubChannel, &rg.DefaultPaymentMethod, &rg.DefaultMDRPct, &rg.AutoDeductStock) == nil {
				out.Registers = append(out.Registers, rg)
			}
		}
		regRows.Close()
	}

	custRows, err := m.pool.Query(ctx, `
		SELECT id::text, customer_code, name, phone, city, segment, total_orders, total_spent::float8
		FROM commerce.customers
		WHERE merchant_id = $1
		  AND (NOT $2::bool OR seller_store_id IS NULL OR seller_store_id = ANY($3::uuid[]))
		ORDER BY last_order_at DESC NULLS LAST, name ASC
		LIMIT 50`, sc.MerchantID, filterStores, storeUUIDs)
	if err == nil {
		for custRows.Next() {
			var c CustomerOption
			if custRows.Scan(&c.ID, &c.Code, &c.Name, &c.Phone, &c.City, &c.Segment, &c.TotalOrders, &c.TotalSpent) == nil {
				out.Customers = append(out.Customers, c)
			}
		}
		custRows.Close()
	}

	whFilter := strings.TrimSpace(warehouseID)
	if whFilter != "" {
		// Resolve through the Inventory contract (ID or code); unknown -> no warehouse filter.
		resolvedWH := ""
		if m.warehouses != nil {
			if wh, ok, err := m.warehouses.ResolveWarehouse(ctx, sc.MerchantID, whFilter); err == nil && ok {
				resolvedWH = wh.ID
			}
		}
		whFilter = resolvedWH
	}

	q := "%"
	if s := strings.TrimSpace(search); s != "" {
		q = "%" + s + "%"
	}

	// Pick the page first (filter + stock sort only), then resolve price, cost and image for those
	// 250 rows. Running the lateral lookups for every variant took ~30s on a 10k-variant merchant.
	rows, err := m.pool.Query(ctx, `
		WITH page AS (
			SELECT
				pv.id, pv.product_id, pv.merchant_id, pv.sku,
				pv.variant_name, pv.attributes, pv.selling_price, pv.cost_price, pv.image_url AS pv_image_url,
				p.name AS p_name, p.category AS p_category, p.image_url AS p_image_url,
				COALESCE(bal.on_hand_qty, 0)::int AS on_hand_qty,
				COALESCE(bal.avail_qty, 0)::int AS avail_qty
			FROM inventory.product_variants pv
			JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
			LEFT JOIN LATERAL (
				SELECT
					SUM(b.on_hand)::int AS on_hand_qty,
					SUM(GREATEST(0, b.on_hand - b.damaged - COALESCE(b.quarantined, 0) - COALESCE(b.locked, 0) - b.reserved))::int AS avail_qty
				FROM inventory.inventory_balances b
				WHERE b.merchant_id = pv.merchant_id
				  AND b.variant_id = pv.id
				  AND b.seller_store_id IS NULL
				  AND ($2 = '' OR b.warehouse_id = $2::uuid)
			) bal ON true
			WHERE pv.merchant_id = $1
			  AND pv.status <> 'ARCHIVED'
			  AND p.status <> 'ARCHIVED'
			  AND ($3 = '%' OR pv.sku ILIKE $3 OR p.name ILIKE $3 OR COALESCE(pv.variant_name, '') ILIKE $3)
			  -- Store scope: only variants listed on a channel account of the selected/allowed store(s).
			  AND (NOT $4::bool OR EXISTS (
				SELECT 1
				FROM inventory.channel_product_mappings m
				JOIN commerce.channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
				WHERE m.merchant_id = pv.merchant_id
				  AND m.variant_id = pv.id
				  AND ca.seller_store_id = ANY($5::uuid[])
			  ))
			ORDER BY COALESCE(bal.avail_qty, 0) DESC, p.name ASC, pv.sku ASC
			LIMIT 250
		)
		SELECT
			pg.id::text,
			pg.product_id::text,
			pg.sku,
			COALESCE(pg.p_name, pg.sku) AS prod_name,
			COALESCE(NULLIF(pg.variant_name, ''), pg.attributes->>'variation', 'Default') AS var_name,
			COALESCE(pg.p_category, 'General') AS cat_name,
			COALESCE(
				NULLIF(pg.selling_price, 0),
				NULLIF((CASE WHEN COALESCE(pg.attributes->>'selling_price', '') ~ '^[0-9]+(\.[0-9]+)?$' THEN (pg.attributes->>'selling_price')::numeric ELSE 0 END), 0),
				recent_deal.deal_price,
				0
			)::float8 AS sell_price,
			COALESCE(NULLIF(pg.cost_price, 0), pc.cogs, 0)::float8 AS cost_price,
			pg.on_hand_qty,
			pg.avail_qty,
			COALESCE(
				NULLIF(pg.pv_image_url, ''),
				NULLIF(pg.p_image_url, ''),
				NULLIF(img.image_url, ''),
				NULLIF(cp.image_url, ''),
				''
			) AS image_url
		FROM page pg
		LEFT JOIN LATERAL (
			SELECT pi.image_url
			FROM inventory.product_images pi
			WHERE pi.merchant_id = pg.merchant_id
			  AND pi.product_id = pg.product_id
			  AND COALESCE(pi.image_url, '') <> ''
			ORDER BY pi.is_primary DESC, pi.sort_order ASC
			LIMIT 1
		) img ON true
		LEFT JOIN LATERAL (
			SELECT cp_row.image_url
			FROM inventory.channel_products cp_row
			WHERE cp_row.merchant_id = pg.merchant_id
			  AND cp_row.master_product_id = pg.product_id
			  AND COALESCE(cp_row.image_url, '') <> ''
			LIMIT 1
		) cp ON true
		LEFT JOIN LATERAL (
			SELECT d.deal_price
			FROM (
				(SELECT oi.deal_price::float8 AS deal_price, oi.created_at
				 FROM commerce.order_items oi
				 WHERE oi.merchant_id = pg.merchant_id AND oi.variant_id = pg.id AND oi.deal_price > 0
				 ORDER BY oi.created_at DESC
				 LIMIT 1)
				UNION ALL
				(SELECT oi.deal_price::float8, oi.created_at
				 FROM commerce.order_items oi
				 WHERE oi.merchant_id = pg.merchant_id AND oi.internal_sku = pg.sku AND oi.deal_price > 0
				 ORDER BY oi.created_at DESC
				 LIMIT 1)
			) d
			ORDER BY d.created_at DESC
			LIMIT 1
		) recent_deal ON true
		LEFT JOIN LATERAL (
			-- Each OR arm matches its own index (merchant+variant where cogs > 0, merchant+variation_sku).
			SELECT pc_row.cogs::float8 AS cogs
			FROM insight.product_cost pc_row
			WHERE pc_row.merchant_id = pg.merchant_id
			  AND ((pc_row.variant_id = pg.id AND pc_row.cogs > 0) OR pc_row.variation_sku = pg.sku)
			ORDER BY (pc_row.variant_id = pg.id) DESC NULLS LAST
			LIMIT 1
		) pc ON true
		ORDER BY pg.avail_qty DESC, pg.p_name ASC, pg.sku ASC`, sc.MerchantID, whFilter, q, filterStores, storeUUIDs)
	if err != nil {
		return out, fmt.Errorf("list commerce catalog variants: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var it CatalogVariant
		if err := rows.Scan(
			&it.VariantID, &it.ProductID, &it.SKU, &it.ProductName, &it.VariantName,
			&it.Category, &it.SellingPrice, &it.CostPrice, &it.OnHandQty, &it.AvailableQty,
			&it.ImageURL,
		); err != nil {
			return out, err
		}
		out.Items = append(out.Items, it)
	}
	return out, rows.Err()
}
