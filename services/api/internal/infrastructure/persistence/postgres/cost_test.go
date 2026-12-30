package postgres

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/purchasing"
	"PROVIO/api/internal/domain/costing"
	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/ports/repositories"
)

// TestHPPManagement covers HPP determination in PROViO Procure: import by
// parent SKU, manual edit, the moving average from a real goods receipt with
// PO discount, tax and shipping allocated (landed cost), the last purchase
// method, and the history of every change.
func TestHPPManagement(t *testing.T) {
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := EnsureCostManagementSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}

	const (
		merchant  = "7f3e2a10-0000-4000-8000-00000000b5c1"
		warehouse = "7f3e2a10-0000-4000-8000-00000000b5c2"
		product   = "7f3e2a10-0000-4000-8000-00000000b5c3"
		v1        = "7f3e2a10-0000-4000-8000-00000000b5a1"
		v2        = "7f3e2a10-0000-4000-8000-00000000b5a2"
		supplier  = "7f3e2a10-0000-4000-8000-00000000b5d1"
		po        = "7f3e2a10-0000-4000-8000-00000000b5e1"
		poItem1   = "7f3e2a10-0000-4000-8000-00000000b5e2"
		poItem2   = "7f3e2a10-0000-4000-8000-00000000b5e3"
		grn       = "7f3e2a10-0000-4000-8000-00000000b5f1"
		product2  = "7f3e2a10-0000-4000-8000-00000000b5c4"
		product3  = "7f3e2a10-0000-4000-8000-00000000b5c5"
		v3        = "7f3e2a10-0000-4000-8000-00000000b5a3"
		v4        = "7f3e2a10-0000-4000-8000-00000000b5a4"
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
			`SET LOCAL PROVIO.allow_ledger_purge = 'on'`,
			`DELETE FROM variant_cost_history WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM cost_settings WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM goods_receiving_items WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM goods_receivings WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM purchase_order_items WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM purchase_orders WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM suppliers WHERE merchant_id = '` + merchant + `'`,
			// audit_logs is append-only: rows stay, merchant_id is nulled by the FK.
			`DELETE FROM outbox_events WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_snapshots WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_ledger WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_balances WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM product_variants WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM products WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM warehouses WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM merchants WHERE id = '` + merchant + `' AND name = 'hpp-test'`,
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
	exec(`INSERT INTO merchants (id, name, status) VALUES ($1, 'hpp-test', 'SUSPENDED')`, merchant)
	exec(`INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'WH-HPP', 'Gudang HPP')`, warehouse, merchant)
	exec(`INSERT INTO products (id, merchant_id, internal_sku, name, category) VALUES ($1, $2, 'HPP-P', 'Produk HPP', 'Tas')`, product, merchant)
	exec(`INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, 'HPP-1'), ($4, $2, $3, 'HPP-2')`,
		v1, merchant, product, v2)
	if _, _, err := NewStockStore(pool).Post(ctx, merchant, []repositories.MovementInput{{
		WarehouseID: warehouse, VariantID: v1, Type: ledger.OpeningBalance, Quantity: 10, Deltas: ledger.Deltas{OnHand: 10},
		ReferenceType: "TEST", ReferenceID: "open", IdempotencyKey: "hpp-open", ActorType: "SYSTEM",
	}}, nil); err != nil {
		t.Fatal(err)
	}
	costOf := func(v string) float64 {
		t.Helper()
		var c float64
		if err := pool.QueryRow(ctx, `SELECT COALESCE(cost_price, 0)::float8 FROM product_variants WHERE id = $1`, v).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}

	store := NewCostStore(pool)

	// 1. Import by parent SKU sets every variant; an unknown SKU is reported.
	res, err := store.UpdateCosts(ctx, merchant, []repositories.CostUpdate{{SKU: "hpp-p", Cost: 5000}, {SKU: "NOPE", Cost: 1}},
		repositories.CostSourceImport, "impor awal", "")
	if err != nil || res.Updated != 2 || len(res.NotFound) != 1 {
		t.Fatalf("import: %+v %v", res, err)
	}
	// 2. Manual edit of one variant; the same value again changes nothing.
	if res, err = store.UpdateCosts(ctx, merchant, []repositories.CostUpdate{{VariantID: v1, Cost: 10000}}, repositories.CostSourceManual, "", ""); err != nil || res.Updated != 1 {
		t.Fatalf("manual: %+v %v", res, err)
	}
	if res, _ = store.UpdateCosts(ctx, merchant, []repositories.CostUpdate{{VariantID: v1, Cost: 10000}}, repositories.CostSourceManual, "", ""); res.Unchanged != 1 {
		t.Fatalf("unchanged: %+v", res)
	}

	// 3. A PO of 400.000 (V1 30 × 12.000, V2 4 × 10.000) with discount 40.000,
	//    tax 39.600 and shipping 20.000 is received: V1 30 good, V2 3 good + 1 damaged.
	exec(`INSERT INTO suppliers (id, merchant_id, code, name, contact_person, phone, email, address)
	      VALUES ($1, $2, 'SUP-HPP', 'Supplier HPP', 'Budi', '0800', 'sup@example.com', 'Jakarta')`, supplier, merchant)
	exec(`INSERT INTO purchase_orders (id, merchant_id, po_number, supplier_id, warehouse_id, expected_delivery_date,
	          subtotal, discount_amount, tax_amount, shipping_cost, total_amount, status)
	      VALUES ($1, $2, 'PO-HPP-1', $3, $4, CURRENT_DATE, 400000, 40000, 39600, 20000, 419600, 'ORDERED')`,
		po, merchant, supplier, warehouse)
	exec(`INSERT INTO purchase_order_items (id, merchant_id, po_id, variant_id, sku, ordered_qty, unit_cost, line_total)
	      VALUES ($1, $2, $3, $4, 'HPP-1', 30, 12000, 360000), ($5, $2, $3, $6, 'HPP-2', 4, 10000, 40000)`,
		poItem1, merchant, po, v1, poItem2, v2)
	if _, _, err := NewPurchasingStore(pool).PostGoodsReceiving(ctx, merchant, "", purchasing.GRNInput{
		ID: grn, POID: po, ReceivingDate: "2026-12-05",
		Lines: []purchasing.GRNLineInput{{POItemID: poItem1, CurrentReceived: 30}, {POItemID: poItem2, CurrentReceived: 4, DamagedQty: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	// Landed: V1 12.000 − 1.200 + 1.188 + 600 = 12.588; V2 10.000 − 1.000 + 990 + 500 = 10.490.
	// V1 moving average: (10 × 10.000 + 30 × 12.588) / 40 = 11.941.
	// V2 had no stock: the receipt sets the cost.
	if c1, c2 := costOf(v1), costOf(v2); c1 != 11941 || c2 != 10490 {
		t.Fatalf("after receipt: V1 %v (want 11941), V2 %v (want 10490)", c1, c2)
	}
	var landed float64
	if err := pool.QueryRow(ctx, `SELECT landed_unit_cost::float8 FROM goods_receiving_items WHERE grn_id = $1 AND variant_id = $2`, grn, v1).Scan(&landed); err != nil || landed != 12588 {
		t.Fatalf("landed cost on the GRN line: %v %v", landed, err)
	}

	page, err := store.ListCosts(ctx, merchant, repositories.CostFilter{Limit: 50})
	if err != nil || page.Total != 2 || page.Summary.WithCost != 2 || page.Summary.InventoryValue != 40*11941+3*10490 {
		t.Fatalf("list: %+v %v", page.Summary, err)
	}
	for _, r := range page.Items {
		if r.LastPurchaseCost == nil || r.LastGRN == "" || r.LastSupplier != "Supplier HPP" {
			t.Fatalf("last purchase of %s: %+v", r.SKU, r)
		}
	}

	// 4. The last purchase method / button copies the landed cost.
	if _, err := store.SaveCostSettings(ctx, merchant, costing.Settings{Method: costing.LastPurchase, IncludeTax: true, IncludeShipping: true}, ""); err != nil {
		t.Fatal(err)
	}
	if set, _ := store.GetCostSettings(ctx, merchant); set.Method != costing.LastPurchase {
		t.Fatalf("settings: %+v", set)
	}
	if res, err = store.ApplyLastPurchaseCosts(ctx, merchant, []string{v1}, ""); err != nil || res.Updated != 1 || costOf(v1) != 12588 {
		t.Fatalf("apply last purchase: %+v %v cost %v", res, err, costOf(v1))
	}

	// 5. "Apply to all": one HPP for SKUs with the same product name only.
	exec(`INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, 'HPP-L', 'Produk Lain'), ($3, $2, 'HPP-Q', '  produk   HPP ')`,
		product2, merchant, product3)
	exec(`INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, 'HPP-L1'), ($4, $2, $5, 'HPP-Q1')`,
		v3, merchant, product2, v4, product3)
	before1, before3 := costOf(v1), costOf(v3)
	if _, err := store.ApplyCostToAll(ctx, merchant, repositories.ApplyAllInput{VariantIDs: []string{v1, v3}, Cost: 7777, Scope: "SELECTED"}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("different product names must be refused, got %v", err)
	}
	if costOf(v1) != before1 || costOf(v3) != before3 {
		t.Fatal("a refused apply-all must change nothing")
	}
	// Same name written differently (case, spaces) is the same product name.
	all, err := store.ApplyCostToAll(ctx, merchant, repositories.ApplyAllInput{VariantIDs: []string{v2, v4}, Cost: 9000, Scope: "SELECTED"})
	if err != nil || all.Variants != 2 || costOf(v2) != 9000 || costOf(v4) != 9000 {
		t.Fatalf("apply to same-name SKUs: %+v %v", all, err)
	}
	// PRODUCT scope: every variant of the product of V1 (V1 and V2).
	all, err = store.ApplyCostToAll(ctx, merchant, repositories.ApplyAllInput{VariantIDs: []string{v1}, Cost: 12000, Scope: "PRODUCT"})
	if err != nil || all.Variants != 2 || all.ProductName != "Produk HPP" || costOf(v1) != 12000 || costOf(v2) != 12000 || costOf(v4) != 9000 {
		t.Fatalf("apply to all variants of the product: %+v %v (v4 %v)", all, err, costOf(v4))
	}

	// 5. Every change is in the history, newest first, with its source.
	hist, err := store.ListCostHistory(ctx, merchant, v1, 50)
	if err != nil || len(hist) != 5 {
		t.Fatalf("history of V1: %d rows, %v", len(hist), err)
	}
	want := []string{repositories.CostSourceManual, repositories.CostSourceLastPurchase, repositories.CostSourceGRNAverage, repositories.CostSourceManual, repositories.CostSourceImport}
	for i, h := range hist {
		if h.Source != want[i] {
			t.Fatalf("history[%d] = %s, want %s", i, h.Source, want[i])
		}
	}
	if g := hist[2]; g.Qty == nil || *g.Qty != 30 || g.StockBefore == nil || *g.StockBefore != 10 || g.ReferenceID == "" {
		t.Fatalf("receipt history row: %+v", g)
	}

	// 6. A deleted (archived) product is neither listed nor counted.
	exec(`UPDATE products SET status = 'ARCHIVED' WHERE id = $1`, product2)
	exec(`UPDATE product_variants SET status = 'ARCHIVED' WHERE product_id = $1`, product2)
	page, err = store.ListCosts(ctx, merchant, repositories.CostFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range page.Items {
		if r.VariantID == v3 {
			t.Fatalf("archived product %s is still listed", r.SKU)
		}
	}
	if page.Total != 3 || page.Summary.TotalSKUs != 3 {
		t.Fatalf("archived product still counted: total %d, summary %d", page.Total, page.Summary.TotalSKUs)
	}
}
