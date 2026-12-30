package workers

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/health"
)

// The health snapshot reports every stream and the oversold balances that
// drive the oversell alert.
func TestHealthReportsOversold(t *testing.T) {
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var merchant, warehouse, product, variant string
	for _, p := range []*string{&merchant, &warehouse, &product, &variant} {
		if err := pool.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(p); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v: %s", err, sql)
		}
	}
	exec(`INSERT INTO identity.merchants (id, name, status) VALUES ($1, 'health-test', 'SUSPENDED')`, merchant)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.merchants WHERE id = $1`, merchant)
	})
	exec(`INSERT INTO inventory.warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'WH-H', 'Health')`, warehouse, merchant)
	exec(`INSERT INTO inventory.products (id, merchant_id, internal_sku, name) VALUES ($1, $2, 'HLT', 'Health')`, product, merchant)
	exec(`INSERT INTO inventory.product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, 'HLT-01')`, variant, merchant, product)
	exec(`INSERT INTO inventory.inventory_balances (id, merchant_id, warehouse_id, variant_id, on_hand, reserved)
	      VALUES (gen_random_uuid(), $1, $2, $3, 1, 2)`, merchant, warehouse, variant)

	h, err := Health(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if h.OversoldBalances < 1 {
		t.Fatalf("oversold balances = %d", h.OversoldBalances)
	}
	over, err := OversoldByMerchant(ctx, pool)
	if err != nil || over[merchant] != 1 {
		t.Fatalf("oversold by merchant = %v, %v", over, err)
	}

	// Per-module health: the oversell makes inventory degraded, the other
	// core modules still answer.
	off := func() bool { return false }
	rep := health.Run(ctx, 4*time.Second, CoreChecks(pool, off))
	byModule := map[string]health.Check{}
	for _, c := range rep.Modules {
		byModule[c.Module] = c
	}
	if inv := byModule["inventory"]; inv.Status != health.Degraded || !strings.Contains(inv.Reason, "oversell") {
		t.Fatalf("inventory health = %+v", inv)
	}
	if len(rep.Modules) != 3 || byModule["commerce"].Status == health.Down || byModule["synchub"].Status == health.Down {
		t.Fatalf("core health = %+v", rep)
	}
}
