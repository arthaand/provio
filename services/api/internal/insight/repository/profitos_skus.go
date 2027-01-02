package repository

import (
	"context"
	"fmt"
)

func (r *ProfitOSRepository) GetSKUPerformance(ctx context.Context, status string) ([]SKUPerformance, error) {
	statusFilter := getStatusFilter(status)
	query := fmt.Sprintf(`
WITH sku_orders_raw AS (
    SELECT
        *,
        SUM(jumlah) OVER(PARTITION BY no_pesanan) AS total_order_qty
    FROM insight.orders_detail
    WHERE %s
),

sku_orders AS (
    SELECT
        sku_induk,
        COALESCE(NULLIF(nomor_referensi_sku, ''), nama_variasi) as sku,
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_produk, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS product_key,
        MAX(nama_produk) as product_name,
        MAX(nama_variasi) as variation,
        SUM(jumlah) AS total_qty,
        SUM(harga_setelah_diskon * jumlah) AS revenue,
        MIN(waktu_pesanan_dibuat) as first_sold,
        MAX(waktu_pesanan_dibuat) as last_sold,
        (CURRENT_DATE - (MAX(waktu_pesanan_dibuat)::DATE)) as days_since_last_sold,
        COUNT(DISTINCT no_pesanan) as freq,
        SUM(jumlah::numeric / NULLIF(total_order_qty, 0)) AS pro_rata_share
    FROM sku_orders_raw
    GROUP BY 1, 2, 3
),

sku_ads AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_iklan, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        SUM(biaya) AS ads_cost,
        SUM(terjual_langsung) AS total_qty_ads,
        CASE 
            WHEN SUM(terjual_langsung) > 0
            THEN SUM(biaya) / SUM(terjual_langsung)
            ELSE 0
        END AS avg_ad_cost_per_unit
    FROM insight.ads_performance
    GROUP BY 1
),

sku_cost AS (
    SELECT
        variation_sku as sku,
        AVG(cogs) AS cogs,
        AVG(admin_fee_pct) AS admin_fee_pct,
        AVG(promo_service_fee_pct) AS promo_fee_pct,
        AVG(free_shipping_service_fee_pct) AS shipping_fee_pct,
        0.0 AS processing_fee_pct,
        order_processing_fee_amt AS processing_fee_amt
    FROM insight.product_cost
    GROUP BY 1
),

parent_cost AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(name, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        AVG(cogs) AS cogs,
        AVG(admin_fee_pct) AS admin_fee_pct,
        AVG(promo_service_fee_pct) AS promo_fee_pct,
        AVG(free_shipping_service_fee_pct) AS shipping_fee_pct,
        0.0 AS processing_fee_pct,
        AVG(order_processing_fee_amt) AS processing_fee_amt
    FROM insight.product_cost
    GROUP BY 1
),

rfm_prep AS (
    SELECT
        o.product_name,
        o.sku,
        o.variation,
        o.days_since_last_sold,
        MIN(COALESCE(o.days_since_last_sold, 999)) OVER() as min_days,
        MAX(COALESCE(o.days_since_last_sold, 0)) OVER() as max_days,
        o.freq,
        MIN(COALESCE(o.freq, 0)) OVER() as min_freq,
        MAX(COALESCE(o.freq, 0)) OVER() as max_freq,
        o.revenue,
        MIN(COALESCE(o.revenue, 0)) OVER() as min_rev,
        MAX(COALESCE(o.revenue, 0)) OVER() as max_rev,
        o.total_qty,
        o.first_sold,
        o.last_sold,
        COALESCE(a.avg_ad_cost_per_unit, 0) as avg_ad_cost_per_unit,
        COALESCE(a.ads_cost, 0) as total_biaya,
        SUM(o.total_qty) OVER(PARTITION BY o.product_key) as total_qty_parent,
        COALESCE(c.cogs, pc.cogs, (o.revenue / NULLIF(o.total_qty, 0)) * 0.45) as cogs,
        (c.cogs IS NULL) AS cogs_estimated,
        COALESCE(c.admin_fee_pct, pc.admin_fee_pct, merchant_admin_fee_rate) as admin_fee_pct,
        COALESCE(c.promo_fee_pct, pc.promo_fee_pct, merchant_service_fee_rate) as promo_fee_pct,
        COALESCE(c.shipping_fee_pct, pc.shipping_fee_pct, merchant_shipping_fee_rate) as shipping_fee_pct,
        COALESCE(c.processing_fee_pct, pc.processing_fee_pct, 0) as processing_fee_pct,
        order_processing_fee_amt as processing_fee_amt,
        o.pro_rata_share
    FROM sku_orders o
    LEFT JOIN sku_cost c ON c.sku = o.sku
    LEFT JOIN parent_cost pc ON pc.key = o.product_key
    LEFT JOIN sku_ads a ON a.key = o.product_key
),

rfm_raw AS (
    SELECT
        *,
        CASE WHEN (max_days - min_days) > 0 THEN 1 - ((days_since_last_sold - min_days)::NUMERIC / (max_days - min_days)) ELSE 0 END AS r_val,
        CASE WHEN (max_freq - min_freq) > 0 THEN (freq - min_freq)::NUMERIC / (max_freq - min_freq) ELSE 0 END AS f_val,
        CASE WHEN (max_rev - min_rev) > 0 THEN (revenue - min_rev)::NUMERIC / (max_rev - min_rev) ELSE 0 END AS m_val
    FROM rfm_prep
),

final_calculations AS (
    SELECT
        *,
        CASE 
            WHEN COALESCE(total_qty_parent, 0) > 0 
            THEN (COALESCE(total_biaya, 0) * total_qty / total_qty_parent)
            ELSE 0 
        END as ad_cost,
        (total_qty * COALESCE(cogs, 0)) as calculated_cogs,
        (revenue * COALESCE(admin_fee_pct, 0)) as admin_fee_nominal,
        (revenue * COALESCE(promo_fee_pct, 0)) as promo_nominal,
        (revenue * COALESCE(shipping_fee_pct, 0)) as shipping_nominal,
        (COALESCE(pro_rata_share, 0) * COALESCE(processing_fee_amt, 0)) as processing_nominal,
        CASE 
            WHEN first_sold IS NOT NULL AND (CURRENT_DATE - first_sold::DATE) > 0 
            THEN (total_qty / (CURRENT_DATE - first_sold::DATE)::NUMERIC)
            ELSE total_qty 
        END AS avg_daily_sales
    FROM rfm_raw
),

profit_layer AS (
    SELECT
        *,
        (ad_cost + calculated_cogs + admin_fee_nominal + promo_nominal + shipping_nominal + processing_nominal) as total_cost,
        revenue - (ad_cost + calculated_cogs + admin_fee_nominal + promo_nominal + shipping_nominal + processing_nominal) as profit
    FROM final_calculations
),

metrics_summary AS (
    SELECT
        *,
        CASE WHEN revenue > 0 THEN (profit / revenue) * 100 ELSE 0 END as margin_pct,
        CASE WHEN total_cost > 0 THEN (1 - (ad_cost / total_cost)) * 100 ELSE 100 END as ads_efficiency_pct,
        CASE WHEN revenue > 0 THEN (1 - (total_cost / revenue)) * 100 ELSE 0 END as cost_efficiency_pct,
        CASE WHEN SUM(profit) OVER() > 0 THEN (profit / NULLIF(SUM(profit) OVER(), 0)) * 100 ELSE 0 END as contribution_pct,
        LN(1 + avg_daily_sales) as stability_val
    FROM profit_layer
),

engine_layer AS (
    SELECT
        *,
        ((r_val * 0.3) + (f_val * 0.3) + (m_val * 0.4)) AS internal_rfm_score,
        (1 / (1 + EXP(-COALESCE((
            ((margin_pct / 100) * 0.35) + 
            ((ads_efficiency_pct / 100) * 0.20) + 
            ((cost_efficiency_pct / 100) * 0.15) + 
            ((contribution_pct / 100) * 0.15) + 
            (stability_val * 0.15)
        ), 0)))) AS profit_engine,
        CASE WHEN ad_cost > 0 THEN (revenue / ad_cost) ELSE 0 END as roas_real_val,
        CASE 
            WHEN (revenue - (calculated_cogs + admin_fee_nominal + promo_nominal + shipping_nominal + processing_nominal)) > 0 
            THEN (revenue / NULLIF(revenue - (calculated_cogs + admin_fee_nominal + promo_nominal + shipping_nominal + processing_nominal), 0))
            ELSE 0 
        END as roas_impas_val
    FROM metrics_summary
),

scoring_final AS (
    SELECT 
        *,
        ROUND(((internal_rfm_score * 0.4) + (profit_engine * 0.6))::numeric * 100, 2) AS final_score
    FROM engine_layer
)

SELECT
    COALESCE(sku, '') AS sku,
    COALESCE(variation, '') AS variation,
    COALESCE(product_name, '') AS product_name,
    final_score AS performa_score,
    CASE 
        -- Segments by rank of the score within the merchant (the score is
        -- relative and rarely reaches fixed cut-offs): top 10 pct, next 15 pct,
        -- 20, 25, 20 pct and the bottom 10 pct. A loss is always low.
        WHEN profit < 0 THEN '⚠️ Performa Rendah'
        WHEN PERCENT_RANK() OVER (ORDER BY final_score) >= 0.90 THEN '🚀 Produk Unggulan'
        WHEN PERCENT_RANK() OVER (ORDER BY final_score) >= 0.75 THEN '🏆 Produk Terlaris'
        WHEN PERCENT_RANK() OVER (ORDER BY final_score) >= 0.55 THEN '🔥 Produk Favorit'
        WHEN PERCENT_RANK() OVER (ORDER BY final_score) >= 0.30 THEN '⭐ Produk Stabil'
        WHEN PERCENT_RANK() OVER (ORDER BY final_score) >= 0.10 THEN '🐢 Pergerakan Lambat'
        ELSE '⚠️ Performa Rendah'
    END AS kinerja_produk,
    CASE 
        WHEN ad_cost = 0 THEN 'Organik'
        WHEN roas_impas_val > 0 THEN
            CASE 
                WHEN (roas_real_val / NULLIF(roas_impas_val, 0)) >= 4 THEN '🟢 Sangat Efisien'
                WHEN (roas_real_val / NULLIF(roas_impas_val, 0)) >= 3 THEN '🟢 Efisien'
                WHEN (roas_real_val / NULLIF(roas_impas_val, 0)) >= 2 THEN '🟡 Cukup'
                WHEN (roas_real_val / NULLIF(roas_impas_val, 0)) >= 1 THEN '🟠 Evaluasi'
                ELSE '🔴 Buruk'
            END
        ELSE '🔴 Buruk'
    END AS kinerja_iklan,
    revenue,
    profit,
    CASE WHEN total_cost > 0 THEN (profit / total_cost) * 100 ELSE 0 END as roi,
    CASE WHEN calculated_cogs > 0 THEN (profit / calculated_cogs) * 100 ELSE 0 END as return_on_cogs,
    total_qty,
    COALESCE(cogs, 0) as harga_satuan_cogs,
    total_cost,
    admin_fee_nominal,
    promo_nominal,
    shipping_nominal,
    processing_nominal,
    margin_pct,
    ad_cost,
    roas_real_val,
    CASE 
        WHEN last_sold IS NOT NULL THEN TO_CHAR(last_sold, 'DD Mon YYYY')
        ELSE 'Belum Terjual'
    END AS hari_terakhir_terjual,
    cogs_estimated,
    COALESCE(internal_rfm_score, 0)::float8 AS rfm_score,
    COALESCE(stability_val, 0)::float8 AS stability
FROM scoring_final
ORDER BY final_score DESC;
	`, statusFilter)

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SKUPerformance
	for rows.Next() {
		var p SKUPerformance
		err := rows.Scan(
			&p.SKU,
			&p.Variation,
			&p.ProductName,
			&p.PerformaScore,
			&p.KinerjaProduk,
			&p.KinerjaIklan,
			&p.Revenue,
			&p.Profit,
			&p.ROI, &p.ReturnOnCOGS,
			&p.TotalQty,
			&p.HargaSatuanCogs,
			&p.TotalCost,
			&p.AdminFeeNominal,
			&p.PromoNominal,
			&p.ShippingNominal,
			&p.ProcessingNominal,
			&p.MarginPct,
			&p.AdCost,
			&p.RoasReal,
			&p.HariTerakhirTerjual,
			&p.CogsEstimated,
			&p.RFMScore,
			&p.Stability,
		)
		if err != nil {
			return nil, err
		}
		results = append(results, p)
	}
	return results, nil
}

