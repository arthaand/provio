package reports

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"sentrix/api/internal/finance"
)

// source is a data set a report item reads; only the chosen ones are loaded.
type source uint

const (
	srcFinancials source = 1 << iota // Insight comparison: revenue, costs, profit
	srcInventory
	srcCommerce
	srcSettlement
	srcPurchase
	srcDemand
	srcAds
	srcTopRevenue
	srcProducts    // Product Profitability of the chosen products
	srcFinProducts // profit per product as PROViO Finance counts it
	srcLossStreak  // products losing money several days in a row (Finance)
)

// Metric is one figure of a report.
type Metric struct {
	Label string
	Value string
	// Change against the comparison period, "" when there is none. Good tells
	// whether the change is welcome (a higher cost is not).
	Change string
	Good   bool
	Note   string
}

// List is a small table or a list of findings under the figures of a section.
type List struct {
	Title string
	Rows  []ListRow
	Cards []Card // instead of Rows
	Empty string
	Note  string
}

// ListRow is a row: a text, a smaller detail under it and a value on the right.
type ListRow struct {
	Text, Detail, Value string
	Share               string // of the net sales, next to the value
	Strong              bool
	Sub                 bool // a part of the row above
}

type item struct {
	key, label string
	needs      source
	metric     func(*data) Metric
	list       func(*data) List
}

type section struct {
	key, label, module string
	items              []item
}

// CatalogSection describes a section for the settings page.
type CatalogSection struct {
	Key    string        `json:"key"`
	Label  string        `json:"label"`
	Module string        `json:"module"`
	Items  []CatalogItem `json:"items"`
	// ProductsOnly: only for reports limited to chosen products.
	ProductsOnly bool `json:"products_only"`
}

type CatalogItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// change compares with the previous value; better is +1 when more is welcome.
func (d *data) change(m Metric, cur, prev float64, better int, comparable bool) Metric {
	if !comparable || prev <= 0 {
		return m
	}
	pct := (cur - prev) / prev * 100
	if math.Abs(pct) < 0.05 {
		m.Change, m.Good = "0%", true
		return m
	}
	m.Change = signed(pct, "%")
	m.Good = (pct > 0) == (better > 0)
	return m
}

func (d *data) money(label string, cur, prev float64, better int) Metric {
	return d.change(Metric{Label: label, Value: rupiah(cur)}, cur, prev, better, d.hasPrev)
}

func (d *data) count(label string, cur, prev int, better int) Metric {
	return d.change(Metric{Label: label, Value: number(float64(cur))}, float64(cur), float64(prev), better, d.hasPrev)
}

func (d *data) points(label string, cur, prev float64, comparable bool) Metric {
	m := Metric{Label: label, Value: percent(cur)}
	if diff := cur - prev; comparable && math.Abs(diff) >= 0.05 {
		m.Change, m.Good = signed(diff, " pp"), diff > 0
	}
	return m
}

// share is a ratio in percent, 0 without a base.
func share(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b * 100
}

const nowNote = "posisi saat laporan dibuat"

// profitNote: how product profit is counted (finance/product_costs.go).
const profitNote = "Laba dihitung seperti PROViO Finance: penjualan bersih − HPP − potongan Shopee − iklan produk (termasuk PPN) − biaya operasional."

// maxLossRows keeps the loss lists short.
const maxLossRows = 10

