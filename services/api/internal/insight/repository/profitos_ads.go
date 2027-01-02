package repository

import (
	"context"
)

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
