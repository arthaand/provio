package insight

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ============================================================================
// Configurable Thresholds & Data Completeness (Sections 8 & 10)
// ============================================================================

type ClassificationThresholds struct {
	MinOrders            int     `json:"min_orders"`
	MinRevenueIDR        float64 `json:"min_revenue_idr"`
	StableRevenueBandPct float64 `json:"stable_revenue_band_pct"`
	StableProfitBandPct  float64 `json:"stable_profit_band_pct"`
	StableMarginBandPP   float64 `json:"stable_margin_band_pp"`
	MinCompletenessPct   float64 `json:"min_completeness_pct"`
}

func DefaultClassificationThresholds() ClassificationThresholds {
	return ClassificationThresholds{
		MinOrders:            5,
		MinRevenueIDR:        100000,
		StableRevenueBandPct: 2.5,
		StableProfitBandPct:  2.5,
		StableMarginBandPP:   1.0,
		MinCompletenessPct:   40.0,
	}
}

func (t ClassificationThresholds) Normalized() ClassificationThresholds {
	def := DefaultClassificationThresholds()
	if t.MinOrders <= 0 {
		t.MinOrders = def.MinOrders
	}
	if t.MinRevenueIDR <= 0 {
		t.MinRevenueIDR = def.MinRevenueIDR
	}
	if t.StableRevenueBandPct <= 0 {
		t.StableRevenueBandPct = def.StableRevenueBandPct
	}
	if t.StableProfitBandPct <= 0 {
		t.StableProfitBandPct = def.StableProfitBandPct
	}
	if t.StableMarginBandPP <= 0 {
		t.StableMarginBandPP = def.StableMarginBandPP
	}
	if t.MinCompletenessPct <= 0 {
		t.MinCompletenessPct = def.MinCompletenessPct
	}
	return t
}

type DataCompletenessStatus struct {
	ScorePct              float64  `json:"score_pct"`
	Status                string   `json:"status"` // COMPLETE | PARTIAL | INCOMPLETE
	LastOrderSyncAt       string   `json:"last_order_sync_at"`
	LastAdsSyncAt         string   `json:"last_ads_sync_at"`
	LastInsightBatchAt    string   `json:"last_insight_batch_at"`
	HPPCoveragePct        float64  `json:"hpp_coverage_pct"`
	EscrowConfirmedPct    float64  `json:"escrow_confirmed_pct"`
	MissingHPPSKUs        int      `json:"missing_hpp_skus"`
	UnpostedExpensesIDR   float64  `json:"unposted_expenses_idr"`
	UnrecognizedOrdersCnt int      `json:"unrecognized_orders_cnt"`
	Warnings              []string `json:"warnings"`
}

// ============================================================================
// Cost Performance Analysis (Section 5)
// ============================================================================

type CostCategoryComparison struct {
	Key                       string   `json:"key"`
	Label                     string   `json:"label"`
	SourceSystem              string   `json:"source_system"`
	AccountingClass           string   `json:"accounting_class"` // COGS | OPERATING_EXPENSE | NON_OPERATING
	PreviousCost              float64  `json:"previous_cost"`
	CurrentCost               float64  `json:"current_cost"`
	DifferenceAmount          float64  `json:"difference_amount"`
	DifferencePct             *float64 `json:"difference_pct"`
	ContributionToTotalCost   float64  `json:"contribution_to_total_cost_pct"`
	ContributionToRevenue     float64  `json:"contribution_to_revenue_pct"`
	PrevContributionToRevenue float64  `json:"prev_contribution_to_revenue_pct"`
	RevenueRatioChangePP      float64  `json:"revenue_ratio_change_pp"`
	ActualAmount              float64  `json:"actual_amount"`
	EstimatedAmount           float64  `json:"estimated_amount"`
	PostedAmount              float64  `json:"posted_amount"`
	UnpostedAmount            float64  `json:"unposted_amount"`
	Status                    string   `json:"status"`
	StatusLabel               string   `json:"status_label"`
	DrilldownKey              string   `json:"drilldown_key"`
}

type CostVsRevenueGrowthSummary struct {
	RevenueGrowthPct   *float64 `json:"revenue_growth_pct"`
	CostGrowthPct      *float64 `json:"cost_growth_pct"`
	SpreadPP           *float64 `json:"spread_pp"` // CostGrowthPct - RevenueGrowthPct
	IsOutpacingRevenue bool     `json:"is_outpacing_revenue"`
	Verdict            string   `json:"verdict"`
}

type CostEfficiencySummary struct {
	CurrentCostToRevenuePct  float64 `json:"current_cost_to_revenue_pct"`
	PreviousCostToRevenuePct float64 `json:"previous_cost_to_revenue_pct"`
	ChangePP                 float64 `json:"change_pp"`
	IsImproved               bool    `json:"is_improved"`
	Summary                  string  `json:"summary"`
}

type CostPerformanceAnalysis struct {
	Categories              []CostCategoryComparison   `json:"categories"`
	TopCostIncrease         *CostCategoryComparison    `json:"top_cost_increase"`
	TopCostReduction        *CostCategoryComparison    `json:"top_cost_reduction"`
	HighestCostContribution *CostCategoryComparison    `json:"highest_cost_contribution"`
	CostVsRevenueGrowth     CostVsRevenueGrowthSummary `json:"cost_vs_revenue_growth"`
	CostEfficiency          CostEfficiencySummary      `json:"cost_efficiency"`
}

