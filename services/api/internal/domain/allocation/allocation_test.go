package allocation

import (
	"errors"
	"testing"
)

func intPtr(v int) *int { return &v }

// Contoh dari spesifikasi: fisik 100, direservasi 10, safety 5 => tersedia 85.
var specSnapshot = Snapshot{Physical: 100, Reserved: 10, SafetyStock: 5}

func TestAllocatable(t *testing.T) {
	got, err := specSnapshot.Allocatable()
	if err != nil || got != 85 {
		t.Fatalf("Allocatable() = %d, %v; want 85, nil", got, err)
	}

	got, err = Snapshot{Physical: 5, Reserved: 10}.Allocatable()
	if err != nil || got != 0 {
		t.Fatalf("negative availability should floor to 0, got %d, %v", got, err)
	}

	if _, err := (Snapshot{Physical: -1}).Allocatable(); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("negative physical: want ErrInvalidSnapshot, got %v", err)
	}
}

func TestComputeFixedMatchesSpecExample(t *testing.T) {
	res, err := Compute(specSnapshot, []Rule{
		{Channel: "LOOPA", Mode: ModeFixed, Value: 50},
		{Channel: "SHOPEE", Mode: ModeFixed, Value: 35},
	})
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if res.Allocations["LOOPA"] != 50 || res.Allocations["SHOPEE"] != 35 {
		t.Errorf("allocations = %v", res.Allocations)
	}
	if res.Total != 85 || res.Unallocated != 0 {
		t.Errorf("total=%d unallocated=%d, want 85/0", res.Total, res.Unallocated)
	}
}

func TestComputePercentUsesFloor(t *testing.T) {
	res, err := Compute(specSnapshot, []Rule{
		{Channel: "LOOPA", Mode: ModePercent, Value: 60},  // 85*60/100 = 51
		{Channel: "SHOPEE", Mode: ModePercent, Value: 40}, // 85*40/100 = 34
	})
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if res.Allocations["LOOPA"] != 51 || res.Allocations["SHOPEE"] != 34 {
		t.Errorf("allocations = %v, want LOOPA=51 SHOPEE=34", res.Allocations)
	}
	if res.Unallocated != 0 {
		t.Errorf("unallocated = %d, want 0", res.Unallocated)
	}
}

func TestComputeMaxCapLeavesRemainder(t *testing.T) {
	res, err := Compute(specSnapshot, []Rule{
		{Channel: "LOOPA", Mode: ModePercent, Value: 50, Max: intPtr(20)},
		{Channel: "SHOPEE", Mode: ModeFixed, Value: 30},
	})
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if res.Allocations["LOOPA"] != 20 {
		t.Errorf("LOOPA = %d, want 20 (capped)", res.Allocations["LOOPA"])
	}
	if res.Unallocated != 35 {
		t.Errorf("unallocated = %d, want 35", res.Unallocated)
	}
}

func TestComputeRejectsOverAllocation(t *testing.T) {
	_, err := Compute(specSnapshot, []Rule{
		{Channel: "LOOPA", Mode: ModeFixed, Value: 50},
		{Channel: "SHOPEE", Mode: ModeFixed, Value: 40},
	})
	if !errors.Is(err, ErrOverAllocation) {
		t.Fatalf("want ErrOverAllocation, got %v", err)
	}
}

func TestComputeRejectsMinimumNotMet(t *testing.T) {
	_, err := Compute(specSnapshot, []Rule{
		{Channel: "LOOPA", Mode: ModePercent, Value: 10, Min: 20}, // 8 < 20
	})
	if !errors.Is(err, ErrMinimumNotMet) {
		t.Fatalf("want ErrMinimumNotMet, got %v", err)
	}
}

func TestComputeRuleValidation(t *testing.T) {
	cases := []struct {
		name  string
		rules []Rule
		want  error
	}{
		{"percent sum above 100", []Rule{
			{Channel: "A", Mode: ModePercent, Value: 70},
			{Channel: "B", Mode: ModePercent, Value: 40},
		}, ErrPercentExceeded},
		{"duplicate channel", []Rule{
			{Channel: "A", Mode: ModeFixed, Value: 1},
			{Channel: "A", Mode: ModeFixed, Value: 1},
		}, ErrDuplicateChannel},
		{"empty channel", []Rule{{Mode: ModeFixed, Value: 1}}, ErrInvalidRule},
		{"unknown mode", []Rule{{Channel: "A", Mode: "WEIGHTED", Value: 1}}, ErrInvalidRule},
		{"percent out of range", []Rule{{Channel: "A", Mode: ModePercent, Value: 101}}, ErrInvalidRule},
		{"max below min", []Rule{{Channel: "A", Mode: ModeFixed, Value: 5, Min: 10, Max: intPtr(5)}}, ErrInvalidRule},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Compute(specSnapshot, tc.rules)
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}

func TestEffectiveScalesDownWhenStockDrops(t *testing.T) {
	rules := []Rule{
		{Channel: "LOOPA", Mode: ModeFixed, Value: 50},
		{Channel: "SHOPEE", Mode: ModeFixed, Value: 35},
	}
	// Enough stock: identical to Compute.
	res, scaled, err := Effective(specSnapshot, rules)
	if err != nil || scaled || res.Allocations["SHOPEE"] != 35 || res.Total != 85 {
		t.Fatalf("no scaling expected: %+v %v %v", res, scaled, err)
	}
	// Stock dropped to 35 allocatable: 50 and 35 scale to 20 and 14.
	res, scaled, err = Effective(Snapshot{Physical: 50, Reserved: 10, SafetyStock: 5}, rules)
	if err != nil || !scaled {
		t.Fatalf("scaling expected: %v %v", scaled, err)
	}
	if res.Allocations["LOOPA"] != 20 || res.Allocations["SHOPEE"] != 14 || res.Total > res.Allocatable {
		t.Fatalf("scaled = %+v", res)
	}
	// No stock: every channel gets 0.
	res, _, _ = Effective(Snapshot{Physical: 5, Reserved: 5}, rules)
	if res.Total != 0 {
		t.Fatalf("no stock: %+v", res)
	}
	// Invalid rules are still rejected.
	if _, _, err := Effective(specSnapshot, []Rule{{Channel: "A", Mode: ModePercent, Value: 120}}); !errors.Is(err, ErrInvalidRule) {
		t.Fatalf("invalid rule: %v", err)
	}
}
