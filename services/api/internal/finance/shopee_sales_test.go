package finance

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestShopeeSalesOnPostgres needs a disposable database with Shopee orders.
func TestShopeeSalesOnPostgres(t *testing.T) {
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
	var merchant, store, day string
	if err := pool.QueryRow(ctx, `
		SELECT o.merchant_id::text, o.seller_store_id::text, (o.order_date AT TIME ZONE 'Asia/Jakarta')::date::text
		FROM inventory.orders o JOIN inventory.sales_channels sc ON sc.id = o.sales_channel_id AND sc.code = 'SHOPEE'
		WHERE o.seller_store_id IS NOT NULL AND o.order_status = 'COMPLETED' AND EXISTS (SELECT 1 FROM inventory.order_items i WHERE i.order_id = o.id AND i.deal_price > 0)
		GROUP BY 1, 2, 3 HAVING COUNT(*) >= 10 ORDER BY 3 DESC LIMIT 1`).Scan(&merchant, &store, &day); err != nil {
		t.Skipf("no shopee orders: %v", err)
	}
	m, sc := New(pool), Scope{MerchantID: merchant, StoreID: store}
	get := func() (FinanceOverview, ShopeeSales) {
		t.Helper()
		ov, err := m.GetOverview(ctx, sc, day, day)
		if err != nil || ov.ShopeeSales == nil {
			t.Fatalf("%+v %v", ov.ShopeeSales, err)
		}
		s := *ov.ShopeeSales
		if d := s.Sales - s.Cancelled + s.OtherChannels + s.Adjustment - ov.RefundTotal - ov.NetSales; math.Abs(d) > 1 {
			t.Errorf("does not add up to net sales: off by %v", d)
		}
		var sum float64
		for _, r := range s.Reasons {
			sum += r.Amount
		}
		if sum != s.Cancelled {
			t.Errorf("reasons add up to %v of %v", sum, s.Cancelled)
		}
		return ov, s
	}
	before, first := get()

	// Cancel three orders: one paid, one cash on delivery, one never paid.
	rows, err := pool.Query(ctx, `
		SELECT o.id::text, (SELECT SUM(quantity * deal_price) FROM inventory.order_items WHERE order_id = o.id)::float8
		FROM inventory.orders o JOIN inventory.sales_channels sc ON sc.id = o.sales_channel_id AND sc.code = 'SHOPEE'
		WHERE o.seller_store_id = $1 AND o.order_status = 'COMPLETED' AND (o.order_date AT TIME ZONE 'Asia/Jakarta')::date = $2::text::date ORDER BY o.id LIMIT 3`, store, day)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	var amounts []float64
	for rows.Next() {
		var id string
		var a float64
		if err := rows.Scan(&id, &a); err != nil {
			t.Fatal(err)
		}
		ids, amounts = append(ids, id), append(amounts, a)
	}
	if err := rows.Err(); err != nil || len(ids) != 3 {
		t.Fatalf("%d orders: %v", len(ids), err)
	}
	for i, c := range []struct{ by, reason, payload string }{
		{"seller", "Out of Stock", `{"cod": false, "pay_time": 1764547200}`},
		{"system", "Failed Delivery", `{"cod": true, "pay_time": 0}`},
		{"system", "Unpaid Order", `{"cod": false, "pay_time": null}`},
	} {
		if _, err := pool.Exec(ctx, `UPDATE inventory.orders SET order_status = 'CANCELLED', cancelled_by = $2, cancel_reason = $3, raw_payload = $4::text::jsonb WHERE id = $1`, ids[i], c.by, c.reason, c.payload); err != nil {
			t.Fatal(err)
		}
	}
	after, second := get()
	if d := first.Sales - second.Sales; math.Abs(d-amounts[2]) > 1 || second.Orders != first.Orders-1 {
		t.Errorf("only the unpaid order should leave Shopee's sales: %v fewer, want %v", d, amounts[2])
	}
	if d := second.Cancelled - first.Cancelled; math.Abs(d-amounts[0]-amounts[1]) > 1 || second.CancelledOrders != first.CancelledOrders+2 {
		t.Errorf("cancelled %v more, want %v", d, amounts[0]+amounts[1])
	}
	if after.TotalOrders != before.TotalOrders-3 {
		t.Errorf("PROViO counts %d orders, want %d", after.TotalOrders, before.TotalOrders-3)
	}
}