func AnalyzeCostCategories(cur, prev PeriodFinancials) CostPerformanceAnalysis {
	revGrowth := 0.0
	revGrowthPtr := pctGrowthPtr(cur.NetRevenue, prev.NetRevenue)
	if revGrowthPtr != nil {
		revGrowth = *revGrowthPtr
	}
	costGrowthPtr := pctGrowthPtr(cur.TotalCost, prev.TotalCost)

	specs := []struct {
		key, label, source, accClass string
		curSplit, prevSplit          CostQualitySplit
	}{
		{"COGS", "COGS (HPP & Landed Cost)", "PROViO Procure", "COGS", cur.COGS, prev.COGS},
		{"MARKETPLACE_FEES", "Marketplace Fees", "PROViO Finance / Cost Management", "OPERATING_EXPENSE", cur.MarketplaceFees, prev.MarketplaceFees},
		{"SHIPPING_COSTS", "Shipping Costs", "PROViO Finance / Cost Management", "OPERATING_EXPENSE", cur.ShippingCosts, prev.ShippingCosts},
		{"MARKETING_COSTS", "Marketing Costs (Ads)", "PROViO Growth / Finance", "OPERATING_EXPENSE", cur.MarketingCosts, prev.MarketingCosts},
		{"OPERATIONAL_COSTS", "Operational Costs", "PROViO Finance / Cost Management", "OPERATING_EXPENSE", cur.OperationalCosts, prev.OperationalCosts},
		{"OTHER_COSTS", "Other Costs", "PROViO Finance", "NON_OPERATING", cur.OtherCosts, prev.OtherCosts},
	}

	cats := make([]CostCategoryComparison, 0, len(specs))
	var topInc, topRed, highest *CostCategoryComparison

	for _, sp := range specs {
		mc := BuildMetricComparison(sp.key, sp.label, "COST", "IDR", sp.source, sp.key, sp.curSplit.Total, sp.prevSplit.Total, true, revGrowth)
		var contribTotal, contribRev, prevContribRev float64
		if cur.TotalCost > 0 {
			contribTotal = round2((sp.curSplit.Total / cur.TotalCost) * 100)
		}
		if cur.NetRevenue > 0 {
			contribRev = round2((sp.curSplit.Total / cur.NetRevenue) * 100)
		}
		if prev.NetRevenue > 0 {
			prevContribRev = round2((sp.prevSplit.Total / prev.NetRevenue) * 100)
		}

		row := CostCategoryComparison{
			Key:                       sp.key,
			Label:                     sp.label,
			SourceSystem:              sp.source,
			AccountingClass:           sp.accClass,
			PreviousCost:              sp.prevSplit.Total,
			CurrentCost:               sp.curSplit.Total,
			DifferenceAmount:          mc.DifferenceAmount,
			DifferencePct:             mc.DifferencePct,
			ContributionToTotalCost:   contribTotal,
			ContributionToRevenue:     contribRev,
			PrevContributionToRevenue: prevContribRev,
			RevenueRatioChangePP:      round2(contribRev - prevContribRev),
			ActualAmount:              sp.curSplit.ActualAmount,
			EstimatedAmount:           sp.curSplit.EstimatedAmount,
			PostedAmount:              sp.curSplit.PostedAmount,
			UnpostedAmount:            sp.curSplit.UnpostedAmount,
			Status:                    mc.Status,
			StatusLabel:               mc.StatusLabel,
			DrilldownKey:              sp.key,
		}
		cats = append(cats, row)
	}

	for i := range cats {
		c := cats[i]
		if c.DifferenceAmount > 0 && (topInc == nil || c.DifferenceAmount > topInc.DifferenceAmount) {
			copyRow := c
			topInc = &copyRow
		}
		if c.DifferenceAmount < 0 && (topRed == nil || c.DifferenceAmount < topRed.DifferenceAmount) {
			copyRow := c
			topRed = &copyRow
		}
		if c.CurrentCost > 0 && (highest == nil || c.CurrentCost > highest.CurrentCost) {
			copyRow := c
			highest = &copyRow
		}
	}

	var spreadPtr *float64
	outpacing := false
	verdict := "Data periode pembanding belum cukup untuk membandingkan laju pertumbuhan biaya terhadap revenue."
	if revGrowthPtr != nil && costGrowthPtr != nil {
		sp := round2(*costGrowthPtr - *revGrowthPtr)
		spreadPtr = &sp
		outpacing = sp > 1.0
		if outpacing {
			verdict = fmt.Sprintf("Total biaya tumbuh %s, melampaui pertumbuhan Net Revenue (%s) sebesar +%s pp.",
				fmtSignedPct(*costGrowthPtr), fmtSignedPct(*revGrowthPtr), fmtNumID(sp, 1))
		} else if sp < -1.0 {
			verdict = fmt.Sprintf("Pertumbuhan biaya (%s) lebih terkendali dibanding pertumbuhan Net Revenue (%s) dengan selisih %s pp.",
				fmtSignedPct(*costGrowthPtr), fmtSignedPct(*revGrowthPtr), fmtNumID(sp, 1))
		} else {
			verdict = fmt.Sprintf("Pertumbuhan biaya (%s) bergerak sebanding dengan pertumbuhan Net Revenue (%s).",
				fmtSignedPct(*costGrowthPtr), fmtSignedPct(*revGrowthPtr))
		}
	}

	ratioDiff := round2(cur.CostToRevenueRatio - prev.CostToRevenueRatio)
	improved := ratioDiff < -0.1
	effText := fmt.Sprintf("Cost-to-Revenue Ratio tercatat %s%% (sebelumnya %s%%, perubahan %s pp).",
		fmtNumID(cur.CostToRevenueRatio, 1), fmtNumID(prev.CostToRevenueRatio, 1), fmtSignedPP(ratioDiff))
	if ratioDiff <= -0.5 {
		effText = fmt.Sprintf("Cost-to-Revenue Ratio menurun dari %s%% menjadi %s%% (%s pp), menunjukkan efisiensi biaya membaik.",
			fmtNumID(prev.CostToRevenueRatio, 1), fmtNumID(cur.CostToRevenueRatio, 1), fmtSignedPP(ratioDiff))
	} else if ratioDiff >= 0.5 {
		effText = fmt.Sprintf("Cost-to-Revenue Ratio meningkat dari %s%% menjadi %s%% (%s pp), menandakan beban biaya menyerap porsi revenue lebih besar.",
			fmtNumID(prev.CostToRevenueRatio, 1), fmtNumID(cur.CostToRevenueRatio, 1), fmtSignedPP(ratioDiff))
	}

	return CostPerformanceAnalysis{
		Categories:              cats,
		TopCostIncrease:         topInc,
		TopCostReduction:        topRed,
		HighestCostContribution: highest,
		CostVsRevenueGrowth: CostVsRevenueGrowthSummary{
			RevenueGrowthPct:   revGrowthPtr,
			CostGrowthPct:      costGrowthPtr,
			SpreadPP:           spreadPtr,
			IsOutpacingRevenue: outpacing,
			Verdict:            verdict,
		},
		CostEfficiency: CostEfficiencySummary{
			CurrentCostToRevenuePct:  cur.CostToRevenueRatio,
			PreviousCostToRevenuePct: prev.CostToRevenueRatio,
			ChangePP:                 ratioDiff,
			IsImproved:               improved,
			Summary:                  effText,
		},
	}
}

