package repository

import (
	"context"
	"sentrix/api/internal/insight/models"
)

type RiskGuardRepository struct {
	db DBConn
}

func NewRiskGuardRepository(db DBConn) *RiskGuardRepository {
	return &RiskGuardRepository{db: db}
}

func (r *RiskGuardRepository) GetProductReturnRisk(ctx context.Context) ([]models.RiskProductReturn, error) {
	query := `
		SELECT
			MAX(nama_produk) AS nama_produk,
			SUM(jumlah) AS total_terjual,
			SUM(returned_quantity) AS total_refund,
			SUM(returned_quantity * harga_setelah_diskon) AS refund_value,
			ROUND(SUM(returned_quantity)::numeric / NULLIF(SUM(jumlah),0) * 100, 2) AS refund_rate_pct
		FROM insight.orders_detail
		GROUP BY nama_produk
		HAVING SUM(returned_quantity) > 0
		ORDER BY refund_value DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskProductReturn
	for rows.Next() {
		var i models.RiskProductReturn
		if err := rows.Scan(&i.NamaProduk, &i.TotalTerjual, &i.TotalRefund, &i.RefundValue, &i.RefundRatePct); err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func (r *RiskGuardRepository) GetSLARiskAlert(ctx context.Context) ([]models.RiskSLAAlerter, error) {
	query := `
		SELECT 
			sku_induk,
			nama_produk,
			COUNT(*) AS total_order,
			COUNT(*) FILTER (WHERE waktu_pengiriman_diatur > batas_kirim) AS late_orders,
			COUNT(*) FILTER (WHERE waktu_pengiriman_diatur > batas_kirim) * 100.0 / COUNT(*) AS late_rate,
			CASE 
				WHEN COUNT(*) FILTER (WHERE waktu_pengiriman_diatur > batas_kirim) * 100.0 / COUNT(*) > 20 THEN '🚨 High Risk'
				WHEN COUNT(*) FILTER (WHERE waktu_pengiriman_diatur > batas_kirim) * 100.0 / COUNT(*) > 10 THEN '⚠️ Medium Risk'
				ELSE '✅ Safe'
			END AS sla_status
		FROM insight.orders_detail
		WHERE batas_kirim IS NOT NULL
		GROUP BY sku_induk, nama_produk
		ORDER BY late_rate DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskSLAAlerter
	for rows.Next() {
		var i models.RiskSLAAlerter
		if err := rows.Scan(&i.SkuInduk, &i.NamaProduk, &i.TotalOrder, &i.LateOrders, &i.LateRate, &i.SlaStatus); err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func (r *RiskGuardRepository) GetCityRisk(ctx context.Context) ([]models.RiskCityAnalysis, error) {
	query := `
		SELECT 
			kota,
			SUM(returned_quantity) AS total_return,
			SUM(jumlah) AS total_qty,
			SUM(returned_quantity) * 100.0 / NULLIF(SUM(jumlah),0) AS return_rate,
			CASE 
				WHEN SUM(returned_quantity) * 100.0 / NULLIF(SUM(jumlah),0) > 20 THEN '🚨 High Risk'
				WHEN SUM(returned_quantity) * 100.0 / NULLIF(SUM(jumlah),0) > 10 THEN '⚠️ Medium Risk'
				ELSE '✅ Low Risk'
			END AS status
		FROM insight.orders_detail
		GROUP BY kota
		ORDER BY return_rate DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskCityAnalysis
	for rows.Next() {
		var i models.RiskCityAnalysis
		if err := rows.Scan(&i.Kota, &i.TotalReturn, &i.TotalQty, &i.ReturnRate, &i.Status); err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func (r *RiskGuardRepository) GetSalesTrendRisk(ctx context.Context) ([]models.RiskSalesTrend, error) {
	query := `
		WITH base AS (
			SELECT
				nama_produk,
				COALESCE(NULLIF(TRIM(nama_variasi),''),'NO_VARIATION') AS nama_variasi,
				nomor_referensi_sku,
				waktu_pesanan_dibuat,
				jumlah
			FROM insight.orders_detail
			WHERE waktu_pesanan_dibuat IS NOT NULL
		),
		points AS (
			SELECT
				TO_TIMESTAMP(PERCENTILE_CONT(0.2) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM waktu_pesanan_dibuat))) AS p20,
				TO_TIMESTAMP(PERCENTILE_CONT(0.4) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM waktu_pesanan_dibuat))) AS p40,
				TO_TIMESTAMP(PERCENTILE_CONT(0.6) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM waktu_pesanan_dibuat))) AS p60,
				TO_TIMESTAMP(PERCENTILE_CONT(0.8) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM waktu_pesanan_dibuat))) AS p80
			FROM base
		),
		agg AS (
			SELECT
				b.nama_produk,
				b.nama_variasi,
				b.nomor_referensi_sku,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat < (SELECT p20 FROM points)) AS q1,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat >= (SELECT p20 FROM points) AND b.waktu_pesanan_dibuat < (SELECT p40 FROM points)) AS q2,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat >= (SELECT p40 FROM points) AND b.waktu_pesanan_dibuat < (SELECT p60 FROM points)) AS q3,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat >= (SELECT p60 FROM points) AND b.waktu_pesanan_dibuat < (SELECT p80 FROM points)) AS q4,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat >= (SELECT p80 FROM points)) AS q5
			FROM base b
			GROUP BY b.nama_produk, b.nama_variasi, b.nomor_referensi_sku
		),
		calc AS (
			SELECT *,
				(COALESCE(q5,0) - COALESCE(q4,0))::numeric / NULLIF(q4,0) AS growth_ratio,
				(COALESCE(q1,0)+COALESCE(q2,0)+COALESCE(q3,0)+COALESCE(q4,0)+COALESCE(q5,0)) AS total_qty
			FROM agg
		)
		SELECT
			nama_produk, nama_variasi, nomor_referensi_sku,
			COALESCE(q1,0), COALESCE(q2,0), COALESCE(q3,0), COALESCE(q4,0), COALESCE(q5,0),
			ROUND(COALESCE(growth_ratio,0) * 100, 2) AS growth_pct,
			CASE
				WHEN COALESCE(q1,0) = 0 AND COALESCE(q2,0) = 0 AND COALESCE(q3,0) = 0 AND COALESCE(q4,0) = 0 AND COALESCE(q5,0) > 0 THEN '🚀 NEW SPIKE'
				WHEN COALESCE(q1,0) = 0 AND COALESCE(q2,0) = 0 THEN '🆕 NEW PRODUCT'
				WHEN COALESCE(q5,0) > COALESCE(q4,0) AND COALESCE(q4,0) > COALESCE(q3,0) AND COALESCE(q3,0) > COALESCE(q2,0) THEN '🔥 STRONG UP TREND'
				WHEN COALESCE(q5,0) > COALESCE(q4,0) * 1.5 THEN '🚀 ACCELERATING'
				WHEN COALESCE(q4,0) < COALESCE(q3,0) AND COALESCE(q5,0) > COALESCE(q4,0) THEN '🔄 REBOUND'
				WHEN COALESCE(q5,0) < COALESCE(q4,0) AND COALESCE(q4,0) >= COALESCE(q3,0) THEN '⚠️ TREND MENURUN'
				WHEN COALESCE(q5,0) < COALESCE(q4,0) AND COALESCE(q4,0) < COALESCE(q3,0) THEN '📉 PENJUALAN TURUN'
				WHEN ABS(COALESCE(q5,0) - COALESCE(q4,0)) <= COALESCE(q4,0) * 0.1 AND ABS(COALESCE(q4,0) - COALESCE(q3,0)) <= COALESCE(q3,0) * 0.1 THEN '⚖️ STABLE DEMAND'
				ELSE '🔍 ANALYZED'
			END AS risk_status
		FROM calc
		ORDER BY growth_pct ASC NULLS LAST;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskSalesTrend
	for rows.Next() {
		var i models.RiskSalesTrend
		if err := rows.Scan(&i.NamaProduk, &i.NamaVariasi, &i.Sku, &i.Q1, &i.Q2, &i.Q3, &i.Q4, &i.Q5, &i.GrowthPct, &i.RiskStatus); err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func (r *RiskGuardRepository) GetRevenueDropRisk(ctx context.Context) ([]models.RiskRevenueDrop, error) {
	query := `
		WITH base AS (
			SELECT
				nama_produk,
				COALESCE(NULLIF(TRIM(nama_variasi),''),'NO_VARIATION') AS nama_variasi,
				waktu_pesanan_dibuat,
				jumlah,
				COALESCE(harga_setelah_diskon * jumlah, 0) AS revenue
			FROM insight.orders_detail
			WHERE waktu_pesanan_dibuat IS NOT NULL
		),
		points AS (
			SELECT
				TO_TIMESTAMP(PERCENTILE_CONT(0.2) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM waktu_pesanan_dibuat))) AS p20,
				TO_TIMESTAMP(PERCENTILE_CONT(0.4) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM waktu_pesanan_dibuat))) AS p40,
				TO_TIMESTAMP(PERCENTILE_CONT(0.6) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM waktu_pesanan_dibuat))) AS p60,
				TO_TIMESTAMP(PERCENTILE_CONT(0.8) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM waktu_pesanan_dibuat))) AS p80
			FROM base
		),
		agg AS (
			SELECT
				b.nama_produk,
				b.nama_variasi,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat < (SELECT p20 FROM points)) AS q1,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat >= (SELECT p20 FROM points) AND b.waktu_pesanan_dibuat < (SELECT p40 FROM points)) AS q2,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat >= (SELECT p40 FROM points) AND b.waktu_pesanan_dibuat < (SELECT p60 FROM points)) AS q3,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat >= (SELECT p60 FROM points) AND b.waktu_pesanan_dibuat < (SELECT p80 FROM points)) AS q4,
				SUM(b.jumlah) FILTER (WHERE b.waktu_pesanan_dibuat >= (SELECT p80 FROM points)) AS q5,
				SUM(b.revenue) AS total_revenue
			FROM base b
			GROUP BY b.nama_produk, b.nama_variasi
		),
		calc AS (
			SELECT *,
				(COALESCE(q5,0) - COALESCE(q4,0))::numeric / NULLIF(q4,0) AS decline_ratio
			FROM agg
		),
		scored AS (
			SELECT *, PERCENT_RANK() OVER (ORDER BY total_revenue) AS revenue_rank FROM calc
		)
		SELECT
			nama_produk, nama_variasi, 
			COALESCE(q1,0), COALESCE(q2,0), COALESCE(q3,0), COALESCE(q4,0), COALESCE(q5,0), 
			total_revenue,
			ROUND((COALESCE(decline_ratio,0) * 100)::numeric, 2) AS decline_pct,
			ROUND((COALESCE(revenue_rank,0) * 100)::numeric, 2) AS revenue_rank_pct,
			CASE
				WHEN revenue_rank >= 0.8 AND decline_ratio <= -0.5 THEN '🟥 CRITICAL'
				WHEN revenue_rank >= 0.8 AND decline_ratio <= -0.2 THEN '🟧 HIGH RISK'
				WHEN revenue_rank >= 0.5 AND decline_ratio <= -0.4 THEN '🟧 HIGH RISK'
				WHEN revenue_rank >= 0.5 AND decline_ratio <= -0.2 THEN '🟨 WARNING'
				WHEN decline_ratio <= -0.5 THEN '🟨 WARNING'
				ELSE '🟩 LOW RISK'
			END AS risk_level
		FROM scored
		WHERE COALESCE(q5,0) < COALESCE(q4,0)
		ORDER BY total_revenue DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskRevenueDrop
	for rows.Next() {
		var i models.RiskRevenueDrop
		if err := rows.Scan(&i.NamaProduk, &i.NamaVariasi, &i.Q1, &i.Q2, &i.Q3, &i.Q4, &i.Q5, &i.TotalRevenue, &i.DeclinePct, &i.RevenueRankPct, &i.RiskLevel); err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func (r *RiskGuardRepository) GetSKUReturnRisk(ctx context.Context, productName string) ([]models.RiskSKUReturn, error) {
	query := `
		SELECT
			nama_produk,
			COALESCE(NULLIF(TRIM(nama_variasi),''),'NO_VARIATION') AS nama_variasi,
			nomor_referensi_sku,
			SUM(jumlah) AS total_terjual,
			SUM(returned_quantity) AS total_refund,
			SUM(returned_quantity * harga_setelah_diskon) AS refund_value,
			ROUND(SUM(returned_quantity)::numeric / NULLIF(SUM(jumlah),0) * 100, 2) AS refund_rate_pct
		FROM insight.orders_detail
		WHERE LOWER(TRIM(nama_produk)) = LOWER(TRIM($1))
		GROUP BY nama_produk, nama_variasi, nomor_referensi_sku
		HAVING SUM(returned_quantity) > 0
		ORDER BY refund_value DESC;
	`
	rows, err := r.db.Query(ctx, query, productName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskSKUReturn
	for rows.Next() {
		var i models.RiskSKUReturn
		if err := rows.Scan(&i.NamaProduk, &i.NamaVariasi, &i.Sku, &i.TotalTerjual, &i.TotalRefund, &i.RefundValue, &i.RefundRatePct); err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func (r *RiskGuardRepository) GetSKUCannibalization(ctx context.Context) ([]models.RiskSKUCannibalization, error) {
	query := `
WITH var_sales AS (
    SELECT
        sku_induk,
        COALESCE(NULLIF(TRIM(nomor_referensi_sku), ''), 'NO_SKU') AS sku_variasi,
        MAX(COALESCE(NULLIF(TRIM(nama_variasi), ''), 'NO_VARIATION')) AS nama_variasi,
        MAX(nama_produk) AS nama_produk,
        SUM(harga_setelah_diskon * jumlah) AS revenue,
        SUM(jumlah) AS qty
    FROM insight.orders_detail
    WHERE sku_induk IS NOT NULL AND sku_induk != ''
    GROUP BY sku_induk, COALESCE(NULLIF(TRIM(nomor_referensi_sku), ''), 'NO_SKU')
),
var_ads AS (
    SELECT
        kode_produk,
        SUM(jumlah_klik) AS clicks,
        SUM(konversi) AS conversions,
        CASE 
            WHEN SUM(jumlah_klik) > 0 THEN ROUND((SUM(konversi)::numeric / SUM(jumlah_klik)) * 100, 2)
            ELSE 0 
        END AS conversion_rate
    FROM insight.ads_performance
    GROUP BY kode_produk
),
combined AS (
    SELECT
        s.sku_induk,
        s.sku_variasi,
        s.nama_variasi,
        s.nama_produk,
        s.revenue,
        s.qty,
        COALESCE(a.conversion_rate, 0) AS conversion_rate,
        SUM(s.qty) OVER (PARTITION BY s.sku_induk) AS parent_total_qty,
        SUM(s.revenue) OVER (PARTITION BY s.sku_induk) AS parent_total_rev,
        COUNT(*) OVER (PARTITION BY s.sku_induk) AS total_variants_in_parent
    FROM var_sales s
    LEFT JOIN var_ads a ON a.kode_produk = s.sku_variasi
),
scored AS (
    SELECT
        *,
        CASE WHEN parent_total_qty > 0 THEN (qty::numeric / parent_total_qty) * 100 ELSE 0 END AS qty_share_pct,
        CASE WHEN parent_total_rev > 0 THEN (revenue::numeric / parent_total_rev) * 100 ELSE 0 END AS rev_share_pct
    FROM combined
)
SELECT
    sku_induk,
    sku_variasi,
    nama_variasi,
    nama_produk,
    ROUND(revenue::numeric, 2) AS revenue,
    qty,
    conversion_rate,
    ROUND(qty_share_pct, 2) AS qty_share_pct,
    ROUND(rev_share_pct, 2) AS rev_share_pct,
    CASE
        WHEN total_variants_in_parent = 1 THEN '👑 Dominant Variant'
        WHEN qty_share_pct >= 70 THEN '👑 Dominant Variant'
        WHEN qty_share_pct >= 30 AND conversion_rate >= 5 THEN '⭐ Best Variant'
        WHEN qty_share_pct >= 20 AND total_variants_in_parent >= 3 AND conversion_rate < 5 THEN '⚠️ Cannibalized Variant'
        WHEN qty_share_pct >= 15 AND total_variants_in_parent >= 2 THEN '⚠️ Cannibalized Variant'
        ELSE '🐢 Low Performing Variant'
    END AS category
FROM scored
ORDER BY parent_total_rev DESC, qty DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskSKUCannibalization
	for rows.Next() {
		var i models.RiskSKUCannibalization
		if err := rows.Scan(&i.SkuInduk, &i.SkuVariasi, &i.NamaVariasi, &i.NamaProduk, &i.Revenue, &i.Qty, &i.ConversionRate, &i.QtySharePct, &i.RevSharePct, &i.Category); err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func (r *RiskGuardRepository) GetCityReturnDetails(ctx context.Context, city string) ([]models.RiskSKUReturn, error) {
	query := `
		SELECT
			nama_produk,
			COALESCE(NULLIF(TRIM(nama_variasi),''),'NO_VARIATION') AS nama_variasi,
			nomor_referensi_sku,
			SUM(jumlah) AS total_terjual,
			SUM(returned_quantity) AS total_refund,
			SUM(returned_quantity * harga_setelah_diskon) AS refund_value,
			ROUND(SUM(returned_quantity)::numeric / NULLIF(SUM(jumlah),0) * 100, 2) AS refund_rate_pct
		FROM insight.orders_detail
		WHERE LOWER(TRIM(kota)) = LOWER(TRIM($1))
		GROUP BY nama_produk, nama_variasi, nomor_referensi_sku
		HAVING SUM(returned_quantity) > 0
		ORDER BY refund_value DESC;
	`
	rows, err := r.db.Query(ctx, query, city)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskSKUReturn
	for rows.Next() {
		var i models.RiskSKUReturn
		if err := rows.Scan(&i.NamaProduk, &i.NamaVariasi, &i.Sku, &i.TotalTerjual, &i.TotalRefund, &i.RefundValue, &i.RefundRatePct); err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func (r *RiskGuardRepository) GetDeadStockRisk(ctx context.Context, merchantID string) ([]models.RiskDeadStock, error) {
	query := `
		SELECT 
			id, code, name, parent_sku, variation_sku, cogs, notes, created_at
		FROM insight.product_cost
		WHERE merchant_id = $1 AND is_active = true
		  AND NOT EXISTS (
		      SELECT 1 
		      FROM insight.orders_detail
		      WHERE LOWER(TRIM(nomor_referensi_sku)) = LOWER(TRIM(variation_sku))
		  )
		ORDER BY cogs DESC, name ASC;
	`
	rows, err := r.db.Query(ctx, query, merchantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.RiskDeadStock
	for rows.Next() {
		var i models.RiskDeadStock
		err := rows.Scan(
			&i.ID, &i.Code, &i.Name, &i.ParentSku, &i.VariationSku, &i.Cogs, &i.Notes, &i.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}
