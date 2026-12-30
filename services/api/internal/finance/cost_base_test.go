package finance

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCostBase(t *testing.T) {
	c := newCostBase()
	c.sale("d1", "a", 2, 300)
	c.sale("d1", "b", 1, 100)
	c.sale("d2", "a", 1, 100)
	near := func(name string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	near("packing of a", c.perOrder("a", 10), 30) // not of b's order
	near("packing of all", c.perOrder("", 1), 4)
	near("percentage of b", c.percentage("b", 0.1), 10)
	near("salary of a", c.fixed("a", 20, 2), 40)
	c.spent("b", 50)
	near("rules on d1", c.rulesOn("d1"), 2*10+3*1+10+20)
	near("rules on d2", c.rulesOn("d2"), 10+1+20)
	near("rules on a day without sales", c.rulesOn("d3"), 20)

	perOrder, total := c.ofOrder("a", 100) // a dear and a cheap order pay the same packing
	near("per order", perOrder, 11)
	near("order of a", total, 11+40*100.0/400)
	if cheap, _ := c.ofOrder("a", 1); cheap != perOrder {
		t.Errorf("packing depends on the price: %v", cheap)
	}
	_, b := c.ofOrder("b", 100)
	near("order of b", b, 1+10+50)
	// Together the orders bear everything once.
	_, a1 := c.ofOrder("a", 300) // both orders of d1 in one, so one packing is missing
	near("sum", a1+11+total+b, 30+4+10+40+50)
}

// TestStoresAddUpOnPostgres needs a disposable database with orders of several stores.
func TestStoresAddUpOnPostgres(t *testing.T) {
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
	var merchant string
	var last time.Time
	if err := pool.QueryRow(ctx, `SELECT merchant_id::text, MAX(order_date) FROM commerce.orders WHERE seller_store_id IS NOT NULL GROUP BY 1 HAVING COUNT(DISTINCT seller_store_id) > 1
		ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &last); err != nil {
		t.Skipf("no merchant with several stores: %v", err)
	}
	rows, err := pool.Query(ctx, `SELECT id::text FROM commerce.seller_stores WHERE seller_id = $1`, merchant)
	if err != nil {
		t.Fatal(err)
	}
	var stores []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		stores = append(stores, id)
	}
	m := New(pool)
	from, to := last.AddDate(0, 0, -2).Format("2006-01-02"), last.AddDate(0, 0, -2).Format("2006-01-02")
	all, err := m.GetOverview(ctx, Scope{MerchantID: merchant}, from, to)
	if err != nil {
		t.Fatal(err)
	}
	rules, profit := 0.0, 0.0
	for _, s := range stores {
		one, err := m.GetOverview(ctx, Scope{MerchantID: merchant, StoreID: s}, from, to)
		if err != nil {
			t.Fatal(err)
		}
		rules, profit = rules+one.ConfiguredCostRulesAmt, profit+one.NetOperatingProfit
		page, err := m.ListSettlementsWithProfit(ctx, Scope{MerchantID: merchant, StoreID: s}, from, to, "", "", 200, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total == 0 || page.Total > 200 {
			continue
		}
		opex := 0.0
		for _, r := range page.Items {
			opex += r.AllocatedOpex
		}
		if math.Abs(opex-one.ConfiguredCostRulesAmt-one.PostedExpensesAmt) > float64(len(page.Items)) {
			t.Errorf("store %s: its %d orders bear %v of %v", s, len(page.Items), opex, one.ConfiguredCostRulesAmt+one.PostedExpensesAmt)
		}
	}
	if math.Abs(rules-all.ConfiguredCostRulesAmt) > 5 || math.Abs(profit-all.NetOperatingProfit) > 10 {
		t.Errorf("stores: rules %v, profit %v; all together: %v, %v", rules, profit, all.ConfiguredCostRulesAmt, all.NetOperatingProfit)
	}
	if n := len(all.DailyTrend); n != 1 || math.Abs(all.DailyTrend[0].NetProfit-all.NetOperatingProfit) > 10 {
		t.Errorf("daily trend %+v, profit %v", all.DailyTrend, all.NetOperatingProfit)
	}
}
