package postgres

import (
	"math"
	"strings"
)

// demandPolicy is the Demand settings a reorder point needs (per SKU config,
// else the merchant's defaults).
type demandPolicy struct {
	LeadTimeDays  int
	SafetyMethod  string // FIXED, DAYS_OF_SUPPLY, DEMAND_VARIABILITY, STATISTICAL
	DaysOfSupply  int
	FixedSafety   int
	VariantROP    int // reorder point set on the variant (0 = none)
	VariantSafety int // safety stock set on the variant (0 = none)
}

// reorderPlan is the stock policy of one variant shown on an order line.
type reorderPlan struct {
	DailyDemand  *float64
	SafetyStock  *int
	ReorderPoint *int
	LeadTimeDays int
}

// computeReorderPlan follows the Demand module (Reorder Point = average daily
// demand × lead time + safety stock) using the latest stored forecast. Safety
// stock: FIXED uses the fixed units; the other methods are approximated by
// days of supply (the statistical ones need the demand history, which only
// the Demand report computes). A reorder point set on the variant wins. With
// neither a forecast nor a variant setting there is no plan.
func computeReorderPlan(dailyDemand *float64, p demandPolicy) reorderPlan {
	lt := p.LeadTimeDays
	if lt <= 0 {
		lt = 14
	}
	plan := reorderPlan{LeadTimeDays: lt}
	if dailyDemand == nil && p.VariantROP <= 0 {
		if p.VariantSafety > 0 {
			s := p.VariantSafety
			plan.SafetyStock = &s
		}
		return plan
	}
	rate := 0.0
	if dailyDemand != nil {
		rate = math.Max(0, *dailyDemand)
		plan.DailyDemand = &rate
	}
	safety := 0
	switch strings.ToUpper(strings.TrimSpace(p.SafetyMethod)) {
	case "FIXED":
		safety = max(0, p.FixedSafety)
	default:
		days := p.DaysOfSupply
		if days <= 0 {
			days = 7
		}
		safety = int(math.Ceil(rate * float64(days)))
	}
	safety = max(safety, p.VariantSafety)
	plan.SafetyStock = &safety
	rop := int(math.Ceil(rate*float64(lt))) + safety
	if p.VariantROP > 0 {
		rop = p.VariantROP
	}
	plan.ReorderPoint = &rop
	return plan
}
