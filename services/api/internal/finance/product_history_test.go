package finance

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHistoryCombos(t *testing.T) {
	day := func(price, units, profit, spend, roas float64) HistoryDay {
		return HistoryDay{Price: price, Units: units, NetSales: price * units, Profit: profit, AdSpend: spend, ROAS: roas, AdGMV: roas * spend / 1.11}
	}
	var days []HistoryDay
	for i := 0; i < 4; i++ {
		days = append(days, day(20000, 5, 30000, 11100, 6)) // cheap, ROAS 5–8: Rp30k a day
		days = append(days, day(30000, 2, 20000, 0, 0))     // dear, no ads
	}
	days = append(days, day(30000, 1, 90000, 1110, 10), HistoryDay{Profit: -5000, AdSpend: 5000}) // one lucky day; a day of ads only
	combos, best := historyCombos(days)
	if best == nil || best.ROASBand != "5 – 8" || best.ProfitPerDay != 30000 || best.Days != 4 || !best.LowData || best.ROAS != 6 {
		t.Fatalf("best %+v of %+v", best, combos)
	}
	if combos[0].ProfitPerDay != 90000 || combos[0].Best {
		t.Errorf("a single day is not recommended: %+v", combos[0])
	}
	if c, b := historyCombos(nil); len(c) != 0 || b != nil {
		t.Error("no days")
	}
}

func TestProductHistoryOnPostgres(t *testing.T) {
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
	var merchant, to string
	if err := pool.QueryRow(ctx, `SELECT merchant_id::text, to_char(MAX(order_date AT TIME ZONE 'Asia/Jakarta'), 'YYYY-MM-DD') FROM inventory.orders
		WHERE order_status = 'COMPLETED' GROUP BY 1 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &to); err != nil {
		t.Skipf("no orders: %v", err)
	}
	m, sc := New(pool), Scope{MerchantID: merchant}
	items, err := m.ProductCosts(ctx, sc, "", to, false, false)
	if err != nil || len(items) == 0 {
		t.Fatal(err)
	}
	top := items[0]
	h, err := m.ProductHistory(ctx, sc, top.Key, "", to)
	if err != nil {
		t.Fatal(err)
	}
	// The days with sales add up to the product.
	var net, profit float64
	for _, d := range h.Days {
		net += d.NetSales
		if d.Units > 0 {
			profit += d.Profit
		}
	}
	if d := net - top.NetSales; d > float64(len(h.Days)) || d < -float64(len(h.Days)) {
		t.Errorf("days net %.0f, product %.0f", net, top.NetSales)
	}
	if d := profit - top.Profit; d > float64(3*len(h.Days)) || d < -float64(3*len(h.Days)) {
		t.Errorf("days profit %.0f, product %.0f", profit, top.Profit)
	}
	t.Logf("%s: %d days, %d combos, best %+v, ad-only %d days %.0f, targets since %q", h.ProductName, len(h.Days), len(h.Combos), h.Best, h.AdOnlyDays, h.AdOnlyLoss, h.TargetsSince)
}
