package growth

import (
	"fmt"
	"math"
	"strings"
)

func buildAdsComparison(a, b AdsPeriodMetrics) AdsComparisonSummary {
	return AdsComparisonSummary{
		PeriodA:             a,
		PeriodB:             b,
		SpendDelta:          math.Round(b.Spend - a.Spend),
		SpendDeltaPct:       pctDelta(a.Spend, b.Spend),
		SpendPerDayDeltaPct: pctDelta(a.SpendPerDay, b.SpendPerDay),
		ImpressionsDeltaPct: pctDelta(float64(a.Impressions), float64(b.Impressions)),
		ClicksDeltaPct:      pctDelta(float64(a.Clicks), float64(b.Clicks)),
		OrdersDeltaPct:      pctDelta(float64(a.Orders), float64(b.Orders)),
		GMVDelta:            math.Round(b.GMV - a.GMV),
		GMVDeltaPct:         pctDelta(a.GMV, b.GMV),
		ROASDelta:           math.Round((b.ROAS-a.ROAS)*100) / 100,
		ConvRateDeltaPct:    math.Round((b.ConvRatePct-a.ConvRatePct)*100) / 100,
	}
}

func buildSalesInsights(rep SalesAnalysisReport) []SalesInsightItem {
	var items []SalesInsightItem
	c := rep.Comparison

	// 1. Day-count gap insight
	if c.DayGap != 0 && c.TotalDelta != 0 {
		share := math.Round(math.Abs(c.DayGapEffect) / math.Abs(c.TotalDelta) * 100)
		items = append(items, SalesInsightItem{
			Severity: "info",
			Category: "PERUBAHAN_HARI",
			Title:    fmt.Sprintf("Day-Count Difference (%dd vs %dd)", rep.PeriodA.Days, rep.PeriodB.Days),
			Detail: fmt.Sprintf(
				"Periode B lebih %s %d hari dibanding Periode A. Secara run-rate harian, perubahan murni penjualan/hari adalah %+.1f%% (%s → %s/hari).",
				ternaryStr(c.DayGap < 0, "pendek", "panjang"),
				absInt(c.DayGap),
				c.SalesPerDayDeltaPct,
				formatIDRPlain(rep.PeriodA.SalesPerDay),
				formatIDRPlain(rep.PeriodB.SalesPerDay),
			),
			Impact: fmt.Sprintf("%.0f%% selisih berasal dari beda jumlah hari", math.Min(100, share)),
		})
	}

	// 2. Main store driver
	if len(rep.Stores) > 0 && rep.Stores[0].NetSalesDelta < 0 {
		top := rep.Stores[0]
		items = append(items, SalesInsightItem{
			Severity: ternaryStr(top.ShareOfDropPct >= 60, "critical", "warning"),
			Category: "STORE",
			Title:    fmt.Sprintf("Drop Concentrated in %s", top.StoreName),
			Detail: fmt.Sprintf(
				"%s menyumbang %.1f%% dari total penurunan toko (omzet harian %s → %s/hari, %+.1f%%).",
				top.StoreName, top.ShareOfDropPct,
				formatIDRPlain(top.SalesPerDayA), formatIDRPlain(top.SalesPerDayB), top.SalesPerDayDeltaPct,
			),
			Impact: formatIDRPlain(top.NetSalesDelta),
		})
	}

	// 3. Volume vs AOV decomposition
	if c.TotalDelta < 0 {
		if math.Abs(c.AOVEffect) > math.Abs(c.OrderVolumeEffect) && c.AOVDeltaPct <= -5 {
			items = append(items, SalesInsightItem{
				Severity: "warning",
				Category: "PERMINTAAN",
				Title:    fmt.Sprintf("Average Order Value (AOV) Dropped %.1f%%", c.AOVDeltaPct),
				Detail: fmt.Sprintf(
					"Rata-rata nilai per order turun dari %s ke %s, lebih dominan menekan omzet harian dibanding perubahan frekuensi order (%.1f → %.1f order/hari).",
					formatIDRPlain(rep.PeriodA.AOV), formatIDRPlain(rep.PeriodB.AOV),
					rep.PeriodA.OrdersPerDay, rep.PeriodB.OrdersPerDay,
				),
				Impact: formatIDRPlain(c.AOVEffect),
			})
		} else if c.OrdersPerDayDeltaPct <= -5 {
			items = append(items, SalesInsightItem{
				Severity: "critical",
				Category: "PERMINTAAN",
				Title:    fmt.Sprintf("Daily Order Volume Dropped %.1f%%", c.OrdersPerDayDeltaPct),
				Detail: fmt.Sprintf(
					"Pesanan valid turun dari %.1f menjadi %.1f order/hari sementara AOV berada di %s (%+.1f%%).",
					rep.PeriodA.OrdersPerDay, rep.PeriodB.OrdersPerDay,
					formatIDRPlain(rep.PeriodB.AOV), c.AOVDeltaPct,
				),
				Impact: formatIDRPlain(c.OrderVolumeEffect),
			})
		}
	}

	// 4. Stockout impact
	if rep.StockoutSKUCount > 0 && rep.StockoutDropTotal > 0 {
		topNames := make([]string, 0, 2)
		for i := 0; i < len(rep.StockoutSKUs) && i < 2; i++ {
			topNames = append(topNames, rep.StockoutSKUs[i].SKU)
		}
		items = append(items, SalesInsightItem{
			Severity: "critical",
			Category: "STOK_HABIS",
			Title:    fmt.Sprintf("%d Top-Selling SKUs Are Out of Stock (Available = 0)", rep.StockoutSKUCount),
			Detail: fmt.Sprintf(
				"Produk yang sebelumnya laris kini kehabisan stok (%s), menyebabkan kehilangan omzet langsung sebesar %s. Segera lakukan restock atau alihkan stok.",
				strings.Join(topNames, ", "), formatIDRPlain(rep.StockoutDropTotal),
			),
			Impact: "-" + formatIDRPlain(rep.StockoutDropTotal),
		})
	}

	// 5. Shopee Ads comparison
	if rep.Ads.PeriodA.Spend > 0 || rep.Ads.PeriodB.Spend > 0 {
		ads := rep.Ads
		switch {
		case ads.SpendPerDayDeltaPct <= -15:
			items = append(items, SalesInsightItem{
				Severity: "warning",
				Category: "IKLAN",
				Title:    fmt.Sprintf("Daily Ad Spend Reduced %.1f%%", ads.SpendPerDayDeltaPct),
				Detail: fmt.Sprintf(
					"Biaya iklan harian turun dari %s menjadi %s/hari dengan GMV Iklan %s → %s (ROAS %.2fx → %.2fx). Penurunan trafik berbayar ikut menekan jumlah order.",
					formatIDRPlain(ads.PeriodA.SpendPerDay), formatIDRPlain(ads.PeriodB.SpendPerDay),
					formatIDRPlain(ads.PeriodA.GMV), formatIDRPlain(ads.PeriodB.GMV),
					ads.PeriodA.ROAS, ads.PeriodB.ROAS,
				),
				Impact: formatIDRPlain(ads.GMVDelta),
			})
		case ads.ROASDelta <= -0.8:
			items = append(items, SalesInsightItem{
				Severity: "warning",
				Category: "IKLAN",
				Title:    fmt.Sprintf("Ads Efficiency (ROAS) Declined %.2fx", ads.ROASDelta),
				Detail: fmt.Sprintf(
					"Walau biaya iklan %s (%+.1f%%), ROAS turun dari %.2fx ke %.2fx dan tingkat konversi klik berubah %.2f%% → %.2f%%.",
					formatIDRPlain(ads.PeriodB.Spend), ads.SpendDeltaPct,
					ads.PeriodA.ROAS, ads.PeriodB.ROAS,
					ads.PeriodA.ConvRatePct, ads.PeriodB.ConvRatePct,
				),
			})
		case ads.GMVDeltaPct >= 0 && c.SalesPerDayDeltaPct <= -10:
			items = append(items, SalesInsightItem{
				Severity: "info",
				Category: "IKLAN",
				Title:    "Drop Driven Primarily by Organic Sales / Non-Ad SKUs",
				Detail: fmt.Sprintf(
					"GMV Iklan Shopee tetap kuat di %s (%+.1f%%, menyumbang %.1f%% dari omzet Periode B vs %.1f%% di Periode A), menandakan penurunan berasal dari trafik organik atau stok produk non-iklan.",
					formatIDRPlain(ads.PeriodB.GMV), ads.GMVDeltaPct,
					ads.PeriodB.AdShareOfSalesPct, ads.PeriodA.AdShareOfSalesPct,
				),
			})
		}
	}

	// 6. Growing winners
	if len(rep.TopGrowingSKUs) > 0 && rep.TopGrowingSKUs[0].SalesDelta > 0 {
		w := rep.TopGrowingSKUs[0]
		items = append(items, SalesInsightItem{
			Severity: "positive",
			Category: "PRODUK_NAIK",
			Title:    fmt.Sprintf("Top Growth Driver: %s", w.SKU),
			Detail: fmt.Sprintf(
				"Naik %s (%d → %d pcs, sisa stok tersedia %d). Jaga ketersediaan stok dan optimalkan iklan pada SKU pemenang ini.",
				formatIDRPlain(w.SalesDelta), w.QtyA, w.QtyB, w.AvailableStock,
			),
			Impact: "+" + formatIDRPlain(w.SalesDelta),
		})
	}

	if len(items) == 0 {
		items = append(items, SalesInsightItem{
			Severity: "positive",
			Category: "PERMINTAAN",
			Title:    "Sales Performance Is Stable or Growing",
			Detail:   fmt.Sprintf("Rata-rata omzet harian berada di %s/hari (%+.1f%% dibanding periode pembanding).", formatIDRPlain(rep.PeriodB.SalesPerDay), c.SalesPerDayDeltaPct),
		})
	}

	return items
}

func formatIDRPlain(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-Rp " + b.String()
	}
	return "Rp " + b.String()
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
