package finance

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"PROVIO/api/internal/domain/settlement"
)

// Profit calculator defaults: the rates /finance actually saw over the last 30 days, so a
// simulated price is charged the way /finance charges a real order.

// CalcRates are the costs of a sale: shares of its net sales, amounts per order, per unit.
type CalcRates struct {
	// Shopee deductions as a share of net sales (0.08 = 8%).
	Commission  float64 `json:"commission"`
	Service     float64 `json:"service"`
	Transaction float64 `json:"transaction"`
	Affiliate   float64 `json:"affiliate"`
	Program     float64 `json:"program"` // Program Hemat Biaya Kirim
	Tax         float64 `json:"tax"`
	Voucher     float64 `json:"voucher"` // seller vouchers
	Other       float64 `json:"other"`   // the rest, below zero when Shopee compensated
	// Shopee deductions per order.
	ProcessingPerOrder float64 `json:"processing_per_order"`
	ShippingPerOrder   float64 `json:"shipping_per_order"` // shipping the seller bears
	ReturnPerOrder     float64 `json:"return_shipping_per_order"`
	UnitsPerOrder      float64 `json:"units_per_order"`
	// Ads: the ROAS Shopee showed (net sales ÷ spend before PPN), 0 without ads.
	ROAS float64 `json:"roas"`
	// Net sales per unit and units sold over the period.
	Price float64 `json:"price"`
	Units float64 `json:"units"`
	HPP   float64 `json:"hpp"` // per unit
}

// CalcCosts are the store's Cost Management rules, as /finance applies them.
type CalcCosts struct {
	PerOrder       float64 `json:"per_order"`        // per order
	Percentage     float64 `json:"percentage"`       // share of net sales
	FixedPerMonth  float64 `json:"fixed_per_month"`  // fixed rules and posted expenses, per 30 days
	UnitsPerMonth  float64 `json:"units_per_month"`  // units sold per 30 days, to share the fixed costs
	OrdersPerMonth float64 `json:"orders_per_month"` // orders per 30 days
}

// CalculatorDefaults is what the calculator starts from.
type CalculatorDefaults struct {
	From    string     `json:"from"`
	To      string     `json:"to"`
	Store   CalcRates  `json:"store"`   // every product of the scope
	Product *CalcRates `json:"product"` // the SKU asked for, when it sold
	Costs   CalcCosts  `json:"costs"`
	PPN     float64    `json:"ppn"` // on ad spend
}

// CalculatorDefaults returns the rates of the last 30 days for the scope, and those of
// the variant with the SKU when given.
func (m *Module) CalculatorDefaults(ctx context.Context, sc Scope, sku string) (CalculatorDefaults, error) {
	// The 30-day rates move slowly but cost a full Finance breakdown (~0.5 s at
	// 2k orders a month), and the product pages ask for them on every visit.
	key := calcDefaultsCacheKey(sc, sku)
	if m.cache != nil {
		if raw, ok, err := m.cache.Get(ctx, key); err == nil && ok {
			var cached CalculatorDefaults
			if json.Unmarshal(raw, &cached) == nil {
				return cached, nil
			}
		}
	}
	out, err := computeCalculatorDefaults(ctx, m, sc, sku)
	if err == nil && m.cache != nil {
		if raw, mErr := json.Marshal(out); mErr == nil {
			_ = m.cache.SetEx(ctx, key, raw, calcDefaultsCacheTTL)
		}
	}
	return out, err
}

const calcDefaultsCacheTTL = 10 * time.Minute

// calcDefaultsCacheKey separates merchants, store scopes and SKUs; InvalidateCaches
// drops a merchant's entries with the "provio:finance:calcdefaults:<merchant>:*" pattern.
func calcDefaultsCacheKey(sc Scope, sku string) string {
	allowed := append([]string(nil), sc.AllowedStoreIDs...)
	sort.Strings(allowed)
	return "provio:finance:calcdefaults:" + sc.MerchantID + ":" + sc.StoreID + ":" + strings.Join(allowed, ",") +
		":" + strings.ToUpper(strings.TrimSpace(sku))
}

