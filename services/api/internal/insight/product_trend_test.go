package insight

import (
	"strings"
	"testing"
	"time"
)

// fixture builds a product with n days of history ending at to: units(i) sold on day i
// (0 = oldest) and free stock free(i) at the end of each day from the ledger.
func fixture(id string, n int, units func(i int) float64, free func(i int) float64, price, cost, adsPerDay float64, to time.Time) *trendRaw {
	r := &trendRaw{id: id, name: id, stores: map[string]bool{"Toko": true}, channels: map[string]bool{"SHOPEE": true}, days: map[string]*trendDay{},
		free: map[string]float64{}, unitCost: cost, status: "ACTIVE", listings: 1, hasBalance: true, stockFrom: to.AddDate(0, 0, 1-n)}
	for i := 0; i < n; i++ {
		k := to.AddDate(0, 0, i-n+1).Format("2006-01-02")
		r.free[k] = free(i)
		if u := units(i); u > 0 {
			if r.first.IsZero() {
				r.first = to.AddDate(0, 0, i-n+1)
			}
			d := r.day(k)
			d.units, d.orders, d.revenue, d.cost, d.costedUnits = u, u, u*price, u*cost, u
			d.fees = u * price * 0.15
		}
		if adsPerDay > 0 {
			d := r.day(k)
			d.spend, d.clicks, d.impressions, d.adOrd = adsPerDay, adsPerDay/500, adsPerDay/50, adsPerDay/500*0.05
		}
	}
	r.stock = int(free(n - 1))
	return r
}

func report(to time.Time, period, history int) ProductTrendReport {
	return ProductTrendReport{Period: period, From: to.AddDate(0, 0, 1-period).Format("2006-01-02"), To: to.Format("2006-01-02"),
		PrevFrom: to.AddDate(0, 0, 1-2*period).Format("2006-01-02"), PrevTo: to.AddDate(0, 0, -period).Format("2006-01-02"),
		HistoryStart: to.AddDate(0, 0, 1-history).Format("2006-01-02"), HistoryDays: history, Comparable: history >= 2*period, Products: []TrendProduct{}}
}

func analyse(rep ProductTrendReport, raws map[string]*trendRaw) map[string]TrendProduct {
	out := map[string]TrendProduct{}
	for _, p := range finishTrendReport(rep, raws).Products {
		out[p.ProductID] = p
	}
	return out
}

func always(v float64) func(int) float64 { return func(int) float64 { return v } }

func TestProductTrendJudgesDemandAndProfitNotRevenue(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	got := analyse(report(to, 30, 60), map[string]*trendRaw{
		"big":    fixture("big", 60, func(i int) float64 { return 60 - 0.6*float64(i) }, always(900), 100000, 80000, 400000, to),
		"rising": fixture("rising", 60, func(i int) float64 { return 1 + 0.15*float64(i) }, always(80), 50000, 20000, 0, to),
	})
	big, rising := got["big"], got["rising"]
	if big.Revenue <= rising.Revenue*5 {
		t.Fatalf("fixture: big revenue %v, rising %v", big.Revenue, rising.Revenue)
	}
	if big.Score >= rising.Score {
		t.Errorf("a large losing, shrinking product scores %d, above a small growing profitable one (%d)", big.Score, rising.Score)
	}
	if big.Class != ClassDeclining || big.Recommendation.Action != ActStop {
		t.Errorf("big: %s / %s, want declining / stop (%s)", big.Class, big.Recommendation.Action, big.ClassReason)
	}
	if (rising.Class != ClassLowStock && rising.Class != ClassGrowing && rising.Class != ClassHot) || rising.Recommendation.Action != ActBuyMore || rising.Recovery == nil || rising.Recovery.Action != RecRestock {
		t.Errorf("rising: %s / %s %+v (%s)", rising.Class, rising.Recommendation.Action, rising.Recovery, rising.Recommendation.Reason)
	}
}

