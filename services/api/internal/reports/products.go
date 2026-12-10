package reports

import (
	"fmt"
	"strings"
	"unicode"

	"sentrix/api/internal/insight"
)

// The Product Profitability section shows the page of the same name
// (insight/profitos/performance/page.tsx) for the products a report is limited
// to; groups, labels and limits are the same as there.

// productSection is offered only in reports limited to chosen products.
const productSection = "product_profit"

// maxCards keeps the e-mail below the size at which Gmail cuts it off.
const maxCards = 15

// Card is one product with its figures.
type Card struct {
	Image, Name, Sub string
	Value, ValueNote string
	Loss             bool
	Cells            [][]Metric // rows of three
	Detail           string
}

type productGroup struct {
	label, hint string
	match       func(insight.ProductProfit) bool
}

func adKind(p insight.ProductProfit) string {
	s := p.KinerjaIklan
	switch {
	case p.AdCost <= 0 || strings.Contains(s, "Organik"):
		return "Organik"
	case strings.Contains(s, "Sangat Efisien"):
		return "Sangat efisien"
	case strings.Contains(s, "Efisien"):
		return "Efisien"
	case strings.Contains(s, "Cukup"):
		return "Cukup"
	case strings.Contains(s, "Evaluasi"):
		return "Evaluasi"
	}
	return "Rugi iklan"
}

func isAdKind(kind string) func(insight.ProductProfit) bool {
	return func(p insight.ProductProfit) bool { return adKind(p) == kind }
}

func marginIn(above, below float64) func(insight.ProductProfit) bool {
	return func(p insight.ProductProfit) bool { return p.MarginPct >= above && p.MarginPct < below }
}

var (
	adGroups = []productGroup{
		{"Sangat efisien", "ROAS ≥ 4× titik impas", isAdKind("Sangat efisien")},
		{"Efisien", "ROAS 3–4× titik impas", isAdKind("Efisien")},
		{"Cukup", "ROAS 2–3× titik impas", isAdKind("Cukup")},
		{"Evaluasi", "ROAS 1–2× titik impas", isAdKind("Evaluasi")},
		{"Rugi iklan", "ROAS di bawah titik impas", isAdKind("Rugi iklan")},
		{"Organik", "Tanpa biaya iklan", isAdKind("Organik")},
	}
	marginGroups = []productGroup{
		{"Margin ≥ 20%", "", marginIn(20, 1e18)},
		{"Margin 10–20%", "", marginIn(10, 20)},
		{"Margin 0–10%", "", func(p insight.ProductProfit) bool { return p.MarginPct > 0 && p.MarginPct < 10 }},
		{"Rugi", "", func(p insight.ProductProfit) bool { return p.MarginPct <= 0 }},
	}
)

const noProductSales = "Produk yang dipilih tidak terjual pada periode ini."

type productTotals struct {
	revenue, profit, loss, ads float64
	losing, estimated          int
}

func (d *data) productTotals() (t productTotals) {
	for _, p := range d.products {
		t.revenue += p.Revenue
		t.profit += p.Profit
		t.ads += p.AdCost
		if p.Profit < 0 {
			t.loss -= p.Profit
			t.losing++
		}
		if p.CogsEstimated {
			t.estimated++
		}
	}
	return t
}

