package repository

import (
	"context"
	"fmt"
	"sentrix/api/internal/insight/config"
	"strings"
)

type ProfitOSRepository struct {
	db  DBConn
	cfg *config.Config
}

func (r *ProfitOSRepository) GetOrderStatuses(ctx context.Context) ([]string, error) {
	// Use ILIKE for case-insensitive filtering and TRIM to remove any trailing spaces
	query := "SELECT DISTINCT TRIM(status_pesanan) FROM insight.orders_detail WHERE status_pesanan NOT ILIKE '%Pesanan diterima%' ORDER BY 1 ASC;"
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var statuses []string
	statusMap := make(map[string]bool)

	// PROViO always offered "Pesanan Diterima" here. PROViO Insight analyses completed
	// orders only, so just the statuses present in the data are listed.

	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		s = strings.TrimSpace(s)
		if s != "" && !statusMap[s] {
			statuses = append(statuses, s)
			statusMap[s] = true
		}
	}
	return statuses, nil
}

func NewProfitOSRepository(db DBConn, cfg *config.Config) *ProfitOSRepository {
	return &ProfitOSRepository{db: db, cfg: cfg}
}

type SKUPerformance struct {
	SKU                 string  `json:"sku"`
	Variation           string  `json:"variation"`
	ProductName         string  `json:"product_name"`
	PerformaScore       float64 `json:"performa_score"`
	KinerjaProduk       string  `json:"kinerja_produk"`
	KinerjaIklan        string  `json:"kinerja_iklan"`
	Revenue             float64 `json:"revenue"`
	Profit              float64 `json:"profit"`
	ROI                 float64 `json:"roi"`
	ReturnOnCOGS        float64 `json:"return_on_cogs"`
	TotalQty            float64 `json:"total_qty"`
	HargaSatuanCogs     float64 `json:"harga_satuan_cogs"`
	TotalCost           float64 `json:"total_cost"`
	AdminFeeNominal     float64 `json:"admin_fee_nominal"`
	PromoNominal        float64 `json:"promo_nominal"`
	ShippingNominal     float64 `json:"shipping_nominal"`
	ProcessingNominal   float64 `json:"processing_nominal"`
	MarginPct           float64 `json:"margin_pct"`
	AdCost              float64 `json:"ad_cost"`
	RoasReal            float64 `json:"roas_real"`
	HariTerakhirTerjual string  `json:"hari_terakhir_terjual"`
	// CogsEstimated: the variant has no HPP of its own (parent average or 45%
	// of the price is used).
	CogsEstimated bool `json:"cogs_estimated"`
	// The parts of the score that do not depend on the costs, so the score can be
	// recomputed with the PROViO Finance profit.
	RFMScore  float64 `json:"rfm_score"`
	Stability float64 `json:"stability"`
}

