package models

type MovingSalesInduk struct {
	NamaProduk      string  `json:"nama_produk"`
	TotalQty        int     `json:"total_qty"`
	AvgIntervalHari float64 `json:"avg_interval_hari"`
	JumlahInterval  int     `json:"jumlah_interval"`
	RangeHariGlobal float64 `json:"range_hari_global"`
	VelocityScore   float64 `json:"velocity_score"`
	Kategori        string  `json:"kategori"`
}

type RevenueByCity struct {
	City    string  `json:"city"`
	Revenue float64 `json:"revenue"`
}

type AOVPerUser struct {
	TotalRevenue float64 `json:"total_revenue"`
	TotalUsers   int     `json:"total_users"`
	AOV          float64 `json:"aov"`
}

type AOVRange struct {
	Range        string  `json:"range"`
	UserCount    int     `json:"user_count"`
	TotalRevenue float64 `json:"total_revenue"`
}

type MovingSalesVariasi struct {
	NamaProduk      string  `json:"nama_produk"`
	NamaVariasi     string  `json:"nama_variasi"`
	TotalQty        int     `json:"total_qty"`
	AvgIntervalHari float64 `json:"avg_interval_hari"`
	JumlahInterval  int     `json:"jumlah_interval"`
	RangeHariGlobal float64 `json:"range_hari_global"`
	VelocityScore   float64 `json:"velocity_score"`
	Kategori        string  `json:"kategori"`
}

type VariasiTerlaris struct {
	SKUInduk             string  `json:"sku_induk"`
	NomorReferensiSKU    string  `json:"nomor_referensi_sku"`
	NamaProduk           string  `json:"nama_produk"`
	NamaVariasi          string  `json:"nama_variasi"`
	RankVariasi          int     `json:"rank_variasi"`
	TotalTerjual         int     `json:"total_terjual"`
	Revenue              float64 `json:"revenue"`
	PersentaseTerjualPct float64 `json:"persentase_terjual_pct"`
	PersentaseRevenuePct float64 `json:"persentase_revenue_pct"`
}

type IndukTerlaris struct {
	SKUInduk             string  `json:"sku_induk"`
	NamaProduk           string  `json:"nama_produk"`
	RankInduk            int     `json:"rank_induk"`
	TotalTerjual         int     `json:"total_terjual"`
	Revenue              float64 `json:"revenue"`
	PersentaseTerjualPct float64 `json:"persentase_terjual_pct"`
	PersentaseRevenuePct float64 `json:"persentase_revenue_pct"`
}

type RangeHarga struct {
	RangeHarga           string  `json:"range_harga"`
	TotalTerjual         int     `json:"total_terjual"`
	Revenue              float64 `json:"revenue"`
	TotalOrder           int     `json:"total_order"`
	KontribusiRevenuePct float64 `json:"kontribusi_revenue_pct"`
}

type PerformaInduk struct {
	SKUInduk             string  `json:"sku_induk"`
	NamaProduk           string  `json:"nama_produk"`
	TotalOrder           int     `json:"total_order"`
	TotalQty             int     `json:"total_qty"`
	Revenue              float64 `json:"revenue"`
	ProcessingTime       string  `json:"processing_time"`
	TotalReturn          int     `json:"total_return"`
	ReturnRate           string  `json:"return_rate"`
	DemandStatus         string  `json:"demand_status"`
	ProcessingStatus     string  `json:"processing_status"`
	KontribusiRevenuePct float64 `json:"kontribusi_revenue_pct"`
}

type PerformaVariasi struct {
	SKUInduk             string  `json:"sku_induk"`
	NamaProduk           string  `json:"nama_produk"`
	NamaVariasi          string  `json:"nama_variasi"`
	TotalOrder           int     `json:"total_order"`
	TotalQty             int     `json:"total_qty"`
	Revenue              float64 `json:"revenue"`
	ProcessingTime       string  `json:"processing_time"`
	TotalReturn          int     `json:"total_return"`
	ReturnRate           string  `json:"return_rate"`
	DemandStatus         string  `json:"demand_status"`
	ProcessingStatus     string  `json:"processing_status"`
	KontribusiRevenuePct float64 `json:"kontribusi_revenue_pct"`
}

type DailyRevenue struct {
	Tanggal  string  `json:"tanggal"`
	Revenue  float64 `json:"revenue"`
	TotalQty int     `json:"total_qty"`
}

type DailyProductDetail struct {
	NamaProduk  string  `json:"nama_produk"`
	NamaVariasi string  `json:"nama_variasi"`
	Qty         int     `json:"qty"`
	Revenue     float64 `json:"revenue"`
}

type SalesProDashboardData struct {
	MovingSalesInduk   []MovingSalesInduk   `json:"moving_sales_induk"`
	MovingSalesVariasi []MovingSalesVariasi `json:"moving_sales_variasi"`
	VariasiTerlaris    []VariasiTerlaris    `json:"variasi_terlaris"`
	RangeHarga         []RangeHarga         `json:"range_harga"`
	PerformaInduk      []PerformaInduk      `json:"performa_induk"`
	PerformaVariasi    []PerformaVariasi    `json:"performa_variasi"`
	IndukTerlaris      []IndukTerlaris      `json:"induk_terlaris"`
	DailyRevenueTrend  []DailyRevenue       `json:"daily_revenue_trend"`
	TotalIklan         float64              `json:"total_iklan"`
}
