package synchub

import (
	"context"
	"testing"
)

// T1.1: TikTok Shop uses the canonical code TIKTOK_SHOP end to end, while the
// route keeps its historical name PROVIO_TO_TIKTOK.
func TestTikTokShopRoutesWithCanonicalCode(t *testing.T) {
	for _, settingCode := range []string{"TIKTOK_SHOP", "TIKTOK"} { // legacy rows still match
		store := newFakeSyncStore()
		store.settings = []SyncSettingRecord{{ChannelCode: settingCode, SyncMode: "AUTO", AutoSyncEnabled: true}}
		svc := NewService(store, nil, nil)
		svc.TriggerAutoInventorySync(context.Background(), "seller-1", []string{"v1"}, "ORDER_REALTIME")
		if len(store.enqueuedInv) != 1 || store.enqueuedInv[0].RoutePattern != RoutePROVIOToTikTok {
			t.Fatalf("setting %s: got %+v", settingCode, store.enqueuedInv)
		}
	}
	spec, err := ParseInventoryRoute(RoutePROVIOToTikTok)
	if err != nil || len(spec.OutboundChannels) != 1 || spec.OutboundChannels[0] != "TIKTOK_SHOP" {
		t.Fatalf("route spec: %+v %v", spec, err)
	}
	if (&TikTokShopChannelAdapter{}).ChannelCode() != "TIKTOK_SHOP" {
		t.Fatal("adapter code")
	}
	for code, want := range map[string]string{"SHOPEE": RoutePROVIOToShopee, "TIKTOK_SHOP": RoutePROVIOToTikTok, "shopify": RoutePROVIOToShopify} {
		if got := outboundRouteFor(code); got != want {
			t.Errorf("outboundRouteFor(%s) = %s, want %s", code, got, want)
		}
	}
}
