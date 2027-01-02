package insight

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"PROVIO/api/internal/infrastructure/envfile"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestResolveComparisonWindowsAllGranularitiesAndElapsedDays(t *testing.T) {
	// Simulated "today" = 2026-12-07 (7 days elapsed in December 2026, Q4 2026, and Year 2026)
	now := time.Date(2026, time.December, 7, 15, 30, 0, 0, time.FixedZone("WIB", 7*3600))

	// 1. Monthly in-progress WITH elapsed-days alignment: Dec 1..7 2026 vs Nov 1..7 2026
	winMonthly, err := ResolveComparisonWindows(ComparisonRequest{
		Granularity:      GranularityMonthly,
		ComparisonMode:   ComparePreviousPeriod,
		AnchorDate:       "2026-12",
		AlignElapsedDays: true,
	}, now)
	if err != nil {
		t.Fatalf("monthly elapsed: %v", err)
	}
	if winMonthly.Current.From != "2026-12-01" || winMonthly.Current.To != "2026-12-07" || winMonthly.Current.Days != 7 {
		t.Fatalf("unexpected current monthly window: %+v", winMonthly.Current)
	}
	if winMonthly.Comparison.From != "2026-11-01" || winMonthly.Comparison.To != "2026-11-07" || winMonthly.Comparison.Days != 7 {
		t.Fatalf("expected apple-to-apples Nov 1..7 comparison, got %+v", winMonthly.Comparison)
	}

	// 2. Same Period Last Year (YoY) on completed month: Nov 2026 vs Nov 2025
	winYoY, err := ResolveComparisonWindows(ComparisonRequest{
		Granularity:      GranularityMonthly,
		ComparisonMode:   CompareSamePeriodLastYear,
		AnchorDate:       "2026-11",
		AlignElapsedDays: true,
	}, now)
	if err != nil {
		t.Fatalf("monthly YoY: %v", err)
	}
	if winYoY.Current.From != "2026-11-01" || winYoY.Current.To != "2026-11-30" {
		t.Fatalf("unexpected Nov 2026 bounds: %+v", winYoY.Current)
	}
	if winYoY.Comparison.From != "2025-11-01" || winYoY.Comparison.To != "2025-11-30" {
		t.Fatalf("unexpected Nov 2025 YoY bounds: %+v", winYoY.Comparison)
	}

	// 3. Quarterly Q3 2026 vs Q2 2026 (completed quarters)
	winQ, err := ResolveComparisonWindows(ComparisonRequest{
		Granularity:      GranularityQuarterly,
		ComparisonMode:   ComparePreviousPeriod,
		AnchorDate:       "2026-Q3",
		AlignElapsedDays: true,
	}, now)
	if err != nil {
		t.Fatalf("quarterly: %v", err)
	}
	if winQ.Current.From != "2026-07-01" || winQ.Current.To != "2026-09-30" {
		t.Fatalf("unexpected Q3 bounds: %+v", winQ.Current)
	}
	if winQ.Comparison.From != "2026-04-01" || winQ.Comparison.To != "2026-06-30" {
		t.Fatalf("unexpected Q2 bounds: %+v", winQ.Comparison)
	}

	// 4. Multi-Period Weekly (Current + 3 prior weeks = 1 comparison + 2 additional)
	winMulti, err := ResolveComparisonWindows(ComparisonRequest{
		Granularity:      GranularityWeekly,
		ComparisonMode:   CompareMultiPeriod,
		AnchorDate:       "2026-12-07",
		MultiPeriodCount: 3,
	}, now)
	if err != nil {
		t.Fatalf("multi-period weekly: %v", err)
	}
	if winMulti.Current.Days != 7 || winMulti.Comparison.Days != 7 || len(winMulti.Additional) != 2 {
		t.Fatalf("unexpected multi-period weekly windows: cur=%+v comp=%+v add=%d",
			winMulti.Current, winMulti.Comparison, len(winMulti.Additional))
	}
}

