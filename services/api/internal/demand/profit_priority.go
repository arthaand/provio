package demand

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"sentrix/api/internal/domain/settlement"
)

// Replenishment priority by profit impact: the gross profit of the sales that
// would be missed within the forecast horizon when nothing is ordered.
//
//	impact = profit per unit × max(0, daily demand × horizon − available − incoming)
//
// Profit per unit is the average selling price of the last 90 days minus HPP
// and the average marketplace fee, before ads and operating costs.
const (
	PriorityHigh    = "HIGH"    // together the first 80% of the total impact
	PriorityMedium  = "MEDIUM"  // the next 15%
	PriorityLow     = "LOW"     // the rest, and SKUs without profit at risk
	PriorityUnknown = "UNKNOWN" // HPP or selling price is missing
)

// unitEconomics is what one unit of a variant earns, built like PROViO Finance:
// net sales less HPP, actual marketplace deductions, product ads with 11% PPN,
// and Cost Management (per-order, percentage, and shared fixed costs / posted
// expenses). Margin and Return on HPP are reported whenever HPP and net sales
// are known.
type unitEconomics struct {
	profit      float64
	netSales    float64
	cost        float64
	margin      *float64
	returnOnHPP *float64
	known       bool
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func newUnitEconomics(netSales, cost, profit float64) unitEconomics {
	if !(netSales > 0 && cost > 0) {
		return unitEconomics{}
	}
	m := round1((profit / netSales) * 100)
	r := round1((profit / cost) * 100)
	return unitEconomics{
		profit:      profit,
		netSales:    netSales,
		cost:        cost,
		margin:      &m,
		returnOnHPP: &r,
		known:       true,
	}
}

func (u unitEconomics) perUnit() *float64 {
	if !u.known {
		return nil
	}
	v := math.Round(u.profit)
	return &v
}

func (u unitEconomics) marginPct() *float64 {
	if !u.known {
		return nil
	}
	if u.margin != nil {
		v := *u.margin
		return &v
	}
	if !(u.netSales > 0) {
		return nil
	}
	v := round1((u.profit / u.netSales) * 100)
	return &v
}

func (u unitEconomics) returnOnHPPPct() *float64 {
	if !u.known {
		return nil
	}
	if u.returnOnHPP != nil {
		v := *u.returnOnHPP
		return &v
	}
	if !(u.cost > 0) {
		return nil
	}
	v := round1((u.profit / u.cost) * 100)
	return &v
}

func (u unitEconomics) impact(dailyDemand float64, horizonDays, position int) *float64 {
	if !u.known {
		return nil
	}
	missed := math.Max(0, dailyDemand*float64(horizonDays)-math.Max(0, float64(position)))
	v := math.Round(missed * math.Max(0, u.profit))
	return &v
}

// loadUnitEconomics returns the Finance-consistent profit per unit, net margin %,
// and Return on HPP % of the merchant's variants over [from, to].
//
// For variants sold in the period, profit follows PROViO Finance (product_costs.go):
//
//	net_sales − HPP (kept units) − marketplace deductions − product ads (incl. 11% PPN)
//	          − Cost Management (per-order, percentage, and shared fixed / posted expenses)
//	margin_pct = profit ÷ net_sales × 100
//	return_on_hpp_pct = profit ÷ HPP × 100
//
// Variants with no orders in the period fall back to their 90-day / catalog selling
// price, HPP (product master → last purchase order → Insight), and the store's
// observed fee + operating cost rates so out-of-stock SKUs still rank accurately.
func (m *Module) loadUnitEconomics(ctx context.Context, merchantID string, from, to time.Time, storeID string) (map[string]unitEconomics, error) {
	wib := time.FixedZone("WIB", 7*3600)
	if from.IsZero() || to.IsZero() || to.Before(from) {
		now := time.Now().In(wib)
		to = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		from = to.AddDate(0, 0, -29)
	}
	days := int(to.Sub(from)/(24*time.Hour)) + 1
	if days < 1 {
		days = 1
	}
	fromWIB := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, wib)
	toExclWIB := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, 1)
	fromDateStr := from.Format("2006-01-02")
	toDateStr := to.Format("2006-01-02")
	storeUUID := m.resolveStoreFilterUUID(ctx, merchantID, storeID)
	filterStore := storeUUID != ""

	// 1. Load Cost Management rules (finance.costs) & posted expenses (finance.expense_entries),
	//    matching services/api/internal/finance/cost_base.go.
	type storeRule struct {
		perOrder   float64
		percentage float64
		shared     float64
	}
	rules := map[string]*storeRule{}
	ruleOf := func(st string) *storeRule {
		if rules[st] == nil {
			rules[st] = &storeRule{}
		}
		return rules[st]
	}
	if costRows, err := m.pool.Query(ctx, `
		SELECT ct.code, COALESCE(c.value, 0)::float8, COALESCE(c.value_type, 'amount'), COALESCE(c.seller_store_id::text, '')
		FROM finance.costs c
		JOIN finance.calculation_types ct ON ct.id = c.calculation_type_id
		WHERE c.merchant_id = $1 AND c.is_active = true
		  AND (NOT $2::bool OR c.seller_store_id IS NULL OR c.seller_store_id = NULLIF($3, '')::uuid)`,
		merchantID, filterStore, storeUUID); err == nil {
		for costRows.Next() {
			var code, valType, st string
			var val float64
			if costRows.Scan(&code, &val, &valType, &st) == nil {
				r := ruleOf(st)
				switch {
				case strings.EqualFold(valType, "percentage") || code == "TOTAL_REVENUE":
					rate := val
					if rate > 1 {
						rate /= 100.0
					}
					r.percentage += rate
				case code == "PER_ORDER":
					r.perOrder += val
				default:
					r.shared += (val / 30.0) * float64(days)
				}
			}
		}
		costRows.Close()
	}
	if expRows, err := m.pool.Query(ctx, `
		SELECT COALESCE(e.seller_store_id::text, ''), COALESCE(SUM(e.amount), 0)::float8
		FROM finance.expense_entries e
		WHERE e.merchant_id = $1 AND e.status = 'POSTED'
		  AND e.entry_date >= $2::date AND e.entry_date <= $3::date
		  AND (NOT $4::bool OR e.seller_store_id = NULLIF($5, '')::uuid)
		GROUP BY e.seller_store_id`,
		merchantID, fromDateStr, toDateStr, filterStore, storeUUID); err == nil {
		for expRows.Next() {
			var st string
			var amt float64
			if expRows.Scan(&st, &amt) == nil {
				ruleOf(st).shared += amt
			}
		}
		expRows.Close()
	}

	// 2. Load actual order lines, marketplace deductions, HPP of kept units, and
	//    product-day Shopee Ads spend (with 11% PPN), matching finance/product_costs.go.
	const unitCostJoinsSQL = `
		LEFT JOIN LATERAL (
			SELECT v.id, v.product_id, v.sku, v.cost_price
			FROM inventory.product_variants v
			WHERE v.merchant_id = $1
			  AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
			LIMIT 1
		) pv ON true
		LEFT JOIN LATERAL (
			SELECT poi.unit_cost
			FROM procure.purchase_order_items poi
			WHERE poi.merchant_id = $1 AND poi.variant_id = pv.id AND poi.unit_cost > 0
			ORDER BY poi.created_at DESC
			LIMIT 1
		) po_cost ON COALESCE(pv.cost_price, 0) = 0
		LEFT JOIN LATERAL (
			SELECT pc_row.cogs
			FROM insight.product_cost pc_row
			WHERE pc_row.merchant_id = $1
			  AND (pc_row.variant_id = pv.id OR pc_row.variation_sku = oi.internal_sku)
			  AND pc_row.cogs > 0
			LIMIT 1
		) pc ON COALESCE(pv.cost_price, 0) = 0 AND po_cost.unit_cost IS NULL
		CROSS JOIN LATERAL (
			SELECT COALESCE(NULLIF(pv.cost_price, 0), po_cost.unit_cost, pc.cogs, 0)::float8 AS cost
		) unit_hpp`

	lineRows, err := m.pool.Query(ctx, `
		WITH lines AS MATERIALIZED (
			SELECT o.id AS order_id, o.channel_account_id AS account, (o.order_date AT TIME ZONE 'Asia/Jakarta')::date AS day, oi.product_id AS product,
			       SUM(oi.quantity * COALESCE(oi.deal_price, 0)) AS amount
			FROM inventory.orders o
			JOIN inventory.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1 AND o.order_date >= $2 AND o.order_date < $3
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.channel_account_id IS NOT NULL AND oi.product_id IS NOT NULL
			  AND (NOT $4::bool OR o.seller_store_id = NULLIF($5, '')::uuid)
			GROUP BY 1, 2, 3, 4
		), spent AS MATERIALIZED (
			SELECT a.channel_account_id AS account, a.date AS day, cp.master_product_id AS product, SUM(a.expense) AS expense
			FROM insight.shopee_ads_campaign_daily a
			JOIN insight.shopee_ads_campaigns c ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
			JOIN LATERAL (
				SELECT master_product_id FROM inventory.channel_products
				WHERE merchant_id = a.merchant_id AND channel_account_id = a.channel_account_id AND external_product_id = c.item_ids[1]::text LIMIT 1
			) cp ON cp.master_product_id IS NOT NULL
			WHERE a.merchant_id = $1
			  AND a.date >= $6::date AND a.date <= $7::date
			  AND a.expense > 0
			GROUP BY 1, 2, 3
		), product_days AS (
			SELECT l.account, l.day, l.product, SUM(l.amount) AS sold, s.expense
			FROM lines l JOIN spent s USING (account, day, product)
			GROUP BY l.account, l.day, l.product, s.expense HAVING SUM(l.amount) > 0
		), order_lines AS (
			SELECT o.id AS order_id, o.order_status AS status, COALESCE(o.seller_store_id::text, '') AS store, o.channel_account_id AS account,
			       (o.order_date AT TIME ZONE 'Asia/Jakarta')::date AS day, COALESCE(oi.product_id, pv.product_id) AS product,
			       COALESCE(pv.id::text, '') AS variant_id,
			       oi.quantity::float8 AS units,
			       (`+settlement.KeptUnitsSQL+`)::float8 AS kept_units,
			       (oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0))::float8 AS gross,
			       (oi.quantity * COALESCE(oi.deal_price, 0))::float8 AS amount,
			       COALESCE(oi.seller_discount, 0)::float8 AS item_disc,
			       (`+settlement.KeptUnitsSQL+` * unit_hpp.cost)::float8 AS cogs,
			       unit_hpp.cost AS unit_cost
			FROM inventory.orders o
			JOIN inventory.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id`+unitCostJoinsSQL+`
			WHERE o.merchant_id = $1 AND o.order_date >= $2 AND o.order_date < $3
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (NOT $4::bool OR o.seller_store_id = NULLIF($5, '')::uuid)
		), shares AS (
			SELECT l.*,
			       SUM(l.amount) OVER (PARTITION BY l.order_id) AS order_amount,
			       SUM(l.item_disc) OVER (PARTITION BY l.order_id) AS order_item_disc
			FROM order_lines l
		)
		SELECT s.order_id::text, s.store, s.variant_id, s.units, s.kept_units, s.gross, s.amount, s.item_disc, s.cogs, s.unit_cost,
		       CASE WHEN s.order_amount > 0 THEN s.amount / s.order_amount ELSE 0 END AS share,
		       (COALESCE(mfd.commission_fee, 0) + COALESCE(mfd.service_fee, 0) + COALESCE(mfd.seller_transaction_fee, 0)
		        + `+settlement.SellerShippingSQL+` + COALESCE(mfd.reverse_shipping_fee, 0) + COALESCE(mfd.other_charges, 0))::float8 AS order_fees,
		       GREATEST(0, COALESCE(mfd.seller_discount, 0) - s.order_item_disc)::float8 AS extra_disc,
		       COALESCE(mfd.refund_amount, 0)::float8 AS refund_amt,
		       (s.status = 'TO_RETURN' AND COALESCE(mfd.refund_amount, 0) = 0) AS returning,
		       COALESCE(pd.expense * s.amount / NULLIF(pd.sold, 0), 0)::float8 AS ads_raw
		FROM shares s
		LEFT JOIN inventory.marketplace_fee_details mfd ON mfd.order_id = s.order_id AND mfd.merchant_id = $1
		LEFT JOIN product_days pd ON pd.account = s.account AND pd.day = s.day AND pd.product = s.product`,
		merchantID, fromWIB, toExclWIB, filterStore, storeUUID, fromDateStr, toDateStr)
	if err != nil {
		return nil, fmt.Errorf("finance unit economics: %w", err)
	}

	type orderAgg struct {
		store       string
		net, amount float64
	}
	type variantAgg struct {
		net, cogs, fees, ads, ops float64
		keptUnits                 float64
		hasHPP                    bool
	}
	type lineEntry struct {
		orderID, variantID string
		net, amount        float64
	}

	orders := map[string]*orderAgg{}
	variants := map[string]*variantAgg{}
	var lines []lineEntry
	var totalNet, totalFees, totalOps float64

	for lineRows.Next() {
		var (
			orderID, store, variantID                              string
			units, keptUnits, gross, amount, itemDisc, cogs, uCost float64
			share, orderFees, extraDisc, refundAmt, adsRaw         float64
			returning                                              bool
		)
		if err := lineRows.Scan(
			&orderID, &store, &variantID, &units, &keptUnits, &gross, &amount, &itemDisc, &cogs, &uCost,
			&share, &orderFees, &extraDisc, &refundAmt, &returning, &adsRaw,
		); err != nil {
			lineRows.Close()
			return nil, fmt.Errorf("finance unit economics scan: %w", err)
		}
		disc := itemDisc + extraDisc*share
		ref := refundAmt * share
		if returning {
			ref = math.Max(0, gross-disc)
			keptUnits = 0
		}
		net := math.Max(0, gross-disc-ref)
		fees := orderFees * share
		ads := settlement.AdsCost(adsRaw)

		oa := orders[orderID]
		if oa == nil {
			oa = &orderAgg{store: store}
			orders[orderID] = oa
		}
		oa.net += net
		oa.amount += amount
		totalNet += net
		totalFees += fees

		if variantID != "" {
			va := variants[variantID]
			if va == nil {
				va = &variantAgg{}
				variants[variantID] = va
			}
			va.net += net
			va.cogs += cogs
			va.fees += fees
			va.ads += ads
			va.keptUnits += keptUnits
			if uCost > 0 {
				va.hasHPP = true
			}
			lines = append(lines, lineEntry{orderID: orderID, variantID: variantID, net: net, amount: amount})
		}
	}
	lineRows.Close()

	storeNet := map[string]float64{}
	for _, oa := range orders {
		storeNet[""] += oa.net
		if oa.store != "" {
			storeNet[oa.store] += oa.net
		}
	}
	orderCost := func(store string, net float64) float64 {
		var total float64
		keys := []string{""}
		if store != "" {
			keys = append(keys, store)
		}
		for _, k := range keys {
			r := rules[k]
			if r == nil {
				continue
			}
			total += r.perOrder + r.percentage*net
			if all := storeNet[k]; all > 0 {
				total += r.shared * net / all
			}
		}
		return total
	}
	for _, l := range lines {
		oa := orders[l.orderID]
		oc := orderCost(oa.store, oa.net)
		part := 0.0
		if oa.net > 0 {
			part = l.net / oa.net
		} else if oa.amount > 0 {
			part = l.amount / oa.amount
		}
		opShare := oc * part
		variants[l.variantID].ops += opShare
		totalOps += opShare
	}

	out := map[string]unitEconomics{}
	for vid, va := range variants {
		if !va.hasHPP || !(va.net > 0 && va.cogs > 0 && va.keptUnits > 0) {
			continue
		}
		net := math.Round(va.net)
		cogs := math.Round(va.cogs)
		profit := net - cogs - math.Round(va.fees) - math.Round(va.ads) - math.Round(va.ops)
		if !(net > 0 && cogs > 0) {
			continue
		}
		mPct := round1((profit / net) * 100)
		rPct := round1((profit / cogs) * 100)
		out[vid] = unitEconomics{
			profit:      profit / va.keptUnits,
			netSales:    net / va.keptUnits,
			cost:        cogs / va.keptUnits,
			margin:      &mPct,
			returnOnHPP: &rPct,
			known:       true,
		}
	}

	// 3. Fallback for variants with no settled kept sales in [from, to] (e.g. out-of-stock SKUs):
	//    use 90-day deal price or catalog selling_price, HPP fallback chain, and the store's
	//    observed fee + Cost Management share of net sales.
	fallbackDeductionRate := 0.0
	if totalNet > 0 {
		fallbackDeductionRate = math.Min(0.95, math.Max(0, (totalFees+totalOps)/totalNet))
	}
	rows, err := m.pool.Query(ctx, `
		WITH lines AS (
			SELECT oi.order_id, oi.variant_id, oi.quantity, oi.quantity * oi.deal_price AS amount
			FROM inventory.order_items oi
			JOIN inventory.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			WHERE oi.merchant_id = $1 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= now() - interval '90 days'
		), price AS (
			SELECT variant_id, SUM(amount) / NULLIF(SUM(quantity), 0) AS unit_price FROM lines WHERE variant_id IS NOT NULL GROUP BY variant_id
		), fee AS (
			SELECT COALESCE(SUM(f.commission_fee + f.service_fee + f.seller_transaction_fee + f.other_charges) / NULLIF(SUM(l.amount), 0), 0) AS rate
			FROM (SELECT order_id, SUM(amount) AS amount FROM lines GROUP BY order_id) l
			JOIN inventory.marketplace_fee_details f ON f.order_id = l.order_id AND f.merchant_id = $1
			WHERE f.verification_status = 'CONFIRMED' AND f.escrow_amount > 0
		), po AS (
			SELECT DISTINCT ON (variant_id) variant_id, unit_cost FROM procure.purchase_order_items
			WHERE merchant_id = $1 AND unit_cost > 0 ORDER BY variant_id, created_at DESC
		), known AS (
			SELECT variant_id, MAX(cogs) AS cogs FROM insight.product_cost WHERE merchant_id = $1 AND variant_id IS NOT NULL AND cogs > 0 GROUP BY variant_id
		)
		SELECT v.id::text,
		       COALESCE(NULLIF(price.unit_price, 0), v.selling_price, 0)::float8,
		       COALESCE(NULLIF(v.cost_price, 0), po.unit_cost, known.cogs, 0)::float8,
		       fee.rate::float8
		FROM inventory.product_variants v CROSS JOIN fee
		LEFT JOIN price ON price.variant_id = v.id
		LEFT JOIN po ON po.variant_id = v.id
		LEFT JOIN known ON known.variant_id = v.id
		WHERE v.merchant_id = $1`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("unit economics fallback: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var price, cost, feeRate float64
		if err := rows.Scan(&id, &price, &cost, &feeRate); err != nil {
			return nil, fmt.Errorf("unit economics fallback: %w", err)
		}
		if _, ok := out[id]; ok {
			continue
		}
		if price > 0 && cost > 0 {
			rate := fallbackDeductionRate
			if rate == 0 {
				rate = feeRate
			}
			out[id] = newUnitEconomics(price, cost, price*(1-rate)-cost)
		}
	}
	return out, rows.Err()
}

