package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Promotion Engine: the seller promotions of Shopee, planned on what an order
// really earns. Shopee keeps more than its listed fees, so the payout is fitted
// on settled orders:
//
//	payout = PayoutRate × sales − FixedFee
//
// The fixed part, and the packing of every order, is why a second unit in the
// same order earns more than the first one in another order.

// PromoEconomics is what one shop keeps of an order.
type PromoEconomics struct {
	PayoutRate float64 `json:"payout_rate"` // share of the sales that is paid out
	FixedFee   float64 `json:"fixed_fee"`   // Shopee, per order
	OrderCost  float64 `json:"order_cost"`  // own cost per order (Finance > Cost Management)
	CostShare  float64 `json:"cost_share"`  // HPP of the sales, of products with a known HPP
	Settled    int     `json:"settled"`     // orders the payout is fitted on; 0 = assumed
}

// Without enough settled orders the payout of an average shop is assumed.
func defaultPromoEconomics() PromoEconomics { return PromoEconomics{PayoutRate: 0.66, FixedFee: 1250} }

func (e PromoEconomics) perOrder() float64 { return e.FixedFee + e.OrderCost }

// fitPayout fits payout = rate × sales − fixed by least squares.
func fitPayout(sales, payout []float64) (rate, fixed float64, ok bool) {
	n := float64(len(sales))
	if n < 30 {
		return 0, 0, false
	}
	var sx, sy, sxx, sxy float64
	for i := range sales {
		sx, sy, sxx, sxy = sx+sales[i], sy+payout[i], sxx+sales[i]*sales[i], sxy+sales[i]*payout[i]
	}
	if d := n*sxx - sx*sx; d > 0 {
		rate = (n*sxy - sx*sy) / d
		fixed = -(sy - rate*sx) / n
	}
	if fixed < 0 { // no per-order fee visible: a plain share
		rate, fixed = sy/sx, 0
	}
	return rate, fixed, rate > 0.3 && rate <= 1
}

// PromoVariant is a variation of a listed product.
type PromoVariant struct {
	ModelID int64
	Price   float64
	Cost    *float64
	Stock   int
	Units   int // 30 days
}

// PromoProduct is a listed product of a shop.
type PromoProduct struct {
	ID         string   `json:"id"`
	ItemID     int64    `json:"item_id"`
	Name       string   `json:"name"`
	SKU        string   `json:"sku"`
	ImageURL   string   `json:"image_url"`
	Stock      int      `json:"stock"`
	Price      float64  `json:"price"` // average of what sells
	Cost       *float64 `json:"cost"`  // HPP, nil when a variation has none
	Units      int      `json:"units_30d"`
	Units90d   int      `json:"units_90d"`
	DaysUnsold *int     `json:"days_unsold,omitempty"`
	Orders     int      `json:"orders_30d"`
	Singles    int      `json:"single_orders_30d"` // orders with one unit of it
	// OnSale: sold below its list price in the last 30 days, so a discount
	// probably runs already.
	OnSale   bool           `json:"on_sale"`
	Variants []PromoVariant `json:"-"`
}

// summarise sets the price, HPP and stock of a product from its variations.
func (p *PromoProduct) summarise() {
	var weight, price, cost float64
	known := len(p.Variants) > 0
	sold := 0
	for _, v := range p.Variants {
		sold += v.Units
	}
	p.Stock = 0
	for _, v := range p.Variants {
		p.Stock += max(v.Stock, 0)
		w := float64(v.Units)
		if sold == 0 {
			w = 1
		}
		if w == 0 {
			continue
		}
		weight, price = weight+w, price+w*v.Price
		if v.Cost == nil {
			known = false
		} else {
			cost += w * *v.Cost
		}
	}
	if weight > 0 {
		p.Price = price / weight
		if known {
			c := cost / weight
			p.Cost = &c
		}
	}
}

// unitsPerOrder is how many units an order with the product has.
func (p PromoProduct) unitsPerOrder() float64 {
	if p.Orders == 0 {
		return 1
	}
	return math.Max(1, float64(p.Units)/float64(p.Orders))
}

// unitProfit is what a unit earns at a price, with its part of the order costs.
func (e PromoEconomics) unitProfit(price, cost, unitsPerOrder float64) float64 {
	return price*e.PayoutRate - e.perOrder()/unitsPerOrder - cost
}

