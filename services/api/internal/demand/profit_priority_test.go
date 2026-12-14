package demand

import (
	"strings"
	"testing"
)

func fp(v float64) *float64 { return &v }

func TestPriorities(t *testing.T) {
	got := priorities([]*float64{fp(5), fp(800), nil, fp(0), fp(145), fp(50)})
	if want := "LOW HIGH UNKNOWN LOW MEDIUM MEDIUM"; strings.Join(got, " ") != want {
		t.Errorf("priorities = %v, want %s", got, want)
	}
	if got := priorities([]*float64{fp(10)}); got[0] != PriorityHigh {
		t.Errorf("single = %v", got)
	}
	if got := priorities(nil); len(got) != 0 {
		t.Errorf("none = %v", got)
	}
}

func TestProfitImpact(t *testing.T) {
	u := newUnitEconomics(10_000, 5_000, 1_000)
	// 2 per day for 30 days, 10 in stock or on the way: 50 sales missed.
	if v := u.impact(2, 30, 10); v == nil || *v != 50_000 {
		t.Errorf("impact = %v", v)
	}
	if m := u.marginPct(); m == nil || *m != 10.0 {
		t.Errorf("marginPct = %v, want 10.0", m)
	}
	if r := u.returnOnHPPPct(); r == nil || *r != 20.0 {
		t.Errorf("returnOnHPPPct = %v, want 20.0", r)
	}
	if v := u.impact(2, 30, 100); *v != 0 {
		t.Errorf("covered = %v", *v)
	}
	if v := u.impact(2, 30, -5); *v != 60_000 { // oversold stock adds no demand
		t.Errorf("negative position = %v", *v)
	}
	loss := newUnitEconomics(10_000, 5_000, -500)
	if v := loss.impact(2, 30, 0); *v != 0 {
		t.Errorf("loss-making SKU = %v", *v)
	}
	if m := loss.marginPct(); m == nil || *m != -5.0 {
		t.Errorf("loss marginPct = %v, want -5.0", m)
	}
	if r := loss.returnOnHPPPct(); r == nil || *r != -10.0 {
		t.Errorf("loss returnOnHPPPct = %v, want -10.0", r)
	}
	if (unitEconomics{}).impact(2, 30, 0) != nil || (unitEconomics{}).perUnit() != nil || (unitEconomics{}).marginPct() != nil || (unitEconomics{}).returnOnHPPPct() != nil {
		t.Error("a SKU without HPP has an impact or finance ratios")
	}
}

func TestPrioritizeRequests(t *testing.T) {
	item := func(sku string, v *float64) ProcureReplenishmentItem {
		return ProcureReplenishmentItem{SKU: sku, ProfitImpact: v}
	}
	reqs := []ProcureReplenishmentRequest{
		{RequestCode: "none", Items: []ProcureReplenishmentItem{item("x", nil)}},
		{RequestCode: "small", Items: []ProcureReplenishmentItem{item("a", fp(10)), item("b", fp(40))}},
		{RequestCode: "big", Items: []ProcureReplenishmentItem{item("c", nil), item("d", fp(950))}},
	}
	PrioritizeRequests(reqs)
	PrioritizeRequests(reqs) // repeating must not add up
	if reqs[0].RequestCode != "big" || reqs[1].RequestCode != "small" || reqs[2].RequestCode != "none" {
		t.Fatalf("order = %s %s %s", reqs[0].RequestCode, reqs[1].RequestCode, reqs[2].RequestCode)
	}
	b := reqs[0]
	if *b.ProfitImpact != 950 || b.HighPrioritySKUs != 1 || b.UnknownProfitSKUs != 1 || b.ProfitPriority != PriorityHigh || b.Items[0].SKU != "d" || b.Items[1].ProfitPriority != PriorityUnknown {
		t.Errorf("big = %+v", b)
	}
	if reqs[1].Items[0].SKU != "b" || *reqs[1].ProfitImpact != 50 || reqs[2].ProfitPriority != PriorityUnknown || reqs[2].ProfitImpact != nil {
		t.Errorf("small = %+v, none = %+v", reqs[1], reqs[2])
	}

	// The priority a SKU was sent with stays, unless its HPP is gone or was missing.
	sent := item("e", fp(1))
	sent.ProfitPriority = PriorityHigh
	gone := item("f", nil)
	gone.ProfitPriority = PriorityHigh
	filled := item("g", fp(900))
	filled.ProfitPriority = PriorityUnknown
	reqs = []ProcureReplenishmentRequest{{Items: []ProcureReplenishmentItem{sent, gone, filled}}}
	PrioritizeRequests(reqs)
	got := map[string]string{}
	for _, it := range reqs[0].Items {
		got[it.SKU] = it.ProfitPriority
	}
	if got["e"] != PriorityHigh || got["f"] != PriorityUnknown || got["g"] != PriorityHigh || reqs[0].HighPrioritySKUs != 2 {
		t.Errorf("sent priorities = %v", got)
	}
}
