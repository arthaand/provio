package growth

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
)

// SalesPeriodMetrics holds aggregated order and net-sales performance for one date window.
type SalesPeriodMetrics struct {
	From            string  `json:"from"`
	To              string  `json:"to"`
	Days            int     `json:"days"`
	ValidOrders     int     `json:"valid_orders"`
	CancelledOrders int     `json:"cancelled_orders"`
	ItemSales       float64 `json:"item_sales"`
	Refunds         float64 `json:"refunds"`
	NetSales        float64 `json:"net_sales"`
	SalesPerDay     float64 `json:"sales_per_day"`
	OrdersPerDay    float64 `json:"orders_per_day"`
	AOV             float64 `json:"aov"`
}

// SalesDecomposition explains NetSalesDelta additively across calendar-day gap,
// daily order volume shift, and AOV (average order value) shift.
type SalesDecomposition struct {
	TotalDelta           float64 `json:"total_delta"`
	DayGapEffect         float64 `json:"day_gap_effect"`
	OrderVolumeEffect    float64 `json:"order_volume_effect"`
	AOVEffect            float64 `json:"aov_effect"`
	EqualDayRateDelta    float64 `json:"equal_day_rate_delta"`
	NetSalesDeltaPct     float64 `json:"net_sales_delta_pct"`
	SalesPerDayDelta     float64 `json:"sales_per_day_delta"`
	SalesPerDayDeltaPct  float64 `json:"sales_per_day_delta_pct"`
	OrdersPerDayDelta    float64 `json:"orders_per_day_delta"`
	OrdersPerDayDeltaPct float64 `json:"orders_per_day_delta_pct"`
	AOVDelta             float64 `json:"aov_delta"`
	AOVDeltaPct          float64 `json:"aov_delta_pct"`
	DayGap               int     `json:"day_gap"`
}

// StoreComparisonRow compares Period A vs Period B for a single store.
type StoreComparisonRow struct {
	SellerStoreID       string  `json:"seller_store_id"`
	StoreName           string  `json:"store_name"`
	StoreCode           string  `json:"store_code"`
	Platform            string  `json:"platform"`
	NetSalesA           float64 `json:"net_sales_a"`
	NetSalesB           float64 `json:"net_sales_b"`
	NetSalesDelta       float64 `json:"net_sales_delta"`
	NetSalesDeltaPct    float64 `json:"net_sales_delta_pct"`
	SalesPerDayA        float64 `json:"sales_per_day_a"`
	SalesPerDayB        float64 `json:"sales_per_day_b"`
	SalesPerDayDeltaPct float64 `json:"sales_per_day_delta_pct"`
	OrdersA             int     `json:"orders_a"`
	OrdersB             int     `json:"orders_b"`
	AOVA                float64 `json:"aov_a"`
	AOVB                float64 `json:"aov_b"`
	ShareOfDropPct      float64 `json:"share_of_drop_pct"`
}

// DailyComparisonPoint aligns day N of Period A and Period B side by side.
type DailyComparisonPoint struct {
	DayIndex   int     `json:"day_index"`
	DateA      string  `json:"date_a"`
	NetSalesA  float64 `json:"net_sales_a"`
	OrdersA    int     `json:"orders_a"`
	AdSpendA   float64 `json:"ad_spend_a"`
	AdRevenueA float64 `json:"ad_revenue_a"`
	DateB      string  `json:"date_b"`
	NetSalesB  float64 `json:"net_sales_b"`
	OrdersB    int     `json:"orders_b"`
	AdSpendB   float64 `json:"ad_spend_b"`
	AdRevenueB float64 `json:"ad_revenue_b"`
}

