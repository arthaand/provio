package insight

import (
	"context"
	"errors"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/channelintegration"
	"sentrix/api/internal/infrastructure/providers/shopee"
)

func conversionDay(date string, clicks, adOrders int64, hours map[int]ConversionCount) ConversionDay {
	d := ConversionDay{Date: date, ConversionCount: ConversionCount{Clicks: clicks, AdOrders: adOrders}, Hours: make([]ConversionCount, 24)}
	for h, c := range hours {
		d.Hours[h] = c
		d.Orders += c.Orders
		d.HasHours = d.HasHours || c.Clicks > 0
	}
	return d
}

func TestConversionSummary(t *testing.T) {
	r := ConversionReport{HourlyDays: 1, Daily: []ConversionDay{
		conversionDay("2026-12-01", 400, 8, nil), // 2%
		conversionDay("2026-12-02", 1000, 35, map[int]ConversionCount{
			3:  {Clicks: 5, AdOrders: 2},  // 40% of five clicks is noise
			4:  {Clicks: 30, AdOrders: 3}, // and so are 10% of thirty beside hours of hundreds
			19: {Clicks: 900, AdOrders: 27},
			20: {Clicks: 900, AdOrders: 45},
			21: {Clicks: 900, AdOrders: 27},
		}),
		conversionDay("2026-12-03", 20, 5, nil), // too few clicks to rank
	}}
	r.Current = HeatmapMeasures{Clicks: 1420, AdOrders: 48}
	r.PreviousAds = &HeatmapMeasures{Clicks: 1000, AdOrders: 40}
	r.summarize()
	if len(r.TopHours) != 3 || r.TopHours[0] != (ConversionTop{"20:00–21:00", 5}) {
		t.Errorf("top hours = %+v", r.TopHours)
	}
	if len(r.TopDays) != 2 || r.TopDays[0].Label != "Rabu, 2 Des 2026" || math.Abs(r.TopDays[0].Value-3.5) > 1e-9 {
		t.Errorf("top days = %+v", r.TopDays)
	}
	text := ""
	for _, i := range r.Insights {
		text += i.Text + "\n"
	}
	for _, want := range []string{"Rabu, 2 Des 2026 pukul 20:00 (5,00%)", "19:00–22:00 (rata-rata 3,67%)", "3,38% (turun 0,62 pp"} {
		if !strings.Contains(text, want) {
			t.Errorf("insights miss %q:\n%s", want, text)
		}
	}
}

// Without clicks per hour nothing may be presented as an hourly conversion.
func TestConversionSummaryWithoutHourlyClicks(t *testing.T) {
	r := ConversionReport{Daily: []ConversionDay{conversionDay("2026-12-01", 400, 8, map[int]ConversionCount{20: {Orders: 7}, 9: {Orders: 2}})}}
	r.summarize()
	if len(r.TopHours) != 2 || r.TopHours[0] != (ConversionTop{"20:00–21:00", 7}) {
		t.Errorf("top hours = %+v", r.TopHours)
	}
	for _, i := range r.Insights {
		if strings.Contains(i.Text, "Jam konversi") || strings.Contains(i.Text, "pukul") {
			t.Errorf("hourly conversion claimed: %s", i.Text)
		}
	}
	empty := ConversionReport{}
	empty.summarize()
	if empty.TopHours == nil || empty.TopDays == nil || len(empty.Insights) != 0 {
		t.Errorf("empty period: %+v", empty)
	}
}

type fakeAdsHours struct {
	asked  []string
	failOn string
}

func (f *fakeAdsHours) FetchShopeeAds(context.Context, string, time.Time, time.Time, bool) ([]channelintegration.ShopeeAdsResult, error) {
	return nil, nil
}

func (f *fakeAdsHours) FetchShopeeAdsHourly(_ context.Context, _, _ string, days []channelintegration.ShopeeAdsHourlyDay, save func(channelintegration.ShopeeAdsHourlyResult) error) error {
	for _, d := range days {
		date := d.Date.Format("2006-01-02")
		if date == f.failOn {
			return errors.New("ads.rate_limit.exceed_shop_api")
		}
		f.asked = append(f.asked, date)
		res := channelintegration.ShopeeAdsHourlyResult{Date: d.Date, Campaigns: map[int64][]shopee.AdsHourMetrics{},
			Shop: []shopee.AdsHourMetrics{{Hour: 20, AdsMetrics: shopee.AdsMetrics{Impressions: 900, Clicks: 100, BroadOrders: 4}}}}
		for _, id := range d.CampaignIDs {
			res.Campaigns[id] = []shopee.AdsHourMetrics{{Hour: 20, AdsMetrics: shopee.AdsMetrics{Clicks: 80, BroadOrders: 3}}}
		}
		if err := save(res); err != nil {
			return err
		}
	}
	return nil
}

