package finance

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/infrastructure/persistence/postgres"
	"sentrix/api/internal/insight"
)

// Goods received back in sellable condition are no longer a cost of their order, in
// Finance, in the per-order profit and in Insight alike. Damaged ones still are.
func TestReceivedReturnLowersCostOnPostgres(t *testing.T) {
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
	if err := postgres.EnsureStockLifecycleSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var merchant, store, order, sn, variant, day string
	var qty int
	var cost float64
	if err := pool.QueryRow(ctx, `
		SELECT o.merchant_id::text, o.seller_store_id::text, o.id::text, o.external_order_sn, i.variant_id::text, (o.order_date AT TIME ZONE 'Asia/Jakarta')::date::text, i.quantity, v.cost_price::float8
		FROM inventory.orders o JOIN inventory.order_items i ON i.order_id = o.id JOIN inventory.product_variants v ON v.id = i.variant_id AND v.cost_price > 0
		WHERE o.order_status = 'COMPLETED' AND o.seller_store_id IS NOT NULL AND i.quantity >= 3
		  AND NOT EXISTS (SELECT 1 FROM inventory.order_returns r WHERE r.order_id = o.id)
		  AND (SELECT COUNT(*) FROM inventory.order_items x WHERE x.order_id = o.id AND x.variant_id = i.variant_id) = 1
		ORDER BY o.order_date DESC LIMIT 1`).Scan(&merchant, &store, &order, &sn, &variant, &day, &qty, &cost); err != nil {
		t.Skipf("no suitable order: %v", err)
	}
	m, ins, sc := New(pool), insight.New(pool), Scope{MerchantID: merchant, StoreID: store}
	figures := func() (overview, perOrder, report float64) {
		t.Helper()
		ov, err := m.GetOverview(ctx, sc, day, day)
		if err != nil {
			t.Fatal(err)
		}
		page, err := m.ListSettlementsWithProfit(ctx, sc, day, day, "", sn, 10, 0)
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("%d orders, %v", len(page.Items), err)
		}
		r, err := ins.ComparisonSummary(ctx, merchant, insight.ComparisonRequest{Granularity: insight.GranularityCustom, ComparisonMode: insight.CompareCustom,
			From: day, To: day, CompFrom: day, CompTo: day})
		if err != nil {
			t.Fatal(err)
		}
		return ov.COGS, page.Items[0].COGS, r.Current.COGS.Total
	}
	ov0, row0, rep0 := figures()
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory.order_returns (id, merchant_id, order_id, variant_id, channel_code, order_sn, source, qty_expected, qty_sellable, qty_damaged, status)
		VALUES (gen_random_uuid(), $1, $2, $3, 'SHOPEE', $4, 'RETURN', $5, 2, 1, 'RECEIVED')`, merchant, order, variant, sn, qty); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM inventory.order_returns WHERE order_id = $1`, order) })
	ov1, row1, rep1 := figures()
	for name, d := range map[string]float64{"overview": ov0 - ov1, "order": row0 - row1, "insight": rep0 - rep1} {
		if math.Abs(d-2*cost) > 1.5 {
			t.Errorf("%s: cost fell by %v, want two units of %v", name, d, cost)
		}
	}
}