// PromoDraft is a promotion as the seller plans it: products and percentages,
// from which the prices per variation follow.
type PromoDraft struct {
	Kind       channelintegration.ShopeePromoKind `json:"kind"`
	Name       string                             `json:"name"`
	StartsAt   time.Time                          `json:"starts_at"`
	EndsAt     time.Time                          `json:"ends_at"`
	ProductIDs []string                           `json:"product_ids"` // main products of ADD_ON
	AddOnIDs   []string                           `json:"add_on_ids"`  // what ADD_ON offers with them
	Percent    int                                `json:"percent"`     // off the price; voucher and follow prize: or Amount
	Amount     float64                            `json:"amount"`
	MaxAmount  float64                            `json:"max_amount"` // of a percentage voucher
	MinSpend   float64                            `json:"min_spend"`
	Quantity   int                                `json:"quantity"` // vouchers; units per variation of a flash sale
	Code       string                             `json:"code"`
	MinItems   int                                `json:"min_items"`   // BUNDLE
	BuyerLimit int                                `json:"buyer_limit"` // per buyer
	TimeslotID int64                              `json:"timeslot_id"`
	// AllowLoss confirms a promotion that loses money, or may (no HPP).
	AllowLoss bool `json:"allow_loss"`
}

// PromoLine is the profit of one product of a promotion, before and during it.
type PromoLine struct {
	ProductID  string  `json:"product_id"`
	Name       string  `json:"name"`
	ImageURL   string  `json:"image_url"`
	Price      float64 `json:"price"`
	PromoPrice float64 `json:"promo_price"`
	// Per unit; BUNDLE: per order of one unit and of the bundle; ADD_ON: what the
	// add-on adds to the order. Nil without HPP.
	Before *float64 `json:"before"`
	After  *float64 `json:"after"`
	// BreakEvenPct: how much more must sell to earn the same as before.
	BreakEvenPct *float64 `json:"break_even_pct"`
	Loss         bool     `json:"loss"` // of at least one variation
}

// PromoForecast tells what a promotion does to the profit.
type PromoForecast struct {
	Lines   []PromoLine `json:"lines"`
	Losing  int         `json:"losing"`
	Unknown int         `json:"unknown"` // products without HPP
	// VOUCHER and FOLLOW_PRIZE: profit of an order of exactly the minimum spend.
	OrderProfit *float64 `json:"order_profit"`
	MaxCost     float64  `json:"max_cost"` // every voucher used
}

var promoCode = regexp.MustCompile(`^[A-Z0-9]{1,5}$`)

func roundTo(v, step float64) float64 { return math.Round(v/step) * step }

// promoPrice is a price less percent, rounded down to whole 10 rupiah.
func promoPrice(price float64, percent int) float64 {
	return math.Max(10, math.Floor(price*float64(100-percent)/100/10)*10)
}