func TestShopeeAdsHourlySync(t *testing.T) {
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
	m := New(pool)
	if err := errors.Join(EnsureSchema(ctx, pool), EnsureAdsCostSchema(ctx, m)); err != nil {
		t.Fatal(err)
	}
	const merchant, shop = "7f3e2a10-0000-4000-8000-00000000c33e", "7f3e2a10-0000-4000-8000-00000000c33f"
	clean := func() {
		for _, table := range []string{"shopee_ads_daily", "shopee_ads_campaign_daily", "shopee_ads_sync", "shopee_ads_hourly", "shopee_ads_campaign_hourly", "shopee_ads_hourly_days"} {
			if _, err := pool.Exec(ctx, "DELETE FROM insight."+table+" WHERE merchant_id = $1", merchant); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	}
	clean()
	t.Cleanup(clean)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().In(wib)
	ago := func(n int) string { return now.AddDate(0, 0, -n).Format("2006-01-02") }
	exec(`INSERT INTO insight.shopee_ads_sync (merchant_id, channel_account_id) VALUES ($1, $2)`, merchant, shop)
	for n, clicks := range map[int]int{0: 100, 1: 100, 5: 0, 20: 100, 120: 100} { // day 5 had no ads, day 120 is too old
		exec(`INSERT INTO insight.shopee_ads_daily (merchant_id, channel_account_id, date, clicks, broad_orders) VALUES ($1, $2, $3, $4, $5)`, merchant, shop, ago(n), clicks, clicks/25)
	}
	exec(`INSERT INTO insight.shopee_ads_campaign_daily (merchant_id, channel_account_id, campaign_id, date, clicks, broad_orders) VALUES ($1, $2, 9, $3, 80, 3), ($1, $2, 8, $3, 0, 0)`, merchant, shop, ago(0))

	f := &fakeAdsHours{failOn: ago(20)}
	m.SetAdsFetcher(f)
	// Newest first; the days before a rate limit are kept.
	saved, err := m.SyncShopeeAdsHourly(ctx, merchant, 10)
	if err == nil || saved != 2 || strings.Join(f.asked, " ") != ago(0)+" "+ago(1) {
		t.Fatalf("first run: saved %d, asked %v, err %v", saved, f.asked, err)
	}
	f.failOn, f.asked = "", nil
	if saved, err = m.SyncShopeeAdsHourly(ctx, merchant, 10); err != nil || saved != 1 || f.asked[0] != ago(20) {
		t.Fatalf("second run resumes: saved %d, asked %v, err %v", saved, f.asked, err)
	}
	// An hour later today and yesterday are pulled again, day 20 is final.
	exec(`UPDATE insight.shopee_ads_hourly_days SET synced_at = now() - interval '1 hour' WHERE merchant_id = $1`, merchant)
	f.asked = nil
	if saved, err = m.SyncShopeeAdsHourly(ctx, merchant, 10); err != nil || saved != 2 {
		t.Fatalf("refresh: saved %d, asked %v, err %v", saved, f.asked, err)
	}

	r, err := m.ConversionReport(ctx, merchant, ago(1), ago(0), "")
	if err != nil {
		t.Fatal(err)
	}
	if r.HourlyDays != 2 || r.ClickDays != 2 || r.Daily[1].Hours[20] != (ConversionCount{Clicks: 100, AdOrders: 4}) || r.TopHours[0].Value != 4 {
		t.Errorf("report: %d of %d days, %+v, %+v", r.HourlyDays, r.ClickDays, r.Daily[1].Hours[20], r.TopHours)
	}
	if r, err = m.ConversionReport(ctx, merchant, ago(1), ago(0), "Tanpa kategori"); err != nil || r.Daily[1].Hours[20].Clicks != 80 || r.Current.Clicks != 80 {
		t.Errorf("category uses campaign hours: %+v, err %v", r.Daily[1].Hours[20], err)
	}
}

// TestConversionReportOnData reads HEATMAP_TEST_MERCHANT's data.
func TestConversionReportOnData(t *testing.T) {
	dsn, merchant := os.Getenv("SENTRIX_TEST_DATABASE_URL"), os.Getenv("HEATMAP_TEST_MERCHANT")
	if dsn == "" || merchant == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL or HEATMAP_TEST_MERCHANT not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m := New(pool)
	from, to := os.Getenv("HEATMAP_TEST_FROM"), os.Getenv("HEATMAP_TEST_TO")
	o, err := m.HeatmapOverview(ctx, merchant, from, to)
	if err != nil {
		t.Fatal(err)
	}
	r, err := m.ConversionReport(ctx, merchant, from, to, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Current != o.Current {
		t.Errorf("totals differ from the heatmap overview:\n%+v\n%+v", r.Current, o.Current)
	}
	var sum ConversionCount
	for _, d := range r.Daily {
		sum.add(d.ConversionCount)
	}
	if sum.Clicks != r.Current.Clicks || sum.AdOrders != r.Current.AdOrders || sum.Orders != r.Current.Orders {
		t.Errorf("days add up to %+v, totals are %d clicks, %d ad orders, %d orders", sum, r.Current.Clicks, r.Current.AdOrders, r.Current.Orders)
	}
	for _, c := range r.ByCategory {
		one, err := m.ConversionReport(ctx, merchant, from, to, c.Label)
		if err != nil || one.Current.Clicks != c.Clicks || one.Current.AdOrders != c.AdOrders {
			t.Errorf("category %s: filter gives %d clicks, row has %d, err %v", c.Label, one.Current.Clicks, c.Clicks, err)
		}
	}
	none, _ := WithStore(ctx, "7f3e2a10-0000-4000-8000-00000000ffff")
	for _, category := range []string{"", "Fashion Pria"} {
		if r, err = m.ConversionReport(none, merchant, from, to, category); err != nil || r.Current.Clicks != 0 || r.Current.Orders != 0 || len(r.ByProduct) != 0 || len(r.Categories) != 0 {
			t.Errorf("a store without data leaks %+v, err %v", r.Current, err)
		}
	}
}
