package repository

import (
	"context"
	"sentrix/api/internal/insight/config"
	"sentrix/api/internal/insight/models"
)

type OpsCoreRepository struct {
	db  DBConn
	cfg *config.Config
}

func NewOpsCoreRepository(db DBConn, cfg *config.Config) *OpsCoreRepository {
	return &OpsCoreRepository{
		db:  db,
		cfg: cfg,
	}
}

func (r *OpsCoreRepository) GetP95Performance(ctx context.Context) ([]models.OpsP95Performance, error) {
	query := `
		SELECT 
			nama_produk,
			PERCENTILE_CONT(0.95) 
			WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (waktu_pengiriman_diatur - waktu_pembayaran)) / 3600.0) 
			AS p95_time
		FROM insight.orders_detail
		WHERE waktu_pengiriman_diatur IS NOT NULL AND waktu_pembayaran IS NOT NULL
		GROUP BY sku_induk, nama_produk 
		ORDER BY p95_time DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.OpsP95Performance
	for rows.Next() {
		var item models.OpsP95Performance
		if err := rows.Scan(&item.NamaProduk, &item.P95Time); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *OpsCoreRepository) GetCityShipping(ctx context.Context) ([]models.OpsCityShipping, error) {
	query := `
		SELECT 
			COALESCE(kota, 'Unknown') as kota,
			AVG(EXTRACT(EPOCH FROM (waktu_pesanan_selesai - waktu_pengiriman_diatur)) / 3600.0) AS shipping_time
		FROM insight.orders_detail
		WHERE waktu_pesanan_selesai IS NOT NULL AND waktu_pengiriman_diatur IS NOT NULL
		GROUP BY kota
		ORDER BY shipping_time DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.OpsCityShipping
	for rows.Next() {
		var item models.OpsCityShipping
		if err := rows.Scan(&item.Kota, &item.ShippingTime); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *OpsCoreRepository) GetProcessingTrend(ctx context.Context) ([]models.OpsProcessingTrend, error) {
	query := `
		SELECT 
			DATE(waktu_pesanan_dibuat) AS tanggal,
			AVG(EXTRACT(EPOCH FROM (waktu_pengiriman_diatur - waktu_pembayaran)) / 3600.0) AS processing_time
		FROM insight.orders_detail
		WHERE waktu_pengiriman_diatur IS NOT NULL AND waktu_pembayaran IS NOT NULL
		GROUP BY tanggal
		ORDER BY tanggal;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.OpsProcessingTrend
	for rows.Next() {
		var item models.OpsProcessingTrend
		if err := rows.Scan(&item.Tanggal, &item.ProcessingTime); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *OpsCoreRepository) GetSLARisk(ctx context.Context) ([]models.OpsSLARisk, error) {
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
		WHERE batas_kirim IS NOT NULL AND waktu_pengiriman_diatur IS NOT NULL
		GROUP BY sku_induk, nama_produk
		ORDER BY late_rate DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.OpsSLARisk
	for rows.Next() {
		var item models.OpsSLARisk
		if err := rows.Scan(&item.SkuInduk, &item.NamaProduk, &item.TotalOrder, &item.LateOrders, &item.LateRate, &item.SLAStatus); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *OpsCoreRepository) GetCityReturnRate(ctx context.Context) ([]models.OpsCityReturnRate, error) {
	query := `
		SELECT 
			COALESCE(kota, 'Unknown') as kota,
			SUM(returned_quantity) AS total_return,
			SUM(jumlah) AS total_qty,
			SUM(returned_quantity) * 100.0 / NULLIF(SUM(jumlah),0) AS return_rate,
			CASE 
				WHEN SUM(returned_quantity) * 100.0 / NULLIF(SUM(jumlah),0) > 20 THEN '🚨 High Risk'
				WHEN SUM(returned_quantity) * 100.0 / NULLIF(SUM(jumlah),0) > 10 THEN '⚠️ Medium Risk'
				ELSE '✅ Low Risk'
			END as status
		FROM insight.orders_detail
		GROUP BY kota
		ORDER BY return_rate DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.OpsCityReturnRate
	for rows.Next() {
		var item models.OpsCityReturnRate
		if err := rows.Scan(&item.Kota, &item.TotalReturn, &item.TotalQty, &item.ReturnRate, &item.Status); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *OpsCoreRepository) GetCourierPerformance(ctx context.Context) ([]models.OpsCourierPerformance, error) {
	query := `
		SELECT 
			COALESCE(opsi_pengiriman, 'Lainnya') as kurir,
			AVG(EXTRACT(EPOCH FROM (waktu_pesanan_selesai - waktu_pengiriman_diatur)) / 3600.0) AS shipping_time,
			COUNT(*) as total_order
		FROM insight.orders_detail
		WHERE waktu_pesanan_selesai IS NOT NULL AND waktu_pengiriman_diatur IS NOT NULL
		GROUP BY kurir
		ORDER BY shipping_time ASC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.OpsCourierPerformance
	for rows.Next() {
		var item models.OpsCourierPerformance
		if err := rows.Scan(&item.Kurir, &item.ShippingTime, &item.TotalOrder); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *OpsCoreRepository) GetStatusDistribution(ctx context.Context) ([]models.OpsStatusDistribution, error) {
	query := `
		SELECT 
			status_pesanan,
			COUNT(*) as count
		FROM insight.orders_detail
		GROUP BY status_pesanan
		ORDER BY count DESC;
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.OpsStatusDistribution
	for rows.Next() {
		var item models.OpsStatusDistribution
		if err := rows.Scan(&item.Status, &item.Count); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}
