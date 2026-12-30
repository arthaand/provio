package commerce

import (
	"errors"
	"testing"
)

// Interim guard of plan T1.2: no Full Shared allocation to a channel whose
// orders do not arrive automatically yet.
func TestFullSharedNeedsOrderIngestion(t *testing.T) {
	base := func(ch string) SaveChannelAllocationRuleInput {
		return SaveChannelAllocationRuleInput{RuleName: "r", ScopeType: "GLOBAL", ChannelCode: ch, StrategyMode: "FULL_SHARED", Priority: 1}
	}
	for _, ch := range []string{"TIKTOK_SHOP", "TIKTOK", "TOKOPEDIA"} {
		in := base(ch)
		if err := validateAllocationRuleInput(&in); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: expected rejection, got %v", ch, err)
		}
	}
	for _, ch := range []string{"SHOPEE", "SHOPIFY", "LOOPA"} {
		in := base(ch)
		if err := validateAllocationRuleInput(&in); err != nil {
			t.Errorf("%s: unexpected error %v", ch, err)
		}
	}
	pct := base("TIKTOK_SHOP")
	pct.StrategyMode, pct.AllocationPct = "PERCENT", 30
	if err := validateAllocationRuleInput(&pct); err != nil {
		t.Errorf("percent on TikTok must stay allowed: %v", err)
	}
}
