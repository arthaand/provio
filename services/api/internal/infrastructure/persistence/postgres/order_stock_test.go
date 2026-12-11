package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/domain/ledger"
	"sentrix/api/internal/ports/repositories"
)

// TestOrderStockLifecycle covers the marketplace order stock lifecycle through
// the Inventory Engine (audit F-04/F-05/F-06): open orders hold stock, shipped
// orders commit it, cancellations release it, legacy deductions are reversed,
// returns are received after inspection, and the ledger explains every bucket.
func TestOrderStockLifecycle(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, ensure := range []func(context.Context, *pgxpool.Pool) error{EnsureOrderStockSchema, EnsureStockLifecycleSchema} {
		if err := ensure(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}

	const (
		merchant  = "7f3e2a10-0000-4000-8000-00000000d5c1"
		warehouse = "7f3e2a10-0000-4000-8000-00000000d5c2"
		product   = "7f3e2a10-0000-4000-8000-00000000d5c3"
		variant   = "7f3e2a10-0000-4000-8000-00000000d5c4"
		shopee    = "01970000-0000-7000-8100-000000000001"
	)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	cleanup := func() {
		tx, err := pool.Begin(context.Background())
		if err != nil {
			t.Errorf("cleanup: %v", err)
			return
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		for _, s := range []string{
			`SET LOCAL sentrix.allow_ledger_purge = 'on'`,
			`DELETE FROM order_returns WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM stock_reservations WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM outbox_events WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_snapshots WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_ledger WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_balances WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM marketplace_fee_details WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM order_items WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM orders WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM product_variants WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM products WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM warehouses WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM merchants WHERE id = '` + merchant + `' AND name = 'order-stock-test'`,
		} {
			if _, err := tx.Exec(context.Background(), s); err != nil {
				t.Errorf("cleanup %q: %v", s, err)
				return
			}
		}
		if err := tx.Commit(context.Background()); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	// SUSPENDED: the running API's background loops (orders, scheduler, Insight)
	// only process ACTIVE merchants, so they never touch the test data.
	exec(`INSERT INTO merchants (id, name, status) VALUES ($1, 'order-stock-test', 'SUSPENDED')`, merchant)
	exec(`INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'WH-T', 'Gudang Tes')`, warehouse, merchant)
	exec(`INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, 'OST', 'Produk Tes')`, product, merchant)
	exec(`INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, 'OST-01')`, variant, merchant, product)

	engine := NewStockStore(pool)
	post := func(m repositories.MovementInput) {
		t.Helper()
		if _, _, err := engine.Post(ctx, merchant, []repositories.MovementInput{m}, nil); err != nil {
			t.Fatal(err)
		}
	}
	post(repositories.MovementInput{WarehouseID: warehouse, VariantID: variant, Type: ledger.OpeningBalance, Quantity: 10,
		Deltas: ledger.Deltas{OnHand: 10}, ReferenceType: "TEST", ReferenceID: "open", IdempotencyKey: "ost-open", ActorType: "SYSTEM"})

	store := NewOrderStockStore(pool)
	since, err := store.Baseline(ctx, merchant)
	if err != nil {
		t.Fatal(err)
	}

	order := func(n string) string { return "7f3e2a10-0000-4000-8000-00000000e00" + n }
	addOrder := func(n, sn, status string, placed time.Time, qty int) {
		t.Helper()
		exec(`INSERT INTO orders (id, merchant_id, sales_channel_id, warehouse_id, external_order_sn, order_status, order_date, raw_payload)
		      VALUES ($1, $2, $3, $4, $5, $6::varchar, $7::timestamptz, jsonb_build_object('create_time', extract(epoch FROM $7::timestamptz)::bigint))`,
			order(n), merchant, shopee, warehouse, sn, status, placed)
		exec(`INSERT INTO order_items (id, merchant_id, order_id, variant_id, product_name, quantity, original_price, deal_price, seller_discount, created_at)
		      VALUES (gen_random_uuid(), $1, $2, $3, 'Produk Tes', $4, 10000, 10000, 0, now())`, merchant, order(n), variant, qty)
	}
	setStatus := func(n, status string) {
		t.Helper()
		exec(`UPDATE orders SET order_status = $2 WHERE id = $1`, order(n), status)
	}
	bal := func() (onHand, reserved, damaged int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT on_hand, reserved, damaged FROM inventory_balances WHERE merchant_id = $1 AND variant_id = $2`,
			merchant, variant).Scan(&onHand, &reserved, &damaged); err != nil {
			t.Fatal(err)
		}
		return
	}
	apply := func(step string) OrderStockResult {
		t.Helper()
		res, err := store.Apply(ctx, merchant)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		return res
	}
	want := func(step string, onHand, reserved int) {
		t.Helper()
		if oh, rs, _ := bal(); oh != onHand || rs != reserved {
			t.Fatalf("%s: on_hand %d reserved %d, want %d / %d", step, oh, rs, onHand, reserved)
		}
	}
	holdStatus := func(n string) (status string, expires time.Time) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT status, expires_at FROM stock_reservations WHERE merchant_id = $1 AND order_ref = $2`,
			merchant, order(n)).Scan(&status, &expires); err != nil {
			t.Fatalf("hold of order %s: %v", n, err)
		}
		return
	}

	placed := since.Add(time.Minute)
	addOrder("1", "OST-OLD", "COMPLETED", since.Add(-24*time.Hour), 3) // before baseline: ignored
	addOrder("2", "OST-A", "UNPAID", placed, 2)

	// An open order holds stock; on_hand stays.
	if res := apply("hold"); res.Reserved != 1 || len(res.VariantIDs) != 1 {
		t.Fatalf("hold: %+v", res)
	}
	want("hold", 10, 2)
	if st, exp := holdStatus("2"); st != "PENDING" || exp.Before(placed.Add(71*time.Hour)) {
		t.Fatalf("unpaid hold: %s until %s", st, exp)
	}
	if res := apply("repeat"); res.Changed() {
		t.Fatalf("repeat pass changed stock: %+v", res)
	}

	// The hold is listed with its order number and cannot be committed by hand
	// (the order lifecycle commits it when the order ships).
	holds, err := engine.ListReservations(ctx, merchant, repositories.ReservationFilter{OrderRef: "OST-A", Limit: 10})
	if err != nil || len(holds) != 1 || holds[0].OrderSN != "OST-A" || !holds[0].OrderManaged || holds[0].ProductName != "Produk Tes" {
		t.Fatalf("order hold listing: %+v, %v", holds, err)
	}
	if _, err := engine.Transition(ctx, merchant, holds[0].ID, ledger.ReservationCommitted, "USER", "tester"); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("manual commit of an order hold must be refused, got %v", err)
	}
	want("manual commit refused", 10, 2)

	// Paid: the hold lasts until the ship-by deadline plus grace.
	setStatus("2", "READY_TO_SHIP")
	exec(`UPDATE orders SET ship_by_at = $2 WHERE id = $1`, order("2"), placed.Add(48*time.Hour))
	apply("paid")
	if _, exp := holdStatus("2"); exp.Before(placed.Add(48*time.Hour + 95*time.Hour)) {
		t.Fatalf("paid hold not extended: %s", exp)
	}

	// Shipped: on_hand and reserved both drop.
	setStatus("2", "SHIPPED")
	if res := apply("ship"); res.Committed != 1 {
		t.Fatalf("ship: %+v", res)
	}
	want("ship", 8, 0)
	if st, _ := holdStatus("2"); st != "COMMITTED" {
		t.Fatalf("hold after shipping: %s", st)
	}

	// Cancelled before shipping: the hold is released.
	addOrder("3", "OST-B", "PROCESSED", placed, 3)
	apply("hold B")
	want("hold B", 8, 3)
	setStatus("3", "CANCELLED")
	if res := apply("cancel B"); res.Released != 1 {
		t.Fatalf("cancel B: %+v", res)
	}
	want("cancel B", 8, 0)

	// First seen shipped (no hold): only on_hand drops.
	addOrder("4", "OST-C", "SHIPPED", placed, 1)
	if res := apply("ship C"); res.Committed != 1 {
		t.Fatalf("ship C: %+v", res)
	}
	want("ship C", 7, 0)

	// A deduction made at payment by the earlier rule is reversed when the
	// order is cancelled before shipping.
	addOrder("5", "OST-D", "READY_TO_SHIP", placed, 1)
	post(repositories.MovementInput{WarehouseID: warehouse, VariantID: variant, Type: ledger.SalesCommit, Quantity: 1,
		Deltas: ledger.Deltas{OnHand: -1}, ReferenceType: "MARKETPLACE_ORDER", ReferenceID: order("5"),
		IdempotencyKey: "order-deduct|" + order("5") + "|" + variant, ActorType: "CHANNEL"})
	if res := apply("legacy D"); res.Changed() {
		t.Fatalf("legacy deduction must not be held again: %+v", res)
	}
	want("legacy D", 6, 0)
	setStatus("5", "CANCELLED")
	if res := apply("cancel D"); res.Restocked != 1 {
		t.Fatalf("cancel D: %+v", res)
	}
	want("cancel D", 7, 0)

	// An order larger than the stock is held anyway (the sale happened):
	// reserved exceeds on_hand and available is 0 until it is resolved.
	addOrder("6", "OST-E", "READY_TO_SHIP", placed, 50)
	apply("oversold")
	want("oversold", 7, 50)
	if avail := ledger.AvailableToSell(ledger.Balance{OnHand: 7, Reserved: 50}); avail != 0 {
		t.Fatalf("available %d", avail)
	}
	setStatus("6", "CANCELLED")
	apply("cancel oversold")
	want("cancel oversold", 7, 0)

	// A shipped order is returned: the line waits for receipt, stock unchanged.
	setStatus("2", "TO_RETURN")
	if res := apply("return A"); res.ReturnsOpened != 1 || res.Changed() {
		t.Fatalf("return A: %+v", res)
	}
	want("return A", 7, 0)
	returns := NewOrderReturnStore(pool)
	list, err := returns.ListReturns(ctx, merchant, "AWAITING", 10)
	if err != nil || len(list) != 1 || list[0].QtyExpected != 2 || list[0].Source != "RETURN" || list[0].WarehouseID != warehouse {
		t.Fatalf("awaiting returns: %+v, %v", list, err)
	}

	// Inspection: 1 sellable, 1 damaged. on_hand +1, damaged +1.
	got, err := returns.ReceiveReturn(ctx, merchant, list[0].ID, repositories.ReceiveReturnInput{Sellable: 1, Damaged: 1, ActorID: "tester"})
	if err != nil || got.Status != "RECEIVED" {
		t.Fatalf("receive: %+v, %v", got, err)
	}
	if oh, rs, dm := bal(); oh != 8 || rs != 0 || dm != 1 {
		t.Fatalf("after receipt: on_hand %d reserved %d damaged %d, want 8 / 0 / 1", oh, rs, dm)
	}
	if _, err := returns.ReceiveReturn(ctx, merchant, list[0].ID, repositories.ReceiveReturnInput{Sellable: 1}); err == nil {
		t.Fatal("a return can be received once")
	}

	// The ledger explains every bucket.
	var sumOH, sumRes, sumDam int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(on_hand_delta), 0), COALESCE(sum(reserved_delta), 0), COALESCE(sum(damaged_delta), 0)
		FROM inventory_ledger WHERE merchant_id = $1`, merchant).Scan(&sumOH, &sumRes, &sumDam); err != nil {
		t.Fatal(err)
	}
	if oh, rs, dm := bal(); sumOH != oh || sumRes != rs || sumDam != dm {
		t.Fatalf("ledger %d/%d/%d does not explain balance %d/%d/%d", sumOH, sumRes, sumDam, oh, rs, dm)
	}

	// The daily check sees nothing missing or pending.
	rep, err := store.DailyReport(ctx, merchant, 14)
	if err != nil {
		t.Fatal(err)
	}
	var shipped, committed, missing, pending int
	for _, d := range rep.Days {
		shipped += d.ShippedLines
		committed += d.CommittedLines
		missing += d.MissingLines
		pending += d.CancelPending
	}
	if shipped != 2 || committed != 2 || missing != 0 || pending != 0 || rep.StaleMissing != 0 {
		t.Fatalf("daily report %+v: shipped %d committed %d missing %d pending %d", rep, shipped, committed, missing, pending)
	}

	// Orders the channel refunded and completed without a return: one completed after the
	// baseline, one before it, and two partial refunds of which one had goods sent back.
	refunded := func(n, sn string, completed time.Time, refund, returnShipping int) {
		t.Helper()
		addOrder(n, sn, "COMPLETED", since.Add(-240*time.Hour), 2)
		exec(`UPDATE orders SET status_updated_at = $2 WHERE id = $1`, order(n), completed)
		exec(`INSERT INTO marketplace_fee_details (id, merchant_id, order_id, sales_channel_id, source_endpoint, refund_amount, reverse_shipping_fee)
		      VALUES (gen_random_uuid(), $1, $2, $3, 'get_escrow_detail', $4, $5)`, merchant, order(n), shopee, refund, returnShipping)
	}
	refunded("7", "OST-R1", since.Add(time.Hour), 20000, 0)
	refunded("8", "OST-R2", since.Add(-time.Hour), 20000, 5000)
	refunded("9", "OST-R3", since.Add(time.Hour), 5000, 5000)
	refunded("a", "OST-R4", since.Add(time.Hour), 5000, 0)
	onHand, _, _ := bal()
	if res := apply("refunds"); res.ReturnsOpened != 3 || res.Changed() {
		t.Fatalf("refunds: %+v", res)
	}
	if res := apply("refunds again"); res.ReturnsOpened != 0 {
		t.Fatalf("refunds opened twice: %+v", res)
	}
	list, err = returns.ListReturns(ctx, merchant, "AWAITING", 10)
	if err != nil {
		t.Fatal(err)
	}
	adds := map[string]bool{}
	for _, r := range list {
		adds[r.OrderSN] = r.AddsStock
		if _, err := returns.ReceiveReturn(ctx, merchant, r.ID, repositories.ReceiveReturnInput{Sellable: 1, Damaged: 1, ActorID: "tester"}); err != nil {
			t.Fatalf("receive %s: %v", r.OrderSN, err)
		}
	}
	if len(adds) != 3 || !adds["OST-R1"] || adds["OST-R2"] || !adds["OST-R3"] {
		t.Fatalf("refunded orders awaiting receipt: %v", adds)
	}
	// Two of the three add one sellable unit each; the third was in the opening stock.
	if oh, _, _ := bal(); oh != onHand+2 {
		t.Fatalf("on hand %d after the refunds, want %d", oh, onHand+2)
	}
}