// ============================================================================
// Overall Business Performance Classifier (Section 8)
// ============================================================================

type OverallPerformanceStatus string

const (
	OverallPositive         OverallPerformanceStatus = "POSITIVE_PERFORMANCE"
	OverallStable           OverallPerformanceStatus = "STABLE_PERFORMANCE"
	OverallNegative         OverallPerformanceStatus = "NEGATIVE_PERFORMANCE"
	OverallMixed            OverallPerformanceStatus = "MIXED_PERFORMANCE"
	OverallInsufficientData OverallPerformanceStatus = "INSUFFICIENT_DATA"
)

type OverallPerformanceSummary struct {
	Status               OverallPerformanceStatus `json:"status"`
	Label                string                   `json:"label"`
	Headline             string                   `json:"headline"`
	Narrative            string                   `json:"narrative"`
	RevenueGrowthPct     *float64                 `json:"revenue_growth_pct"`
	CostGrowthPct        *float64                 `json:"cost_growth_pct"`
	NetProfitGrowthPct   *float64                 `json:"net_profit_growth_pct"`
	NetMarginCurrentPct  float64                  `json:"net_margin_current_pct"`
	NetMarginChangePP    float64                  `json:"net_margin_change_pp"`
	DataCompletenessPct  float64                  `json:"data_completeness_pct"`
	Thresholds           ClassificationThresholds `json:"thresholds"`
	ThresholdExplanation string                   `json:"threshold_explanation"`
}

