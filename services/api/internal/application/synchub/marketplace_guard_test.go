package synchub

import (
	"context"
	"errors"
	"testing"

	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

// Development: no push job is created and manual syncs explain why.
func TestNoPushJobsWhileMarketplaceIntegrationDisabled(t *testing.T) {
	t.Setenv("PROVIO_MARKETPLACE_INTEGRATION", "disabled")
	store := newFakeSyncStore()
	store.settings = []SyncSettingRecord{{ChannelCode: "SHOPEE", SyncMode: "AUTO", AutoSyncEnabled: true}}
	svc := NewService(store, nil, nil)
	ctx := context.Background()

	svc.TriggerAutoInventorySync(ctx, "seller-1", []string{"v1"}, ReasonWarehouseMovement)
	svc.TriggerAutoInventorySync(ctx, "seller-1", []string{"v2"}, "ORDER_REALTIME")
	svc.RunScheduledSyncTick(ctx, "seller-1")
	if err := NewLedgerEventForwarder(svc).Handle(ctx, balanceEvent("ev-1", "seller-1", "v3")); err != nil {
		t.Fatal(err)
	}
	if len(store.enqueuedInv) != 0 {
		t.Fatalf("expected no push job, got %d", len(store.enqueuedInv))
	}
	_, err := svc.StartInventorySync(ctx, StartInventorySyncInput{SellerID: "seller-1", RoutePattern: RoutePROVIOToShopee, Mode: "FULL"})
	if !errors.Is(err, marketplaceguard.ErrDisabled) {
		t.Fatalf("manual sync: expected ErrDisabled, got %v", err)
	}
	if err := svc.PushVariantPrice(ctx, "SHOPEE", "seller-1", "acc", "1", "2", 1000); !errors.Is(err, marketplaceguard.ErrDisabled) {
		t.Fatalf("price push: expected ErrDisabled, got %v", err)
	}
}