// priorities ranks impacts against their total: whoever is needed to reach 80%
// of it is HIGH, up to 95% MEDIUM, the rest LOW; nil is UNKNOWN.
func priorities(impacts []*float64) []string {
	out := make([]string, len(impacts))
	var order []int
	var total float64
	for i, v := range impacts {
		switch {
		case v == nil:
			out[i] = PriorityUnknown
		case *v <= 0:
			out[i] = PriorityLow
		default:
			order = append(order, i)
			total += *v
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return *impacts[order[a]] > *impacts[order[b]] })
	var before float64
	for _, i := range order {
		switch {
		case before < total*0.80:
			out[i] = PriorityHigh
		case before < total*0.95:
			out[i] = PriorityMedium
		default:
			out[i] = PriorityLow
		}
		before += *impacts[i]
	}
	return out
}

// prioritizeSKUs sets the profit figures of the SKUs and the priority of those
// that need replenishment.
func prioritizeSKUs(skus []SKUDemandProfile, economics map[string]unitEconomics) {
	var needed []int
	var impacts []*float64
	for i := range skus {
		s := &skus[i]
		u := economics[s.VariantID]
		s.UnitProfit = u.perUnit()
		s.MarginPct = u.marginPct()
		s.ReturnOnHPPPct = u.returnOnHPPPct()
		if !s.ReplenishmentNeeded {
			continue
		}
		s.ProfitImpact = u.impact(s.ForecastDailyDemand, s.ForecastHorizonDays, s.ProjectedInvPosition)
		needed, impacts = append(needed, i), append(impacts, s.ProfitImpact)
	}
	for n, p := range priorities(impacts) {
		skus[needed[n]].ProfitPriority = p
	}
}

