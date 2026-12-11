package insight

import (
	"testing"
	"time"
)

// trendFixture builds a product sold for 60 days, units(i) on day i (0 = 60 days ago).
func trendFixture(id string, units func(i int) float64, price, cost, adsPerDay float64, stock int, to time.Time) *trendRaw {
	r := &trendRaw{id: id, name: id, stores: map[string]bool{"Toko": true}, channels: map[string]bool{"SHOPEE": true}, days: map[string]*trendDay{},
		stock: stock, unitCost: cost, first: to.AddDate(0, 0, -59)}
	for i := 0; i < 60; i++ {
		u := units(i)
		d := r.day(to.AddDate(0, 0, i-59).Format("2006-01-02"))
		d.units, d.orders, d.revenue, d.cost, d.costedUnits = u, u, u*price, u*cost, u
		d.fees = u * price * 0.15
		d.spend, d.clicks, d.adOrd = adsPerDay, adsPerDay/500, adsPerDay/500*0.05
	}
	return r
}

func TestProductTrendJudgesDemandAndProfitNotRevenue(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	rep := ProductTrendReport{Period: 30, From: to.AddDate(0, 0, -29).Format("2006-01-02"), To: to.Format("2006-01-02"),
		PrevFrom: to.AddDate(0, 0, -59).Format("2006-01-02"), PrevTo: to.AddDate(0, 0, -30).Format("2006-01-02"),
		HistoryStart: to.AddDate(0, 0, -59).Format("2006-01-02"), HistoryDays: 60, Comparable: true, Products: []TrendProduct{}}
	raws := map[string]*trendRaw{
		// Big seller losing money and selling less each week.
		"big": trendFixture("big", func(i int) float64 { return 60 - 0.6*float64(i) }, 100000, 80000, 400000, 900, to),
		// Small product, demand rising, healthy margin, stock for about 10 days.
		"rising": trendFixture("rising", func(i int) float64 { return 1 + 0.15*float64(i) }, 50000, 20000, 0, 80, to),
		// Stocked, sold only long ago.
		"dead": trendFixture("dead", func(i int) float64 {
			if i < 5 {
				return 1
			}
			return 0
		}, 30000, 10000, 0, 40, to),
	}
	out := finishTrendReport(rep, raws)
	got := map[string]TrendProduct{}
	for _, p := range out.Products {
		got[p.ProductID] = p
	}
	big, rising, dead := got["big"], got["rising"], got["dead"]
	if big.Revenue <= rising.Revenue*5 {
		t.Fatalf("fixture: big revenue %v, rising %v", big.Revenue, rising.Revenue)
	}
	if big.Score >= rising.Score {
		t.Errorf("a large losing, shrinking product scores %d, above a small growing profitable one (%d)", big.Score, rising.Score)
	}
	if big.Class != ClassDeclining || big.Recommendation.Action != ActStop {
		t.Errorf("big: %s / %s, want declining / stop (margin %v)", big.Class, big.Recommendation.Action, *big.Metrics.ProfitMargin.Value)
	}
	if rising.Class != ClassHot && rising.Class != ClassGrowing || rising.Recommendation.Action != ActBuyMore {
		t.Errorf("rising: %s / %s (%s), want growing and buy more", rising.Class, rising.Recommendation.Action, rising.Recommendation.Reason)
	}
	if rising.Forecast.Units30 <= float64(rising.Units)/30*30*0.9 || rising.Forecast.RecommendStock <= 0 {
		t.Errorf("rising forecast %+v for %d units this month and %d in stock", rising.Forecast, rising.Units, rising.Stock)
	}
	if dead.Class != ClassDead || dead.Recommendation.Action != ActStop || dead.Score > 20 || dead.Forecast.DeadStockUnits != 40 {
		t.Errorf("dead: %s / %s score %d dead stock %d", dead.Class, dead.Recommendation.Action, dead.Score, dead.Forecast.DeadStockUnits)
	}
	for _, p := range out.Products {
		if p.Confidence <= 0 || p.Confidence > 100 || p.Recommendation.Reason == "" || p.Recommendation.Risk == "" || len(p.Recommendation.Indicators) < 3 {
			t.Errorf("%s: incomplete recommendation %+v (confidence %d)", p.ProductID, p.Recommendation, p.Confidence)
		}
	}
	if out.Overview.Analyzed != 3 || out.Overview.DeadRisk < 1 {
		t.Errorf("overview %+v", out.Overview)
	}
}