func ClassifyOverallPerformance(
	cur, prev PeriodFinancials,
	comp DataCompletenessStatus,
	rawTh ClassificationThresholds,
) OverallPerformanceSummary {
	th := rawTh.Normalized()
	revG := pctGrowthPtr(cur.NetRevenue, prev.NetRevenue)
	costG := pctGrowthPtr(cur.TotalCost, prev.TotalCost)
	profG := pctGrowthPtr(cur.NetProfit, prev.NetProfit)
	marginDiff := round2(cur.NetProfitMargin - prev.NetProfitMargin)

	thExplain := fmt.Sprintf(
		"Ambang klasifikasi: sampel minimum ≥ %d pesanan atau ≥ %s revenue per periode, kelengkapan data ≥ %.0f%%, pita stabil revenue ±%.1f%%, profit ±%.1f%%, dan margin ±%.1f pp.",
		th.MinOrders, fmtRupiah(th.MinRevenueIDR), th.MinCompletenessPct,
		th.StableRevenueBandPct, th.StableProfitBandPct, th.StableMarginBandPP,
	)

	base := OverallPerformanceSummary{
		RevenueGrowthPct:     revG,
		CostGrowthPct:        costG,
		NetProfitGrowthPct:   profG,
		NetMarginCurrentPct:  cur.NetProfitMargin,
		NetMarginChangePP:    marginDiff,
		DataCompletenessPct:  comp.ScorePct,
		Thresholds:           th,
		ThresholdExplanation: thExplain,
	}

	// 1. Check Insufficient Data first
	curLow := cur.OrdersCount < th.MinOrders && cur.NetRevenue < th.MinRevenueIDR
	prevLow := prev.OrdersCount < th.MinOrders && prev.NetRevenue < th.MinRevenueIDR
	if curLow || prevLow || comp.ScorePct < th.MinCompletenessPct {
		base.Status = OverallInsufficientData
		base.Label = "Insufficient Data"
		base.Headline = "Data transaksi atau kelengkapan biaya belum mencukupi untuk kesimpulan komparatif yang andal"
		base.Narrative = fmt.Sprintf(
			"Periode saat ini mencatat %d pesanan (%s) dan periode pembanding %d pesanan (%s) dengan skor kelengkapan data %.0f%%.",
			cur.OrdersCount, fmtRupiah(cur.NetRevenue), prev.OrdersCount, fmtRupiah(prev.NetRevenue), comp.ScorePct,
		)
		return base
	}

	rg := 0.0
	if revG != nil {
		rg = *revG
	}
	cg := 0.0
	if costG != nil {
		cg = *costG
	}
	pg := 0.0
	if profG != nil {
		pg = *profG
	}

	// 2. Stable Performance: small changes across revenue, profit & margin, and business is not in net loss
	if math.Abs(rg) <= th.StableRevenueBandPct &&
		math.Abs(pg) <= th.StableProfitBandPct &&
		math.Abs(marginDiff) <= th.StableMarginBandPP &&
		cur.NetProfit >= 0 {
		base.Status = OverallStable
		base.Label = "Stable Performance"
		base.Headline = "Performa revenue, struktur biaya, dan profitabilitas bergerak stabil"
		base.Narrative = fmt.Sprintf(
			"Net Revenue berubah %s, Total Cost %s, dan Net Profit %s dengan Net Profit Margin terjaga di %s%% (%s pp).",
			fmtSignedPct(rg), fmtSignedPct(cg), fmtSignedPct(pg), fmtNumID(cur.NetProfitMargin, 2), fmtSignedPP(marginDiff),
		)
		return base
	}

	profitUp := cur.NetProfit > prev.NetProfit && (pg > th.StableProfitBandPct || (prev.NetProfit <= 0 && cur.NetProfit > 0))
	profitDown := cur.NetProfit < prev.NetProfit && (pg < -th.StableProfitBandPct || cur.NetProfit < 0)
	revUp := rg > th.StableRevenueBandPct
	revDown := rg < -th.StableRevenueBandPct

	// 3. Negative Performance: net loss in current period, OR both revenue & profit fell, OR severe profit drop (<= -15%)
	if cur.NetProfit < 0 || (revDown && profitDown) || (profitDown && pg <= -15.0) {
		base.Status = OverallNegative
		base.Label = "Negative Performance"
		if cur.NetProfit < 0 {
			base.Headline = "Profitabilitas tertekan hingga mencatat rugi bersih pada periode berjalan"
		} else {
			base.Headline = "Penurunan profitabilitas memerlukan perhatian pada volume penjualan dan efisiensi biaya"
		}
		base.Narrative = fmt.Sprintf(
			"Net Revenue berubah %s (%s) dan Total Cost berubah %s (%s), menghasilkan Net Profit %s (%s, Net Margin %s%% / %s pp).",
			fmtSignedPct(rg), fmtRupiah(cur.NetRevenue), fmtSignedPct(cg), fmtRupiah(cur.TotalCost),
			fmtRupiah(cur.NetProfit), fmtSignedPct(pg), fmtNumID(cur.NetProfitMargin, 2), fmtSignedPP(marginDiff),
		)
		return base
	}

	// 4. Positive Performance: Net Profit > 0 & growing, AND (Revenue growing or stable with improved margin/cost efficiency)
	if cur.NetProfit > 0 && profitUp && (revUp || (math.Abs(rg) <= th.StableRevenueBandPct && marginDiff > 0)) {
		base.Status = OverallPositive
		base.Label = "Positive Performance"
		base.Headline = "Pertumbuhan bisnis sehat: peningkatan profitabilitas didukung ekspansi revenue dan kendali biaya"
		base.Narrative = fmt.Sprintf(
			"Net Revenue tumbuh %s menjadi %s sementara Total Cost berubah %s, mendorong Net Profit naik %s menjadi %s (Net Margin %s%%, %s pp).",
			fmtSignedPct(rg), fmtRupiah(cur.NetRevenue), fmtSignedPct(cg),
			fmtSignedPct(pg), fmtRupiah(cur.NetProfit), fmtNumID(cur.NetProfitMargin, 2), fmtSignedPP(marginDiff),
		)
		return base
	}

	// 5. Mixed Performance: divergent movement (e.g. revenue up but profit down/flat due to cost surge, or revenue down while cost cuts lifted profit)
	base.Status = OverallMixed
	base.Label = "Mixed Performance"
	if revUp && !profitUp {
		base.Headline = "Revenue meningkat, namun ekspansi biaya menahan pertumbuhan laba bersih"
	} else if revDown && profitUp {
		base.Headline = "Efisiensi biaya mendorong kenaikan laba meskipun volume revenue menurun"
	} else {
		base.Headline = "Pergerakan metrik utama bervariasi antara pertumbuhan omzet, biaya, dan margin"
	}
	base.Narrative = fmt.Sprintf(
		"Net Revenue berubah %s (%s), Total Cost %s (%s), dan Net Profit %s (%s) dengan perubahan Net Margin %s pp.",
		fmtSignedPct(rg), fmtRupiah(cur.NetRevenue), fmtSignedPct(cg), fmtRupiah(cur.TotalCost),
		fmtSignedPct(pg), fmtRupiah(cur.NetProfit), fmtSignedPP(marginDiff),
	)
	return base
}

// ============================================================================
// Automated Business Performance Insights (Section 7)
// ============================================================================

type SupportingMetricEvidence struct {
	Label    string `json:"label"`
	Current  string `json:"current"`
	Previous string `json:"previous"`
	Change   string `json:"change"`
}

