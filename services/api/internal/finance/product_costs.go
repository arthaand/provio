package finance

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/settlement"
)

// ProductCost is the profit and loss of one product over a period, built like /finance:
// the deductions Shopee actually made on each order, shared by the products of the order
// by their value, the HPP of the units that did not come back, the product's own ads with
// PPN, and the order's share of Cost Management.
type ProductCost struct {
	Key         string      `json:"key"` // the product name as ProfitOS groups it
	ProductName string      `json:"product_name"`
	SKU         string      `json:"sku"`
	Variation   string      `json:"variation,omitempty"` // by variant only
	ProductID   string      `json:"product_id"`
	ImageURL    string      `json:"image_url"`
	Orders      int         `json:"orders"`
	Units       float64     `json:"units"`
	GrossSales  float64     `json:"gross_sales"`
	Discount    float64     `json:"discount"`
	Refund      float64     `json:"refund"`
	NetSales    float64     `json:"net_sales"`
	COGS        float64     `json:"cogs"`
	MissingHPP  bool        `json:"missing_hpp"`
	Fees        ProductFees `json:"fees"`
	Ads         float64     `json:"ads"` // including PPN
	AdsTax      float64     `json:"ads_tax"`
	PerOrder    float64     `json:"per_order"` // costs per order such as packing
	Fixed       float64     `json:"fixed"`     // share of fixed costs and expenses, by net sales
	Profit      float64     `json:"profit"`
	MarginPct   float64     `json:"margin_pct"`
	Unsettled   int         `json:"unsettled"` // orders not completed yet: Shopee may still deduct (affiliate, shipping program)
}

// ProductFees are the marketplace deductions under the names of /finance.
type ProductFees struct {
	Commission     float64 `json:"commission"`
	Service        float64 `json:"service"`
	Transaction    float64 `json:"transaction"`
	Shipping       float64 `json:"shipping"`
	ReturnShipping float64 `json:"return_shipping"`
	Affiliate      float64 `json:"affiliate"`
	Program        float64 `json:"program"`
	Processing     float64 `json:"processing"`
	Tax            float64 `json:"tax"`
	Voucher        float64 `json:"voucher"`
	Other          float64 `json:"other"` // what is left of other charges; below zero when Shopee compensated
	Total          float64 `json:"total"`
}

// productKeySQL groups names the way ProfitOS does: without [tags], letters and digits only.
const productKeySQL = `LOWER(REGEXP_REPLACE(REGEXP_REPLACE(oi.product_name, '\s*\[[^\]]+\]', '', 'g'), '[^a-zA-Z0-9]', '', 'g'))`

// productTotals are what the products of a period add up to, counted once per order.
type productTotals struct {
	orders int
	units  float64
	daily  map[string]*productDay // by YYYY-MM-DD
	stores map[string]*storeSales // the orders and net sales by store, "" for all
	// byKeyDay: each product's sales and costs per day; productIDs: the catalog
	// products behind each key.
	byKeyDay   map[string]map[string]*productDay
	productIDs map[string]map[string]bool
}

type productDay struct {
	net, cost float64 // cost: HPP, deductions, the product ads and the orders' operating costs
	units     float64
	ads       float64 // the product ads with PPN, part of cost
}

// ProductCosts returns the cost breakdown of every product sold in the period. completed
// limits it to completed orders (the ProfitOS "completed" basis); byVariant breaks the
// products down by variant, keyed "<product key>|<SKU, else variation name>" like the
// ProfitOS SKU performance.
func (m *Module) ProductCosts(ctx context.Context, sc Scope, fromStr, toStr string, completed, byVariant bool) ([]ProductCost, error) {
	filterStores, stores := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(stores) == 0 {
		return []ProductCost{}, nil
	}
	// The overview holds the store's operating costs for the period.
	ov, err := m.getOverviewSlim(ctx, Scope{MerchantID: sc.MerchantID, StoreID: sc.StoreID, AllowedStoreIDs: sc.AllowedStoreIDs, Restricted: sc.Restricted}, fromStr, toStr)
	if err != nil {
		return nil, err
	}
	items, _, err := m.productCostsWith(ctx, sc, ov, completed, byVariant)
	return items, err
}

