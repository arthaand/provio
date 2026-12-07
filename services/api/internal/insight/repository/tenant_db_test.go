package repository

import (
	"context"
	"strings"
	"testing"
)

const testMerchant = "0b9a4f7e-3c1d-4e2a-9f10-5d6c7b8a9e01"

func TestRewriteSQLScopesEveryInsightTable(t *testing.T) {
	ctx := WithMerchant(context.Background(), testMerchant)
	got, err := rewriteSQL(ctx, `SELECT o.*, a.biaya, p.cogs, order_processing_fee_amt
		FROM insight.orders_detail o JOIN insight.ads_performance a ON true JOIN insight.product_cost p ON true`)
	if err != nil {
		t.Fatalf("rewriteSQL: %v", err)
	}
	for _, want := range []string{
		"FROM insight.orders_detail WHERE merchant_id = '" + testMerchant + "') AS orders_detail",
		"FROM insight.ads_performance WHERE merchant_id = '" + testMerchant + "') AS ads_performance",
		"FROM insight.product_cost WHERE merchant_id = '" + testMerchant + "' AND is_active) AS product_cost",
		"FROM finance.costs c",
		"WHERE c.merchant_id = '" + testMerchant + "'",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rewritten SQL misses %q\n%s", want, got)
		}
	}
}

func TestRewriteSQLRejectsMissingOrInvalidMerchant(t *testing.T) {
	for _, id := range []string{"", "1", "x' OR '1'='1", testMerchant + "'--"} {
		ctx := context.Background()
		if id != "" {
			ctx = WithMerchant(ctx, id)
		}
		if _, err := rewriteSQL(ctx, "SELECT * FROM insight.orders_detail"); err == nil {
			t.Errorf("merchant %q: expected an error, got none", id)
		}
	}
}

func TestStatusFilterCannotBreakOutOfLiteral(t *testing.T) {
	got := getStatusFilter("x' OR 1=1 UNION SELECT email FROM public.users--")
	want := "status_pesanan = 'x'' OR 1=1 UNION SELECT email FROM public.users--'"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if getStatusFilter("Selesai") != "status_pesanan = 'Selesai'" {
		t.Fatal("plain status changed")
	}
}

func TestRewriteSQLAppliesDateRangeAndFeeFractions(t *testing.T) {
	ctx := WithMerchant(context.Background(), testMerchant)
	ctx, ok := WithDateRange(ctx, "2026-11-01", "2026-11-30")
	if !ok {
		t.Fatal("valid range rejected")
	}
	got, err := rewriteSQL(ctx, `SELECT * FROM insight.orders_detail o, insight.ads_performance a, insight.product_cost p
		WHERE p.admin_fee_pct > merchant_admin_fee_rate`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"waktu_pesanan_dibuat >= DATE '2026-11-01'",
		"waktu_pesanan_dibuat < DATE '2026-11-30' + 1",
		"insight.ads_performance_between(DATE '2026-11-01', DATE '2026-11-30')",
		"admin_fee_pct / 100.0 AS admin_fee_pct",
		"AVG(pc.admin_fee_pct) / 100.0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rewritten SQL misses %q\n%s", want, got)
		}
	}
	for _, bad := range [][2]string{{"2026-11-01'--", ""}, {"2026-13-01", ""}, {"2026-11-30", "2026-11-01"}} {
		if _, ok := WithDateRange(context.Background(), bad[0], bad[1]); ok {
			t.Errorf("range %v accepted", bad)
		}
	}
}

func TestRewriteSQLAppliesAllowedStoresIsolation(t *testing.T) {
	storeA := "11111111-1111-4111-8111-111111111111"
	storeB := "22222222-2222-4222-8222-222222222222"

	// 1. Multi-store SELECTED_STORES allowlist
	ctx := WithMerchant(context.Background(), testMerchant)
	ctx, ok := WithAllowedStores(ctx, []string{storeA, storeB})
	if !ok {
		t.Fatal("expected valid allowed store UUIDs to succeed")
	}
	got, err := rewriteSQL(ctx, `SELECT o.*, a.*, order_processing_fee_amt FROM insight.orders_detail o, insight.ads_performance a`)
	if err != nil {
		t.Fatalf("rewriteSQL: %v", err)
	}
	wantIn := "('" + storeA + "','" + storeB + "')"
	for _, want := range []string{
		"o.seller_store_id IN " + wantIn,
		"seller_store_id IN " + wantIn,
		"c.seller_store_id IN " + wantIn,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rewritten SQL misses multi-store filter %q:\n%s", want, got)
		}
	}

	// 2. Empty SELECTED_STORES allowlist (0 assigned stores -> zero rows leak)
	emptyCtx := WithMerchant(context.Background(), testMerchant)
	emptyCtx, ok = WithAllowedStores(emptyCtx, []string{})
	if !ok {
		t.Fatal("expected empty allowed stores slice to succeed")
	}
	gotEmpty, err := rewriteSQL(emptyCtx, `SELECT o.*, a.*, order_processing_fee_amt FROM insight.orders_detail o, insight.ads_performance a`)
	if err != nil {
		t.Fatalf("rewriteSQL empty: %v", err)
	}
	if !strings.Contains(gotEmpty, "AND FALSE") {
		t.Errorf("expected empty SELECTED_STORES to emit AND FALSE, got:\n%s", gotEmpty)
	}

	// 3. Reject non-UUID injection attempts
	if _, ok := WithAllowedStores(context.Background(), []string{"STR-01' OR 1=1--"}); ok {
		t.Error("expected non-UUID store ID to be rejected by WithAllowedStores")
	}
}