var productItems = []item{
	{"product_profit.sold", "Produk Terjual", srcProducts, func(d *data) Metric {
		m := Metric{Label: "Produk Terjual", Value: number(float64(len(d.products))), Note: "pendapatan " + rupiah(d.productTotals().revenue)}
		if d.unsold > 0 {
			m.Note += fmt.Sprintf("; %s produk lain tidak terjual", number(float64(d.unsold)))
		}
		return m
	}, nil},
	{"product_profit.profit", "Laba Produk", srcProducts, func(d *data) Metric {
		t := d.productTotals()
		return Metric{Label: "Laba Produk", Value: rupiah(t.profit), Note: "margin " + percent(share(t.profit, t.revenue)) + ", sebelum iklan non-produk dan operasional"}
	}, nil},
	{"product_profit.losing", "Produk Rugi", srcProducts, func(d *data) Metric {
		t := d.productTotals()
		return Metric{Label: "Produk Rugi", Value: number(float64(t.losing)), Note: "total rugi " + rupiah(t.loss)}
	}, nil},
	{"product_profit.ads", "Iklan Produk", srcProducts, func(d *data) Metric {
		t := d.productTotals()
		m := Metric{Label: "Iklan Produk", Value: rupiah(t.ads), Note: "HPP semua produk lengkap"}
		if t.estimated > 0 {
			m.Note = fmt.Sprintf("%s produk memakai HPP perkiraan", number(float64(t.estimated)))
		}
		return m
	}, nil},
	{"product_profit.table", "Laba per Produk", srcProducts, nil, func(d *data) List {
		l := List{Title: "Laba per Produk", Empty: noProductSales}
		for _, p := range d.products[:min(len(d.products), maxCards)] {
			l.Cards = append(l.Cards, productCard(p))
		}
		if rest := d.products[len(l.Cards):]; len(rest) > 0 {
			var profit float64
			for _, p := range rest {
				profit += p.Profit
			}
			l.Note = fmt.Sprintf("Menampilkan %d produk dengan laba tertinggi. %s produk lainnya: laba %s.", maxCards, number(float64(len(rest))), rupiah(profit))
		}
		return l
	}},
	{"product_profit.costs", "Rincian Biaya per Produk", srcProducts, nil, func(d *data) List {
		l := List{Title: "Rincian Biaya per Produk", Empty: noProductSales}
		for _, p := range d.products[:min(len(d.products), maxCards)] {
			parts := []string{"HPP " + rupiah(p.CogsCost), "Iklan " + rupiah(p.AdCost)}
			for _, c := range []struct {
				label string
				v     float64
			}{{"Admin Shopee", p.AdminFeeNominal}, {"Layanan & transaksi", p.PromoNominal}, {"Gratis ongkir", p.ShippingNominal}, {"Proses pesanan", p.ProcessingNominal}} {
				if c.v > 0 {
					parts = append(parts, c.label+" "+rupiah(c.v))
				}
			}
			l.Rows = append(l.Rows, ListRow{Text: p.ProductName, Detail: strings.Join(parts, " · "), Value: rupiah(p.TotalCost), Share: percent(share(p.TotalCost, p.Revenue))})
		}
		if rest := len(d.products) - len(l.Rows); rest > 0 {
			l.Note = fmt.Sprintf("%s produk lainnya tidak ditampilkan.", number(float64(rest)))
		}
		return l
	}},
	{"product_profit.ad_groups", "Efisiensi Iklan per Produk", srcProducts, nil, func(d *data) List {
		return groupList(d, "Efisiensi Iklan per Produk", adGroups, func(p insight.ProductProfit) float64 { return p.Profit }, "laba ")
	}},
	{"product_profit.margins", "Sebaran Margin Bersih", srcProducts, nil, func(d *data) List {
		return groupList(d, "Sebaran Margin Bersih", marginGroups, func(p insight.ProductProfit) float64 { return p.Revenue }, "pendapatan ")
	}},
}

func groupList(d *data, title string, groups []productGroup, amount func(insight.ProductProfit) float64, label string) List {
	l := List{Title: title, Empty: noProductSales}
	if len(d.products) == 0 {
		return l
	}
	for _, g := range groups {
		n, sum := 0, 0.0
		for _, p := range d.products {
			if g.match(p) {
				n++
				sum += amount(p)
			}
		}
		r := ListRow{Text: g.label, Detail: g.hint, Value: number(float64(n)) + " produk"}
		if n > 0 {
			r.Share = label + rupiah(sum)
		}
		l.Rows = append(l.Rows, r)
	}
	return l
}

func productCard(p insight.ProductProfit) Card {
	sub := p.SKU
	if status := plainLabel(p.KinerjaProduk); status != "" {
		sub = strings.TrimPrefix(sub+" · "+status, " · ")
	}
	c := Card{Name: p.ProductName, Sub: sub, Value: rupiah(p.Profit), ValueNote: "margin " + percent(p.MarginPct), Loss: p.Profit < 0}
	if strings.HasPrefix(p.ImageURL, "https://") { // mail clients load nothing else
		c.Image = p.ImageURL
	}
	if p.SharedName {
		c.Detail = "Termasuk penjualan produk lain dengan nama yang sama."
	}
	cogs := Metric{Label: "HPP", Value: rupiah(p.CogsCost)}
	if p.CogsEstimated {
		cogs.Note = "perkiraan 45%"
	}
	ads, roas := Metric{Label: "Iklan", Value: "—", Note: adKind(p)}, Metric{Label: "ROAS", Value: "—"}
	if p.AdCost > 0 {
		ads.Value, roas.Value = rupiah(p.AdCost), decimal(p.ROASReal, 2)
		if p.ROASImpas > 0 {
			roas.Note = "impas " + decimal(p.ROASImpas, 2)
		}
	}
	c.Cells = [][]Metric{
		{{Label: "Terjual", Value: number(p.TotalQty)}, {Label: "Pendapatan", Value: rupiah(p.Revenue)}, cogs},
		{ads, roas, {Label: "Skor", Value: decimal(p.PerformaScore, 1), Note: "dari 100"}},
	}
	return c
}

// plainLabel drops the leading emoji of a ProfitOS label.
func plainLabel(s string) string {
	return strings.TrimSpace(strings.TrimLeftFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
}