// productCostsWith builds the products of the period of ov, an overview of the same scope.
func (m *Module) productCostsWith(ctx context.Context, sc Scope, ov FinanceOverview, completed, byVariant bool) ([]ProductCost, productTotals, error) {
	totals := productTotals{daily: map[string]*productDay{}, stores: map[string]*storeSales{},
		byKeyDay: map[string]map[string]*productDay{}, productIDs: map[string]map[string]bool{}}
	filterStores, stores := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(stores) == 0 {
		return []ProductCost{}, totals, nil
	}
	// The period /finance resolved, also "all time" (first to last order).
	_, _, from, toExcl, _ := parsePeriodWIB(ov.From, ov.To)
	rows, err := m.pool.Query(ctx, productDaysSQL+`,
		order_lines AS (
			SELECT o.id AS order_id, o.order_status AS status, COALESCE(o.seller_store_id::text, '') AS store, o.channel_account_id AS account,
			       (o.order_date AT TIME ZONE 'Asia/Jakarta')::date AS day, oi.product_id AS product,
			       `+productKeySQL+` AS key, oi.product_name AS name,
			       COALESCE(NULLIF(oi.internal_sku, ''), oi.external_sku, pv.sku, '') AS sku,
			       COALESCE(NULLIF(oi.variation_name, ''), pv.variant_name, '') AS variation, COALESCE(oi.product_id::text, pv.product_id::text, '') AS product_key,
			       UPPER(TRIM(COALESCE(prod.internal_sku, ''))) AS parent_sku,
			       oi.quantity::float8 AS units,
			       (oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0))::float8 AS gross,
			       (oi.quantity * COALESCE(oi.deal_price, 0))::float8 AS amount,
			       COALESCE(oi.seller_discount, 0)::float8 AS item_disc,
			       (`+settlement.KeptUnitsSQL+` * unit_hpp.cost)::float8 AS cogs,
			       unit_hpp.cost = 0 AS missing_hpp
			FROM inventory.orders o
			JOIN inventory.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id`+unitCostJoinsSQL+`
			LEFT JOIN inventory.products prod ON prod.id = COALESCE(oi.product_id, pv.product_id) AND prod.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1 AND o.order_date >= $2 AND o.order_date < $3
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND (NOT $6::bool OR o.order_status = 'COMPLETED')
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		), shares AS (
			SELECT l.*, SUM(l.amount) OVER (PARTITION BY l.order_id) AS order_amount,
			       SUM(l.item_disc) OVER (PARTITION BY l.order_id) AS order_item_disc
			FROM order_lines l
		)
		SELECT s.order_id::text, s.store, s.key, s.name, s.sku, s.variation, s.product_key, s.parent_sku, to_char(s.day, 'YYYY-MM-DD'), s.units, s.gross, s.amount, s.item_disc, s.cogs, s.missing_hpp,
		       CASE WHEN s.order_amount > 0 THEN s.amount / s.order_amount ELSE 0 END AS share,
		       COALESCE(mfd.commission_fee, 0)::float8, COALESCE(mfd.service_fee, 0)::float8, COALESCE(mfd.seller_transaction_fee, 0)::float8,
		       `+settlement.SellerShippingSQL+`::float8, COALESCE(mfd.reverse_shipping_fee, 0)::float8, COALESCE(mfd.other_charges, 0)::float8,
		       COALESCE(mfd.processing_fee, 0)::float8, COALESCE(mfd.tax_withheld, 0)::float8, COALESCE(mfd.affiliate_fee, 0)::float8,
		       COALESCE(mfd.shipping_program_fee, 0)::float8,
		       CASE WHEN mfd.processing_fee IS NULL THEN 0 ELSE COALESCE(mfd.voucher_from_seller, 0) END::float8,
		       GREATEST(0, COALESCE(mfd.seller_discount, 0) - s.order_item_disc)::float8,
		       COALESCE(mfd.refund_amount, 0)::float8,
		       (s.status <> 'COMPLETED' OR mfd.escrow_amount IS NULL),
		       (s.status = 'TO_RETURN' AND COALESCE(mfd.refund_amount, 0) = 0),
		       COALESCE(pd.expense * s.amount / NULLIF(pd.sold, 0), 0)::float8
		FROM shares s
		LEFT JOIN inventory.marketplace_fee_details mfd ON mfd.order_id = s.order_id AND mfd.merchant_id = $1
		LEFT JOIN product_days pd ON pd.account = s.account AND pd.day = s.day AND pd.product = s.product`,
		sc.MerchantID, from, toExcl, filterStores, stores, completed)
	if err != nil {
		return nil, totals, fmt.Errorf("product costs: %w", err)
	}
	type orderPart struct {
		store       string
		net, amount float64
	}
	byKey := map[string]*ProductCost{}
	orderNet := map[string]*orderPart{}
	type linePart struct {
		key, order, day, parentSKU string
		net, amount, cost, units   float64
		ads                        float64
	}
	var lines []linePart
	ordersOf := map[string]map[string]bool{}
	var (
		order, store, key, name, sku, variation, productID, parentSKU, day string
		units, gross, amount, itemDisc, cogs, share                        float64
		missing, unsettled, returning                                      bool
		comm, svc, txn, ship, ret, other, proc, tax, aff, program          float64
		voucher, extraDisc, refund, ads                                    float64
	)
	_, err = pgx.ForEachRow(rows, []any{&order, &store, &key, &name, &sku, &variation, &productID, &parentSKU, &day, &units, &gross, &amount, &itemDisc, &cogs, &missing, &share,
		&comm, &svc, &txn, &ship, &ret, &other, &proc, &tax, &aff, &program, &voucher, &extraDisc, &refund, &unsettled, &returning, &ads}, func() error {
		if byVariant {
			// As ProfitOS SKU performance groups variants (insight.orders_detail).
			v := truncRunes(sku, 50)
			if v == "" {
				v = truncRunes(variation, 100)
			}
			key += "|" + v
		}
		p := byKey[key]
		if p == nil {
			p = &ProductCost{Key: key, ProductName: name}
			if byVariant {
				p.Variation = variation
			}
			byKey[key] = p
			ordersOf[key] = map[string]bool{}
		}
		if p.SKU == "" {
			p.SKU = sku
		}
		if p.ProductID == "" {
			p.ProductID = productID
		}
		if productID != "" {
			if totals.productIDs[key] == nil {
				totals.productIDs[key] = map[string]bool{}
			}
			totals.productIDs[key][productID] = true
		}
		if !ordersOf[key][order] {
			ordersOf[key][order] = true
			p.Orders++
			if unsettled {
				p.Unsettled++
			}
		}
		disc := itemDisc + extraDisc*share
		ref := refund * share
		if returning {
			ref = math.Max(0, gross-disc) // in return, refund not posted yet (as /finance)
		}
		net := math.Max(0, gross-disc-ref)
		p.Units += units
		p.GrossSales += gross
		p.Discount += disc
		p.Refund += ref
		p.NetSales += net
		p.COGS += cogs
		p.MissingHPP = p.MissingHPP || missing
		f := &p.Fees
		f.Commission += comm * share
		f.Service += svc * share
		f.Transaction += txn * share
		f.Shipping += ship * share
		f.ReturnShipping += ret * share
		f.Processing += proc * share
		f.Tax += tax * share
		f.Affiliate += aff * share
		f.Program += program * share
		f.Voucher += voucher * share
		f.Other += (other - proc - tax - aff - program - voucher) * share
		f.Total += (comm + svc + txn + ship + ret + other) * share
		p.Ads += settlement.AdsCost(ads)
		p.AdsTax += ads * settlement.AdsTaxRate
		if orderNet[order] == nil {
			orderNet[order] = &orderPart{store: store}
			totals.orders++
		}
		orderNet[order].net += net
		orderNet[order].amount += amount
		totals.units += units
		lineFees := (comm + svc + txn + ship + ret + other) * share
		lines = append(lines, linePart{key: key, order: order, day: day, parentSKU: parentSKU, net: net, amount: amount, units: soldUnits(units, returning), ads: settlement.AdsCost(ads), cost: cogs + lineFees + settlement.AdsCost(ads)})
		return nil
	})
	if err != nil {
		return nil, totals, fmt.Errorf("product costs: %w", err)
	}
	for _, o := range orderNet {
		keys := []string{""}
		if o.store != "" {
			keys = append(keys, o.store)
		}
		for _, k := range keys {
			if totals.stores[k] == nil {
				totals.stores[k] = &storeSales{}
			}
			totals.stores[k].orders++
			totals.stores[k].net += o.net
		}
	}
	// Costs per order and the shared ones, as /finance charges each order, split by value.
	// If there are SKU-Induk-scoped rules, precompute each order's matching net/amount per scoped rule.
	var scopedOrderNet [][]float64
	var scopedOrderAmt [][]float64
	var orderIdx map[string]int
	if ov.costs != nil && len(ov.costs.scopedRules) > 0 {
		orderIdx = make(map[string]int, len(orderNet))
		idx := 0
		for oid := range orderNet {
			orderIdx[oid] = idx
			idx++
		}
		scopedOrderNet = make([][]float64, len(ov.costs.scopedRules))
		scopedOrderAmt = make([][]float64, len(ov.costs.scopedRules))
		for ri := range ov.costs.scopedRules {
			scopedOrderNet[ri] = make([]float64, idx)
			scopedOrderAmt[ri] = make([]float64, idx)
		}
		for _, l := range lines {
			o := orderNet[l.order]
			oi := orderIdx[l.order]
			for ri, r := range ov.costs.scopedRules {
				if (r.store == "" || r.store == o.store) && r.parentSKUs[l.parentSKU] {
					scopedOrderNet[ri][oi] += l.net
					scopedOrderAmt[ri][oi] += l.amount
				}
			}
		}
	}
	for _, l := range lines {
		o := orderNet[l.order]
		perOrder, total := ov.costs.ofOrder(o.store, o.net)
		part := 0.0
		if o.net > 0 {
			part = l.net / o.net
		} else if o.amount > 0 {
			part = l.amount / o.amount // nothing sold any more (in return): costs per order stay
		}
		linePerOrder := perOrder * part
		lineFixed := (total - perOrder) * part
		if ov.costs != nil && len(ov.costs.scopedRules) > 0 {
			oi := orderIdx[l.order]
			for ri, r := range ov.costs.scopedRules {
				if (r.store != "" && r.store != o.store) || !r.parentSKUs[l.parentSKU] {
					continue
				}
				sp := 0.0
				if scopedOrderNet[ri][oi] > 0 {
					sp = l.net / scopedOrderNet[ri][oi]
				} else if scopedOrderAmt[ri][oi] > 0 {
					sp = l.amount / scopedOrderAmt[ri][oi]
				}
				linePerOrder += r.perOrder * sp
				lineFixed += r.percentage * l.net
				if r.totalNet > 0 {
					lineFixed += r.shared * l.net / r.totalNet
				}
			}
		}
		byKey[l.key].PerOrder += linePerOrder
		byKey[l.key].Fixed += lineFixed
		d := totals.daily[l.day]
		if d == nil {
			d = &productDay{}
			totals.daily[l.day] = d
		}
		d.net += l.net
		d.cost += l.cost + linePerOrder + lineFixed
		if totals.byKeyDay[l.key] == nil {
			totals.byKeyDay[l.key] = map[string]*productDay{}
		}
		kd := totals.byKeyDay[l.key][l.day]
		if kd == nil {
			kd = &productDay{}
			totals.byKeyDay[l.key][l.day] = kd
		}
		kd.net += l.net
		kd.cost += l.cost + linePerOrder + lineFixed
		kd.units += l.units
		kd.ads += l.ads
	}
	if err := m.productImages(ctx, sc.MerchantID, byKey); err != nil {
		return nil, totals, err
	}
	out := make([]ProductCost, 0, len(byKey))
	for _, p := range byKey {
		r := func(v *float64) { *v = math.Round(*v) }
		for _, v := range []*float64{&p.GrossSales, &p.Discount, &p.Refund, &p.NetSales, &p.COGS, &p.Ads, &p.AdsTax, &p.PerOrder, &p.Fixed,
			&p.Fees.Commission, &p.Fees.Service, &p.Fees.Transaction, &p.Fees.Shipping, &p.Fees.ReturnShipping, &p.Fees.Affiliate,
			&p.Fees.Program, &p.Fees.Processing, &p.Fees.Tax, &p.Fees.Voucher, &p.Fees.Other, &p.Fees.Total} {
			r(v)
		}
		p.Profit = p.NetSales - p.COGS - p.Fees.Total - p.Ads - p.PerOrder - p.Fixed
		if p.NetSales > 0 {
			p.MarginPct = math.Round(p.Profit/p.NetSales*1000) / 10
		}
		p.ProductName = strings.TrimSpace(p.ProductName)
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NetSales > out[j].NetSales })
	return out, totals, nil
}