type BusinessInsight struct {
	ID                string                     `json:"id"`
	Type              string                     `json:"type"` // POSITIVE_PERFORMANCE | COST_ALERT | PROFIT_DECLINE | COST_EFFICIENCY | DATA_QUALITY
	Tone              string                     `json:"tone"` // positive | warning | negative | info
	Title             string                     `json:"title"`
	Description       string                     `json:"description"`
	SupportingMetrics []SupportingMetricEvidence `json:"supporting_metrics"`
	ComparisonPeriod  string                     `json:"comparison_period"`
	BusinessImpact    string                     `json:"business_impact"`
	ConfidenceLevel   string                     `json:"confidence_level"` // HIGH | MEDIUM | LOW
	RecommendedAction string                     `json:"recommended_action"`
	TargetSection     string                     `json:"target_section"`
	DrilldownKey      string                     `json:"drilldown_key,omitempty"`
}

func confidenceFrom(comp DataCompletenessStatus, cur, prev PeriodFinancials) string {
	minOrders := cur.OrdersCount
	if prev.OrdersCount < minOrders {
		minOrders = prev.OrdersCount
	}
	if comp.ScorePct >= 80 && minOrders >= 20 {
		return "HIGH"
	}
	if comp.ScorePct >= 55 && minOrders >= 5 {
		return "MEDIUM"
	}
	return "LOW"
}

