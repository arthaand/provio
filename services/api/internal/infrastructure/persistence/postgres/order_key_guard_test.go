package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
)

// seedShopifyAccount creates a merchant, a store and a connected Shopify
// channel account and returns (merchantID, storeID, accountID).
func seedShopifyAccount(t *testing.T, pool *pgxpool.Pool, shopDomain string) (string, string, string) {
	t.Helper()
	merchantID, storeID, accountID := newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'order key guard test')`, merchantID)
	mustExec(t, pool, `INSERT INTO seller_stores (id, seller_id, store_code, store_name)
	                   VALUES ($1, $2, $3, 'Guard Store')`, storeID, merchantID, "GRD-"+storeID[len(storeID)-6:])
	mustExec(t, pool, `
		INSERT INTO channel_accounts (id, merchant_id, seller_store_id, sales_channel_id, store_name,
		                              account_identifier, connection_status, api_status)
		SELECT $1, $2, $3, sc.id, $4::text, 'shopify:' || $4::text, 'CONNECTED', 'HEALTHY'
		FROM sales_channels sc WHERE sc.code = 'SHOPIFY'`, accountID, merchantID, storeID, shopDomain)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchantID)
	})
	return merchantID, storeID, accountID
}

func shopifyOrder(id, name string, amount float64) channelintegration.SyncedShopifyOrderInput {
	return channelintegration.SyncedShopifyOrderInput{
		ExternalOrderSN: id,
		ExternalOrderNo: name,
		ExternalStatus:  "PAID",
		CanonicalStatus: "READY_TO_SHIP",
		OrderDate:       time.Now().UTC(),
		Currency:        "IDR",
		BuyerPaidAmount: amount,
		Items: []channelintegration.SyncedShopifyOrderItemInput{
			{VariantID: "9001", SKUCode: "GUARD-SKU", ProductName: "Guard product", Quantity: 1, OriginalPrice: amount, DealPrice: amount},
		},
	}
}

// C2: the same "#1001" in two shops must give two orders, and an order key
// owned by another merchant must never be rewritten.
func TestShopifyOrderKeysAndTenantGuard(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := NewChannelIntegrationStore(pool, nil, nil)

	mA, storeA, acc1 := seedShopifyAccount(t, pool, "guard-a1-"+newID(t)[:8]+".myshopify.com")
	accA2 := newID(t)
	mustExec(t, pool, `
		INSERT INTO channel_accounts (id, merchant_id, seller_store_id, sales_channel_id, store_name,
		                              account_identifier, connection_status, api_status)
		SELECT $1, $2, $3, sc.id, 'second shop', $4::text, 'CONNECTED', 'HEALTHY'
		FROM sales_channels sc WHERE sc.code = 'SHOPIFY'`, accA2, mA, storeA, "shopify:guard-a2-"+accA2)

	id1, id2 := "7"+newID(t)[len(newID(t))-9:], "8"+newID(t)[len(newID(t))-9:]
	id1 = digitsOnly(id1)
	id2 = digitsOnly(id2)

	if n, err := store.UpsertSyncedShopifyOrders(ctx, mA, storeA, acc1, []channelintegration.SyncedShopifyOrderInput{shopifyOrder(id1, "#1001", 100)}); err != nil || n != 1 {
		t.Fatalf("shop 1 upsert: n=%d err=%v", n, err)
	}
	if n, err := store.UpsertSyncedShopifyOrders(ctx, mA, storeA, accA2, []channelintegration.SyncedShopifyOrderInput{shopifyOrder(id2, "#1001", 200)}); err != nil || n != 1 {
		t.Fatalf("shop 2 upsert: n=%d err=%v", n, err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE merchant_id = $1 AND external_order_no = '#1001'`, mA).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("expected 2 orders named #1001 for merchant A, got %d", count)
	}

	// Merchant B sends an order whose key already belongs to merchant A, plus
	// one valid order. The colliding one is skipped; the batch still commits.
	mB, storeB, accB := seedShopifyAccount(t, pool, "guard-b-"+newID(t)[:8]+".myshopify.com")
	id3 := digitsOnly("9" + newID(t)[len(newID(t))-9:])
	n, err := store.UpsertSyncedShopifyOrders(ctx, mB, storeB, accB, []channelintegration.SyncedShopifyOrderInput{
		shopifyOrder(id1, "#1001", 999),
		shopifyOrder(id3, "#1002", 300),
	})
	if err != nil {
		t.Fatalf("merchant B upsert must not fail: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 order written for merchant B, got %d", n)
	}
	var owner string
	var amount float64
	if err := pool.QueryRow(ctx, `
		SELECT o.merchant_id::text, o.buyer_paid_amount::float8 FROM orders o
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		WHERE sc.code = 'SHOPIFY' AND o.external_order_sn = $1`, id1).Scan(&owner, &amount); err != nil {
		t.Fatal(err)
	}
	if owner != mA || amount != 100 {
		t.Fatalf("order %s was rewritten: owner=%s amount=%v", id1, owner, amount)
	}
}

func digitsOnly(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			out = append(out, c)
		case c >= 'a' && c <= 'f':
			out = append(out, '0'+(c-'a'))
		}
	}
	return string(out)
}