// productImages sets the image of each product: the catalog's, else a marketplace listing's.
func (m *Module) productImages(ctx context.Context, merchantID string, byKey map[string]*ProductCost) error {
	ids := []string{}
	for _, p := range byKey {
		if p.ProductID != "" {
			ids = append(ids, p.ProductID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := m.pool.Query(ctx, `
		SELECT p.id::text, COALESCE(NULLIF(p.image_url, ''), (SELECT image_url FROM inventory.channel_products cp
		       WHERE cp.merchant_id = $1 AND cp.master_product_id = p.id AND NULLIF(cp.image_url, '') IS NOT NULL LIMIT 1), '')
		FROM inventory.products p WHERE p.merchant_id = $1 AND p.id = ANY($2::uuid[])`, merchantID, ids)
	if err != nil {
		return fmt.Errorf("product images: %w", err)
	}
	images := map[string]string{}
	var id, img string
	if _, err := pgx.ForEachRow(rows, []any{&id, &img}, func() error { images[id] = img; return nil }); err != nil {
		return fmt.Errorf("product images: %w", err)
	}
	for _, p := range byKey {
		p.ImageURL = images[p.ProductID]
	}
	return nil
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// soldUnits is what a line counts toward the price per unit: nothing while it is in
// return, as its sales are taken back already.
func soldUnits(units float64, returning bool) float64 {
	if returning {
		return 0
	}
	return units
}
