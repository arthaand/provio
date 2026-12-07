package postgres

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/stockopname"
	"sentrix/api/internal/domain/ledger"
	"sentrix/api/internal/ports/repositories"
)

// TestStockOpnameFlow covers a physical count end to end: snapshot, blind
// counting, scanning (including a SKU not on the sheet), a sale during the
// count that must not become a false variance, overlap protection, approval
// through the Inventory Engine, and a ledger that still explains every balance.
func TestStockOpnameFlow(t *testing.T) {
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
	if err := EnsureStockOpnameSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}

	const (
		merchant  = "7f3e2a10-0000-4000-8000-00000000c5c1"
		warehouse = "7f3e2a10-0000-4000-8000-00000000c5c2"
		product   = "7f3e2a10-0000-4000-8000-00000000c5c3"
		varA      = "7f3e2a10-0000-4000-8000-00000000c5a1"
		varB      = "7f3e2a10-0000-4000-8000-00000000c5b1"
		varC      = "7f3e2a10-0000-4000-8000-00000000c5d1"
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
			`DELETE FROM stock_opname_items WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM stock_opnames WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM outbox_events WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_snapshots WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_ledger WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_balances WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM product_variants WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM products WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM warehouses WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM merchants WHERE id = '` + merchant + `' AND name = 'stock-opname-test'`,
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
	exec(`INSERT INTO merchants (id, name, status) VALUES ($1, 'stock-opname-test', 'SUSPENDED')`, merchant)
	exec(`INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'WH-OPN', 'Gudang Opname')`, warehouse, merchant)
	exec(`INSERT INTO products (id, merchant_id, internal_sku, name, category) VALUES ($1, $2, 'OPN', 'Produk Opname', 'Tas')`, product, merchant)
	for sku, id := range map[string]string{"OPN-A": varA, "OPN-B": varB, "OPN-C": varC} {
		exec(`INSERT INTO product_variants (id, merchant_id, product_id, sku, barcode) VALUES ($1, $2, $3, $4, $5)`,
			id, merchant, product, sku, "899"+sku[4:])
	}
	engine := NewStockStore(pool)
	post := func(variant string, delta int, key string) {
		t.Helper()
		mt, qty := ledger.StockAdjustment, delta
		if qty < 0 {
			qty = -qty
		}
		if key == "open" {
			mt = ledger.OpeningBalance
		}
		if _, _, err := engine.Post(ctx, merchant, []repositories.MovementInput{{
			WarehouseID: warehouse, VariantID: variant, Type: mt, Quantity: qty, Deltas: ledger.Deltas{OnHand: delta},
			ReferenceType: "TEST", ReferenceID: key, IdempotencyKey: "opn-" + key + "-" + variant, ActorType: "SYSTEM",
		}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	post(varA, 10, "open")
	post(varB, 5, "open")
	onHand := func(variant string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT COALESCE((SELECT on_hand FROM inventory_balances WHERE merchant_id = $1 AND variant_id = $2), -1)`,
			merchant, variant).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	store := NewStockOpnameStore(pool)
	svc := stockopname.NewService(store)

	// 1. A full count snapshots every stocked SKU of the warehouse (not C).
	op, err := svc.Create(ctx, merchant, repositories.CreateOpnameInput{WarehouseID: warehouse, Type: "FULL_OPNAME", BlindCount: true})
	if err != nil {
		t.Fatal(err)
	}
	if op.TotalItems != 2 || op.Status != "IN_PROGRESS" || op.OpnameNo == "" {
		t.Fatalf("created: %+v", op)
	}
	// SKUs in an open session cannot be counted in a second one.
	if _, err := svc.Create(ctx, merchant, repositories.CreateOpnameInput{WarehouseID: warehouse, Type: "CYCLE_COUNT"}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("overlapping count must be refused, got %v", err)
	}

	// 2. Blind count: counters do not see system quantities.
	d, err := svc.Get(ctx, merchant, op.ID)
	if err != nil || len(d.Items) != 2 || d.Items[0].SystemQty != nil || !d.VarianceHidden {
		t.Fatalf("blind detail: %+v, %v", d, err)
	}
	itemOf := func(sku string) repositories.OpnameItem {
		for _, it := range d.Items {
			if it.SKU == sku {
				return it
			}
		}
		t.Fatalf("no item %s", sku)
		return repositories.OpnameItem{}
	}

	// 3. A is counted at 8 while the system shows 10 (variance −2); then 3
	//    units ship. The variance stays −2: on_hand becomes 7 − 2 = 5.
	eight := 8
	if _, err := svc.Count(ctx, merchant, op.ID, itemOf("OPN-A").ID, &eight, "rak A1", ""); err != nil {
		t.Fatal(err)
	}
	post(varA, -3, "sale")

	// 4. B is scanned by barcode 6 times (variance +1); C, not on the sheet,
	//    is found on the shelf and added.
	if _, _, err := svc.Scan(ctx, merchant, op.ID, "899B", 6, ""); err != nil {
		t.Fatal(err)
	}
	it, added, err := svc.Scan(ctx, merchant, op.ID, "opn-c", 0, "")
	if err != nil || !added || *it.CountedQty != 1 {
		t.Fatalf("scan unlisted SKU: %+v added=%v %v", it, added, err)
	}

	// 5. Submit; counting is closed while the count waits for approval.
	if op, _, err = svc.Submit(ctx, merchant, op.ID, ""); err != nil || op.Status != "PENDING_APPROVAL" || op.VarianceHidden {
		t.Fatalf("submit: %+v %v", op, err)
	}
	if op.VarianceItems != 3 || op.SurplusUnits != 2 || op.ShortageUnits != 2 {
		t.Fatalf("variance summary: %+v", op)
	}
	if _, err := svc.Count(ctx, merchant, op.ID, itemOf("OPN-A").ID, &eight, "", ""); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("counting a submitted count must be refused, got %v", err)
	}

	// 6. Approve: variances are posted once through the engine.
	op, changed, err := svc.Approve(ctx, merchant, op.ID, "", "cocok dengan rak")
	if err != nil || op.Status != "COMPLETED" || len(changed) != 3 {
		t.Fatalf("approve: %+v changed=%v %v", op, changed, err)
	}
	if a, b, c := onHand(varA), onHand(varB), onHand(varC); a != 5 || b != 6 || c != 1 {
		t.Fatalf("after approval: A=%d B=%d C=%d, want 5/6/1", a, b, c)
	}
	if _, _, err := svc.Approve(ctx, merchant, op.ID, "", ""); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("a count is approved once, got %v", err)
	}
	var adjustments int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inventory_ledger WHERE merchant_id = $1 AND reference_type = 'STOCK_OPNAME'
		AND movement_type = 'STOCK_COUNT_ADJUSTMENT' AND reference_id = $2`, merchant, op.OpnameNo).Scan(&adjustments); err != nil || adjustments != 3 {
		t.Fatalf("adjustment entries %d, %v", adjustments, err)
	}

	// 7. The ledger explains every balance.
	var bad int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM inventory_balances b
		WHERE b.merchant_id = $1 AND b.on_hand <> (SELECT COALESCE(sum(on_hand_delta), 0) FROM inventory_ledger e
		      WHERE e.merchant_id = b.merchant_id AND e.warehouse_id = b.warehouse_id AND e.variant_id = b.variant_id)`,
		merchant).Scan(&bad); err != nil || bad != 0 {
		t.Fatalf("%d balances not explained by the ledger (%v)", bad, err)
	}
}