// A product that sold well and ran out is out of stock, not declining or dead, and the
// days without stock do not count as lost demand.
func TestOutOfStockIsNotDeclining(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	units := func(i int) float64 {
		if i >= 50 {
			return 0
		}
		return 4
	}
	free := func(i int) float64 {
		if i >= 50 {
			return 0
		}
		return float64(200 - 4*i)
	}
	p := analyse(report(to, 30, 60), map[string]*trendRaw{"oos": fixture("oos", 60, units, free, 50000, 20000, 0, to)})["oos"]
	if p.Class != ClassOutOfStock || p.DemandStatus == ClassDeclining || p.DemandStatus == ClassDead {
		t.Fatalf("class %s, demand %s (%s)", p.Class, p.DemandStatus, p.ClassReason)
	}
	av := p.Availability
	if av.OutOfStockDays != 10 || av.InStockDays != 20 || av.DemandInStock == nil || *av.DemandInStock < 3.5 || av.LostUnits < 35 || av.LostRevenue <= 0 {
		t.Errorf("availability %+v", av)
	}
	if p.Recommendation.Action != ActBuyMore || p.Recovery == nil || p.Recovery.Action != RecRestock || av.Replenish <= 0 {
		t.Errorf("%s %+v replenish %d", p.Recommendation.Action, p.Recovery, av.Replenish)
	}
}

func TestNoSalesIsNotDeadWithoutEvidence(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	none := always(0)
	// Stock known for 8 days only, never sold: too little to judge.
	short := fixture("short", 8, none, always(30), 30000, 10000, 0, to)
	// Stock known for 60 days, never sold: dormant, worth a look.
	quiet := fixture("quiet", 60, none, always(30), 30000, 10000, 0, to)
	got := analyse(report(to, 30, 60), map[string]*trendRaw{"short": short, "quiet": quiet})
	if got["short"].Class != ClassInsufficient || got["short"].Recommendation.Action == ActStop {
		t.Errorf("short: %s / %s (%s)", got["short"].Class, got["short"].Recommendation.Action, got["short"].ClassReason)
	}
	if got["quiet"].Class != ClassDormant || got["quiet"].Recommendation.Action != ActOptimize || got["quiet"].Recovery == nil {
		t.Errorf("quiet: %s / %s %+v", got["quiet"].Class, got["quiet"].Recommendation.Action, got["quiet"].Recovery)
	}

	// 200 days of history, available all along, one unit in the last 90 days: dead.
	dead := fixture("dead", 200, func(i int) float64 {
		if i == 150 || i < 20 {
			return 1
		}
		return 0
	}, always(40), 30000, 10000, 0, to)
	p := analyse(report(to, 90, 200), map[string]*trendRaw{"dead": dead})["dead"]
	if p.Class != ClassDead || p.Recommendation.Action != ActStop || p.Recovery == nil || p.Recovery.Action != RecClearance || p.Score > 20 {
		t.Errorf("dead: %s / %s %+v score %d (%s)", p.Class, p.Recommendation.Action, p.Recovery, p.Score, p.ClassReason)
	}
	for _, x := range []TrendProduct{got["short"], got["quiet"], p} {
		if x.ClassReason == "" || len(x.Evidence) == 0 || x.Confidence < 0 || x.Confidence > 100 || x.Recommendation.Reason == "" {
			t.Errorf("%s: missing reason, evidence or confidence: %+v", x.ProductID, x)
		}
	}

	// A product withdrawn from the catalog is discontinued, whatever its sales.
	gone := fixture("gone", 60, always(2), always(5), 30000, 10000, 0, to)
	gone.status = "ARCHIVED"
	if p := analyse(report(to, 30, 60), map[string]*trendRaw{"gone": gone})["gone"]; p.Class != ClassDiscontinued {
		t.Errorf("archived product: %s", p.Class)
	}
}