func (r *ProfitOSRepository) GetSKUClustering(ctx context.Context, status string) (map[string][]SKUPerformance, error) {
	data, err := r.GetSKUPerformance(ctx, status)
	if err != nil {
		return nil, err
	}

	clusters := make(map[string][]SKUPerformance)
	categories := []string{"🚀 Produk Unggulan", "🏆 Produk Terlaris", "🔥 Produk Favorit", "⭐ Produk Stabil", "🐢 Pergerakan Lambat", "⚠️ Performa Rendah"}
	for _, cat := range categories {
		clusters[cat] = []SKUPerformance{}
	}

	for _, p := range data {
		clusters[p.KinerjaProduk] = append(clusters[p.KinerjaProduk], p)
	}

	return clusters, nil
}

func (r *ProfitOSRepository) GetBCGMatrix(ctx context.Context, groupBy string, status string) ([]BCGProduct, error) {
	statusFilter := getStatusFilter(status)
	groupCol := "LOWER(TRIM(REGEXP_REPLACE(REGEXP_REPLACE(nama_produk, '\\s*\\[[^\\]]+\\]', '', 'g'), '\\s+', ' ', 'g')))"
	nameCol := "MAX(nama_produk)"

	if groupBy == "variation" {
		groupCol = "LOWER(TRIM(CONCAT(nama_produk, ' - ', nama_variasi)))"
		nameCol = "MAX(CONCAT(nama_produk, ' - ', nama_variasi))"
	}

	query := fmt.Sprintf(`
WITH periods AS (
    SELECT
        %s AS key,
        %s as product_name,
        SUM(CASE WHEN waktu_pesanan_dibuat >= CURRENT_DATE - INTERVAL '30 days' THEN harga_setelah_diskon * jumlah ELSE 0 END) as revenue_curr,
        SUM(CASE WHEN waktu_pesanan_dibuat >= CURRENT_DATE - INTERVAL '60 days' AND waktu_pesanan_dibuat < CURRENT_DATE - INTERVAL '30 days' THEN harga_setelah_diskon * jumlah ELSE 0 END) as revenue_prev
    FROM insight.orders_detail
    WHERE %s
    GROUP BY 1
),
stats AS (
    SELECT
        *,
        CASE 
            WHEN revenue_prev > 0 THEN ((revenue_curr - revenue_prev) / revenue_prev) * 100 
            WHEN revenue_curr > 0 THEN 100
            ELSE 0 
        END as growth_pct,
        revenue_curr as revenue,
        MAX(revenue_curr) OVER() as max_revenue
    FROM periods
)
SELECT
    product_name,
    ROUND(growth_pct::numeric, 2) as growth_pct,
    ROUND(CASE WHEN max_revenue > 0 THEN (revenue / max_revenue) * 100 ELSE 0 END::numeric, 2) as relative_share,
    ROUND(revenue::numeric, 0) as revenue,
    CASE 
        WHEN growth_pct >= 10 AND (CASE WHEN max_revenue > 0 THEN (revenue / max_revenue) * 100 ELSE 0 END) >= 50 THEN 'Star'
        WHEN growth_pct < 10 AND (CASE WHEN max_revenue > 0 THEN (revenue / max_revenue) * 100 ELSE 0 END) >= 50 THEN 'Cash Cow'
        WHEN growth_pct >= 10 AND (CASE WHEN max_revenue > 0 THEN (revenue / max_revenue) * 100 ELSE 0 END) < 50 THEN 'Question Mark'
        ELSE 'Dog'
    END as category
FROM stats
WHERE revenue > 0
ORDER BY revenue DESC;
	`, groupCol, nameCol, statusFilter)

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []BCGProduct
	for rows.Next() {
		var p BCGProduct
		err := rows.Scan(
			&p.ProductName,
			&p.GrowthPct,
			&p.RelativeShare,
			&p.Revenue,
			&p.Category,
		)
		if err != nil {
			return nil, err
		}
		results = append(results, p)
	}

	return results, nil
}

