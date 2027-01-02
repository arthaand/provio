package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Recommendations
// ---------------------------------------------------------------------------

// PromoPair are two products bought in one order.
type PromoPair struct {
	A, B   string // channel products
	Orders int
}

// PromoFacts is what the recommendations of a shop are based on (30 days).
type PromoFacts struct {
	Economics PromoEconomics
	Products  []PromoProduct
	Orders    []float64 // sales of every order
	OneItem   int       // orders with a single product
	Pairs     []PromoPair
	Buyers    int // 90 days
	Returning int
}

// PromoRecommendation is a promotion worth making.
type PromoRecommendation struct {
	Title    string        `json:"title"`
	Goal     string        `json:"goal"`
	Reasons  []string      `json:"reasons"`
	Draft    PromoDraft    `json:"draft"`
	Forecast PromoForecast `json:"forecast"`
	// Monthly is the extra profit of a month when Uptake of the buyers respond,
	// after what the promotion gives away; an example, not a prediction. Nil when
	// the data gives no base for one.
	Monthly   *float64 `json:"monthly"`
	Uptake    float64  `json:"uptake"`
	BreakEven *float64 `json:"break_even"` // share of the buyers that must respond to pay for it
}

// PromoWarning is a product that loses money at its price of today.
type PromoWarning struct {
	ProductID  string  `json:"product_id"`
	Name       string  `json:"name"`
	ImageURL   string  `json:"image_url"`
	Units      int     `json:"units_30d"`
	Price      float64 `json:"price"`
	Profit     float64 `json:"profit"`      // per unit
	Lost30d    float64 `json:"lost_30d"`    // what it cost in 30 days
	BreakEven  float64 `json:"break_even"`  // lowest price without a loss
	SaferPrice float64 `json:"safer_price"` // price with a 10% margin
}

// DeadStockItem is a stocked product that has zero sales or >90 days of excess
// inventory, prioritized by highest tied-up stock value.
type DeadStockItem struct {
	ProductID              string                             `json:"product_id"`
	Name                   string                             `json:"name"`
	SKU                    string                             `json:"sku"`
	ImageURL               string                             `json:"image_url"`
	Tier                   string                             `json:"tier"` // DEAD | OVERSTOCK
	Stock                  int                                `json:"stock"`
	DeadUnits              int                                `json:"dead_units"`
	Price                  float64                            `json:"price"`
	Cost                   *float64                           `json:"cost"`
	StockCostValue         *float64                           `json:"stock_cost_value"`   // Stock × HPP
	StockRetailValue       float64                            `json:"stock_retail_value"` // Stock × Price
	StockValue             float64                            `json:"stock_value"`        // Priority metric: StockCostValue if HPP known, else StockRetailValue
	DeadValue              float64                            `json:"dead_value"`         // DeadUnits × COALESCE(HPP, Price)
	Units30d               int                                `json:"units_30d"`
	Units90d               int                                `json:"units_90d"`
	DaysUnsold             *int                               `json:"days_unsold"`
	OnSale                 bool                               `json:"on_sale"`
	SuggestedKind          channelintegration.ShopeePromoKind `json:"suggested_kind"`
	AnchorProductID        string                             `json:"anchor_product_id,omitempty"`
	AnchorProductName      string                             `json:"anchor_product_name,omitempty"`
	RecommendedDiscountPct int                                `json:"recommended_discount_pct"`
	MaxSafeDiscountPct     int                                `json:"max_safe_discount_pct"`
	EstPromoPrice          float64                            `json:"est_promo_price"`
	EstUnitProfit          *float64                           `json:"est_unit_profit"`
	EstCashRecovery        float64                            `json:"est_cash_recovery"` // Net payout cash recovered if Stock clears at EstPromoPrice
	Reason                 string                             `json:"reason"`
}

// The examples assume this share of the buyers responds. An add-on is another
// product, which far fewer buyers take than one more of the same.
const (
	promoUptake      = 0.10
	promoAddOnUptake = 0.03
)

// count formats a whole number for a sentence.
func count(n int) string { return strings.TrimPrefix(rp(float64(n)), "Rp") }

// rp formats rupiah for a sentence.
func rp(v float64) string {
	s := fmt.Sprintf("%.0f", math.Abs(v))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	if v < 0 {
		return "-Rp" + s
	}
	return "Rp" + s
}

