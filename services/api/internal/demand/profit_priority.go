package demand

import (
	"context"
	"fmt"
	"math"
	"sort"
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

// unitEconomics is what one unit of a variant earns; known only with a price
// and an HPP.
type unitEconomics struct {
	profit float64
	known  bool
}

func (u unitEconomics) perUnit() *float64 {
	if !u.known {
		return nil
	}
	v := math.Round(u.profit)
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

// loadUnitEconomics returns the profit per unit of the merchant's variants.
// HPP falls back like Finance: product master, last purchase, Insight.
func (m *Module) loadUnitEconomics(ctx context.Context, merchantID string) (map[string]unitEconomics, error) {
	rows, err := m.pool.Query(ctx, `
		WITH lines AS (
			SELECT oi.order_id, oi.variant_id, oi.quantity, oi.quantity * oi.deal_price AS amount
			FROM sentrix.order_items oi
			JOIN sentrix.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			WHERE oi.merchant_id = $1 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= now() - interval '90 days'
		), price AS (
			SELECT variant_id, SUM(amount) / NULLIF(SUM(quantity), 0) AS unit_price FROM lines WHERE variant_id IS NOT NULL GROUP BY variant_id
		), fee AS (
			-- Settled orders only: fees of the others may still be missing.
			SELECT COALESCE(SUM(f.commission_fee + f.service_fee + f.seller_transaction_fee + f.other_charges) / NULLIF(SUM(l.amount), 0), 0) AS rate
			FROM (SELECT order_id, SUM(amount) AS amount FROM lines GROUP BY order_id) l
			JOIN sentrix.marketplace_fee_details f ON f.order_id = l.order_id AND f.merchant_id = $1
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
		FROM sentrix.product_variants v CROSS JOIN fee
		LEFT JOIN price ON price.variant_id = v.id
		LEFT JOIN po ON po.variant_id = v.id
		LEFT JOIN known ON known.variant_id = v.id
		WHERE v.merchant_id = $1`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("unit economics: %w", err)
	}
	defer rows.Close()
	out := map[string]unitEconomics{}
	for rows.Next() {
		var id string
		var price, cost, feeRate float64
		if err := rows.Scan(&id, &price, &cost, &feeRate); err != nil {
			return nil, fmt.Errorf("unit economics: %w", err)
		}
		if price > 0 && cost > 0 {
			out[id] = unitEconomics{profit: price*(1-feeRate) - cost, known: true}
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