func (r *ProfitOSRepository) GetParetoAnalysis(ctx context.Context, status string) ([]ParetoProduct, error) {
	statusFilter := getStatusFilter(status)
	query := fmt.Sprintf(`
WITH product_revenue AS (
    SELECT 
        LOWER(TRIM(REGEXP_REPLACE(REGEXP_REPLACE(nama_produk, '\s*\[[^\]]+\]', '', 'g'), '\s+', ' ', 'g'))) AS name,
        MAX(nama_produk) as product_name,
        SUM(harga_setelah_diskon * jumlah) as revenue
    FROM insight.orders_detail
    WHERE %s
    GROUP BY 1
),
total AS (
    SELECT SUM(revenue) as total_revenue FROM product_revenue
),
calc AS (
    SELECT 
        product_name,
        revenue,
        SUM(revenue) OVER(ORDER BY revenue DESC) as cum_revenue,
        total_revenue
    FROM product_revenue, total
)
SELECT 
    product_name,
    ROUND(revenue::numeric, 0) as revenue,
    ROUND((cum_revenue / total_revenue * 100)::numeric, 2) as cumulative_pct,
    DENSE_RANK() OVER(ORDER BY revenue DESC) as rank,
    CASE 
        WHEN (cum_revenue / total_revenue) <= 0.8 THEN 'A'
        WHEN (cum_revenue / total_revenue) <= 0.95 THEN 'B'
        ELSE 'C'
    END as category
FROM calc
WHERE total_revenue > 0
ORDER BY revenue DESC;
	`, statusFilter)

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []ParetoProduct
	for rows.Next() {
		var p ParetoProduct
		err := rows.Scan(
			&p.ProductName,
			&p.Revenue,
			&p.CumulativePct,
			&p.Rank,
			&p.Category,
		)
		if err != nil {
			return nil, err
		}
		results = append(results, p)
	}

	return results, nil
}