// catalog is everything a report can contain, in the order it is shown.
var catalog = []section{
	{"summary", "Ringkasan Bisnis", "", []item{
		{"summary.gross_revenue", "Total Revenue", srcFinancials, func(d *data) Metric {
			m := d.money("Total Revenue", d.cur.GrossRevenue, d.prev.GrossRevenue, 1)
			m.Note = "sebelum diskon dan retur"
			return m
		}, nil},
		{"summary.net_revenue", "Revenue Bersih", srcFinancials, func(d *data) Metric {
			m := d.money("Revenue Bersih", d.cur.NetRevenue, d.prev.NetRevenue, 1)
			m.Note = "setelah diskon dan retur"
			return m
		}, nil},
		{"summary.orders", "Total Order", srcFinancials, func(d *data) Metric {
			return d.count("Total Order", d.cur.OrdersCount, d.prev.OrdersCount, 1)
		}, nil},
		{"summary.hpp", "HPP", srcFinancials, func(d *data) Metric {
			m := d.money("HPP", d.cur.COGS.Total, d.prev.COGS.Total, -1)
			if n := d.cur.MissingHPPSKUs; n > 0 {
				m.Note = fmt.Sprintf("%s SKU terjual belum punya HPP", number(float64(n)))
			}
			return m
		}, nil},
		{"summary.cost", "Total Cost", srcFinancials, func(d *data) Metric {
			m := d.money("Total Cost", d.cur.TotalCost, d.prev.TotalCost, -1)
			m.Note = "HPP, biaya marketplace, iklan, operasional"
			return m
		}, nil},
		{"summary.profit", "Profit", srcFinancials, func(d *data) Metric {
			m := d.money("Profit", d.profit(), d.prevProfit(), 1)
			m.Note = "revenue bersih − total cost, margin " + percent(share(d.profit(), d.cur.NetRevenue))
			return m
		}, nil},
		{"summary.inventory_value", "Inventory Asset Value", srcInventory, func(d *data) Metric {
			m := Metric{Label: "Inventory Asset Value", Value: rupiah(d.stockValue), Note: "stok × HPP, " + nowNote}
			if d.stockNoHPP > 0 {
				// Without this the value reads as complete while it is too low.
				m.Note += fmt.Sprintf("; %s SKU berstok belum punya HPP dan belum terhitung", number(float64(d.stockNoHPP)))
			}
			return m
		}, nil},
		{"summary.outstanding_po", "Outstanding PO", srcPurchase, func(d *data) Metric {
			return Metric{Label: "Outstanding PO", Value: rupiah(d.po.OutstandingValue),
				Note: fmt.Sprintf("%d PO belum diterima penuh, %s", d.po.Outstanding, nowNote)}
		}, nil},
	}},
	// Finance Summary: the statement of the Finance page (finance/page.tsx), row by
	// row, the cost categories, then the settlement figures.
	{"finance", "Finance Summary", "FINANCE", []item{
		{"finance.pnl", "Laba Rugi + Rincian Potongan Marketplace", srcSettlement, nil, profitAndLoss},
		{"finance.cost_categories", "Distribusi Biaya per Kategori", srcSettlement, nil, func(d *data) List {
			l := List{Title: "Distribusi Biaya per Kategori", Empty: "Tidak ada biaya operasional pada periode ini."}
			cats := slices.Clone(d.fin.CategoryBreakdown)
			slices.SortFunc(cats, func(a, b finance.CategorySpend) int {
				return cmp.Or(cmp.Compare(b.TotalAmount, a.TotalAmount), cmp.Compare(a.CategoryID, b.CategoryID))
			})
			for _, c := range cats {
				l.Rows = append(l.Rows, ListRow{Text: c.CategoryName, Value: rupiah(c.TotalAmount)})
			}
			return l
		}},
		{"finance.settled", "Dana Cair (Escrow)", srcSettlement, func(d *data) Metric {
			return Metric{Label: "Dana Cair (Escrow)", Value: rupiah(d.fin.ConfirmedEscrow), Note: fmt.Sprintf("%s order periode ini", number(float64(d.fin.ConfirmedOrdersCount)))}
		}, nil},
		{"finance.unsettled", "Estimasi Belum Cair", srcSettlement, func(d *data) Metric {
			return Metric{Label: "Estimasi Belum Cair", Value: rupiah(d.fin.EstimatedPendingEscrow), Note: fmt.Sprintf("%s order periode ini", number(float64(d.fin.PendingSettlementOrders)))}
		}, nil},
		{"finance.take_rate", "Potongan Platform", srcSettlement, func(d *data) Metric {
			return Metric{Label: "Potongan Platform", Value: percent(d.fin.PlatformTakeRatePct), Note: "biaya marketplace terhadap penjualan"}
		}, nil},
	}},
	{productSection, "Product Profitability", "INSIGHT", productItems},
	{"inventory", "Inventory Performance", "SENTRIX", []item{
		{"inventory.units", "Unit di Gudang", srcInventory, func(d *data) Metric {
			return Metric{Label: "Unit di Gudang", Value: number(float64(d.stock.Units)), Note: nowNote}
		}, nil},
		{"inventory.skus", "SKU Tersedia", srcInventory, func(d *data) Metric {
			return Metric{Label: "SKU Tersedia", Value: number(float64(d.stock.SKUsInStock)), Note: nowNote}
		}, nil},
		{"inventory.sold_out", "SKU Laku yang Habis", srcInventory, func(d *data) Metric {
			return Metric{Label: "SKU Laku yang Habis", Value: number(float64(d.stock.SoldOutSKUs)), Note: "terjual 30 hari terakhir, stok 0"}
		}, nil},
		{"inventory.at_risk", "SKU Hampir Habis", srcInventory, func(d *data) Metric {
			return Metric{Label: "SKU Hampir Habis", Value: number(float64(d.stock.AtRiskSKUs)), Note: "stok cukup ≤ 14 hari"}
		}, nil},
		{"inventory.missing_hpp", "SKU Berstok tanpa HPP", srcInventory, func(d *data) Metric {
			return Metric{Label: "SKU Berstok tanpa HPP", Value: number(float64(d.stockNoHPP)), Note: "belum masuk nilai aset"}
		}, nil},
	}},
	{"commerce", "Commerce Performance", "COMMERCE", []item{
		{"commerce.net_sales", "Penjualan Bersih", srcCommerce, func(d *data) Metric {
			return d.money("Penjualan Bersih", d.com.NetSales, d.comPrev.NetSales, 1)
		}, nil},
		{"commerce.units", "Unit Terjual", srcCommerce, func(d *data) Metric {
			return d.count("Unit Terjual", d.com.TotalUnits, d.comPrev.TotalUnits, 1)
		}, nil},
		{"commerce.aov", "Nilai Rata-rata per Order", srcCommerce, func(d *data) Metric {
			return d.money("Nilai Rata-rata per Order", d.com.AvgOrderValue, d.comPrev.AvgOrderValue, 1)
		}, nil},
		{"commerce.marketplace", "Penjualan Marketplace", srcCommerce, func(d *data) Metric {
			return d.money("Penjualan Marketplace", d.com.MarketplaceNetSales, d.comPrev.MarketplaceNetSales, 1)
		}, nil},
		{"commerce.offline", "Penjualan Offline / POS", srcCommerce, func(d *data) Metric {
			return d.money("Penjualan Offline / POS", d.com.OfflineNetSales, d.comPrev.OfflineNetSales, 1)
		}, nil},
		{"commerce.channels", "Penjualan per Channel", srcCommerce, nil, func(d *data) List {
			l := List{Title: "Penjualan per Channel", Empty: "Tidak ada penjualan pada periode ini."}
			for _, c := range d.com.ChannelBreakdown {
				if c.Orders > 0 {
					l.Rows = append(l.Rows, ListRow{Text: c.ChannelLabel, Detail: fmt.Sprintf("%s order, %s dari penjualan", number(float64(c.Orders)), percent(c.SharePct)), Value: rupiah(c.NetSales)})
				}
			}
			return l
		}},
		{"commerce.top_products", "5 Produk Terlaris", srcTopRevenue, nil, func(d *data) List {
			l := List{Title: "5 Produk Terlaris (Revenue)", Empty: "Tidak ada penjualan pada periode ini."}
			for _, p := range d.topRevenue {
				l.Rows = append(l.Rows, ListRow{Text: p.Label, Detail: fmt.Sprintf("%s · %s unit", p.Sub, number(float64(p.Total.Units))), Value: rupiah(p.Total.Revenue)})
			}
			return l
		}},
	}},
	{"procurement", "Procurement Performance", "PROCURE", []item{
		{"procurement.created", "PO Dibuat", srcPurchase, func(d *data) Metric {
			return Metric{Label: "PO Dibuat", Value: rupiah(d.po.CreatedValue), Note: fmt.Sprintf("%d PO pada periode ini", d.po.Created)}
		}, nil},
		{"procurement.received", "Barang Diterima", srcPurchase, func(d *data) Metric {
			return Metric{Label: "Barang Diterima", Value: rupiah(d.po.ReceivedValue), Note: fmt.Sprintf("%s unit dari %d penerimaan", number(float64(d.po.ReceivedUnits)), d.po.Receipts)}
		}, nil},
		{"procurement.pending", "PO Menunggu Approval", srcPurchase, func(d *data) Metric {
			return Metric{Label: "PO Menunggu Approval", Value: number(float64(d.po.Pending)), Note: "senilai " + rupiah(d.po.PendingValue)}
		}, nil},
		{"procurement.overdue", "PO Terlambat Datang", srcPurchase, func(d *data) Metric {
			return Metric{Label: "PO Terlambat Datang", Value: number(float64(d.po.Overdue)), Note: "melewati estimasi kedatangan"}
		}, nil},
		{"procurement.list", "Daftar Outstanding PO", srcPurchase, nil, func(d *data) List {
			l := List{Title: "Outstanding PO", Empty: "Tidak ada PO yang menunggu barang."}
			for _, p := range d.po.Open {
				detail := "estimasi tiba " + dateLabel(p.ETA)
				if p.Late {
					detail += " (terlambat)"
				}
				l.Rows = append(l.Rows, ListRow{Text: p.Number + " · " + p.Supplier, Detail: detail, Value: rupiah(p.Value)})
			}
			if more := d.po.Outstanding - len(d.po.Open); more > 0 {
				l.Rows = append(l.Rows, ListRow{Text: fmt.Sprintf("dan %d PO lainnya", more)})
			}
			return l
		}},
	}},
	{"demand", "Demand & Business Insights", "INSIGHT", []item{
		{"demand.critical", "Alert Kritis", srcDemand, func(d *data) Metric {
			return Metric{Label: "Alert Kritis", Value: number(float64(d.demand.Critical)), Note: "belum diselesaikan"}
		}, nil},
		{"demand.high", "Alert Prioritas Tinggi", srcDemand, func(d *data) Metric {
			return Metric{Label: "Alert Prioritas Tinggi", Value: number(float64(d.demand.High)), Note: "belum diselesaikan"}
		}, nil},
		{"demand.replenishment", "Rekomendasi Restock", srcDemand, func(d *data) Metric {
			return Metric{Label: "Rekomendasi Restock", Value: number(float64(d.demand.Replenishments)), Note: "menunggu ditinjau Procure"}
		}, nil},
		{"demand.alerts", "Alert Teratas", srcDemand, nil, func(d *data) List {
			l := List{Title: "Alert Demand Teratas", Empty: "Tidak ada alert kritis atau prioritas tinggi."}
			for _, a := range d.demand.Top {
				// The summary starts with the SKU and product, shown already.
				summary := strings.TrimPrefix(a.Summary, fmt.Sprintf("SKU %s (%s) ", a.SKU, a.Product))
				l.Rows = append(l.Rows, ListRow{Text: a.Product, Detail: a.SKU + " · " + summary})
			}
			return l
		}},
		{"demand.insights", "Insight Bisnis", srcFinancials, nil, func(d *data) List {
			l := List{Title: "Insight Bisnis", Empty: "Belum ada pola yang bisa disimpulkan dari periode ini."}
			if !d.hasPrev {
				l.Empty = "Insight membutuhkan periode pembanding yang lengkap."
				return l
			}
			for i, in := range d.insights {
				if i == 4 {
					break
				}
				l.Rows = append(l.Rows, ListRow{Text: in.Title, Detail: in.Description})
			}
			return l
		}},
	}},
	{"growth", "Growth & Profitability", "GROWTH", []item{
		{"growth.ad_spend", "Biaya Iklan", srcAds, func(d *data) Metric {
			return d.change(Metric{Label: "Biaya Iklan", Value: rupiah(d.ads.Spend), Note: "Iklan Shopee, belum termasuk PPN"}, d.ads.Spend, d.adsPrev.Spend, -1, d.hasPrevAds)
		}, nil},
		{"growth.ad_revenue", "Omzet dari Iklan", srcAds, func(d *data) Metric {
			return d.change(Metric{Label: "Omzet dari Iklan", Value: rupiah(d.ads.GMV)}, d.ads.GMV, d.adsPrev.GMV, 1, d.hasPrevAds)
		}, nil},
		{"growth.roas", "ROAS", srcAds, func(d *data) Metric {
			cur, prev := share(d.ads.GMV, d.ads.Spend)/100, share(d.adsPrev.GMV, d.adsPrev.Spend)/100
			return d.change(Metric{Label: "ROAS", Value: decimal(cur, 2) + "×"}, cur, prev, 1, d.hasPrevAds)
		}, nil},
		{"growth.conversion", "Konversi Iklan", srcAds, func(d *data) Metric {
			m := d.points("Konversi Iklan", share(d.ads.Orders, d.ads.Clicks), share(d.adsPrev.Orders, d.adsPrev.Clicks), d.hasPrevAds && d.adsPrev.Clicks > 0)
			m.Note = fmt.Sprintf("%s pesanan dari %s klik", number(d.ads.Orders), number(d.ads.Clicks))
			return m
		}, nil},
		{"growth.gross_margin", "Margin Kotor", srcFinancials, func(d *data) Metric {
			m := d.points("Margin Kotor", d.cur.GrossProfitMargin, d.prev.GrossProfitMargin, d.hasPrev && d.prev.NetRevenue > 0)
			m.Note = "setelah HPP"
			return m
		}, nil},
		{"growth.profit_margin", "Margin Profit", srcFinancials, func(d *data) Metric {
			m := d.points("Margin Profit", share(d.profit(), d.cur.NetRevenue), share(d.prevProfit(), d.prev.NetRevenue), d.hasPrev && d.prev.NetRevenue > 0)
			m.Note = "setelah semua biaya"
			return m
		}, nil},
		{"growth.top_profit", "5 Produk Paling Menguntungkan", srcFinProducts, nil, func(d *data) List {
			l := List{Title: "5 Produk Paling Menguntungkan", Empty: "Belum ada produk dengan profit pada periode ini."}
			items := slices.Clone(d.finProducts)
			slices.SortFunc(items, func(a, b finance.ProductCost) int {
				return cmp.Or(cmp.Compare(b.Profit, a.Profit), cmp.Compare(a.ProductName, b.ProductName))
			})
			for _, p := range items {
				if p.Profit <= 0 || len(l.Rows) == 5 {
					break
				}
				l.Rows = append(l.Rows, ListRow{Text: p.ProductName, Value: rupiah(p.Profit)})
			}
			if len(l.Rows) > 0 {
				l.Note = profitNote
			}
			return l
		}},
		{"growth.loss_products", "Produk Rugi", srcFinProducts, nil, func(d *data) List {
			l := List{Title: "Produk Rugi", Empty: "Tidak ada produk yang rugi pada periode ini."}
			var losing []finance.ProductCost
			for _, p := range d.finProducts {
				if p.Profit < 0 {
					losing = append(losing, p)
				}
			}
			slices.SortFunc(losing, func(a, b finance.ProductCost) int {
				return cmp.Or(cmp.Compare(a.Profit, b.Profit), cmp.Compare(a.ProductName, b.ProductName))
			})
			total := 0.0
			for i, p := range losing {
				total += p.Profit
				if i < maxLossRows {
					l.Rows = append(l.Rows, ListRow{Text: p.ProductName, Value: rupiah(p.Profit)})
				}
			}
			if len(losing) > 0 {
				l.Note = fmt.Sprintf("%s produk rugi, total %s. %s", number(float64(len(losing))), rupiah(total), profitNote)
				if rest := len(losing) - len(l.Rows); rest > 0 {
					l.Note = fmt.Sprintf("Menampilkan %d produk dengan rugi terbesar. ", maxLossRows) + l.Note
				}
			}
			return l
		}},
		{"growth.loss_streak", "Alert Produk Rugi Beruntun", srcLossStreak, nil, func(d *data) List {
			l := List{Title: fmt.Sprintf("Alert: Rugi %d Hari Berturut-turut", d.lossDays),
				Empty: fmt.Sprintf("Tidak ada produk yang rugi %d hari berturut-turut sampai %s.", d.lossDays, dateLabel(d.period.To))}
			for i, x := range d.lossStreaks {
				if i == maxLossRows {
					break
				}
				l.Rows = append(l.Rows, ListRow{Text: x.Name, Detail: fmt.Sprintf("rugi setiap hari, %d hari terakhir", x.Days), Value: rupiah(-x.Loss)})
			}
			if n := len(d.lossStreaks); n > 0 {
				l.Note = fmt.Sprintf("%s produk rugi setiap hari pada %d hari terakhir sampai %s. Cek harga, HPP, dan iklannya di ProfitOS.", number(float64(n)), d.lossDays, dateLabel(d.period.To))
			}
			return l
		}},
	}},
}