// computeCalculatorDefaults is a function, not a method, so the module type does not grow.
func computeCalculatorDefaults(ctx context.Context, m *Module, sc Scope, sku string) (CalculatorDefaults, error) {
	wib := time.FixedZone("WIB", 7*3600)
	to := time.Now().In(wib)
	from := to.AddDate(0, 0, -29)
	out := CalculatorDefaults{PPN: settlement.AdsTaxRate}
	ov, err := m.GetOverview(ctx, sc, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return out, err
	}
	out.From, out.To = ov.From, ov.To
	items, totals, err := m.productCostsWith(ctx, sc, ov, false, true)
	if err != nil {
		return out, err
	}

	// The store: every product, from the same breakdown as the products so they compare.
	var all ProductCost
	for _, it := range items {
		addCost(&all, it)
	}
	all.Orders = totals.orders
	out.Store = ratesOf(all)
	// The store bears all its ads, also those no product sold on their day (as /finance).
	out.Store.ROAS = 0
	if ads := ov.AdSpend / (1 + settlement.AdsTaxRate); ads > 0 {
		out.Store.ROAS = math.Round(all.NetSales/ads*100) / 100
	}

	month := 30 / math.Max(1, float64(ov.Days))
	perOrder, pct, fixed := ov.costs.parts(ov.costs.sales)
	sales := salesOf(ov.costs.sales, "")
	if sales.orders > 0 {
		out.Costs.PerOrder = math.Round(perOrder / sales.orders)
	}
	if sales.net > 0 {
		out.Costs.Percentage = pct / sales.net
	}
	out.Costs.FixedPerMonth = math.Round(fixed * month)
	out.Costs.UnitsPerMonth = math.Round(totals.units * month)
	out.Costs.OrdersPerMonth = math.Round(float64(totals.orders) * month)

	if sku = strings.TrimSpace(sku); sku != "" {
		var p ProductCost
		found := false
		for _, it := range items {
			if strings.EqualFold(it.SKU, sku) {
				addCost(&p, it)
				found = true
			}
		}
		if found {
			r := ratesOf(p)
			out.Product = &r
		}
	}
	return out, nil
}

// addCost adds a product's figures to a sum.
func addCost(sum *ProductCost, p ProductCost) {
	sum.Orders += p.Orders
	sum.Units += p.Units
	sum.NetSales += p.NetSales
	sum.COGS += p.COGS
	sum.Ads += p.Ads
	f, g := &sum.Fees, p.Fees
	f.Commission += g.Commission
	f.Service += g.Service
	f.Transaction += g.Transaction
	f.Shipping += g.Shipping
	f.ReturnShipping += g.ReturnShipping
	f.Affiliate += g.Affiliate
	f.Program += g.Program
	f.Processing += g.Processing
	f.Tax += g.Tax
	f.Voucher += g.Voucher
	f.Other += g.Other
	f.Total += g.Total
}

func ratesOf(p ProductCost) CalcRates {
	r := CalcRates{Units: p.Units}
	share := func(v float64) float64 {
		if p.NetSales <= 0 {
			return 0
		}
		return math.Round(v/p.NetSales*10000) / 10000
	}
	perOrder := func(v float64) float64 {
		if p.Orders <= 0 {
			return 0
		}
		return math.Round(v / float64(p.Orders))
	}
	f := p.Fees
	r.Commission, r.Service, r.Transaction = share(f.Commission), share(f.Service), share(f.Transaction)
	r.Affiliate, r.Program = share(f.Affiliate), share(f.Program)
	r.Tax, r.Voucher, r.Other = share(f.Tax), share(f.Voucher), share(f.Other)
	r.ProcessingPerOrder = perOrder(f.Processing)
	r.ShippingPerOrder = perOrder(f.Shipping)
	r.ReturnPerOrder = perOrder(f.ReturnShipping)
	if p.Orders > 0 {
		r.UnitsPerOrder = math.Round(p.Units/float64(p.Orders)*100) / 100
	}
	if p.Units > 0 {
		r.Price = math.Round(p.NetSales / p.Units)
		r.HPP = math.Round(p.COGS / p.Units)
	}
	if ads := p.Ads / (1 + settlement.AdsTaxRate); ads > 0 {
		r.ROAS = math.Round(p.NetSales/ads*100) / 100
	}
	return r
}
