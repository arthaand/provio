package repository

import (
	"PROVIO/api/internal/insight/config"
	"context"
	"fmt"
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
	// ImageURL is the PROVIO product image (filled by the ProfitOS overview).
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
