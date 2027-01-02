package insight

import (
	"context"
	"fmt"
	"strings"
	"time"

	"PROVIO/api/internal/insight/repository"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Comparisons is the period comparison of the Performance Dashboard (summary
// and drill-down). It is separate from Module so the Insight facade keeps its
// size (archtest TestTypesStaySmall); it needs only the database.
type Comparisons struct {
	pool *pgxpool.Pool
}

// NewComparisons returns the period comparison on the Insight module's database.
func NewComparisons(m *Module) *Comparisons { return &Comparisons{pool: m.pool} }

// ============================================================================
// Complete Comparison Summary Response & Chart Series Models
// ============================================================================

type DailyComparisonPoint struct {
	DayIndex              int     `json:"day_index"` // 1..N aligned day index
	CurrentDate           string  `json:"current_date"`
	ComparisonDate        string  `json:"comparison_date"`
	CurrentOrders         int     `json:"current_orders"`
	ComparisonOrders      int     `json:"comparison_orders"`
	CurrentGrossRevenue   float64 `json:"current_gross_revenue"`
	CurrentNetRevenue     float64 `json:"current_net_revenue"`
	ComparisonNetRevenue  float64 `json:"comparison_net_revenue"`
	CurrentTotalCost      float64 `json:"current_total_cost"`
	ComparisonTotalCost   float64 `json:"comparison_total_cost"`
	CurrentNetProfit      float64 `json:"current_net_profit"`
	ComparisonNetProfit   float64 `json:"comparison_net_profit"`
	COGS                  float64 `json:"cogs"`
	MarketplaceFees       float64 `json:"marketplace_fees"`
	ShippingCosts         float64 `json:"shipping_costs"`
	MarketingCosts        float64 `json:"marketing_costs"`
	OperationalCosts      float64 `json:"operational_costs"`
	OtherCosts            float64 `json:"other_costs"`
	GrossMarginPct        float64 `json:"gross_margin_pct"`
	NetMarginPct          float64 `json:"net_margin_pct"`
	CostToRevenueRatioPct float64 `json:"cost_to_revenue_ratio_pct"`
}

type PeriodSnapshot struct {
	Window     PeriodWindow     `json:"window"`
	Financials PeriodFinancials `json:"financials"`
}

type ComparisonKpiGroups struct {
	Revenue []MetricComparison `json:"revenue"`
	Cost    []MetricComparison `json:"cost"`
	Profit  []MetricComparison `json:"profit"`
}

type FilterOptionItem struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type ComparisonFilterMetadata struct {
	Channels   []FilterOptionItem `json:"channels"`
	Categories []string           `json:"categories"`
}

type ComparisonSummaryResponse struct {
	Windows          ResolvedWindows           `json:"windows"`
	FiltersApplied   ComparisonRequest         `json:"filters_applied"`
	FilterOptions    ComparisonFilterMetadata  `json:"filter_options"`
	Current          PeriodFinancials          `json:"current"`
	Comparison       PeriodFinancials          `json:"comparison"`
	MultiPeriods     []PeriodSnapshot          `json:"multi_periods"`
	Overall          OverallPerformanceSummary `json:"overall"`
	KpiGroups        ComparisonKpiGroups       `json:"kpi_groups"`
	ComparisonTable  []MetricComparison        `json:"comparison_table"`
	CostAnalysis     CostPerformanceAnalysis   `json:"cost_analysis"`
	Insights         []BusinessInsight         `json:"insights"`
	DailySeries      []DailyComparisonPoint    `json:"daily_series"`
	DataCompleteness DataCompletenessStatus    `json:"data_completeness"`
}

// ============================================================================
// Store Scope & Multi-Source Period Aggregation
// ============================================================================

func effectiveComparisonStores(ctx context.Context) (filterByList bool, storeUUIDs []string) {
	if s := strings.TrimSpace(repository.StoreFrom(ctx)); s != "" {
		return true, []string{s}
	}
	if allowed, restricted := repository.AllowedStoresFrom(ctx); restricted {
		return true, allowed
	}
	return false, nil
}

// ============================================================================
// Top-Level Comparison Summary Orchestrator
// ============================================================================

func (m *Comparisons) ComparisonSummary(ctx context.Context, merchantID string, req ComparisonRequest) (ComparisonSummaryResponse, error) {
	wib := time.FixedZone("WIB", 7*3600)
	windows, err := ResolveComparisonWindows(req, time.Now().In(wib))
	if err != nil {
		return ComparisonSummaryResponse{}, err
	}

	filterStores, storeUUIDs := effectiveComparisonStores(ctx)

	curOut, err := m.queryOnePeriod(ctx, merchantID, windows.Current, filterStores, storeUUIDs, req.Channel, req.Category, req.SKU, req.ProductIDs)
	if err != nil {
		return ComparisonSummaryResponse{}, err
	}
	compOut, err := m.queryOnePeriod(ctx, merchantID, windows.Comparison, filterStores, storeUUIDs, req.Channel, req.Category, req.SKU, req.ProductIDs)
	if err != nil {
		return ComparisonSummaryResponse{}, err
	}

	cur := curOut.financials
	prev := compOut.financials

	multi := []PeriodSnapshot{
		{Window: windows.Current, Financials: cur},
		{Window: windows.Comparison, Financials: prev},
	}
	for _, addWin := range windows.Additional {
		addOut, addErr := m.queryOnePeriod(ctx, merchantID, addWin, filterStores, storeUUIDs, req.Channel, req.Category, req.SKU, req.ProductIDs)
		if addErr == nil {
			multi = append(multi, PeriodSnapshot{Window: addWin, Financials: addOut.financials})
		}
	}

	completeness := m.loadDataCompleteness(ctx, merchantID, filterStores, storeUUIDs, cur)

	th := DefaultClassificationThresholds()
	if req.Thresholds != nil {
		th = req.Thresholds.Normalized()
	}

	overall := ClassifyOverallPerformance(cur, prev, completeness, th)
	costAnalysis := AnalyzeCostCategories(cur, prev)

	periodCompLabel := fmt.Sprintf("%s vs %s", windows.Current.Label, windows.Comparison.Label)
	insights := GenerateBusinessInsights(cur, prev, costAnalysis, overall, periodCompLabel, completeness)

	revGrowth := 0.0
	if overall.RevenueGrowthPct != nil {
		revGrowth = *overall.RevenueGrowthPct
	}

	// Section 3: Comparison Summary KPI Groups
	kpiGroups := ComparisonKpiGroups{
		Revenue: []MetricComparison{
			BuildMetricComparison("GROSS_REVENUE", "Gross Revenue", "REVENUE", "IDR", "PROViO Commerce", "GROSS_REVENUE", cur.GrossRevenue, prev.GrossRevenue, false, revGrowth),
			BuildMetricComparison("NET_REVENUE", "Net Revenue", "REVENUE", "IDR", "PROViO Commerce", "NET_REVENUE", cur.NetRevenue, prev.NetRevenue, false, revGrowth),
			BuildMetricComparison("RECOGNIZED_REVENUE", "Recognized Revenue", "REVENUE", "IDR", "PROViO Finance", "RECOGNIZED_REVENUE", cur.RecognizedRevenue, prev.RecognizedRevenue, false, revGrowth),
		},
		Cost: []MetricComparison{
			BuildMetricComparison("TOTAL_COST", "Total Cost", "COST", "IDR", "PROViO Finance / All", "TOTAL_COST", cur.TotalCost, prev.TotalCost, true, revGrowth),
			BuildMetricComparison("COGS", "COGS (HPP & Landed Cost)", "COST", "IDR", "PROViO Procure", "COGS", cur.COGS.Total, prev.COGS.Total, true, revGrowth),
			BuildMetricComparison("MARKETPLACE_FEES", "Marketplace Fees", "COST", "IDR", "PROViO Finance / Cost Mgmt", "MARKETPLACE_FEES", cur.MarketplaceFees.Total, prev.MarketplaceFees.Total, true, revGrowth),
			BuildMetricComparison("SHIPPING_COSTS", "Shipping Costs", "COST", "IDR", "PROViO Finance / Cost Mgmt", "SHIPPING_COSTS", cur.ShippingCosts.Total, prev.ShippingCosts.Total, true, revGrowth),
			BuildMetricComparison("MARKETING_COSTS", "Marketing Costs", "COST", "IDR", "PROViO Growth / Finance", "MARKETING_COSTS", cur.MarketingCosts.Total, prev.MarketingCosts.Total, true, revGrowth),
			BuildMetricComparison("OPERATIONAL_COSTS", "Operational Costs", "COST", "IDR", "PROViO Finance / Cost Mgmt", "OPERATIONAL_COSTS", cur.OperationalCosts.Total, prev.OperationalCosts.Total, true, revGrowth),
			BuildMetricComparison("OTHER_COSTS", "Other Costs", "COST", "IDR", "PROViO Finance", "OTHER_COSTS", cur.OtherCosts.Total, prev.OtherCosts.Total, true, revGrowth),
		},
		Profit: []MetricComparison{
			BuildMetricComparison("GROSS_PROFIT", "Gross Profit", "PROFIT", "IDR", "PROViO Insight / Finance", "NET_REVENUE", cur.GrossProfit, prev.GrossProfit, false, revGrowth),
			BuildMetricComparison("OPERATING_PROFIT", "Operating Profit", "PROFIT", "IDR", "PROViO Insight / Finance", "TOTAL_COST", cur.OperatingProfit, prev.OperatingProfit, false, revGrowth),
			BuildMetricComparison("NET_PROFIT", "Net Profit", "PROFIT", "IDR", "PROViO Finance", "RECOGNIZED_REVENUE", cur.NetProfit, prev.NetProfit, false, revGrowth),
			BuildMetricComparison("GROSS_PROFIT_MARGIN", "Gross Profit Margin", "PROFIT", "PCT", "PROViO Insight", "COGS", cur.GrossProfitMargin, prev.GrossProfitMargin, false, revGrowth),
			BuildMetricComparison("NET_PROFIT_MARGIN", "Net Profit Margin", "PROFIT", "PCT", "PROViO Finance", "RECOGNIZED_REVENUE", cur.NetProfitMargin, prev.NetProfitMargin, false, revGrowth),
			BuildMetricComparison("COST_TO_REVENUE_RATIO", "Cost-to-Revenue Ratio", "RATIO", "PCT", "PROViO Insight", "TOTAL_COST", cur.CostToRevenueRatio, prev.CostToRevenueRatio, true, revGrowth),
		},
	}

	// Section 4: Canonical Comparison Table
	compTable := []MetricComparison{
		kpiGroups.Revenue[0], // Gross Revenue
		kpiGroups.Revenue[1], // Net Revenue
		kpiGroups.Revenue[2], // Recognized Revenue
		kpiGroups.Cost[0],    // Total Cost
		kpiGroups.Cost[1],    // COGS
		kpiGroups.Cost[2],    // Marketplace Fees
		kpiGroups.Cost[3],    // Shipping Costs
		kpiGroups.Cost[4],    // Marketing Costs
		kpiGroups.Cost[5],    // Operational Costs
		kpiGroups.Cost[6],    // Other Costs
		kpiGroups.Profit[0],  // Gross Profit
		kpiGroups.Profit[1],  // Operating Profit
		kpiGroups.Profit[2],  // Net Profit
		kpiGroups.Profit[3],  // Gross Profit Margin (pp)
		kpiGroups.Profit[4],  // Net Profit Margin (pp)
		kpiGroups.Profit[5],  // Cost-to-Revenue Ratio (pp)
	}

	dailySeries := buildAlignedDailySeries(windows.Current, windows.Comparison, curOut, compOut)
	filterMeta := m.loadFilterOptions(ctx, merchantID, filterStores, storeUUIDs)

	return ComparisonSummaryResponse{
		Windows:          windows,
		FiltersApplied:   req,
		FilterOptions:    filterMeta,
		Current:          cur,
		Comparison:       prev,
		MultiPeriods:     multi,
		Overall:          overall,
		KpiGroups:        kpiGroups,
		ComparisonTable:  compTable,
		CostAnalysis:     costAnalysis,
		Insights:         insights,
		DailySeries:      dailySeries,
		DataCompleteness: completeness,
	}, nil
}

func buildAlignedDailySeries(curWin, compWin PeriodWindow, curOut, compOut periodQueryOutput) []DailyComparisonPoint {
	curStart, _ := time.Parse("2006-01-02", curWin.From)
	compStart, _ := time.Parse("2006-01-02", compWin.From)
	maxDays := curWin.Days
	if compWin.Days > maxDays {
		maxDays = compWin.Days
	}
	if maxDays < 1 {
		maxDays = 1
	}

	out := make([]DailyComparisonPoint, 0, maxDays)
	for i := 0; i < maxDays; i++ {
		var pt DailyComparisonPoint
		pt.DayIndex = i + 1

		if i < curWin.Days {
			cd := curStart.AddDate(0, 0, i).Format("2006-01-02")
			pt.CurrentDate = cd
			b := curOut.byDate[cd]
			var orders int
			var gross, net, recRev, cogs, mp, ship, mkt, opex, other, recCogs, recMp, recShip float64
			if b != nil {
				orders = b.orders
				gross = b.grossRev
				net = b.netRev
				recRev = b.recognizedRev
				cogs = b.cogsActual + b.cogsEst
				mp = b.mpActual + b.mpEst
				ship = b.shipActual + b.shipEst
				mkt = b.marketingActual
				opex = b.opexPosted
				other = b.otherPosted
				recCogs = b.recCOGS
				recMp = b.recMP
				recShip = b.recShip
			}
			mpRule, opexRule, otherRule := curOut.rulesOn(b)

			mp += mpRule
			recMp += mpRule
			opex += opexRule
			other += otherRule

			totCost := cogs + mp + ship + mkt + opex + other
			recTotCost := recCogs + recMp + recShip + mkt + opex + other
			netProf := recRev - recTotCost
			grossProf := net - cogs

			pt.CurrentOrders = orders
			pt.CurrentGrossRevenue = roundIDR(gross)
			pt.CurrentNetRevenue = roundIDR(net)
			pt.CurrentTotalCost = roundIDR(totCost)
			pt.CurrentNetProfit = roundIDR(netProf)
			pt.COGS = roundIDR(cogs)
			pt.MarketplaceFees = roundIDR(mp)
			pt.ShippingCosts = roundIDR(ship)
			pt.MarketingCosts = roundIDR(mkt)
			pt.OperationalCosts = roundIDR(opex)
			pt.OtherCosts = roundIDR(other)
			if net > 0 {
				pt.GrossMarginPct = round2((grossProf / net) * 100)
				pt.NetMarginPct = round2((netProf / net) * 100)
				pt.CostToRevenueRatioPct = round2((totCost / net) * 100)
			}
		}

		if i < compWin.Days {
			pd := compStart.AddDate(0, 0, i).Format("2006-01-02")
			pt.ComparisonDate = pd
			pb := compOut.byDate[pd]
			var orders int
			var net, recRev, cogs, mp, ship, mkt, opex, other, recCogs, recMp, recShip float64
			if pb != nil {
				orders = pb.orders
				net = pb.netRev
				recRev = pb.recognizedRev
				cogs = pb.cogsActual + pb.cogsEst
				mp = pb.mpActual + pb.mpEst
				ship = pb.shipActual + pb.shipEst
				mkt = pb.marketingActual
				opex = pb.opexPosted
				other = pb.otherPosted
				recCogs = pb.recCOGS
				recMp = pb.recMP
				recShip = pb.recShip
			}
			mpRule, opexRule, otherRule := compOut.rulesOn(pb)

			mp += mpRule
			recMp += mpRule
			opex += opexRule
			other += otherRule

			totCost := cogs + mp + ship + mkt + opex + other
			recTotCost := recCogs + recMp + recShip + mkt + opex + other

			pt.ComparisonOrders = orders
			pt.ComparisonNetRevenue = roundIDR(net)
			pt.ComparisonTotalCost = roundIDR(totCost)
			pt.ComparisonNetProfit = roundIDR(recRev - recTotCost)
		}

		out = append(out, pt)
	}
	return out
}

func (m *Comparisons) loadDataCompleteness(
	ctx context.Context,
	merchantID string,
	filterStores bool,
	storeUUIDs []string,
	cur PeriodFinancials,
) DataCompletenessStatus {
	st := DataCompletenessStatus{
		Warnings: []string{},
	}

	var lastOrd, lastAds, lastBatch *time.Time
	_ = m.pool.QueryRow(ctx, `
		SELECT MAX(updated_at) FROM commerce.orders
		WHERE merchant_id = $1 AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`,
		merchantID, filterStores, storeUUIDs).Scan(&lastOrd)
	_ = m.pool.QueryRow(ctx, `
		SELECT MAX(updated_at) FROM insight.ads_daily WHERE merchant_id = $1`,
		merchantID).Scan(&lastAds)
	_ = m.pool.QueryRow(ctx, `
		SELECT MAX(finished_at) FROM insight.batch_runs WHERE merchant_id = $1`,
		merchantID).Scan(&lastBatch)

	wib := time.FixedZone("WIB", 7*3600)
	if lastOrd != nil {
		st.LastOrderSyncAt = lastOrd.In(wib).Format("2006-01-02 15:04 WIB")
	}
	if lastAds != nil {
		st.LastAdsSyncAt = lastAds.In(wib).Format("2006-01-02 15:04 WIB")
	}
	if lastBatch != nil {
		st.LastInsightBatchAt = lastBatch.In(wib).Format("2006-01-02 15:04 WIB")
	}

	hppCov := 100.0
	if cur.UnitsSold > 0 {
		hppCov = round2((float64(cur.UnitsSold-cur.MissingHPPUnits) / float64(cur.UnitsSold)) * 100)
	}
	escCov := 100.0
	if cur.OrdersCount > 0 {
		escCov = round2((float64(cur.RecognizedOrdersCount) / float64(cur.OrdersCount)) * 100)
	}

	st.HPPCoveragePct = hppCov
	st.EscrowConfirmedPct = escCov
	st.MissingHPPSKUs = cur.MissingHPPSKUs
	st.UnpostedExpensesIDR = cur.UnpostedDraftExpenses
	st.UnrecognizedOrdersCnt = max(0, cur.OrdersCount-cur.RecognizedOrdersCount)

	score := 0.55*hppCov + 0.45*escCov
	if cur.OrdersCount == 0 {
		score = 100.0
	}
	st.ScorePct = round2(score)
	switch {
	case st.ScorePct >= 85 && st.MissingHPPSKUs == 0:
		st.Status = "COMPLETE"
	case st.ScorePct >= 50:
		st.Status = "PARTIAL"
	default:
		st.Status = "INCOMPLETE"
	}

	if st.MissingHPPSKUs > 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("%d SKU terjual (%d unit) belum memiliki HPP di PROViO Procure.", st.MissingHPPSKUs, cur.MissingHPPUnits))
	}
	if st.UnrecognizedOrdersCnt > 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("%d pesanan aktif masih menunggu penyelesaian / konfirmasi settlement.", st.UnrecognizedOrdersCnt))
	}
	if st.UnpostedExpensesIDR > 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("Terdapat %s pengeluaran DRAFT (Unposted) di PROViO Finance yang belum diposting.", fmtRupiah(st.UnpostedExpensesIDR)))
	}
	return st
}