func median(sorted []float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if n := len(sorted); n%2 == 0 {
		return (sorted[n/2-1] + sorted[n/2]) / 2
	}
	return sorted[len(sorted)/2]
}

// recommendPromos plans the promotions that fit the sales of a shop. Every plan
// keeps a profit on each product, and the plans that enlarge an order come with
// the share of buyers that must respond for it to pay off.
func recommendPromos(f PromoFacts, now time.Time) ([]PromoRecommendation, []PromoWarning) {
	e := f.Economics
	byID := map[string]PromoProduct{}
	for _, p := range f.Products {
		byID[p.ID] = p
	}
	start := now.Add(2 * time.Hour).Truncate(time.Hour)
	for h := start.In(boostWIB).Hour(); h < 7 || h > 21; h = start.In(boostWIB).Hour() { // not in the night
		start = start.Add(time.Hour)
	}
	recs := []PromoRecommendation{}
	add := func(r PromoRecommendation, days int) {
		r.Draft.StartsAt, r.Draft.EndsAt = start, start.AddDate(0, 0, days)
		if r.Uptake == 0 {
			r.Uptake = promoUptake
		}
		if r.Monthly != nil && *r.Monthly < 10_000 {
			return // not worth the work
		}
		check := r.Draft
		if check.Kind == channelintegration.ShopeePromoFlashSale {
			check.TimeslotID = 1 // chosen by the seller
		}
		_, forecast, err := check.plan(byID, e, now)
		if err != nil || forecast.Losing > 0 {
			return // never recommend what cannot be made or loses money
		}
		if r.Draft.ProductIDs == nil {
			r.Draft.ProductIDs = []string{}
		}
		if r.Draft.AddOnIDs == nil {
			r.Draft.AddOnIDs = []string{}
		}
		r.Forecast = forecast
		recs = append(recs, r)
	}
	ptr := func(v float64) *float64 { return &v }

	orders := append([]float64(nil), f.Orders...)
	sort.Float64s(orders)
	basket := median(orders)
	fixed := fmt.Sprintf("Setiap pesanan menanggung biaya tetap %s, jadi barang kedua dalam pesanan yang sama lebih untung.", rp(e.perOrder()))

	// 1. Bundle: products people already buy in pairs. The discount goes to the
	// orders that would have had two units anyway as well.
	type bundle struct {
		p            PromoProduct
		gain, giving float64
	}
	for _, percent := range []int{5} {
		var fit []bundle
		for _, p := range f.Products {
			multi := p.Orders - p.Singles
			if p.Cost == nil || p.Orders < 15 || p.Singles < 5 || float64(multi) < 0.1*float64(p.Orders) || p.Stock < 2*p.Units/3 || p.Stock < 10 || p.unitsPerOrder() > 4 {
				continue
			}
			price := promoPrice(p.Price, percent)
			gain := 2*e.unitProfit(price, *p.Cost, 2) - e.unitProfit(p.Price, *p.Cost, 1)
			giving := float64(p.Units-p.Singles) * (p.Price - price) * e.PayoutRate
			if gain > 0 && promoUptake*float64(p.Singles)*gain > giving {
				fit = append(fit, bundle{p, gain, giving})
			}
		}
		sort.SliceStable(fit, func(i, j int) bool {
			return promoUptake*float64(fit[i].p.Singles)*fit[i].gain-fit[i].giving > promoUptake*float64(fit[j].p.Singles)*fit[j].gain-fit[j].giving
		})
		if len(fit) > 10 {
			fit = fit[:10]
		}
		if len(fit) == 0 {
			continue
		}
		var ids []string
		var monthly, base, giving float64
		multi, all := 0, 0
		for _, b := range fit {
			ids = append(ids, b.p.ID)
			base += float64(b.p.Singles) * b.gain
			giving += b.giving
			multi, all = multi+b.p.Orders-b.p.Singles, all+b.p.Orders
		}
		monthly = promoUptake*base - giving
		add(PromoRecommendation{
			Title: fmt.Sprintf("Paket: beli 2 hemat %d%%", percent), Goal: "Lebih banyak barang per pesanan",
			Reasons: []string{
				fmt.Sprintf("%.0f%% pesanan produk ini sudah berisi 2 barang atau lebih tanpa promo, jadi pembelinya memang butuh lebih dari satu.", float64(multi)/float64(all)*100),
				fixed,
			},
			Draft:   PromoDraft{Kind: channelintegration.ShopeePromoBundle, Name: fmt.Sprintf("Beli 2 Hemat %d%%", percent), ProductIDs: ids, Percent: percent, MinItems: 2, BuyerLimit: 10},
			Monthly: &monthly, BreakEven: ptr(giving / base),
		}, 30)
	}

	// 2. Voucher that starts above the usual basket. The further above, the more
	// an order earns but the fewer buyers get there: promoUptake of them add one
	// more usual basket, half as many add two.
	if margin := e.PayoutRate - e.CostShare; len(orders) >= 50 && e.CostShare > 0 && margin > 0.05 {
		best := PromoRecommendation{}
		bestNet := 0.0
		for _, times := range []float64{1.4, 1.7, 2, 2.5} {
			minSpend := math.Ceil(basket*times/5000) * 5000
			off := math.Max(roundTo((minSpend-basket)*margin*0.35, 500), 1000)
			above := len(orders) - sort.SearchFloat64s(orders, minSpend)
			below := len(orders) - above
			gain := (minSpend-basket)*margin - off
			giving := float64(above) * off
			uptake := promoUptake * math.Min(1, basket/(minSpend-basket))
			if net := uptake*float64(below)*gain - giving; gain > 0 && net > bestNet {
				bestNet = net
				best = PromoRecommendation{
					Title: fmt.Sprintf("Voucher %s min. belanja %s", rp(off), rp(minSpend)), Goal: "Nilai pesanan lebih besar",
					Reasons: []string{
						fmt.Sprintf("Separuh pesanan bernilai di bawah %s. Voucher baru berlaku di atasnya, jadi pembeli perlu menambah barang.", rp(basket)),
						fmt.Sprintf("%s dari %s pesanan sudah mencapai %s tanpa voucher; potongan untuk mereka sudah dihitung sebagai biaya.", count(above), count(len(orders)), rp(minSpend)),
					},
					Draft: PromoDraft{Kind: channelintegration.ShopeePromoVoucher, Name: "Voucher Hemat Belanja", Code: "H" + now.In(boostWIB).Format("0201"), Amount: off, MinSpend: minSpend,
						Quantity: max(50, int(math.Ceil((float64(above)+uptake*float64(below))/10))*10)},
					Uptake:  uptake,
					Monthly: ptr(net), BreakEven: ptr(giving / (float64(below) * gain)),
				}
			}
		}
		if bestNet > 0 {
			add(best, 30)
		}
	}

	// 3. Add-on: what is bought together already, around the product that sells
	// most. The add-on rides on an order whose fixed costs are paid.
	partners := map[string]map[string]int{}
	for _, p := range f.Pairs {
		for _, x := range [][2]string{{p.A, p.B}, {p.B, p.A}} {
			if partners[x[0]] == nil {
				partners[x[0]] = map[string]int{}
			}
			partners[x[0]][x[1]] += p.Orders
		}
	}
	var hub PromoProduct
	for _, p := range f.Products {
		if len(partners[p.ID]) > 0 && p.Stock > 0 && p.Orders > hub.Orders {
			hub = p
		}
	}
	if hub.ID != "" {
		const percent = 10
		type option struct {
			p      PromoProduct
			orders int
			gain   float64
		}
		var options []option
		for id, n := range partners[hub.ID] {
			p, ok := byID[id]
			if !ok || p.Cost == nil || p.Stock < 5 {
				continue
			}
			if gain := promoPrice(p.Price, percent)*e.PayoutRate - *p.Cost; gain > 0 {
				options = append(options, option{p, n, gain})
			}
		}
		sort.Slice(options, func(i, j int) bool {
			if a, b := float64(options[i].orders)*options[i].gain, float64(options[j].orders)*options[j].gain; a != b {
				return a > b
			}
			return options[i].p.ID < options[j].p.ID
		})
		if len(options) > 6 {
			options = options[:6]
		}
		if len(options) > 0 {
			var ids, names []string
			var gain, giving float64
			together := 0
			for _, o := range options {
				ids = append(ids, o.p.ID)
				gain += o.gain / float64(len(options))
				giving += float64(o.orders) / 3 * (o.p.Price - promoPrice(o.p.Price, percent)) * e.PayoutRate // pairs are of 90 days
				together += o.orders
				if len(names) < 2 {
					names = append(names, `"`+shortName(o.p.Name)+`"`)
				}
			}
			base := float64(hub.Orders) * gain
			add(PromoRecommendation{
				Title: "Tambahan hemat untuk " + shortName(hub.Name), Goal: "Produk kedua dalam pesanan yang sama",
				Reasons: []string{
					fmt.Sprintf("Dalam 90 hari, produk ini %d kali dibeli bersama produk tambahan yang dipilih, misalnya %s. Datanya masih sedikit, jadi simulasinya dibuat rendah.", together, strings.Join(names, " dan ")),
					fmt.Sprintf("%s dari %s pesanan toko hanya berisi satu jenis produk.", count(f.OneItem), count(len(f.Orders))),
					fixed,
				},
				Draft:   PromoDraft{Kind: channelintegration.ShopeePromoAddOn, Name: "Tambah Hemat 10%", ProductIDs: []string{hub.ID}, AddOnIDs: ids, Percent: percent, BuyerLimit: 1},
				Monthly: ptr(promoAddOnUptake*base - giving), BreakEven: ptr(giving / base), Uptake: promoAddOnUptake,
			}, 30)
		}
	}

	// 4. Dead stock & slow movers prioritized strictly by highest tied-up stock value.
	type slow struct {
		p       PromoProduct
		capital float64
	}
	var slows []slow
	chosenClearance := 10
	for _, pctTry := range []int{10, 8, 5} {
		var candidate []slow
		for _, p := range f.Products {
			if p.Cost == nil || p.OnSale || p.Stock < 1 || (p.Units > 0 && p.Units*6 > p.Stock) { // dead stock (0 sales) or >= 6 months of stock
				continue
			}
			if pctTry == 10 && p.Stock < 3 {
				continue
			}
			after := e.unitProfit(promoPrice(p.Price, pctTry), *p.Cost, p.unitsPerOrder())
			minMargin := 0.05 * p.Price
			if pctTry < 10 {
				minMargin = 0
			}
			if capital := float64(p.Stock) * *p.Cost; after >= minMargin && capital >= 100_000 {
				candidate = append(candidate, slow{p, capital})
			}
		}
		if len(candidate) > 0 {
			slows = candidate
			chosenClearance = pctTry
			break
		}
	}
	sort.SliceStable(slows, func(i, j int) bool { return slows[i].capital > slows[j].capital })
	if len(slows) > 20 {
		slows = slows[:20]
	}
	if len(slows) > 0 {
		var ids []string
		var capital float64
		unsold := 0
		for _, s := range slows {
			ids, capital = append(ids, s.p.ID), capital+s.capital
			unsold += boolInt(s.p.Units == 0)
		}
		topLabel := shortName(slows[0].p.Name)
		title := fmt.Sprintf("Diskon %d%% prioritas dead stock & lambat laku (%d SKU)", chosenClearance, len(slows))
		if unsold == 0 {
			title = fmt.Sprintf("Diskon %d%% untuk %d produk lambat laku", chosenClearance, len(slows))
		}
		add(PromoRecommendation{
			Title: title, Goal: "Cairkan modal dead stock bernilai paling tinggi",
			Reasons: []string{
				fmt.Sprintf("Modal stok %s tertahan di produk ini (prioritas #1: %q senilai %s).", rp(capital), topLabel, rp(slows[0].capital)),
				map[bool]string{true: fmt.Sprintf("%d di antaranya dead stock (0 terjual dalam 30 hari). ", unsold)}[unsold > 0] + "Diurutkan dari nilai stok tertinggi dan setelah diskon setiap unit tetap untung.",
			},
			Draft: PromoDraft{Kind: channelintegration.ShopeePromoDiscount, Name: "Clearance Prioritas Stok", ProductIDs: ids, Percent: chosenClearance},
		}, 14)
	}

	// 5. Top picks: the products that earn most, at no cost.
	earners := append([]PromoProduct(nil), f.Products...)
	worth := func(p PromoProduct) float64 {
		if p.Cost == nil || p.Stock < 5 {
			return 0
		}
		return float64(p.Units) * e.unitProfit(p.Price, *p.Cost, p.unitsPerOrder())
	}
	sort.SliceStable(earners, func(i, j int) bool { return worth(earners[i]) > worth(earners[j]) })
	var picks []string
	var earned float64
	for _, p := range earners {
		if len(picks) < 8 && worth(p) > 0 {
			picks, earned = append(picks, p.ID), earned+worth(p)
		}
	}
	if len(picks) >= 4 {
		add(PromoRecommendation{
			Title: "Produk pilihan dari yang paling untung", Goal: "Pembeli melihat produk lain, tanpa potongan harga",
			Reasons: []string{
				fmt.Sprintf("%d produk ini menghasilkan profit %s dalam 30 hari dan stoknya tersedia.", len(picks), rp(earned)),
				"Koleksi ini tampil di halaman produk toko Anda dan tidak mengurangi harga.",
			},
			Draft: PromoDraft{Kind: channelintegration.ShopeePromoTopPicks, Name: "Pilihan Terbaik", ProductIDs: picks},
		}, 0)
	}

	// 6. Flash sale: sells well, keeps at least 10% of the price.
	const flash = 10
	var sellers []string
	var need float64
	for _, p := range earners {
		if p.Cost == nil || p.Orders < 10 || p.Stock < 20 || len(sellers) == 10 {
			continue
		}
		before, after := e.unitProfit(p.Price, *p.Cost, p.unitsPerOrder()), e.unitProfit(promoPrice(p.Price, flash), *p.Cost, p.unitsPerOrder())
		losing := false
		for _, v := range p.Variants {
			losing = losing || v.Cost != nil && e.unitProfit(promoPrice(v.Price, flash), *v.Cost, p.unitsPerOrder()) < 0
		}
		if after >= 0.1*p.Price && before/after <= 1.5 && !losing {
			sellers = append(sellers, p.ID)
			need = math.Max(need, (before/after-1)*100)
		}
	}
	if len(sellers) >= 3 {
		add(PromoRecommendation{
			Title: fmt.Sprintf("Flash sale %d%% untuk %d produk laku", flash, len(sellers)), Goal: "Lebih banyak kunjungan dalam waktu singkat",
			Reasons: []string{
				"Produk ini sudah terbukti laku dan masih untung minimal 10% dari harga setelah diskon.",
				fmt.Sprintf("Supaya profitnya sama seperti harga normal, penjualan pada sesi itu perlu naik sampai %.0f%%.", need),
				"Shopee bisa menolak toko atau produk yang belum memenuhi syarat flash sale.",
			},
			Draft: PromoDraft{Kind: channelintegration.ShopeePromoFlashSale, ProductIDs: sellers, Percent: flash, Quantity: 10, BuyerLimit: 5},
		}, 1)
	}

	// 7. Follow prize: buyers hardly come back.
	if margin := e.PayoutRate - e.CostShare; f.Buyers >= 100 && e.CostShare > 0 {
		minSpend := math.Ceil(basket*1.2/5000) * 5000
		if off := roundTo((minSpend*margin-e.perOrder())*0.25, 500); off >= 500 {
			add(PromoRecommendation{
				Title: fmt.Sprintf("Hadiah follower: potongan %s", rp(off)), Goal: "Pembeli kembali lagi",
				Reasons: []string{
					fmt.Sprintf("Hanya %s dari %s pembeli dalam 90 hari yang belanja lagi. Follower melihat produk baru dan promo toko tanpa biaya iklan.", count(f.Returning), count(f.Buyers)),
					fmt.Sprintf("Potongannya seperempat dari profit pesanan %s.", rp(minSpend)),
				},
				Draft: PromoDraft{Kind: channelintegration.ShopeePromoFollowPrize, Name: "Hadiah Follower", Amount: off, MinSpend: minSpend, Quantity: 100},
			}, 30)
		}
	}

	sort.SliceStable(recs, func(i, j int) bool {
		a, b := recs[i].Monthly, recs[j].Monthly
		if a == nil || b == nil {
			return a != nil && b == nil
		}
		return *a > *b
	})
	return recs, promoWarnings(f)
}

