package growth

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"
)

func (m *Module) querySalesByStore(
	ctx context.Context,
	merchantID, fA, tA, fB, tB string,
	daysA, daysB int,
	allowedUUIDs []string,
	filterByUUIDs bool,
) ([]StoreComparisonRow, periodTotals, periodTotals, error) {
	rows, err := m.pool.Query(ctx, `
		WITH scoped_orders AS (
			SELECT
				o.id,
				o.seller_store_id,
				o.sales_channel_id,
				o.order_status,
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date AS local_date,
				CASE
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date THEN 'A'
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date THEN 'B'
					ELSE ''
				END AS period_tag
			FROM commerce.orders o
			WHERE o.merchant_id = $1
			  AND (NOT $6::bool OR o.seller_store_id = ANY($7::uuid[]))
			  AND (
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
				OR (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date
			  )
		),
		item_sums AS (
			SELECT
				oi.order_id,
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0) - COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_sales
			FROM commerce.order_items oi
			JOIN scoped_orders so ON so.id = oi.order_id
			WHERE oi.merchant_id = $1
			  AND so.order_status NOT IN ('CANCELLED', 'UNPAID')
			GROUP BY oi.order_id
		),
		store_agg AS (
			SELECT
				so.seller_store_id,
				COALESCE(MAX(sc.code), 'SHOPEE') AS platform,
				COUNT(*) FILTER (WHERE so.period_tag = 'A' AND so.order_status NOT IN ('CANCELLED', 'UNPAID'))::int AS orders_a,
				COUNT(*) FILTER (WHERE so.period_tag = 'B' AND so.order_status NOT IN ('CANCELLED', 'UNPAID'))::int AS orders_b,
				COUNT(*) FILTER (WHERE so.period_tag = 'A' AND so.order_status = 'CANCELLED')::int AS cancelled_a,
				COUNT(*) FILTER (WHERE so.period_tag = 'B' AND so.order_status = 'CANCELLED')::int AS cancelled_b,
				COALESCE(SUM(COALESCE(isum.item_sales, 0)) FILTER (WHERE so.period_tag = 'A' AND so.order_status NOT IN ('CANCELLED', 'UNPAID')), 0)::float8 AS item_sales_a,
				COALESCE(SUM(COALESCE(isum.item_sales, 0)) FILTER (WHERE so.period_tag = 'B' AND so.order_status NOT IN ('CANCELLED', 'UNPAID')), 0)::float8 AS item_sales_b,
				COALESCE(SUM(COALESCE(mfd.refund_amount, 0)) FILTER (WHERE so.period_tag = 'A' AND so.order_status NOT IN ('CANCELLED', 'UNPAID')), 0)::float8 AS refunds_a,
				COALESCE(SUM(COALESCE(mfd.refund_amount, 0)) FILTER (WHERE so.period_tag = 'B' AND so.order_status NOT IN ('CANCELLED', 'UNPAID')), 0)::float8 AS refunds_b
			FROM scoped_orders so
			LEFT JOIN commerce.sales_channels sc ON sc.id = so.sales_channel_id
			LEFT JOIN item_sums isum ON isum.order_id = so.id
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = so.id AND mfd.merchant_id = $1
			WHERE so.period_tag <> ''
			GROUP BY so.seller_store_id
		)
		SELECT
			COALESCE(sa.seller_store_id::text, ''),
			COALESCE(NULLIF(ss.store_name, ''), ss.store_code, 'No Store'),
			COALESCE(ss.store_code, ''),
			sa.platform,
			sa.orders_a, sa.orders_b,
			sa.cancelled_a, sa.cancelled_b,
			sa.item_sales_a, sa.item_sales_b,
			sa.refunds_a, sa.refunds_b
		FROM store_agg sa
		LEFT JOIN commerce.seller_stores ss ON ss.id = sa.seller_store_id AND ss.seller_id = $1`,
		merchantID, fA, tA, fB, tB, filterByUUIDs, allowedUUIDs)
	if err != nil {
		return nil, periodTotals{}, periodTotals{}, fmt.Errorf("sales by store: %w", err)
	}
	defer rows.Close()

	var out []StoreComparisonRow
	var sumA, sumB periodTotals
	var totalDropOnly float64

	for rows.Next() {
		var r StoreComparisonRow
		var oA, oB, cA, cB int
		var iA, iB, rA, rB float64
		if err := rows.Scan(
			&r.SellerStoreID, &r.StoreName, &r.StoreCode, &r.Platform,
			&oA, &oB, &cA, &cB, &iA, &iB, &rA, &rB,
		); err != nil {
			return nil, periodTotals{}, periodTotals{}, fmt.Errorf("scan store row: %w", err)
		}
		sumA.validOrders += oA
		sumA.cancelledOrders += cA
		sumA.itemSales += iA
		sumA.refunds += rA

		sumB.validOrders += oB
		sumB.cancelledOrders += cB
		sumB.itemSales += iB
		sumB.refunds += rB

		r.OrdersA = oA
		r.OrdersB = oB
		r.NetSalesA = math.Round(iA - rA)
		r.NetSalesB = math.Round(iB - rB)
		r.NetSalesDelta = math.Round(r.NetSalesB - r.NetSalesA)
		r.NetSalesDeltaPct = pctDelta(r.NetSalesA, r.NetSalesB)
		if daysA > 0 {
			r.SalesPerDayA = math.Round(r.NetSalesA / float64(daysA))
		}
		if daysB > 0 {
			r.SalesPerDayB = math.Round(r.NetSalesB / float64(daysB))
		}
		r.SalesPerDayDeltaPct = pctDelta(r.SalesPerDayA, r.SalesPerDayB)
		if oA > 0 {
			r.AOVA = math.Round(r.NetSalesA / float64(oA))
		}
		if oB > 0 {
			r.AOVB = math.Round(r.NetSalesB / float64(oB))
		}
		if r.NetSalesDelta < 0 {
			totalDropOnly += -r.NetSalesDelta
		}
		out = append(out, r)
	}

	for i := range out {
		if totalDropOnly > 0 && out[i].NetSalesDelta < 0 {
			out[i].ShareOfDropPct = math.Round(((-out[i].NetSalesDelta)/totalDropOnly)*1000) / 10
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return math.Abs(out[i].NetSalesDelta) > math.Abs(out[j].NetSalesDelta)
	})
	return out, sumA, sumB, nil
}