// A product still in stock loses sales when its best-selling variant runs out: the days
// count only for the share of demand they could serve, and the lost sales are that variant's.
func TestVariantOutOfStockIsPartial(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	const n = 60
	best := &trendVariant{id: "A", name: "Hitam", active: true, units: map[string]float64{}, free: map[string]float64{}}
	other := &trendVariant{id: "B", name: "Putih", active: true, units: map[string]float64{}, free: map[string]float64{}, stock: 300}
	r := fixture("tas", n, func(i int) float64 {
		if i >= 50 {
			return 1 // only white sells while black is out
		}
		return 5
	}, always(300), 50000, 20000, 0, to)
	for i := 0; i < n; i++ {
		k := to.AddDate(0, 0, i-n+1).Format("2006-01-02")
		other.free[k] = 300
		if i < 50 {
			best.units[k], other.units[k], best.free[k] = 4, 1, float64(200-4*i)
		} else {
			other.units[k], best.free[k] = 1, 0
		}
	}
	r.variants = map[string]*trendVariant{"A": best, "B": other}
	total := 0.0
	for _, v := range r.variants {
		for _, u := range v.units {
			v.share += u
			total += u
		}
	}
	for _, v := range r.variants {
		v.share /= total
	}
	p := analyse(report(to, 30, n), map[string]*trendRaw{"tas": r})["tas"]
	av := p.Availability
	if av.Status != AvailPartial || p.Class != ClassLowStock || av.VariantsOut != 1 {
		t.Fatalf("status %s class %s variants out %d (%s)", av.Status, p.Class, av.VariantsOut, p.ClassReason)
	}
	if av.DemandInStock == nil || *av.DemandInStock < 4 {
		t.Errorf("demand on served days %v, want about 5 a day: the black days without stock are not low demand", av.DemandInStock)
	}
	if av.LostUnits < 30 || p.DemandStatus == ClassDeclining {
		t.Errorf("lost %v units, demand %s", av.LostUnits, p.DemandStatus)
	}
	var black TrendVariant
	for _, v := range av.Variants {
		if v.VariantID == "A" {
			black = v
		}
	}
	if black.Status != AvailOut || black.OutOfStockDays != 10 || black.Replenish <= 0 || av.Replenish < black.Replenish {
		t.Errorf("black variant %+v, product replenish %d", black, av.Replenish)
	}
	if p.Recommendation.Action != ActBuyMore || p.Recovery == nil || p.Recovery.Action != RecRestock {
		t.Errorf("%s %+v", p.Recommendation.Action, p.Recovery)
	}
}

// Sales that fall because the shelf ran low (one unit left each day) are a stock
// problem, not falling demand: the product is low on stock, not declining.
func TestLowStockDropIsNotDeclining(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	units := func(i int) float64 {
		if i < 30 {
			return 5
		}
		return 1
	}
	free := func(i int) float64 {
		if i < 30 {
			return 100
		}
		return 1 // restocked with a single unit that sells the next day
	}
	p := analyse(report(to, 30, 60), map[string]*trendRaw{"thin": fixture("thin", 60, units, free, 50000, 20000, 0, to)})["thin"]
	if p.Class == ClassDeclining || p.DemandStatus == ClassDeclining {
		t.Fatalf("a drop while only one unit was on the shelf is %s / %s (%s)", p.Class, p.DemandStatus, p.ClassReason)
	}
	if p.Class != ClassLowStock {
		t.Errorf("class %s, want low stock (%s)", p.Class, p.ClassReason)
	}
}

