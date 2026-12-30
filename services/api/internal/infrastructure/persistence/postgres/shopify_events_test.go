package postgres

import (
	"context"
	"testing"
	"time"
)

// T1.5: the same webhook delivered twice is queued once.
// T1.3: the per-account cursor never moves backwards.
func TestShopifyEventQueueAndSyncCursor(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := NewChannelIntegrationStore(pool, nil, nil)
	merchantID, _, accountID := seedShopifyAccount(t, pool, "events-"+newID(t)[:8]+".myshopify.com")
	webhookID := "wh-" + newID(t)

	at := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < 2; i++ {
		if err := store.QueueShopifyOrderEvent(ctx, merchantID, "events.myshopify.com", webhookID, "7770001", "orders/updated", &at); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM channel_order_events WHERE channel_code = 'SHOPIFY' AND external_event_id = $1`, webhookID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected one queued event, got %d", n)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM channel_order_events WHERE external_event_id = $1`, webhookID)
	})

	if _, ok, err := store.GetSyncCursor(ctx, merchantID, accountID, "ORDERS"); err != nil || ok {
		t.Fatalf("new account must have no cursor: ok=%v err=%v", ok, err)
	}
	t1 := at.Add(-time.Hour)
	if err := store.SaveSyncCursor(ctx, merchantID, accountID, "ORDERS", at); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSyncCursor(ctx, merchantID, accountID, "ORDERS", t1); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.GetSyncCursor(ctx, merchantID, accountID, "ORDERS")
	if err != nil || !ok || !got.Equal(at) {
		t.Fatalf("cursor moved backwards or missing: %v %v %v", got, ok, err)
	}
}
