package repository

import (
	"context"
	"sentrix/api/internal/insight/config"
)

type DashboardRepository struct {
	db  DBConn
	cfg *config.Config
}

func NewDashboardRepository(db DBConn, cfg *config.Config) *DashboardRepository {
	return &DashboardRepository{db: db, cfg: cfg}
}

type KPISummary struct {
	Revenue        float64 `json:"revenue"`
	TotalUnitsSold int64   `json:"total_units_sold"`
	TotalOrders    int64   `json:"total_orders"`
	AvgOrderValue  float64 `json:"avg_order_value"`
	TotalSpendAds  float64 `json:"total_spend_ads"`
	AOVPerUser     float64 `json:"aov_per_user"`
	TotalUser      int64   `json:"total_user"`
}

func (r *DashboardRepository) GetKPISummary(ctx context.Context) (*KPISummary, error) {
	// Filtering by user is handled dynamically by TenantDB.rewriteSQL which rewrites
	// insight.orders_detail → (SELECT * FROM insight.orders_detail WHERE merchant_id = X)
	query := `
		SELECT
			COALESCE(SUM(harga_setelah_diskon * jumlah), 0)                                                      AS revenue,
			COALESCE(SUM(jumlah), 0)                                                                                AS total_units_sold,
			COALESCE(COUNT(no_pesanan), 0)                                                                          AS total_orders,
			COALESCE(FLOOR(SUM(harga_setelah_diskon * jumlah) / NULLIF(COUNT(DISTINCT no_pesanan), 0)), 0)   AS avg_order_value,
			COALESCE(SUM(harga_setelah_diskon * jumlah) / NULLIF(COUNT(DISTINCT username_pembeli), 0), 0)    AS aov_per_user,
			COALESCE(COUNT(DISTINCT username_pembeli), 0)                                                           AS total_user
		FROM insight.orders_detail
		WHERE status_pesanan != 'Batal'
	`

	var s KPISummary
	err := r.db.QueryRow(ctx, query).Scan(
		&s.Revenue,
		&s.TotalUnitsSold,
		&s.TotalOrders,
		&s.AvgOrderValue,
		&s.AOVPerUser,
		&s.TotalUser,
	)
	if err != nil {
		return nil, err
	}

	adsQuery := `SELECT COALESCE(SUM(biaya), 0) FROM insight.ads_performance`
	err = r.db.QueryRow(ctx, adsQuery).Scan(&s.TotalSpendAds)
	if err != nil {
		return nil, err
	}

	return &s, nil
}
