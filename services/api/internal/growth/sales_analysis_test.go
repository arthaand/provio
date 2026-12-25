package growth

import (
	"math"
	"testing"
	"time"
)

func TestResolveSalesAnalysisPeriods(t *testing.T) {
	loc := jakartaLocation()
	now := time.Date(2026, 12, 21, 14, 0, 0, 0, loc)

	// Default: prev month MTD vs current month MTD
	sA, eA, sB, eB, err := resolveSalesAnalysisPeriods(now, "", "", "", "", loc)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sA.Format("2006-01-02") != "2026-11-01" || eA.Format("2006-01-02") != "2026-11-21" {
		t.Fatalf("unexpected period A: %s..%s", sA.Format("2006-01-02"), eA.Format("2006-01-02"))
	}
	if sB.Format("2006-01-02") != "2026-12-01" || eB.Format("2006-01-02") != "2026-12-21" {
		t.Fatalf("unexpected period B: %s..%s", sB.Format("2006-01-02"), eB.Format("2006-01-02"))
	}

	// Custom full month vs MTD
	sA, eA, sB, eB, err = resolveSalesAnalysisPeriods(now, "2026-10-01", "2026-10-31", "2026-12-01", "2026-12-21", loc)
	if err != nil {
		t.Fatalf("unexpected custom err: %v", err)
	}
	if inclusiveDays(sA, eA) != 31 || inclusiveDays(sB, eB) != 21 {
		t.Fatalf("unexpected days: %d vs %d", inclusiveDays(sA, eA), inclusiveDays(sB, eB))
	}

	// Invalid reversed range
	if _, _, _, _, err := resolveSalesAnalysisPeriods(now, "2026-10-31", "2026-10-01", "2026-12-01", "2026-12-21", loc); err == nil {
		t.Fatalf("expected error for reversed range")
	}
	// Missing partial date
	if _, _, _, _, err := resolveSalesAnalysisPeriods(now, "2026-10-01", "", "2026-12-01", "2026-12-21", loc); err == nil {
		t.Fatalf("expected error for partial dates")
	}
}

func TestComputeSalesDecompositionAdditive(t *testing.T) {
	a := finalizePeriodMetrics(SalesPeriodMetrics{From: "2026-10-01", To: "2026-10-31", Days: 31}, 1785, 117, 152842663, 0)
	b := finalizePeriodMetrics(SalesPeriodMetrics{From: "2026-12-01", To: "2026-12-21", Days: 21}, 847, 50, 49514046, 0)

	d := computeSalesDecomposition(a, b)
	reconstructed := d.DayGapEffect + d.OrderVolumeEffect + d.AOVEffect
	if math.Abs(reconstructed-d.TotalDelta) > 1 {
		t.Fatalf("decomposition not additive: %v + %v + %v = %v != %v",
			d.DayGapEffect, d.OrderVolumeEffect, d.AOVEffect, reconstructed, d.TotalDelta)
	}
	if d.DayGap != -10 {
		t.Fatalf("expected DayGap=-10, got %d", d.DayGap)
	}
	if d.DayGapEffect >= 0 || d.OrderVolumeEffect >= 0 || d.AOVEffect >= 0 {
		t.Fatalf("expected all 3 effects negative for Oct->Dec drop, got day=%v vol=%v aov=%v",
			d.DayGapEffect, d.OrderVolumeEffect, d.AOVEffect)
	}
}

func TestBuildSalesInsights(t *testing.T) {
	a := finalizePeriodMetrics(SalesPeriodMetrics{From: "2026-10-01", To: "2026-10-31", Days: 31}, 1785, 117, 152842663, 0)
	b := finalizePeriodMetrics(SalesPeriodMetrics{From: "2026-12-01", To: "2026-12-21", Days: 21}, 847, 50, 49514046, 0)
	rep := SalesAnalysisReport{
		PeriodA:           a,
		PeriodB:           b,
		Comparison:        computeSalesDecomposition(a, b),
		Stores:            []StoreComparisonRow{{StoreName: "diamonic.mall", NetSalesDelta: -90000000, ShareOfDropPct: 87.1, SalesPerDayA: 4200000, SalesPerDayB: 1700000, SalesPerDayDeltaPct: -59.5}},
		StockoutSKUCount:  4,
		StockoutDropTotal: 15000000,
		StockoutSKUs:      []SKUComparisonRow{{SKU: "SKU-TOPIX"}},
		TopGrowingSKUs:    []SKUComparisonRow{{SKU: "SKU-TOP1", SalesDelta: 3000000, QtyA: 10, QtyB: 45, AvailableStock: 30}},
		Ads: buildAdsComparison(
			AdsPeriodMetrics{Spend: 31000000, SpendPerDay: 1000000, GMV: 70000000, ROAS: 2.26, ConvRatePct: 2.1},
			AdsPeriodMetrics{Spend: 10500000, SpendPerDay: 500000, GMV: 25000000, ROAS: 2.38, ConvRatePct: 1.9},
		),
	}
	insights := buildSalesInsights(rep)
	if len(insights) < 4 {
		t.Fatalf("expected rich insights, got %d", len(insights))
	}
}