func (m *Comparisons) loadFilterOptions(ctx context.Context, merchantID string, filterStores bool, storeUUIDs []string) ComparisonFilterMetadata {
	meta := ComparisonFilterMetadata{
		Channels:   []FilterOptionItem{},
		Categories: []string{},
	}
	chRows, err := m.pool.Query(ctx, `
		SELECT DISTINCT sc.code, sc.name
		FROM commerce.orders o
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		WHERE o.merchant_id = $1
		  AND (NOT $2::bool OR o.seller_store_id = ANY($3::uuid[]))
		ORDER BY sc.name ASC`, merchantID, filterStores, storeUUIDs)
	if err == nil {
		for chRows.Next() {
			var c, n string
			if chRows.Scan(&c, &n) == nil {
				meta.Channels = append(meta.Channels, FilterOptionItem{Code: c, Label: n})
			}
		}
		chRows.Close()
	}

	catRows, err := m.pool.Query(ctx, `
		SELECT DISTINCT COALESCE(NULLIF(TRIM(category), ''), 'General')
		FROM inventory.products
		WHERE merchant_id = $1 AND status <> 'ARCHIVED'
		ORDER BY 1 ASC
		LIMIT 50`, merchantID)
	if err == nil {
		for catRows.Next() {
			var cat string
			if catRows.Scan(&cat) == nil && cat != "" {
				meta.Categories = append(meta.Categories, cat)
			}
		}
		catRows.Close()
	}
	return meta
}