type ProductPerformance struct {
	SKU                    string  `json:"sku"`
	ProductName            string  `json:"product_name"`
	PerformaScore          float64 `json:"performa_score"`
	KinerjaProduk          string  `json:"kinerja_produk"`
	KinerjaIklan           string  `json:"kinerja_iklan"`
	KinerjaHari            string  `json:"kinerja_hari"`
	Revenue                float64 `json:"revenue"`
	Profit                 float64 `json:"profit"`
	ROI                    float64 `json:"roi"`
	ReturnOnCOGS           float64 `json:"return_on_cogs"`
	ROASReal               float64 `json:"roas_real"`
	ROASImpas              float64 `json:"roas_impas"`
	AdminFeeNominal        float64 `json:"admin_fee_nominal"`
	PromoNominal           float64 `json:"promo_nominal"`
	ShippingNominal        float64 `json:"shipping_nominal"`
	ProcessingNominal      float64 `json:"processing_nominal"`
	AdCost                 float64 `json:"ad_cost"`
	CogsCost               float64 `json:"cogs_cost"`
	TotalCost              float64 `json:"total_cost"`
	TotalQty               float64 `json:"total_qty"`
	RFMLabel               string  `json:"rfm_label"`
	HariTerakhirTerjual    string  `json:"hari_terakhir_terjual"`
	Stability              float64 `json:"stability"`
	MarginPct              float64 `json:"margin_pct"`
	AdsEfficiencyPct       float64 `json:"ads_efficiency_pct"`
	CostEfficiencyPct      float64 `json:"cost_efficiency_pct"`
	ContributionPct        float64 `json:"contribution_pct"`
	HargaSatuanCogs        float64 `json:"harga_satuan_cogs"`
	HargaJualSetelahDiskon float64 `json:"harga_jual_setelah_diskon"`
	AdminFeePct            float64 `json:"admin_fee_pct"`
	PromoFeePct            float64 `json:"promo_fee_pct"`
	ShippingFeePct         float64 `json:"shipping_fee_pct"`
	Freq                   float64 `json:"freq"`
	FirstSold              string  `json:"first_sold"`
	LastSold               string  `json:"last_sold"`
	ProcessingFeeAmt       float64 `json:"processing_fee_amt"`
	// CogsEstimated is true when the product has no HPP and 45% of its price is used.
	CogsEstimated bool `json:"cogs_estimated"`
	// ImageURL is the SENTRIX product image (filled by the ProfitOS overview).
	ImageURL string `json:"image_url"`
}

type BCGProduct struct {
	ProductName   string  `json:"product_name"`
	GrowthPct     float64 `json:"growth_pct"`
	RelativeShare float64 `json:"relative_share"`
	Revenue       float64 `json:"revenue"`
	Category      string  `json:"category"`
}

type ParetoProduct struct {
	ProductName   string  `json:"product_name"`
	Revenue       float64 `json:"revenue"`
	CumulativePct float64 `json:"cumulative_pct"`
	Rank          int     `json:"rank"`
	Category      string  `json:"category"`
}

type COGSDetail struct {
	ProductName     string  `json:"product_name"`
	TotalQty        float64 `json:"total_qty"`
	HargaSatuanCogs float64 `json:"harga_satuan_cogs"`
	CogsCost        float64 `json:"cogs_cost"`
	// Estimated is true when the product has no HPP and 45% of its price is used.
	Estimated bool `json:"estimated"`
}

type ProcessingDetail struct {
	NoPesanan        string  `json:"no_pesanan"`
	WaktuPesanan     string  `json:"waktu_pesanan"`
	ProcessingFeeAmt float64 `json:"processing_fee_amt"`
}

type DailyProfitTrend struct {
	Tanggal      string  `json:"tanggal"`
	TotalRevenue float64 `json:"total_revenue"`
	TotalProfit  float64 `json:"total_profit"`
}