type dailySalesAd struct {
	netSales  float64
	orders    int
	adSpend   float64
	adRevenue float64
}

func (m *Module) queryDailySalesAndAds(
	ctx context.Context,
	merchantID, fA, tA, fB, tB string,
	allowedUUIDs []string,
	filterByUUIDs bool,
) (map[string]dailySalesAd, map[string]dailySalesAd, error) {
	mapA := map[string]dailySalesAd{}
	mapB := map[string]dailySalesAd{}

	rows, err := m.pool.Query(ctx, `
		WITH scoped_orders AS (
			SELECT
				o.id,
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date AS local_date,
				CASE
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date THEN 'A'
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date THEN 'B'
					ELSE ''
				END AS period_tag
			FROM commerce.orders o
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (NOT $6::bool OR o.seller_store_id = ANY($7::uuid[]))
			  AND (
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
				OR (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date
			  )
		),
		item_sums AS (
			SELECT
				oi.order_id,
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0) - COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_sales
			FROM commerce.order_items oi
			JOIN scoped_orders so ON so.id = oi.order_id
			WHERE oi.merchant_id = $1
			GROUP BY oi.order_id
		)
		SELECT
			so.period_tag,
			so.local_date::text,
			COUNT(*)::int,
			COALESCE(SUM(COALESCE(isum.item_sales, 0) - COALESCE(mfd.refund_amount, 0)), 0)::float8
		FROM scoped_orders so
		LEFT JOIN item_sums isum ON isum.order_id = so.id
		LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = so.id AND mfd.merchant_id = $1
		WHERE so.period_tag <> ''
		GROUP BY so.period_tag, so.local_date`,
		merchantID, fA, tA, fB, tB, filterByUUIDs, allowedUUIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("daily sales: %w", err)
	}
	for rows.Next() {
		var tag, dt string
		var ord int
		var net float64
		if rows.Scan(&tag, &dt, &ord, &net) == nil {
			target := mapA
			if tag == "B" {
				target = mapB
			}
			cur := target[dt]
			cur.orders = ord
			cur.netSales = math.Round(net)
			target[dt] = cur
		}
	}
	rows.Close()

	adRows, err := m.pool.Query(ctx, `
		SELECT
			CASE
				WHEN d.date BETWEEN $2::date AND $3::date THEN 'A'
				WHEN d.date BETWEEN $4::date AND $5::date THEN 'B'
				ELSE ''
			END AS period_tag,
			d.date::text,
			COALESCE(SUM(d.expense), 0)::float8,
			COALESCE(SUM(d.broad_gmv), 0)::float8
		FROM insight.ads_daily d
		JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND (NOT $6::bool OR ca.seller_store_id = ANY($7::uuid[]))
		  AND (d.date BETWEEN $2::date AND $3::date OR d.date BETWEEN $4::date AND $5::date)
		GROUP BY 1, d.date`,
		merchantID, fA, tA, fB, tB, filterByUUIDs, allowedUUIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("daily ads: %w", err)
	}
	for adRows.Next() {
		var tag, dt string
		var spend, gmv float64
		if adRows.Scan(&tag, &dt, &spend, &gmv) == nil && tag != "" {
			target := mapA
			if tag == "B" {
				target = mapB
			}
			cur := target[dt]
			cur.adSpend = math.Round(spend)
			cur.adRevenue = math.Round(gmv)
			target[dt] = cur
		}
	}
	adRows.Close()

	return mapA, mapB, nil
}