func profitAndLoss(d *data) List {
	f := d.fin
	row := func(text string, v float64) ListRow {
		return ListRow{Text: text, Value: rupiah(v), Share: percent(share(math.Abs(v), f.NetSales))}
	}
	cost := func(text string, v float64) ListRow { return row(text, -v) }
	part := func(text string, v float64) ListRow {
		r := cost(text, v)
		r.Sub = true
		return r
	}
	total := func(text string, v float64) ListRow {
		r := row(text, v)
		r.Share, r.Strong = percent(share(v, f.NetSales)), true
		return r
	}
	cogs := cost("Harga Pokok Penjualan (HPP / COGS)", f.COGS)
	if n := f.MissingHPPSKUsCount; n > 0 {
		cogs.Detail = number(float64(n)) + " SKU terjual belum punya HPP"
	}
	rules := cost("Aturan Biaya Operasional", f.ConfiguredCostRulesAmt)
	rules.Detail = fmt.Sprintf("Cost Management · %d aturan", f.ActiveCostRulesCount)
	ads := cost("Biaya Iklan Marketplace (Ad Spend)", f.AdSpend)
	if f.AdTax > 0 {
		ads.Detail = "termasuk PPN 11% " + rupiah(f.AdTax)
	}
	posted := cost("Jurnal Pengeluaran Aktual", f.PostedExpensesAmt)
	posted.Detail = fmt.Sprintf("Expense Ledger · %d transaksi", f.PostedExpensesCount)

	l := List{Title: "Laba Rugi", Rows: []ListRow{
		row("Penjualan Kotor (Gross Sales)", f.GrossSales),
		cost("Diskon Seller", f.SellerDiscounts),
		cost("Refund", f.RefundTotal),
	}}
	if f.ReturningTotal > 0 {
		r := cost("Retur dalam proses", f.ReturningTotal)
		r.Detail = fmt.Sprintf("%s pesanan, refund belum dicatat Shopee", number(float64(f.ReturningOrders)))
		l.Rows = append(l.Rows, r)
	}
	l.Rows = append(l.Rows,
		total("Penjualan Bersih (Net Sales)", f.NetSales),
		cogs,
		cost("Potongan Biaya Marketplace", f.TotalMarketplaceFees),
		part("Biaya Administrasi", f.CommissionFees),
		part("Biaya Layanan (program)", f.ServiceFees),
		part("Biaya Transaksi (pembayaran)", f.TransactionFees),
		part("Ongkir ditanggung seller", f.ShippingNetCost),
		part("Ongkir Retur", f.ReturnShippingCost),
	)
	// Always listed: Shopee charges these two days after the sale, so Rp0 may not last.
	affiliate, program := part("Komisi Affiliate", f.AffiliateFees), part("Program Hemat Biaya Kirim", f.ShippingProgramFees)
	if u := f.Upcoming; u != nil {
		if u.Affiliate > 0 {
			affiliate.Detail = "menyusul sekitar " + rupiah(u.Affiliate)
		}
		if u.ShippingProgram > 0 {
			program.Detail = "menyusul sekitar " + rupiah(u.ShippingProgram)
		}
	}
	l.Rows = append(l.Rows, affiliate, program)
	for _, p := range []struct {
		text string
		v    float64
	}{{"Proses Pesanan", f.ProcessingFees}, {"Pajak", f.TaxWithheld}, {"Voucher Toko", f.SellerVouchers}} {
		if p.v != 0 {
			l.Rows = append(l.Rows, part(p.text, p.v))
		}
	}
	if f.OtherCharges != 0 {
		l.Rows = append(l.Rows, part("Biaya Lainnya", f.OtherCharges))
	}
	l.Rows = append(l.Rows,
		total("Laba Kotor (Gross Profit)", f.GrossProfit),
		ads,
		rules,
		posted,
		total("Laba Bersih Operasional", f.NetOperatingProfit),
	)
	if u := f.Upcoming; u != nil {
		later := cost("Perkiraan potongan menyusul", u.Affiliate+u.ShippingProgram)
		later.Detail = fmt.Sprintf("Komisi Affiliate dan Program Hemat Biaya Kirim, untuk %s pesanan yang belum selesai", number(float64(u.Orders)))
		l.Rows = append(l.Rows, later, total("Perkiraan laba akhir", f.NetOperatingProfit-u.Affiliate-u.ShippingProgram))
	}
	return l
}