// PrioritizeRequests orders the requests and their SKUs by profit impact, the
// highest first. A SKU keeps the priority it was sent with, so it reads the same
// as on the Reorder Point page; older ones are ranked within the list. A request
// has the priority of its most important SKU. Call it again after leaving out
// items or requests.
func PrioritizeRequests(requests []ProcureReplenishmentRequest) {
	var all []*ProcureReplenishmentItem
	var impacts []*float64
	for r := range requests {
		req := &requests[r]
		req.Items = append([]ProcureReplenishmentItem{}, req.Items...)
		for i := range req.Items {
			all, impacts = append(all, &req.Items[i]), append(impacts, req.Items[i].ProfitImpact)
		}
	}
	for n, p := range priorities(impacts) {
		// UNKNOWN follows the HPP as it is now, not as it was when sent.
		if sent := all[n].ProfitPriority; sent == "" || sent == PriorityUnknown || p == PriorityUnknown {
			all[n].ProfitPriority = p
		}
	}
	for r := range requests {
		req := &requests[r]
		req.ProfitImpact, req.HighPrioritySKUs, req.UnknownProfitSKUs = nil, 0, 0
		req.ProfitPriority = PriorityUnknown
		for _, it := range req.Items {
			if priorityRank[it.ProfitPriority] > priorityRank[req.ProfitPriority] {
				req.ProfitPriority = it.ProfitPriority
			}
			if it.ProfitImpact == nil {
				req.UnknownProfitSKUs++
				continue
			}
			if req.ProfitImpact == nil {
				req.ProfitImpact = new(float64)
			}
			*req.ProfitImpact += *it.ProfitImpact
			if it.ProfitPriority == PriorityHigh {
				req.HighPrioritySKUs++
			}
		}
		sort.SliceStable(req.Items, func(a, b int) bool { return impactAbove(req.Items[a].ProfitImpact, req.Items[b].ProfitImpact) })
	}
	sort.SliceStable(requests, func(a, b int) bool { return impactAbove(requests[a].ProfitImpact, requests[b].ProfitImpact) })
}

var priorityRank = map[string]int{PriorityUnknown: 0, PriorityLow: 1, PriorityMedium: 2, PriorityHigh: 3}

// impactAbove orders by impact, unknown ones last.
func impactAbove(a, b *float64) bool {
	if a == nil || b == nil {
		return a != nil
	}
	return *a > *b
}
