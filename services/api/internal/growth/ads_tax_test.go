package growth

import (
	"math"
	"testing"
)

// A campaign that sells exactly at break-even earns nothing once PPN on the ads is paid.
func TestBreakEvenIncludesAdsTax(t *testing.T) {
	if got := breakEvenROAS(0.20); got != 5.55 {
		t.Fatalf("break-even at 20%% margin = %v, want 5.55", got)
	}
	var u UnifiedIntelligenceContext
	u.Procure.Meta.Available = true
	u.Insight.SellingPrice, u.Insight.ContributionMarginPct = 100000, 20
	if got := estimateProfit(u, 100000, 100000*breakEvenROAS(0.20)); math.Abs(got) > 0.01 {
		t.Fatalf("profit at break-even = %v, want 0", got)
	}
	if got := estimateProfit(u, 100000, 500000); math.Abs(got+11000) > 0.01 {
		t.Fatalf("profit at ROAS 5 = %v, want -11000", got)
	}
}
