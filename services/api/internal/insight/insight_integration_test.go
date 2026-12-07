package insight

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestInsightQueriesRunOnPostgres loads synthetic Shopee orders, ads and costs for
// a throwaway merchant and runs every PROViO Insight query against PostgreSQL.
// It catches SQL that broke while moving from the "shopee" to the "insight" schema.
func TestInsightQueriesRunOnPostgres(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // registered first, so it runs after the data cleanup below
	if err := EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := EnsureAdsCostSchema(ctx, New(pool)); err != nil {
		t.Fatal(err)
	}

	const merchantID = "7f3e2a10-0000-4000-8000-00000000a11c"
	other := "7f3e2a10-0000-4000-8000-00000000b22d"
	for _, id := range []string{merchantID, other} {
		if _, err := pool.Exec(ctx, `INSERT INTO merchants (id, name) VALUES ($1, 'insight-test') ON CONFLICT (id) DO NOTHING`, id); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"shopee_ads_campaign_daily", "shopee_ads_campaigns", "shopee_ads_daily"} {
			if _, err := pool.Exec(context.Background(), "DELETE FROM insight."+table+" WHERE merchant_id = ANY($1::uuid[])", []string{merchantID, other}); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
		if _, err := pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = ANY($1::uuid[]) AND name = 'insight-test'`, []string{merchantID, other}); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	seed(t, pool, merchantID)
	// A second merchant's rows must never show up in the first merchant's analytics.
	if _, err := pool.Exec(ctx, `INSERT INTO insight.fact_order_lines (order_item_id, merchant_id, order_id, line_no, order_sn, channel,
		order_status, status_label, product_name, quantity, order_buyer_paid, line_net, created_at_wib, city, source_updated_at)
		VALUES (gen_random_uuid(), $1, gen_random_uuid(), 1, 'LEAK-1', 'Shopee', 'COMPLETED', 'Selesai',
		        'Produk Bocor', 1, 999999999, 999999999, now(), 'Kota Bocor', now())`, other); err != nil {
		t.Fatal(err)
	}

	m := New(pool)
	sctx := WithMerchant(ctx, merchantID)
	run := func(name string, fn func() (any, error)) {
		t.Run(name, func(t *testing.T) {
			if _, err := fn(); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		})
	}
	status := "Selesai"
	run("kpi", func() (any, error) { return m.Dashboard.GetKPISummary(sctx) })
	run("salespro dashboard", func() (any, error) { return m.SalesPro.GetDashboardData(sctx) })
	run("salespro daily trend", func() (any, error) { d, _, err := m.SalesPro.GetDailyTrend(sctx, 1, 100); return d, err })
	run("salespro daily details", func() (any, error) {
		d, _, err := m.SalesPro.GetDailyProductDetails(sctx, "2026-11-10", 1, 10)
		return d, err
	})
	run("salespro city", func() (any, error) { return m.SalesPro.GetRevenueByCity(sctx) })
	run("salespro aov user", func() (any, error) { return m.SalesPro.GetAOVPerUser(sctx) })
	run("salespro aov range", func() (any, error) { return m.SalesPro.GetAOVRange(sctx) })
	run("adengine report", func() (any, error) {
		rep, err := m.AdEngine(ctx, merchantID, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
		if err == nil && len(rep.Campaigns) != 7 {
			err = fmt.Errorf("adengine campaigns = %d, want 7", len(rep.Campaigns))
		}
		return rep, err
	})
	run("opscore summary", func() (any, error) { return m.OpsCore.GetSummary(sctx) })
	run("opscore p95", func() (any, error) { return m.OpsCore.GetP95Performance(sctx) })
	run("opscore shipping", func() (any, error) { return m.OpsCore.GetCityShipping(sctx) })
	run("opscore trend", func() (any, error) { return m.OpsCore.GetProcessingTrend(sctx) })
	run("opscore sla", func() (any, error) { return m.OpsCore.GetSLARisk(sctx) })
	run("opscore returns", func() (any, error) { return m.OpsCore.GetCityReturnRate(sctx) })
	run("opscore couriers", func() (any, error) { return m.OpsCore.GetCourierPerformance(sctx) })
	run("opscore status", func() (any, error) { return m.OpsCore.GetStatusDistribution(sctx) })
	run("riskguard returns", func() (any, error) { return m.RiskGuard.GetProductReturnRisk(sctx) })
	run("riskguard returns sku", func() (any, error) { return m.RiskGuard.GetSKUReturnRisk(sctx, "Produk 1") })
	run("riskguard sla", func() (any, error) { return m.RiskGuard.GetSLARiskAlert(sctx) })
	run("riskguard cities", func() (any, error) { return m.RiskGuard.GetCityRisk(sctx) })
	run("riskguard city sku", func() (any, error) { return m.RiskGuard.GetCityReturnDetails(sctx, "Kota Bandung") })
	run("riskguard sales trend", func() (any, error) { return m.RiskGuard.GetSalesTrendRisk(sctx) })
	run("riskguard revenue drop", func() (any, error) { return m.RiskGuard.GetRevenueDropRisk(sctx) })
	run("riskguard cannibalization", func() (any, error) { return m.RiskGuard.GetSKUCannibalization(sctx) })
	run("riskguard dead stock", func() (any, error) { return m.RiskGuard.GetDeadStockRisk(sctx, merchantID) })
	run("days clustering", func() (any, error) { return m.ProfitOS.GetDaysClustering(sctx, status) })
	run("profit statuses", func() (any, error) { return m.ProfitOS.GetOrderStatuses(sctx) })
	run("profit performance", func() (any, error) { return m.ProfitOS.GetProductPerformance(sctx, status) })
	run("profit clustering", func() (any, error) { return m.ProfitOS.GetProductClustering(sctx, status) })
	run("profit sku performance", func() (any, error) { return m.ProfitOS.GetSKUPerformance(sctx, status) })
	run("profit sku clustering", func() (any, error) { return m.ProfitOS.GetSKUClustering(sctx, status) })
	run("profit bcg parent", func() (any, error) { return m.ProfitOS.GetBCGMatrix(sctx, "parent", status) })
	run("profit bcg variant", func() (any, error) { return m.ProfitOS.GetBCGMatrix(sctx, "variant", status) })
	run("profit pareto", func() (any, error) { return m.ProfitOS.GetParetoAnalysis(sctx, status) })
	run("profit cogs", func() (any, error) { return m.ProfitOS.GetCOGSDetail(sctx, status) })
	run("profit processing", func() (any, error) { return m.ProfitOS.GetProcessingDetail(sctx, status) })
	run("profit daily", func() (any, error) { return m.ProfitOS.GetDailyProfitTrend(sctx, status) })
	run("profit order count", func() (any, error) { return m.ProfitOS.GetTotalOrdersCount(sctx, status) })
	run("profit internal costs", func() (any, error) { return m.ProfitOS.GetInternalCosts(sctx) })
	run("profit ads fee", func() (any, error) { return m.ProfitRepo.GetTotalAdsFee(sctx) })
	run("profit raw ads", func() (any, error) { return m.ProfitRepo.GetRawAdsPerformance(sctx) })
	run("profit unallocated ads", func() (any, error) { return m.ProfitRepo.GetUnallocatedAds(sctx, "Semua Pesanan") })
	run("profit canceled ads", func() (any, error) { return m.ProfitRepo.GetCanceledAds(sctx) })
	run("costs lookups", func() (any, error) {
		if _, err := m.Costs.GetCategories(sctx); err != nil {
			return nil, err
		}
		if _, err := m.Costs.GetCalculationTypes(sctx); err != nil {
			return nil, err
		}
		return m.Costs.GetCostSourceTypes(sctx)
	})
	run("profitos overview", func() (any, error) {
		ov, err := m.ProfitOSOverview(sctx, merchantID, "2026-10-01", "2026-10-31", BasisCompleted)
		if err == nil {
			c := ov.Current
			sum := 0.0
			for _, x := range c.Costs {
				sum += x.Amount
			}
			switch {
			case c.Revenue <= 0 || c.Orders == 0 || ov.Previous == nil:
				err = fmt.Errorf("overview: revenue %v orders %d previous %v", c.Revenue, c.Orders, ov.Previous)
			case c.AdSpend != 400000*30:
				err = fmt.Errorf("ad spend = %v, want the 30 synced days", c.AdSpend)
			case c.Profit != c.Revenue-sum:
				err = fmt.Errorf("profit %v != revenue %v - costs %v", c.Profit, c.Revenue, sum)
			}
		}
		if err == nil {
			_, err = m.ProfitOSOverview(sctx, merchantID, "", "", BasisCompleted)
		}
		if err == nil {
			var act ProfitOSOverview
			act, err = m.ProfitOSOverview(sctx, merchantID, "2026-10-01", "2026-10-31", BasisActive)
			if err == nil && act.Current.Orders <= ov.Current.Orders {
				err = fmt.Errorf("active orders %d should exceed completed %d", act.Current.Orders, ov.Current.Orders)
			}
		}
		return nil, err
	})
	run("product cost list", func() (any, error) {
		list, total, err := m.ProductCosts(sctx, merchantID, "Produk 1", 10, 0)
		if err == nil && (total != 3 || len(list) != 3 || list[0].AdminFeePct != 0.08) {
			err = fmt.Errorf("product costs = %d/%d, first %+v", len(list), total, list)
		}
		return list, err
	})
	run("costs list", func() (any, error) {
		d, _, err := m.Costs.GetCosts(sctx, merchantID, "", "id", "desc", 10, 0)
		return d, err
	})

	t.Run("tenant isolation", func(t *testing.T) {
		n, err := m.ProfitOS.GetTotalOrdersCount(sctx, "Semua Pesanan")
		if err != nil {
			t.Fatal(err)
		}
		kpi, err := m.Dashboard.GetKPISummary(sctx)
		if err != nil {
			t.Fatal(err)
		}
		if s := fmt.Sprintf("%+v", kpi); n == 0 || len(s) == 0 {
			t.Fatalf("no data for merchant: orders=%d kpi=%s", n, s)
		}
		var leaked int
		rows, err := m.SalesPro.GetRevenueByCity(sctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.Revenue >= 999999999 {
				leaked++
			}
		}
		if leaked > 0 {
			t.Fatal("another merchant's order appeared in this merchant's analytics")
		}
	})
}

func seed(t *testing.T, pool *pgxpool.Pool, merchantID string) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		// Sales go into the warehouse fact; the analyses read them through the orders_detail view.
		`INSERT INTO insight.fact_order_lines (order_item_id, merchant_id, order_id, line_no, order_sn, channel,
			order_status, status_label, return_label, shipping_carrier, ship_by_at_wib, shipped_at_wib, created_at_wib,
			paid_at_wib, completed_at_wib, payment_method, parent_sku, sku, product_name, variation_name,
			original_price, deal_price, quantity, returned_quantity, order_buyer_paid, seller_discount,
			order_voucher_seller, order_estimated_shipping, buyer_username, city, province,
			line_gross, line_net, line_share, order_quantity, source_updated_at)
		SELECT gen_random_uuid(), $1::uuid, md5($1::text || 'ORD-' || g)::uuid, 1, 'ORD-' || g, 'Shopee',
			(ARRAY['COMPLETED','COMPLETED','COMPLETED','CANCELLED','SHIPPED'])[1 + g % 5],
			(ARRAY['Selesai','Selesai','Selesai','Batal','Sedang Dikirim'])[1 + g % 5],
			CASE WHEN g % 11 = 0 THEN 'Permintaan Pengembalian' ELSE '' END,
			(ARRAY['J&T Express','SiCepat REG','Shopee Xpress'])[1 + g % 3],
			ts + interval '2 day', ts + interval '1 day' + (g % 4) * interval '6 hour', ts, ts + interval '10 minute', ts + interval '5 day',
			(ARRAY['COD','ShopeePay'])[1 + g % 2], 'SKU-' || (g % 7), 'SKU-' || (g % 7) || '-' || (g % 3), 'Produk ' || (g % 7),
			'Var ' || (g % 3), 120000, 100000, 1 + g % 3, CASE WHEN g % 13 = 0 THEN 1 ELSE 0 END,
			100000 * (1 + g % 3), 10000, 5000, 9000, 'buyer' || (g % 40),
			(ARRAY['Kota Bandung','Kota Surabaya','Jakarta Selatan','Kota Medan'])[1 + g % 4],
			(ARRAY['Jawa Barat','Jawa Timur','DKI Jakarta','Sumatera Utara'])[1 + g % 4],
			120000 * (1 + g % 3), 100000 * (1 + g % 3), 1, 1 + g % 3, now()
		FROM generate_series(1, 600) g, LATERAL (SELECT timestamp '2026-09-01' + (g % 90) * interval '1 day' + (g % 24) * interval '1 hour' AS ts) d`,
		// Shopee Ads (Ad Cost): 7 product campaigns over 30 days; ads_performance is a view over them.
		`INSERT INTO insight.shopee_ads_campaigns (merchant_id, channel_account_id, campaign_id, ad_type, name, status, placement, item_ids)
		SELECT $1, '7f3e2a10-0000-4000-8000-0000000ad5c0', 9000 + g, 'manual', 'Produk ' || g, 'ongoing', 'all', ARRAY[100 + g]::bigint[]
		FROM generate_series(1, 7) g`,
		`INSERT INTO insight.shopee_ads_campaign_daily (merchant_id, channel_account_id, campaign_id, date, impressions, clicks, expense,
			broad_orders, broad_items_sold, broad_gmv)
		SELECT $1, '7f3e2a10-0000-4000-8000-0000000ad5c0', 9000 + g, date '2026-10-01' + d, 300 * g, 10 * g, 13000 * g,
			g, g, 85000 * g
		FROM generate_series(1, 7) g, generate_series(0, 29) d`,
		`INSERT INTO insight.shopee_ads_daily (merchant_id, channel_account_id, date, impressions, clicks, expense, broad_orders,
			broad_items_sold, broad_gmv)
		SELECT $1, '7f3e2a10-0000-4000-8000-0000000ad5c0', date '2026-10-01' + d, 8400, 280, 400000, 28, 28, 2400000
		FROM generate_series(0, 29) d`,
		`INSERT INTO insight.product_cost (merchant_id, code, name, parent_sku, variation_sku, cogs, admin_fee_pct, promo_service_fee_pct,
			free_shipping_service_fee_pct, source)
		SELECT $1, 'P' || (g % 7), 'Produk ' || (g % 7), 'SKU-' || (g % 7), 'SKU-' || (g % 7) || '-' || (g / 7), 55000, 8.0, 4.5, 4.0, 'SENTRIX'
		FROM generate_series(0, 20) g`,
		`INSERT INTO insight.costs (merchant_id, name, category_id, calculation_type_id, cost_source_type_id, value, value_type)
		SELECT $1, v.name, cat.id, ct.id, cst.id, v.value, 'amount'
		FROM (VALUES ('Biaya Proses Pesanan', 'Biaya Marketplace', 'PER_ORDER', 'SHOPEE', 1250),
		             ('Biaya Packing', 'Biaya Pengemasan', 'PER_ORDER', 'INTERNAL', 1000),
		             ('Gaji', 'Biaya Operasional', 'PER_MONTH', 'INTERNAL', 2400000)) v(name, cat, calc, src, value)
		JOIN insight.cost_categories cat ON cat.name = v.cat
		JOIN insight.calculation_types ct ON ct.code = v.calc
		JOIN insight.cost_source_types cst ON cst.code = v.src`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(ctx, s, merchantID); err != nil {
			t.Fatalf("seed: %v\n%s", err, s)
		}
	}
}
