package zz_scratchq

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"PROVIO/api/internal/insight"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQ(t *testing.T) {
	if os.Getenv("PROVIO_DATABASE_URL") == "" {
		t.Skip("PROVIO_DATABASE_URL not set; skipping scratch DB query test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("PROVIO_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	var seller string
	pool.QueryRow(ctx, `SELECT seller_id::text FROM seller_stores WHERE store_code='STR-MAIN-02'`).Scan(&seller)
	stores := map[string]string{"ALL": ""}
	rows, _ := pool.Query(ctx, `SELECT store_code, id::text FROM seller_stores WHERE seller_id=$1`, seller)
	for rows.Next() {
		var c, id string
		rows.Scan(&c, &id)
		stores[c] = id
	}
	m := insight.New(pool)
	to := time.Now().Truncate(24 * time.Hour)
	from := to.AddDate(0, 0, -29)
	for _, sc := range []string{"ALL", "STR-MAIN-01", "STR-MAIN-02"} {
		c := insight.WithMerchant(ctx, seller)
		c, _ = insight.WithStore(c, stores[sc])
		k, err := m.Dashboard.GetKPISummary(c)
		if err != nil {
			t.Fatal(sc, "kpi", err)
		}
		fmt.Printf("%s kpi=%+v\n", sc, k)
		ov, err := m.ProfitOSOverview(c, seller, "", "", "")
		if err != nil {
			t.Fatal(sc, "overview", err)
		}
		fmt.Printf("%s overview revenue=%.0f products=%d data=%s..%s\n", sc, ov.Current.Revenue, len(ov.Products), ov.DataFrom, ov.DataTo)
		ac, err := m.AdCost(c, seller, from, to)
		if err != nil {
			t.Fatal(sc, "adcost", err)
		}
		fmt.Printf("%s adcost spend=%.0f campaigns=%d shops=%d\n", sc, ac.Totals.Spend, len(ac.Campaigns), len(ac.Shops))
		ae, err := m.AdEngine(c, seller, from, to)
		if err != nil {
			t.Fatal(sc, "adengine", err)
		}
		_ = ae
		if _, err := m.SalesPro.GetDashboardData(c); err != nil {
			t.Fatal(sc, "salespro", err)
		}
		var n int
		dc, _ := insight.WithDateRange(c, from.Format("2006-01-02"), to.Format("2006-01-02"))
		_ = dc
		_ = n
	}
}