func shortName(s string) string {
	if r := []rune(s); len(r) > 42 {
		return strings.TrimRight(string(r[:41]), " –-|,") + "…"
	}
	return s
}

// promoWarnings are the products that sell at a loss: no promotion helps them,
// a higher price does.
func promoWarnings(f PromoFacts) []PromoWarning {
	e, out := f.Economics, []PromoWarning{}
	for _, p := range f.Products {
		if p.Cost == nil || p.Units < 3 {
			continue
		}
		n := p.unitsPerOrder()
		profit := e.unitProfit(p.Price, *p.Cost, n)
		if profit >= 0 {
			continue
		}
		costs := *p.Cost + e.perOrder()/n
		w := PromoWarning{ProductID: p.ID, Name: p.Name, ImageURL: p.ImageURL, Units: p.Units, Price: p.Price, Profit: profit, Lost30d: -profit * float64(p.Units), BreakEven: math.Ceil(costs/e.PayoutRate/100) * 100}
		w.SaferPrice = w.BreakEven
		if e.PayoutRate > 0.15 {
			w.SaferPrice = math.Ceil(costs/(e.PayoutRate-0.10)/100) * 100
		}
		out = append(out, w)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Lost30d > out[j].Lost30d })
	return out
}

// buildDeadStockPriorities finds all active products with dead stock (0 sales in 30d)
// or excess stock (>90 days supply), computes safe liquidation promo parameters,
// and sorts strictly by highest stock value first.
func buildDeadStockPriorities(f PromoFacts) []DeadStockItem {
	e := f.Economics
	out := []DeadStockItem{}

	// Find best-selling in-stock product to serve as Add-On anchor for tight-margin dead stock.
	var bestAnchor PromoProduct
	for _, p := range f.Products {
		if p.Stock > 0 && (p.Orders > bestAnchor.Orders || (p.Orders == bestAnchor.Orders && p.Units > bestAnchor.Units)) {
			bestAnchor = p
		}
	}

	for _, p := range f.Products {
		if p.Stock <= 0 || p.Price <= 0 {
			continue
		}
		demand90 := p.Units90d
		if demand90 < p.Units*3 {
			demand90 = p.Units * 3
		}

		var tier string
		var deadUnits int
		switch {
		case p.Units == 0:
			tier = "DEAD"
			deadUnits = p.Stock
		case p.Stock > demand90 && p.Stock >= 3 && (p.Stock-demand90) >= 2:
			tier = "OVERSTOCK"
			deadUnits = p.Stock - demand90
		default:
			continue
		}

		retailVal := math.Round(float64(p.Stock) * p.Price)
		var costVal *float64
		priorityVal := retailVal
		deadVal := math.Round(float64(deadUnits) * p.Price)
		if p.Cost != nil && *p.Cost > 0 {
			cv := math.Round(float64(p.Stock) * *p.Cost)
			costVal = &cv
			priorityVal = cv
			deadVal = math.Round(float64(deadUnits) * *p.Cost)
		}

		maxSafePct := 0
		recPct := 10
		suggestedKind := channelintegration.ShopeePromoDiscount
		anchorID, anchorName := "", ""
		share := p.unitsPerOrder()

		if p.Cost != nil && *p.Cost > 0 && e.PayoutRate > 0 {
			// Max discount keeping standalone order unit profit >= 0
			for pct := 1; pct <= 65; pct++ {
				pr := promoPrice(p.Price, pct)
				if e.unitProfit(pr, *p.Cost, share) >= 0 {
					maxSafePct = pct
				} else {
					break
				}
			}

			// Max discount as Add-On (fixed order fee covered by anchor item)
			maxAddOnPct := 0
			for pct := 1; pct <= 65; pct++ {
				pr := promoPrice(p.Price, pct)
				if pr*e.PayoutRate-*p.Cost >= 0 {
					maxAddOnPct = pct
				} else {
					break
				}
			}

			switch {
			case maxSafePct >= 15 && p.Stock >= 15 && tier == "DEAD":
				suggestedKind = channelintegration.ShopeePromoFlashSale
				recPct = min(25, max(10, (maxSafePct*2)/3))
			case maxSafePct >= 8:
				suggestedKind = channelintegration.ShopeePromoDiscount
				recPct = min(25, max(8, (maxSafePct*2)/3))
			case maxAddOnPct >= 8 && bestAnchor.ID != "" && bestAnchor.ID != p.ID && bestAnchor.Orders >= 3:
				suggestedKind = channelintegration.ShopeePromoAddOn
				anchorID, anchorName = bestAnchor.ID, bestAnchor.Name
				recPct = min(20, max(8, (maxAddOnPct*2)/3))
			case maxSafePct >= 3:
				suggestedKind = channelintegration.ShopeePromoBundle
				recPct = maxSafePct
			case bestAnchor.ID != "" && bestAnchor.ID != p.ID && maxAddOnPct >= 3:
				suggestedKind = channelintegration.ShopeePromoAddOn
				anchorID, anchorName = bestAnchor.ID, bestAnchor.Name
				recPct = maxAddOnPct
			default:
				suggestedKind = channelintegration.ShopeePromoDiscount
				recPct = max(5, maxSafePct)
			}
		} else {
			// Without HPP: conservative 10% discount or Top Picks / Bundle
			recPct = 10
			if p.Stock >= 20 && tier == "DEAD" {
				suggestedKind = channelintegration.ShopeePromoFlashSale
			}
		}

		estPrice := promoPrice(p.Price, max(recPct, 1))
		var estProfit *float64
		if p.Cost != nil && *p.Cost > 0 {
			var up float64
			if suggestedKind == channelintegration.ShopeePromoAddOn {
				up = math.Round(estPrice*e.PayoutRate - *p.Cost)
			} else if suggestedKind == channelintegration.ShopeePromoBundle {
				up = math.Round(e.unitProfit(estPrice, *p.Cost, 2))
			} else {
				up = math.Round(e.unitProfit(estPrice, *p.Cost, share))
			}
			estProfit = &up
		}

		unitNetPayout := estPrice*e.PayoutRate - e.perOrder()/share
		if suggestedKind == channelintegration.ShopeePromoAddOn {
			unitNetPayout = estPrice * e.PayoutRate
		} else if suggestedKind == channelintegration.ShopeePromoBundle {
			unitNetPayout = estPrice*e.PayoutRate - e.perOrder()/2
		}
		estRecovery := math.Round(math.Max(0, unitNetPayout) * float64(p.Stock))

		var reason string
		if tier == "DEAD" {
			switch {
			case p.DaysUnsold == nil && p.Units90d == 0:
				reason = fmt.Sprintf("0 terjual dalam 90 hari terakhir (%s unit tertahan).", count(p.Stock))
			case p.DaysUnsold != nil:
				reason = fmt.Sprintf("Tidak terjual selama %d hari (%s unit mengendap).", *p.DaysUnsold, count(p.Stock))
			default:
				reason = fmt.Sprintf("0 terjual dalam 30 hari terakhir (%s unit tertahan).", count(p.Stock))
			}
		} else {
			monthsCover := float64(p.Stock) / math.Max(1, float64(p.Units))
			reason = fmt.Sprintf("Stok %s unit (≈ %.1f bulan penjualan), %s unit melebihi kebutuhan 90 hari.", count(p.Stock), monthsCover, count(deadUnits))
		}

		out = append(out, DeadStockItem{
			ProductID:              p.ID,
			Name:                   p.Name,
			SKU:                    p.SKU,
			ImageURL:               p.ImageURL,
			Tier:                   tier,
			Stock:                  p.Stock,
			DeadUnits:              deadUnits,
			Price:                  math.Round(p.Price),
			Cost:                   p.Cost,
			StockCostValue:         costVal,
			StockRetailValue:       retailVal,
			StockValue:             priorityVal,
			DeadValue:              deadVal,
			Units30d:               p.Units,
			Units90d:               p.Units90d,
			DaysUnsold:             p.DaysUnsold,
			OnSale:                 p.OnSale,
			SuggestedKind:          suggestedKind,
			AnchorProductID:        anchorID,
			AnchorProductName:      anchorName,
			RecommendedDiscountPct: recPct,
			MaxSafeDiscountPct:     maxSafePct,
			EstPromoPrice:          estPrice,
			EstUnitProfit:          estProfit,
			EstCashRecovery:        estRecovery,
			Reason:                 reason,
		})
	}

	// Prioritize strictly by highest stock value first!
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].StockValue != out[j].StockValue {
			return out[i].StockValue > out[j].StockValue
		}
		if out[i].DeadValue != out[j].DeadValue {
			return out[i].DeadValue > out[j].DeadValue
		}
		if out[i].StockRetailValue != out[j].StockRetailValue {
			return out[i].StockRetailValue > out[j].StockRetailValue
		}
		return out[i].Stock > out[j].Stock
	})
	return out
}