// Before the stock ledger starts, an item that is out on the first ledger day and has
// not sold since is known to be out: its missing sales are not falling demand.
func TestStockOutBeforeLedgerIsNotDeclining(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	n := 60
	units := func(i int) float64 {
		switch {
		case i <= 35:
			return 6
		case i >= 56:
			return 6
		}
		return 0 // sold out on day 35, restocked on day 56
	}
	free := func(i int) float64 {
		if i >= 56 {
			return 200
		}
		return 0
	}
	r := fixture("gap", n, units, free, 50000, 20000, 0, to)
	// The ledger only starts on day 45: earlier balances are unknown.
	r.stockFrom = to.AddDate(0, 0, 45-n+1)
	for i := 0; i < 45; i++ {
		delete(r.free, to.AddDate(0, 0, i-n+1).Format("2006-01-02"))
	}
	p := analyse(report(to, 30, 60), map[string]*trendRaw{"gap": r})["gap"]
	day40 := to.AddDate(0, 0, 40-n+1)
	if got := r.state(day40, day40.Format("2006-01-02"), 0); got != AvailOut {
		t.Errorf("day 40 (after the last sale, before the ledger) is %s, want out of stock", got)
	}
	if p.Class == ClassDeclining || p.DemandStatus == ClassDeclining {
		t.Fatalf("a stock-out before the ledger reads as %s / %s (%s)", p.Class, p.DemandStatus, p.ClassReason)
	}
}

// Four units last month and two this month is not a trend: too few units to tell a
// drop from chance, so the product is not declining.
func TestSmallDropIsNotDeclining(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	units := func(i int) float64 {
		if i < 30 {
			if i%7 == 0 && i < 28 {
				return 1
			}
			return 0
		}
		if i == 40 || i == 50 {
			return 1
		}
		return 0
	}
	p := analyse(report(to, 30, 60), map[string]*trendRaw{"few": fixture("few", 60, units, always(50), 50000, 20000, 0, to)})["few"]
	if p.Class == ClassDeclining || p.DemandStatus == ClassDeclining {
		t.Fatalf("4 → 2 units reads as %s / %s (%s)", p.Class, p.DemandStatus, p.ClassReason)
	}
	if p.Class != ClassInsufficient || !strings.Contains(p.ClassReason, "volumenya terlalu kecil") {
		t.Errorf("class %s, want insufficient data for too few units (%s)", p.Class, p.ClassReason)
	}
}

// A large drop with real volume is still declining when stock was ample throughout.
func TestLargeDropWithStockIsDeclining(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	units := func(i int) float64 {
		if i < 30 {
			return 10
		}
		return 3
	}
	p := analyse(report(to, 30, 60), map[string]*trendRaw{"drop": fixture("drop", 60, units, always(500), 50000, 20000, 0, to)})["drop"]
	if p.Class != ClassDeclining {
		t.Fatalf("10 → 3 units a day with 500 in stock is %s (%s)", p.Class, p.ClassReason)
	}
}

// With the best-selling variant out and only a variant nobody buys in stock, no sales
// is a stock problem: the product is not dormant.
func TestOnlySlowVariantInStockIsNotDormant(t *testing.T) {
	to := time.Date(2026, 12, 12, 0, 0, 0, 0, wib)
	const n = 90
	best := &trendVariant{id: "A", name: "Hitam", active: true, units: map[string]float64{}, free: map[string]float64{}, share: 0.97}
	slow := &trendVariant{id: "B", name: "Pink", active: true, units: map[string]float64{}, free: map[string]float64{}, stock: 40, share: 0.03}
	r := fixture("topi", n, func(i int) float64 {
		if i < 40 {
			return 3
		}
		return 0
	}, always(40), 50000, 20000, 0, to)
	for i := 0; i < n; i++ {
		k := to.AddDate(0, 0, i-n+1).Format("2006-01-02")
		slow.free[k] = 40
		if i < 40 {
			best.units[k], best.free[k] = 3, float64(120-3*i)
		}
	}
	r.variants = map[string]*trendVariant{"A": best, "B": slow}
	p := analyse(report(to, 30, n), map[string]*trendRaw{"topi": r})["topi"]
	if p.Class == ClassDormant || p.Class == ClassDead || p.DemandStatus == ClassDormant {
		t.Fatalf("only the slow variant in stock reads as %s / %s (%s)", p.Class, p.DemandStatus, p.ClassReason)
	}
	if p.Class != ClassLowStock {
		t.Errorf("class %s, want low stock (%s)", p.Class, p.ClassReason)
	}
}
