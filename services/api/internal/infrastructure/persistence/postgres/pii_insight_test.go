package postgres

import (
	"context"
	"strings"
	"testing"
)

// Scrubbing an order past retention also pseudonymizes the Insight copy of
// its buyer, with the same pseudonym (repeat buyers still group together).
func TestScrubExpiredOrderPIIReachesInsight(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchant, orderID, itemID := newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'pii insight test')`, merchant)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchant) })
	mustExec(t, pool, `
		INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date, buyer_username, raw_payload)
		SELECT $1, $2, sc.id, $3, 'COMPLETED', now() - interval '200 days', 'Budi.Santoso', '{}'::jsonb
		FROM sales_channels sc WHERE sc.code = 'SHOPEE'`, orderID, merchant, "PII-"+orderID[len(orderID)-8:])
	mustExec(t, pool, `
		INSERT INTO insight.fact_order_lines (order_item_id, merchant_id, order_id, line_no, order_sn, channel, order_status,
		                                      status_label, quantity, source_updated_at, buyer_username)
		VALUES ($1, $2, $3, 1, 'PII-1', 'SHOPEE', 'COMPLETED', 'Selesai', 1, now(), 'Budi.Santoso')`, itemID, merchant, orderID)

	if _, err := ScrubExpiredOrderPII(ctx, pool, 90); err != nil {
		t.Fatal(err)
	}
	var inOrders, inInsight string
	if err := pool.QueryRow(ctx, `SELECT buyer_username FROM orders WHERE id = $1`, orderID).Scan(&inOrders); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT buyer_username FROM insight.fact_order_lines WHERE order_id = $1`, orderID).Scan(&inInsight); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(inOrders, "usr-") || inInsight != inOrders {
		t.Fatalf("orders=%q insight=%q: the insight copy must carry the same pseudonym", inOrders, inInsight)
	}
}