// SKUComparisonRow captures SKU-level sales changes together with live stock status,
// selling price shift, and product-level Shopee Ads metrics (spend, clicks, conversion, ROAS).
type SKUComparisonRow struct {
	SKU               string  `json:"sku"`
	ProductName       string  `json:"product_name"`
	VariationName     string  `json:"variation_name"`
	QtyA              int     `json:"qty_a"`
	QtyB              int     `json:"qty_b"`
	QtyDelta          int     `json:"qty_delta"`
	SalesA            float64 `json:"sales_a"`
	SalesB            float64 `json:"sales_b"`
	SalesDelta        float64 `json:"sales_delta"`
	SalesDeltaPct     float64 `json:"sales_delta_pct"`
	COGSA             float64 `json:"cogs_a"`
	COGSB             float64 `json:"cogs_b"`
	MktFeesA          float64 `json:"mkt_fees_a"`
	MktFeesB          float64 `json:"mkt_fees_b"`
	ProfitA           float64 `json:"profit_a"`
	ProfitB           float64 `json:"profit_b"`
	ProfitDelta       float64 `json:"profit_delta"`
	ProfitMarginA     float64 `json:"profit_margin_a"`
	ProfitMarginB     float64 `json:"profit_margin_b"`
	AvgPriceA         float64 `json:"avg_price_a"`
	AvgPriceB         float64 `json:"avg_price_b"`
	AvgPriceDeltaPct  float64 `json:"avg_price_delta_pct"`
	AdSpendA          float64 `json:"ad_spend_a"`
	AdSpendB          float64 `json:"ad_spend_b"`
	AdGMVA            float64 `json:"ad_gmv_a"`
	AdGMVB            float64 `json:"ad_gmv_b"`
	AdROASA           float64 `json:"ad_roas_a"`
	AdROASB           float64 `json:"ad_roas_b"`
	AdImpressionsA    int64   `json:"ad_impressions_a"`
	AdImpressionsB    int64   `json:"ad_impressions_b"`
	AdClicksA         int64   `json:"ad_clicks_a"`
	AdClicksB         int64   `json:"ad_clicks_b"`
	AdCTRA            float64 `json:"ad_ctr_a"`
	AdCTRB            float64 `json:"ad_ctr_b"`
	AdOrdersA         int64   `json:"ad_orders_a"`
	AdOrdersB         int64   `json:"ad_orders_b"`
	AdConvRateA       float64 `json:"ad_conv_rate_a"`
	AdConvRateB       float64 `json:"ad_conv_rate_b"`
	OnHandStock       int     `json:"on_hand_stock"`
	AvailableStock    int     `json:"available_stock"`
	ShopeeReportedQty int     `json:"shopee_reported_qty"`
	DriverTag         string  `json:"driver_tag"` // STOK_HABIS | STOK_MENIPIS | IKLAN_TURUN | KONVERSI_TURUN | HARGA_NAIK | TURUN_PERMINTAAN | NAIK
	DiagnosisReason   string  `json:"diagnosis_reason"`
}

// AdsPeriodMetrics summarizes Shopee Ads metrics across a date range.
type AdsPeriodMetrics struct {
	Impressions       int64   `json:"impressions"`
	Clicks            int64   `json:"clicks"`
	CTRPct            float64 `json:"ctr_pct"`
	Spend             float64 `json:"spend"`
	SpendPerDay       float64 `json:"spend_per_day"`
	Orders            int64   `json:"orders"`
	GMV               float64 `json:"gmv"`
	ROAS              float64 `json:"roas"`
	ConvRatePct       float64 `json:"conv_rate_pct"`
	CPA               float64 `json:"cpa"`
	AdShareOfSalesPct float64 `json:"ad_share_of_sales_pct"`
}

// AdsComparisonSummary compares Shopee Ads between Period A and Period B.
type AdsComparisonSummary struct {
	PeriodA             AdsPeriodMetrics `json:"period_a"`
	PeriodB             AdsPeriodMetrics `json:"period_b"`
	SpendDelta          float64          `json:"spend_delta"`
	SpendDeltaPct       float64          `json:"spend_delta_pct"`
	SpendPerDayDeltaPct float64          `json:"spend_per_day_delta_pct"`
	ImpressionsDeltaPct float64          `json:"impressions_delta_pct"`
	ClicksDeltaPct      float64          `json:"clicks_delta_pct"`
	OrdersDeltaPct      float64          `json:"orders_delta_pct"`
	GMVDelta            float64          `json:"gmv_delta"`
	GMVDeltaPct         float64          `json:"gmv_delta_pct"`
	ROASDelta           float64          `json:"roas_delta"`
	ConvRateDeltaPct    float64          `json:"conv_rate_delta_pct"`
}

// SalesInsightItem is an automated diagnostic takeaway shown at the top of the report.
type SalesInsightItem struct {
	Severity string `json:"severity"` // critical | warning | info | positive
	Category string `json:"category"` // PERUBAHAN_HARI | STORE | STOK_HABIS | PERMINTAAN | IKLAN | PRODUK_NAIK
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Impact   string `json:"impact,omitempty"`
}

