package reports

import (
	"errors"
	"strings"
	"testing"
	"time"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/finance"
	"sentrix/api/internal/insight"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, wib)
	if err != nil {
		panic(err)
	}
	return t
}

func TestPeriods(t *testing.T) {
	for _, tc := range []struct {
		f                          Frequency
		at                         string
		from, to, cFrom, cTo, name string
	}{
		{Daily, "2026-12-10 07:00", "2026-12-09", "2026-12-09", "2026-12-08", "2026-12-08", "Rabu, 9 Des 2026"},
		{Weekly, "2026-12-10 07:00", "2026-12-03", "2026-12-09", "2026-11-26", "2026-12-02", "3 Des 2026 – 9 Des 2026"},
		{Weekly, "2027-01-03 07:00", "2026-12-27", "2027-01-02", "2026-12-20", "2026-12-26", "27 Des 2026 – 2 Jan 2027"},
		{Monthly, "2027-01-01 07:00", "2026-12-01", "2026-12-31", "2026-11-01", "2026-11-30", "Desember 2026"},
		{Monthly, "2027-03-01 00:00", "2027-02-01", "2027-02-28", "2027-01-01", "2027-01-31", "Februari 2027"},
		{Monthly, "2026-12-10 08:34", "2026-11-01", "2026-11-30", "2026-10-01", "2026-10-31", "November 2026"}, // a preview mid-month
	} {
		p := periodAt(tc.f, at(tc.at))
		got := []string{p.From.Format(dateISO), p.To.Format(dateISO), p.CompFrom.Format(dateISO), p.CompTo.Format(dateISO), rangeLabel(p.From, p.To)}
		if want := []string{tc.from, tc.to, tc.cFrom, tc.cTo, tc.name}; strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s at %s:\n got %v\nwant %v", tc.f, tc.at, got, want)
		}
	}
	// 00:30 WIB is still the previous day in UTC.
	if p := periodAt(Daily, time.Date(2026, 12, 9, 17, 30, 0, 0, time.UTC)); p.To.Format(dateISO) != "2026-12-09" {
		t.Errorf("period uses UTC days: %s", p.To)
	}
}

func TestSlots(t *testing.T) {
	daily := Config{Frequency: Daily, SendHour: 7}
	weekly := Config{Frequency: Weekly, SendHour: 7, Weekday: 1}
	monthly := Config{Frequency: Monthly, SendHour: 7}
	for _, tc := range []struct {
		c               Config
		now, last, next string
	}{
		{daily, "2026-12-10 06:59", "2026-12-09 07:00", "2026-12-10 07:00"},
		{daily, "2026-12-10 07:00", "2026-12-10 07:00", "2026-12-11 07:00"},
		{weekly, "2026-12-10 09:00", "2026-12-07 07:00", "2026-12-14 07:00"},
		{monthly, "2026-12-10 06:00", "2026-12-01 07:00", "2027-01-01 07:00"},
		{monthly, "2027-01-01 07:00", "2027-01-01 07:00", "2027-02-01 07:00"},
	} {
		if got := tc.c.lastSlot(at(tc.now)); !got.Equal(at(tc.last)) {
			t.Errorf("%s last slot at %s = %s, want %s", tc.c.Frequency, tc.now, got, tc.last)
		}
		if got := tc.c.nextSlot(at(tc.now)); !got.Equal(at(tc.next)) {
			t.Errorf("%s next slot at %s = %s, want %s", tc.c.Frequency, tc.now, got, tc.next)
		}
	}
	saved := SavedConfig{Config: daily, activeSince: at("2026-12-10 08:00")}
	saved.Enabled = true
	for now, want := range map[string]bool{
		"2026-12-10 09:00": false, // switched on after today's slot
		"2026-12-11 06:59": false,
		"2026-12-11 07:00": true,
		"2026-12-12 02:00": true,  // the server was down for a while
		"2026-12-12 03:30": false, // too late, the next one is near
	} {
		if _, ok := saved.due(at(now)); ok != want {
			t.Errorf("due at %s = %v", now, ok)
		}
	}
	saved.Enabled = false
	if _, ok := saved.due(at("2026-12-11 07:00")); ok {
		t.Error("a switched-off report is due")
	}
}

func validConfig() Config {
	return Config{Name: "Harian", Frequency: Daily, SendHour: 7, Items: []string{"summary.orders"}, Recipients: []string{"a@example.com"}}
}

