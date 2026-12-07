package repository

import (
	"context"
	"sentrix/api/internal/insight/config"
	"sentrix/api/internal/insight/models"
)

type SalesProRepository struct {
	db  DBConn
	cfg *config.Config
}

func NewSalesProRepository(db DBConn, cfg *config.Config) *SalesProRepository {
	return &SalesProRepository{
		db:  db,
		cfg: cfg,
	}
}

func (r *SalesProRepository) GetMovingSalesInduk(ctx context.Context) ([]models.MovingSalesInduk, error) {
	query := `
WITH base AS (
    SELECT 
        nama_produk,
        jumlah,
        waktu_pesanan_dibuat,
        LAG(waktu_pesanan_dibuat) OVER (
            PARTITION BY nama_produk
            ORDER BY waktu_pesanan_dibuat
        ) AS prev_order_time
    FROM insight.orders_detail
    WHERE waktu_pesanan_dibuat >= (
        SELECT COALESCE(MAX(waktu_pesanan_dibuat), NOW()) FROM insight.orders_detail
    ) - INTERVAL '90 days'
),
intervals AS (
    SELECT 
        nama_produk,
        jumlah,
        EXTRACT(EPOCH FROM (waktu_pesanan_dibuat - prev_order_time)) / 86400.0 AS interval_hari
    FROM base
    WHERE prev_order_time IS NOT NULL
      AND waktu_pesanan_dibuat > prev_order_time
),
range_global AS (
    SELECT
        EXTRACT(EPOCH FROM (MAX(waktu_pesanan_dibuat) - MIN(waktu_pesanan_dibuat))) / 86400.0 AS total_hari
    FROM base
),
agg AS (
    SELECT 
        nama_produk,
        SUM(jumlah) AS total_qty,
        AVG(interval_hari) AS avg_interval_hari,
        COUNT(*) AS jumlah_interval
    FROM intervals
    GROUP BY nama_produk
)
SELECT 
    a.nama_produk,
    COALESCE(a.total_qty, 0) as total_qty,
    COALESCE(ROUND(a.avg_interval_hari::numeric, 2), 0) AS avg_interval_hari,
    COALESCE(a.jumlah_interval, 0) as jumlah_interval,
    COALESCE(ROUND(r.total_hari::numeric, 2), 0) AS range_hari_global,
    COALESCE(ROUND((a.avg_interval_hari / NULLIF(r.total_hari, 0) / NULLIF(a.total_qty, 0))::numeric, 6), 0) AS velocity_score,
    CASE
        WHEN a.jumlah_interval < 3 THEN 'LOW DATA'
        WHEN a.avg_interval_hari <= 1 AND a.total_qty >= 50 THEN '🔥 HOT SELLER'
        WHEN a.avg_interval_hari <= 2 AND a.total_qty >= 20 THEN '🚀 FAST MOVING'
        WHEN a.avg_interval_hari <= 5 AND a.total_qty >= 10 THEN '👍 STABLE'
        WHEN a.avg_interval_hari <= 10 AND a.total_qty >= 5 THEN '⚠️ SLOW'
        ELSE '❌ WARNING DEAD STOCK'
    END AS kategori
FROM agg a
CROSS JOIN range_global r
ORDER BY velocity_score ASC;`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []models.MovingSalesInduk{}
	for rows.Next() {
		var item models.MovingSalesInduk
		err := rows.Scan(
			&item.NamaProduk,
			&item.TotalQty,
			&item.AvgIntervalHari,
			&item.JumlahInterval,
			&item.RangeHariGlobal,
			&item.VelocityScore,
			&item.Kategori,
		)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *SalesProRepository) GetMovingSalesVariasi(ctx context.Context) ([]models.MovingSalesVariasi, error) {
	query := `
WITH base AS (
    SELECT 
        nama_produk,
        nama_variasi,
        jumlah,
        waktu_pesanan_dibuat,
        LAG(waktu_pesanan_dibuat) OVER (
            PARTITION BY nama_produk, COALESCE(nama_variasi, '')
            ORDER BY waktu_pesanan_dibuat
        ) AS prev_order_time
    FROM insight.orders_detail
    WHERE waktu_pesanan_dibuat >= (
        SELECT COALESCE(MAX(waktu_pesanan_dibuat), NOW()) FROM insight.orders_detail
    ) - INTERVAL '90 days'
),
intervals AS (
    SELECT 
        nama_produk,
        nama_variasi,
        jumlah,
        EXTRACT(EPOCH FROM (waktu_pesanan_dibuat - prev_order_time)) / 86400.0 AS interval_hari
    FROM base
    WHERE prev_order_time IS NOT NULL
      AND waktu_pesanan_dibuat > prev_order_time
),
range_global AS (
    SELECT
        EXTRACT(EPOCH FROM (MAX(waktu_pesanan_dibuat) - MIN(waktu_pesanan_dibuat))) / 86400.0 AS total_hari
    FROM base
),
agg AS (
    SELECT 
        nama_produk,
        nama_variasi,
        SUM(jumlah) AS total_qty,
        AVG(interval_hari) AS avg_interval_hari,
        COUNT(*) AS jumlah_interval
    FROM intervals
    GROUP BY nama_produk, nama_variasi
)
SELECT 
    COALESCE(a.nama_produk, '') as nama_produk,
    COALESCE(a.nama_variasi, '') as nama_variasi,
    COALESCE(a.total_qty, 0) as total_qty,
    COALESCE(ROUND(a.avg_interval_hari::numeric, 2), 0) AS avg_interval_hari,
    COALESCE(a.jumlah_interval, 0) as jumlah_interval,
    COALESCE(ROUND(r.total_hari::numeric, 2), 0) AS range_hari_global,
    COALESCE(ROUND((a.avg_interval_hari / NULLIF(r.total_hari, 0) / NULLIF(a.total_qty, 0))::numeric, 6), 0) AS velocity_score,
    CASE
        WHEN a.jumlah_interval < 3 THEN 'LOW DATA'
        WHEN a.avg_interval_hari <= 1 AND a.total_qty >= 50 THEN '🔥 HOT SELLER'
        WHEN a.avg_interval_hari <= 2 AND a.total_qty >= 20 THEN '🚀 FAST MOVING'
        WHEN a.avg_interval_hari <= 5 AND a.total_qty >= 10 THEN '👍 STABLE'
        WHEN a.avg_interval_hari <= 10 AND a.total_qty >= 5 THEN '⚠️ SLOW'
        ELSE '❌ WARNING DEAD STOCK'
    END AS kategori
FROM agg a
CROSS JOIN range_global r
ORDER BY velocity_score ASC;`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []models.MovingSalesVariasi{}
	for rows.Next() {
		var item models.MovingSalesVariasi
		err := rows.Scan(
			&item.NamaProduk,
			&item.NamaVariasi,
			&item.TotalQty,
			&item.AvgIntervalHari,
			&item.JumlahInterval,
			&item.RangeHariGlobal,
			&item.VelocityScore,
			&item.Kategori,
		)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *SalesProRepository) GetVariasiTerlaris(ctx context.Context) ([]models.VariasiTerlaris, error) {
	query := `
WITH ranked AS (
    SELECT
        sku_induk,
        nomor_referensi_sku,
        nama_produk,
        nama_variasi,
        SUM(jumlah) AS total_terjual,
        SUM(harga_setelah_diskon * jumlah) AS revenue
    FROM insight.orders_detail
    WHERE nomor_referensi_sku IS NOT NULL 
    GROUP BY nama_produk, sku_induk, nomor_referensi_sku, nama_variasi
),
total_global AS (
    SELECT
        SUM(total_terjual) AS global_total_produk,
        SUM(revenue) AS global_total_revenue
    FROM ranked
)
SELECT
    COALESCE(r.sku_induk, '') as sku_induk,
    COALESCE(r.nomor_referensi_sku, '') as nomor_referensi_sku,
    COALESCE(r.nama_produk, '') as nama_produk,
    COALESCE(r.nama_variasi, '') as nama_variasi,
    DENSE_RANK() OVER (
        ORDER BY r.revenue DESC
    ) AS rank_variasi,
    COALESCE(r.total_terjual, 0) as total_terjual,
    COALESCE(r.revenue, 0) as revenue,
    COALESCE(ROUND((r.total_terjual::numeric / NULLIF(t.global_total_produk, 0) * 100), 2), 0) AS persentase_terjual_pct,
    COALESCE(ROUND((r.revenue::numeric / NULLIF(t.global_total_revenue, 0) * 100), 2), 0) AS persentase_revenue_pct
FROM ranked r
CROSS JOIN total_global t
ORDER BY r.revenue DESC;`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []models.VariasiTerlaris{}
	for rows.Next() {
		var item models.VariasiTerlaris
		err := rows.Scan(
			&item.SKUInduk,
			&item.NomorReferensiSKU,
			&item.NamaProduk,
			&item.NamaVariasi,
			&item.RankVariasi,
			&item.TotalTerjual,
			&item.Revenue,
			&item.PersentaseTerjualPct,
			&item.PersentaseRevenuePct,
		)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *SalesProRepository) GetRangeHarga(ctx context.Context) ([]models.RangeHarga, error) {
	query := `
WITH base AS (
    SELECT
        CASE
            WHEN harga_setelah_diskon < 20000 THEN '<20K'
            WHEN harga_setelah_diskon < 50000 THEN '20K-50K'
            WHEN harga_setelah_diskon < 100000 THEN '50K-100K'
            WHEN harga_setelah_diskon < 150000 THEN '100K-150K'
            WHEN harga_setelah_diskon < 250000 THEN '150K-250K'
            WHEN harga_setelah_diskon < 500000 THEN '250K-500K'
            WHEN harga_setelah_diskon < 1000000 THEN '500K-1JT'
            WHEN harga_setelah_diskon < 2000000 THEN '1JT-2JT'
            WHEN harga_setelah_diskon < 3000000 THEN '2JT-3JT'
            WHEN harga_setelah_diskon < 4000000 THEN '3JT-4JT'
            WHEN harga_setelah_diskon < 5000000 THEN '4JT-5JT'
            WHEN harga_setelah_diskon < 6000000 THEN '5JT-6JT'
            WHEN harga_setelah_diskon < 7000000 THEN '6JT-7JT'
            WHEN harga_setelah_diskon < 8000000 THEN '7JT-8JT'
            WHEN harga_setelah_diskon < 9000000 THEN '8JT-9JT'
            WHEN harga_setelah_diskon < 10000000 THEN '9JT-10JT'
            ELSE '>10JT'
        END AS range_harga,
        jumlah,
        harga_setelah_diskon
    FROM insight.orders_detail
),
agg AS (
    SELECT
        range_harga,
        SUM(jumlah) AS total_terjual,
        SUM(harga_setelah_diskon * jumlah) AS revenue,
        COUNT(*) AS total_order
    FROM base
    GROUP BY range_harga
),
total AS (
    SELECT SUM(revenue) AS total_revenue FROM agg
)
SELECT
    COALESCE(a.range_harga, '') as range_harga,
    COALESCE(a.total_terjual, 0) as total_terjual,
    COALESCE(a.revenue, 0) as revenue,
    COALESCE(a.total_order, 0) as total_order,
    COALESCE(ROUND((a.revenue::numeric / NULLIF(t.total_revenue, 0) * 100), 2), 0) AS kontribusi_revenue_pct
FROM agg a
CROSS JOIN total t
ORDER BY a.revenue DESC;`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []models.RangeHarga{}
	for rows.Next() {
		var item models.RangeHarga
		err := rows.Scan(
			&item.RangeHarga,
			&item.TotalTerjual,
			&item.Revenue,
			&item.TotalOrder,
			&item.KontribusiRevenuePct,
		)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *SalesProRepository) GetPerformaInduk(ctx context.Context) ([]models.PerformaInduk, error) {
	query := `
WITH base AS (
    SELECT 
        sku_induk,
        nama_produk,
        waktu_pesanan_dibuat,
        jumlah,
        returned_quantity,
        harga_setelah_diskon,
        waktu_pengiriman_diatur,
        waktu_pembayaran
    FROM insight.orders_detail
),
product_agg AS (
    SELECT 
        sku_induk,
        nama_produk,
        COUNT(*) AS total_order,
        SUM(jumlah) AS total_qty,
        SUM(harga_setelah_diskon * jumlah) AS revenue,  
        SUM(COALESCE(returned_quantity, 0)) AS total_return,
        AVG(jumlah) AS avg_qty,
        AVG(
            CASE
                WHEN waktu_pengiriman_diatur IS NOT NULL
                 AND waktu_pembayaran IS NOT NULL
                 AND waktu_pengiriman_diatur >= waktu_pembayaran
                THEN waktu_pengiriman_diatur - waktu_pembayaran
            END
        ) AS processing_time
    FROM base
    GROUP BY sku_induk, nama_produk
),
demand_ranked AS (
    SELECT 
        *,
        PERCENT_RANK() OVER (ORDER BY total_qty DESC) AS demand_percentile
    FROM product_agg
),
final AS (
    SELECT 
        p.sku_induk,
        p.nama_produk, 
        total_order,
        total_qty,
        revenue, 
        processing_time,
        total_return,
        CONCAT(ROUND((p.total_return * 100.0 / NULLIF(p.total_qty, 0))::numeric, 2), '%') AS return_rate,
        CASE 
            WHEN p.demand_percentile <= 0.1 THEN '🔥 Top 10% (Best Seller)'
            WHEN p.demand_percentile <= 0.3 THEN '🚀 High Demand'
            WHEN p.demand_percentile <= 0.6 THEN '⭐ Growing'
            ELSE '🐢 Low Demand'
        END AS demand_status,
        CASE 
            WHEN p.processing_time > INTERVAL '2 days' THEN '🚨 Slow Process'
            WHEN p.processing_time > INTERVAL '1 day' THEN '⚠️ Normal'
            ELSE '⚡ Fast'
        END AS processing_status
    FROM demand_ranked p
)
SELECT 
    COALESCE(sku_induk, '') as sku_induk,
    COALESCE(nama_produk, '') as nama_produk,
    COALESCE(total_order, 0) as total_order,
    COALESCE(total_qty, 0) as total_qty,
    COALESCE(revenue, 0) as revenue,
    COALESCE(EXTRACT(EPOCH FROM processing_time)::text, '0') as processing_time,
    COALESCE(total_return, 0) as total_return,
    COALESCE(return_rate, '0%') as return_rate,
    COALESCE(demand_status, '') as demand_status,
    COALESCE(processing_status, '') as processing_status,
    COALESCE(ROUND((revenue::numeric * 100.0 / NULLIF(SUM(revenue) OVER (), 0)), 2), 0) as kontribusi_revenue_pct
FROM final
ORDER BY revenue DESC;`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []models.PerformaInduk{}
	for rows.Next() {
		var item models.PerformaInduk
		err := rows.Scan(
			&item.SKUInduk,
			&item.NamaProduk,
			&item.TotalOrder,
			&item.TotalQty,
			&item.Revenue,
			&item.ProcessingTime,
			&item.TotalReturn,
			&item.ReturnRate,
			&item.DemandStatus,
			&item.ProcessingStatus,
			&item.KontribusiRevenuePct,
		)
		if err != nil {
			return nil, err
		}
		// Convert interval seconds to a more readable string if needed, or leave it as seconds
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *SalesProRepository) GetPerformaVariasi(ctx context.Context) ([]models.PerformaVariasi, error) {
	query := `
WITH base AS (
    SELECT 
        sku_induk,
        nama_produk,
        nama_variasi,
        waktu_pesanan_dibuat,
        jumlah,
        returned_quantity,
        harga_setelah_diskon,
        waktu_pengiriman_diatur,
        waktu_pembayaran
    FROM insight.orders_detail
),
product_agg AS (
    SELECT 
        sku_induk,
        nama_produk,
        nama_variasi,
        COUNT(*) AS total_order,
        SUM(jumlah) AS total_qty,
        SUM(harga_setelah_diskon * jumlah) AS revenue,  
        SUM(COALESCE(returned_quantity, 0)) AS total_return,
        AVG(jumlah) AS avg_qty,
        AVG(
            CASE
                WHEN waktu_pengiriman_diatur IS NOT NULL
                 AND waktu_pembayaran IS NOT NULL
                 AND waktu_pengiriman_diatur >= waktu_pembayaran
                THEN waktu_pengiriman_diatur - waktu_pembayaran
            END
        ) AS processing_time
    FROM base
    GROUP BY sku_induk, nama_produk, nama_variasi
),
demand_ranked AS (
    SELECT 
        *,
        PERCENT_RANK() OVER (ORDER BY total_qty DESC) AS demand_percentile
    FROM product_agg
),
final AS (
    SELECT 
        p.sku_induk,
        p.nama_produk,
        p.nama_variasi,
        total_order,
        total_qty,
        revenue, 
        processing_time,
        total_return,
        CONCAT(ROUND((p.total_return * 100.0 / NULLIF(p.total_qty, 0))::numeric, 2), '%') AS return_rate,
        CASE 
            WHEN p.demand_percentile <= 0.1 THEN '🔥 Top 10% (Best Seller)'
            WHEN p.demand_percentile <= 0.3 THEN '🚀 High Demand'
            WHEN p.demand_percentile <= 0.6 THEN '⭐ Growing'
            ELSE '🐢 Low Demand'
        END AS demand_status,
        CASE 
            WHEN p.processing_time > INTERVAL '2 days' THEN '🚨 Slow Process'
            WHEN p.processing_time > INTERVAL '1 day' THEN '⚠️ Normal'
            ELSE '⚡ Fast'
        END AS processing_status
    FROM demand_ranked p
)
SELECT 
    COALESCE(sku_induk, '') as sku_induk,
    COALESCE(nama_produk, '') as nama_produk,
    COALESCE(nama_variasi, '') as nama_variasi,
    COALESCE(total_order, 0) as total_order,
    COALESCE(total_qty, 0) as total_qty,
    COALESCE(revenue, 0) as revenue,
    COALESCE(EXTRACT(EPOCH FROM processing_time)::text, '0') as processing_time,
    COALESCE(total_return, 0) as total_return,
    COALESCE(return_rate, '0%') as return_rate,
    COALESCE(demand_status, '') as demand_status,
    COALESCE(processing_status, '') as processing_status,
    COALESCE(ROUND((revenue::numeric * 100.0 / NULLIF(SUM(revenue) OVER (), 0)), 2), 0) as kontribusi_revenue_pct
FROM final
ORDER BY revenue DESC;`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []models.PerformaVariasi{}
	for rows.Next() {
		var item models.PerformaVariasi
		err := rows.Scan(
			&item.SKUInduk,
			&item.NamaProduk,
			&item.NamaVariasi,
			&item.TotalOrder,
			&item.TotalQty,
			&item.Revenue,
			&item.ProcessingTime,
			&item.TotalReturn,
			&item.ReturnRate,
			&item.DemandStatus,
			&item.ProcessingStatus,
			&item.KontribusiRevenuePct,
		)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
func (r *SalesProRepository) GetDailyRevenueTrend(ctx context.Context, limit, offset int) ([]models.DailyRevenue, int, error) {
	countQuery := `SELECT COUNT(DISTINCT waktu_pesanan_dibuat::date) FROM insight.orders_detail WHERE waktu_pesanan_dibuat IS NOT NULL`

	var total int
	err := r.db.QueryRow(ctx, countQuery).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
		SELECT 
			TO_CHAR(waktu_pesanan_dibuat::date, 'YYYY-MM-DD') as tanggal,
			SUM(harga_setelah_diskon * jumlah) as revenue,
			SUM(jumlah) as total_qty
		FROM insight.orders_detail
		WHERE waktu_pesanan_dibuat IS NOT NULL
		GROUP BY waktu_pesanan_dibuat::date
		ORDER BY waktu_pesanan_dibuat::date DESC
		LIMIT $1 OFFSET $2;
	`

	rows, err := r.db.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	result := []models.DailyRevenue{}
	for rows.Next() {
		var item models.DailyRevenue
		err := rows.Scan(&item.Tanggal, &item.Revenue, &item.TotalQty)
		if err != nil {
			return nil, 0, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return result, total, nil
}

func (r *SalesProRepository) GetDailyProductDetails(ctx context.Context, date string, limit, offset int) ([]models.DailyProductDetail, int, error) {
	countQuery := `SELECT COUNT(*) FROM (
        SELECT nama_produk, nama_variasi
        FROM insight.orders_detail
        WHERE waktu_pesanan_dibuat >= $1::date
          AND waktu_pesanan_dibuat < ($1::date + INTERVAL '1 day')
        GROUP BY nama_produk, nama_variasi
    ) as sub`

	var total int
	err := r.db.QueryRow(ctx, countQuery, date).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
    SELECT 
        nama_produk,
        nama_variasi,
        SUM(jumlah) as qty,
        SUM(harga_setelah_diskon * jumlah) as revenue
    FROM insight.orders_detail
    WHERE waktu_pesanan_dibuat >= $1::date
      AND waktu_pesanan_dibuat < ($1::date + INTERVAL '1 day')
    GROUP BY nama_produk, nama_variasi
    ORDER BY revenue DESC
    LIMIT $2 OFFSET $3
    `
	rows, err := r.db.Query(ctx, query, date, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	details := []models.DailyProductDetail{}
	for rows.Next() {
		var d models.DailyProductDetail
		if err := rows.Scan(&d.NamaProduk, &d.NamaVariasi, &d.Qty, &d.Revenue); err != nil {
			return nil, 0, err
		}
		details = append(details, d)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return details, total, nil
}
func (r *SalesProRepository) GetRevenueByCity(ctx context.Context) ([]models.RevenueByCity, error) {
	query := `
		SELECT 
			TRIM(COALESCE(kota, 'Unknown')) as city,
			SUM(COALESCE(harga_setelah_diskon * jumlah, 0)) as revenue
		FROM insight.orders_detail
		GROUP BY city
		ORDER BY revenue DESC
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []models.RevenueByCity{}
	for rows.Next() {
		var item models.RevenueByCity
		if err := rows.Scan(&item.City, &item.Revenue); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *SalesProRepository) GetAOVPerUser(ctx context.Context) (*models.AOVPerUser, error) {
	query := `
		SELECT 
			COALESCE(SUM(harga_setelah_diskon * jumlah), 0) as total_revenue,
			COUNT(DISTINCT username_pembeli) as total_users,
			COALESCE(SUM(harga_setelah_diskon * jumlah) / NULLIF(COUNT(DISTINCT username_pembeli), 0), 0) as aov
		FROM insight.orders_detail
	`
	var item models.AOVPerUser
	err := r.db.QueryRow(ctx, query).Scan(&item.TotalRevenue, &item.TotalUsers, &item.AOV)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *SalesProRepository) GetAOVRange(ctx context.Context) ([]models.AOVRange, error) {
	query := `
		WITH user_spending AS (
			SELECT username_pembeli, SUM(harga_setelah_diskon * jumlah) as total_spent
			FROM insight.orders_detail
			GROUP BY username_pembeli
		),
		buckets AS (
			SELECT 
				CASE 
					WHEN total_spent < 50000 THEN '< Rp 50rb'
					WHEN total_spent BETWEEN 50000 AND 100000 THEN 'Rp 50rb - 100rb'
					WHEN total_spent BETWEEN 100001 AND 500000 THEN 'Rp 100rb - 500rb'
					WHEN total_spent BETWEEN 500001 AND 1000000 THEN 'Rp 500rb - 1jt'
					ELSE '> Rp 1jt'
				END as range_label,
				CASE 
					WHEN total_spent < 50000 THEN 1
					WHEN total_spent BETWEEN 50000 AND 100000 THEN 2
					WHEN total_spent BETWEEN 100001 AND 500000 THEN 3
					WHEN total_spent BETWEEN 500001 AND 1000000 THEN 4
					ELSE 5
				END as range_order,
				COUNT(*) as user_count,
				SUM(total_spent) as total_revenue
			FROM user_spending
			GROUP BY range_label, range_order
		)
		SELECT range_label, user_count, total_revenue FROM buckets ORDER BY range_order ASC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []models.AOVRange{}
	for rows.Next() {
		var item models.AOVRange
		if err := rows.Scan(&item.Range, &item.UserCount, &item.TotalRevenue); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *SalesProRepository) GetTotalIklan(ctx context.Context) (float64, error) {
	query := `
		SELECT COALESCE(SUM(biaya), 0)
		FROM insight.ads_performance
	`
	var total float64
	err := r.db.QueryRow(ctx, query).Scan(&total)
	if err != nil {
		return 0, err
	}
	return total, nil
}
