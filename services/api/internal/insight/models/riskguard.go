package models

import "time"

type RiskProductReturn struct {
	NamaProduk    string  `json:"nama_produk"`
	TotalTerjual  int     `json:"total_terjual"`
	TotalRefund   int     `json:"total_refund"`
	RefundValue   float64 `json:"refund_value"`
	RefundRatePct float64 `json:"refund_rate_pct"`
}

type RiskSLAAlerter struct {
	SkuInduk   string  `json:"sku_induk"`
	NamaProduk string  `json:"nama_produk"`
	TotalOrder int     `json:"total_order"`
	LateOrders int     `json:"late_orders"`
	LateRate   float64 `json:"late_rate"`
	SlaStatus  string  `json:"sla_status"`
}

type RiskCityAnalysis struct {
	Kota        string  `json:"kota"`
	TotalReturn int     `json:"total_return"`
	TotalQty    int     `json:"total_qty"`
	ReturnRate  float64 `json:"return_rate"`
	Status      string  `json:"status"`
}

type RiskSalesTrend struct {
	NamaProduk  string  `json:"nama_produk"`
	NamaVariasi string  `json:"nama_variasi"`
	Sku         string  `json:"sku"`
	Q1          int     `json:"q1"`
	Q2          int     `json:"q2"`
	Q3          int     `json:"q3"`
	Q4          int     `json:"q4"`
	Q5          int     `json:"q5"`
	GrowthPct   float64 `json:"growth_pct"`
	RiskStatus  string  `json:"risk_status"`
}

type RiskRevenueDrop struct {
	NamaProduk     string  `json:"nama_produk"`
	NamaVariasi    string  `json:"nama_variasi"`
	Q1             int     `json:"q1"`
	Q2             int     `json:"q2"`
	Q3             int     `json:"q3"`
	Q4             int     `json:"q4"`
	Q5             int     `json:"q5"`
	TotalRevenue   float64 `json:"total_revenue"`
	DeclinePct     float64 `json:"decline_pct"`
	RevenueRankPct float64 `json:"revenue_rank_pct"`
	RiskLevel      string  `json:"risk_level"`
}

type RiskSKUReturn struct {
	NamaProduk    string  `json:"nama_produk"`
	NamaVariasi   string  `json:"nama_variasi"`
	Sku           string  `json:"sku"`
	TotalTerjual  int     `json:"total_terjual"`
	TotalRefund   int     `json:"total_refund"`
	RefundValue   float64 `json:"refund_value"`
	RefundRatePct float64 `json:"refund_rate_pct"`
}

type RiskSKUCannibalization struct {
	SkuInduk       string  `json:"sku_induk"`
	SkuVariasi     string  `json:"sku_variasi"`
	NamaVariasi    string  `json:"nama_variasi"`
	NamaProduk     string  `json:"nama_produk"`
	Revenue        float64 `json:"revenue"`
	Qty            int     `json:"qty"`
	ConversionRate float64 `json:"conversion_rate"`
	QtySharePct    float64 `json:"qty_share_pct"`
	RevSharePct    float64 `json:"rev_share_pct"`
	Category       string  `json:"category"`
}

type RiskDeadStock struct {
	ID           int64      `json:"id"`
	Code         *string    `json:"code"`
	Name         string     `json:"name"`
	ParentSku    *string    `json:"parent_sku"`
	VariationSku string     `json:"variation_sku"`
	Cogs         float64    `json:"cogs"`
	Notes        *string    `json:"notes"`
	CreatedAt    *time.Time `json:"created_at"`
}
