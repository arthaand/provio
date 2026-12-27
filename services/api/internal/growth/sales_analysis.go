package growth

import (
	"context"
	"fmt"
	"math"
	"sort"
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
	TotalDelta          float64 `json:"total_delta"`
	DayGapEffect        float64 `json:"day_gap_effect"`
	OrderVolumeEffect   float64 `json:"order_volume_effect"`
	AOVEffect           float64 `json:"aov_effect"`
	EqualDayRateDelta   float64 `json:"equal_day_rate_delta"`
	NetSalesDeltaPct    float64 `json:"net_sales_delta_pct"`
	SalesPerDayDelta    float64 `json:"sales_per_day_delta"`
	SalesPerDayDeltaPct float64 `json:"sales_per_day_delta_pct"`
	OrdersPerDayDelta   float64 `json:"orders_per_day_delta"`
	OrdersPerDayDeltaPct float64 `json:"orders_per_day_delta_pct"`
	AOVDelta            float64 `json:"aov_delta"`
	AOVDeltaPct         float64 `json:"aov_delta_pct"`
	DayGap              int     `json:"day_gap"`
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
	Impressions      int64   `json:"impressions"`
	Clicks           int64   `json:"clicks"`
	CTRPct           float64 `json:"ctr_pct"`
	Spend            float64 `json:"spend"`
	SpendPerDay      float64 `json:"spend_per_day"`
	Orders           int64   `json:"orders"`
	GMV              float64 `json:"gmv"`
	ROAS             float64 `json:"roas"`
	ConvRatePct      float64 `json:"conv_rate_pct"`
	CPA              float64 `json:"cpa"`
	AdShareOfSalesPct float64 `json:"ad_share_of_sales_pct"`
}