func TestAccountingFormulasMarginPPAndCostAnalysis(t *testing.T) {
	// Previous Period: NetRev = 100,000,000 | RecognizedRev = 100,000,000 | COGS = 40,000,000
	// MP = 12,000,000 | Ship = 3,000,000 | Mkt = 10,000,000 | Opex = 5,000,000 | Other = 2,000,000 (Unposted DRAFT = 9,000,000)
	prev := ComputePeriodFinancials(RawPeriodTotals{
		OrdersCount:         500,
		RecognizedOrdersCnt: 500,
		UnitsSold:           1000,
		GrossRevenue:        110_000_000,
		SellerDiscounts:     10_000_000,
		NetRevenue:          100_000_000,
		RecognizedRevenue:   100_000_000,
		COGS:                CostQualitySplit{Total: 40_000_000, ActualAmount: 40_000_000},
		RecognizedCOGS:      40_000_000,
		MarketplaceFees:     CostQualitySplit{Total: 12_000_000, ActualAmount: 12_000_000},
		RecognizedMPFees:    12_000_000,
		ShippingCosts:       CostQualitySplit{Total: 3_000_000, ActualAmount: 3_000_000},
		RecognizedShipping:  3_000_000,
		MarketingCosts:      CostQualitySplit{Total: 10_000_000, ActualAmount: 10_000_000},
		OperationalCosts:    CostQualitySplit{Total: 5_000_000, PostedAmount: 5_000_000, UnpostedAmount: 9_000_000},
		OtherCosts:          CostQualitySplit{Total: 2_000_000, PostedAmount: 2_000_000},
	})

	// Verify exact Section 6 accounting formulas on Previous Period:
	// Gross Profit = 100M - 40M = 60M (60.00%)
	// Operating Expenses = 12M + 3M + 10M + 5M = 30M -> Operating Profit = 60M - 30M = 30M
	// Total Cost = 40M + 30M + 2M = 72M (Unposted 9M MUST NOT be added!) -> Cost-to-Revenue = 72.00%
	// Net Profit = 100M - 72M = 28M -> Net Margin = 28.00%
	if prev.GrossProfit != 60_000_000 || prev.OperatingProfit != 30_000_000 || prev.TotalCost != 72_000_000 || prev.NetProfit != 28_000_000 {
		t.Fatalf("unexpected prev formulas: gross=%f op=%f totCost=%f net=%f",
			prev.GrossProfit, prev.OperatingProfit, prev.TotalCost, prev.NetProfit)
	}
	if prev.UnpostedDraftExpenses != 9_000_000 {
		t.Fatalf("expected 9M unposted draft expenses tracked separately, got %f", prev.UnpostedDraftExpenses)
	}
	if prev.GrossProfitMargin != 60.0 || prev.NetProfitMargin != 28.0 || prev.CostToRevenueRatio != 72.0 {
		t.Fatalf("unexpected prev margins: gm=%f nm=%f ctr=%f", prev.GrossProfitMargin, prev.NetProfitMargin, prev.CostToRevenueRatio)
	}

	// Current Period: NetRev grows +20% to 120M; Marketing surges +50% to 15M; Operational drops -20% to 4M
	// COGS = 48M, MP = 14M, Ship = 3M, Mkt = 15M, Opex = 4M, Other = 2M -> TotalCost = 86M (71.67%) -> NetProfit = 34M (28.33%)
	cur := ComputePeriodFinancials(RawPeriodTotals{
		OrdersCount:         600,
		RecognizedOrdersCnt: 600,
		UnitsSold:           1200,
		GrossRevenue:        130_000_000,
		SellerDiscounts:     10_000_000,
		NetRevenue:          120_000_000,
		RecognizedRevenue:   120_000_000,
		COGS:                CostQualitySplit{Total: 48_000_000, ActualAmount: 48_000_000},
		RecognizedCOGS:      48_000_000,
		MarketplaceFees:     CostQualitySplit{Total: 14_000_000, ActualAmount: 14_000_000},
		RecognizedMPFees:    14_000_000,
		ShippingCosts:       CostQualitySplit{Total: 3_000_000, ActualAmount: 3_000_000},
		RecognizedShipping:  3_000_000,
		MarketingCosts:      CostQualitySplit{Total: 15_000_000, ActualAmount: 15_000_000},
		OperationalCosts:    CostQualitySplit{Total: 4_000_000, PostedAmount: 4_000_000},
		OtherCosts:          CostQualitySplit{Total: 2_000_000, PostedAmount: 2_000_000},
	})

	// Margin change MUST be in percentage points (pp): 28.33% - 28.00% = +0.33 pp (NOT relative % growth!)
	marginComp := BuildMetricComparison("NET_PROFIT_MARGIN", "Net Profit Margin", "PROFIT", "PCT", "PROViO Finance", "NET_PROFIT",
		cur.NetProfitMargin, prev.NetProfitMargin, false, 20.0)
	if marginComp.MarginChangePP == nil || math.Abs(*marginComp.MarginChangePP-0.33) > 0.01 || marginComp.DifferencePct != nil {
		t.Fatalf("expected margin change +0.33 pp and nil relative pct, got pp=%v pct=%v", marginComp.MarginChangePP, marginComp.DifferencePct)
	}

	// Cost Analysis: Top Cost Increase = COGS (+8M), Top Cost Reduction = Operational (-1M), Highest Contribution = COGS (48M)
	ca := AnalyzeCostCategories(cur, prev)
	if ca.TopCostIncrease == nil || ca.TopCostIncrease.Key != "COGS" || ca.TopCostIncrease.DifferenceAmount != 8_000_000 {
		t.Fatalf("expected COGS as top nominal cost increase (+8M), got %+v", ca.TopCostIncrease)
	}
	if ca.TopCostReduction == nil || ca.TopCostReduction.Key != "OPERATIONAL_COSTS" || ca.TopCostReduction.DifferenceAmount != -1_000_000 {
		t.Fatalf("expected OPERATIONAL_COSTS as top cost reduction (-1M), got %+v", ca.TopCostReduction)
	}
	if ca.HighestCostContribution == nil || ca.HighestCostContribution.Key != "COGS" {
		t.Fatalf("expected COGS as highest cost contributor, got %+v", ca.HighestCostContribution)
	}

	// Overall classification: Revenue +20%, Profit +21.4% -> POSITIVE_PERFORMANCE
	compStatus := DataCompletenessStatus{ScorePct: 95, Status: "COMPLETE", HPPCoveragePct: 100, EscrowConfirmedPct: 100}
	ov := ClassifyOverallPerformance(cur, prev, compStatus, DefaultClassificationThresholds())
	if ov.Status != OverallPositive {
		t.Fatalf("expected POSITIVE_PERFORMANCE, got %s (%s)", ov.Status, ov.Headline)
	}

	// Divergent case: Revenue grows +15% (115M), but COGS + Marketing surge so Net Profit drops from 28M to 20M -> MIXED_PERFORMANCE
	curCompressed := cur
	curCompressed.NetRevenue = 115_000_000
	curCompressed.RecognizedRevenue = 115_000_000
	curCompressed.TotalCost = 95_000_000
	curCompressed.NetProfit = 20_000_000
	curCompressed.NetProfitMargin = 17.39
	ovMixed := ClassifyOverallPerformance(curCompressed, prev, compStatus, DefaultClassificationThresholds())
	if ovMixed.Status != OverallNegative && ovMixed.Status != OverallMixed {
		t.Fatalf("expected MIXED or NEGATIVE when revenue rises but profit drops -28.6%%, got %s", ovMixed.Status)
	}

	// Insufficient data case: 2 orders & Rp 50,000
	tiny := ComputePeriodFinancials(RawPeriodTotals{OrdersCount: 2, NetRevenue: 50_000, RecognizedRevenue: 50_000})
	ovIns := ClassifyOverallPerformance(tiny, prev, compStatus, DefaultClassificationThresholds())
	if ovIns.Status != OverallInsufficientData {
		t.Fatalf("expected INSUFFICIENT_DATA, got %s", ovIns.Status)
	}

	// Insights MUST all contain numeric supporting evidence and recommended action
	insights := GenerateBusinessInsights(cur, prev, ca, ov, "01–07 Des 2026 vs 01–07 Nov 2026", compStatus)
	if len(insights) == 0 {
		t.Fatal("expected non-empty insights")
	}
	for _, ins := range insights {
		if ins.Title == "" || ins.Description == "" || len(ins.SupportingMetrics) == 0 || ins.RecommendedAction == "" || ins.ConfidenceLevel == "" {
			t.Fatalf("incomplete insight contract: %+v", ins)
		}
	}
}

