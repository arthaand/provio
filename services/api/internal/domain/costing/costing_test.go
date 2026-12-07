package costing

import "testing"

func TestLandedUnitCost(t *testing.T) {
	// PO: 10 × 10.000 + 10 × 30.000 = 400.000; discount 40.000 (10%),
	// tax 11% of 360.000 = 39.600, shipping 20.000.
	s := DefaultSettings()
	if got := LandedUnitCost(10000, 400000, 40000, 39600, 20000, s); got != 10490 {
		t.Fatalf("landed with tax and shipping = %v, want 10490", got) // 10.000 − 1.000 + 990 + 500
	}
	s.IncludeTax, s.IncludeShipping = false, false
	if got := LandedUnitCost(30000, 400000, 40000, 39600, 20000, s); got != 27000 {
		t.Fatalf("landed net of discount only = %v, want 27000", got)
	}
	if got := LandedUnitCost(0, 400000, 0, 0, 0, s); got != 0 {
		t.Fatalf("free item = %v", got)
	}
}

func TestNextCost(t *testing.T) {
	// 10 units at 10.000 in stock, 30 arrive at 12.000 → (100.000 + 360.000) / 40 = 11.500.
	if got, ok := NextCost(Average, 10, 10000, 30, 12000); !ok || got != 11500 {
		t.Fatalf("average = %v %v, want 11500", got, ok)
	}
	// No valued stock: the receipt sets the cost.
	if got, _ := NextCost(Average, 0, 10000, 5, 9000); got != 9000 {
		t.Fatalf("average from empty stock = %v", got)
	}
	if got, _ := NextCost(Average, 20, 0, 5, 9000); got != 9000 {
		t.Fatalf("average without a previous cost = %v", got)
	}
	if got, ok := NextCost(LastPurchase, 10, 10000, 1, 12500); !ok || got != 12500 {
		t.Fatalf("last purchase = %v", got)
	}
	if got, ok := NextCost(Manual, 10, 10000, 5, 12500); ok || got != 10000 {
		t.Fatalf("manual must not change: %v %v", got, ok)
	}
	if _, ok := NextCost(Average, 10, 11500, 0, 12000); ok {
		t.Fatal("nothing received must not change the cost")
	}
}
