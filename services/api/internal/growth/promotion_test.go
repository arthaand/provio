package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

var promoEcon = PromoEconomics{PayoutRate: 0.66, FixedFee: 1000, OrderCost: 1600, CostShare: 0.4}

func promoItem(id string, price, cost float64, stock, units, orders, singles int) PromoProduct {
	p := PromoProduct{ID: id, ItemID: int64(id[0]), Name: "Produk " + id, Units: units, Orders: orders, Singles: singles, Variants: []PromoVariant{{ModelID: 1, Price: price, Stock: stock, Units: units}}}
	if cost > 0 {
		p.Variants[0].Cost = &cost
	}
	p.summarise()
	return p
}

func TestFitPayout(t *testing.T) {
	var sales, payout []float64
	for i := range 60 {
		x := 10_000 + float64(i)*1_500
		sales, payout = append(sales, x), append(payout, 0.66*x-1_065)
	}
	rate, fixed, ok := fitPayout(sales, payout)
	if !ok || math.Abs(rate-0.66) > 1e-6 || math.Abs(fixed-1_065) > 1e-3 {
		t.Errorf("fit = %v %v %v", rate, fixed, ok)
	}
	if _, _, ok := fitPayout(sales[:10], payout[:10]); ok {
		t.Error("fitted on ten orders")
	}
	for i := range payout {
		payout[i] = 0.5 * sales[i] * (1 + 1e-9)
	}
	if rate, fixed, ok := fitPayout(sales, payout); !ok || fixed < 0 || math.Abs(rate-0.5) > 1e-3 {
		t.Errorf("plain share = %v %v %v", rate, fixed, ok)
	}
}

func promoDraft(kind channelintegration.ShopeePromoKind, ids ...string) PromoDraft {
	return PromoDraft{Kind: kind, Name: "Promo", StartsAt: boostNow.Add(2 * time.Hour), EndsAt: boostNow.Add(72 * time.Hour), ProductIDs: ids, Percent: 10, MinItems: 2, Code: "hemat", Quantity: 10}
}

