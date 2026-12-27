package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"sentrix/api/internal/application/channelintegration"
	"sentrix/api/internal/domain/settlement"
	"sentrix/api/internal/infrastructure/providers/shopee"
)

// TestSettlementOnPostgres needs a disposable database with Shopee orders.
func TestSettlementOnPostgres(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for range 2 {
		if err := EnsureSettlementSchema(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	var merchant, account string
	if err := pool.QueryRow(ctx, `SELECT o.merchant_id::text, o.channel_account_id::text FROM inventory.orders o
		JOIN inventory.marketplace_fee_details f ON f.order_id = o.id AND f.processing_fee IS NULL AND f.source_endpoint = 'get_escrow_detail'
		WHERE o.channel_account_id IS NOT NULL AND o.order_status = 'COMPLETED' GROUP BY 1, 2 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &account); err != nil {
		t.Skipf("no settled orders: %v", err)
	}
	s := &ShopeeIntegrationStore{pool: pool}
	sns, err := s.UnitemisedOrders(ctx, merchant, account, 3)
	if err != nil || len(sns) != 3 {
		t.Fatalf("unitemised %v %v", sns, err)
	}
	if next, err := s.UnitemisedOrders(ctx, merchant, account, 3); err != nil || len(next) == 0 || next[0] == sns[0] {
		t.Fatalf("tried orders come back: %v %v", next, err)
	}
	set := func(sn string, sold float64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			WITH o AS (SELECT id FROM inventory.orders WHERE merchant_id = $1 AND external_order_sn = $2),
			keep AS (SELECT MIN(i.id::text)::uuid AS id FROM inventory.order_items i JOIN o ON o.id = i.order_id),
			gone AS (DELETE FROM inventory.order_items i USING o, keep WHERE i.order_id = o.id AND i.id <> keep.id),
			fee AS (UPDATE inventory.marketplace_fee_details f SET seller_discount = 0 FROM o WHERE f.order_id = o.id)
			UPDATE inventory.order_items i SET quantity = 1, original_price = $3, deal_price = $3, seller_discount = 0 FROM keep WHERE i.id = keep.id`, merchant, sn, sold); err != nil {
			t.Fatal(err)
		}
	}
	p := func(v float64) *float64 { return &v }
	check := func(o channelintegration.SyncedOrderInput, sold, other, shipping float64) {
		t.Helper()
		set(o.ExternalOrderSN, sold)
		o.SourceEndpoint = "get_escrow_detail"
		if n, err := s.SaveSettlements(ctx, merchant, account, []channelintegration.SyncedOrderInput{o}); err != nil || n != 1 {
			t.Fatalf("saved %d %v", n, err)
		}
		var gotOther, gotShipping float64
		if err := pool.QueryRow(ctx, `SELECT mfd.other_charges::float8, `+settlement.SellerShippingSQL+`::float8 FROM inventory.marketplace_fee_details mfd
			JOIN inventory.orders o ON o.id = mfd.order_id WHERE o.merchant_id = $1 AND o.external_order_sn = $2`, merchant, o.ExternalOrderSN).Scan(&gotOther, &gotShipping); err != nil {
			t.Fatal(err)
		}
		if gotOther != other || gotShipping != shipping {
			t.Errorf("%v: other %v, shipping %v; want %v, %v", sold, gotOther, gotShipping, other, shipping)
		}
	}
	// The seller's own example: 1.250 processing and 76 tax; the 1.181 for ads is no cost.
	check(channelintegration.SyncedOrderInput{ExternalOrderSN: sns[0], CommissionFee: 1520, ServiceFee: 1368, EscrowAmount: p(9805),
		ProcessingFee: p(1250), TaxWithheld: p(76), AffiliateFee: p(0), AdsTopUpFee: p(1181)}, 15200, 1326, 0)
	// Shipping the buyer paid is not the seller's.
	check(channelintegration.SyncedOrderInput{ExternalOrderSN: sns[1], CommissionFee: 2397, ServiceFee: 2157, EscrowAmount: p(16183),
		ShippingFee: 25000, ShippingRebate: 15000, BuyerPaidShippingFee: p(10000),
		ProcessingFee: p(1250), TaxWithheld: p(120), AffiliateFee: p(0), AdsTopUpFee: p(1863)}, 23970, 1370, 0)
	// The named part leaves nothing over.
	check(channelintegration.SyncedOrderInput{ExternalOrderSN: sns[1], CommissionFee: 4455, ServiceFee: 6683, EscrowAmount: p(33597), AffiliateFee: p(0),
		ShippingFee: 33000, BuyerPaidShippingFee: p(33000), ProcessingFee: p(1250), TaxWithheld: p(248), ShippingProgramFee: p(520), AdsTopUpFee: p(2747)}, 49500, 2018, 0)
	// Returned: Shopee covers the shipping, the seller is left 350 short.
	check(channelintegration.SyncedOrderInput{ExternalOrderSN: sns[2], RefundAmount: 28243, EscrowAmount: p(-350),
		ShippingFee: 13000, ReverseShippingFee: p(15100), ProcessingFee: p(0), TaxWithheld: p(0), AffiliateFee: p(0), AdsTopUpFee: p(0)}, 28243, -27750, 13000)
}

func TestWalletOnPostgres(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := EnsureSettlementSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var merchant, account, sn string
	if err := pool.QueryRow(ctx, `SELECT o.merchant_id::text, o.channel_account_id::text, o.external_order_sn FROM inventory.orders o JOIN inventory.marketplace_fee_details f ON f.order_id = o.id
		WHERE o.channel_account_id IS NOT NULL AND o.order_status = 'COMPLETED' AND f.escrow_amount > 1000 LIMIT 1`).Scan(&merchant, &account, &sn); err != nil {
		t.Skipf("no orders: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM finance.wallet_transactions; DELETE FROM finance.wallet_sync;`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE inventory.marketplace_fee_details f SET shipping_program_fee = 0, itemise_tried_at = NULL FROM inventory.orders o WHERE o.id = f.order_id AND o.external_order_sn = $1`, sn); err != nil {
		t.Fatal(err)
	}
	s := &ShopeeIntegrationStore{pool: pool}
	at := time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)
	move := func(when time.Time, amount float64) channelintegration.WalletMovement {
		return channelintegration.WalletMovement{WalletTransaction: shopee.WalletTransaction{Type: "ESCROW_VERIFIED_ADD", At: when, Amount: amount, OrderSN: sn}, Category: "ORDER", Effective: true}
	}
	save := func(from, to time.Time, moves ...channelintegration.WalletMovement) {
		t.Helper()
		if err := s.SaveWallet(ctx, merchant, account, from, to, moves); err != nil {
			t.Fatal(err)
		}
	}
	save(at.Add(-time.Hour), at.Add(time.Hour), move(at, 1), move(at, 1)) // two alike are two
	save(at.Add(-time.Hour), at.Add(time.Hour), move(at, 1), move(at, 1)) // read again: still two
	save(at.Add(-3*time.Hour), at.Add(-time.Hour-time.Second), move(at.Add(-2*time.Hour), 1))
	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM finance.wallet_transactions`).Scan(&n); err != nil || n != 3 {
		t.Errorf("%d movements, %v", n, err)
	}
	from, to, err := s.WalletCoverage(ctx, account)
	if err != nil || !from.Equal(at.Add(-3*time.Hour)) || !to.Equal(at.Add(time.Hour)) {
		t.Errorf("covers %v to %v, %v", from, to, err)
	}
	// Paid another amount than stored: Shopee is asked about the order again.
	if err := s.FinishWallet(ctx, merchant, account, nil, nil); err != nil {
		t.Fatal(err)
	}
	var again bool
	if err := pool.QueryRow(ctx, `SELECT f.shipping_program_fee IS NULL FROM inventory.marketplace_fee_details f JOIN inventory.orders o ON o.id = f.order_id WHERE o.external_order_sn = $1`, sn).Scan(&again); err != nil || !again {
		t.Errorf("not asked again: %v", err)
	}
}
