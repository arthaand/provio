package insight

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestBatchLoadsWarehouseFromUnifiedOrders seeds public orders and products for a
// throwaway merchant and checks the Insight batch: all order statuses reach
// fact_order_lines with the Shopee export labels, fulfilment times arrive in WIB,
// the variant cost price becomes a product cost, an upload overrides it, and an
// incremental run only reloads changed orders.
func TestBatchLoadsWarehouseFromUnifiedOrders(t *testing.T) {
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // registered first, so it runs after the data cleanup below

	const merchantID = "7f3e2a10-0000-4000-8000-00000000c3e1"
	const shopee = "01970000-0000-7000-8100-000000000001"
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	cleanup := func() {
		for _, s := range []string{
			`DELETE FROM order_items WHERE merchant_id = $1`,
			`DELETE FROM marketplace_fee_details WHERE merchant_id = $1`,
			`DELETE FROM orders WHERE merchant_id = $1`,
			`DELETE FROM product_variants WHERE merchant_id = $1`,
			`DELETE FROM products WHERE merchant_id = $1`,
			`DELETE FROM merchants WHERE id = $1 AND name = 'insight-batch-test'`,
		} {
			if _, err := pool.Exec(context.Background(), s, merchantID); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	exec(`INSERT INTO merchants (id, name) VALUES ($1, 'insight-batch-test')`, merchantID)
	exec(`INSERT INTO products (id, merchant_id, internal_sku, name, category)
	      VALUES ('7f3e2a10-0000-4000-8000-0000000f0001', $1, 'DSA', 'Dasi A', 'Aksesoris')`, merchantID)
	exec(`INSERT INTO product_variants (id, merchant_id, product_id, sku, variant_name, cost_price, weight_grams)
	      VALUES ('7f3e2a10-0000-4000-8000-0000000f0101', $1, '7f3e2a10-0000-4000-8000-0000000f0001', 'DSA-01', 'Hitam', 12500, 80),
	             ('7f3e2a10-0000-4000-8000-0000000f0102', $1, '7f3e2a10-0000-4000-8000-0000000f0001', 'DSA-02', 'Merah', 13000, 80)`, merchantID)

	created := time.Date(2026, 11, 20, 23, 30, 0, 0, time.UTC) // 21 Nov 06:30 WIB
	orders := []struct{ id, sn, status string }{
		{"7f3e2a10-0000-4000-8000-0000000d0001", "ITEST-DONE-1", "COMPLETED"},
		{"7f3e2a10-0000-4000-8000-0000000d0002", "ITEST-CANCEL", "CANCELLED"},
		{"7f3e2a10-0000-4000-8000-0000000d0003", "ITEST-SHIPPED", "SHIPPED"},
	}
	for _, o := range orders {
		exec(`INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, buyer_paid_amount,
		        order_date, shipping_city, shipping_province, raw_payload, ship_by_at, shipped_at, completed_at,
		        shipping_carrier, payment_method, buyer_username)
		      VALUES ($1, $2, $3, $4, $5::varchar, 60000, $6::timestamptz, '****', '****',
		        jsonb_build_object('create_time', $7::bigint, 'pay_time', $7::bigint + 60),
		        $6::timestamptz + interval '2 day', $6::timestamptz + interval '1 day', CASE WHEN $5::varchar = 'COMPLETED' THEN $6::timestamptz + interval '4 day' END,
		        'SPX Express', 'COD', 'buyer-x')`,
			o.id, merchantID, shopee, o.sn, o.status, created, created.Unix())
	}
	exec(`INSERT INTO order_items (id, merchant_id, order_id, product_id, variant_id, product_name, variation_name, internal_sku,
	        quantity, original_price, deal_price, seller_discount, created_at)
	      VALUES
	        ('7f3e2a10-0000-4000-8000-0000000e0001', $1, '7f3e2a10-0000-4000-8000-0000000d0001', '7f3e2a10-0000-4000-8000-0000000f0001', '7f3e2a10-0000-4000-8000-0000000f0101', 'Dasi A', 'Hitam', 'DSA-01', 2, 35000, 30000, 5000, now()),
	        ('7f3e2a10-0000-4000-8000-0000000e0002', $1, '7f3e2a10-0000-4000-8000-0000000d0001', NULL, NULL, 'Dasi A', 'Merah', 'DSA-02', 1, 35000, 30000, 5000, now()),
	        ('7f3e2a10-0000-4000-8000-0000000e0003', $1, '7f3e2a10-0000-4000-8000-0000000d0002', NULL, NULL, 'Dasi A', 'Hitam', 'DSA-01', 1, 35000, 30000, 5000, now()),
	        ('7f3e2a10-0000-4000-8000-0000000e0004', $1, '7f3e2a10-0000-4000-8000-0000000d0003', NULL, NULL, 'Dasi C', '', 'DSC-01', 4, 35000, 30000, 0, now())`,
		merchantID)

	m := New(pool)
	res, err := m.RunBatch(ctx, merchantID, BatchFull, "MANUAL")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "SUCCESS" || !res.Stats.FullRefresh || res.Stats.LinesLoaded != 4 {
		t.Fatalf("full run = %+v", res)
	}

	// The warehouse keeps every status with its Shopee export label, but the PROViO
	// view (what every analysis reads) only exposes completed orders.
	labels := map[string]string{}
	rows, err := pool.Query(ctx, `SELECT DISTINCT order_sn, status_label FROM insight.fact_order_lines WHERE merchant_id = $1`, merchantID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var sn, label string
		if err := rows.Scan(&sn, &label); err != nil {
			t.Fatal(err)
		}
		labels[sn] = label
	}
	rows.Close()
	if labels["ITEST-DONE-1"] != "Selesai" || labels["ITEST-CANCEL"] != "Batal" || labels["ITEST-SHIPPED"] != "Sedang Dikirim" {
		t.Fatalf("status labels = %v", labels)
	}
	var visible []string
	vrows, err := pool.Query(ctx, `SELECT DISTINCT no_pesanan FROM insight.orders_detail WHERE merchant_id = $1`, merchantID)
	if err != nil {
		t.Fatal(err)
	}
	for vrows.Next() {
		var sn string
		if err := vrows.Scan(&sn); err != nil {
			t.Fatal(err)
		}
		visible = append(visible, sn)
	}
	vrows.Close()
	if len(visible) != 1 || visible[0] != "ITEST-DONE-1" {
		t.Fatalf("analytics view shows %v, want only the completed order", visible)
	}

	var (
		createdWIB, shippedWIB, shipByWIB time.Time
		carrier                           string
		city                              *string
		parentSKU                         string
		line2Variant                      *string
	)
	if err := pool.QueryRow(ctx, `
		SELECT waktu_pesanan_dibuat, waktu_pengiriman_diatur, batas_kirim, opsi_pengiriman, kota, sku_induk
		FROM insight.orders_detail WHERE merchant_id = $1 AND no_pesanan = 'ITEST-DONE-1' AND nomor_referensi_sku = 'DSA-01'`, merchantID).
		Scan(&createdWIB, &shippedWIB, &shipByWIB, &carrier, &city, &parentSKU); err != nil {
		t.Fatal(err)
	}
	if got := createdWIB.Format("2006-01-02 15:04"); got != "2026-11-21 06:30" {
		t.Fatalf("created %s, want WIB 2026-11-21 06:30", got)
	}
	if got := shippedWIB.Format("2006-01-02 15:04"); got != "2026-11-22 06:30" || shipByWIB.Before(shippedWIB) {
		t.Fatalf("shipped %s / ship-by %s", got, shipByWIB)
	}
	if carrier != "SPX Express" || city != nil || parentSKU != "DSA" {
		t.Fatalf("carrier %q city %v parent %q", carrier, city, parentSKU)
	}
	// A line without variant_id is matched to the master SKU by its SKU.
	if err := pool.QueryRow(ctx, `SELECT variant_id::text FROM insight.fact_order_lines WHERE order_item_id = '7f3e2a10-0000-4000-8000-0000000e0002'`).Scan(&line2Variant); err != nil {
		t.Fatal(err)
	}
	if line2Variant == nil || *line2Variant != "7f3e2a10-0000-4000-8000-0000000f0102" {
		t.Fatalf("variant of SKU DSA-02 = %v", line2Variant)
	}

	// Variant cost prices became product costs.
	var cogs float64
	if err := pool.QueryRow(ctx, `SELECT cogs::float8 FROM insight.product_cost WHERE merchant_id = $1 AND source = 'PROVIO' AND variation_sku = 'DSA-01'`, merchantID).Scan(&cogs); err != nil || cogs != 12500 {
		t.Fatalf("PROVIO cost of DSA-01 = %v, %v", cogs, err)
	}
	// A leftover row of the removed Product Upload is dropped; the PROVIO HPP stays.
	exec(`INSERT INTO insight.product_cost (merchant_id, name, variation_sku, cogs, source) VALUES ($1, 'Dasi A', 'DSA-01', 15000, 'UPLOAD')`, merchantID)
	if _, err := m.RunBatch(ctx, merchantID, BatchIncremental, "MANUAL"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM insight.product_cost WHERE merchant_id = $1 AND variation_sku = 'DSA-01' AND source = 'PROVIO' AND cogs = 12500`, merchantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("DSA-01 PROVIO cost rows = %d, %v (want 1)", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM insight.product_cost WHERE merchant_id = $1 AND source = 'UPLOAD'`, merchantID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("UPLOAD cost rows = %d, %v (want 0)", n, err)
	}
	exec(`DELETE FROM insight.product_cost WHERE merchant_id = $1`, merchantID)

	// Incremental: only an order touched after the watermark is reloaded.
	exec(`UPDATE insight.batch_watermarks SET high_watermark = now() - interval '1 hour' WHERE merchant_id = $1`, merchantID)
	exec(`UPDATE orders SET updated_at = now() - interval '2 hour' WHERE merchant_id = $1`, merchantID)
	exec(`UPDATE orders SET order_status = 'COMPLETED', completed_at = now(), updated_at = now() WHERE id = '7f3e2a10-0000-4000-8000-0000000d0003'`)
	inc, err := m.RunBatch(ctx, merchantID, BatchIncremental, "MANUAL")
	if err != nil {
		t.Fatal(err)
	}
	if inc.Stats.FullRefresh || inc.Stats.OrdersReloaded != 1 || inc.Stats.LinesLoaded != 1 {
		t.Fatalf("incremental run = %+v", inc.Stats)
	}
	var label string
	if err := pool.QueryRow(ctx, `SELECT status_pesanan FROM insight.orders_detail WHERE merchant_id = $1 AND no_pesanan = 'ITEST-SHIPPED'`, merchantID).Scan(&label); err != nil || label != "Selesai" {
		t.Fatalf("reloaded order label = %q, %v", label, err)
	}

	// A product change (ProductChanged) reaches the lines of past orders in an
	// incremental run, without waiting for the full refresh.
	exec(`UPDATE insight.batch_watermarks SET high_watermark = now() + interval '1 hour' WHERE merchant_id = $1`, merchantID)
	var productID string
	if err := pool.QueryRow(ctx, `SELECT product_id::text FROM insight.fact_order_lines WHERE merchant_id = $1 AND product_id IS NOT NULL LIMIT 1`, merchantID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE products SET category = 'Kategori Baru' WHERE id = $1`, productID)
	inc, err = m.RunBatch(ctx, merchantID, BatchIncremental, "EVENT")
	if err != nil {
		t.Fatal(err)
	}
	var stale int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM insight.fact_order_lines WHERE merchant_id = $1 AND product_id = $2 AND category IS DISTINCT FROM 'Kategori Baru'`, merchantID, productID).Scan(&stale); err != nil || stale != 0 || inc.Stats.FullRefresh || inc.Stats.LinesLoaded == 0 {
		t.Fatalf("after a category change: %d stale lines, stats %+v, err %v", stale, inc.Stats, err)
	}
	// No product changed (watermark ahead, so the 2-minute overlap re-reads
	// nothing): nothing is reloaded.
	exec(`UPDATE insight.batch_watermarks SET high_watermark = now() + interval '1 hour' WHERE merchant_id = $1`, merchantID)
	inc, err = m.RunBatch(ctx, merchantID, BatchIncremental, "EVENT")
	if err != nil || inc.Stats.LinesLoaded != 0 || inc.Stats.LinesDeleted != 0 {
		t.Fatalf("idle incremental run = %+v, %v", inc.Stats, err)
	}

	// Data quality check.
	st, err := m.Status(ctx, merchantID)
	if err != nil || st.DataQuality == nil {
		t.Fatalf("status = %+v, %v", st, err)
	}
	q := st.DataQuality
	// Field metrics cover completed orders: DONE-1 and the reloaded SHIPPED order.
	if q.Orders != 3 || q.OrdersCompleted != 2 || q.OrdersWithCarrier != 2 || q.OrdersWithCity != 0 || q.Lines != 3 || q.Variants != 2 {
		t.Fatalf("data quality = %+v", q)
	}

	// The analyses run on the batch output.
	if c, err := m.ProfitOS.GetTotalOrdersCount(WithMerchant(ctx, merchantID), "Selesai"); err != nil || c == 0 {
		t.Fatalf("ProfitOS order count = %d, %v", c, err)
	}
}
