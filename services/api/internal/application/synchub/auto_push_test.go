package synchub

import (
	"context"
	"strings"
	"testing"
)

func TestTriggerAutoInventorySyncRouting(t *testing.T) {
	cases := []struct {
		name      string
		shopee    SyncSettingRecord
		loopa     SyncSettingRecord
		reason    string
		wantRoute string // "" = no job
	}{
		{"movement pushes to scheduled shopee and auto loopa",
			SyncSettingRecord{ChannelCode: "SHOPEE", SyncMode: "SCHEDULED", AutoSyncEnabled: true},
			SyncSettingRecord{ChannelCode: "LOOPA", SyncMode: "AUTO", AutoSyncEnabled: true},
			ReasonWarehouseMovement, "SENTRIX_TO_ALL_CHANNELS"},
		{"order event still waits for scheduled shopee",
			SyncSettingRecord{ChannelCode: "SHOPEE", SyncMode: "SCHEDULED", AutoSyncEnabled: true},
			SyncSettingRecord{ChannelCode: "LOOPA", SyncMode: "AUTO", AutoSyncEnabled: true},
			"ORDER_REALTIME", "SENTRIX_TO_LOOPA"},
		{"manual channel never pushed by a movement",
			SyncSettingRecord{ChannelCode: "SHOPEE", SyncMode: "MANUAL", AutoSyncEnabled: true},
			SyncSettingRecord{ChannelCode: "LOOPA", SyncMode: "AUTO", AutoSyncEnabled: true},
			ReasonWarehouseMovement, "SENTRIX_TO_LOOPA"},
		{"disabled sync never pushed",
			SyncSettingRecord{ChannelCode: "SHOPEE", SyncMode: "SCHEDULED", AutoSyncEnabled: false},
			SyncSettingRecord{ChannelCode: "LOOPA", SyncMode: "AUTO", AutoSyncEnabled: false},
			ReasonWarehouseMovement, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeSyncStore()
			store.settings = []SyncSettingRecord{tc.shopee, tc.loopa}
			svc := NewService(store, nil, nil)
			svc.TriggerAutoInventorySync(context.Background(), "seller-1", []string{"v1"}, tc.reason)
			if tc.wantRoute == "" {
				if len(store.enqueuedInv) != 0 {
					t.Fatalf("expected no job, got %+v", store.enqueuedInv)
				}
				return
			}
			if len(store.enqueuedInv) != 1 {
				t.Fatalf("expected 1 job, got %d", len(store.enqueuedInv))
			}
			got := store.enqueuedInv[0]
			if got.RoutePattern != tc.wantRoute || got.Mode != "SELECTIVE" || got.TriggerType != "EVENT" {
				t.Fatalf("got route=%s mode=%s trigger=%s", got.RoutePattern, got.Mode, got.TriggerType)
			}
		})
	}
}

// Two warehouse movements in the same minute must each get their own push job;
// a shared per-minute idempotency key would drop the second one.
func TestWarehouseMovementsGetDistinctJobs(t *testing.T) {
	store := newFakeSyncStore()
	store.settings = []SyncSettingRecord{{ChannelCode: "SHOPEE", SyncMode: "SCHEDULED", AutoSyncEnabled: true}}
	svc := NewService(store, nil, nil)
	svc.TriggerAutoInventorySync(context.Background(), "seller-1", []string{"v1"}, ReasonWarehouseMovement)
	svc.TriggerAutoInventorySync(context.Background(), "seller-1", []string{"v2"}, ReasonWarehouseMovement)
	if len(store.enqueuedInv) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(store.enqueuedInv))
	}
	k1, k2 := store.enqueuedInv[0].IdempotencyKey, store.enqueuedInv[1].IdempotencyKey
	if k1 == k2 || !strings.HasPrefix(k1, "auto-inv|") {
		t.Fatalf("expected distinct auto-inv keys, got %q and %q", k1, k2)
	}
}
