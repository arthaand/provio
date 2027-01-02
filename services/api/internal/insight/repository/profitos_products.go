package repository

import (
	"context"
	"fmt"
)

func (r *ProfitOSRepository) GetProductPerformance(ctx context.Context, status string) ([]ProductPerformance, error) {
	statusFilter := getStatusFilter(status)
	query := fmt.Sprintf(`
WITH orders_raw AS (
    SELECT
        *,
        SUM(jumlah) OVER(PARTITION BY no_pesanan) AS total_order_qty
    FROM insight.orders_detail
    WHERE %s
),

orders AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_produk, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        MAX(nama_produk) AS original_name,
        MAX(COALESCE(NULLIF(nomor_referensi_sku, ''), sku_induk)) as sku,
        SUM(jumlah) AS total_qty,
        SUM(harga_setelah_diskon * jumlah) AS revenue,
        MIN(waktu_pesanan_dibuat) as first_sold,
        MAX(waktu_pesanan_dibuat) as last_sold,
        (CURRENT_DATE - MAX(waktu_pesanan_dibuat)::DATE) as days_since_last_sold,
        COUNT(DISTINCT no_pesanan) as freq,
        SUM(jumlah::numeric / NULLIF(total_order_qty, 0)) AS pro_rata_share,
        CASE 
            WHEN COUNT(DISTINCT no_pesanan) > 1 
            THEN (MAX(waktu_pesanan_dibuat)::DATE - MIN(waktu_pesanan_dibuat)::DATE) / (COUNT(DISTINCT no_pesanan) - 1)
            ELSE 0 
        END as avg_purchase_interval
    FROM orders_raw
    GROUP BY 1
),

ads AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_iklan, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        SUM(biaya) AS total_biaya,
        SUM(terjual_langsung) AS total_qty_ads,
        CASE 
            WHEN SUM(terjual_langsung) > 0
            THEN SUM(biaya) / SUM(terjual_langsung)
            ELSE 0
        END AS avg_cost_per_unit
    FROM insight.ads_performance
    GROUP BY 1
),

cost AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(name, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        MAX(name) as name,
        AVG(cogs) AS cogs,
        AVG(admin_fee_pct) AS admin_fee_pct,
        AVG(promo_service_fee_pct) AS promo_fee_pct,
        AVG(free_shipping_service_fee_pct) AS shipping_fee_pct,
        0.0 AS processing_fee_pct,
        order_processing_fee_amt AS processing_fee_amt
    FROM insight.product_cost
    GROUP BY 1
),

rfm_prep AS (
    SELECT
        o.sku,
        (c.cogs IS NULL) AS cogs_estimated,
        COALESCE(c.name, o.original_name) AS product_name,
        o.days_since_last_sold,
        MIN(COALESCE(o.days_since_last_sold, 999)) OVER() as min_days,
        MAX(COALESCE(o.days_since_last_sold, 0)) OVER() as max_days,
        o.freq,
        MIN(COALESCE(o.freq, 0)) OVER() as min_freq,
        MAX(COALESCE(o.freq, 0)) OVER() as max_freq,
        o.revenue,
        MIN(COALESCE(o.revenue, 0)) OVER() as min_rev,
        MAX(COALESCE(o.revenue, 0)) OVER() as max_rev,
        o.last_sold, 
        o.avg_purchase_interval, 
        o.first_sold, 
        o.total_qty,
        a.avg_cost_per_unit, 
        COALESCE(a.total_biaya, 0) AS total_biaya,
        COALESCE(c.cogs, (o.revenue / NULLIF(o.total_qty, 0)) * 0.45) as cogs, 
        COALESCE(c.admin_fee_pct, merchant_admin_fee_rate) as admin_fee_pct,
        COALESCE(c.promo_fee_pct, merchant_service_fee_rate) as promo_fee_pct,
        COALESCE(c.shipping_fee_pct, merchant_shipping_fee_rate) as shipping_fee_pct,
        COALESCE(c.processing_fee_pct, 0) as processing_fee_pct,
        order_processing_fee_amt as processing_fee_amt,
        o.pro_rata_share
    FROM orders o
    LEFT JOIN cost c ON c.key = o.key
    LEFT JOIN ads a ON a.key = o.key
),

rfm_raw AS (
    SELECT
        *,
        CASE 
            WHEN days_since_last_sold IS NOT NULL AND (max_days - min_days) > 0 THEN
                1 - ( (days_since_last_sold - min_days)::NUMERIC / (max_days - min_days) )
            ELSE 0 
        END AS r_val,
        CASE 
            WHEN freq IS NOT NULL AND (max_freq - min_freq) > 0 THEN
                (freq - min_freq)::NUMERIC / (max_freq - min_freq)
            ELSE 0 
        END AS f_val,
        CASE 
            WHEN revenue IS NOT NULL AND (max_rev - min_rev) > 0 THEN
                (revenue - min_rev)::NUMERIC / (max_rev - min_rev)
            ELSE 0 
        END AS m_val
    FROM rfm_prep
),

final_calculations AS (
    SELECT
        *,
        COALESCE(total_qty, 0) as clean_total_qty,
        COALESCE(revenue, 0) as clean_revenue,
        COALESCE(total_biaya, 0) AS ad_cost,
        (COALESCE(total_qty, 0) * COALESCE(cogs, 0)) AS cogs_cost,
        
        (COALESCE(revenue, 0) * COALESCE(admin_fee_pct, 0)) AS admin_fee_nominal,
        (COALESCE(revenue, 0) * COALESCE(promo_fee_pct, 0)) AS promo_nominal,
        (COALESCE(revenue, 0) * COALESCE(shipping_fee_pct, 0)) AS shipping_nominal,
        (COALESCE(pro_rata_share, 0) * COALESCE(processing_fee_amt, 0)) AS processing_nominal,
        
        CASE 
            WHEN first_sold IS NOT NULL AND (CURRENT_DATE - first_sold::DATE) > 0 
            THEN (COALESCE(total_qty, 0) / (CURRENT_DATE - first_sold::DATE)::NUMERIC)
            ELSE COALESCE(total_qty, 0) 
        END AS avg_daily_sales
    FROM rfm_raw
),

profit_layer AS (
    SELECT 
        *,
        (ad_cost + cogs_cost + admin_fee_nominal + promo_nominal + shipping_nominal + processing_nominal) AS total_cost,
        clean_revenue - (ad_cost + cogs_cost + admin_fee_nominal + promo_nominal + shipping_nominal + processing_nominal) AS profit
    FROM final_calculations
),

metrics_summary AS (
    SELECT
        *,
        CASE WHEN clean_revenue > 0 THEN (profit / clean_revenue) * 100 ELSE 0 END AS margin_pct,
        CASE WHEN total_cost > 0 THEN (1 - (ad_cost / total_cost)) * 100 ELSE 100 END AS ads_efficiency_pct,
        CASE WHEN clean_revenue > 0 THEN (1 - (total_cost / clean_revenue)) * 100 ELSE 0 END AS cost_efficiency_pct,
        CASE WHEN SUM(profit) OVER() > 0 THEN (profit / SUM(profit) OVER()) * 100 ELSE 0 END AS contribution_pct,
        LN(1 + avg_daily_sales) AS stability_val
    FROM profit_layer
),

engine_layer AS (
    SELECT
        *,
        ((r_val * 0.3) + (f_val * 0.3) + (m_val * 0.4)) AS internal_rfm_score,
        (1 / (1 + EXP(-(
            ((margin_pct / 100) * 0.35) + 
            ((ads_efficiency_pct / 100) * 0.20) + 
            ((cost_efficiency_pct / 100) * 0.15) + 
            ((contribution_pct / 100) * 0.15) + 
            (stability_val * 0.15)
        )))) AS profit_engine,
        CASE WHEN ad_cost > 0 THEN (clean_revenue / ad_cost) ELSE 0 END as roas_real_val,
        CASE 
            WHEN (clean_revenue - (cogs_cost + admin_fee_nominal + promo_nominal + shipping_nominal + processing_nominal)) > 0 
            THEN (clean_revenue / NULLIF(clean_revenue - (cogs_cost + admin_fee_nominal + promo_nominal + shipping_nominal + processing_nominal), 0))
            ELSE 0 
        END as roas_impas_val
    FROM metrics_summary
),

scoring_final AS (
    SELECT 
        *,
        (internal_rfm_score * 0.4 + profit_engine * 0.6) * 100 AS final_score
    FROM engine_layer
)

SELECT
    COALESCE(sku, '') as sku,
    product_name,
    ROUND(final_score::numeric, 2) AS performa_score,
    ROUND(stability_val::numeric, 2) as stability,
    ROUND(margin_pct::numeric, 2) as margin_pct,
    ROUND(ads_efficiency_pct::numeric, 2) as ads_efficiency_pct, 
    ROUND(cost_efficiency_pct::numeric, 2) as cost_efficiency_pct,
    ROUND(contribution_pct::numeric, 2) as contribution_pct, 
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
    CASE 
        WHEN last_sold IS NULL THEN '❄️ Produk Pasif (>30 Hari)'
        WHEN days_since_last_sold <= 3 THEN '🔥 Sangat Aktif (0-3 Hari)'
        WHEN days_since_last_sold <= 7 THEN '⭐ Aktif (4-7 Hari)'
        WHEN days_since_last_sold <= 14 THEN '⚠️ Mulai Melambat (8-14 Hari)'
        WHEN days_since_last_sold <= 30 THEN '🐢 Berisiko Pasif (15-30 Hari)'
        ELSE '❄️ Produk Pasif (>30 Hari)'
    END AS kinerja_hari,
    ROUND(clean_revenue::numeric, 2) AS revenue,
    ROUND(profit::numeric, 2) as profit,
    CASE WHEN total_cost > 0 THEN ROUND((profit / total_cost * 100)::numeric, 2) ELSE 0 END AS roi,
    CASE WHEN cogs_cost > 0 THEN ROUND((profit / cogs_cost * 100)::numeric, 2) ELSE 0 END AS return_on_cogs,
    ROUND(roas_real_val::numeric, 2) AS roas_real,
    ROUND(roas_impas_val::numeric, 2) AS roas_impas,
    ROUND(admin_fee_nominal::numeric, 2) as admin_fee_nominal,
    ROUND(promo_nominal::numeric, 2) as promo_nominal,
    ROUND(shipping_nominal::numeric, 2) as shipping_nominal,
    ROUND(processing_nominal::numeric, 2) as processing_nominal,
    ROUND(ad_cost::numeric, 2) as ad_cost,
    ROUND(cogs_cost::numeric, 2) as cogs_cost,
    ROUND(total_cost::numeric, 2) as total_cost,
    ROUND(clean_total_qty::numeric, 2) AS total_qty,
    CONCAT(ROUND(r_val::numeric, 2), '-', ROUND(f_val::numeric, 2), '-', ROUND(m_val::numeric, 2)) AS rfm_label,
    CASE 
        WHEN last_sold IS NOT NULL THEN TO_CHAR(last_sold, 'DD Mon YYYY')
        ELSE 'Belum Terjual'
    END AS hari_terakhir_terjual,
    ROUND(COALESCE(cogs, 0)::numeric, 2) as harga_satuan_cogs,
    ROUND((clean_revenue / NULLIF(clean_total_qty, 0))::numeric, 2) AS harga_jual_setelah_diskon,
    ROUND((COALESCE(admin_fee_pct, 0) * 100)::numeric, 2) AS admin_fee_pct,
    ROUND((COALESCE(promo_fee_pct, 0) * 100)::numeric, 2) AS promo_fee_pct,
    ROUND((COALESCE(shipping_fee_pct, 0) * 100)::numeric, 2) AS shipping_fee_pct,
    ROUND(COALESCE(freq, 0)::numeric, 2) AS freq,
    COALESCE(TO_CHAR(first_sold, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') as first_sold,
    COALESCE(TO_CHAR(last_sold, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') as last_sold,
    ROUND(COALESCE(processing_fee_amt, 0)::numeric, 2) as processing_fee_amt,
    cogs_estimated
FROM scoring_final 
ORDER BY final_score DESC;
	`, statusFilter)

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []ProductPerformance
	for rows.Next() {
		var p ProductPerformance
		err := rows.Scan(
			&p.SKU,
			&p.ProductName,
			&p.PerformaScore,
			&p.Stability,
			&p.MarginPct,
			&p.AdsEfficiencyPct,
			&p.CostEfficiencyPct,
			&p.ContributionPct,
			&p.KinerjaProduk,
			&p.KinerjaIklan,
			&p.KinerjaHari,
			&p.Revenue,
			&p.Profit,
			&p.ROI, &p.ReturnOnCOGS,
			&p.ROASReal,
			&p.ROASImpas,
			&p.AdminFeeNominal,
			&p.PromoNominal,
			&p.ShippingNominal,
			&p.ProcessingNominal,
			&p.AdCost,
			&p.CogsCost,
			&p.TotalCost,
			&p.TotalQty,
			&p.RFMLabel,
			&p.HariTerakhirTerjual,
			&p.HargaSatuanCogs,
			&p.HargaJualSetelahDiskon,
			&p.AdminFeePct,
			&p.PromoFeePct,
			&p.ShippingFeePct,
			&p.Freq,
			&p.FirstSold,
			&p.LastSold,
			&p.ProcessingFeeAmt,
			&p.CogsEstimated,
		)
		if err != nil {
			return nil, err
		}
		results = append(results, p)
	}

	return results, nil
}

