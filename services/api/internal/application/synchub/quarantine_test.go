package synchub

import (
	"context"
	"testing"
)

// TestPermanentPushErrorsQuarantineTheSKU covers audit fix F-10: a push the
// channel rejects for good quarantines the SKU for that channel, automatic
// jobs then skip it without calling the channel, a manual push still tries it
// and a success releases it. Transient errors are retried, not quarantined.
func TestPermanentPushErrorsQuarantineTheSKU(t *testing.T) {
	ctx := context.Background()
	store := newFakeSyncStore()
	loopa := &mockAdapter{code: "LOOPA"}
	svc := NewService(store, []ChannelAdapter{loopa}, nil)
	run := func(trigger string) JobItemUpdate {
		t.Helper()
		if _, err := svc.StartInventorySync(ctx, StartInventorySyncInput{
			SellerID: "seller-1", RoutePattern: RouteSentrixToLoopa, Mode: "SINGLE", SKUs: []string{"TIE-BLACK-001"}, TriggerType: trigger,
		}); err != nil {
			t.Fatal(err)
		}
		if !svc.processOneJob(ctx, 1) {
			t.Fatal("no job processed")
		}
		return store.updates[len(store.updates)-1]
	}

	// 1. The channel rejects the SKU: quarantined, item failed (no retry).
	loopa.failWith = "loopa sentrix-providers: product has been deleted"
	if upd := run("EVENT"); upd.Status != "FAILED" || upd.ErrorCode != "STOCK_PUSH_REJECTED" || !store.quarantined["var-1|LOOPA"] {
		t.Fatalf("rejected push: %+v quarantined=%v", upd, store.quarantined)
	}

	// 2. Automatic jobs skip it without calling the channel.
	calls := loopa.pushCalls
	if upd := run("SCHEDULED"); upd.Status != "SKIPPED" || upd.ErrorCode != "QUARANTINED" || loopa.pushCalls != calls {
		t.Fatalf("quarantined SKU not skipped: %+v (calls %d → %d)", upd, calls, loopa.pushCalls)
	}

	// 3. A manual push tries it; success releases the quarantine.
	loopa.failWith = ""
	if upd := run("MANUAL"); upd.Status != "SUCCEEDED" || store.quarantined["var-1|LOOPA"] {
		t.Fatalf("manual push: %+v quarantined=%v", upd, store.quarantined)
	}

	// 4. A transient error is retried, never quarantined.
	loopa.failWith = "loopa sentrix-providers: gateway unreachable or upstream unavailable"
	if upd := run("EVENT"); upd.Status != "PENDING" || upd.NextRetryAt == nil || store.quarantined["var-1|LOOPA"] {
		t.Fatalf("transient error: %+v quarantined=%v", upd, store.quarantined)
	}
}

func TestIsPermanentPushError(t *testing.T) {
	for msg, want := range map[string]bool{
		"shopee error_busi (UNKNOWN): All the fields cannot be updated because the product 28979937959 status is abnormal": true,
		"SKU SKU-X belum terpetakan ke akun SHOPEE yang aktif":                                                             true,
		"shopee error_item_not_found: item not found":                                                                      true,
		"loopa sentrix-providers: gateway unreachable or upstream unavailable: dial tcp [::1]:8078":                        false,
		"loopa: 404 page not found":           false,
		"shopee error_system_busy: try later": false,
	} {
		if got := IsPermanentPushError(msg); got != want {
			t.Errorf("IsPermanentPushError(%q) = %v, want %v", msg, got, want)
		}
	}
}
