package insight

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/insight/repository"
)

// Conversion Rate Heat Map. Shopee does not share shop visitors, so conversion
// is orders from ads ÷ ad clicks, both from Shopee Ads. Clicks per hour exist
// for the days SyncShopeeAdsHourly has pulled; store orders per hour always
// exist and are returned next to them.

const (
	conversionMaxDays     = 92
	conversionMaxProducts = 20
	conversionMinCategory = 0.05 // share of the clicks for a category to be named in an insight
)

// ConversionCount are the parts of a conversion rate.
type ConversionCount struct {
	Clicks   int64 `json:"clicks"`
	AdOrders int64 `json:"ad_orders"`
	Orders   int64 `json:"orders"` // store orders, every source
}

func (c ConversionCount) rate() float64 {
	if c.Clicks == 0 {
		return 0
	}
	return float64(c.AdOrders) / float64(c.Clicks) * 100
}

func (c *ConversionCount) add(o ConversionCount) {
	c.Clicks += o.Clicks
	c.AdOrders += o.AdOrders
	c.Orders += o.Orders
}

// ConversionDay is one day of the period; Hours has 24 entries.
type ConversionDay struct {
	Date string `json:"date"`
	ConversionCount
	HasHours bool              `json:"has_hours"` // its ad clicks are known per hour
	Hours    []ConversionCount `json:"hours"`
}

// ConversionRow is a category or a product with its days (no store orders).
type ConversionRow struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Sub      string `json:"sub"`
	ImageURL string `json:"image_url"`
	ConversionCount
	Days []ConversionCount `json:"days"` // one per ConversionReport.Daily
}

// ConversionTop is a ranked hour or day.
type ConversionTop struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

// ConversionReport is the Conversion Rate Heat Map of a period.
type ConversionReport struct {
	HeatmapPeriods
	Note       string          `json:"note"`
	Category   string          `json:"category"`
	Categories []string        `json:"categories"`
	Daily      []ConversionDay `json:"daily"`
	// HourlyDays of the ClickDays days with clicks have them per hour. With
	// none, TopHours ranks store orders instead of conversion.
	HourlyDays int              `json:"hourly_days"`
	ClickDays  int              `json:"click_days"`
	ByCategory []ConversionRow  `json:"by_category"`
	ByProduct  []ConversionRow  `json:"by_product"`
	Products   int              `json:"products"` // before the limit of ByProduct
	TopHours   []ConversionTop  `json:"top_hours"`
	TopDays    []ConversionTop  `json:"top_days"`
	Insights   []HeatmapInsight `json:"insights"`
}