func TestPlanPromo(t *testing.T) {
	products := map[string]PromoProduct{"a": promoItem("a", 50_000, 15_000, 20, 60, 60, 50), "b": promoItem("b", 20_000, 10_000, 20, 60, 60, 50), "c": promoItem("c", 30_000, 0, 20, 5, 5, 5), "d": promoItem("d", 10_000, 4_000, 0, 5, 5, 5)}
	send, f, err := promoDraft(channelintegration.ShopeePromoDiscount, "a", "b", "c").plan(products, promoEcon, boostNow)
	if err != nil || len(send.Items) != 3 || send.Items[0].Price != 45_000 || f.Unknown != 1 || f.Losing != 1 {
		t.Fatalf("discount = %+v, %+v, %v", send.Items, f, err)
	}
	// 50.000: 33.000 − 2.600 − 15.000 = 15.400; at 45.000: 12.100, so 27% more.
	if a := f.Lines[0]; math.Abs(*a.Before-15_400) > 1 || math.Abs(*a.After-12_100) > 1 || math.Abs(*a.BreakEvenPct-27.27) > 0.1 || a.Loss {
		t.Errorf("line a = %v %v %v", *a.Before, *a.After, *a.BreakEvenPct)
	}
	if b := f.Lines[1]; !b.Loss || *b.After >= 0 || f.Lines[2].After != nil {
		t.Errorf("line b = %+v", b)
	}

	// Two units in one order pay the fixed costs once.
	_, f, err = promoDraft(channelintegration.ShopeePromoBundle, "a").plan(products, promoEcon, boostNow)
	if want := 2*(45_000*0.66-15_000) - 2_600; err != nil || math.Abs(*f.Lines[0].After-want) > 1 || f.Losing != 0 {
		t.Errorf("bundle = %+v, %v, want %v", f, err, want)
	}

	d := promoDraft(channelintegration.ShopeePromoAddOn, "a")
	d.AddOnIDs = []string{"b"}
	send, f, err = d.plan(products, promoEcon, boostNow)
	if err != nil || len(send.Items) != 1 || len(send.ItemIDs) != 1 || math.Abs(*f.Lines[0].After-(18_000*0.66-10_000)) > 1 || f.Losing != 0 {
		t.Errorf("add-on = %+v, %+v, %v", send, f, err)
	}

	d = promoDraft(channelintegration.ShopeePromoVoucher)
	d.Percent, d.Amount, d.MinSpend, d.Quantity = 0, 3_000, 50_000, 100
	send, f, err = d.plan(products, promoEcon, boostNow)
	if err != nil || send.Code != "HEMAT" || f.MaxCost != 300_000 || math.Abs(*f.OrderProfit-(50_000*0.26-2_600-3_000)) > 1 {
		t.Errorf("voucher = %+v, %+v, %v", send, f, err)
	}
	d.Amount = 12_000
	if _, f, _ = d.plan(products, promoEcon, boostNow); f.Losing != 1 {
		t.Error("a losing voucher is not marked")
	}

	for name, change := range map[string]func(*PromoDraft){
		"name": func(d *PromoDraft) { d.Name = " " }, "too soon": func(d *PromoDraft) { d.StartsAt = boostNow.Add(time.Minute) }, "too long": func(d *PromoDraft) { d.EndsAt = d.StartsAt.AddDate(0, 7, 0) },
		"no product": func(d *PromoDraft) { d.ProductIDs = nil }, "foreign": func(d *PromoDraft) { d.ProductIDs = []string{"z"} }, "percent": func(d *PromoDraft) { d.Percent = 95 },
		"kind": func(d *PromoDraft) { d.Kind = "X" }, "slot": func(d *PromoDraft) { d.Kind = channelintegration.ShopeePromoFlashSale }, "code": func(d *PromoDraft) {
			d.Kind, d.Code, d.Percent, d.Amount, d.MinSpend = channelintegration.ShopeePromoVoucher, "TOOLONG", 0, 1, 2
		},
		"min spend": func(d *PromoDraft) {
			d.Kind, d.Percent, d.Amount, d.MinSpend = channelintegration.ShopeePromoVoucher, 0, 5_000, 4_000
		}, "no cap": func(d *PromoDraft) { d.Kind, d.MinSpend = channelintegration.ShopeePromoVoucher, 9_000 },
		"follow name": func(d *PromoDraft) {
			d.Kind, d.Name = channelintegration.ShopeePromoFollowPrize, strings.Repeat("n", 21)
		}, "itself": func(d *PromoDraft) { d.Kind, d.AddOnIDs = channelintegration.ShopeePromoAddOn, []string{"a"} },
		"one item bundle": func(d *PromoDraft) { d.Kind, d.MinItems = channelintegration.ShopeePromoBundle, 1 },
	} {
		d := promoDraft(channelintegration.ShopeePromoDiscount, "a")
		change(&d)
		if _, _, err := d.plan(products, promoEcon, boostNow); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
	d = promoDraft(channelintegration.ShopeePromoFlashSale, "a", "d")
	d.TimeslotID = 5
	if send, _, err := d.plan(products, promoEcon, boostNow); err != nil || len(send.Items) != 1 || send.Items[0].Stock != 10 {
		t.Errorf("flash sale without stock = %+v, %v", send.Items, err)
	}
}

func TestRecommendPromos(t *testing.T) {
	f := PromoFacts{Economics: promoEcon, Buyers: 500, Returning: 8, OneItem: 290,
		Products: []PromoProduct{
			promoItem("a", 50_000, 15_000, 500, 130, 100, 75), promoItem("b", 30_000, 8_000, 90, 40, 40, 38), promoItem("c", 40_000, 10_000, 900, 2, 2, 2),
			promoItem("d", 60_000, 20_000, 300, 80, 80, 78), promoItem("e", 45_000, 12_000, 300, 70, 70, 69), promoItem("f", 20_000, 14_000, 300, 30, 30, 30), promoItem("g", 25_000, 0, 300, 90, 60, 30),
		},
		Pairs: []PromoPair{{"a", "b", 9}, {"a", "f", 20}, {"b", "c", 3}}}
	for i := range 300 {
		f.Orders = append(f.Orders, 20_000+float64(i%50)*1_000)
	}
	recs, warnings := recommendPromos(f, boostNow)
	byKind := map[channelintegration.ShopeePromoKind]PromoRecommendation{}
	products := f.byID()
	for _, r := range recs {
		byKind[r.Draft.Kind] = r
		d := r.Draft
		if d.Kind == channelintegration.ShopeePromoFlashSale {
			d.TimeslotID = 1
		}
		_, forecast, err := d.plan(products, promoEcon, boostNow)
		if err != nil || forecast.Losing > 0 || forecast.Unknown > 0 {
			t.Errorf("%s: losing %d, unknown %d, %v", r.Title, forecast.Losing, forecast.Unknown, err)
		}
		if r.Monthly != nil && (*r.Monthly <= 0 || *r.BreakEven >= r.Uptake) {
			t.Errorf("%s does not pay: %v, %v of %v", r.Title, *r.Monthly, *r.BreakEven, r.Uptake)
		}
	}
	for _, k := range promoKinds {
		if _, ok := byKind[k]; !ok {
			t.Errorf("no %s", k)
		}
	}
	if ids := byKind[channelintegration.ShopeePromoBundle].Draft.ProductIDs; len(ids) != 1 || ids[0] != "a" { // g has no HPP, the others sell one by one
		t.Errorf("bundle of %v", ids)
	}
	if d := byKind[channelintegration.ShopeePromoAddOn].Draft; d.ProductIDs[0] != "a" || len(d.AddOnIDs) != 1 || d.AddOnIDs[0] != "b" { // f would lose money
		t.Errorf("add-on = %+v", d)
	}
	if ids := byKind[channelintegration.ShopeePromoDiscount].Draft.ProductIDs; len(ids) != 1 || ids[0] != "c" {
		t.Errorf("discount of %v", ids)
	}
	if v := byKind[channelintegration.ShopeePromoVoucher].Draft; v.MinSpend <= median(f.Orders) || v.Amount >= v.MinSpend/4 {
		t.Errorf("voucher = %+v", v)
	}
	if len(warnings) != 1 || warnings[0].ProductID != "f" || warnings[0].BreakEven <= 20_000 || promoEcon.unitProfit(warnings[0].BreakEven, 14_000, 1) < 0 {
		t.Errorf("warnings = %+v", warnings)
	}
	if recs, warnings := recommendPromos(PromoFacts{Economics: defaultPromoEconomics()}, boostNow); len(recs) != 0 || len(warnings) != 0 {
		t.Errorf("without data = %+v", recs)
	}
}

func TestDeadStockPriorities(t *testing.T) {
	days45 := 45
	lowDead := promoItem("l", 35_000, 12_000, 10, 0, 0, 0)  // stock value = 120.000
	highDead := promoItem("h", 80_000, 30_000, 50, 0, 0, 0) // stock value = 1.500.000
	highDead.DaysUnsold = &days45
	overstock := promoItem("o", 60_000, 20_000, 40, 2, 2, 2) // stock value = 800.000, demand90 = 6, deadUnits = 34
	fastMover := promoItem("f", 50_000, 18_000, 30, 25, 22, 20)

	f := PromoFacts{
		Economics: promoEcon,
		Products:  []PromoProduct{lowDead, fastMover, overstock, highDead},
	}
	list := buildDeadStockPriorities(f)
	if len(list) != 3 {
		t.Fatalf("expected 3 dead/overstock items, got %d: %+v", len(list), list)
	}
	if list[0].ProductID != "h" || list[1].ProductID != "o" || list[2].ProductID != "l" {
		t.Fatalf("wrong stock-value priority order: %s (%.0f), %s (%.0f), %s (%.0f)",
			list[0].ProductID, list[0].StockValue,
			list[1].ProductID, list[1].StockValue,
			list[2].ProductID, list[2].StockValue)
	}
	if list[0].Tier != "DEAD" || list[0].StockValue != 1_500_000 {
		t.Errorf("top item = %+v", list[0])
	}
	if list[1].Tier != "OVERSTOCK" || list[1].DeadUnits != 34 {
		t.Errorf("second item = %+v", list[1])
	}
	for _, it := range list {
		if it.EstUnitProfit == nil || *it.EstUnitProfit < 0 {
			t.Errorf("item %s suggested losing promo: %+v", it.ProductID, it)
		}
	}
}

func TestFindPromoConflicts(t *testing.T) {
	products := map[string]PromoProduct{
		"a": promoItem("a", 50_000, 15_000, 20, 10, 10, 8),
		"b": promoItem("b", 30_000, 10_000, 20, 10, 10, 8),
	}
	s1 := boostNow
	e1 := boostNow.Add(10 * 24 * time.Hour)
	existing := []Promotion{
		{
			ID:       "p1",
			Kind:     channelintegration.ShopeePromoAddOn,
			Name:     "Tebus Hemat 25%",
			Status:   "RUNNING",
			StartsAt: &s1,
			EndsAt:   &e1,
			Plan:     PromoDraft{Kind: channelintegration.ShopeePromoAddOn, ProductIDs: []string{"b"}, AddOnIDs: []string{"a"}},
		},
	}

	// Overlapping BUNDLE on product "a" must conflict with RUNNING ADD_ON
	draftOverlap := PromoDraft{
		Kind:       channelintegration.ShopeePromoBundle,
		Name:       "Bundle Test",
		StartsAt:   boostNow.Add(2 * time.Hour),
		EndsAt:     boostNow.Add(5 * 24 * time.Hour),
		ProductIDs: []string{"a"},
	}
	conflicts := findPromoConflicts(existing, draftOverlap, products)
	if len(conflicts) != 1 || !strings.Contains(conflicts[0], "Tebus Hemat 25%") {
		t.Fatalf("expected overlap conflict with Tebus Hemat 25%%, got %+v", conflicts)
	}

	// Scheduled strictly after existingEndsAt must NOT conflict
	draftAfter := draftOverlap
	draftAfter.StartsAt = e1.Add(time.Hour)
	draftAfter.EndsAt = e1.Add(10 * 24 * time.Hour)
	if afterConflicts := findPromoConflicts(existing, draftAfter, products); len(afterConflicts) != 0 {
		t.Fatalf("expected zero conflicts after promo ends, got %+v", afterConflicts)
	}
}
