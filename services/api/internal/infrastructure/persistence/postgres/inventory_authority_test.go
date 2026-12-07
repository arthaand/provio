package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestInventoryAuthority covers audit fixes F-01/F-03: a channel stock
// difference becomes one INVENTORY_MISMATCH conflict and never changes the
// balance.
func TestInventoryAuthority(t *testing.T) {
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
	if err := EnsureInventoryAuthoritySchema(ctx, pool); err != nil {
		t.Fatal(err)
	}

	const (
		merchant  = "7f3e2a10-0000-4000-8000-00000000a5c1"
		warehouse = "7f3e2a10-0000-4000-8000-00000000a5c2"
		product   = "7f3e2a10-0000-4000-8000-00000000a5c3"
		variant   = "7f3e2a10-0000-4000-8000-00000000a5c4"
		balance   = "7f3e2a10-0000-4000-8000-00000000a5c5"
		account   = "7f3e2a10-0000-4000-8000-00000000a5c6"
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
			`DELETE FROM sync_conflicts WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_ledger WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM inventory_balances WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM product_variants WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM products WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM warehouses WHERE merchant_id = '` + merchant + `'`,
			`DELETE FROM merchants WHERE id = '` + merchant + `' AND name = 'inventory-authority-test'`,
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
	exec(`INSERT INTO merchants (id, name, status) VALUES ($1, 'inventory-authority-test', 'SUSPENDED')`, merchant)
	exec(`INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'WH-A', 'Gudang Tes')`, warehouse, merchant)
	exec(`INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, 'IAT', 'Produk Tes')`, product, merchant)
	exec(`INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, 'IAT-01')`, variant, merchant, product)
	exec(`INSERT INTO inventory_balances (id, merchant_id, warehouse_id, variant_id, on_hand, reserved)
	      VALUES ($1, $2, $3, $4, 10, 3)`, balance, merchant, warehouse, variant)

	observe := func(channelQty int) {
		t.Helper()
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			return recordInventoryMismatch(ctx, tx, inventoryMismatch{
				MerchantID: merchant, ChannelCode: "SHOPEE", ChannelAccountID: account,
				ProductID: product, VariantID: variant, InternalSKU: "IAT-01", ChannelAvailable: channelQty,
			})
		}); err != nil {
			t.Fatal(err)
		}
	}
	conflicts := func() (open, resolved int, source string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE status = 'OPEN'),
			       count(*) FILTER (WHERE status = 'RESOLVED' AND resolution_strategy = 'AUTO_MATCHED'),
			       COALESCE(max(source_value::text) FILTER (WHERE status = 'OPEN'), '')
			FROM sync_conflicts WHERE merchant_id = $1 AND conflict_type = 'INVENTORY_MISMATCH'`, merchant).Scan(&open, &resolved, &source); err != nil {
			t.Fatal(err)
		}
		return
	}

	// SENTRIX available = 10 - 3 = 7. The channel says 50: one open conflict.
	observe(50)
	observe(45) // still different: same conflict, latest figure
	if open, _, src := conflicts(); open != 1 || src != "45" {
		t.Fatalf("want 1 open conflict with source 45, got %d (%s)", open, src)
	}
	// The channel matches SENTRIX again: closed automatically.
	observe(7)
	if open, resolved, _ := conflicts(); open != 0 || resolved != 1 {
		t.Fatalf("want conflict auto-resolved, got open %d resolved %d", open, resolved)
	}
}