// AdsComparisonSummary compares Shopee Ads between Period A and Period B.
type AdsComparisonSummary struct {
	PeriodA               AdsPeriodMetrics `json:"period_a"`
	PeriodB               AdsPeriodMetrics `json:"period_b"`
	SpendDelta            float64          `json:"spend_delta"`
	SpendDeltaPct         float64          `json:"spend_delta_pct"`
	SpendPerDayDeltaPct   float64          `json:"spend_per_day_delta_pct"`
	ImpressionsDeltaPct   float64          `json:"impressions_delta_pct"`
	ClicksDeltaPct        float64          `json:"clicks_delta_pct"`
	OrdersDeltaPct        float64          `json:"orders_delta_pct"`
	GMVDelta              float64          `json:"gmv_delta"`
	GMVDeltaPct           float64          `json:"gmv_delta_pct"`
	ROASDelta             float64          `json:"roas_delta"`
	ConvRateDeltaPct      float64          `json:"conv_rate_delta_pct"`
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
		FROM inventory.seller_stores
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

func (m *Module) querySalesByStore(
	ctx context.Context,
	merchantID, fA, tA, fB, tB string,
	daysA, daysB int,
	allowedUUIDs []string,
	filterByUUIDs bool,
) ([]StoreComparisonRow, periodTotals, periodTotals, error) {
	rows, err := m.pool.Query(ctx, `
		WITH scoped_orders AS (
			SELECT
				o.id,
				o.seller_store_id,
				o.sales_channel_id,
				o.order_status,
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date AS local_date,
				CASE
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date THEN 'A'
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date THEN 'B'
					ELSE ''
				END AS period_tag
			FROM inventory.orders o
			WHERE o.merchant_id = $1
			  AND (NOT $6::bool OR o.seller_store_id = ANY($7::uuid[]))
			  AND (
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
				OR (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date
			  )
		),
		item_sums AS (
			SELECT
				oi.order_id,
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0) - COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_sales
			FROM inventory.order_items oi
			JOIN scoped_orders so ON so.id = oi.order_id
			WHERE oi.merchant_id = $1
			  AND so.order_status NOT IN ('CANCELLED', 'UNPAID')
			GROUP BY oi.order_id
		),
		store_agg AS (
			SELECT
				so.seller_store_id,
				COALESCE(MAX(sc.code), 'SHOPEE') AS platform,
				COUNT(*) FILTER (WHERE so.period_tag = 'A' AND so.order_status NOT IN ('CANCELLED', 'UNPAID'))::int AS orders_a,
				COUNT(*) FILTER (WHERE so.period_tag = 'B' AND so.order_status NOT IN ('CANCELLED', 'UNPAID'))::int AS orders_b,
				COUNT(*) FILTER (WHERE so.period_tag = 'A' AND so.order_status = 'CANCELLED')::int AS cancelled_a,
				COUNT(*) FILTER (WHERE so.period_tag = 'B' AND so.order_status = 'CANCELLED')::int AS cancelled_b,
				COALESCE(SUM(COALESCE(isum.item_sales, 0)) FILTER (WHERE so.period_tag = 'A' AND so.order_status NOT IN ('CANCELLED', 'UNPAID')), 0)::float8 AS item_sales_a,
				COALESCE(SUM(COALESCE(isum.item_sales, 0)) FILTER (WHERE so.period_tag = 'B' AND so.order_status NOT IN ('CANCELLED', 'UNPAID')), 0)::float8 AS item_sales_b,
				COALESCE(SUM(COALESCE(mfd.refund_amount, 0)) FILTER (WHERE so.period_tag = 'A' AND so.order_status NOT IN ('CANCELLED', 'UNPAID')), 0)::float8 AS refunds_a,
				COALESCE(SUM(COALESCE(mfd.refund_amount, 0)) FILTER (WHERE so.period_tag = 'B' AND so.order_status NOT IN ('CANCELLED', 'UNPAID')), 0)::float8 AS refunds_b
			FROM scoped_orders so
			LEFT JOIN inventory.sales_channels sc ON sc.id = so.sales_channel_id
			LEFT JOIN item_sums isum ON isum.order_id = so.id
			LEFT JOIN inventory.marketplace_fee_details mfd ON mfd.order_id = so.id AND mfd.merchant_id = $1
			WHERE so.period_tag <> ''
			GROUP BY so.seller_store_id
		)
		SELECT
			COALESCE(sa.seller_store_id::text, ''),
			COALESCE(NULLIF(ss.store_name, ''), ss.store_code, 'No Store'),
			COALESCE(ss.store_code, ''),
			sa.platform,
			sa.orders_a, sa.orders_b,
			sa.cancelled_a, sa.cancelled_b,
			sa.item_sales_a, sa.item_sales_b,
			sa.refunds_a, sa.refunds_b
		FROM store_agg sa
		LEFT JOIN inventory.seller_stores ss ON ss.id = sa.seller_store_id AND ss.seller_id = $1`,
		merchantID, fA, tA, fB, tB, filterByUUIDs, allowedUUIDs)
	if err != nil {
		return nil, periodTotals{}, periodTotals{}, fmt.Errorf("sales by store: %w", err)
	}
	defer rows.Close()

	var out []StoreComparisonRow
	var sumA, sumB periodTotals
	var totalDropOnly float64

	for rows.Next() {
		var r StoreComparisonRow
		var oA, oB, cA, cB int
		var iA, iB, rA, rB float64
		if err := rows.Scan(
			&r.SellerStoreID, &r.StoreName, &r.StoreCode, &r.Platform,
			&oA, &oB, &cA, &cB, &iA, &iB, &rA, &rB,
		); err != nil {
			return nil, periodTotals{}, periodTotals{}, fmt.Errorf("scan store row: %w", err)
		}
		sumA.validOrders += oA
		sumA.cancelledOrders += cA
		sumA.itemSales += iA
		sumA.refunds += rA

		sumB.validOrders += oB
		sumB.cancelledOrders += cB
		sumB.itemSales += iB
		sumB.refunds += rB

		r.OrdersA = oA
		r.OrdersB = oB
		r.NetSalesA = math.Round(iA - rA)
		r.NetSalesB = math.Round(iB - rB)
		r.NetSalesDelta = math.Round(r.NetSalesB - r.NetSalesA)
		r.NetSalesDeltaPct = pctDelta(r.NetSalesA, r.NetSalesB)
		if daysA > 0 {
			r.SalesPerDayA = math.Round(r.NetSalesA / float64(daysA))
		}
		if daysB > 0 {
			r.SalesPerDayB = math.Round(r.NetSalesB / float64(daysB))
		}
		r.SalesPerDayDeltaPct = pctDelta(r.SalesPerDayA, r.SalesPerDayB)
		if oA > 0 {
			r.AOVA = math.Round(r.NetSalesA / float64(oA))
		}
		if oB > 0 {
			r.AOVB = math.Round(r.NetSalesB / float64(oB))
		}
		if r.NetSalesDelta < 0 {
			totalDropOnly += -r.NetSalesDelta
		}
		out = append(out, r)
	}

	for i := range out {
		if totalDropOnly > 0 && out[i].NetSalesDelta < 0 {
			out[i].ShareOfDropPct = math.Round(((-out[i].NetSalesDelta)/totalDropOnly)*1000) / 10
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return math.Abs(out[i].NetSalesDelta) > math.Abs(out[j].NetSalesDelta)
	})
	return out, sumA, sumB, nil
}

type dailySalesAd struct {
	netSales  float64
	orders    int
	adSpend   float64
	adRevenue float64
}

func (m *Module) queryDailySalesAndAds(
	ctx context.Context,
	merchantID, fA, tA, fB, tB string,
	allowedUUIDs []string,
	filterByUUIDs bool,
) (map[string]dailySalesAd, map[string]dailySalesAd, error) {
	mapA := map[string]dailySalesAd{}
	mapB := map[string]dailySalesAd{}

	rows, err := m.pool.Query(ctx, `
		WITH scoped_orders AS (
			SELECT
				o.id,
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date AS local_date,
				CASE
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date THEN 'A'
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date THEN 'B'
					ELSE ''
				END AS period_tag
			FROM inventory.orders o
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (NOT $6::bool OR o.seller_store_id = ANY($7::uuid[]))
			  AND (
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
				OR (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date
			  )
		),
		item_sums AS (
			SELECT
				oi.order_id,
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0) - COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_sales
			FROM inventory.order_items oi
			JOIN scoped_orders so ON so.id = oi.order_id
			WHERE oi.merchant_id = $1
			GROUP BY oi.order_id
		)
		SELECT
			so.period_tag,
			so.local_date::text,
			COUNT(*)::int,
			COALESCE(SUM(COALESCE(isum.item_sales, 0) - COALESCE(mfd.refund_amount, 0)), 0)::float8
		FROM scoped_orders so
		LEFT JOIN item_sums isum ON isum.order_id = so.id
		LEFT JOIN inventory.marketplace_fee_details mfd ON mfd.order_id = so.id AND mfd.merchant_id = $1
		WHERE so.period_tag <> ''
		GROUP BY so.period_tag, so.local_date`,
		merchantID, fA, tA, fB, tB, filterByUUIDs, allowedUUIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("daily sales: %w", err)
	}
	for rows.Next() {
		var tag, dt string
		var ord int
		var net float64
		if rows.Scan(&tag, &dt, &ord, &net) == nil {
			target := mapA
			if tag == "B" {
				target = mapB
			}
			cur := target[dt]
			cur.orders = ord
			cur.netSales = math.Round(net)
			target[dt] = cur
		}
	}
	rows.Close()

	adRows, err := m.pool.Query(ctx, `
		SELECT
			CASE
				WHEN d.date BETWEEN $2::date AND $3::date THEN 'A'
				WHEN d.date BETWEEN $4::date AND $5::date THEN 'B'
				ELSE ''
			END AS period_tag,
			d.date::text,
			COALESCE(SUM(d.expense), 0)::float8,
			COALESCE(SUM(d.broad_gmv), 0)::float8
		FROM insight.shopee_ads_daily d
		JOIN inventory.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND (NOT $6::bool OR ca.seller_store_id = ANY($7::uuid[]))
		  AND (d.date BETWEEN $2::date AND $3::date OR d.date BETWEEN $4::date AND $5::date)
		GROUP BY 1, d.date`,
		merchantID, fA, tA, fB, tB, filterByUUIDs, allowedUUIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("daily ads: %w", err)
	}
	for adRows.Next() {
		var tag, dt string
		var spend, gmv float64
		if adRows.Scan(&tag, &dt, &spend, &gmv) == nil && tag != "" {
			target := mapA
			if tag == "B" {
				target = mapB
			}
			cur := target[dt]
			cur.adSpend = math.Round(spend)
			cur.adRevenue = math.Round(gmv)
			target[dt] = cur
		}
	}
	adRows.Close()

	return mapA, mapB, nil
}

func alignDailyComparison(startA time.Time, daysA int, mapA map[string]dailySalesAd, startB time.Time, daysB int, mapB map[string]dailySalesAd) []DailyComparisonPoint {
	maxDays := max(daysA, daysB)
	out := make([]DailyComparisonPoint, 0, maxDays)
	for i := 0; i < maxDays; i++ {
		pt := DailyComparisonPoint{DayIndex: i + 1}
		if i < daysA {
			dt := startA.AddDate(0, 0, i).Format("2006-01-02")
			pt.DateA = dt
			if v, ok := mapA[dt]; ok {
				pt.NetSalesA = v.netSales
				pt.OrdersA = v.orders
				pt.AdSpendA = v.adSpend
				pt.AdRevenueA = v.adRevenue
			}
		}
		if i < daysB {
			dt := startB.AddDate(0, 0, i).Format("2006-01-02")
			pt.DateB = dt
			if v, ok := mapB[dt]; ok {
				pt.NetSalesB = v.netSales
				pt.OrdersB = v.orders
				pt.AdSpendB = v.adSpend
				pt.AdRevenueB = v.adRevenue
			}
		}
		out = append(out, pt)
	}
	return out
}

type skuComparisonBundle struct {
	topDropping        []SKUComparisonRow
	stockoutSKUs       []SKUComparisonRow
	topGrowing         []SKUComparisonRow
	stockoutDropTotal  float64
	lowStockDropTotal  float64
	demandDropTotal    float64
	stockoutSKUCount   int
	demandDropSKUCount int
}

func (m *Module) querySKUComparison(
	ctx context.Context,
	merchantID, fA, tA, fB, tB string,
	allowedUUIDs []string,
	filterByUUIDs bool,
) (skuComparisonBundle, error) {
	rows, err := m.pool.Query(ctx, `
		WITH scoped_orders AS (
			SELECT
				o.id,
				CASE
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date THEN 'A'
					WHEN (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date THEN 'B'
					ELSE ''
				END AS period_tag,
				(
					COALESCE(mfd.commission_fee, 0)
					+ COALESCE(mfd.service_fee, 0)
					+ COALESCE(mfd.seller_transaction_fee, 0)
					+ COALESCE(mfd.processing_fee, 0)
					+ COALESCE(mfd.tax_withheld, 0)
					+ COALESCE(mfd.affiliate_fee, 0)
					+ COALESCE(mfd.shipping_program_fee, 0)
					+ COALESCE(mfd.other_charges, 0)
					+ GREATEST(0, COALESCE(mfd.shipping_fee, 0) - COALESCE(mfd.shipping_rebate, 0))
					+ COALESCE(mfd.reverse_shipping_fee, 0)
					+ CASE WHEN mfd.processing_fee IS NULL THEN 0 ELSE COALESCE(mfd.voucher_from_seller, 0) END
					+ COALESCE(mfd.refund_amount, 0)
				)::float8 AS order_fees
			FROM inventory.orders o
			LEFT JOIN inventory.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (NOT $6::bool OR o.seller_store_id = ANY($7::uuid[]))
			  AND (
				(o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $2::date AND $3::date
				OR (o.order_date AT TIME ZONE 'Asia/Jakarta')::date BETWEEN $4::date AND $5::date
			  )
		),
		scoped_items AS (
			SELECT
				so.period_tag,
				COALESCE(NULLIF(oi.internal_sku, ''), NULLIF(oi.external_sku, ''), 'TANPA-SKU') AS sku_key,
				COALESCE(NULLIF(oi.product_name, ''), '') AS product_name,
				COALESCE(NULLIF(oi.variation_name, ''), '') AS variation_name,
				COALESCE(oi.product_id, pv.product_id) AS product_id,
				oi.quantity,
				(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0) - COALESCE(oi.seller_discount, 0))::float8 AS line_sales,
				(oi.quantity * COALESCE(pv.cost_price, 0))::float8 AS line_cogs,
				so.order_fees,
				SUM(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0) - COALESCE(oi.seller_discount, 0)) OVER (PARTITION BY so.id)::float8 AS ord_sales
			FROM scoped_orders so
			JOIN inventory.order_items oi ON oi.order_id = so.id AND oi.merchant_id = $1
			LEFT JOIN inventory.product_variants pv ON pv.merchant_id = $1 AND (pv.id = oi.variant_id OR (oi.variant_id IS NULL AND pv.sku = oi.internal_sku))
			WHERE so.period_tag <> ''
		),
		sku_agg AS (
			SELECT
				sku_key,
				MAX(product_name) AS product_name,
				MAX(variation_name) AS variation_name,
				(ARRAY_AGG(product_id) FILTER (WHERE product_id IS NOT NULL))[1] AS product_id,
				COALESCE(SUM(quantity) FILTER (WHERE period_tag = 'A'), 0)::int AS qty_a,
				COALESCE(SUM(quantity) FILTER (WHERE period_tag = 'B'), 0)::int AS qty_b,
				COALESCE(SUM(line_sales) FILTER (WHERE period_tag = 'A'), 0)::float8 AS sales_a,
				COALESCE(SUM(line_sales) FILTER (WHERE period_tag = 'B'), 0)::float8 AS sales_b,
				COALESCE(SUM(line_cogs) FILTER (WHERE period_tag = 'A'), 0)::float8 AS cogs_a,
				COALESCE(SUM(line_cogs) FILTER (WHERE period_tag = 'B'), 0)::float8 AS cogs_b,
				COALESCE(SUM(CASE WHEN ord_sales > 0 THEN order_fees * (line_sales / ord_sales) ELSE 0 END) FILTER (WHERE period_tag = 'A'), 0)::float8 AS mkt_fees_a,
				COALESCE(SUM(CASE WHEN ord_sales > 0 THEN order_fees * (line_sales / ord_sales) ELSE 0 END) FILTER (WHERE period_tag = 'B'), 0)::float8 AS mkt_fees_b
			FROM scoped_items
			GROUP BY sku_key
		),
		camp_prod_map AS (
			SELECT DISTINCT
				cpm.channel_account_id,
				c.campaign_id,
				pv.product_id
			FROM insight.shopee_ads_campaigns c
			JOIN inventory.channel_product_mappings cpm
			  ON cpm.merchant_id = c.merchant_id
			 AND cpm.channel_account_id = c.channel_account_id
			 AND c.item_ids IS NOT NULL
			 AND cardinality(c.item_ids) > 0
			 AND cpm.external_product_id = c.item_ids[1]::text
			JOIN inventory.product_variants pv
			  ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
			WHERE c.merchant_id = $1
		),
		prod_ads AS (
			SELECT
				m.product_id,
				COALESCE(SUM(d.expense) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::float8 AS spend_a,
				COALESCE(SUM(d.expense) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::float8 AS spend_b,
				COALESCE(SUM(d.broad_gmv) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::float8 AS gmv_a,
				COALESCE(SUM(d.broad_gmv) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::float8 AS gmv_b,
				COALESCE(SUM(d.impressions) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::bigint AS impr_a,
				COALESCE(SUM(d.impressions) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::bigint AS impr_b,
				COALESCE(SUM(d.clicks) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::bigint AS clicks_a,
				COALESCE(SUM(d.clicks) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::bigint AS clicks_b,
				COALESCE(SUM(d.broad_orders) FILTER (WHERE d.date BETWEEN $2::date AND $3::date), 0)::bigint AS ord_a,
				COALESCE(SUM(d.broad_orders) FILTER (WHERE d.date BETWEEN $4::date AND $5::date), 0)::bigint AS ord_b
			FROM insight.shopee_ads_campaign_daily d
			JOIN inventory.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			JOIN camp_prod_map m ON m.channel_account_id = d.channel_account_id AND m.campaign_id = d.campaign_id
			WHERE d.merchant_id = $1
			  AND (NOT $6::bool OR ca.seller_store_id = ANY($7::uuid[]))
			  AND (d.date BETWEEN $2::date AND $3::date OR d.date BETWEEN $4::date AND $5::date)
			GROUP BY m.product_id
		),
		variant_stock AS (
			SELECT
				pv.sku AS sku_key,
				COALESCE(SUM(ib.on_hand), 0)::int AS on_hand,
				COALESCE(SUM(GREATEST(ib.on_hand - ib.reserved - ib.locked, 0)), 0)::int AS avail
			FROM inventory.product_variants pv
			LEFT JOIN inventory.inventory_balances ib ON ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id
			WHERE pv.merchant_id = $1
			GROUP BY pv.sku
		),
		channel_stock AS (
			SELECT
				pv.sku AS sku_key,
				COALESCE(MAX(cis.channel_reported_qty), -1)::int AS shopee_qty
			FROM inventory.channel_product_mappings cpm
			JOIN inventory.product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
			LEFT JOIN inventory.channel_inventory_snapshots cis ON cis.mapping_id = cpm.id AND cis.merchant_id = cpm.merchant_id
			WHERE cpm.merchant_id = $1
			GROUP BY pv.sku
		)
		SELECT
			sa.sku_key,
			sa.product_name,
			sa.variation_name,
			sa.qty_a, sa.qty_b,
			sa.sales_a, sa.sales_b,
			sa.cogs_a, sa.cogs_b,
			sa.mkt_fees_a, sa.mkt_fees_b,
			COALESCE(CASE WHEN sa.product_id IS NOT NULL THEN SUM(sa.sales_a) OVER (PARTITION BY sa.product_id) ELSE sa.sales_a END, 0)::float8 AS prod_sales_a,
			COALESCE(CASE WHEN sa.product_id IS NOT NULL THEN SUM(sa.sales_b) OVER (PARTITION BY sa.product_id) ELSE sa.sales_b END, 0)::float8 AS prod_sales_b,
			COALESCE(pa.spend_a, 0)::float8, COALESCE(pa.spend_b, 0)::float8,
			COALESCE(pa.gmv_a, 0)::float8, COALESCE(pa.gmv_b, 0)::float8,
			COALESCE(pa.impr_a, 0)::bigint, COALESCE(pa.impr_b, 0)::bigint,
			COALESCE(pa.clicks_a, 0)::bigint, COALESCE(pa.clicks_b, 0)::bigint,
			COALESCE(pa.ord_a, 0)::bigint, COALESCE(pa.ord_b, 0)::bigint,
			COALESCE(vs.on_hand, 0)::int,
			COALESCE(vs.avail, 0)::int,
			COALESCE(cs.shopee_qty, -1)::int
		FROM sku_agg sa
		LEFT JOIN prod_ads pa ON pa.product_id = sa.product_id
		LEFT JOIN variant_stock vs ON vs.sku_key = sa.sku_key
		LEFT JOIN channel_stock cs ON cs.sku_key = sa.sku_key`,
		merchantID, fA, tA, fB, tB, filterByUUIDs, allowedUUIDs)
	if err != nil {
		return skuComparisonBundle{}, fmt.Errorf("sku comparison: %w", err)
	}
	defer rows.Close()

	var drops, stockouts, grows []SKUComparisonRow
	var res skuComparisonBundle

	for rows.Next() {
		var r SKUComparisonRow
		var prodSalesA, prodSalesB float64
		if err := rows.Scan(
			&r.SKU, &r.ProductName, &r.VariationName,
			&r.QtyA, &r.QtyB,
			&r.SalesA, &r.SalesB,
			&r.COGSA, &r.COGSB,
			&r.MktFeesA, &r.MktFeesB,
			&prodSalesA, &prodSalesB,
			&r.AdSpendA, &r.AdSpendB,
			&r.AdGMVA, &r.AdGMVB,
			&r.AdImpressionsA, &r.AdImpressionsB,
			&r.AdClicksA, &r.AdClicksB,
			&r.AdOrdersA, &r.AdOrdersB,
			&r.OnHandStock, &r.AvailableStock, &r.ShopeeReportedQty,
		); err != nil {
			return skuComparisonBundle{}, fmt.Errorf("scan sku row: %w", err)
		}
		allocAdA := 0.0
		if r.AdSpendA > 0 && prodSalesA > 0 {
			allocAdA = r.AdSpendA * (r.SalesA / prodSalesA) * 1.11
		}
		allocAdB := 0.0
		if r.AdSpendB > 0 && prodSalesB > 0 {
			allocAdB = r.AdSpendB * (r.SalesB / prodSalesB) * 1.11
		}

		r.SalesA = math.Round(r.SalesA)
		r.SalesB = math.Round(r.SalesB)
		r.COGSA = math.Round(r.COGSA)
		r.COGSB = math.Round(r.COGSB)
		r.MktFeesA = math.Round(r.MktFeesA)
		r.MktFeesB = math.Round(r.MktFeesB)
		r.ProfitA = math.Round(r.SalesA - r.COGSA - r.MktFeesA - allocAdA)
		r.ProfitB = math.Round(r.SalesB - r.COGSB - r.MktFeesB - allocAdB)
		r.ProfitDelta = math.Round(r.ProfitB - r.ProfitA)
		if r.SalesA > 0 {
			r.ProfitMarginA = math.Round((r.ProfitA/r.SalesA)*1000) / 10
		}
		if r.SalesB > 0 {
			r.ProfitMarginB = math.Round((r.ProfitB/r.SalesB)*1000) / 10
		}
		r.AdSpendA = math.Round(r.AdSpendA)
		r.AdSpendB = math.Round(r.AdSpendB)
		r.AdGMVA = math.Round(r.AdGMVA)
		r.AdGMVB = math.Round(r.AdGMVB)
		r.QtyDelta = r.QtyB - r.QtyA
		r.SalesDelta = math.Round(r.SalesB - r.SalesA)
		r.SalesDeltaPct = pctDelta(r.SalesA, r.SalesB)
		if r.QtyA > 0 {
			r.AvgPriceA = math.Round(r.SalesA / float64(r.QtyA))
		}
		if r.QtyB > 0 {
			r.AvgPriceB = math.Round(r.SalesB / float64(r.QtyB))
		}
		if r.AvgPriceA > 0 && r.AvgPriceB > 0 {
			r.AvgPriceDeltaPct = pctDelta(r.AvgPriceA, r.AvgPriceB)
		}
		if r.AdSpendA > 0 {
			r.AdROASA = math.Round((r.AdGMVA/r.AdSpendA)*100) / 100
		}
		if r.AdSpendB > 0 {
			r.AdROASB = math.Round((r.AdGMVB/r.AdSpendB)*100) / 100
		}
		if r.AdImpressionsA > 0 {
			r.AdCTRA = math.Round((float64(r.AdClicksA)/float64(r.AdImpressionsA))*10000) / 100
		}
		if r.AdImpressionsB > 0 {
			r.AdCTRB = math.Round((float64(r.AdClicksB)/float64(r.AdImpressionsB))*10000) / 100
		}
		if r.AdClicksA > 0 {
			r.AdConvRateA = math.Round((float64(r.AdOrdersA)/float64(r.AdClicksA))*10000) / 100
		}
		if r.AdClicksB > 0 {
			r.AdConvRateB = math.Round((float64(r.AdOrdersB)/float64(r.AdClicksB))*10000) / 100
		}

		if r.SalesDelta < 0 {
			switch {
			case r.AvailableStock <= 0:
				r.DriverTag = "STOK_HABIS"
				r.DiagnosisReason = "Stok gudang habis (available = 0)"
				res.stockoutDropTotal += -r.SalesDelta
				res.stockoutSKUCount++
				stockouts = append(stockouts, r)
			case r.AvailableStock <= 5:
				r.DriverTag = "STOK_MENIPIS"
				r.DiagnosisReason = fmt.Sprintf("Stok menipis (%d pcs tersisa)", r.AvailableStock)
				res.lowStockDropTotal += -r.SalesDelta
			case r.AdSpendA > 0 && (r.AdSpendB <= r.AdSpendA*0.7 || r.AdClicksB <= int64(float64(r.AdClicksA)*0.7)):
				r.DriverTag = "IKLAN_TURUN"
				r.DiagnosisReason = fmt.Sprintf("Spend iklan %+.0f%% & klik %+.0f%%", pctDelta(r.AdSpendA, r.AdSpendB), pctDelta(float64(r.AdClicksA), float64(r.AdClicksB)))
				res.demandDropTotal += -r.SalesDelta
				res.demandDropSKUCount++
			case r.AdConvRateA > 0 && r.AdClicksB > 0 && r.AdConvRateB <= r.AdConvRateA*0.75:
				r.DriverTag = "KONVERSI_TURUN"
				r.DiagnosisReason = fmt.Sprintf("Konversi klik turun %.2f%% → %.2f%%", r.AdConvRateA, r.AdConvRateB)
				res.demandDropTotal += -r.SalesDelta
				res.demandDropSKUCount++
			case r.AvgPriceDeltaPct >= 10:
				r.DriverTag = "HARGA_NAIK"
				r.DiagnosisReason = fmt.Sprintf("Harga rata-rata naik %+.1f%%", r.AvgPriceDeltaPct)
				res.demandDropTotal += -r.SalesDelta
				res.demandDropSKUCount++
			default:
				r.DriverTag = "TURUN_PERMINTAAN"
				r.DiagnosisReason = "Stok aman, permintaan/organik menurun"
				res.demandDropTotal += -r.SalesDelta
				res.demandDropSKUCount++
			}
			drops = append(drops, r)
		} else if r.SalesDelta > 0 {
			r.DriverTag = "NAIK"
			if r.AdGMVB > r.AdGMVA && r.AdSpendB > 0 {
				r.DiagnosisReason = fmt.Sprintf("Iklan & volume naik (%+d pcs)", r.QtyDelta)
			} else {
				r.DiagnosisReason = fmt.Sprintf("Volume naik %+d pcs", r.QtyDelta)
			}
			grows = append(grows, r)
		}
	}

	sort.Slice(drops, func(i, j int) bool { return drops[i].SalesDelta < drops[j].SalesDelta })
	sort.Slice(stockouts, func(i, j int) bool { return stockouts[i].SalesDelta < stockouts[j].SalesDelta })
	sort.Slice(grows, func(i, j int) bool { return grows[i].SalesDelta > grows[j].SalesDelta })

	if len(drops) > 30 {
		drops = drops[:30]
	}
	if len(stockouts) > 20 {
		stockouts = stockouts[:20]
	}
	if len(grows) > 15 {
		grows = grows[:15]
	}

	res.topDropping = drops
	res.stockoutSKUs = stockouts
	res.topGrowing = grows
	res.stockoutDropTotal = math.Round(res.stockoutDropTotal)
	res.lowStockDropTotal = math.Round(res.lowStockDropTotal)
	res.demandDropTotal = math.Round(res.demandDropTotal)
	return res, nil
}

func (m *Module) queryAdsPeriodMetrics(
	ctx context.Context,
	merchantID, from, to string,
	days int,
	periodNetSales float64,
	allowedUUIDs []string,
	filterByUUIDs bool,
) (AdsPeriodMetrics, error) {
	var out AdsPeriodMetrics
	var spend, gmv float64
	err := m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(d.impressions), 0)::bigint,
			COALESCE(SUM(d.clicks), 0)::bigint,
			COALESCE(SUM(d.expense), 0)::float8,
			COALESCE(SUM(d.broad_orders), 0)::bigint,
			COALESCE(SUM(d.broad_gmv), 0)::float8
		FROM insight.shopee_ads_daily d
		JOIN inventory.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND d.date BETWEEN $2::date AND $3::date
		  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))`,
		merchantID, from, to, filterByUUIDs, allowedUUIDs).
		Scan(&out.Impressions, &out.Clicks, &spend, &out.Orders, &gmv)
	if err != nil {
		return out, fmt.Errorf("ads period metrics: %w", err)
	}
	out.Spend = math.Round(spend)
	out.GMV = math.Round(gmv)
	if days > 0 {
		out.SpendPerDay = math.Round(out.Spend / float64(days))
	}
	if out.Impressions > 0 {
		out.CTRPct = math.Round((float64(out.Clicks)/float64(out.Impressions))*10000) / 100
	}
	if out.Clicks > 0 {
		out.ConvRatePct = math.Round((float64(out.Orders)/float64(out.Clicks))*10000) / 100
	}
	if out.Spend > 0 {
		out.ROAS = math.Round((out.GMV/out.Spend)*100) / 100
	}
	if out.Orders > 0 {
		out.CPA = math.Round(out.Spend / float64(out.Orders))
	}
	if periodNetSales > 0 {
		out.AdShareOfSalesPct = math.Round((out.GMV/periodNetSales)*1000) / 10
	}
	return out, nil
}

func buildAdsComparison(a, b AdsPeriodMetrics) AdsComparisonSummary {
	return AdsComparisonSummary{
		PeriodA:             a,
		PeriodB:             b,
		SpendDelta:          math.Round(b.Spend - a.Spend),
		SpendDeltaPct:       pctDelta(a.Spend, b.Spend),
		SpendPerDayDeltaPct: pctDelta(a.SpendPerDay, b.SpendPerDay),
		ImpressionsDeltaPct: pctDelta(float64(a.Impressions), float64(b.Impressions)),
		ClicksDeltaPct:      pctDelta(float64(a.Clicks), float64(b.Clicks)),
		OrdersDeltaPct:      pctDelta(float64(a.Orders), float64(b.Orders)),
		GMVDelta:            math.Round(b.GMV - a.GMV),
		GMVDeltaPct:         pctDelta(a.GMV, b.GMV),
		ROASDelta:           math.Round((b.ROAS-a.ROAS)*100) / 100,
		ConvRateDeltaPct:    math.Round((b.ConvRatePct-a.ConvRatePct)*100) / 100,
	}
}

func buildSalesInsights(rep SalesAnalysisReport) []SalesInsightItem {
	var items []SalesInsightItem
	c := rep.Comparison

	// 1. Day-count gap insight
	if c.DayGap != 0 && c.TotalDelta != 0 {
		share := math.Round(math.Abs(c.DayGapEffect) / math.Abs(c.TotalDelta) * 100)
		items = append(items, SalesInsightItem{
			Severity: "info",
			Category: "PERUBAHAN_HARI",
			Title:    fmt.Sprintf("Day-Count Difference (%dd vs %dd)", rep.PeriodA.Days, rep.PeriodB.Days),
			Detail: fmt.Sprintf(
				"Periode B lebih %s %d hari dibanding Periode A. Secara run-rate harian, perubahan murni penjualan/hari adalah %+.1f%% (%s → %s/hari).",
				ternaryStr(c.DayGap < 0, "pendek", "panjang"),
				absInt(c.DayGap),
				c.SalesPerDayDeltaPct,
				formatIDRPlain(rep.PeriodA.SalesPerDay),
				formatIDRPlain(rep.PeriodB.SalesPerDay),
			),
			Impact: fmt.Sprintf("%.0f%% selisih berasal dari beda jumlah hari", math.Min(100, share)),
		})
	}

	// 2. Main store driver
	if len(rep.Stores) > 0 && rep.Stores[0].NetSalesDelta < 0 {
		top := rep.Stores[0]
		items = append(items, SalesInsightItem{
			Severity: ternaryStr(top.ShareOfDropPct >= 60, "critical", "warning"),
			Category: "STORE",
			Title:    fmt.Sprintf("Drop Concentrated in %s", top.StoreName),
			Detail: fmt.Sprintf(
				"%s menyumbang %.1f%% dari total penurunan toko (omzet harian %s → %s/hari, %+.1f%%).",
				top.StoreName, top.ShareOfDropPct,
				formatIDRPlain(top.SalesPerDayA), formatIDRPlain(top.SalesPerDayB), top.SalesPerDayDeltaPct,
			),
			Impact: formatIDRPlain(top.NetSalesDelta),
		})
	}

	// 3. Volume vs AOV decomposition
	if c.TotalDelta < 0 {
		if math.Abs(c.AOVEffect) > math.Abs(c.OrderVolumeEffect) && c.AOVDeltaPct <= -5 {
			items = append(items, SalesInsightItem{
				Severity: "warning",
				Category: "PERMINTAAN",
				Title:    fmt.Sprintf("Average Order Value (AOV) Dropped %.1f%%", c.AOVDeltaPct),
				Detail: fmt.Sprintf(
					"Rata-rata nilai per order turun dari %s ke %s, lebih dominan menekan omzet harian dibanding perubahan frekuensi order (%.1f → %.1f order/hari).",
					formatIDRPlain(rep.PeriodA.AOV), formatIDRPlain(rep.PeriodB.AOV),
					rep.PeriodA.OrdersPerDay, rep.PeriodB.OrdersPerDay,
				),
				Impact: formatIDRPlain(c.AOVEffect),
			})
		} else if c.OrdersPerDayDeltaPct <= -5 {
			items = append(items, SalesInsightItem{
				Severity: "critical",
				Category: "PERMINTAAN",
				Title:    fmt.Sprintf("Daily Order Volume Dropped %.1f%%", c.OrdersPerDayDeltaPct),
				Detail: fmt.Sprintf(
					"Pesanan valid turun dari %.1f menjadi %.1f order/hari sementara AOV berada di %s (%+.1f%%).",
					rep.PeriodA.OrdersPerDay, rep.PeriodB.OrdersPerDay,
					formatIDRPlain(rep.PeriodB.AOV), c.AOVDeltaPct,
				),
				Impact: formatIDRPlain(c.OrderVolumeEffect),
			})
		}
	}

	// 4. Stockout impact
	if rep.StockoutSKUCount > 0 && rep.StockoutDropTotal > 0 {
		topNames := make([]string, 0, 2)
		for i := 0; i < len(rep.StockoutSKUs) && i < 2; i++ {
			topNames = append(topNames, rep.StockoutSKUs[i].SKU)
		}
		items = append(items, SalesInsightItem{
			Severity: "critical",
			Category: "STOK_HABIS",
			Title:    fmt.Sprintf("%d Top-Selling SKUs Are Out of Stock (Available = 0)", rep.StockoutSKUCount),
			Detail: fmt.Sprintf(
				"Produk yang sebelumnya laris kini kehabisan stok (%s), menyebabkan kehilangan omzet langsung sebesar %s. Segera lakukan restock atau alihkan stok.",
				strings.Join(topNames, ", "), formatIDRPlain(rep.StockoutDropTotal),
			),
			Impact: "-" + formatIDRPlain(rep.StockoutDropTotal),
		})
	}

	// 5. Shopee Ads comparison
	if rep.Ads.PeriodA.Spend > 0 || rep.Ads.PeriodB.Spend > 0 {
		ads := rep.Ads
		switch {
		case ads.SpendPerDayDeltaPct <= -15:
			items = append(items, SalesInsightItem{
				Severity: "warning",
				Category: "IKLAN",
				Title:    fmt.Sprintf("Daily Ad Spend Reduced %.1f%%", ads.SpendPerDayDeltaPct),
				Detail: fmt.Sprintf(
					"Biaya iklan harian turun dari %s menjadi %s/hari dengan GMV Iklan %s → %s (ROAS %.2fx → %.2fx). Penurunan trafik berbayar ikut menekan jumlah order.",
					formatIDRPlain(ads.PeriodA.SpendPerDay), formatIDRPlain(ads.PeriodB.SpendPerDay),
					formatIDRPlain(ads.PeriodA.GMV), formatIDRPlain(ads.PeriodB.GMV),
					ads.PeriodA.ROAS, ads.PeriodB.ROAS,
				),
				Impact: formatIDRPlain(ads.GMVDelta),
			})
		case ads.ROASDelta <= -0.8:
			items = append(items, SalesInsightItem{
				Severity: "warning",
				Category: "IKLAN",
				Title:    fmt.Sprintf("Ads Efficiency (ROAS) Declined %.2fx", ads.ROASDelta),
				Detail: fmt.Sprintf(
					"Walau biaya iklan %s (%+.1f%%), ROAS turun dari %.2fx ke %.2fx dan tingkat konversi klik berubah %.2f%% → %.2f%%.",
					formatIDRPlain(ads.PeriodB.Spend), ads.SpendDeltaPct,
					ads.PeriodA.ROAS, ads.PeriodB.ROAS,
					ads.PeriodA.ConvRatePct, ads.PeriodB.ConvRatePct,
				),
			})
		case ads.GMVDeltaPct >= 0 && c.SalesPerDayDeltaPct <= -10:
			items = append(items, SalesInsightItem{
				Severity: "info",
				Category: "IKLAN",
				Title:    "Drop Driven Primarily by Organic Sales / Non-Ad SKUs",
				Detail: fmt.Sprintf(
					"GMV Iklan Shopee tetap kuat di %s (%+.1f%%, menyumbang %.1f%% dari omzet Periode B vs %.1f%% di Periode A), menandakan penurunan berasal dari trafik organik atau stok produk non-iklan.",
					formatIDRPlain(ads.PeriodB.GMV), ads.GMVDeltaPct,
					ads.PeriodB.AdShareOfSalesPct, ads.PeriodA.AdShareOfSalesPct,
				),
			})
		}
	}

	// 6. Growing winners
	if len(rep.TopGrowingSKUs) > 0 && rep.TopGrowingSKUs[0].SalesDelta > 0 {
		w := rep.TopGrowingSKUs[0]
		items = append(items, SalesInsightItem{
			Severity: "positive",
			Category: "PRODUK_NAIK",
			Title:    fmt.Sprintf("Top Growth Driver: %s", w.SKU),
			Detail: fmt.Sprintf(
				"Naik %s (%d → %d pcs, sisa stok tersedia %d). Jaga ketersediaan stok dan optimalkan iklan pada SKU pemenang ini.",
				formatIDRPlain(w.SalesDelta), w.QtyA, w.QtyB, w.AvailableStock,
			),
			Impact: "+" + formatIDRPlain(w.SalesDelta),
		})
	}

	if len(items) == 0 {
		items = append(items, SalesInsightItem{
			Severity: "positive",
			Category: "PERMINTAAN",
			Title:    "Sales Performance Is Stable or Growing",
			Detail:   fmt.Sprintf("Rata-rata omzet harian berada di %s/hari (%+.1f%% dibanding periode pembanding).", formatIDRPlain(rep.PeriodB.SalesPerDay), c.SalesPerDayDeltaPct),
		})
	}

	return items
}

func formatIDRPlain(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-Rp " + b.String()
	}
	return "Rp " + b.String()
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