func alignDailyComparison(startA time.Time, daysA int, mapA map[string]dailySalesAd, startB time.Time, daysB int, mapB map[string]dailySalesAd) []DailyComparisonPoint {
	maxDays := max(daysA, daysB)
	out := make([]DailyComparisonPoint, 0, maxDays)
	for i := 0; i < maxDays; i++ {
		pt := DailyComparisonPoint{DayIndex: i + 1}
		if i < daysA {
			dt := startA.AddDate(0, 0, i).Format("2006-01-02")
			pt.DateA = dt
			if v, ok := mapA[dt]; ok {
				pt.NetSalesA = v.netSales
				pt.OrdersA = v.orders
				pt.AdSpendA = v.adSpend
				pt.AdRevenueA = v.adRevenue
			}
		}
		if i < daysB {
			dt := startB.AddDate(0, 0, i).Format("2006-01-02")
			pt.DateB = dt
			if v, ok := mapB[dt]; ok {
				pt.NetSalesB = v.netSales
				pt.OrdersB = v.orders
				pt.AdSpendB = v.adSpend
				pt.AdRevenueB = v.adRevenue
			}
		}
		out = append(out, pt)
	}
	return out
}

type skuComparisonBundle struct {
	topDropping        []SKUComparisonRow
	stockoutSKUs       []SKUComparisonRow
	topGrowing         []SKUComparisonRow
	stockoutDropTotal  float64
	lowStockDropTotal  float64
	demandDropTotal    float64
	stockoutSKUCount   int
	demandDropSKUCount int
}