// plan checks a draft against the rules of Shopee and turns it into the
// promotion to send and its effect on the profit.
func (d PromoDraft) plan(products map[string]PromoProduct, e PromoEconomics, now time.Time) (channelintegration.ShopeePromo, PromoForecast, error) {
	f := PromoForecast{Lines: []PromoLine{}}
	bad := func(format string, args ...any) (channelintegration.ShopeePromo, PromoForecast, error) {
		return channelintegration.ShopeePromo{}, f, fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
	}
	d.Name, d.Code = strings.Join(strings.Fields(d.Name), " "), strings.ToUpper(strings.TrimSpace(d.Code))
	nameLimit := 100
	switch d.Kind {
	case channelintegration.ShopeePromoFollowPrize:
		nameLimit = 20
	case channelintegration.ShopeePromoBundle, channelintegration.ShopeePromoAddOn:
		nameLimit = 25
	}
	if d.Kind != channelintegration.ShopeePromoFlashSale && (d.Name == "" || len([]rune(d.Name)) > nameLimit) {
		return bad("isi nama promo, maksimal %d karakter", nameLimit)
	}
	length := d.EndsAt.Sub(d.StartsAt)
	switch d.Kind {
	case channelintegration.ShopeePromoTopPicks, channelintegration.ShopeePromoFlashSale: // no dates, or those of the session
	case channelintegration.ShopeePromoDiscount:
		if d.StartsAt.Before(now.Add(time.Hour)) {
			return bad("diskon harus mulai minimal 1 jam dari sekarang")
		}
		if length < time.Hour || length > 180*24*time.Hour {
			return bad("lama diskon 1 jam sampai 180 hari")
		}
	case channelintegration.ShopeePromoFollowPrize:
		if d.StartsAt.Before(now) || length < 24*time.Hour || length > 90*24*time.Hour {
			return bad("hadiah follower harus mulai setelah sekarang dan berlangsung 1 sampai 90 hari")
		}
	default:
		if d.StartsAt.Before(now) || length < time.Hour {
			return bad("promo harus mulai setelah sekarang dan berlangsung minimal 1 jam")
		}
		if d.Kind == channelintegration.ShopeePromoBundle && length > 180*24*time.Hour {
			return bad("lama bundle deal maksimal 180 hari")
		}
	}
	pick := func(ids []string, limit int) ([]PromoProduct, error) {
		var out []PromoProduct
		seen := map[string]bool{}
		for _, id := range ids {
			p, ok := products[id]
			if !ok {
				return nil, fmt.Errorf("%w: ada produk yang tidak aktif lagi di toko ini", ErrInvalidInput)
			}
			if !seen[id] {
				seen[id] = true
				out = append(out, p)
			}
		}
		if len(out) > limit {
			return nil, fmt.Errorf("%w: maksimal %d produk", ErrInvalidInput, limit)
		}
		return out, nil
	}
	main, err := pick(d.ProductIDs, map[channelintegration.ShopeePromoKind]int{channelintegration.ShopeePromoTopPicks: 50, channelintegration.ShopeePromoFlashSale: 50, channelintegration.ShopeePromoVoucher: 100}[d.Kind]+boolInt(d.Kind == channelintegration.ShopeePromoDiscount || d.Kind == channelintegration.ShopeePromoBundle || d.Kind == channelintegration.ShopeePromoAddOn)*200)
	if err != nil {
		return channelintegration.ShopeePromo{}, f, err
	}
	out := channelintegration.ShopeePromo{Kind: d.Kind, Name: d.Name, Start: d.StartsAt, End: d.EndsAt, Percent: d.Percent}
	for _, p := range main {
		out.ItemIDs = append(out.ItemIDs, p.ItemID)
	}
	if len(main) == 0 && d.Kind != channelintegration.ShopeePromoVoucher && d.Kind != channelintegration.ShopeePromoFollowPrize {
		return bad("pilih minimal satu produk")
	}

	// lines of products sold at a lower price.
	priced := func(list []PromoProduct, percent int, sameOrder bool) {
		for _, p := range list {
			l := PromoLine{ProductID: p.ID, Name: p.Name, ImageURL: p.ImageURL, Price: p.Price, PromoPrice: promoPrice(p.Price, percent)}
			share := p.unitsPerOrder()
			profit := func(price, cost float64) float64 {
				if sameOrder { // the order's fixed costs are paid by the main product
					return price*e.PayoutRate - cost
				}
				return e.unitProfit(price, cost, share)
			}
			if p.Cost != nil {
				before, after := profit(p.Price, *p.Cost), profit(l.PromoPrice, *p.Cost)
				l.Before, l.After, l.Loss = &before, &after, after < 0
				if before > 0 && after > 0 && !sameOrder {
					pct := (before/after - 1) * 100
					l.BreakEvenPct = &pct
				}
			} else {
				f.Unknown++
			}
			for _, v := range p.Variants {
				price := promoPrice(v.Price, percent)
				if v.Price <= 0 || price >= v.Price || d.Kind != channelintegration.ShopeePromoDiscount && v.Stock <= 0 {
					continue
				}
				if v.Cost != nil && profit(price, *v.Cost) < 0 {
					l.Loss = true
				}
				it := channelintegration.ShopeePromoItem{ItemID: p.ItemID, ModelID: v.ModelID, Price: price, Limit: d.BuyerLimit}
				if d.Kind == channelintegration.ShopeePromoFlashSale {
					it.Stock = min(v.Stock, max(d.Quantity, 1))
				}
				out.Items = append(out.Items, it)
			}
			if l.Loss {
				f.Losing++
			}
			f.Lines = append(f.Lines, l)
		}
	}
	// order is the profit of a voucher order of exactly the minimum spend.
	voucher := func() error {
		off := d.Amount
		switch {
		case d.Quantity < 1 || d.Quantity > 200_000:
			return fmt.Errorf("%w: jumlah voucher harus 1-200.000", ErrInvalidInput)
		case d.Percent > 0 && d.Amount > 0:
			return fmt.Errorf("%w: pilih potongan rupiah atau persen, jangan keduanya", ErrInvalidInput)
		case d.Percent > 0 && (d.Percent > 80 || d.MaxAmount <= 0):
			return fmt.Errorf("%w: voucher persen perlu potongan maksimum dan paling tinggi 80%%", ErrInvalidInput)
		case d.Percent <= 0 && d.Amount <= 0:
			return fmt.Errorf("%w: isi potongan voucher", ErrInvalidInput)
		case d.MinSpend <= 0 || d.MinSpend <= d.Amount:
			return fmt.Errorf("%w: minimum belanja harus lebih besar dari potongan", ErrInvalidInput)
		}
		if d.Percent > 0 {
			off = math.Min(d.MaxAmount, d.MinSpend*float64(d.Percent)/100)
			f.MaxCost = d.MaxAmount * float64(d.Quantity)
		} else {
			f.MaxCost = d.Amount * float64(d.Quantity)
		}
		if e.CostShare > 0 {
			v := d.MinSpend*(e.PayoutRate-e.CostShare) - e.perOrder() - off
			f.OrderProfit = &v
			f.Losing = boolInt(v < 0)
		} else {
			f.Unknown = 1
		}
		out.Amount, out.MaxDiscount, out.MinSpend, out.Quantity = d.Amount, d.MaxAmount, d.MinSpend, d.Quantity
		return nil
	}

	switch d.Kind {
	case channelintegration.ShopeePromoDiscount, channelintegration.ShopeePromoFlashSale:
		if d.Percent < 1 || d.Percent > 90 {
			return bad("diskon harus 1-90%%")
		}
		if d.Kind == channelintegration.ShopeePromoFlashSale && d.TimeslotID <= 0 {
			return bad("pilih sesi flash sale")
		}
		if d.Kind == channelintegration.ShopeePromoFlashSale && d.Quantity < 1 {
			return bad("isi stok promo per variasi")
		}
		priced(main, d.Percent, false)
		out.ItemIDs, out.TimeslotID = nil, d.TimeslotID
		if len(out.Items) == 0 {
			return bad("tidak ada variasi dengan harga dan stok yang bisa dipromosikan")
		}
	case channelintegration.ShopeePromoVoucher:
		if !promoCode.MatchString(d.Code) {
			return bad("kode voucher 1-5 huruf atau angka")
		}
		out.Code = d.Code
		if err := voucher(); err != nil {
			return channelintegration.ShopeePromo{}, f, err
		}
	case channelintegration.ShopeePromoFollowPrize:
		if err := voucher(); err != nil {
			return channelintegration.ShopeePromo{}, f, err
		}
	case channelintegration.ShopeePromoBundle:
		if d.Percent < 1 || d.Percent > 80 || d.MinItems < 2 || d.MinItems > 100 {
			return bad("paket perlu minimal 2 barang dan potongan 1-80%%")
		}
		out.MinItems, out.BuyerLimit = d.MinItems, max(d.BuyerLimit, 1)
		for _, p := range main {
			n, price := float64(d.MinItems), promoPrice(p.Price, d.Percent)
			l := PromoLine{ProductID: p.ID, Name: p.Name, ImageURL: p.ImageURL, Price: p.Price, PromoPrice: price}
			if p.Cost != nil {
				before, after := e.unitProfit(p.Price, *p.Cost, 1), n*e.unitProfit(price, *p.Cost, n)
				l.Before, l.After, l.Loss = &before, &after, after < before
			} else {
				f.Unknown++
			}
			f.Losing += boolInt(l.Loss)
			f.Lines = append(f.Lines, l)
		}
	case channelintegration.ShopeePromoAddOn:
		if d.Percent < 1 || d.Percent > 90 {
			return bad("diskon produk tambahan harus 1-90%%")
		}
		extra, err := pick(d.AddOnIDs, 50)
		if err != nil {
			return channelintegration.ShopeePromo{}, f, err
		}
		if len(extra) == 0 {
			return bad("pilih minimal satu produk tambahan")
		}
		for _, x := range extra {
			if _, both := find(main, x.ID); both {
				return bad("%q tidak bisa menjadi produk utama dan tambahan sekaligus", x.Name)
			}
		}
		out.BuyerLimit = max(d.BuyerLimit, 1)
		priced(extra, d.Percent, true)
		if len(out.Items) == 0 {
			return bad("produk tambahan tidak punya stok")
		}
	case channelintegration.ShopeePromoTopPicks:
		out.Active = true
	default:
		return bad("jenis promo %q tidak dikenal", d.Kind)
	}
	return out, f, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func find(list []PromoProduct, id string) (PromoProduct, bool) {
	for _, p := range list {
		if p.ID == id {
			return p, true
		}
	}
	return PromoProduct{}, false
}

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