// SalesAnalysisReport is the complete Period A vs Period B sales comparison response.
type SalesAnalysisReport struct {
	PeriodA            SalesPeriodMetrics     `json:"period_a"`
	PeriodB            SalesPeriodMetrics     `json:"period_b"`
	Comparison         SalesDecomposition     `json:"comparison"`
	Stores             []StoreComparisonRow   `json:"stores"`
	DailySeries        []DailyComparisonPoint `json:"daily_series"`
	TopDroppingSKUs    []SKUComparisonRow     `json:"top_dropping_skus"`
	StockoutSKUs       []SKUComparisonRow     `json:"stockout_skus"`
	TopGrowingSKUs     []SKUComparisonRow     `json:"top_growing_skus"`
	StockoutDropTotal  float64                `json:"stockout_drop_total"`
	LowStockDropTotal  float64                `json:"low_stock_drop_total"`
	DemandDropTotal    float64                `json:"demand_drop_total"`
	StockoutSKUCount   int                    `json:"stockout_sku_count"`
	DemandDropSKUCount int                    `json:"demand_drop_sku_count"`
	Ads                AdsComparisonSummary   `json:"ads"`
	Insights           []SalesInsightItem     `json:"insights"`
}

// GetSalesAnalysis compares two arbitrary date windows (Period A baseline vs Period B target)
// across revenue velocity, AOV, store contribution, daily trend, SKU root-causes (stockout vs
// demand drop), and Shopee Ads performance.
func (m *Module) GetSalesAnalysis(ctx context.Context, merchantID, storeID, fromA, toA, fromB, toB string) (SalesAnalysisReport, error) {
	loc := jakartaLocation()
	startA, endA, startB, endB, err := resolveSalesAnalysisPeriods(time.Now().In(loc), fromA, toA, fromB, toB, loc)
	if err != nil {
		return SalesAnalysisReport{}, err
	}

	daysA := inclusiveDays(startA, endA)
	daysB := inclusiveDays(startB, endB)
	fA, tA := startA.Format("2006-01-02"), endA.Format("2006-01-02")
	fB, tB := startB.Format("2006-01-02"), endB.Format("2006-01-02")

	rep := SalesAnalysisReport{
		PeriodA:         SalesPeriodMetrics{From: fA, To: tA, Days: daysA},
		PeriodB:         SalesPeriodMetrics{From: fB, To: tB, Days: daysB},
		Stores:          []StoreComparisonRow{},
		DailySeries:     []DailyComparisonPoint{},
		TopDroppingSKUs: []SKUComparisonRow{},
		StockoutSKUs:    []SKUComparisonRow{},
		TopGrowingSKUs:  []SKUComparisonRow{},
		Insights:        []SalesInsightItem{},
	}

	allowedUUIDs, filterByUUIDs, emptyAccess, err := m.resolveAllowedStoreUUIDs(ctx, merchantID, storeID)
	if err != nil {
		return rep, fmt.Errorf("resolve stores: %w", err)
	}
	if emptyAccess {
		rep.Comparison = computeSalesDecomposition(rep.PeriodA, rep.PeriodB)
		rep.Insights = buildSalesInsights(rep)
		return rep, nil
	}

	// 1. Store-level comparison (Period A vs Period B)
	stores, sumA, sumB, err := m.querySalesByStore(ctx, merchantID, fA, tA, fB, tB, daysA, daysB, allowedUUIDs, filterByUUIDs)
	if err != nil {
		return rep, err
	}
	rep.PeriodA = finalizePeriodMetrics(rep.PeriodA, sumA.validOrders, sumA.cancelledOrders, sumA.itemSales, sumA.refunds)
	rep.PeriodB = finalizePeriodMetrics(rep.PeriodB, sumB.validOrders, sumB.cancelledOrders, sumB.itemSales, sumB.refunds)
	rep.Comparison = computeSalesDecomposition(rep.PeriodA, rep.PeriodB)
	rep.Stores = stores

	// 2. Daily orders + ads series aligned by day index
	dailyMapA, dailyMapB, err := m.queryDailySalesAndAds(ctx, merchantID, fA, tA, fB, tB, allowedUUIDs, filterByUUIDs)
	if err != nil {
		return rep, err
	}
	rep.DailySeries = alignDailyComparison(startA, daysA, dailyMapA, startB, daysB, dailyMapB)

	// 3. SKU comparison + live inventory status
	skuRes, err := m.querySKUComparison(ctx, merchantID, fA, tA, fB, tB, allowedUUIDs, filterByUUIDs)
	if err != nil {
		return rep, err
	}
	rep.TopDroppingSKUs = skuRes.topDropping
	rep.StockoutSKUs = skuRes.stockoutSKUs
	rep.TopGrowingSKUs = skuRes.topGrowing
	rep.StockoutDropTotal = skuRes.stockoutDropTotal
	rep.LowStockDropTotal = skuRes.lowStockDropTotal
	rep.DemandDropTotal = skuRes.demandDropTotal
	rep.StockoutSKUCount = skuRes.stockoutSKUCount
	rep.DemandDropSKUCount = skuRes.demandDropSKUCount

	// 4. Shopee Ads comparison
	adsA, err := m.queryAdsPeriodMetrics(ctx, merchantID, fA, tA, daysA, rep.PeriodA.NetSales, allowedUUIDs, filterByUUIDs)
	if err != nil {
		return rep, err
	}
	adsB, err := m.queryAdsPeriodMetrics(ctx, merchantID, fB, tB, daysB, rep.PeriodB.NetSales, allowedUUIDs, filterByUUIDs)
	if err != nil {
		return rep, err
	}
	rep.Ads = buildAdsComparison(adsA, adsB)

	// 5. Diagnostic insights
	rep.Insights = buildSalesInsights(rep)
	return rep, nil
}

func jakartaLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

func resolveSalesAnalysisPeriods(now time.Time, fromA, toA, fromB, toB string, loc *time.Location) (time.Time, time.Time, time.Time, time.Time, error) {
	fromA, toA = strings.TrimSpace(fromA), strings.TrimSpace(toA)
	fromB, toB = strings.TrimSpace(fromB), strings.TrimSpace(toB)

	if fromA == "" && toA == "" && fromB == "" && toB == "" {
		// Default: compare previous month MTD vs current month MTD (same calendar day count)
		curEnd := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		curStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		prevMonth := curStart.AddDate(0, -1, 0)
		prevLastDay := curStart.AddDate(0, 0, -1).Day()
		prevEndDay := now.Day()
		if prevEndDay > prevLastDay {
			prevEndDay = prevLastDay
		}
		prevStart := time.Date(prevMonth.Year(), prevMonth.Month(), 1, 0, 0, 0, 0, loc)
		prevEnd := time.Date(prevMonth.Year(), prevMonth.Month(), prevEndDay, 0, 0, 0, 0, loc)
		return prevStart, prevEnd, curStart, curEnd, nil
	}

	if fromA == "" || toA == "" || fromB == "" || toB == "" {
		return time.Time{}, time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: from_a, to_a, from_b, and to_b are required", ErrInvalidInput)
	}

	sA, err := time.ParseInLocation("2006-01-02", fromA, loc)
	if err != nil {
		return time.Time{}, time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: invalid from_a date format", ErrInvalidInput)
	}
	eA, err := time.ParseInLocation("2006-01-02", toA, loc)
	if err != nil {
		return time.Time{}, time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: invalid to_a date format", ErrInvalidInput)
	}
	sB, err := time.ParseInLocation("2006-01-02", fromB, loc)
	if err != nil {
		return time.Time{}, time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: invalid from_b date format", ErrInvalidInput)
	}
	eB, err := time.ParseInLocation("2006-01-02", toB, loc)
	if err != nil {
		return time.Time{}, time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: invalid to_b date format", ErrInvalidInput)
	}
	if eA.Before(sA) || eB.Before(sB) {
		return time.Time{}, time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: end date must be >= start date", ErrInvalidInput)
	}
	if inclusiveDays(sA, eA) > 366 || inclusiveDays(sB, eB) > 366 {
		return time.Time{}, time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: date range must not exceed 366 days per period", ErrInvalidInput)
	}
	return sA, eA, sB, eB, nil
}

func inclusiveDays(from, to time.Time) int {
	days := int(to.Sub(from).Hours()/24) + 1
	if days < 1 {
		return 1
	}
	return days
}