func (m *Module) querySKUComparison(
	ctx context.Context,
	merchantID, fA, tA, fB, tB string,
	allowedUUIDs []string,
	filterByUUIDs bool,
) (skuComparisonBundle, error) {
	rows, err := m.pool.Query(ctx, `
		WITH scoped_orders AS (
			SELECT
				o.id,
				CASE
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date THEN 'A'
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date THEN 'B'
					ELSE ''
				END AS period_tag,
				(
					COALESCE(mfd.commission_fee, 0)
					+ COALESCE(mfd.service_fee, 0)
					+ COALESCE(mfd.seller_transaction_fee, 0)
					+ COALESCE(mfd.processing_fee, 0)
					+ COALESCE(mfd.tax_withheld, 0)
					+ COALESCE(mfd.affiliate_fee, 0)
					+ COALESCE(mfd.shipping_program_fee, 0)
					+ COALESCE(mfd.other_charges, 0)
					+ GREATEST(0, COALESCE(mfd.shipping_fee, 0) - COALESCE(mfd.shipping_rebate, 0))
					+ COALESCE(mfd.reverse_shipping_fee, 0)
					+ CASE WHEN mfd.processing_fee IS NULL THEN 0 ELSE COALESCE(mfd.voucher_from_seller, 0) END
					+ COALESCE(mfd.refund_amount, 0)
				)::float8 AS order_fees
			FROM commerce.orders o
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (NOT $6::bool OR o.seller_store_id = ANY($7::uuid[]))
			  AND (
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
				OR (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date
			  )
		),
		scoped_items AS (
			SELECT
				so.period_tag,
				COALESCE(NULLIF(oi.internal_sku, ''), NULLIF(oi.external_sku, ''), 'TANPA-SKU') AS sku_key,
				COALESCE(NULLIF(oi.product_name, ''), '') AS product_name,
				COALESCE(NULLIF(oi.variation_name, ''), '') AS variation_name,
				COALESCE(oi.product_id, pv.product_id) AS product_id,
				oi.quantity,
				(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0) - COALESCE(oi.seller_discount, 0))::float8 AS line_sales,
				(oi.quantity * COALESCE(pv.cost_price, 0))::float8 AS line_cogs,
				so.order_fees,
				SUM(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0) - COALESCE(oi.seller_discount, 0)) OVER (PARTITION BY so.id)::float8 AS ord_sales
			FROM scoped_orders so
			JOIN commerce.order_items oi ON oi.order_id = so.id AND oi.merchant_id = $1
			LEFT JOIN inventory.product_variants pv ON pv.merchant_id = $1 AND (pv.id = oi.variant_id OR (oi.variant_id IS NULL AND pv.sku = oi.internal_sku))
			WHERE so.period_tag <> ''
		),
		sku_agg AS (
			SELECT
				sku_key,
				MAX(product_name) AS product_name,
				MAX(variation_name) AS variation_name,
				(ARRAY_AGG(product_id) FILTER (WHERE product_id IS NOT NULL))[1] AS product_id,
				COALESCE(SUM(quantity) FILTER (WHERE period_tag = 'A'), 0)::int AS qty_a,
				COALESCE(SUM(quantity) FILTER (WHERE period_tag = 'B'), 0)::int AS qty_b,
				COALESCE(SUM(line_sales) FILTER (WHERE period_tag = 'A'), 0)::float8 AS sales_a,
				COALESCE(SUM(line_sales) FILTER (WHERE period_tag = 'B'), 0)::float8 AS sales_b,
				COALESCE(SUM(line_cogs) FILTER (WHERE period_tag = 'A'), 0)::float8 AS cogs_a,
				COALESCE(SUM(line_cogs) FILTER (WHERE period_tag = 'B'), 0)::float8 AS cogs_b,
				COALESCE(SUM(CASE WHEN ord_sales > 0 THEN order_fees * (line_sales / ord_sales) ELSE 0 END) FILTER (WHERE period_tag = 'A'), 0)::float8 AS mkt_fees_a,
				COALESCE(SUM(CASE WHEN ord_sales > 0 THEN order_fees * (line_sales / ord_sales) ELSE 0 END) FILTER (WHERE period_tag = 'B'), 0)::float8 AS mkt_fees_b
			FROM scoped_items
			GROUP BY sku_key
		),
		camp_prod_map AS (
			SELECT DISTINCT
				cpm.channel_account_id,
				c.campaign_id,
				pv.product_id
			FROM insight.ads_campaigns c
			JOIN inventory.channel_product_mappings cpm
			  ON cpm.merchant_id = c.merchant_id
			 AND cpm.channel_account_id = c.channel_account_id
			 AND c.item_ids IS NOT NULL
			 AND cardinality(c.item_ids) > 0
			 AND cpm.external_product_id = c.item_ids[1]::text
			JOIN inventory.product_variants pv
			  ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
			WHERE c.merchant_id = $1
		),
		prod_ads AS (
			SELECT
				m.product_id,
				COALESCE(SUM(d.expense) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::float8 AS spend_a,
				COALESCE(SUM(d.expense) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::float8 AS spend_b,
				COALESCE(SUM(d.broad_gmv) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::float8 AS gmv_a,
				COALESCE(SUM(d.broad_gmv) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::float8 AS gmv_b,
				COALESCE(SUM(d.impressions) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::bigint AS impr_a,
				COALESCE(SUM(d.impressions) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::bigint AS impr_b,
				COALESCE(SUM(d.clicks) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::bigint AS clicks_a,
				COALESCE(SUM(d.clicks) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::bigint AS clicks_b,
				COALESCE(SUM(d.broad_orders) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::bigint AS ord_a,
				COALESCE(SUM(d.broad_orders) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::bigint AS ord_b
			FROM insight.ads_campaign_daily d
			JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			JOIN camp_prod_map m ON m.channel_account_id = d.channel_account_id AND m.campaign_id = d.campaign_id
			WHERE d.merchant_id = $1
			  AND (NOT $6::bool OR ca.seller_store_id = ANY($7::uuid[]))
			  AND (d.date BETWEEN $2::date AND $3::date OR d.date BETWEEN $4::date AND $5::date)
			GROUP BY m.product_id
		),
		variant_stock AS (
			SELECT
				pv.sku AS sku_key,
				COALESCE(SUM(ib.on_hand), 0)::int AS on_hand,
				COALESCE(SUM(GREATEST(ib.on_hand - ib.reserved - ib.locked, 0)), 0)::int AS avail
			FROM inventory.product_variants pv
			LEFT JOIN inventory.inventory_balances ib ON ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id
			WHERE pv.merchant_id = $1
			GROUP BY pv.sku
		),
		channel_stock AS (
			SELECT
				pv.sku AS sku_key,
				COALESCE(MAX(cis.channel_reported_qty), -1)::int AS shopee_qty
			FROM inventory.channel_product_mappings cpm
			JOIN inventory.product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
			LEFT JOIN inventory.channel_inventory_snapshots cis ON cis.mapping_id = cpm.id AND cis.merchant_id = cpm.merchant_id
			WHERE cpm.merchant_id = $1
			GROUP BY pv.sku
		)
		SELECT
			sa.sku_key,
			sa.product_name,
			sa.variation_name,
			sa.qty_a, sa.qty_b,
			sa.sales_a, sa.sales_b,
			sa.cogs_a, sa.cogs_b,
			sa.mkt_fees_a, sa.mkt_fees_b,
			COALESCE(CASE WHEN sa.product_id IS NOT NULL THEN SUM(sa.sales_a) OVER (PARTITION BY sa.product_id) ELSE sa.sales_a END, 0)::float8 AS prod_sales_a,
			COALESCE(CASE WHEN sa.product_id IS NOT NULL THEN SUM(sa.sales_b) OVER (PARTITION BY sa.product_id) ELSE sa.sales_b END, 0)::float8 AS prod_sales_b,
			COALESCE(pa.spend_a, 0)::float8, COALESCE(pa.spend_b, 0)::float8,
			COALESCE(pa.gmv_a, 0)::float8, COALESCE(pa.gmv_b, 0)::float8,
			COALESCE(pa.impr_a, 0)::bigint, COALESCE(pa.impr_b, 0)::bigint,
			COALESCE(pa.clicks_a, 0)::bigint, COALESCE(pa.clicks_b, 0)::bigint,
			COALESCE(pa.ord_a, 0)::bigint, COALESCE(pa.ord_b, 0)::bigint,
			COALESCE(vs.on_hand, 0)::int,
			COALESCE(vs.avail, 0)::int,
			COALESCE(cs.shopee_qty, -1)::int
		FROM sku_agg sa
		LEFT JOIN prod_ads pa ON pa.product_id = sa.product_id
		LEFT JOIN variant_stock vs ON vs.sku_key = sa.sku_key
		LEFT JOIN channel_stock cs ON cs.sku_key = sa.sku_key`,
		merchantID, fA, tA, fB, tB, filterByUUIDs, allowedUUIDs)
	if err != nil {
		return skuComparisonBundle{}, fmt.Errorf("sku comparison: %w", err)
	}
	defer rows.Close()

	var drops, stockouts, grows []SKUComparisonRow
	var res skuComparisonBundle

	for rows.Next() {
		var r SKUComparisonRow
		var prodSalesA, prodSalesB float64
		if err := rows.Scan(
			&r.SKU, &r.ProductName, &r.VariationName,
			&r.QtyA, &r.QtyB,
			&r.SalesA, &r.SalesB,
			&r.COGSA, &r.COGSB,
			&r.MktFeesA, &r.MktFeesB,
			&prodSalesA, &prodSalesB,
			&r.AdSpendA, &r.AdSpendB,
			&r.AdGMVA, &r.AdGMVB,
			&r.AdImpressionsA, &r.AdImpressionsB,
			&r.AdClicksA, &r.AdClicksB,
			&r.AdOrdersA, &r.AdOrdersB,
			&r.OnHandStock, &r.AvailableStock, &r.ShopeeReportedQty,
		); err != nil {
			return skuComparisonBundle{}, fmt.Errorf("scan sku row: %w", err)
		}
		allocAdA := 0.0
		if r.AdSpendA > 0 && prodSalesA > 0 {
			allocAdA = r.AdSpendA * (r.SalesA / prodSalesA) * 1.11
		}
		allocAdB := 0.0
		if r.AdSpendB > 0 && prodSalesB > 0 {
			allocAdB = r.AdSpendB * (r.SalesB / prodSalesB) * 1.11
		}

		r.SalesA = math.Round(r.SalesA)
		r.SalesB = math.Round(r.SalesB)
		r.COGSA = math.Round(r.COGSA)
		r.COGSB = math.Round(r.COGSB)
		r.MktFeesA = math.Round(r.MktFeesA)
		r.MktFeesB = math.Round(r.MktFeesB)
		r.ProfitA = math.Round(r.SalesA - r.COGSA - r.MktFeesA - allocAdA)
		r.ProfitB = math.Round(r.SalesB - r.COGSB - r.MktFeesB - allocAdB)
		r.ProfitDelta = math.Round(r.ProfitB - r.ProfitA)
		if r.SalesA > 0 {
			r.ProfitMarginA = math.Round((r.ProfitA/r.SalesA)*1000) / 10
		}
		if r.SalesB > 0 {
			r.ProfitMarginB = math.Round((r.ProfitB/r.SalesB)*1000) / 10
		}
		r.AdSpendA = math.Round(r.AdSpendA)
		r.AdSpendB = math.Round(r.AdSpendB)
		r.AdGMVA = math.Round(r.AdGMVA)
		r.AdGMVB = math.Round(r.AdGMVB)
		r.QtyDelta = r.QtyB - r.QtyA
		r.SalesDelta = math.Round(r.SalesB - r.SalesA)
		r.SalesDeltaPct = pctDelta(r.SalesA, r.SalesB)
		if r.QtyA > 0 {
			r.AvgPriceA = math.Round(r.SalesA / float64(r.QtyA))
		}
		if r.QtyB > 0 {
			r.AvgPriceB = math.Round(r.SalesB / float64(r.QtyB))
		}
		if r.AvgPriceA > 0 && r.AvgPriceB > 0 {
			r.AvgPriceDeltaPct = pctDelta(r.AvgPriceA, r.AvgPriceB)
		}
		if r.AdSpendA > 0 {
			r.AdROASA = math.Round((r.AdGMVA/r.AdSpendA)*100) / 100
		}
		if r.AdSpendB > 0 {
			r.AdROASB = math.Round((r.AdGMVB/r.AdSpendB)*100) / 100
		}
		if r.AdImpressionsA > 0 {
			r.AdCTRA = math.Round((float64(r.AdClicksA)/float64(r.AdImpressionsA))*10000) / 100
		}
		if r.AdImpressionsB > 0 {
			r.AdCTRB = math.Round((float64(r.AdClicksB)/float64(r.AdImpressionsB))*10000) / 100
		}
		if r.AdClicksA > 0 {
			r.AdConvRateA = math.Round((float64(r.AdOrdersA)/float64(r.AdClicksA))*10000) / 100
		}
		if r.AdClicksB > 0 {
			r.AdConvRateB = math.Round((float64(r.AdOrdersB)/float64(r.AdClicksB))*10000) / 100
		}

		if r.SalesDelta < 0 {
			switch {
			case r.AvailableStock <= 0:
				r.DriverTag = "STOK_HABIS"
				r.DiagnosisReason = "Stok gudang habis (available = 0)"
				res.stockoutDropTotal += -r.SalesDelta
				res.stockoutSKUCount++
				stockouts = append(stockouts, r)
			case r.AvailableStock <= 5:
				r.DriverTag = "STOK_MENIPIS"
				r.DiagnosisReason = fmt.Sprintf("Stok menipis (%d pcs tersisa)", r.AvailableStock)
				res.lowStockDropTotal += -r.SalesDelta
			case r.AdSpendA > 0 && (r.AdSpendB <= r.AdSpendA*0.7 || r.AdClicksB <= int64(float64(r.AdClicksA)*0.7)):
				r.DriverTag = "IKLAN_TURUN"
				r.DiagnosisReason = fmt.Sprintf("Spend iklan %+.0f%% & klik %+.0f%%", pctDelta(r.AdSpendA, r.AdSpendB), pctDelta(float64(r.AdClicksA), float64(r.AdClicksB)))
				res.demandDropTotal += -r.SalesDelta
				res.demandDropSKUCount++
			case r.AdConvRateA > 0 && r.AdClicksB > 0 && r.AdConvRateB <= r.AdConvRateA*0.75:
				r.DriverTag = "KONVERSI_TURUN"
				r.DiagnosisReason = fmt.Sprintf("Konversi klik turun %.2f%% → %.2f%%", r.AdConvRateA, r.AdConvRateB)
				res.demandDropTotal += -r.SalesDelta
				res.demandDropSKUCount++
			case r.AvgPriceDeltaPct >= 10:
				r.DriverTag = "HARGA_NAIK"
				r.DiagnosisReason = fmt.Sprintf("Harga rata-rata naik %+.1f%%", r.AvgPriceDeltaPct)
				res.demandDropTotal += -r.SalesDelta
				res.demandDropSKUCount++
			default:
				r.DriverTag = "TURUN_PERMINTAAN"
				r.DiagnosisReason = "Stok aman, permintaan/organik menurun"
				res.demandDropTotal += -r.SalesDelta
				res.demandDropSKUCount++
			}
			drops = append(drops, r)
		} else if r.SalesDelta > 0 {
			r.DriverTag = "NAIK"
			if r.AdGMVB > r.AdGMVA && r.AdSpendB > 0 {
				r.DiagnosisReason = fmt.Sprintf("Iklan & volume naik (%+d pcs)", r.QtyDelta)
			} else {
				r.DiagnosisReason = fmt.Sprintf("Volume naik %+d pcs", r.QtyDelta)
			}
			grows = append(grows, r)
		}
	}

	sort.Slice(drops, func(i, j int) bool { return drops[i].SalesDelta < drops[j].SalesDelta })
	sort.Slice(stockouts, func(i, j int) bool { return stockouts[i].SalesDelta < stockouts[j].SalesDelta })
	sort.Slice(grows, func(i, j int) bool { return grows[i].SalesDelta > grows[j].SalesDelta })

	if len(drops) > 30 {
		drops = drops[:30]
	}
	if len(stockouts) > 20 {
		stockouts = stockouts[:20]
	}
	if len(grows) > 15 {
		grows = grows[:15]
	}

	res.topDropping = drops
	res.stockoutSKUs = stockouts
	res.topGrowing = grows
	res.stockoutDropTotal = math.Round(res.stockoutDropTotal)
	res.lowStockDropTotal = math.Round(res.lowStockDropTotal)
	res.demandDropTotal = math.Round(res.demandDropTotal)
	return res, nil
}