func (r *ProfitOSRepository) GetProductClustering(ctx context.Context, status string) (map[string][]ProductPerformance, error) {
	data, err := r.GetProductPerformance(ctx, status)
	if err != nil {
		return nil, err
	}

	clusters := make(map[string][]ProductPerformance)
	categories := []string{"🚀 Produk Unggulan", "🏆 Produk Terlaris", "🔥 Produk Favorit", "⭐ Produk Stabil", "🐢 Pergerakan Lambat", "⚠️ Performa Rendah"}
	for _, cat := range categories {
		clusters[cat] = []ProductPerformance{}
	}

	for _, p := range data {
		clusters[p.KinerjaProduk] = append(clusters[p.KinerjaProduk], p)
	}

	return clusters, nil
}

func (r *ProfitOSRepository) GetDaysClustering(ctx context.Context, status string) (map[string][]ProductPerformance, error) {
	data, err := r.GetProductPerformance(ctx, status)
	if err != nil {
		return nil, err
	}

	clusters := make(map[string][]ProductPerformance)
	categories := []string{
		"🔥 Sangat Aktif (0-3 Hari)",
		"⭐ Aktif (4-7 Hari)",
		"⚠️ Mulai Melambat (8-14 Hari)",
		"🐢 Berisiko Pasif (15-30 Hari)",
		"❄️ Produk Pasif (>30 Hari)",
	}
	for _, cat := range categories {
		clusters[cat] = []ProductPerformance{}
	}

	for _, p := range data {
		clusters[p.KinerjaHari] = append(clusters[p.KinerjaHari], p)
	}

	return clusters, nil
}