func GenerateBusinessInsights(
	cur, prev PeriodFinancials,
	costAnalysis CostPerformanceAnalysis,
	overall OverallPerformanceSummary,
	periodComparisonLabel string,
	comp DataCompletenessStatus,
) []BusinessInsight {
	insights := []BusinessInsight{}
	conf := confidenceFrom(comp, cur, prev)

	revG := overall.RevenueGrowthPct
	costG := overall.CostGrowthPct
	profG := overall.NetProfitGrowthPct
	marginDiff := round2(cur.NetProfitMargin - prev.NetProfitMargin)

	// 1. Primary Revenue & Profit Trajectory Insight
	if overall.Status == OverallInsufficientData {
		insights = append(insights, BusinessInsight{
			ID:    "ins-insufficient-data",
			Type:  "DATA_QUALITY",
			Tone:  "info",
			Title: "Volume Data Periode Belum Cukup untuk Evaluasi Tren Penuh",
			Description: fmt.Sprintf(
				"Tercatat %d pesanan (%s) pada periode berjalan dibanding %d pesanan (%s) pada periode pembanding.",
				cur.OrdersCount, fmtRupiah(cur.NetRevenue), prev.OrdersCount, fmtRupiah(prev.NetRevenue),
			),
			SupportingMetrics: []SupportingMetricEvidence{
				{Label: "Net Revenue", Current: fmtRupiah(cur.NetRevenue), Previous: fmtRupiah(prev.NetRevenue), Change: fmtRupiahSigned(cur.NetRevenue - prev.NetRevenue)},
				{Label: "Pesanan", Current: fmt.Sprintf("%d pesanan", cur.OrdersCount), Previous: fmt.Sprintf("%d pesanan", prev.OrdersCount), Change: fmt.Sprintf("%+d pesanan", cur.OrdersCount-prev.OrdersCount)},
			},
			ComparisonPeriod:  periodComparisonLabel,
			BusinessImpact:    "Perubahan persentase pada sampel kecil memiliki volatilitas tinggi terhadap kesimpulan margin.",
			ConfidenceLevel:   "LOW",
			RecommendedAction: "Gunakan rentang periode lebih panjang (mis. Weekly atau Monthly) atau verifikasi sinkronisasi pesanan kanal penjualan.",
			TargetSection:     "chart-revenue-profit",
			DrilldownKey:      "NET_REVENUE",
		})
	} else if revG != nil && costG != nil && profG != nil {
		if cur.NetProfit > prev.NetProfit && cur.NetProfit > 0 && *revG > 0 {
			insights = append(insights, BusinessInsight{
				ID:    "ins-positive-trajectory",
				Type:  "POSITIVE_PERFORMANCE",
				Tone:  "positive",
				Title: "Pertumbuhan Revenue Mendorong Ekspansi Net Profit",
				Description: fmt.Sprintf(
					"Net Revenue meningkat %s, sedangkan Total Cost berubah %s. Net Profit tumbuh %s menjadi %s, sejalan dengan perubahan Net Margin %s pp.",
					fmtSignedPct(*revG), fmtSignedPct(*costG), fmtSignedPct(*profG), fmtRupiah(cur.NetProfit), fmtSignedPP(marginDiff),
				),
				SupportingMetrics: []SupportingMetricEvidence{
					{Label: "Net Revenue", Current: fmtRupiah(cur.NetRevenue), Previous: fmtRupiah(prev.NetRevenue), Change: fmtSignedPct(*revG)},
					{Label: "Total Cost", Current: fmtRupiah(cur.TotalCost), Previous: fmtRupiah(prev.TotalCost), Change: fmtSignedPct(*costG)},
					{Label: "Net Profit", Current: fmtRupiah(cur.NetProfit), Previous: fmtRupiah(prev.NetProfit), Change: fmtSignedPct(*profG)},
				},
				ComparisonPeriod:  periodComparisonLabel,
				BusinessImpact:    fmt.Sprintf("Penambahan laba bersih sebesar %s dengan Net Margin %s%%.", fmtRupiahSigned(cur.NetProfit-prev.NetProfit), fmtNumID(cur.NetProfitMargin, 2)),
				ConfidenceLevel:   conf,
				RecommendedAction: "Tinjau kontribusi kanal dan SKU utama pada tabel detail untuk menjaga konsistensi ketersediaan stok dan struktur margin.",
				TargetSection:     "chart-revenue-profit",
				DrilldownKey:      "NET_REVENUE",
			})
		} else if *revG > 0 && cur.NetProfit < prev.NetProfit {
			driverText := "kenaikan beban biaya"
			if costAnalysis.TopCostIncrease != nil {
				driverText = fmt.Sprintf("kenaikan %s (+%s)", costAnalysis.TopCostIncrease.Label, fmtRupiah(costAnalysis.TopCostIncrease.DifferenceAmount))
			}
			insights = append(insights, BusinessInsight{
				ID:    "ins-profit-compression",
				Type:  "PROFIT_DECLINE",
				Tone:  "negative",
				Title: "Revenue Meningkat Namun Net Profit Terkoreksi",
				Description: fmt.Sprintf(
					"Net Revenue meningkat %s, tetapi Net Profit turun %s (%s) yang berkorelasi dengan %s.",
					fmtSignedPct(*revG), fmtSignedPct(*profG), fmtRupiahSigned(cur.NetProfit-prev.NetProfit), driverText,
				),
				SupportingMetrics: []SupportingMetricEvidence{
					{Label: "Net Revenue", Current: fmtRupiah(cur.NetRevenue), Previous: fmtRupiah(prev.NetRevenue), Change: fmtSignedPct(*revG)},
					{Label: "Net Profit", Current: fmtRupiah(cur.NetProfit), Previous: fmtRupiah(prev.NetProfit), Change: fmtSignedPct(*profG)},
					{Label: "Net Profit Margin", Current: fmtNumID(cur.NetProfitMargin, 2) + "%", Previous: fmtNumID(prev.NetProfitMargin, 2) + "%", Change: fmtSignedPP(marginDiff) + " pp"},
				},
				ComparisonPeriod:  periodComparisonLabel,
				BusinessImpact:    fmt.Sprintf("Kompresi Net Margin sebesar %s pp mengurangi laba bersih %s.", fmtSignedPP(marginDiff), fmtRupiah(prev.NetProfit-cur.NetProfit)),
				ConfidenceLevel:   conf,
				RecommendedAction: "Evaluasi struktur diskon, perubahan HPP, dan komponen biaya yang tumbuh melampaui laju pertumbuhan revenue.",
				TargetSection:     "cost-analysis",
				DrilldownKey:      "TOTAL_COST",
			})
		} else if cur.NetProfit < prev.NetProfit {
			insights = append(insights, BusinessInsight{
				ID:    "ins-profit-decline",
				Type:  "PROFIT_DECLINE",
				Tone:  "negative",
				Title: "Penurunan Net Profit Dibanding Periode Pembanding",
				Description: fmt.Sprintf(
					"Net Revenue bergerak %s sementara Total Cost bergerak %s, sehingga Net Profit berubah %s menjadi %s.",
					fmtSignedPct(*revG), fmtSignedPct(*costG), fmtSignedPct(*profG), fmtRupiah(cur.NetProfit),
				),
				SupportingMetrics: []SupportingMetricEvidence{
					{Label: "Net Revenue", Current: fmtRupiah(cur.NetRevenue), Previous: fmtRupiah(prev.NetRevenue), Change: fmtSignedPct(*revG)},
					{Label: "Recognized Revenue", Current: fmtRupiah(cur.RecognizedRevenue), Previous: fmtRupiah(prev.RecognizedRevenue), Change: fmtRupiahSigned(cur.RecognizedRevenue - prev.RecognizedRevenue)},
					{Label: "Net Profit", Current: fmtRupiah(cur.NetProfit), Previous: fmtRupiah(prev.NetProfit), Change: fmtSignedPct(*profG)},
				},
				ComparisonPeriod:  periodComparisonLabel,
				BusinessImpact:    fmt.Sprintf("Selisih laba bersih %s (Net Margin %s%% vs %s%%).", fmtRupiahSigned(cur.NetProfit-prev.NetProfit), fmtNumID(cur.NetProfitMargin, 2), fmtNumID(prev.NetProfitMargin, 2)),
				ConfidenceLevel:   conf,
				RecommendedAction: "Periksa tren konversi kanal penjualan serta kategori biaya tetap yang tidak turun proporsional terhadap omzet.",
				TargetSection:     "chart-revenue-profit",
				DrilldownKey:      "NET_REVENUE",
			})
		}
	}

	// 2. Top Cost Alert (any cost category growing faster than revenue with material IDR increase)
	if top := costAnalysis.TopCostIncrease; top != nil && top.DifferenceAmount >= 25000 {
		revRate := 0.0
		if revG != nil {
			revRate = *revG
		}
		topPctStr := "Baru"
		outpaced := revRate <= 0
		if top.DifferencePct != nil {
			topPctStr = fmtSignedPct(*top.DifferencePct)
			if *top.DifferencePct > revRate+2.0 {
				outpaced = true
			}
		}
		title := fmt.Sprintf("Kenaikan Terbesar pada %s", top.Label)
		tone := "info"
		action := fmt.Sprintf("Buka drill-down %s untuk memverifikasi transaksi sumber peningkatan biaya.", top.Label)
		if outpaced {
			title = fmt.Sprintf("Cost Alert: %s Tumbuh Lebih Cepat dari Revenue", top.Label)
			tone = "warning"
			action = fmt.Sprintf("Tinjau rincian %s pada %s dan evaluasi kesesuaiannya terhadap kenaikan volume penjualan.", top.Label, top.SourceSystem)
		}
		insights = append(insights, BusinessInsight{
			ID:    "ins-top-cost-increase-" + strings.ToLower(top.Key),
			Type:  "COST_ALERT",
			Tone:  tone,
			Title: title,
			Description: fmt.Sprintf(
				"%s meningkat %s (%s) dari %s menjadi %s, kini berkontribusi %s%% terhadap Total Cost dan %s%% terhadap Net Revenue.",
				top.Label, fmtRupiahSigned(top.DifferenceAmount), topPctStr,
				fmtRupiah(top.PreviousCost), fmtRupiah(top.CurrentCost),
				fmtNumID(top.ContributionToTotalCost, 1), fmtNumID(top.ContributionToRevenue, 1),
			),
			SupportingMetrics: []SupportingMetricEvidence{
				{Label: top.Label, Current: fmtRupiah(top.CurrentCost), Previous: fmtRupiah(top.PreviousCost), Change: fmtRupiahSigned(top.DifferenceAmount) + " (" + topPctStr + ")"},
				{Label: "Porsi thd Revenue", Current: fmtNumID(top.ContributionToRevenue, 1) + "%", Previous: fmtNumID(top.PrevContributionToRevenue, 1) + "%", Change: fmtSignedPP(top.RevenueRatioChangePP) + " pp"},
			},
			ComparisonPeriod:  periodComparisonLabel,
			BusinessImpact:    fmt.Sprintf("Menambah beban biaya periode sebesar %s (%s pp terhadap Net Revenue).", fmtRupiah(top.DifferenceAmount), fmtSignedPP(top.RevenueRatioChangePP)),
			ConfidenceLevel:   conf,
			RecommendedAction: action,
			TargetSection:     "chart-cost-comparison",
			DrilldownKey:      top.DrilldownKey,
		})
	}

	// 3. Cost Efficiency / Cost-to-Revenue Ratio Insight
	if cur.NetRevenue > 0 && prev.NetRevenue > 0 && math.Abs(costAnalysis.CostEfficiency.ChangePP) >= 0.5 {
		ce := costAnalysis.CostEfficiency
		tone := "positive"
		title := "Efisiensi Biaya Membaik (Cost-to-Revenue Ratio Menurun)"
		action := "Pertahankan komposisi biaya operasional dan pantau konsistensi rasio biaya pada periode berikutnya."
		if !ce.IsImproved {
			tone = "warning"
			title = "Cost-to-Revenue Ratio Meningkat Dibanding Periode Lalu"
			action = "Bandingkan grafik Cost Comparison untuk mengidentifikasi komponen biaya dengan kenaikan rasio terbesar terhadap revenue."
		}
		insights = append(insights, BusinessInsight{
			ID:          "ins-cost-efficiency",
			Type:        "COST_EFFICIENCY",
			Tone:        tone,
			Title:       title,
			Description: ce.Summary,
			SupportingMetrics: []SupportingMetricEvidence{
				{Label: "Cost-to-Revenue Ratio", Current: fmtNumID(ce.CurrentCostToRevenuePct, 1) + "%", Previous: fmtNumID(ce.PreviousCostToRevenuePct, 1) + "%", Change: fmtSignedPP(ce.ChangePP) + " pp"},
				{Label: "Gross Profit Margin", Current: fmtNumID(cur.GrossProfitMargin, 1) + "%", Previous: fmtNumID(prev.GrossProfitMargin, 1) + "%", Change: fmtSignedPP(cur.GrossProfitMargin-prev.GrossProfitMargin) + " pp"},
			},
			ComparisonPeriod:  periodComparisonLabel,
			BusinessImpact:    fmt.Sprintf("Perubahan %s pp pada rasio biaya setara sekitar %s pada level Net Revenue saat ini.", fmtSignedPP(ce.ChangePP), fmtRupiah(math.Abs(ce.ChangePP/100.0)*cur.NetRevenue)),
			ConfidenceLevel:   conf,
			RecommendedAction: action,
			TargetSection:     "chart-profitability",
			DrilldownKey:      "TOTAL_COST",
		})
	}

	// 4. Top Cost Reduction Insight (when a category materially decreased)
	if red := costAnalysis.TopCostReduction; red != nil && math.Abs(red.DifferenceAmount) >= 25000 {
		redPct := ""
		if red.DifferencePct != nil {
			redPct = " (" + fmtSignedPct(*red.DifferencePct) + ")"
		}
		insights = append(insights, BusinessInsight{
			ID:    "ins-top-cost-reduction-" + strings.ToLower(red.Key),
			Type:  "COST_EFFICIENCY",
			Tone:  "positive",
			Title: fmt.Sprintf("Penghematan Biaya Terbesar pada %s", red.Label),
			Description: fmt.Sprintf(
				"%s turun %s%s dari %s menjadi %s.",
				red.Label, fmtRupiah(math.Abs(red.DifferenceAmount)), redPct, fmtRupiah(red.PreviousCost), fmtRupiah(red.CurrentCost),
			),
			SupportingMetrics: []SupportingMetricEvidence{
				{Label: red.Label, Current: fmtRupiah(red.CurrentCost), Previous: fmtRupiah(red.PreviousCost), Change: fmtRupiahSigned(red.DifferenceAmount) + redPct},
			},
			ComparisonPeriod:  periodComparisonLabel,
			BusinessImpact:    fmt.Sprintf("Mengurangi total pengeluaran sebesar %s.", fmtRupiah(math.Abs(red.DifferenceAmount))),
			ConfidenceLevel:   conf,
			RecommendedAction: fmt.Sprintf("Pastikan penurunan %s mencerminkan efisiensi aktual dan bukan keterlambatan pencatatan biaya atau penurunan trafik produktif.", red.Label),
			TargetSection:     "cost-analysis",
			DrilldownKey:      red.DrilldownKey,
		})
	}

	// 5. Data Completeness / Missing HPP / Unposted Expenses Transparency Insight
	if cur.MissingHPPSKUs > 0 || cur.UnpostedDraftExpenses > 0 || cur.UnrecognizedRevenue > 0 {
		parts := []string{}
		if cur.MissingHPPSKUs > 0 {
			parts = append(parts, fmt.Sprintf("%d SKU terjual belum memiliki HPP di PROViO Procure", cur.MissingHPPSKUs))
		}
		if cur.UnrecognizedRevenue > 0 {
			parts = append(parts, fmt.Sprintf("%s pesanan aktif belum selesai pengakuan settlement-nya", fmtRupiah(cur.UnrecognizedRevenue)))
		}
		if cur.UnpostedDraftExpenses > 0 {
			parts = append(parts, fmt.Sprintf("%s jurnal biaya masih berstatus DRAFT (Unposted)", fmtRupiah(cur.UnpostedDraftExpenses)))
		}
		insights = append(insights, BusinessInsight{
			ID:          "ins-data-governance",
			Type:        "DATA_QUALITY",
			Tone:        "info",
			Title:       "Catatan Kelengkapan Data & Pengakuan Akuntansi",
			Description: "Terdeteksi " + strings.Join(parts, "; ") + ".",
			SupportingMetrics: []SupportingMetricEvidence{
				{Label: "Recognized Revenue", Current: fmtRupiah(cur.RecognizedRevenue), Previous: fmtRupiah(prev.RecognizedRevenue), Change: fmt.Sprintf("Unrecognized: %s", fmtRupiah(cur.UnrecognizedRevenue))},
				{Label: "Cakupan HPP", Current: fmtNumID(comp.HPPCoveragePct, 1) + "%", Previous: "Target 100%", Change: fmt.Sprintf("%d SKU tanpa HPP", cur.MissingHPPSKUs)},
			},
			ComparisonPeriod:  periodComparisonLabel,
			BusinessImpact:    "Kelengkapan HPP dan posting jurnal biaya memastikan Gross Profit serta Net Profit mencerminkan realisasi penuh.",
			ConfidenceLevel:   conf,
			RecommendedAction: "Lengkapi HPP varian di PROViO Procure / Finance Calculator dan lakukan posting jurnal pengeluaran DRAFT di PROViO Finance.",
			TargetSection:     "detailed-table",
			DrilldownKey:      "COGS",
		})
	}

	// Sort only if empty fallback needed
	if len(insights) == 0 {
		insights = append(insights, BusinessInsight{
			ID:          "ins-stable-summary",
			Type:        "POSITIVE_PERFORMANCE",
			Tone:        "info",
			Title:       overall.Headline,
			Description: overall.Narrative,
			SupportingMetrics: []SupportingMetricEvidence{
				{Label: "Net Revenue", Current: fmtRupiah(cur.NetRevenue), Previous: fmtRupiah(prev.NetRevenue), Change: fmtRupiahSigned(cur.NetRevenue - prev.NetRevenue)},
				{Label: "Net Profit", Current: fmtRupiah(cur.NetProfit), Previous: fmtRupiah(prev.NetProfit), Change: fmtRupiahSigned(cur.NetProfit - prev.NetProfit)},
			},
			ComparisonPeriod:  periodComparisonLabel,
			BusinessImpact:    fmt.Sprintf("Net Profit tercatat %s dengan Net Margin %s%%.", fmtRupiah(cur.NetProfit), fmtNumID(cur.NetProfitMargin, 2)),
			ConfidenceLevel:   conf,
			RecommendedAction: "Pantau tren harian pada grafik Revenue & Profit Trend.",
			TargetSection:     "chart-revenue-profit",
		})
	}
	_ = sort.Slice
	return insights
}

// ============================================================================
// Indonesian Formatting Helpers for Deterministic Evidence Narratives
// ============================================================================

func fmtRupiah(v float64) string {
	neg := v < -0.5
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, byte(c))
	}
	if neg {
		return "-Rp " + string(out)
	}
	return "Rp " + string(out)
}

func fmtRupiahSigned(v float64) string {
	if v > 0.5 {
		return "+" + fmtRupiah(v)
	}
	return fmtRupiah(v)
}

func fmtNumID(v float64, decimals int) string {
	format := fmt.Sprintf("%%.%df", decimals)
	s := fmt.Sprintf(format, v)
	return strings.ReplaceAll(s, ".", ",")
}

func fmtSignedPct(v float64) string {
	sign := ""
	if v > 0 {
		sign = "+"
	}
	return sign + fmtNumID(v, 1) + "%"
}

func fmtSignedPP(v float64) string {
	sign := ""
	if v > 0 {
		sign = "+"
	}
	return sign + fmtNumID(v, 2)
}