func (m *Module) resolveAllowedStoreUUIDs(ctx context.Context, merchantID, storeRef string) ([]string, bool, bool, error) {
	storeUUID, err := m.resolveStoreUUID(ctx, merchantID, storeRef)
	if err != nil {
		return nil, false, false, err
	}
	_, restricted := ctx.Value(growthAllowedStoresKey{}).(map[string]bool)
	if !restricted && storeUUID == "" {
		return nil, false, false, nil
	}

	rows, err := m.pool.Query(ctx, `
		SELECT id::text, COALESCE(store_code, '')
		FROM commerce.seller_stores
		WHERE seller_id = $1`, merchantID)
	if err != nil {
		return nil, false, false, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id, code string
		if rows.Scan(&id, &code) != nil {
			continue
		}
		if !StoreAllowedInContext(ctx, id, code) {
			continue
		}
		if storeUUID != "" && id != storeUUID {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, true, true, nil
	}
	return ids, true, false, nil
}

type periodTotals struct {
	validOrders     int
	cancelledOrders int
	itemSales       float64
	refunds         float64
}

func finalizePeriodMetrics(base SalesPeriodMetrics, validOrders, cancelledOrders int, itemSales, refunds float64) SalesPeriodMetrics {
	net := math.Round(itemSales - refunds)
	base.ValidOrders = validOrders
	base.CancelledOrders = cancelledOrders
	base.ItemSales = math.Round(itemSales)
	base.Refunds = math.Round(refunds)
	base.NetSales = net
	if base.Days > 0 {
		base.SalesPerDay = math.Round(net / float64(base.Days))
		base.OrdersPerDay = math.Round((float64(validOrders)/float64(base.Days))*100) / 100
	}
	if validOrders > 0 {
		base.AOV = math.Round(net / float64(validOrders))
	}
	return base
}

func computeSalesDecomposition(a, b SalesPeriodMetrics) SalesDecomposition {
	totalDelta := math.Round(b.NetSales - a.NetSales)
	dA := float64(max(1, a.Days))
	dB := float64(max(1, b.Days))

	rateA := a.NetSales / dA
	rateB := b.NetSales / dB
	ordRateA := float64(a.ValidOrders) / dA
	ordRateB := float64(b.ValidOrders) / dB

	var exactAOVA float64
	if a.ValidOrders > 0 {
		exactAOVA = a.NetSales / float64(a.ValidOrders)
	}

	dayGapEffect := float64(b.Days-a.Days) * rateA
	var orderVolEffect float64
	switch {
	case a.ValidOrders == 0 && b.ValidOrders > 0:
		orderVolEffect = b.NetSales
	case b.ValidOrders == 0 && a.ValidOrders > 0:
		orderVolEffect = -dB * rateA
	default:
		orderVolEffect = dB * (ordRateB - ordRateA) * exactAOVA
	}

	// Keep additive consistency after rounding (remainder goes to AOV effect unless B has 0 orders).
	dayRounded := math.Round(dayGapEffect)
	volRounded := math.Round(orderVolEffect)
	aovRounded := totalDelta - dayRounded - volRounded
	if b.ValidOrders == 0 {
		aovRounded = 0
		volRounded = totalDelta - dayRounded
	}

	return SalesDecomposition{
		TotalDelta:           totalDelta,
		DayGapEffect:         dayRounded,
		OrderVolumeEffect:    volRounded,
		AOVEffect:            aovRounded,
		EqualDayRateDelta:    math.Round(dB * (rateB - rateA)),
		NetSalesDeltaPct:     pctDelta(a.NetSales, b.NetSales),
		SalesPerDayDelta:     math.Round(b.SalesPerDay - a.SalesPerDay),
		SalesPerDayDeltaPct:  pctDelta(a.SalesPerDay, b.SalesPerDay),
		OrdersPerDayDelta:    math.Round((b.OrdersPerDay-a.OrdersPerDay)*100) / 100,
		OrdersPerDayDeltaPct: pctDelta(a.OrdersPerDay, b.OrdersPerDay),
		AOVDelta:             math.Round(b.AOV - a.AOV),
		AOVDeltaPct:          pctDelta(a.AOV, b.AOV),
		DayGap:               b.Days - a.Days,
	}
}

func pctDelta(prev, cur float64) float64 {
	if prev == 0 {
		if cur == 0 {
			return 0
		}
		return 100
	}
	return math.Round(((cur-prev)/math.Abs(prev))*1000) / 10
}