func (m *Module) queryAdsPeriodMetrics(
	ctx context.Context,
	merchantID, from, to string,
	days int,
	periodNetSales float64,
	allowedUUIDs []string,
	filterByUUIDs bool,
) (AdsPeriodMetrics, error) {
	var out AdsPeriodMetrics
	var spend, gmv float64
	err := m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(d.impressions), 0)::bigint,
			COALESCE(SUM(d.clicks), 0)::bigint,
			COALESCE(SUM(d.expense), 0)::float8,
			COALESCE(SUM(d.broad_orders), 0)::bigint,
			COALESCE(SUM(d.broad_gmv), 0)::float8
		FROM insight.ads_daily d
		JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND d.date BETWEEN $2::date AND $3::date
		  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))`,
		merchantID, from, to, filterByUUIDs, allowedUUIDs).
		Scan(&out.Impressions, &out.Clicks, &spend, &out.Orders, &gmv)
	if err != nil {
		return out, fmt.Errorf("ads period metrics: %w", err)
	}
	out.Spend = math.Round(spend)
	out.GMV = math.Round(gmv)
	if days > 0 {
		out.SpendPerDay = math.Round(out.Spend / float64(days))
	}
	if out.Impressions > 0 {
		out.CTRPct = math.Round((float64(out.Clicks)/float64(out.Impressions))*10000) / 100
	}
	if out.Clicks > 0 {
		out.ConvRatePct = math.Round((float64(out.Orders)/float64(out.Clicks))*10000) / 100
	}
	if out.Spend > 0 {
		out.ROAS = math.Round((out.GMV/out.Spend)*100) / 100
	}
	if out.Orders > 0 {
		out.CPA = math.Round(out.Spend / float64(out.Orders))
	}
	if periodNetSales > 0 {
		out.AdShareOfSalesPct = math.Round((out.GMV/periodNetSales)*1000) / 10
	}
	return out, nil
}
