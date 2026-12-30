package postgres

import (
	"context"
	"testing"
)

func TestUnifiedOrdersCarryItemsAndShipping(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchant, product, variant, order := newID(t), newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'order details test')`, merchant)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchant) })
	mustExec(t, pool, `INSERT INTO products (id, merchant_id, internal_sku, name, image_url) VALUES ($1, $2, $3, 'Lanyard', 'https://img.test/p.jpg')`, product, merchant, "ODP-"+product[len(product)-6:])
	mustExec(t, pool, `INSERT INTO product_variants (id, merchant_id, product_id, sku, image_url, cost_price) VALUES ($1, $2, $3, $4, 'https://img.test/v.jpg', 12500)`, variant, merchant, product, "ODV-"+variant[len(variant)-6:])
	warehouse := newID(t)
	mustExec(t, pool, `INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, $3, 'WH OD')`, warehouse, merchant, "WOD-"+warehouse[len(warehouse)-4:])
	mustExec(t, pool, `INSERT INTO inventory_balances (id, merchant_id, warehouse_id, variant_id, on_hand, reserved, damaged) VALUES ($1, $2, $3, $4, 20, 6, 2)`,
		newID(t), merchant, warehouse, variant)
	// Demand: 45 days lead time, 5 days of supply; forecast 2/day (two stores,
	// horizon 30 counted once although horizon 7 is stored too).
	mustExec(t, pool, `INSERT INTO inventory.demand_settings (merchant_id, default_lead_time_days, default_safety_method, days_of_supply_safety) VALUES ($1, 45, 'DAYS_OF_SUPPLY', 5)`, merchant)
	for _, row := range []struct {
		horizon int
		rate    float64
		store   string
	}{{30, 1.5, "A"}, {30, 0.5, "B"}, {7, 9, "A"}} {
		mustExec(t, pool, `
			INSERT INTO inventory.demand_forecast_snapshots (id, merchant_id, snapshot_date, product_id, variant_id, sku, marketplace_code, historical_days, horizon_days, forecast_method, daily_forecast_rate, predicted_units)
			VALUES ($1, $2, CURRENT_DATE, $3, $4, 'ODV', $5, 30, $6, 'SMA', $7, 0)`, newID(t), merchant, product, variant, row.store, row.horizon, row.rate)
	}
	mustExec(t, pool, `
		INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date, raw_payload, updated_at, shipping_carrier, ship_by_at)
		SELECT $1, $2, sc.id, 'OD-1', 'READY_TO_SHIP', now(),
		       '{"package_list":[{"package_number":"PKG-9","logistics_status":"LOGISTICS_READY"}]}'::jsonb, now(), 'SPX Hemat', now() + interval '1 day'
		FROM sales_channels sc WHERE sc.code = 'SHOPEE'`, order, merchant)
	mustExec(t, pool, `
		INSERT INTO order_items (id, merchant_id, order_id, variant_id, internal_sku, product_name, variation_name, quantity, original_price, deal_price, created_at)
		VALUES ($1, $3, $4, $5, 'SKU-A', 'Lanyard Marvel', 'Spiderman', 2, 30000, 28750, now()),
		       ($2, $3, $4, NULL, 'SKU-B', 'Card Holder', '', 1, 15000, 15000, now() + interval '1 second')`,
		newID(t), newID(t), merchant, order, variant)

	cancelled := newID(t)
	mustExec(t, pool, `
		INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date, raw_payload, updated_at, cancel_reason, cancelled_by)
		SELECT $1, $2, sc.id, 'OD-2', 'CANCELLED', now() - interval '1 hour', '{}'::jsonb, now(), 'Out of Stock', 'seller'
		FROM sales_channels sc WHERE sc.code = 'SHOPEE'`, cancelled, merchant)

	orders, err := NewChannelIntegrationStore(pool, nil, nil).ListUnifiedOrders(ctx, merchant, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 2 {
		t.Fatalf("orders = %d", len(orders))
	}
	o, c := orders[0], orders[1]
	if o.ID != order {
		o, c = c, o
	}
	if c.CancelReason != "Out of Stock" || c.CancelledBy != "seller" || o.CancelReason != "" {
		t.Fatalf("cancel reason = %q by %q (ready order %q)", c.CancelReason, c.CancelledBy, o.CancelReason)
	}
	if o.Carrier != "SPX Hemat" || o.PackageNumber != "PKG-9" || o.LogisticsStatus != "LOGISTICS_READY" || o.ShipBy == "" {
		t.Fatalf("shipping = %q %q %q %q", o.Carrier, o.PackageNumber, o.LogisticsStatus, o.ShipBy)
	}
	if len(o.Items) != 2 || o.Items[0].SKU != "SKU-A" || o.Items[0].Quantity != 2 || o.Items[0].DealPrice != 28750 ||
		o.Items[0].ImageURL != "https://img.test/v.jpg" || o.Items[1].ImageURL != "" || o.Items[1].ProductName != "Card Holder" ||
		o.Items[0].UnitCost != 12500 || o.Items[1].UnitCost != 0 ||
		o.Items[0].StockLeft == nil || *o.Items[0].StockLeft != 12 || o.Items[1].StockLeft != nil ||
		o.Items[0].ReorderPoint == nil || *o.Items[0].ReorderPoint != 100 || *o.Items[0].SafetyStock != 10 ||
		o.Items[0].LeadTimeDays != 45 || *o.Items[0].DailyDemand != 2 || o.Items[1].ReorderPoint != nil {
		t.Fatalf("items = %+v", o.Items)
	}
}