func TestConfigValidation(t *testing.T) {
	c := validConfig()
	c.Name = "  Laporan \n Harian "
	c.Items = []string{"finance.pnl", "summary.orders", "finance.pnl"}
	c.Recipients = []string{" Boss@Example.com ", "boss@example.com", ""}
	got, err := c.normalized()
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Laporan Harian" || strings.Join(got.Items, ",") != "summary.orders,finance.pnl" || strings.Join(got.Recipients, ",") != "boss@example.com" || got.Weekday != 1 {
		t.Errorf("normalized = %+v", got)
	}
	// Product Profitability needs chosen products.
	c = validConfig()
	c.Items = []string{"summary.orders", "product_profit.table"}
	if got, err := c.normalized(); err != nil || strings.Join(got.Items, ",") != "summary.orders" {
		t.Errorf("without products = %v, %v", got.Items, err)
	}
	c.ProductIDs = []string{"p1"}
	if got, err := c.normalized(); err != nil || len(got.Items) != 2 {
		t.Errorf("with products = %v, %v", got.Items, err)
	}
	for name, change := range map[string]func(*Config){
		"only products":   func(c *Config) { c.Items = []string{"product_profit.table"} },
		"no name":         func(c *Config) { c.Name = " " },
		"frequency":       func(c *Config) { c.Frequency = "HOURLY" },
		"hour":            func(c *Config) { c.SendHour = 24 },
		"weekday":         func(c *Config) { c.Frequency = Weekly },
		"no items":        func(c *Config) { c.Items = nil },
		"unknown item":    func(c *Config) { c.Items = []string{"x"} },
		"no recipient":    func(c *Config) { c.Recipients = nil },
		"bad recipient":   func(c *Config) { c.Recipients = []string{"boss"} },
		"named recipient": func(c *Config) { c.Recipients = []string{"Boss <b@example.com>"} },
		"header in mail":  func(c *Config) { c.Recipients = []string{"b@example.com\r\nBcc: x@example.com"} },
		"too many":        func(c *Config) { c.Recipients = strings.Split(strings.Repeat("a", 0)+manyMails(21), ",") },
	} {
		c := validConfig()
		change(&c)
		if _, err := c.normalized(); !errors.Is(err, apperr.ErrInvalidInput) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func manyMails(n int) string {
	var out []string
	for i := range n {
		out = append(out, strings.Repeat("x", i+1)+"@example.com")
	}
	return strings.Join(out, ",")
}

func TestRender(t *testing.T) {
	d := &data{hasPrev: true, period: periodAt(Daily, at("2026-12-10 07:00"))}
	d.cur = insight.PeriodFinancials{GrossRevenue: 1_250_000, NetRevenue: 1_000_000, TotalCost: 1_200_000, OrdersCount: 12}
	d.cur.COGS.Total = 600_000
	d.prev = insight.PeriodFinancials{NetRevenue: 800_000, TotalCost: 600_000, OrdersCount: 10}
	d.prev.COGS.Total = 500_000
	d.fin = finance.FinanceOverview{GrossSales: 1_250_000, SellerDiscounts: 250_000, NetSales: 1_000_000, COGS: 600_000, TotalMarketplaceFees: 200_000,
		CommissionFees: 150_000, ReturnShippingCost: 50_000, GrossProfit: 200_000, AdSpend: 400_000, NetOperatingProfit: -200_000, MissingHPPSKUsCount: 3,
		CategoryBreakdown: []finance.CategorySpend{{CategoryID: 1, CategoryName: "Sewa", TotalAmount: 1}, {CategoryID: 2, CategoryName: "Gaji", TotalAmount: 2}}}
	c := validConfig()
	c.Items = []string{"finance.cost_categories", "summary.net_revenue", "summary.hpp", "summary.profit", "finance.pnl", "commerce.channels"}
	msg, err := render(buildView(c, d, `Toko <script>alert(1)</script>`, "Semua toko", "https://example.com", true))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(msg.HTML, "<script>") {
		t.Error("merchant name is not escaped")
	}
	for _, want := range []string{"Rp1.000.000", "&#43;25,0%", "−Rp200.000", "Ringkasan Bisnis", "Finance Summary", "Laba Bersih Operasional", "3 SKU terjual belum punya HPP", "Tidak ada penjualan pada periode ini."} {
		if !strings.Contains(msg.HTML, want) {
			t.Errorf("html misses %q", want)
		}
	}
	if strings.Contains(msg.HTML, "Inventory Performance") {
		t.Error("a section without chosen items is shown")
	}
	if !strings.HasPrefix(msg.Subject, "[TES] Harian") || !strings.Contains(msg.Text, "Revenue Bersih: Rp1.000.000 (+25,0%) - setelah diskon") {
		t.Errorf("subject %q, text:\n%s", msg.Subject, msg.Text)
	}
	for _, want := range []string{"- Potongan Biaya Marketplace −Rp200.000 [20,0%]\n   - Biaya Administrasi −Rp150.000 [15,0%]\n", "- Refund Rp0 [0,0%]\n", "- Laba Bersih Operasional −Rp200.000 [−20,0%]\n", "- Gaji Rp2\n- Sewa Rp1\n"} {
		if !strings.Contains(msg.Text, want) {
			t.Errorf("text misses %q:\n%s", want, msg.Text)
		}
	}
	// A higher cost is bad news, whatever the sign.
	if m := itemByKey["summary.hpp"].metric(d); m.Change != "+20,0%" || m.Good {
		t.Errorf("hpp = %+v", m)
	}
	// Without a complete comparison period no change may be claimed.
	d.hasPrev = false
	if m := itemByKey["summary.net_revenue"].metric(d); m.Change != "" {
		t.Errorf("change without comparison: %+v", m)
	}
}

func TestProductProfitability(t *testing.T) {
	d := &data{period: periodAt(Daily, at("2026-12-10 07:00")), unsold: 2}
	for i := range maxCards + 3 {
		p := insight.ProductProfit{}
		p.ProductName, p.KinerjaProduk, p.KinerjaIklan = "Produk <b>", "🚀 Produk Unggulan", "🟢 Efisien"
		p.Revenue, p.Profit, p.MarginPct, p.CogsCost, p.CogsEstimated = 100_000, 30_000, 30, 45_000, true
		if i == 0 {
			p.AdCost, p.ROASReal, p.ROASImpas, p.ImageURL, p.SharedName = 10_000, 10, 2.5, "https://img.example/x.jpg", true
		}
		if i > maxCards {
			p.Profit, p.MarginPct = -5_000, -5
		}
		d.products = append(d.products, p)
	}
	c := validConfig()
	c.Items = nil
	for _, it := range productItems {
		c.Items = append(c.Items, it.key)
	}
	msg, err := render(buildView(c, d, "Toko", "Semua toko", "https://example.com", false))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Produk &lt;b&gt;", "Produk Unggulan", "https://img.example/x.jpg", "impas 2,50", "perkiraan 45%", "Termasuk penjualan produk lain", "3 produk lainnya: laba Rp20.000."} {
		if !strings.Contains(msg.HTML, want) {
			t.Errorf("html misses %q", want)
		}
	}
	if strings.Contains(msg.HTML, "🚀") || strings.Count(msg.Text, "margin 30,0%") != maxCards {
		t.Errorf("cards:\n%s", msg.Text)
	}
	for _, want := range []string{"Produk Rugi: 2 - total rugi Rp10.000", "- Efisien (ROAS 3–4× titik impas) 1 produk [laba Rp30.000]", "- Organik (Tanpa biaya iklan) 17 produk", "- Rugi 2 produk", "2 produk lain tidak terjual"} {
		if !strings.Contains(msg.Text, want) {
			t.Errorf("text misses %q:\n%s", want, msg.Text)
		}
	}
	d.products = nil
	if msg, err = render(buildView(c, d, "Toko", "Semua toko", "https://example.com", false)); err != nil || !strings.Contains(msg.HTML, noProductSales) {
		t.Errorf("no sales: %v", err)
	}
}