var itemByKey = func() map[string]*item {
	m := map[string]*item{}
	for i := range catalog {
		for j := range catalog[i].items {
			it := &catalog[i].items[j]
			m[it.key] = it
		}
	}
	return m
}()

// Catalog lists the available report content.
func Catalog() []CatalogSection {
	out := make([]CatalogSection, len(catalog))
	for i, s := range catalog {
		out[i] = CatalogSection{Key: s.key, Label: s.label, Module: s.module, ProductsOnly: s.key == productSection, Items: make([]CatalogItem, len(s.items))}
		for j, it := range s.items {
			out[i].Items[j] = CatalogItem{it.key, it.label}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Number formats (id-ID)
// ---------------------------------------------------------------------------

func number(v float64) string {
	s := fmt.Sprintf("%.0f", math.Abs(math.Round(v)))
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if math.Round(v) < 0 {
		return "−" + b.String()
	}
	return b.String()
}

func rupiah(v float64) string {
	if math.Round(v) < 0 {
		return "−Rp" + number(-v)
	}
	return "Rp" + number(v)
}

func decimal(v float64, places int) string {
	s := strings.Replace(fmt.Sprintf("%.*f", places, math.Abs(v)), ".", ",", 1)
	if v < 0 && strings.Trim(s, "0,") != "" {
		return "−" + s
	}
	return s
}

func percent(v float64) string { return decimal(v, 1) + "%" }

func signed(v float64, unit string) string {
	if v > 0 {
		return "+" + decimal(v, 1) + unit
	}
	return decimal(v, 1) + unit
}