// ConversionReport builds the report between from and to (WIB dates,
// inclusive), optionally of one product category.
func (m *Module) ConversionReport(ctx context.Context, merchantID, fromS, toS, category string) (ConversionReport, error) {
	out := ConversionReport{Category: category, Categories: []string{}, ByCategory: []ConversionRow{}, ByProduct: []ConversionRow{}}
	from, to, err := heatmapPeriod(fromS, toS)
	if err != nil {
		return out, err
	}
	if first := to.AddDate(0, 0, 1-conversionMaxDays); from.Before(first) {
		from = first
		out.Note = fmt.Sprintf("Memuat %d hari terakhir dari periode yang dipilih.", conversionMaxDays)
	}
	if out.HeatmapPeriods, err = m.heatmapPeriods(ctx, merchantID, from, to, category); err != nil {
		return out, err
	}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		out.Daily = append(out.Daily, ConversionDay{Date: d.Format("2006-01-02"), Hours: make([]ConversionCount, 24)})
	}
	at := func(d time.Time) int { return int(d.Sub(from).Hours() / 24) }
	filterStores, stores := heatmapStores(ctx)
	// Parameters shared by every query below.
	args := []any{merchantID, from, to.AddDate(0, 0, 1), filterStores, stores, category}
	orders, ads := heatmapSources["orders"], heatmapSources["ads"]
	adsWhere := ` AND ($6 = '' OR ` + heatmapAdsCategory + ` = $6)`
	// Without a category the shop totals count, which include shop ads.
	shopWhere := ` a WHERE a.merchant_id = $1 AND a.date >= $2::date AND a.date < $3::date AND $6 = ''
		AND (NOT $4::bool OR cardinality($5::uuid[]) > 0)` + repository.StoreAccountsFilter(ctx, "a.channel_account_id")
	dailyFrom, hourlyFrom := `insight.shopee_ads_daily`+shopWhere, `insight.shopee_ads_hourly`+shopWhere
	if category != "" {
		dailyFrom = ads.from + adsWhere
		hourlyFrom = strings.Replace(ads.from, "insight.shopee_ads_campaign_daily a", "insight.shopee_ads_campaign_hourly a", 1) + adsWhere
	}

	var (
		day    time.Time
		hour   int
		clicks int64
		n      int64
	)
	each := func(name, sql string, scan []any, fn func()) error {
		rows, err := m.pool.Query(ctx, sql, args...)
		if err == nil {
			_, err = pgx.ForEachRow(rows, scan, func() error { fn(); return nil })
		}
		if err != nil {
			return fmt.Errorf("conversion %s: %w", name, err)
		}
		return nil
	}
	if err := each("days", `SELECT a.date::timestamp, SUM(a.clicks)::bigint, SUM(a.broad_orders)::bigint FROM `+dailyFrom+` GROUP BY 1`,
		[]any{&day, &clicks, &n}, func() {
			d := &out.Daily[at(day)]
			d.Clicks, d.AdOrders = clicks, n
		}); err != nil {
		return out, err
	}
	if err := each("hours", `SELECT a.date::timestamp, a.hour::int, SUM(a.clicks)::bigint, SUM(a.broad_orders)::bigint FROM `+hourlyFrom+` GROUP BY 1, 2`,
		[]any{&day, &hour, &clicks, &n}, func() {
			d := &out.Daily[at(day)]
			d.HasHours = d.HasHours || clicks > 0
			d.Hours[hour].Clicks, d.Hours[hour].AdOrders = clicks, n
		}); err != nil {
		return out, err
	}
	// An order has one creation time, so its hours add up to the day.
	if err := each("orders", `
		SELECT date_trunc('day', f.created_at_wib), EXTRACT(HOUR FROM f.created_at_wib)::int, COUNT(DISTINCT f.order_id)
		FROM `+orders.from+` AND `+heatmapActive+` AND ($6 = '' OR `+orders.dims["category"].key+` = $6) GROUP BY 1, 2`,
		[]any{&day, &hour, &n}, func() {
			d := &out.Daily[at(day)]
			d.Hours[hour].Orders = n
			d.Orders += n
		}); err != nil {
		return out, err
	}
	for _, d := range out.Daily {
		if d.Clicks > 0 {
			out.ClickDays++
		}
		if d.HasHours {
			out.HourlyDays++
		}
	}

	rowsOf := func(name string) ([]ConversionRow, error) {
		dim := ads.dims[name]
		index := map[string]int{}
		list := []ConversionRow{}
		var key, label, sub string
		err := each(name, `SELECT `+dim.key+`, MAX(`+dim.label+`), MAX(`+dim.sub+`), a.date::timestamp, SUM(a.clicks)::bigint, SUM(a.broad_orders)::bigint
			FROM `+ads.from+adsWhere+` GROUP BY 1, 4 HAVING SUM(a.clicks) > 0 OR SUM(a.broad_orders) > 0`,
			[]any{&key, &label, &sub, &day, &clicks, &n}, func() {
				i, ok := index[key]
				if !ok {
					i = len(list)
					index[key] = i
					list = append(list, ConversionRow{Key: key, Label: label, Sub: sub, Days: make([]ConversionCount, len(out.Daily))})
				}
				c := ConversionCount{Clicks: clicks, AdOrders: n}
				list[i].Days[at(day)] = c
				list[i].add(c)
			})
		sort.Slice(list, func(i, j int) bool {
			if list[i].Clicks != list[j].Clicks {
				return list[i].Clicks > list[j].Clicks
			}
			return list[i].Key < list[j].Key
		})
		return list, err
	}
	if out.ByCategory, err = rowsOf("category"); err != nil {
		return out, err
	}
	if out.ByProduct, err = rowsOf("product"); err != nil {
		return out, err
	}
	if out.Products = len(out.ByProduct); out.Products > conversionMaxProducts {
		out.ByProduct = out.ByProduct[:conversionMaxProducts]
	}
	images := make([]HeatmapRow, len(out.ByProduct))
	for i, r := range out.ByProduct {
		images[i].Key = r.Key
	}
	if err := m.heatmapImages(ctx, merchantID, images); err != nil {
		return out, err
	}
	for i := range images {
		out.ByProduct[i].ImageURL = images[i].ImageURL
	}

	rows, err := m.pool.Query(ctx, `SELECT DISTINCT COALESCE(NULLIF(f.category, ''), 'Tanpa kategori') FROM insight.fact_order_lines f
		WHERE f.merchant_id = $1 AND (NOT $2::bool OR f.seller_store_id = ANY($3::uuid[])) ORDER BY 1`, merchantID, filterStores, stores)
	if err == nil {
		out.Categories, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if err != nil {
		return out, fmt.Errorf("conversion categories: %w", err)
	}
	out.Categories = nonNil(out.Categories)
	out.summarize()
	return out, nil
}

