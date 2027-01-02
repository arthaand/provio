package finance

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"PROVIO/api/internal/infrastructure/envfile"
	"PROVIO/api/internal/insight"

	"github.com/jackc/pgx/v5/pgxpool"
)

// /finance and the e-mailed performance report (built from insight) must show
// the same figures for the same month.
func TestFinanceMatchesInsight(t *testing.T) {
	envfile.LoadOptional("../../../../.env", "../../.env", ".env")
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_DATABASE_URL not set; skipping live DB test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("db unreachable: %v", err)
	}

	rows, err := pool.Query(ctx, `
		SELECT merchant_id::text, date_trunc('month', order_date AT TIME ZONE 'Asia/Jakarta')::date
		FROM commerce.orders
		WHERE order_status NOT IN ('CANCELLED', 'UNPAID')
		GROUP BY 1, 2 ORDER BY COUNT(*) DESC LIMIT 4`)
	if err != nil {
		t.Skipf("schema not ready: %v", err)
	}
	type month struct {
		merchant string
		start    time.Time
	}
	var months []month
	for rows.Next() {
		var m month
		if err := rows.Scan(&m.merchant, &m.start); err != nil {
			t.Fatal(err)
		}
		months = append(months, m)
	}
	rows.Close()
	if len(months) == 0 {
		t.Skip("no orders")
	}

	fin, ins := New(pool), insight.New(pool)
	for _, m := range months {
		from, to := m.start.Format("2006-01-02"), m.start.AddDate(0, 1, -1).Format("2006-01-02")
		compare := func(name string, products []string) (FinanceOverview, insight.PeriodFinancials) {
			t.Helper()
			f, err := fin.GetOverview(ctx, Scope{MerchantID: m.merchant, ProductIDs: products}, from, to)
			if err != nil {
				t.Fatal(err)
			}
			r, err := insight.NewComparisons(ins).ComparisonSummary(ctx, m.merchant, insight.ComparisonRequest{
				Granularity: insight.GranularityCustom, ComparisonMode: insight.CompareCustom, ProductIDs: products,
				From: from, To: to, CompFrom: m.start.AddDate(0, -1, 0).Format("2006-01-02"), CompTo: m.start.AddDate(0, 0, -1).Format("2006-01-02"),
			})
			if err != nil {
				t.Fatal(err)
			}
			c := r.Current
			t.Logf("%s %s finance: net=%.0f cogs=%.0f fees=%.0f ads=%.0f rules=%.0f profit=%.0f missing=%d/%d | insight: net=%.0f cost=%.0f profit=%.0f",
				from, name, f.NetSales, f.COGS, f.TotalMarketplaceFees, f.AdSpend, f.ConfiguredCostRulesAmt, f.NetOperatingProfit, f.MissingHPPSKUsCount, f.MissingHPPUnitsCount,
				c.NetRevenue, c.TotalCost, c.NetRevenue-c.TotalCost)
			parts := f.CommissionFees + f.ServiceFees + f.TransactionFees + f.ShippingNetCost + f.ReturnShippingCost +
				f.ProcessingFees + f.TaxWithheld + f.AffiliateFees + f.ShippingProgramFees + f.SellerVouchers + f.OtherCharges
			if math.Abs(parts-f.TotalMarketplaceFees) > 6 {
				t.Errorf("%s %s: fee breakdown %.0f does not add up to %.0f", from, name, parts, f.TotalMarketplaceFees)
			}
			// Each side rounds its components to whole rupiah separately.
			if f.TotalOrders != c.OrdersCount || math.Abs(f.NetSales-c.NetRevenue) > 2 || math.Abs(f.NetOperatingProfit-(c.NetRevenue-c.TotalCost)) > 5 {
				t.Errorf("%s %s: finance net %.0f / profit %.0f, insight net %.0f / profit %.0f",
					from, name, f.NetSales, f.NetOperatingProfit, c.NetRevenue, c.NetRevenue-c.TotalCost)
			}
			return f, c
		}
		whole, _ := compare("all", nil)

		// Split over two halves of the products, the figures add up to the whole;
		// only lines without a product and shop-level ads belong to neither half.
		var a, b []string
		if err := pool.QueryRow(ctx, `
			SELECT COALESCE(array_agg(id) FILTER (WHERE n % 2 = 0), '{}'), COALESCE(array_agg(id) FILTER (WHERE n % 2 = 1), '{}')
			FROM (SELECT id::text, row_number() OVER (ORDER BY id) AS n FROM inventory.products WHERE merchant_id = $1) p`, m.merchant).Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		if len(a) == 0 || len(b) == 0 {
			continue
		}
		fa, _ := compare("half A", a)
		fb, _ := compare("half B", b)
		var noProduct float64
		if err := pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(oi.quantity * GREATEST(oi.original_price, oi.deal_price)), 0)::float8 FROM commerce.order_items oi JOIN commerce.orders o ON o.id = oi.order_id
			WHERE o.merchant_id = $1 AND oi.product_id IS NULL AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2::date::timestamp AT TIME ZONE 'Asia/Jakarta' AND o.order_date < ($3::date + 1)::timestamp AT TIME ZONE 'Asia/Jakarta'`, m.merchant, from, to).Scan(&noProduct); err != nil {
			t.Fatal(err)
		}
		slack := noProduct + 5
		for name, v := range map[string][2]float64{
			"net sales":        {fa.NetSales + fb.NetSales, whole.NetSales},
			"HPP":              {fa.COGS + fb.COGS, whole.COGS},
			"marketplace fees": {fa.TotalMarketplaceFees + fb.TotalMarketplaceFees, whole.TotalMarketplaceFees},
			"cost rules":       {fa.ConfiguredCostRulesAmt + fb.ConfiguredCostRulesAmt, whole.ConfiguredCostRulesAmt},
			"units":            {float64(fa.TotalUnits + fb.TotalUnits), float64(whole.TotalUnits)},
		} {
			if math.Abs(v[0]-v[1]) > slack {
				t.Errorf("%s: %s of both halves %.0f, whole %.0f (slack %.0f)", from, name, v[0], v[1], slack)
			}
		}
		if fa.AdSpend+fb.AdSpend > whole.AdSpend+5 {
			t.Errorf("%s: product ads %.0f exceed all ads %.0f", from, fa.AdSpend+fb.AdSpend, whole.AdSpend)
		}
	}
}
