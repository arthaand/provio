package synchub

import (
	"context"
	"strings"
	"testing"

	"PROVIO/api/internal/domain/ledger"
	syncdomain "PROVIO/api/internal/domain/synchronization"
)

func balanceEvent(id, merchant, variant string) syncdomain.Event {
	return syncdomain.Event{
		ID: id, Type: ledger.EventBalanceChanged, MerchantID: merchant,
		Payload: map[string]any{"variant_id": variant, "available": 3},
	}
}

func TestLedgerForwarderEnqueuesOnePushPerEvent(t *testing.T) {
	store := newFakeSyncStore()
	store.settings = []SyncSettingRecord{{ChannelCode: "LOOPA", SyncMode: "AUTO", AutoSyncEnabled: true}}
	f := NewLedgerEventForwarder(NewService(store, nil, nil))
	ctx := context.Background()

	if err := f.Handle(ctx, balanceEvent("ev-1", "seller-1", "v1")); err != nil {
		t.Fatal(err)
	}
	if err := f.Handle(ctx, balanceEvent("ev-2", "seller-1", "v2")); err != nil {
		t.Fatal(err)
	}
	if len(store.enqueuedInv) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(store.enqueuedInv))
	}
	in := store.enqueuedInv[0]
	if in.Mode != "SELECTIVE" || len(in.VariantIDs) != 1 || in.VariantIDs[0] != "v1" {
		t.Fatalf("unexpected job input %+v", in)
	}
	// The key is derived from the event ID, so a redelivered event maps to the
	// same job instead of a second push.
	if !strings.HasSuffix(in.IdempotencyKey, "ledger|ev-1") {
		t.Fatalf("idempotency key %q does not name the event", in.IdempotencyKey)
	}
}

func TestLedgerForwarderIgnoresOtherEvents(t *testing.T) {
	store := newFakeSyncStore()
	store.settings = []SyncSettingRecord{{ChannelCode: "LOOPA", SyncMode: "AUTO", AutoSyncEnabled: true}}
	f := NewLedgerEventForwarder(NewService(store, nil, nil))
	if err := f.Handle(context.Background(), syncdomain.Event{ID: "x", Type: "SomethingElse"}); err != nil {
		t.Fatal(err)
	}
	if err := f.Handle(context.Background(), balanceEvent("ev-3", "seller-1", "")); err != nil {
		t.Fatal(err)
	}
	if len(store.enqueuedInv) != 0 {
		t.Fatalf("expected no job, got %d", len(store.enqueuedInv))
	}
}

// Order-driven triggers in the same minute for different variants must not
// collapse into one job (the old key used only the variant count).
func TestSameMinuteTriggersForDifferentVariantsAreKept(t *testing.T) {
	store := newFakeSyncStore()
	store.settings = []SyncSettingRecord{{ChannelCode: "LOOPA", SyncMode: "AUTO", AutoSyncEnabled: true}}
	svc := NewService(store, nil, nil)
	svc.TriggerAutoInventorySync(context.Background(), "seller-1", []string{"v1"}, "ORDER_REALTIME")
	svc.TriggerAutoInventorySync(context.Background(), "seller-1", []string{"v2"}, "ORDER_REALTIME")
	if len(store.enqueuedInv) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(store.enqueuedInv))
	}
	if store.enqueuedInv[0].IdempotencyKey == store.enqueuedInv[1].IdempotencyKey {
		t.Fatalf("different variant sets share key %q", store.enqueuedInv[0].IdempotencyKey)
	}
}

func TestVariantSetKeyIsOrderIndependent(t *testing.T) {
	if variantSetKey([]string{"a", "b"}) != variantSetKey([]string{"b", "a"}) {
		t.Fatal("key depends on order")
	}
	if variantSetKey([]string{"a"}) == variantSetKey([]string{"b"}) {
		t.Fatal("different sets share a key")
	}
}
