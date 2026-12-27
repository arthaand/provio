package finance

import (
	"context"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The products add up to /finance for the same period: net sales, HPP, marketplace
// deductions, and the operating costs Cost Management charges to orders.
func TestProductCostsAddUpToFinanceOnPostgres(t *testing.T) {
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
	if err := pool.QueryRow(ctx, `SELECT merchant_id::text, to_char(MAX(order_date AT TIME ZONE 'Asia/Jakarta') - interval '20 days', 'YYYY-MM-DD'),
		to_char(MAX(order_date AT TIME ZONE 'Asia/Jakarta'), 'YYYY-MM-DD') FROM inventory.orders WHERE order_status = 'COMPLETED'
		GROUP BY 1 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &from, &to); err != nil {
		t.Skipf("no orders: %v", err)
	}
	m, sc := New(pool), Scope{MerchantID: merchant}
	for _, period := range [][2]string{{from, to}, {"", ""}} { // a period, and all time
		checkProductCosts(t, m, sc, period[0], period[1])
	}
}

func checkProductCosts(t *testing.T, m *Module, sc Scope, from, to string) {
	t.Helper()
	ctx := context.Background()
	ov, err := m.GetOverview(ctx, sc, from, to)
	if err != nil {
		t.Fatal(err)
	}
	items, err := m.ProductCosts(ctx, sc, from, to, false, false)
	if err != nil || len(items) == 0 {
		t.Fatalf("%d products, %v", len(items), err)
	}
	// The variants add up to their products.
	variants, err := m.ProductCosts(ctx, sc, from, to, false, true)
	if err != nil || len(variants) < len(items) {
		t.Fatalf("%d variants of %d products, %v", len(variants), len(items), err)
	}
	byProduct := map[string][3]float64{} // net, profit, variants
	for _, v := range variants {
		k := v.Key[:strings.Index(v.Key, "|")]
		byProduct[k] = [3]float64{byProduct[k][0] + v.NetSales, byProduct[k][1] + v.Profit, byProduct[k][2] + 1}
	}
	for _, p := range items {
		// Each figure is rounded per variant: up to Rp1 for each of the six costs.
		got := byProduct[p.Key]
		if math.Abs(got[0]-p.NetSales) > got[2] || math.Abs(got[1]-p.Profit) > 6*got[2] {
			t.Errorf("%s: variants net %.0f profit %.0f, product %.0f / %.0f", p.ProductName, got[0], got[1], p.NetSales, p.Profit)
		}
	}
	var net, cogs, fees, ops, ads float64
	for _, p := range items {
		net += p.NetSales
		cogs += p.COGS
		fees += p.Fees.Total
		ops += p.PerOrder + p.Fixed
		ads += p.Ads
		parts := p.Fees.Commission + p.Fees.Service + p.Fees.Transaction + p.Fees.Shipping + p.Fees.ReturnShipping + p.Fees.Affiliate +
			p.Fees.Program + p.Fees.Processing + p.Fees.Tax + p.Fees.Voucher + p.Fees.Other
		if math.Abs(parts-p.Fees.Total) > 12 {
			t.Errorf("%s: fee parts %.0f, total %.0f", p.ProductName, parts, p.Fees.Total)
		}
		if got := p.NetSales - p.COGS - p.Fees.Total - p.Ads - p.PerOrder - p.Fixed; math.Abs(got-p.Profit) > 1 {
			t.Errorf("%s: profit %.0f, parts give %.0f", p.ProductName, p.Profit, got)
		}
	}
	n := float64(len(items))
	t.Logf("%s..%s %d products: net %.0f/%.0f cogs %.0f/%.0f fees %.0f/%.0f ops %.0f/%.0f ads %.0f/%.0f", from, to, len(items),
		net, ov.NetSales, cogs, ov.COGS, fees, ov.TotalMarketplaceFees, ops, ov.ConfiguredCostRulesAmt+ov.PostedExpensesAmt, ads, ov.AdSpend)
	for name, d := range map[string]float64{"net sales": net - ov.NetSales, "HPP": cogs - ov.COGS, "marketplace fees": fees - ov.TotalMarketplaceFees} {
		if math.Abs(d) > n {
			t.Errorf("%s off by %.0f", name, d)
		}
	}
	if ads > ov.AdSpend+n {
		t.Errorf("product ads %.0f above the period's %.0f", ads, ov.AdSpend)
	}
	if ops > ov.ConfiguredCostRulesAmt+ov.PostedExpensesAmt+n {
		t.Errorf("operating costs %.0f above the period's %.0f", ops, ov.ConfiguredCostRulesAmt+ov.PostedExpensesAmt)
	}
	// What /finance shows as profit: the products' profit less the ads of products nobody
	// ordered that day and the costs no order bears.
	var profit float64
	for _, p := range items {
		profit += p.Profit
	}
	finOps := ov.ConfiguredCostRulesAmt + ov.PostedExpensesAmt
	if gap := ov.NetOperatingProfit - (profit - (ov.AdSpend - ads) - (finOps - ops)); math.Abs(gap) > n {
		t.Errorf("profit off by %.0f against /finance", gap)
	}
}
