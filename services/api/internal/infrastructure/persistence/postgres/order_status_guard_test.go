package postgres

import (
	"context"
	"testing"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/domain/order"
)

// T1.6: an older snapshot never moves an order back, and every status change
// lands in order_status_histories.
func TestOrderStatusGuardAndHistory(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := NewChannelIntegrationStore(pool, nil, nil)
	merchantID, storeID, accountID := seedShopifyAccount(t, pool, "guard-st-"+newID(t)[:8]+".myshopify.com")
	orderID := digitsOnly("6" + newID(t)[len(newID(t))-9:])

	t0 := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	upsert := func(status string, at time.Time) {
		o := shopifyOrder(orderID, "#2001", 100)
		o.CanonicalStatus, o.ExternalUpdateTime = status, at
		if _, err := store.UpsertSyncedShopifyOrders(ctx, merchantID, storeID, accountID, []channelintegration.SyncedShopifyOrderInput{o}); err != nil {
			t.Fatal(err)
		}
	}
	status := func() string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT order_status FROM orders WHERE merchant_id = $1 AND external_order_sn = $2`, merchantID, orderID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	upsert("READY_TO_SHIP", t0)
	upsert("SHIPPED", t0.Add(time.Hour))
	upsert("READY_TO_SHIP", t0.Add(30*time.Minute)) // late, older snapshot
	if got := status(); got != "SHIPPED" {
		t.Fatalf("older snapshot moved status back: %s", got)
	}
	upsert("COMPLETED", t0.Add(2*time.Hour))
	if got := status(); got != "COMPLETED" {
		t.Fatalf("newer snapshot not applied: %s", got)
	}

	rows, err := pool.Query(ctx, `
		SELECT COALESCE(h.previous_status, ''), h.new_status, h.transition_allowed
		FROM order_status_histories h JOIN orders o ON o.id = h.order_id
		WHERE o.merchant_id = $1 AND o.external_order_sn = $2
		ORDER BY h.occurred_at`, merchantID, orderID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var prev, next string
		var allowed bool
		if err := rows.Scan(&prev, &next, &allowed); err != nil {
			t.Fatal(err)
		}
		if !allowed {
			t.Errorf("transition %s -> %s flagged as not allowed", prev, next)
		}
		got = append(got, prev+">"+next)
	}
	want := []string{">READY_TO_SHIP", "READY_TO_SHIP>SHIPPED", "SHIPPED>COMPLETED"}
	if len(got) != len(want) {
		t.Fatalf("history = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("history = %v, want %v", got, want)
		}
	}
}

// The SQL mirror of the state machine must match domain/order.CanTransition.
func TestOrderTransitionSQLMatchesDomain(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	statuses := []order.Status{"", order.StatusUnpaid, order.StatusReadyToShip, order.StatusProcessed,
		order.StatusShipped, order.StatusCompleted, order.StatusInCancel, order.StatusCancelled, order.StatusToReturn}
	for _, from := range statuses {
		for _, to := range statuses[1:] {
			var sqlAllowed bool
			if err := pool.QueryRow(ctx, `SELECT commerce.order_transition_allowed(NULLIF($1, ''), $2)`, string(from), string(to)).Scan(&sqlAllowed); err != nil {
				t.Fatal(err)
			}
			if want := order.CanTransition(from, to); sqlAllowed != want {
				t.Errorf("%q -> %q: sql=%v domain=%v", from, to, sqlAllowed, want)
			}
		}
	}
}