func TestProductProfitLists(t *testing.T) {
	d := &data{period: Period{To: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)}, lossDays: 3,
		finProducts: []finance.ProductCost{
			{ProductName: "A", Profit: 500}, {ProductName: "B", Profit: -300}, {ProductName: "C", Profit: 900},
			{ProductName: "D", Profit: -50}, {ProductName: "E", Profit: 0},
		},
		lossStreaks: []lossStreak{{Name: "B", Loss: 700, Days: 3}},
	}
	top := itemByKey["growth.top_profit"].list(d)
	if len(top.Rows) != 2 || top.Rows[0].Text != "C" || top.Rows[0].Value != "Rp900" || top.Rows[0].Detail != "" {
		t.Errorf("top profit %+v", top.Rows)
	}
	loss := itemByKey["growth.loss_products"].list(d)
	if len(loss.Rows) != 2 || loss.Rows[0].Text != "B" || loss.Rows[0].Value != "−Rp300" || !strings.Contains(loss.Note, "2 produk rugi, total −Rp350") {
		t.Errorf("loss %+v %q", loss.Rows, loss.Note)
	}
	streak := itemByKey["growth.loss_streak"].list(d)
	if streak.Title != "Alert: Rugi 3 Hari Berturut-turut" || len(streak.Rows) != 1 || streak.Rows[0].Value != "−Rp700" {
		t.Errorf("streak %q %+v", streak.Title, streak.Rows)
	}
	d.lossStreaks = nil
	if e := itemByKey["growth.loss_streak"].list(d); len(e.Rows) != 0 || !strings.Contains(e.Empty, "3 hari berturut-turut") {
		t.Errorf("empty streak %+v", e)
	}
	c := validConfig()
	c.LossStreakDays = 1
	if _, err := c.normalized(); err == nil {
		t.Error("a 1-day streak is accepted")
	}
	c.LossStreakDays = 0
	if got, err := c.normalized(); err != nil || got.LossStreakDays != 3 {
		t.Errorf("default streak %d, %v", got.LossStreakDays, err)
	}
}
