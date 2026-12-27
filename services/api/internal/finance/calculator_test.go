package finance

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// calcProfit is the calculator's formula (apps/web finance/calculator): profit of selling
// units at price, orders of unitsPerOrder each.
func calcProfit(r CalcRates, c CalcCosts, ppn, price, units float64) float64 {
	net := price * units
	orders := units / math.Max(1, r.UnitsPerOrder)
	fees := net*(r.Commission+r.Service+r.Transaction+r.Affiliate+r.Program+r.Tax+r.Voucher+r.Other) +
		orders*(r.ProcessingPerOrder+r.ShippingPerOrder+r.ReturnPerOrder)
	ads := 0.0
	if r.ROAS > 0 {
		ads = net / r.ROAS * (1 + ppn)
	}
	fixed := 0.0
	if c.UnitsPerMonth > 0 {
		fixed = c.FixedPerMonth / c.UnitsPerMonth * units
	}
	return net - r.HPP*units - fees - ads - orders*c.PerOrder - net*c.Percentage - fixed
}

// With the store's own averages the calculator gives the profit /finance shows.
func TestCalculatorMatchesFinanceOnPostgres(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var merchant string
	if err := pool.QueryRow(ctx, `SELECT merchant_id::text FROM inventory.orders GROUP BY 1 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant); err != nil {
		t.Skip(err)
	}
	m, sc := New(pool), Scope{MerchantID: merchant}
	d, err := m.CalculatorDefaults(ctx, sc, "")
	if err != nil {
		t.Fatal(err)
	}
	ov, err := m.GetOverview(ctx, sc, d.From, d.To)
	if err != nil {
		t.Fatal(err)
	}
	if ov.NetSales == 0 {
		t.Skip("no sales in the last 30 days")
	}
	// Over the period itself, the fixed costs are the period's, not 30 days'.
	c := d.Costs
	c.UnitsPerMonth, c.FixedPerMonth = d.Store.Units, c.FixedPerMonth*float64(ov.Days)/30
	got := calcProfit(d.Store, c, d.PPN, d.Store.Price, d.Store.Units)
	want := ov.NetOperatingProfit
	t.Logf("%s..%s calculator %.0f, finance %.0f (net %.0f, %0.f units, rates %+v, costs %+v)", d.From, d.To, got, want, ov.NetSales, d.Store.Units, d.Store, d.Costs)
	// Rates and prices are rounded: within 0.5% of net sales.
	if math.Abs(got-want) > ov.NetSales*0.005 {
		t.Errorf("calculator %.0f, finance %.0f", got, want)
	}
}
