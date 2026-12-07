package reconciliation

import (
	"errors"
	"testing"
)

func ip(v int) *int { return &v }

func TestEvaluate(t *testing.T) {
	cases := []struct {
		name string
		obs  Observation
		want string
		diff *int
	}{
		{"matched", Observation{Allocated: ip(35), ShopeeConfirmed: ip(35), SyncStatus: "SYNCED"}, StatusMatched, ip(0)},
		{"mismatched", Observation{Allocated: ip(35), ShopeeConfirmed: ip(40), SyncStatus: "SYNCED"}, StatusMismatched, ip(5)},
		{"sync in progress", Observation{Allocated: ip(35), ShopeeConfirmed: ip(30), SyncStatus: "PENDING"}, StatusWaiting, ip(-5)},
		{"failed sync", Observation{Allocated: ip(35), ShopeeConfirmed: ip(35), SyncStatus: "CONFLICT"}, StatusNeedsReview, ip(0)},
		{"never confirmed", Observation{Allocated: ip(35)}, StatusNeedsReview, nil},
		{"no allocation", Observation{ShopeeConfirmed: ip(3)}, StatusNeedsReview, nil},
		{"allocation error", Observation{AllocationErr: errors.New("over")}, StatusNeedsReview, nil},
		{"source error wins", Observation{SourceErr: errors.New("x"), Allocated: ip(1), ShopeeConfirmed: ip(1), SyncStatus: "SYNCED"}, StatusNeedsReview, ip(0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Evaluate(tc.obs)
			if got.Status != tc.want {
				t.Fatalf("status = %s, want %s (%s)", got.Status, tc.want, got.Reason)
			}
			if (got.Diff == nil) != (tc.diff == nil) || (got.Diff != nil && *got.Diff != *tc.diff) {
				t.Fatalf("diff = %v, want %v", got.Diff, tc.diff)
			}
		})
	}
}

func TestOnlyStockChangingActionsNeedApproval(t *testing.T) {
	if !RequiresApproval(ActionPushAllocation) || RequiresApproval(ActionAcknowledge) || RequiresApproval(ActionIgnore) {
		t.Fatal("approval rules changed")
	}
	if ValidAction("DELETE_EVERYTHING") {
		t.Fatal("unknown action accepted")
	}
}
