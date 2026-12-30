package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/ports/repositories"
)

// T1.8: stock 1, orders on two channels.
//   - The first order holds the unit in one order-sync pass and reports the
//     variant as changed, so the same pass triggers the SyncHub push of
//     available = 0 to every other channel.
//   - A second order that still got through on another channel is recorded as
//     oversold (reserved > on_hand) instead of driving stock negative.
func TestCrossChannelOversellIsHeldAndVisible(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	for _, ensure := range []func(context.Context, *pgxpool.Pool) error{EnsureOrderStockSchema, EnsureStockLifecycleSchema} {
		if err := ensure(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	merchant, warehouse, product, variant := newID(t), newID(t), newID(t), newID(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	t.Cleanup(func() {
		c := context.Background()
		tx, err := pool.Begin(c)
		if err != nil {
			return
		}
		defer func() { _ = tx.Rollback(c) }()
		for _, s := range []string{
			`SET LOCAL PROVIO.allow_ledger_purge = 'on'`,
			`DELETE FROM stock_reservations WHERE merchant_id = $1`,
			`DELETE FROM outbox_events WHERE merchant_id = $1`,
			`DELETE FROM inventory_snapshots WHERE merchant_id = $1`,
			`DELETE FROM inventory_ledger WHERE merchant_id = $1`,
			`DELETE FROM inventory_balances WHERE merchant_id = $1`,
			`DELETE FROM merchants WHERE id = $1`,
		} {
			if s[0] == 'S' {
				_, _ = tx.Exec(c, s)
				continue
			}
			if _, err := tx.Exec(c, s, merchant); err != nil {
				t.Errorf("cleanup %q: %v", s, err)
				return
			}
		}
		_ = tx.Commit(c)
	})

	// SUSPENDED keeps the background loops of a running API away from it.
	exec(`INSERT INTO merchants (id, name, status) VALUES ($1, 'oversell-test', 'SUSPENDED')`, merchant)
	exec(`INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, 'WH-OS', 'Gudang Oversell')`, warehouse, merchant)
	exec(`INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, 'OVS', 'Produk Oversell')`, product, merchant)
	exec(`INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, 'OVS-01')`, variant, merchant, product)
	if _, _, err := NewStockStore(pool).Post(ctx, merchant, []repositories.MovementInput{{
		WarehouseID: warehouse, VariantID: variant, Type: ledger.OpeningBalance, Quantity: 1,
		Deltas: ledger.Deltas{OnHand: 1}, ReferenceType: "TEST", ReferenceID: "open",
		IdempotencyKey: "ovs-open-" + merchant, ActorType: "SYSTEM",
	}}, nil); err != nil {
		t.Fatal(err)
	}

	store := NewOrderStockStore(pool)
	if _, err := store.Baseline(ctx, merchant); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond) // orders are placed after the baseline

	addOrder := func(channel, sn string) {
		t.Helper()
		orderID := newID(t)
		exec(`INSERT INTO orders (id, merchant_id, sales_channel_id, warehouse_id, external_order_sn, order_status, order_date, raw_payload)
		      SELECT $1, $2, sc.id, $3, $4, 'READY_TO_SHIP', now(), '{}'::jsonb FROM sales_channels sc WHERE sc.code = $5`,
			orderID, merchant, warehouse, sn+"-"+merchant[len(merchant)-8:], channel)
		exec(`INSERT INTO order_items (id, merchant_id, order_id, variant_id, product_name, quantity, original_price, deal_price, seller_discount)
		      VALUES (gen_random_uuid(), $1, $2, $3, 'Produk Oversell', 1, 10000, 10000, 0)`, merchant, orderID, variant)
	}
	balance := func() (onHand, reserved int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT on_hand, reserved FROM inventory_balances WHERE merchant_id = $1 AND variant_id = $2`,
			merchant, variant).Scan(&onHand, &reserved); err != nil {
			t.Fatal(err)
		}
		return
	}

	addOrder("SHOPEE", "OVS-A")
	res, err := store.Apply(ctx, merchant)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reserved != 1 || len(res.VariantIDs) != 1 || res.VariantIDs[0] != variant {
		t.Fatalf("first order must be held and reported for the push in the same pass: %+v", res)
	}
	if onHand, reserved := balance(); ledger.AvailableToSell(ledger.Balance{OnHand: onHand, Reserved: reserved}) != 0 {
		t.Fatalf("available must be 0 after the first order (on_hand=%d reserved=%d)", onHand, reserved)
	}

	addOrder("SHOPIFY", "OVS-B")
	if _, err := store.Apply(ctx, merchant); err != nil {
		t.Fatal(err)
	}
	onHand, reserved := balance()
	if onHand != 1 || reserved != 2 {
		t.Fatalf("second order must be held without touching on_hand: on_hand=%d reserved=%d", onHand, reserved)
	}
	if oversold := max(0, reserved-onHand); oversold != 1 {
		t.Fatalf("oversold must be visible as 1, got %d", oversold)
	}
}
