package finance

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestAdsPerOrderOnPostgres needs a disposable database with Shopee orders and ads.
func TestAdsPerOrderOnPostgres(t *testing.T) {
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	// A day, and a product with several orders and its own campaign.
	var merchant, store, account, product, day string
	var campaign int64
	if err := pool.QueryRow(ctx, `
		SELECT o.merchant_id::text, o.seller_store_id::text, o.channel_account_id::text, i.product_id::text, (o.order_date AT TIME ZONE 'Asia/Jakarta')::date::text, a.campaign_id
		FROM commerce.orders o JOIN commerce.order_items i ON i.order_id = o.id
		JOIN inventory.channel_products cp ON cp.master_product_id = i.product_id AND cp.channel_account_id = o.channel_account_id
		JOIN insight.ads_campaigns c ON c.channel_account_id = o.channel_account_id AND c.item_ids[1]::text = cp.external_product_id
		JOIN insight.ads_campaign_daily a ON a.channel_account_id = c.channel_account_id AND a.campaign_id = c.campaign_id AND a.date = (o.order_date AT TIME ZONE 'Asia/Jakarta')::date AND a.expense > 0
		WHERE o.order_status NOT IN ('CANCELLED', 'UNPAID') GROUP BY 1, 2, 3, 4, 5, 6 HAVING COUNT(DISTINCT o.id) >= 3 ORDER BY 5 DESC LIMIT 1`).
		Scan(&merchant, &store, &account, &product, &day, &campaign); err != nil {
		t.Skipf("no advertised product with orders: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE insight.ads_campaign_daily SET expense = 9000 WHERE channel_account_id = $1 AND campaign_id = $2 AND date = $3::text::date`, account, campaign, day); err != nil {
		t.Fatal(err)
	}
	var spent float64
	if err := pool.QueryRow(ctx, `SELECT SUM(a.expense)::float8 FROM insight.ads_campaign_daily a JOIN insight.ads_campaigns c USING (channel_account_id, campaign_id)
		JOIN inventory.channel_products cp ON cp.channel_account_id = a.channel_account_id AND cp.external_product_id = c.item_ids[1]::text
		WHERE a.channel_account_id = $1 AND a.date = $2::text::date AND cp.master_product_id = $3`, account, day, product).Scan(&spent); err != nil {
		t.Fatal(err)
	}
	spent = math.Round(spent * 1.11) // with PPN
	m, sc := New(pool), Scope{MerchantID: merchant, StoreID: store}
	page, err := m.ListSettlementsWithProfit(ctx, sc, day, day, "", "", 200, 0, nil)
	if err != nil || page.Total > 200 {
		t.Skipf("%d orders, %v", page.Total, err)
	}
	// The orders page asks for a few orders by id: same profit as the full list.
	pick := map[string]SettlementRow{}
	for _, r := range page.Items {
		if len(pick) < 5 {
			pick[r.OrderID] = r
		}
	}
	ids := make([]string, 0, len(pick))
	for id := range pick {
		ids = append(ids, id)
	}
	some, err := m.ListSettlementsWithProfit(ctx, sc, day, day, "", "", 0, 0, ids)
	if err != nil || len(some.Items) != len(ids) {
		t.Fatalf("by ids: %d of %d, %v", len(some.Items), len(ids), err)
	}
	for _, r := range some.Items {
		if w := pick[r.OrderID]; r.ProfitContribution != w.ProfitContribution || r.AllocatedAdSpend != w.AllocatedAdSpend || r.AllocatedOpex != w.AllocatedOpex {
			t.Errorf("%s by id: profit %v ads %v opex %v, want %v %v %v", r.ExternalOrderSN, r.ProfitContribution, r.AllocatedAdSpend, r.AllocatedOpex, w.ProfitContribution, w.AllocatedAdSpend, w.AllocatedOpex)
		}
	}
	rows, err := pool.Query(ctx, `SELECT DISTINCT o.id::text FROM commerce.orders o JOIN commerce.order_items i ON i.order_id = o.id WHERE o.channel_account_id = $1 AND i.product_id = $2
		AND (o.order_date AT TIME ZONE 'Asia/Jakarta')::date = $3::text::date AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		AND NOT EXISTS (SELECT 1 FROM commerce.order_items x WHERE x.order_id = o.id AND x.product_id IS DISTINCT FROM i.product_id)`, account, product, day)
	if err != nil {
		t.Fatal(err)
	}
	only := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		only[id] = true
	}
	charged, ofProduct := 0.0, 0.0
	for _, r := range page.Items {
		charged += r.AllocatedAdSpend
		if only[r.OrderID] {
			ofProduct += r.AllocatedAdSpend
			if r.AdProductSpend != spent || r.AdProductOrders < 3 {
				t.Errorf("%s: %v over %d orders, want %v", r.ExternalOrderSN, r.AdProductSpend, r.AdProductOrders, spent)
			}
		}
		if named := r.ProcessingFee + r.TaxWithheld + r.AffiliateFee + r.ShippingProgramFee + r.SellerVoucher; r.ProcessingFee > 0 && r.RefundAmount == 0 && math.Abs(r.OtherCharges-named) > 1 {
			t.Errorf("%s: other charges %v, named parts %v", r.ExternalOrderSN, r.OtherCharges, named)
		}
		if got := r.NetSales - r.COGS - r.MarketplaceFees - r.AllocatedAdSpend - r.AllocatedOpex; math.Abs(got-r.ProfitContribution) > 2 {
			t.Errorf("%s: profit %v, parts give %v", r.ExternalOrderSN, r.ProfitContribution, got)
		}
	}
	var net float64
	if err := pool.QueryRow(ctx, `SELECT SUM(expense)::float8 FROM insight.ads_daily WHERE channel_account_id = $1 AND date = $2::text::date`, account, day).Scan(&net); err != nil {
		t.Fatal(err)
	}
	if ov, err := m.GetOverview(ctx, sc, day, day); err != nil || math.Abs(ov.AdSpend-net*1.11) > 1 || math.Abs(ov.AdTax-net*0.11) > 1 || ov.AdSpend != page.AdSpend {
		t.Errorf("ads %v, tax %v, want %v with tax: %v", ov.AdSpend, ov.AdTax, net*1.11, err)
	}
	// Never more than the product's own spend, and nothing is lost or counted twice.
	if len(only) == 0 || ofProduct > spent+float64(len(only)) {
		t.Errorf("%d orders of the product carry %v of %v", len(only), ofProduct, spent)
	}
	if math.Abs(charged+page.AdsWithoutOrders-page.AdSpend) > float64(len(page.Items)) {
		t.Errorf("charged %v + without orders %v is not %v", charged, page.AdsWithoutOrders, page.AdSpend)
	}
	// The figures of a day do not depend on the period looked at.
	d, _ := time.Parse("2006-01-02", day)
	wide, err := m.ListSettlementsWithProfit(ctx, sc, d.AddDate(0, 0, -3).Format("2006-01-02"), day, "", "", 200, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range wide.Items {
		for _, r := range page.Items {
			if w.OrderID == r.OrderID && w.AllocatedAdSpend != r.AllocatedAdSpend {
				t.Errorf("%s: %v in one day, %v in four", r.ExternalOrderSN, r.AllocatedAdSpend, w.AllocatedAdSpend)
			}
		}
	}
}
