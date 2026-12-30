package postgres

import (
	"context"
	"testing"
	"time"
)

// Migration 0086: a confirmed payout publishes SettlementReceived and moves
// the order's updated_at (so Insight's incremental batch reloads it); a sync
// that rewrites the same values publishes nothing; a changed cost price
// publishes CostChanged, an unchanged one does not.
func TestSettlementAndCostEvents(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchant, orderID, feeID := newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'domain events test')`, merchant)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchant) })
	mustExec(t, pool, `
		INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date, raw_payload, updated_at)
		SELECT $1, $2, sc.id, $3, 'COMPLETED', now() - interval '30 days', '{}'::jsonb, now() - interval '30 days'
		FROM sales_channels sc WHERE sc.code = 'SHOPEE'`, orderID, merchant, "EV-"+orderID[len(orderID)-8:])
	events := func(typ string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE merchant_id = $1 AND event_type = $2`, merchant, typ).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	updatedAt := func() time.Time {
		t.Helper()
		var at time.Time
		if err := pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id = $1`, orderID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	// Estimated fees: the order moves, no settlement yet.
	before := updatedAt()
	mustExec(t, pool, `
		INSERT INTO marketplace_fee_details (id, merchant_id, order_id, sales_channel_id, source_endpoint, commission_fee, verification_status)
		SELECT $1, $2, $3, o.sales_channel_id, 'get_order_detail', 1000, 'ESTIMATED' FROM orders o WHERE o.id = $3`, feeID, merchant, orderID)
	if !updatedAt().After(before) || events("SettlementReceived") != 0 {
		t.Fatalf("estimated fees: updated_at moved=%v events=%d", updatedAt().After(before), events("SettlementReceived"))
	}
	// Escrow confirmed: one event.
	mustExec(t, pool, `UPDATE marketplace_fee_details SET verification_status = 'CONFIRMED', escrow_amount = 9805, source_endpoint = 'get_escrow_detail' WHERE id = $1`, feeID)
	if n := events("SettlementReceived"); n != 1 {
		t.Fatalf("confirmed escrow: %d events, want 1", n)
	}
	// A sync rewriting the same row (only synced_at moves): nothing.
	moved := updatedAt()
	mustExec(t, pool, `UPDATE marketplace_fee_details SET synced_at = now(), escrow_amount = 9805 WHERE id = $1`, feeID)
	if n := events("SettlementReceived"); n != 1 || !updatedAt().Equal(moved) {
		t.Fatalf("unchanged rewrite: %d events, updated_at changed=%v", n, !updatedAt().Equal(moved))
	}
	// A corrected payout: a second event.
	mustExec(t, pool, `UPDATE marketplace_fee_details SET escrow_amount = 9700 WHERE id = $1`, feeID)
	if n := events("SettlementReceived"); n != 2 {
		t.Fatalf("corrected payout: %d events, want 2", n)
	}

	// Cost prices.
	product, variant := newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, $3, 'Event product')`, product, merchant, "EVP-"+product[len(product)-6:])
	mustExec(t, pool, `INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, $4)`, variant, merchant, product, "EVV-"+variant[len(variant)-6:])
	mustExec(t, pool, `INSERT INTO procure.variant_cost_history (id, merchant_id, variant_id, old_cost, new_cost, source) VALUES ($1, $2, $3, 10000, 12000, 'MANUAL')`, newID(t), merchant, variant)
	mustExec(t, pool, `INSERT INTO procure.variant_cost_history (id, merchant_id, variant_id, old_cost, new_cost, source) VALUES ($1, $2, $3, 12000, 12000, 'MANUAL')`, newID(t), merchant, variant)
	if n := events("CostChanged"); n != 1 {
		t.Fatalf("cost changes: %d events, want 1", n)
	}
	var newCost float64
	if err := pool.QueryRow(ctx, `SELECT (payload->>'new_cost')::float8 FROM outbox_events WHERE merchant_id = $1 AND event_type = 'CostChanged'`, merchant).Scan(&newCost); err != nil || newCost != 12000 {
		t.Fatalf("CostChanged payload new_cost=%v err=%v", newCost, err)
	}
}
