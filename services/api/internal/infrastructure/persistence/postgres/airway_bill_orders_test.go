package postgres

import (
	"context"
	"testing"

	"PROVIO/api/internal/application/channelintegration"
)

func TestAirwayBillOrdersScope(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchant, storeA, storeB, orderA, orderB := newID(t), newID(t), newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'airway bill test')`, merchant)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchant) })
	mustExec(t, pool, `INSERT INTO seller_stores (id, seller_id, store_code, store_name) VALUES ($1, $3, $4, 'A'), ($2, $3, $5, 'B')`,
		storeA, storeB, merchant, "AWA-"+storeA[len(storeA)-4:], "AWB-"+storeB[len(storeB)-4:])
	mustExec(t, pool, `
		INSERT INTO orders (id, merchant_id, sales_channel_id, seller_store_id, external_order_sn, order_status, order_date, raw_payload, updated_at)
		SELECT x.id, $3, sc.id, x.store, x.sn, 'PROCESSED', now(), x.raw::jsonb, now()
		FROM sales_channels sc,
		     (VALUES ($1::uuid, $4::uuid, 'AW-1', '{"package_list":[{"package_number":"PKG-1"}]}'),
		             ($2::uuid, $5::uuid, 'AW-2', '{}')) AS x(id, store, sn, raw)
		WHERE sc.code = 'SHOPEE'`, orderA, orderB, merchant, storeA, storeB)

	store := NewAirwayBillOrderStore(pool)
	all, err := store.AirwayBillOrders(ctx, merchant, []string{orderA, orderB, newID(t)}, channelintegration.AirwayBillScope{})
	if err != nil || len(all) != 2 {
		t.Fatalf("all stores = %+v, %v", all, err)
	}
	for _, o := range all {
		if o.OrderID == orderA && (o.PackageNumber != "PKG-1" || o.ChannelCode != "SHOPEE" || o.Status != "PROCESSED") {
			t.Fatalf("order A = %+v", o)
		}
		if o.OrderID == orderB && o.PackageNumber != "" {
			t.Fatalf("order B = %+v", o)
		}
	}
	var codeA string
	if err := pool.QueryRow(ctx, `SELECT store_code FROM seller_stores WHERE id = $1`, storeA).Scan(&codeA); err != nil {
		t.Fatal(err)
	}
	for name, scope := range map[string]channelintegration.AirwayBillScope{
		"restricted by code":  {Restricted: true, AllowedStores: []string{codeA}},
		"restricted by id":    {Restricted: true, AllowedStores: []string{storeA}},
		"active store (code)": {StoreID: codeA},
	} {
		got, err := store.AirwayBillOrders(ctx, merchant, []string{orderA, orderB}, scope)
		if err != nil || len(got) != 1 || got[0].OrderID != orderA {
			t.Fatalf("%s = %+v, %v", name, got, err)
		}
	}
	if got, err := store.AirwayBillOrders(ctx, newID(t), []string{orderA}, channelintegration.AirwayBillScope{}); err != nil || len(got) != 0 {
		t.Fatalf("other merchant = %+v, %v", got, err)
	}
}