func TestComparisonSummaryLiveDBSmoke(t *testing.T) {
	envfile.LoadOptional("../../../../.env", "../../.env", ".env")
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("db unreachable in current environment: %v", err)
	}

	var merchantID string
	_ = pool.QueryRow(ctx, `
		SELECT merchant_id::text FROM commerce.orders
		WHERE order_status NOT IN ('CANCELLED', 'UNPAID')
		GROUP BY merchant_id ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchantID)
	if merchantID == "" {
		t.Skip("no merchant with orders")
	}

	m := New(pool)
	sctx := WithMerchant(ctx, merchantID)

	res, err := NewComparisons(m).ComparisonSummary(sctx, merchantID, ComparisonRequest{
		Granularity:      GranularityWeekly,
		ComparisonMode:   CompareMultiPeriod,
		AlignElapsedDays: true,
		MultiPeriodCount: 3,
	})
	if err != nil {
		t.Fatalf("ComparisonSummary failed: %v", err)
	}
	if len(res.ComparisonTable) < 12 || len(res.Insights) == 0 {
		t.Fatalf("unexpected empty comparison table (%d) or insights (%d)", len(res.ComparisonTable), len(res.Insights))
	}

	for _, dk := range []string{"NET_REVENUE", "COGS", "MARKETPLACE_FEES", "MARKETING_COSTS", "OPERATIONAL_COSTS"} {
		dd, err := NewComparisons(m).ComparisonDrilldown(sctx, merchantID, dk, ComparisonRequest{
			Granularity:      GranularityMonthly,
			ComparisonMode:   ComparePreviousPeriod,
			AlignElapsedDays: true,
		})
		if err != nil {
			t.Fatalf("ComparisonDrilldown(%s) failed: %v", dk, err)
		}
		_ = dd
	}
	t.Logf("ComparisonSummary Live OK: cur=%s (%d orders, netRev=%.0f, netProfit=%.0f) vs comp=%s (%d orders, netRev=%.0f) overall=%s insights=%d",
		res.Windows.Current.Label, res.Current.OrdersCount, res.Current.NetRevenue, res.Current.NetProfit,
		res.Windows.Comparison.Label, res.Comparison.OrdersCount, res.Comparison.NetRevenue,
		res.Overall.Status, len(res.Insights))
}
