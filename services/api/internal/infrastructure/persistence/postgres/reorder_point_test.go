package postgres

import "testing"

func TestComputeReorderPlan(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	// 2 units/day, 45 days lead time, 5 days of supply safety: 10 + 90 = 100.
	p := computeReorderPlan(f(2), demandPolicy{LeadTimeDays: 45, SafetyMethod: "STATISTICAL", DaysOfSupply: 5})
	if p.ReorderPoint == nil || *p.ReorderPoint != 100 || *p.SafetyStock != 10 || p.LeadTimeDays != 45 || *p.DailyDemand != 2 {
		t.Fatalf("days of supply plan = %+v", p)
	}
	// FIXED safety; fractional demand rounds up.
	p = computeReorderPlan(f(0.3), demandPolicy{LeadTimeDays: 10, SafetyMethod: "FIXED", FixedSafety: 4})
	if *p.SafetyStock != 4 || *p.ReorderPoint != 7 {
		t.Fatalf("fixed plan = %+v", p)
	}
	// A variant's own reorder point and a higher safety stock win.
	p = computeReorderPlan(f(1), demandPolicy{LeadTimeDays: 10, DaysOfSupply: 2, VariantROP: 50, VariantSafety: 8})
	if *p.ReorderPoint != 50 || *p.SafetyStock != 8 {
		t.Fatalf("variant override = %+v", p)
	}
	// No forecast and no settings: no plan; lead time falls back to 14.
	p = computeReorderPlan(nil, demandPolicy{})
	if p.ReorderPoint != nil || p.SafetyStock != nil || p.DailyDemand != nil || p.LeadTimeDays != 14 {
		t.Fatalf("empty plan = %+v", p)
	}
	// No demand (rate 0) still gives a plan: only the safety stock.
	p = computeReorderPlan(f(0), demandPolicy{LeadTimeDays: 30, DaysOfSupply: 5})
	if *p.ReorderPoint != 0 || *p.SafetyStock != 0 {
		t.Fatalf("zero demand plan = %+v", p)
	}
}
