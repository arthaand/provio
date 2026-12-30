package commerce

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPrintableStatusAndMaskedPlace(t *testing.T) {
	for status, want := range map[string]bool{
		"READY_TO_SHIP": true, "PROCESSED": true, "SHIPPED": true, "COMPLETED": true,
		"UNPAID": false, "CANCELLED": false, "IN_CANCEL": false, "TO_RETURN": false,
	} {
		if printableStatus(status) != want {
			t.Errorf("printableStatus(%s) = %v, want %v", status, !want, want)
		}
	}
	for in, want := range map[string]string{"****": "", " ** ": "", "—": "", "": "", "Bandung": "Bandung"} {
		if got := maskedPlace(in); got != want {
			t.Errorf("maskedPlace(%q) = %q, want %q", in, got, want)
		}
	}
}

// Runs against a real database only when PROVIO_TEST_DATABASE_URL is set.
func TestShippingLabelsAgainstDB(t *testing.T) {
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var merchant string
	if err := pool.QueryRow(ctx, `INSERT INTO identity.merchants (id, name) VALUES (gen_random_uuid(), 'label-test') RETURNING id::text`).Scan(&merchant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM identity.merchants WHERE id = $1`, merchant) })

	const (
		storeA    = "7a5e1000-0000-4000-8000-00000000000a"
		storeB    = "7a5e1000-0000-4000-8000-00000000000b"
		warehouse = "7a5e1000-0000-4000-8000-0000000000f1"
		order1    = "7a5e1000-0000-4000-8000-000000000001"
		order2    = "7a5e1000-0000-4000-8000-000000000002"
		unknown   = "7a5e1000-0000-4000-8000-0000000000ff"
	)
	// Fixed ids: clear what an interrupted earlier run left.
	exec(`DELETE FROM commerce.orders WHERE id = ANY($1::uuid[])`, []string{order1, order2})
	exec(`DELETE FROM commerce.seller_stores WHERE id = ANY($1::uuid[])`, []string{storeA, storeB})
	exec(`DELETE FROM inventory.warehouses WHERE id = $1`, warehouse)
	exec(`INSERT INTO commerce.seller_stores (id, seller_id, store_code, store_name) VALUES ($1, $3, 'LBA', 'Toko A'), ($2, $3, 'LBB', 'Toko B')`, storeA, storeB, merchant)
	exec(`INSERT INTO inventory.warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'WH-LBL', 'Gudang Label')`, warehouse, merchant)
	exec(`
		INSERT INTO commerce.orders (id, merchant_id, sales_channel_id, seller_store_id, warehouse_id, external_order_sn,
		    order_status, order_date, raw_payload, updated_at, buyer_paid_amount, shipping_city, shipping_province,
		    shipping_carrier, ship_by_at, weight_grams)
		SELECT $1::uuid, $3::uuid, sc.id, $4::uuid, $6::uuid, 'LBL-0001', 'READY_TO_SHIP', now(),
		       '{"cod": true, "package_list": [{"package_number": "OFG-PKG-1", "shipping_carrier": "SPX Hemat"}]}'::jsonb,
		       now(), 57500, '****', 'Jawa Barat', 'SPX Hemat', now() + interval '1 day', 90
		FROM commerce.sales_channels sc WHERE sc.code = 'SHOPEE'
		UNION ALL
		SELECT $2::uuid, $3::uuid, sc.id, $5::uuid, NULL::uuid, 'LBL-0002', 'CANCELLED', now(), '{"cod": null}'::jsonb, now(), 10000,
		       'Bandung', NULL::text, NULL::text, NULL::timestamptz, NULL::int
		FROM commerce.sales_channels sc WHERE sc.code = 'SHOPEE'`, order1, order2, merchant, storeA, storeB, warehouse)
	exec(`
		INSERT INTO commerce.order_items (id, merchant_id, order_id, internal_sku, external_sku, product_name, variation_name, quantity, original_price, deal_price, created_at)
		VALUES (gen_random_uuid(), $1, $2, 'SKU-B', 'EXT-B', 'Lanyard', 'Hitam', 2, 20000, 20000, now()),
		       (gen_random_uuid(), $1, $2, '', 'EXT-A', 'Card holder', '', 1, 17500, 17500, now() - interval '1 minute')`, merchant, order1)

	m := New(pool).WithInventory(testWarehouses{pool})

	// All stores: the labels come back in the order asked for.
	res, err := m.ShippingLabels(ctx, Scope{MerchantID: merchant}, []string{order2, unknown, order1, order1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Labels) != 2 || res.Missing != 1 || res.Labels[0].OrderID != order2 || res.Labels[1].OrderID != order1 {
		t.Fatalf("labels = %+v, missing %d", res.Labels, res.Missing)
	}
	cancelled, ready := res.Labels[0], res.Labels[1]
	if cancelled.Printable || cancelled.COD || cancelled.CODAmount != 0 || cancelled.City != "Bandung" || len(cancelled.Items) != 0 {
		t.Fatalf("cancelled order label = %+v", cancelled)
	}
	if !ready.Printable || !ready.COD || ready.CODAmount != 57500 || ready.PackageNumber != "OFG-PKG-1" ||
		ready.Carrier != "SPX Hemat" || ready.City != "" || ready.Province != "Jawa Barat" ||
		ready.WarehouseCode != "WH-LBL" || ready.StoreCode != "LBA" || ready.WeightGrams != 90 || ready.ShipBy == nil {
		t.Fatalf("ready order label = %+v", ready)
	}
	if ready.TotalQty != 3 || len(ready.Items) != 2 || ready.Items[0].SKU != "EXT-A" || ready.Items[1].SKU != "SKU-B" || ready.Items[1].Variation != "Hitam" {
		t.Fatalf("ready order items = %+v (total %d)", ready.Items, ready.TotalQty)
	}

	// A user restricted to store A never sees store B's order.
	res, err = m.ShippingLabels(ctx, Scope{MerchantID: merchant, Restricted: true, AllowedStoreIDs: []string{"LBA"}}, []string{order1, order2})
	if err != nil || len(res.Labels) != 1 || res.Labels[0].OrderID != order1 || res.Missing != 1 {
		t.Fatalf("restricted scope = %+v, %v", res, err)
	}
	// Another merchant sees nothing.
	res, err = m.ShippingLabels(ctx, Scope{MerchantID: "7a5e1000-0000-4000-8000-0000000000ee"}, []string{order1})
	if err != nil || len(res.Labels) != 0 || res.Missing != 1 {
		t.Fatalf("other merchant = %+v, %v", res, err)
	}

	// Bad input.
	if _, err := m.ShippingLabels(ctx, Scope{MerchantID: merchant}, []string{"x'; DROP TABLE orders; --"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid id: %v", err)
	}
	if _, err := m.ShippingLabels(ctx, Scope{MerchantID: merchant}, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("no ids: %v", err)
	}
	many := make([]string, MaxShippingLabels+1)
	for i := range many {
		many[i] = fmt.Sprintf("7a5e1000-0000-4000-8000-%012d", i)
	}
	if _, err := m.ShippingLabels(ctx, Scope{MerchantID: merchant}, many); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("too many ids: %v", err)
	}
}
