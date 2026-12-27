package finance

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The ProfitOS Overview is /finance: on the active basis the same net sales, costs and
// profit, its lines adding up to the Finance figures.
func TestProfitOverviewMatchesFinanceOnPostgres(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var merchant, from, to string
	if err := pool.QueryRow(ctx, `SELECT merchant_id::text, to_char(MAX(order_date AT TIME ZONE 'Asia/Jakarta') - interval '29 days', 'YYYY-MM-DD'),
		to_char(MAX(order_date AT TIME ZONE 'Asia/Jakarta'), 'YYYY-MM-DD') FROM inventory.orders WHERE order_status = 'COMPLETED'
		GROUP BY 1 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &from, &to); err != nil {
		t.Skipf("no orders: %v", err)
	}
	m, sc := New(pool), Scope{MerchantID: merchant}
	for _, period := range [][2]string{{from, to}, {"", ""}} {
		ov, err := m.GetOverview(ctx, sc, period[0], period[1])
		if err != nil {
			t.Fatal(err)
		}
		po, err := m.ProfitOverview(ctx, sc, period[0], period[1], false)
		if err != nil {
			t.Fatal(err)
		}
		c := po.Current
		sums := map[string]float64{}
		for _, l := range c.Costs {
			sums[l.Group] += l.Amount
		}
		near := func(what string, got, want, tol float64) {
			t.Helper()
			if math.Abs(got-want) > tol {
				t.Errorf("%s..%s %s: %.0f, finance %.0f", ov.From, ov.To, what, got, want)
			}
		}
		near("net sales", c.Revenue, ov.NetSales, 0)
		near("profit", c.Profit, ov.NetOperatingProfit, 0)
		near("orders", float64(c.Orders), float64(ov.TotalOrders), 0)
		near("HPP", sums["PRODUCT"], ov.COGS, 0)
		near("ads", sums["ADS"], ov.AdSpend, 0)
		near("marketplace", sums["MARKETPLACE"], ov.TotalMarketplaceFees, 6)
		near("operating", sums["OPERATIONAL"], ov.ConfiguredCostRulesAmt+ov.PostedExpensesAmt, 2)
		near("lines", sums["PRODUCT"]+sums["ADS"]+sums["MARKETPLACE"]+sums["OPERATIONAL"], c.TotalCost, 8)
		var dayNet, dayProfit, unalloc float64
		for _, d := range po.Daily {
			dayNet += d.Revenue
			dayProfit += d.Profit
		}
		near("daily net sales", dayNet, ov.NetSales, float64(len(po.Daily)))
		near("daily profit", dayProfit, ov.NetOperatingProfit, float64(3*len(po.Daily)))
		for _, a := range po.Unallocated {
			unalloc += a.Spend
		}
		near("ads without a sale", unalloc, c.AdSpend-c.AdSpendProducts, 2)
		var prodProfit float64
		for _, p := range po.Products {
			prodProfit += p.Profit
		}
		// Products bear their own ads; the ads without a sale come on top.
		near("products less unassigned ads", prodProfit-unalloc, c.Profit, 10)
		t.Logf("%s..%s net %.0f profit %.0f fees %.0f ops %.0f ads %.0f (products %.0f) roas %.2f/%.2f prev=%v",
			ov.From, ov.To, c.Revenue, c.Profit, sums["MARKETPLACE"], sums["OPERATIONAL"], c.AdSpend, c.AdSpendProducts, c.ROAS, c.BreakEvenROAS, po.Previous != nil)

		done, err := m.ProfitOverview(ctx, sc, period[0], period[1], true)
		if err != nil {
			t.Fatal(err)
		}
		d := done.Current
		if d.Revenue > c.Revenue || d.Orders > c.Orders {
			t.Errorf("completed %.0f/%d above active %.0f/%d", d.Revenue, d.Orders, c.Revenue, c.Orders)
		}
		total := 0.0
		for _, l := range d.Costs {
			total += l.Amount
		}
		near("completed lines", total, d.TotalCost, 0)
		near("completed profit", d.Profit, d.Revenue-d.TotalCost, 0)
		t.Logf("completed: net %.0f orders %d profit %.0f", d.Revenue, d.Orders, d.Profit)
	}
}
