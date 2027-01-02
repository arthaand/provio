package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"fmt"
	"math"
	"regexp"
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
