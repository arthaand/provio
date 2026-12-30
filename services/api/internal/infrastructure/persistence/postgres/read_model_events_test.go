package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Migration 0088: every input of the Insight batch publishes an event, once
// per aggregate and transaction, and rewrites that change nothing publish
// nothing. Deleting a merchant still works (its cascade publishes nothing).
func TestReadModelEvents(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchant := newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'read model events test')`, merchant)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchant) })

	count := func(typ string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE merchant_id = $1 AND event_type = $2`, merchant, typ).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	want := func(step, typ string, n int) {
		t.Helper()
		if got := count(typ); got != n {
			t.Fatalf("%s: %d %s events, want %d", step, got, typ, n)
		}
	}
	inTx := func(fn func(tx pgx.Tx)) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		fn(tx)
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	txExec := func(tx pgx.Tx, sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	// Catalog: a product with three variants in one transaction is one event.
	product, v1, v2, v3 := newID(t), newID(t), newID(t), newID(t)
	inTx(func(tx pgx.Tx) {
		txExec(tx, `INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, $3, 'Read model product')`, product, merchant, "RMP-"+product[len(product)-6:])
		for _, v := range []string{v1, v2, v3} {
			txExec(tx, `INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, $4)`, v, merchant, product, "RMV-"+v[len(v)-6:])
		}
	})
	want("new product with 3 variants", "ProductChanged", 1)
	mustExec(t, pool, `UPDATE product_variants SET updated_at = now() WHERE product_id = $1`, product)
	mustExec(t, pool, `UPDATE products SET name = 'Read model product' WHERE id = $1`, product)
	want("rewrites without change", "ProductChanged", 1)
	mustExec(t, pool, `UPDATE product_variants SET variant_name = 'Merah' WHERE id = $1`, v1)
	want("variant renamed", "ProductChanged", 2)

	// Orders: a new order with its lines is OrderStatusChanged only.
	orderID := newID(t)
	inTx(func(tx pgx.Tx) {
		txExec(tx, `
			INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date, raw_payload, updated_at)
			SELECT $1, $2, sc.id, $3, 'READY_TO_SHIP', now(), '{}'::jsonb, now() FROM sales_channels sc WHERE sc.code = 'SHOPEE'`,
			orderID, merchant, "RM-"+orderID[len(orderID)-8:])
		for i, v := range []string{v1, v2} {
			txExec(tx, `INSERT INTO order_items (id, merchant_id, order_id, variant_id, product_name, quantity, original_price, deal_price)
			            VALUES ($1, $2, $3, $4, 'Line', $5, 10000, 9000)`, newID(t), merchant, orderID, v, i+1)
		}
	})
	want("new order with lines", "OrderStatusChanged", 1)
	want("new order with lines", "OrderChanged", 0)

	mustExec(t, pool, `UPDATE orders SET updated_at = now(), raw_payload = '{}'::jsonb WHERE id = $1`, orderID)
	want("poll rewrite", "OrderChanged", 0)
	inTx(func(tx pgx.Tx) {
		txExec(tx, `UPDATE orders SET shipping_city = 'Bandung' WHERE id = $1`, orderID)
		txExec(tx, `UPDATE orders SET shipping_carrier = 'JNE' WHERE id = $1`, orderID)
	})
	want("two edits in one transaction", "OrderChanged", 1)
	mustExec(t, pool, `UPDATE orders SET order_status = 'SHIPPED', shipping_carrier = 'SiCepat' WHERE id = $1`, orderID)
	want("status change with an edit", "OrderChanged", 1)
	want("status change with an edit", "OrderStatusChanged", 2)
	mustExec(t, pool, `UPDATE orders SET pii_scrubbed_at = now(), buyer_username = NULL WHERE id = $1`, orderID)
	want("PII scrub", "OrderChanged", 1)

	// A line added later moves the order (Insight reloads by updated_at).
	var before time.Time
	if err := pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id = $1`, orderID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	item := newID(t)
	mustExec(t, pool, `INSERT INTO order_items (id, merchant_id, order_id, variant_id, product_name, quantity, original_price, deal_price)
	                   VALUES ($1, $2, $3, $4, 'Late line', 1, 5000, 5000)`, item, merchant, orderID, v3)
	want("line added", "OrderChanged", 2)
	var after time.Time
	if err := pool.QueryRow(ctx, `SELECT updated_at FROM orders WHERE id = $1`, orderID).Scan(&after); err != nil || !after.After(before) {
		t.Fatalf("a new line must move orders.updated_at: before %v after %v err %v", before, after, err)
	}
	mustExec(t, pool, `UPDATE order_items SET quantity = quantity WHERE id = $1`, item)
	want("line rewrite", "OrderChanged", 2)

	// Purchase costs: a PO with lines is one event; status counts, notes do not.
	supplier, warehouse, po := newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'WH-RM', 'Gudang RM')`, warehouse, merchant)
	mustExec(t, pool, `INSERT INTO suppliers (id, merchant_id, code, name, contact_person, phone, email, address)
	                   VALUES ($1, $2, 'SUP-RM', 'Supplier RM', 'Budi', '0800', 'sup@example.com', 'Jakarta')`, supplier, merchant)
	inTx(func(tx pgx.Tx) {
		txExec(tx, `INSERT INTO purchase_orders (id, merchant_id, po_number, supplier_id, warehouse_id, expected_delivery_date,
		                subtotal, discount_amount, tax_amount, shipping_cost, total_amount, status)
		            VALUES ($1, $2, 'PO-RM-1', $3, $4, CURRENT_DATE, 0, 0, 0, 0, 0, 'ORDERED')`, po, merchant, supplier, warehouse)
		for _, v := range []string{v1, v2} {
			txExec(tx, `INSERT INTO purchase_order_items (id, merchant_id, po_id, variant_id, sku, ordered_qty, unit_cost, line_total)
			            VALUES ($1, $2, $3, $4, 'RM', 2, 7000, 14000)`, newID(t), merchant, po, v)
		}
	})
	want("new PO with lines", "PurchaseCostChanged", 1)
	mustExec(t, pool, `UPDATE purchase_orders SET notes = 'call supplier' WHERE id = $1`, po)
	want("PO note", "PurchaseCostChanged", 1)
	mustExec(t, pool, `UPDATE purchase_orders SET status = 'CANCELLED' WHERE id = $1`, po)
	want("PO cancelled", "PurchaseCostChanged", 2)

	// Events of one transaction share the dedupe only with that transaction.
	mustExec(t, pool, `UPDATE product_variants SET variant_name = 'Biru' WHERE id = $1`, v1)
	want("a later edit with an earlier event still pending", "ProductChanged", 3)

	// Deleting the merchant cascades through every table above.
	if _, err := pool.Exec(ctx, `DELETE FROM merchants WHERE id = $1`, merchant); err != nil {
		t.Fatalf("deleting a merchant must still work: %v", err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE merchant_id = $1`, merchant).Scan(&left); err != nil || left != 0 {
		t.Fatalf("outbox rows left for the deleted merchant: %d (err %v)", left, err)
	}
}
