package backoffice

import (
	"context"
	"os"
	"testing"
	"time"

	"sentrix/api/internal/infrastructure/persistence/postgres"
)

// TestRetentionAgainstDatabase runs the retention job on a throwaway QA
// merchant only. It needs SENTRIX_RETENTION_TEST_DSN and a merchant id in
// SENTRIX_RETENTION_TEST_MERCHANT (fixtures are created and removed here).
func TestRetentionAgainstDatabase(t *testing.T) {
	dsn, mid := os.Getenv("SENTRIX_RETENTION_TEST_DSN"), os.Getenv("SENTRIX_RETENTION_TEST_MERCHANT")
	if dsn == "" || mid == "" {
		t.Skip("set SENTRIX_RETENTION_TEST_DSN and SENTRIX_RETENTION_TEST_MERCHANT")
	}
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := EnsureSchema(ctx, pool); err != nil { // idempotent, as at API startup
		t.Fatal(err)
	}
	m := New(pool)
	must := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	cleanup := func() {
		must(`DELETE FROM orders WHERE merchant_id = $1`, mid)
		must(`SET sentrix.allow_ledger_purge = 'on'`)
		must(`DELETE FROM inventory_ledger WHERE merchant_id = $1`, mid)
		must(`RESET sentrix.allow_ledger_purge`)
		must(`DELETE FROM inventory_balances WHERE merchant_id = $1`, mid)
		must(`DELETE FROM product_variants WHERE merchant_id = $1`, mid)
		must(`DELETE FROM products WHERE merchant_id = $1`, mid)
		must(`DELETE FROM warehouses WHERE merchant_id = $1`, mid)
		must(`DELETE FROM subscribe.retention_runs WHERE merchant_id = $1`, mid)
		must(`DELETE FROM subscribe.subscriptions WHERE merchant_id = $1`, mid)
	}
	cleanup()
	defer cleanup()

	// Fixtures: FREE plan (2 months), one variant with three movements and three orders.
	must(`INSERT INTO subscribe.subscriptions (merchant_id, plan_id, expires_at) SELECT $1, id, now() + interval '1 year' FROM subscribe.plans WHERE code = 'FREE'`, mid)
	wh, prod, vr := "0e0e0e0e-0000-4000-8000-0000000000c1", "0e0e0e0e-0000-4000-8000-0000000000c2", "0e0e0e0e-0000-4000-8000-0000000000c3"
	must(`INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'QA-WH', 'QA WH')`, wh, mid)
	must(`INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, 'QA-P', 'QA Product')`, prod, mid)
	must(`INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, 'QA-V')`, vr, mid, prod)
	ins := func(age time.Duration, mt string, delta, after int, key string) {
		must(`INSERT INTO inventory_ledger (id, merchant_id, warehouse_id, variant_id, movement_type, quantity, on_hand_delta, reserved_delta,
			damaged_delta, incoming_delta, on_hand_after, reserved_after, damaged_after, reference_type, reference_id, idempotency_key, actor_type, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, 0, 0, 0, $7, 0, 0, 'QA', $8, $8, 'SYSTEM', now() - $9::interval)`,
			mid, wh, vr, mt, abs(delta), delta, after, key, age.String())
	}
	ins(90*24*time.Hour, "PURCHASE_RECEIPT", 10, 10, "qa-1")
	ins(80*24*time.Hour, "STOCK_LOSS", -3, 7, "qa-2")
	ins(10*24*time.Hour, "PURCHASE_RECEIPT", 5, 12, "qa-3")
	var ch string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM sales_channels LIMIT 1`).Scan(&ch); err != nil {
		t.Fatal(err)
	}
	order := func(sn, status string, age time.Duration) {
		must(`INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date) VALUES (gen_random_uuid(), $1, $2, $3, $4, now() - $5::interval)`,
			mid, ch, sn, status, age.String())
	}
	order("QA-OLD-DONE", "COMPLETED", 90*24*time.Hour)
	order("QA-OLD-SHIPPING", "SHIPPED", 90*24*time.Hour)
	order("QA-NEW-DONE", "COMPLETED", 10*24*time.Hour)

	// Dry run: counts only, nothing removed.
	runs, err := m.RunRetention(ctx, false, nil, mid)
	if err != nil || len(runs) != 1 || runs[0].Error != "" {
		t.Fatalf("dry run: %v %+v", err, runs)
	}
	if runs[0].Counts["orders"] != 1 || runs[0].Counts["stock_movements"] != 2 {
		t.Fatalf("dry run counts: %+v", runs[0].Counts)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM inventory_ledger WHERE merchant_id = $1`, mid).Scan(&n)
	if n != 3 {
		t.Fatalf("dry run changed the ledger: %d rows", n)
	}

	// Apply.
	runs, err = m.RunRetention(ctx, true, nil, mid)
	if err != nil || runs[0].Error != "" {
		t.Fatalf("apply: %v %+v", err, runs)
	}
	t.Logf("applied counts: %+v", runs[0].Counts)
	var sumDelta, lastAfter, rows, openings int
	_ = pool.QueryRow(ctx, `SELECT COALESCE(sum(on_hand_delta),0), count(*), count(*) FILTER (WHERE movement_type='OPENING_BALANCE') FROM inventory_ledger WHERE merchant_id = $1`, mid).Scan(&sumDelta, &rows, &openings)
	_ = pool.QueryRow(ctx, `SELECT on_hand_after FROM inventory_ledger WHERE merchant_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`, mid).Scan(&lastAfter)
	if rows != 2 || openings != 1 || sumDelta != 12 || lastAfter != 12 {
		t.Fatalf("ledger after compaction: rows=%d openings=%d sum=%d last_after=%d (want 2/1/12/12)", rows, openings, sumDelta, lastAfter)
	}
	var sns []string
	r, _ := pool.Query(ctx, `SELECT external_order_sn FROM orders WHERE merchant_id = $1 ORDER BY 1`, mid)
	for r.Next() {
		var s string
		_ = r.Scan(&s)
		sns = append(sns, s)
	}
	r.Close()
	if len(sns) != 2 || sns[0] != "QA-NEW-DONE" || sns[1] != "QA-OLD-SHIPPING" {
		t.Fatalf("orders kept: %v (want new completed + old in-progress)", sns)
	}
	// Without a filter the run covers every merchant that has a retention plan
	// (dry run here, so other merchants are only counted).
	all, err := m.RunRetention(ctx, false, nil)
	if err != nil || len(all) == 0 {
		t.Fatalf("unfiltered run found no merchants: %v", err)
	}
	// Second run is a no-op (the opening balance is not compacted again).
	runs, _ = m.RunRetention(ctx, true, nil, mid)
	if runs[0].Counts["stock_movements"] != 0 || runs[0].Counts["orders"] != 0 {
		t.Fatalf("second run not idempotent: %+v", runs[0].Counts)
	}
	// The ledger stays append-only outside retention.
	if _, err := pool.Exec(ctx, `DELETE FROM inventory_ledger WHERE merchant_id = $1`, mid); err == nil {
		t.Fatal("ledger delete outside retention must be refused")
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
