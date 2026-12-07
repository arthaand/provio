package models

import "time"

type OpsP95Performance struct {
	NamaProduk string  `json:"nama_produk"`
	P95Time    float64 `json:"p95_time"` // in hours or days, depending on interval
}

type OpsCityShipping struct {
	Kota         string  `json:"kota"`
	ShippingTime float64 `json:"shipping_time"`
}

type OpsProcessingTrend struct {
	Tanggal        time.Time `json:"tanggal"`
	ProcessingTime float64   `json:"processing_time"`
}

type OpsSLARisk struct {
	SkuInduk   string  `json:"sku_induk"`
	NamaProduk string  `json:"nama_produk"`
	TotalOrder int     `json:"total_order"`
	LateOrders int     `json:"late_orders"`
	LateRate   float64 `json:"late_rate"`
	SLAStatus  string  `json:"sla_status"`
}

type OpsCityReturnRate struct {
	Kota        string  `json:"kota"`
	TotalReturn int     `json:"total_return"`
	TotalQty    int     `json:"total_qty"`
	ReturnRate  float64 `json:"return_rate"`
	Status      string  `json:"status"`
}

type OpsCoreSummary struct {
	AvgProcessingTime   float64 `json:"avg_processing_time"`
	AvgShippingTime     float64 `json:"avg_shipping_time"`
	TotalSLAHighRisk    int     `json:"total_sla_high_risk"`
	TotalReturnHighRisk int     `json:"total_return_high_risk"`
}

type OpsCourierPerformance struct {
	Kurir        string  `json:"kurir"`
	ShippingTime float64 `json:"shipping_time"`
	TotalOrder   int     `json:"total_order"`
}

type OpsStatusDistribution struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}
