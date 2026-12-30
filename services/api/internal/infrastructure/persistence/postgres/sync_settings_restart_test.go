package postgres

import (
	"context"
	"testing"

	"PROVIO/api/internal/application/synchub"
)

// A seller's own sync settings survive a channel that drops out (token
// expired, disconnect) and an API restart in between: after reconnecting the
// seller gets back their settings, not the defaults. The startup repair used
// to delete the settings of every tenant without a connected channel, so a
// restart at the wrong moment silently reset order pulls, push modes and the
// conflict rule.
func TestSyncSettingsSurviveDisconnectAndRestart(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchant, _, account := seedShopifyAccount(t, pool, "settings-"+newID(t)[:8]+".myshopify.com")
	store := NewSyncHubStore(pool)

	custom := func(code, mode string, interval int) synchub.SyncSettingRecord {
		return synchub.SyncSettingRecord{
			ChannelCode: code, SyncMode: mode, AutoSyncEnabled: mode != "MANUAL", ScheduledCron: "0 0 * * *",
			SyncIntervalMinutes: interval, DefaultSourceOfTruth: "PROVIO", InventorySyncRule: "WAREHOUSE_TO_PROVIO_TO_CHANNEL",
			ConflictResolutionRule: "MANUAL_REVIEW", MaxRetries: 5, BackoffBaseSeconds: 5, RateLimitPerMinute: 60,
			OrderPullIntervalSeconds: 900,
		}
	}
	if _, _, err := store.SaveSyncSettings(ctx, merchant, "", []synchub.SyncSettingRecord{
		custom("GLOBAL", "SCHEDULED", 1440), custom("SHOPIFY", "MANUAL", 720),
	}, nil); err != nil {
		t.Fatal(err)
	}

	// The token expires, the API restarts, the seller reconnects.
	mustExec(t, pool, `UPDATE channel_accounts SET connection_status = 'EXPIRED' WHERE id = $1`, account)
	if err := EnsureTenantOwnershipIsolation(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if got, _, err := store.GetSyncSettings(ctx, merchant); err != nil || len(got) != 0 {
		t.Fatalf("while disconnected: %d settings (err %v), want none shown", len(got), err)
	}
	mustExec(t, pool, `UPDATE channel_accounts SET connection_status = 'CONNECTED' WHERE id = $1`, account)

	got, _, err := store.GetSyncSettings(ctx, merchant)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]synchub.SyncSettingRecord{}
	for _, s := range got {
		byCode[s.ChannelCode] = s
	}
	g, sh := byCode["GLOBAL"], byCode["SHOPIFY"]
	if g.OrderPullIntervalSeconds != 900 || g.SyncIntervalMinutes != 1440 || g.ConflictResolutionRule != "MANUAL_REVIEW" {
		t.Fatalf("GLOBAL after reconnect = pull %ds, interval %d, conflict %s; want the seller's 900s, 1440, MANUAL_REVIEW",
			g.OrderPullIntervalSeconds, g.SyncIntervalMinutes, g.ConflictResolutionRule)
	}
	if sh.SyncMode != "MANUAL" || sh.AutoSyncEnabled || sh.SyncIntervalMinutes != 720 {
		t.Fatalf("SHOPIFY after reconnect = %s enabled=%v interval %d; want the seller's MANUAL, off, 720",
			sh.SyncMode, sh.AutoSyncEnabled, sh.SyncIntervalMinutes)
	}
}