// sqlLiteral quotes s as a PostgreSQL string literal (standard_conforming_strings
// is on, so doubling single quotes is sufficient). Long values are cut off.
func sqlLiteral(s string) string {
	if len(s) > 100 {
		s = s[:100]
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func getStatusFilter(status string) string {
	if status == "" || status == "Semua Pesanan" {
		return "status_pesanan != 'Batal'"
	}
	if strings.Contains(strings.ToLower(status), "pesanan diterima") {
		return "lower(status_pesanan) LIKE '%pesanan diterima%'"
	}
	// status comes from the ?status= query parameter and is inlined into SQL that is
	// built with Sprintf, so it must be a safely quoted literal.
	return "status_pesanan = " + sqlLiteral(status)
}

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

func (r *ProfitOSRepository) GetCOGSDetail(ctx context.Context, status string) ([]COGSDetail, error) {
	statusFilter := getStatusFilter(status)
	query := fmt.Sprintf(`
WITH orders AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_produk, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        MAX(nama_produk) AS original_name,
        SUM(jumlah) AS total_qty,
        SUM(harga_setelah_diskon * jumlah) AS revenue
    FROM insight.orders_detail
    WHERE %s
    GROUP BY 1
),
cost AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(name, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        MAX(name) as name,
        AVG(cogs) AS cogs
    FROM insight.product_cost
    GROUP BY 1
)
SELECT 
    COALESCE(c.name, o.original_name) as product_name,
    o.total_qty,
    COALESCE(c.cogs, (o.revenue / NULLIF(o.total_qty, 0)) * 0.45, 0) as harga_satuan_cogs,
    (o.total_qty * COALESCE(c.cogs, (o.revenue / NULLIF(o.total_qty, 0)) * 0.45, 0)) as cogs_cost,
    c.cogs IS NULL as estimated
FROM orders o
LEFT JOIN cost c ON c.key = o.key
WHERE o.total_qty > 0
ORDER BY cogs_cost DESC;
	`, statusFilter)
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []COGSDetail
	for rows.Next() {
		var d COGSDetail
		if err := rows.Scan(&d.ProductName, &d.TotalQty, &d.HargaSatuanCogs, &d.CogsCost, &d.Estimated); err != nil {
			return nil, err
		}
		results = append(results, d)
	}
	return results, nil
}

func (r *ProfitOSRepository) GetDailyProfitTrend(ctx context.Context, status string) ([]DailyProfitTrend, error) {
	statusFilter := getStatusFilter(status)
	query := fmt.Sprintf(`
WITH daily_orders_raw AS (
    SELECT
        *,
        SUM(jumlah) OVER(PARTITION BY no_pesanan) AS total_order_qty
    FROM insight.orders_detail
    WHERE %s AND waktu_pesanan_dibuat IS NOT NULL
),
daily_orders AS (
    SELECT
        waktu_pesanan_dibuat::DATE as date,
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_produk, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        SUM(jumlah) AS total_qty,
        SUM(harga_setelah_diskon * jumlah) AS revenue,
        COUNT(DISTINCT no_pesanan) as freq,
        SUM(jumlah::numeric / NULLIF(total_order_qty, 0)) AS pro_rata_share
    FROM daily_orders_raw
    GROUP BY 1, 2
),
ads AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_iklan, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        SUM(biaya) AS total_biaya,
        SUM(terjual_langsung) AS total_qty_ads,
        CASE WHEN SUM(terjual_langsung) > 0 THEN SUM(biaya) / SUM(terjual_langsung) ELSE 0 END AS avg_cost_per_unit
    FROM insight.ads_performance
    GROUP BY 1
),
cost AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(name, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        AVG(cogs) AS cogs,
        AVG(admin_fee_pct) AS admin_fee_pct,
        AVG(promo_service_fee_pct) AS promo_fee_pct,
        AVG(free_shipping_service_fee_pct) AS shipping_fee_pct,
        order_processing_fee_amt AS processing_fee_amt
    FROM insight.product_cost
    GROUP BY 1
),
daily_calc AS (
    SELECT
        o.date,
        o.revenue,
        -- A product's ad spend of the period spread over its days by quantity, so
        -- the days add up to the product performance.
        (COALESCE(a.total_biaya, 0) * o.total_qty / NULLIF(SUM(o.total_qty) OVER (PARTITION BY o.key), 0)) AS ad_cost,
        -- Same rules as the product performance: an estimated HPP of 45%% of the
        -- price when a product has none, and the merchant's Shopee fee rates.
        (o.total_qty * COALESCE(c.cogs, (o.revenue / NULLIF(o.total_qty, 0)) * 0.45, 0)) AS cogs_cost,
        (o.revenue * COALESCE(c.admin_fee_pct, merchant_admin_fee_rate)) AS admin_fee,
        (o.revenue * COALESCE(c.promo_fee_pct, merchant_service_fee_rate)) AS promo_fee,
        (o.revenue * COALESCE(c.shipping_fee_pct, merchant_shipping_fee_rate)) AS shipping_fee,
        (o.pro_rata_share * order_processing_fee_amt) AS processing_fee
    FROM daily_orders o
    LEFT JOIN cost c ON c.key = o.key
    LEFT JOIN ads a ON a.key = o.key
)
SELECT 
    TO_CHAR(date, 'YYYY-MM-DD') as tanggal,
    SUM(revenue) as total_revenue,
    SUM(revenue - (ad_cost + cogs_cost + admin_fee + promo_fee + shipping_fee + processing_fee)) as total_profit
FROM daily_calc
GROUP BY date
ORDER BY date ASC;
	`, statusFilter)

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []DailyProfitTrend
	for rows.Next() {
		var d DailyProfitTrend
		if err := rows.Scan(&d.Tanggal, &d.TotalRevenue, &d.TotalProfit); err != nil {
			return nil, err
		}
		results = append(results, d)
	}
	return results, nil
}

func (r *ProfitOSRepository) GetProcessingDetail(ctx context.Context, status string) ([]ProcessingDetail, error) {
	statusFilter := getStatusFilter(status)
	query := fmt.Sprintf(`
-- Every order carries the per-order processing fee of Kelola Biaya, as in the
-- product performance (pro-rated over its products there).
SELECT
    no_pesanan,
    TO_CHAR(MIN(waktu_pesanan_dibuat), 'DD Mon YYYY HH24:MI') AS waktu_pesanan,
    order_processing_fee_amt AS processing_fee_amt
FROM insight.orders_detail
WHERE %s
GROUP BY no_pesanan
HAVING order_processing_fee_amt > 0
ORDER BY MIN(waktu_pesanan_dibuat) DESC;
	`, statusFilter)
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []ProcessingDetail
	for rows.Next() {
		var d ProcessingDetail
		if err := rows.Scan(&d.NoPesanan, &d.WaktuPesanan, &d.ProcessingFeeAmt); err != nil {
			return nil, err
		}
		results = append(results, d)
	}
	return results, nil
}

func (r *ProfitOSRepository) GetTotalOrdersCount(ctx context.Context, status string) (int, error) {
	statusFilter := getStatusFilter(status)
	query := fmt.Sprintf(`
		SELECT COUNT(DISTINCT no_pesanan)
		FROM insight.orders_detail
		WHERE %s
	`, statusFilter)

	var count int
	err := r.db.QueryRow(ctx, query).Scan(&count)
	return count, err
}

type InternalCost struct {
	Name               string  `json:"name"`
	Value              float64 `json:"value"`
	ValueType          string  `json:"value_type"`
	CalculationType    string  `json:"calculation_type"`
	CostSourceType     string  `json:"cost_source_type"`
	CostSourceTypeName string  `json:"cost_source_type_name"`
}

func (r *ProfitOSRepository) GetInternalCosts(ctx context.Context) ([]InternalCost, error) {
	merchantID := MerchantFrom(ctx)
	storeID := StoreFrom(ctx)

	query := `
		SELECT 
			c.name,
			c.value,
			c.value_type,
			ct.code as calculation_type,
			cst.code as cost_source_type,
			cst.name as cost_source_type_name
		FROM finance.costs c
		JOIN finance.calculation_types ct ON c.calculation_type_id = ct.id
		JOIN finance.cost_source_types cst ON c.cost_source_type_id = cst.id
		WHERE c.is_active = true AND c.merchant_id = $1
	`
	args := []any{merchantID}
	if storeID != "" {
		query += " AND (c.seller_store_id IS NULL OR c.seller_store_id = $2::uuid)"
		args = append(args, storeID)
	} else if allowed, restricted := AllowedStoresFrom(ctx); restricted {
		if len(allowed) == 0 {
			query += " AND FALSE"
		} else {
			query += " AND (c.seller_store_id IS NULL OR c.seller_store_id = ANY($2::uuid[]))"
			args = append(args, allowed)
		}
	}
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []InternalCost
	for rows.Next() {
		var c InternalCost
		if err := rows.Scan(&c.Name, &c.Value, &c.ValueType, &c.CalculationType, &c.CostSourceType, &c.CostSourceTypeName); err != nil {
			return nil, err
		}
		results = append(results, c)
	}
	return results, nil
}

func (r *ProfitOSRepository) GetTotalAdsFee(ctx context.Context) (float64, error) {
	merchantID := MerchantFrom(ctx)

	query := "SELECT COALESCE(SUM(biaya), 0) FROM insight.ads_performance WHERE merchant_id = $1"
	var total float64
	err := r.db.QueryRow(ctx, query, merchantID).Scan(&total)
	return total, err
}

type UnallocatedAd struct {
	NamaIklan          string  `json:"nama_iklan"`
	SisaBiaya          float64 `json:"sisa_biaya"`
	BiayaAsli          float64 `json:"biaya_asli"`
	Alokasi            float64 `json:"alokasi"`
	Qty                float64 `json:"qty"`
	AvgCost            float64 `json:"avg_cost"`
	TerjualLangsungAds float64 `json:"terjual_langsung_ads"`
}

func (r *ProfitOSRepository) GetUnallocatedAds(ctx context.Context, status string) ([]UnallocatedAd, error) {
	query := `
WITH orders AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_produk, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        SUM(jumlah) AS total_qty
    FROM insight.orders_detail
    WHERE status_pesanan != 'Batal'
    GROUP BY 1
),
ads AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_iklan, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        TRIM(REGEXP_REPLACE(MAX(nama_iklan), '\s*\[[^\]]+\]', '', 'g')) AS nama_iklan,
        SUM(biaya) AS biaya,
        SUM(terjual_langsung) AS produk_terjual,
        CASE WHEN SUM(terjual_langsung) > 0 THEN SUM(biaya) / SUM(terjual_langsung) ELSE 0 END AS avg_cost_per_unit
    FROM insight.ads_performance
    GROUP BY 1
)
SELECT 
    a.nama_iklan,
    CASE 
        WHEN COALESCE(o.total_qty, 0) > 0 THEN 0
        ELSE a.biaya
    END AS sisa_biaya,
    a.biaya AS biaya_asli,
    CASE 
        WHEN COALESCE(o.total_qty, 0) > 0 THEN a.biaya
        ELSE 0
    END AS alokasi,
    COALESCE(o.total_qty, 0) AS qty,
    COALESCE(a.avg_cost_per_unit, 0) AS avg_cost,
    COALESCE(a.produk_terjual, 0) AS terjual_langsung_ads
FROM ads a
LEFT JOIN orders o ON a.key = o.key
WHERE COALESCE(o.total_qty, 0) = 0
ORDER BY sisa_biaya DESC
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []UnallocatedAd
	for rows.Next() {
		var a UnallocatedAd
		if err := rows.Scan(&a.NamaIklan, &a.SisaBiaya, &a.BiayaAsli, &a.Alokasi, &a.Qty, &a.AvgCost, &a.TerjualLangsungAds); err != nil {
			return nil, err
		}
		results = append(results, a)
	}
	return results, nil
}

type CanceledAd struct {
	NamaIklan  string  `json:"nama_iklan"`
	BiayaBatal float64 `json:"biaya_batal"`
	QtyBatal   float64 `json:"qty_batal"`
	AvgCost    float64 `json:"avg_cost"`
}

func (r *ProfitOSRepository) GetCanceledAds(ctx context.Context) ([]CanceledAd, error) {
	query := `
WITH order_canceled AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_produk, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        SUM(jumlah) AS total_qty_canceled
    FROM insight.orders_detail
    WHERE status_pesanan = 'Batal'
    GROUP BY 1
),
ads AS (
    SELECT
        LOWER(REGEXP_REPLACE(REGEXP_REPLACE(nama_iklan, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g')) AS key,
        TRIM(REGEXP_REPLACE(MAX(nama_iklan), '\s*\[[^\]]+\]', '', 'g')) AS nama_iklan,
        SUM(biaya) AS total_biaya,
        SUM(terjual_langsung) AS total_qty_ads,
        CASE 
            WHEN SUM(terjual_langsung) > 0
            THEN SUM(biaya) / SUM(terjual_langsung)
            ELSE 0
        END AS avg_cost_per_unit
    FROM insight.ads_performance
    GROUP BY 1
)
SELECT
    a.nama_iklan,
    (a.avg_cost_per_unit * o.total_qty_canceled) AS biaya_batal,
    o.total_qty_canceled AS qty_batal,
    a.avg_cost_per_unit AS avg_cost
FROM ads a
JOIN order_canceled o ON a.key = o.key
WHERE (a.avg_cost_per_unit * o.total_qty_canceled) > 0
ORDER BY biaya_batal DESC
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []CanceledAd
	for rows.Next() {
		var a CanceledAd
		if err := rows.Scan(&a.NamaIklan, &a.BiayaBatal, &a.QtyBatal, &a.AvgCost); err != nil {
			return nil, err
		}
		results = append(results, a)
	}
	return results, nil
}

type RawAdPerformance struct {
	NamaIklan        string  `json:"nama_iklan"`
	Biaya            float64 `json:"biaya"`
	TerjualLangsung  float64 `json:"terjual_langsung"`
	JumlahKlik       float64 `json:"jumlah_klik"`
	Dilihat          float64 `json:"dilihat"`
	EfektivitasIklan float64 `json:"efektivitas_iklan"`
	Konversi         float64 `json:"konversi"`
	OmzetPenjualan   float64 `json:"omzet_penjualan"`
	PersentaseKlik   float64 `json:"persentase_klik"`
	TingkatKonversi  float64 `json:"tingkat_konversi"`
	ProdukTerjual    float64 `json:"produk_terjual"`
	BiayaPerKonversi float64 `json:"biaya_per_konversi"`
}

func (r *ProfitOSRepository) GetRawAdsPerformance(ctx context.Context) ([]RawAdPerformance, error) {
	merchantID := MerchantFrom(ctx)

	query := `
		SELECT 
			nama_iklan, 
			COALESCE(biaya, 0) as biaya, 
			COALESCE(terjual_langsung, 0) as terjual_langsung, 
			COALESCE(jumlah_klik, 0) as jumlah_klik, 
			COALESCE(dilihat, 0) as dilihat, 
			COALESCE(efektivitas_iklan, 0) as efektivitas_iklan, 
			COALESCE(konversi, 0) as konversi,
			COALESCE(omzet_penjualan, 0) as omzet_penjualan,
			COALESCE(persentase_klik, 0) / 100.0 as persentase_klik,
			COALESCE(tingkat_konversi, 0) / 100.0 as tingkat_konversi,
			COALESCE(produk_terjual, 0) as produk_terjual,
			COALESCE(biaya_per_konversi, 0) / 100.0 as biaya_per_konversi
		FROM insight.ads_performance
		WHERE merchant_id = $1
		ORDER BY biaya DESC
	`
	rows, err := r.db.Query(ctx, query, merchantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []RawAdPerformance
	for rows.Next() {
		var a RawAdPerformance
		err := rows.Scan(
			&a.NamaIklan,
			&a.Biaya,
			&a.TerjualLangsung,
			&a.JumlahKlik,
			&a.Dilihat,
			&a.EfektivitasIklan,
			&a.Konversi,
			&a.OmzetPenjualan,
			&a.PersentaseKlik,
			&a.TingkatKonversi,
			&a.ProdukTerjual,
			&a.BiayaPerKonversi,
		)
		if err != nil {
			return nil, err
		}
		results = append(results, a)
	}
	return results, nil
}
