// Package costing holds the rules that determine HPP (harga pokok, unit cost)
// of a SKU from purchases. It has no I/O.
//
//	landed unit cost = unit price − share of the PO discount
//	                   + share of the PO tax      (when tax is part of HPP)
//	                   + share of the PO shipping (when shipping is part of HPP)
//
// Shares are allocated by line value (qty × unit price / PO subtotal).
//
// Methods applied when goods are received:
//
//	AVERAGE        moving weighted average:
//	               (stock before × HPP before + qty received × landed) / (stock before + qty)
//	LAST_PURCHASE  HPP = landed cost of the latest receipt
//	MANUAL         receipts never change HPP; it is set by hand or by import
package costing

import "math"

type Method string

const (
	Average      Method = "AVERAGE"
	LastPurchase Method = "LAST_PURCHASE"
	Manual       Method = "MANUAL"
)

func ValidMethod(m Method) bool { return m == Average || m == LastPurchase || m == Manual }

// Settings is how a merchant determines HPP.
type Settings struct {
	Method          Method `json:"method"`
	IncludeTax      bool   `json:"include_tax"`
	IncludeShipping bool   `json:"include_shipping"`
}

// DefaultSettings: moving average, with tax and shipping in HPP (the usual
// case for a seller that cannot credit input VAT).
func DefaultSettings() Settings {
	return Settings{Method: Average, IncludeTax: true, IncludeShipping: true}
}

// Round rounds money to 2 decimals.
func Round(v float64) float64 { return math.Round(v*100) / 100 }

// LandedUnitCost is the cost of one unit of a PO line once the PO-level
// discount, tax and shipping are allocated by line value.
func LandedUnitCost(unitPrice, poSubtotal, poDiscount, poTax, poShipping float64, s Settings) float64 {
	if unitPrice <= 0 {
		return 0
	}
	if poSubtotal <= 0 {
		return Round(unitPrice)
	}
	share := unitPrice / poSubtotal // this unit's share of the PO value
	cost := unitPrice - poDiscount*share
	if s.IncludeTax {
		cost += poTax * share
	}
	if s.IncludeShipping {
		cost += poShipping * share
	}
	return Round(math.Max(0, cost))
}

// NextCost returns the HPP after qty units arrive at the landed cost, and
// whether the method changes it. stockBefore is the on-hand quantity of the
// SKU (all warehouses) before the receipt; oldCost 0 means unknown.
func NextCost(m Method, stockBefore int, oldCost float64, qty int, landed float64) (float64, bool) {
	if qty <= 0 || landed <= 0 {
		return oldCost, false
	}
	var next float64
	switch m {
	case LastPurchase:
		next = landed
	case Average:
		if stockBefore <= 0 || oldCost <= 0 {
			// No valued stock to average with: the receipt sets the cost.
			next = landed
		} else {
			next = (float64(stockBefore)*oldCost + float64(qty)*landed) / float64(stockBefore+qty)
		}
	default:
		return oldCost, false
	}
	next = Round(next)
	return next, math.Abs(next-oldCost) >= 0.005
}

// EventCostChanged is published (outbox, migration 0086) when a variant's cost
// price changes. Payload: variant_id, old_cost, new_cost, source,
// reference_type, reference_id.
const EventCostChanged = "CostChanged"

// EventPurchaseCostChanged is published (migration 0088), once per purchase
// order and transaction, when a line's unit cost or variant, or the order's
// status or date, changes. The latest purchase cost is the HPP of variants
// without a cost price.
const EventPurchaseCostChanged = "PurchaseCostChanged"
