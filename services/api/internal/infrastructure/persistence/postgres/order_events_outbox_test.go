package postgres

import (
	"context"
	"testing"
	"time"

	"PROVIO/api/internal/application/channelintegration"
)

// R6: every order status change publishes OrderStatusChanged in the same
// transaction; an upsert without a status change publishes nothing; typed
// claims keep the stock and order streams apart.
func TestOrderStatusChangePublishesEvent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := NewChannelIntegrationStore(pool, nil, nil)
	merchantID, storeID, accountID := seedShopifyAccount(t, pool, "evt-"+newID(t)[:8]+".myshopify.com")
	orderID := digitsOnly("5" + newID(t)[len(newID(t))-9:])
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM outbox_events WHERE merchant_id = $1`, merchantID)
	})

	upsert := func(status string, at time.Time) {
		o := shopifyOrder(orderID, "#3001", 100)
		o.CanonicalStatus, o.ExternalUpdateTime = status, at
		if _, err := store.UpsertSyncedShopifyOrders(ctx, merchantID, storeID, accountID, []channelintegration.SyncedShopifyOrderInput{o}); err != nil {
			t.Fatal(err)
		}
	}
	t0 := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	upsert("READY_TO_SHIP", t0)
	upsert("READY_TO_SHIP", t0.Add(time.Minute)) // same status: no event
	upsert("SHIPPED", t0.Add(2*time.Minute))

	rows, err := pool.Query(ctx, `
		SELECT COALESCE(payload->>'previous_status', ''), payload->>'new_status', payload->>'channel_code'
		FROM outbox_events WHERE merchant_id = $1 AND event_type = 'OrderStatusChanged' ORDER BY occurred_at, id`, merchantID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var prev, next, ch string
		if err := rows.Scan(&prev, &next, &ch); err != nil {
			t.Fatal(err)
		}
		if ch != "SHOPIFY" {
			t.Errorf("channel_code = %s", ch)
		}
		got = append(got, prev+">"+next)
	}
	rows.Close()
	if len(got) != 2 || got[0] != ">READY_TO_SHIP" || got[1] != "READY_TO_SHIP>SHIPPED" {
		t.Fatalf("events = %v", got)
	}

	// The stock stream never claims order events.
	msgs, err := NewSyncStore(pool).WithEventTypes("InventoryBalanceChanged").ClaimPending(ctx, time.Now(), time.Minute, 500)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		if m.Event.Type != "InventoryBalanceChanged" {
			t.Fatalf("stock stream claimed %s", m.Event.Type)
		}
	}
}