// summarize fills the rankings and insights from the counts.
func (r *ConversionReport) summarize() {
	r.TopHours, r.TopDays, r.Insights = []ConversionTop{}, []ConversionTop{}, []HeatmapInsight{}
	add := func(tone, format string, args ...any) {
		r.Insights = append(r.Insights, HeatmapInsight{tone, fmt.Sprintf(format, args...)})
	}
	pct := func(v float64) string { return strings.Replace(fmt.Sprintf("%.2f%%", v), ".", ",", 1) }
	top := func(list []ConversionTop) []ConversionTop {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Value > list[j].Value })
		return list[:min(3, len(list))]
	}
	// With the weekday: "Jumat, 27 Nov 2026".
	dayLabel := func(date string) string {
		d, _ := time.Parse("2006-01-02", date)
		return heatmapDaysLong[(int(d.Weekday())+6)%7] + ", " + heatmapDate(d)
	}

	// An hour is only ranked with a fair share of the clicks (half the average):
	// at night three orders from thirty clicks would win every time.
	var hourlyClicks int64
	for _, d := range r.Daily {
		for _, c := range d.Hours {
			hourlyClicks += c.Clicks
		}
	}
	minCell := max(heatmapMinPeakClicks, hourlyClicks/int64(max(1, r.HourlyDays)*24)/2)
	minHour := max(heatmapMinPeakClicks, hourlyClicks/24/2)

	byHour := make([]ConversionCount, 24)
	var days, hours []ConversionTop
	var best ConversionCount
	bestAt := ""
	for _, d := range r.Daily {
		if d.Clicks >= heatmapMinPeakClicks {
			days = append(days, ConversionTop{dayLabel(d.Date), d.rate()})
		}
		for h, c := range d.Hours {
			byHour[h].add(c)
			if c.Clicks >= minCell && c.rate() > best.rate() {
				best, bestAt = c, fmt.Sprintf("%s pukul %02d:00", dayLabel(d.Date), h)
			}
		}
	}
	for h, c := range byHour {
		switch {
		case r.HourlyDays > 0 && c.Clicks >= minHour:
			hours = append(hours, ConversionTop{heatmapHours(h, 1), c.rate()})
		case r.HourlyDays == 0 && c.Orders > 0:
			hours = append(hours, ConversionTop{heatmapHours(h, 1), float64(c.Orders)})
		}
	}
	r.TopDays, r.TopHours = append(r.TopDays, top(days)...), append(r.TopHours, top(hours)...)

	if bestAt != "" {
		add("positive", "Conversion rate tertinggi terjadi pada %s (%s).", bestAt, pct(best.rate()))
	} else if len(r.TopDays) > 0 {
		add("positive", "Conversion rate tertinggi terjadi pada %s (%s).", r.TopDays[0].Label, pct(r.TopDays[0].Value))
	}
	overall := ConversionCount{Clicks: r.Current.Clicks, AdOrders: r.Current.AdOrders}
	if r.HourlyDays > 0 {
		start, window := 0, ConversionCount{}
		for h := 0; h+3 <= 24; h++ {
			var w ConversionCount
			enough := true // every hour must carry its part, or a quiet one hides in the window
			for _, c := range byHour[h : h+3] {
				w.add(c)
				enough = enough && c.Clicks >= minHour
			}
			if enough && w.rate() > window.rate() {
				start, window = h, w
			}
		}
		if window.rate() > 0 {
			add("info", "Jam konversi terbaik: %02d:00–%02d:00 (rata-rata %s).", start, start+3, pct(window.rate()))
		}
	} else {
		var perHour [24]int64
		for h, c := range byHour {
			perHour[h] = c.Orders
		}
		if start, share := heatmapBestWindow(perHour); share > 0 {
			add("info", "Pesanan toko paling ramai pada jam %02d:00–%02d:00 (%s%% dari pesanan).", start, start+3, heatmapDecimal(share))
		}
	}
	if r.Category == "" {
		var c *ConversionRow
		for i := range r.ByCategory {
			if float64(r.ByCategory[i].Clicks) >= conversionMinCategory*float64(r.Current.Clicks) && (c == nil || r.ByCategory[i].rate() > c.rate()) {
				c = &r.ByCategory[i]
			}
		}
		if c != nil && c.AdOrders > 0 {
			add("info", "Kategori dengan konversi tertinggi: %s (%s dari %s klik).", c.Label, pct(c.rate()), strings.TrimPrefix(rupiah(float64(c.Clicks)), "Rp"))
		}
	}
	if overall.Clicks > 0 {
		text := fmt.Sprintf("Rata-rata conversion rate periode ini: %s", pct(overall.rate()))
		tone := "info"
		if p := r.PreviousAds; p != nil && p.Clicks > 0 {
			diff := overall.rate() - ConversionCount{Clicks: p.Clicks, AdOrders: p.AdOrders}.rate()
			size := strings.Replace(fmt.Sprintf("%.2f pp", math.Abs(diff)), ".", ",", 1)
			switch {
			case math.Abs(diff) < 0.005:
				text += ", sama dengan periode sebelumnya"
			case diff > 0:
				tone, text = "positive", text+" (naik "+size+" dibanding periode sebelumnya)"
			default:
				tone, text = "warning", text+" (turun "+size+" dibanding periode sebelumnya)"
			}
		}
		add(tone, "%s.", text)
	}
}
