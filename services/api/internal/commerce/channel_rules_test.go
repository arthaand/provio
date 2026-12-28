package commerce

import (
	"testing"
	"time"
)

func intPtr(v int) *int { return &v }

func TestEvaluateChannelAllocation(t *testing.T) {
	now := time.Now()
	rules := []ChannelAllocationRule{
		{
			ID:             "r-global-all",
			RuleName:       "Global 80%",
			ScopeType:      "GLOBAL",
			ChannelCode:    "ALL",
			StrategyMode:   "PERCENT",
			AllocationPct:  80,
			SafetyBuffer:   5,
			LowStockCutoff: 10,
			Priority:       2,
			AutoReallocate: true,
			Status:         "ACTIVE",
			UpdatedAt:      now,
		},
		{
			ID:             "r-shopee-p1",
			RuleName:       "Shopee Main Priority",
			ScopeType:      "GLOBAL",
			ChannelCode:    "SHOPEE",
			StrategyMode:   "PERCENT",
			AllocationPct:  70,
			SafetyBuffer:   2,
			LowStockCutoff: 10,
			Priority:       1,
			AutoReallocate: true,
			Status:         "ACTIVE",
			UpdatedAt:      now,
		},
		{
			ID:             "r-tiktok-cat",
			RuleName:       "TikTok Fashion Cap 25",
			ScopeType:      "CATEGORY",
			ScopeValue:     "Fashion",
			ChannelCode:    "TIKTOK_SHOP",
			StrategyMode:   "FIXED_CAP",
			MaxUnits:       intPtr(25),
			SafetyBuffer:   3,
			LowStockCutoff: 10,
			Priority:       2,
			AutoReallocate: true,
			Status:         "ACTIVE",
			UpdatedAt:      now,
		},
	}

	// 1. Shopee matches r-shopee-p1 (channel-specific beats ALL): (100 - 2) * 70% = 68
	qty, matched, cutoff := EvaluateChannelAllocation(100, AllocationEvalContext{
		ChannelCode: "SHOPEE",
		Category:    "Fashion",
	}, rules)
	if matched == nil || matched.ID != "r-shopee-p1" || qty != 68 || cutoff {
		t.Fatalf("shopee normal stock: got qty=%d rule=%v cutoff=%v, want 68 r-shopee-p1 false", qty, matched, cutoff)
	}

	// 2. TikTok ("TIKTOK" alias) with Category "Fashion" matches category rule (cap 25): min(100-3, 25) = 25
	qty, matched, cutoff = EvaluateChannelAllocation(100, AllocationEvalContext{
		ChannelCode: "TIKTOK",
		Category:    "Fashion",
	}, rules)
	if matched == nil || matched.ID != "r-tiktok-cat" || qty != 25 || cutoff {
		t.Fatalf("tiktok category cap: got qty=%d rule=%v cutoff=%v, want 25 r-tiktok-cat false", qty, matched, cutoff)
	}

	// 3. Low stock (8 units):
	//    - P2 channel (TikTok, buffered = 5 < cutoff 10) -> cut to 0 with cutoff=true!
	qty, _, cutoff = EvaluateChannelAllocation(8, AllocationEvalContext{
		ChannelCode: "TIKTOK_SHOP",
		Category:    "Fashion",
	}, rules)
	if qty != 0 || !cutoff {
		t.Fatalf("tiktok low-stock cutoff: got qty=%d cutoff=%v, want 0 true", qty, cutoff)
	}

	//    - P1 channel (Shopee, buffered = 6 < cutoff 10, Priority=1 & AutoReallocate=true) -> gets all 6 remaining buffered units!
	qty, _, cutoff = EvaluateChannelAllocation(8, AllocationEvalContext{
		ChannelCode: "SHOPEE",
		Category:    "Fashion",
	}, rules)
	if qty != 6 || cutoff {
		t.Fatalf("shopee P1 low-stock focus: got qty=%d cutoff=%v, want 6 false", qty, cutoff)
	}
}
