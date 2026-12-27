package finance

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestUpcomingFeesOnPostgres needs a disposable database with Shopee orders.
func TestUpcomingFeesOnPostgres(t *testing.T) {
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
	var merchant, store string
	var day time.Time
	if err := pool.QueryRow(ctx, `
		SELECT o.merchant_id::text, o.seller_store_id::text, MAX(o.order_date) FROM inventory.orders o JOIN inventory.marketplace_fee_details f ON f.order_id = o.id
		WHERE o.seller_store_id IS NOT NULL AND f.escrow_amount > 0 GROUP BY 1, 2 HAVING COUNT(*) FILTER (WHERE o.order_status = 'COMPLETED') > 250
		ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &store, &day); err != nil {
		t.Skipf("no settled orders: %v", err)
	}
	from, to := day.Add(-48*time.Hour), day.Add(time.Second)
	m, stores := New(pool), []string{store}
	set := func(program string) {
		t.Helper()
		// Every completed order paid 2% to affiliates and 500 for the shipping program;
		// every open one nothing so far.
		if _, err := pool.Exec(ctx, `
			UPDATE inventory.marketplace_fee_details f SET processing_fee = 1250, refund_amount = 0,
			       affiliate_fee = CASE WHEN o.order_status = 'COMPLETED' THEN s.amount * 0.02 ELSE 0 END,
			       shipping_program_fee = CASE WHEN o.order_status = 'COMPLETED' THEN `+program+` ELSE 0 END
			FROM inventory.orders o, LATERAL (SELECT SUM(quantity * deal_price) AS amount FROM inventory.order_items WHERE order_id = o.id) s
			WHERE f.order_id = o.id AND o.seller_store_id = $1`, store); err != nil {
			t.Fatal(err)
		}
	}
	set("500")
	var orders int
	var sales float64
	if err := pool.QueryRow(ctx, `SELECT COUNT(DISTINCT o.id), COALESCE(SUM(i.quantity * i.deal_price), 0)::float8 FROM inventory.orders o
		JOIN inventory.marketplace_fee_details f ON f.order_id = o.id AND f.escrow_amount IS NOT NULL JOIN inventory.order_items i ON i.order_id = o.id
		WHERE o.seller_store_id = $1 AND o.order_date >= $2 AND o.order_date < $3 AND o.order_status NOT IN ('CANCELLED', 'UNPAID', 'COMPLETED', 'TO_RETURN')`, store, from, to).Scan(&orders, &sales); err != nil || orders == 0 {
		t.Skipf("no open orders: %v", err)
	}
	u, err := m.upcomingFees(ctx, merchant, from, to, true, stores)
	if err != nil || u == nil {
		t.Fatalf("%+v %v", u, err)
	}
	if u.Orders != orders || u.Sample != upcomingSample || u.ShippingProgram != float64(500*orders) || math.Abs(u.Affiliate-sales*0.02) > 2 {
		t.Errorf("upcoming %+v, want %d orders, %.0f affiliate", u, orders, sales*0.02)
	}
	// Orders not itemised yet say nothing about what is usual.
	set("NULL")
	if u, err := m.upcomingFees(ctx, merchant, from, to, true, stores); err != nil || u != nil {
		t.Errorf("without a sample: %+v %v", u, err)
	}
}
