package growth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/settlement"
)

// UpdateReviewTaskInput updates workflow progress, checklist, notes & target relaunch budget.
type UpdateReviewTaskInput struct {
	Status              string                `json:"status"`
	Priority            string                `json:"priority"`
	ReviewNotes         string                `json:"review_notes"`
	ResolutionAction    string                `json:"resolution_action"`
	Checklist           []ReviewChecklistItem `json:"checklist"`
	RelaunchDailyBudget float64               `json:"relaunch_daily_budget"`
	RelaunchRoasTarget  *float64              `json:"relaunch_roas_target"`
}

// buildFunnelDiagnostic computes the complete 4-stage Shopee Ads Marketing & Profit Funnel,
// adds essential conversion & unit-economics metrics (CVR, AOV, Break-even ROAS, Contribution Margin,
// Available Stock), filters out irrelevant vanity metrics, and produces targeted recovery recommendations.
func buildFunnelDiagnostic(
	periodDays int,
	analysisPeriod string,
	impressions, clicks int64,
	adSpend, adRevenue float64,
	adOrders, adUnitsSold int,
	sellingPrice, finalHPP, platformFeePct float64,
	availStock, reservedStock, incomingStock int,
	stockCoverageDays float64,
	mapped bool,
) FunnelDiagnostic {
	if periodDays <= 0 {
		periodDays = 30
	}
	var ctr, cpc, cpm, cvr, aov, roas, acos, cpa float64
	if impressions > 0 {
		ctr = round2((float64(clicks) / float64(impressions)) * 100.0)
		cpm = math.Round((adSpend / float64(impressions)) * 1000.0)
	}
	if clicks > 0 {
		cpc = math.Round(adSpend / float64(clicks))
		cvr = round2((float64(adOrders) / float64(clicks)) * 100.0)
	}
	if adOrders > 0 {
		aov = math.Round(adRevenue / float64(adOrders))
		cpa = math.Round(adSpend / float64(adOrders))
	}
	if adSpend > 0 {
		roas = round2(adRevenue / adSpend)
	}
	if adRevenue > 0 {
		acos = round2((adSpend / adRevenue) * 100.0)
	} else if adSpend > 0 {
		acos = 100.0
	}

	feePct := platformFeePct
	if feePct <= 0 || feePct > 35 {
		feePct = 10.5
	}
	contribPct := 28.0
	if sellingPrice > 0 && finalHPP > 0 {
		netAfterFee := sellingPrice*(1.0-feePct/100.0) - finalHPP
		contribPct = round2((netAfterFee / sellingPrice) * 100.0)
	}
	maxSafeACOS := math.Max(0, round2(contribPct/settlement.AdsCost(1)))
	var breakevenROAS float64
	if contribPct > 0 {
		breakevenROAS = breakEvenROAS(contribPct / 100)
	} else {
		breakevenROAS = 99.0
	}

	refOrderVal := aov
	if refOrderVal <= 0 && sellingPrice > 0 {
		refOrderVal = sellingPrice
	}
	maxSafeCPA := math.Max(0, math.Round(refOrderVal*(contribPct/100.0)/settlement.AdsCost(1)))
	adProfit := math.Round(adRevenue*(contribPct/100.0) - settlement.AdsCost(adSpend))
	var netAdROI float64
	if adSpend > 0 {
		netAdROI = round2((adProfit / settlement.AdsCost(adSpend)) * 100.0)
	}

	// Determine primary bottleneck stage & health score
	bottleneckStage := "PROFITABILITY"
	bottleneckLabel := "Efisiensi Biaya & Margin Profitabilitas"
	healthScore := 72

	switch {
	case mapped && availStock <= 0:
		bottleneckStage = "INVENTORY_READINESS"
		bottleneckLabel = "Kesiapan Stok Gudang (Out of Stock di PROViO Sentrix)"
		healthScore = 20
	case impressions < 300:
		bottleneckStage = "VISIBILITY"
		bottleneckLabel = "Upper Funnel — Tayangan Iklan & Jangkauan Kata Kunci Rendah"
		healthScore = 38
	case ctr < 1.50:
		bottleneckStage = "TRAFFIC_APPEAL"
		bottleneckLabel = "Mid Funnel — Daya Tarik Kreatif & CTR Rendah (< 1,50%)"
		healthScore = 42
	case clicks >= 12 && (adOrders == 0 || cvr < 1.50):
		bottleneckStage = "CONVERSION"
		bottleneckLabel = "Lower Funnel — Klik Masuk Namun Konversi Pesanan Rendah (CVR Bottleneck)"
		healthScore = 30
	case adProfit < 0 || (adSpend > 0 && roas < breakevenROAS):
		bottleneckStage = "PROFITABILITY"
		bottleneckLabel = "Bottom Line — ROAS di Bawah Titik Impas / Biaya CPC Melampaui Margin HPP"
		healthScore = 35
	default:
		bottleneckStage = "PROFITABILITY"
		bottleneckLabel = "Funnel Terkendali — Siap Evaluasi Scaling Bertahap"
		healthScore = 82
	}

	// Format helpers for edge cases (0 orders / 0 revenue)
	acosFmt := fmt.Sprintf("%.1f%%", acos)
	if adSpend > 0 && adRevenue == 0 {
		acosFmt = "Tak Terhingga (Rp0 Omzet)"
	} else if adSpend == 0 {
		acosFmt = "0,0%"
	}
	cpaFmt := formatIDR(cpa)
	if adSpend > 0 && adOrders == 0 {
		cpaFmt = fmt.Sprintf("> %s (0 Pesanan)", formatIDR(adSpend))
	} else if adSpend == 0 {
		cpaFmt = "Rp0"
	}

	healthImpr := "HEALTHY"
	if impressions < 300 {
		healthImpr = "CRITICAL"
	} else if impressions < 1000 {
		healthImpr = "WARNING"
	}

	healthCTR := "HEALTHY"
	if impressions > 0 && ctr < 1.2 {
		healthCTR = "CRITICAL"
	} else if impressions > 0 && ctr < 2.0 {
		healthCTR = "WARNING"
	}

	maxIdealCPC := 850.0
	if maxSafeCPA > 0 {
		targetCVR := math.Max(cvr/100.0, 0.025)
		maxIdealCPC = math.Max(250, math.Round(maxSafeCPA*targetCVR))
	}
	healthCPC := "HEALTHY"
	if cpc > maxIdealCPC*1.35 {
		healthCPC = "CRITICAL"
	} else if cpc > maxIdealCPC {
		healthCPC = "WARNING"
	}

	healthCVR := "HEALTHY"
	if clicks >= 10 && cvr < 1.0 {
		healthCVR = "CRITICAL"
	} else if clicks >= 10 && cvr < 2.2 {
		healthCVR = "WARNING"
	}

	healthROAS := "HEALTHY"
	if adSpend > 0 && roas < breakevenROAS {
		healthROAS = "CRITICAL"
	} else if adSpend > 0 && roas < breakevenROAS*1.25 {
		healthROAS = "WARNING"
	}

	healthACOS := "HEALTHY"
	if adSpend > 0 && (adRevenue == 0 || acos > maxSafeACOS) {
		healthACOS = "CRITICAL"
	} else if adSpend > 0 && acos > maxSafeACOS*0.8 {
		healthACOS = "WARNING"
	}

	healthCPA := "HEALTHY"
	if adSpend > 0 && (adOrders == 0 || (maxSafeCPA > 0 && cpa > maxSafeCPA)) {
		healthCPA = "CRITICAL"
	} else if maxSafeCPA > 0 && cpa > maxSafeCPA*0.8 {
		healthCPA = "WARNING"
	}

	healthProfit := "HEALTHY"
	if adProfit < 0 {
		healthProfit = "CRITICAL"
	} else if adProfit == 0 && adSpend > 0 {
		healthProfit = "WARNING"
	}

	healthStock := "OBSERVATION"
	stockFmt := "Belum Termapping"
	if mapped {
		stockFmt = fmt.Sprintf("%d pcs (%.0f hari)", availStock, stockCoverageDays)
		if availStock <= 0 {
			healthStock = "CRITICAL"
		} else if availStock < 10 || (stockCoverageDays > 0 && stockCoverageDays < 7) {
			healthStock = "WARNING"
		} else {
			healthStock = "HEALTHY"
		}
	}

	metrics := []FunnelMetricItem{
		{
			Code:           "AD_IMPRESSIONS",
			Name:           "Ad Impressions",
			Stage:          "VISIBILITY",
			Role:           "Tayangan iklan — mengukur jangkauan kata kunci, posisi lelang & visibilitas produk",
			Formula:        "Total tayangan di Pencarian & Rekomendasi Shopee",
			RelevanceNote:  "CORE",
			RawValue:       float64(impressions),
			FormattedValue: formatIntID(impressions),
			Benchmark:      ">= 1.000 tayangan / periode",
			Health:         healthImpr,
			Insight:        ternaryStr(impressions < 300, "Tayangan sangat rendah; kata kunci terlalu sempit atau bid kalah lelang.", "Volume impresi memadai untuk membaca sinyal trafik."),
		},
		{
			Code:           "CPM",
			Name:           "CPM (Cost per Mille)",
			Stage:          "VISIBILITY",
			Role:           "Biaya per 1.000 tayangan — indikator kepadatan lelang penempatan iklan",
			Formula:        "(Ad Spend ÷ Ad Impressions) × 1.000",
			RelevanceNote:  "SECONDARY_CPC",
			RawValue:       cpm,
			FormattedValue: formatIDR(cpm),
			Benchmark:      "Indikator sekunder (Shopee menagih per klik / CPC)",
			Health:         "OBSERVATION",
			Insight:        "Gunakan sebagai pembanding efisiensi penempatan Pencarian vs Rekomendasi, bukan dasar penagihan utama.",
		},
		{
			Code:           "AD_CLICKS",
			Name:           "Ad Clicks",
			Stage:          "TRAFFIC_APPEAL",
			Role:           "Klik iklan — jumlah calon pembeli yang masuk ke halaman produk dari iklan",
			Formula:        "Total klik valid pada iklan produk",
			RelevanceNote:  "CORE",
			RawValue:       float64(clicks),
			FormattedValue: formatIntID(clicks),
			Benchmark:      ">= 30 klik untuk validasi konversi",
			Health:         ternaryStr(clicks < 15, "WARNING", "HEALTHY"),
			Insight:        fmt.Sprintf("%s kunjungan halaman produk dihasilkan dari iklan.", formatIntID(clicks)),
		},
		{
			Code:           "CTR",
			Name:           "CTR (Click-Through Rate)",
			Stage:          "TRAFFIC_APPEAL",
			Role:           "Daya tarik iklan — efektivitas foto utama, judul, harga tampil & rating memicu klik",
			Formula:        "(Ad Clicks ÷ Ad Impressions) × 100%",
			RelevanceNote:  "CORE",
			RawValue:       ctr,
			FormattedValue: fmt.Sprintf("%.2f%%", ctr),
			Benchmark:      ">= 2,00% (Sehat) · < 1,50% (Perlu perombakan kreatif)",
			Health:         healthCTR,
			Insight:        ternaryStr(ctr < 1.5, "CTR di bawah standar; perbaiki thumbnail produk, frame promo, & relevansi kata kunci.", "Daya tarik visual & relevansi iklan kompetitif."),
		},
		{
			Code:           "CPC",
			Name:           "CPC (Cost per Click)",
			Stage:          "TRAFFIC_APPEAL",
			Role:           "Biaya per klik — harga aktual setiap pengunjung yang masuk dari lelang iklan",
			Formula:        "Ad Spend ÷ Ad Clicks",
			RelevanceNote:  "CORE",
			RawValue:       cpc,
			FormattedValue: formatIDR(cpc),
			Benchmark:      fmt.Sprintf("<= %s (Batas CPC aman sesuai margin produk)", formatIDR(maxIdealCPC)),
			Health:         healthCPC,
			Insight:        ternaryStr(cpc > maxIdealCPC, "CPC terlalu mahal dibanding margin produk; turunkan bid kata kunci broad.", "Biaya per klik masih dalam batas keekonomian unit."),
		},
		{
			Code:           "CVR",
			Name:           "CVR (Conversion Rate)",
			Stage:          "CONVERSION",
			Role:           "Tingkat konversi — efektivitas halaman produk mengubah klik menjadi pesanan",
			Formula:        "(Ad Orders ÷ Ad Clicks) × 100%",
			RelevanceNote:  "ADDED_ESSENTIAL",
			RawValue:       cvr,
			FormattedValue: fmt.Sprintf("%.2f%%", cvr),
			Benchmark:      ">= 2,50% (Sehat) · < 1,20% (Bottleneck halaman produk/harga)",
			Health:         healthCVR,
			Insight:        ternaryStr(clicks >= 12 && cvr < 1.5, "Trafik sudah masuk namun gagal konversi; audit daya saing harga, ulasan, voucher & kelengkapan varian.", "Halaman produk mampu mengonversi trafik iklan."),
		},
		{
			Code:           "AD_ORDERS",
			Name:           "Ad Orders",
			Stage:          "CONVERSION",
			Role:           "Pesanan dari iklan — jumlah transaksi terkonfirmasi dari atribusi iklan",
			Formula:        "Total pesanan atribusi iklan Shopee",
			RelevanceNote:  "CORE",
			RawValue:       float64(adOrders),
			FormattedValue: fmt.Sprintf("%d pesanan (%d pcs)", adOrders, adUnitsSold),
			Benchmark:      "Konsisten bertumbuh dengan CPA <= margin per pesanan",
			Health:         ternaryStr(adSpend > 0 && adOrders == 0, "CRITICAL", "HEALTHY"),
			Insight:        ternaryStr(adSpend > 0 && adOrders == 0, "Belum ada pesanan meski biaya iklan sudah keluar — penyebab utama kampanye di-pause.", fmt.Sprintf("Menghasilkan %d pesanan (%d unit terjual).", adOrders, adUnitsSold)),
		},
		{
			Code:           "AOV",
			Name:           "AOV (Average Order Value)",
			Stage:          "CONVERSION",
			Role:           "Nilai rata-rata per pesanan — menentukan ruang margin untuk menyerap biaya akuisisi (CPA)",
			Formula:        "Ad Revenue ÷ Ad Orders",
			RelevanceNote:  "ADDED_ESSENTIAL",
			RawValue:       aov,
			FormattedValue: ternaryStr(adOrders > 0, formatIDR(aov), formatIDR(sellingPrice)+" (Est. Harga Jual)"),
			Benchmark:      "Tingkatkan via Paket Diskon / Add-on Deal bila CPA tinggi",
			Health:         "OBSERVATION",
			Insight:        "Semakin tinggi AOV (bundling/grosir), semakin rendah beban biaya iklan per pesanan.",
		},
		{
			Code:           "CPA",
			Name:           "CPA (Cost per Acquisition)",
			Stage:          "CONVERSION",
			Role:           "Biaya untuk mendapatkan 1 pesanan — batas biaya akuisisi dibandingkan kontribusi laba per order",
			Formula:        "Ad Spend ÷ Ad Orders",
			RelevanceNote:  "CORE",
			RawValue:       cpa,
			FormattedValue: cpaFmt,
			Benchmark:      fmt.Sprintf("<= %s (Maksimal CPA impas)", formatIDR(maxSafeCPA)),
			Health:         healthCPA,
			Insight:        ternaryStr(healthCPA == "CRITICAL", "Biaya mendapatkan 1 pesanan melampaui laba kotor per transaksi.", "CPA masih tertutup oleh margin produk."),
		},
		{
			Code:           "AD_SPEND",
			Name:           "Ad Spend",
			Stage:          "PROFITABILITY",
			Role:           "Total biaya iklan — seluruh saldo iklan yang terpakai pada periode analisis",
			Formula:        "Σ pengeluaran harian kampanye",
			RelevanceNote:  "CORE",
			RawValue:       adSpend,
			FormattedValue: formatIDR(adSpend),
			Benchmark:      "Terkendali sesuai plafon budget & ROAS impas",
			Health:         ternaryStr(adProfit < 0, "WARNING", "HEALTHY"),
			Insight:        fmt.Sprintf("Total pengeluaran iklan selama %d hari terakhir.", periodDays),
		},
		{
			Code:           "AD_REVENUE",
			Name:           "Ad Revenue",
			Stage:          "PROFITABILITY",
			Role:           "Pendapatan dari iklan — total omzet (GMV) yang dihasilkan kampanye",
			Formula:        "Σ GMV atribusi iklan Shopee",
			RelevanceNote:  "CORE",
			RawValue:       adRevenue,
			FormattedValue: formatIDR(adRevenue),
			Benchmark:      fmt.Sprintf(">= %s untuk menutup biaya iklan secara impas", formatIDR(math.Round(adSpend*breakevenROAS))),
			Health:         ternaryStr(adSpend > 0 && adRevenue == 0, "CRITICAL", "HEALTHY"),
			Insight:        fmt.Sprintf("Omzet kotor atribusi iklan pada periode %s.", analysisPeriod),
		},
		{
			Code:           "ROAS",
			Name:           "ROAS & Break-even ROAS",
			Stage:          "PROFITABILITY",
			Role:           "Pendapatan dibanding biaya iklan — wajib melampaui Break-even ROAS berbasis HPP PROViO Procure",
			Formula:        "Ad Revenue ÷ Ad Spend (Impas = 1 ÷ Contribution Margin %)",
			RelevanceNote:  "CORE",
			RawValue:       roas,
			FormattedValue: fmt.Sprintf("%.2fx (Impas %.2fx)", roas, breakevenROAS),
			Benchmark:      fmt.Sprintf(">= %.2fx (Impas) · Ideal >= %.2fx", breakevenROAS, round2(breakevenROAS*1.3)),
			Health:         healthROAS,
			Insight:        ternaryStr(roas < breakevenROAS && adSpend > 0, fmt.Sprintf("ROAS aktual %.2fx berada di bawah titik impas %.2fx (merugi).", roas, breakevenROAS), "ROAS berada di atas ambang impas produk."),
		},
		{
			Code:           "ACOS",
			Name:           "ACOS & Contribution Margin",
			Stage:          "PROFITABILITY",
			Role:           "Porsi biaya iklan terhadap pendapatan — harus lebih kecil dari margin kontribusi produk sebelum iklan",
			Formula:        "(Ad Spend ÷ Ad Revenue) × 100% vs Margin Kontribusi",
			RelevanceNote:  "CORE",
			RawValue:       acos,
			FormattedValue: fmt.Sprintf("%s (Batas Margin %.1f%%)", acosFmt, maxSafeACOS),
			Benchmark:      fmt.Sprintf("<= %.1f%% (Contribution Margin setelah HPP & fee)", maxSafeACOS),
			Health:         healthACOS,
			Insight:        ternaryStr(healthACOS == "CRITICAL", "Persentase biaya iklan memakan habis seluruh margin produk.", "Porsi biaya iklan terhadap omzet masih sehat."),
		},
		{
			Code:           "ADVERTISING_PROFIT",
			Name:           "Advertising Profit (Net)",
			Stage:          "PROFITABILITY",
			Role:           "Profit bersih aktual setelah HPP Final (PROViO Procure), estimasi biaya admin marketplace & Ad Spend",
			Formula:        "(Ad Revenue × Contribution Margin %) − Ad Spend",
			RelevanceNote:  "CORE",
			RawValue:       adProfit,
			FormattedValue: formatSignedIDR(adProfit),
			Benchmark:      "> Rp0 (Sustainable Positive Profit)",
			Health:         healthProfit,
			Insight:        ternaryStr(adProfit < 0, fmt.Sprintf("Kampanye mengalami rugi bersih iklan %s (ROI %.1f%%).", formatIDR(math.Abs(adProfit)), netAdROI), fmt.Sprintf("Kampanye membukukan laba bersih iklan %s (ROI +%.1f%%).", formatIDR(adProfit), netAdROI)),
		},
		{
			Code:           "AVAILABLE_STOCK",
			Name:           "Available Stock & Coverage",
			Stage:          "PROFITABILITY",
			Role:           "Stok siap jual aktual di gudang (PROViO Sentrix, tanpa menghitung stok incoming PO) untuk kesiapan relaunch",
			Formula:        "On Hand − Reserved − Damaged/Locked",
			RelevanceNote:  "ADDED_ESSENTIAL",
			RawValue:       float64(availStock),
			FormattedValue: stockFmt,
			Benchmark:      ">= 15 pcs & ketahanan stok >= 14 hari sebelum relaunch",
			Health:         healthStock,
			Insight:        ternaryStr(!mapped, "Hubungkan mapping SKU di Channel Mapping agar stok gudang tervalidasi otomatis.", fmt.Sprintf("Tersedia %d pcs siap jual (Reserved: %d pcs, Incoming PO: %d pcs).", availStock, reservedStock, incomingStock)),
		},
	}

	excluded := []ExcludedFunnelMetric{
		{
			Name:   "Unique Reach & Frequency",
			Reason: "Dihapus karena Shopee Product CPC Ads tidak menyediakan deduplikasi impresi pengguna unik secara akurat; evaluasi visibilitas cukup menggunakan Ad Impressions & Search Share.",
		},
		{
			Name:   "View-Through Impression Attribution",
			Reason: "Dihapus karena atribusi penjualan Shopee Ads berbasis klik (Direct & Broad Click 7 hari); mencampur view-only attribution mendistorsi perhitungan Advertising Profit.",
		},
		{
			Name:   "Incoming PO Stock sebagai Dasar Aktifasi Iklan",
			Reason: "Dihapus dari perhitungan stok siap iklan sesuai kebijakan PROViO Sentrix; stok yang masih dalam perjalanan supplier belum bisa memenuhi pesanan pelanggan.",
		},
	}

	var recs []FunnelActionRecommendation
	if mapped && availStock <= 0 {
		recs = append(recs, FunnelActionRecommendation{
			Priority:       "CRITICAL",
			Stage:          "INVENTORY_READINESS",
			OwnerModule:    SourceSentrix,
			Issue:          "Available Stock = 0 pcs di gudang PROViO Sentrix.",
			Action:         "Pertahankan status Paused hingga penerimaan barang (Goods Receipt) terkonfirmasi menjadi stok siap jual di PROViO Sentrix.",
			ExpectedImpact: "Mencegah biaya klik terbuang sia-sia pada variasi habis & menjaga skor penalti toko.",
		})
	}
	if impressions < 300 {
		recs = append(recs, FunnelActionRecommendation{
			Priority:       "HIGH",
			Stage:          "VISIBILITY",
			OwnerModule:    SourceShopeeAds,
			Issue:          fmt.Sprintf("Impressions hanya %s tayangan dalam %d hari.", formatIntID(impressions), periodDays),
			Action:         "Riset ulang kata kunci pencarian ber-volume relevan di kategori produk, perbaiki judul produk agar mengandung kata kunci utama di 40 karakter pertama, dan uji pencocokan spesifik.",
			ExpectedImpact: "Meningkatkan tayangan organik & iklan berkualitas sebelum kampanye diaktifkan ulang.",
		})
	}
	if impressions >= 100 && ctr < 1.50 {
		recs = append(recs, FunnelActionRecommendation{
			Priority:       "HIGH",
			Stage:          "TRAFFIC_APPEAL",
			OwnerModule:    "STOREFRONT",
			Issue:          fmt.Sprintf("CTR rendah (%.2f%%) — iklan tampil %s kali tetapi kurang menarik klik.", ctr, formatIntID(impressions)),
			Action:         "Ganti foto sampul utama (kontras jelas + highlight keunggulan unik produk), tampilkan label harga coret/voucher toko, dan hapus kata kunci terlalu umum yang tidak sesuai niat beli.",
			ExpectedImpact: "Menaikkan CTR ke >= 2,0% sehingga kualitas skor iklan naik dan CPC turun.",
		})
	}
	if clicks >= 10 && (adOrders == 0 || cvr < 1.50) {
		recs = append(recs, FunnelActionRecommendation{
			Priority:       "CRITICAL",
			Stage:          "CONVERSION",
			OwnerModule:    "STOREFRONT",
			Issue:          fmt.Sprintf("%s klik iklan menghasilkan %d pesanan (CVR %.2f%%) dengan biaya %s.", formatIntID(clicks), adOrders, cvr, formatIDR(adSpend)),
			Action:         "Audit halaman produk: bandingkan harga jual terhadap kompetitor sejenis, lengkapi foto/video real-use & spesifikasi ukuran/bahan, pastikan ulasan teratas positif, serta aktifkan Voucher Toko / Paket Diskon untuk mendorong checkout.",
			ExpectedImpact: "Memperbaiki konversi menjadi >= 2,5% sehingga trafik berbayar menghasilkan pesanan nyata.",
		})
	}
	if cpc > maxIdealCPC && clicks > 0 {
		recs = append(recs, FunnelActionRecommendation{
			Priority:       "HIGH",
			Stage:          "PROFITABILITY",
			OwnerModule:    SourceShopeeAds,
			Issue:          fmt.Sprintf("CPC aktual %s melampaui batas CPC ekonomis produk (%s).", formatIDR(cpc), formatIDR(maxIdealCPC)),
			Action:         fmt.Sprintf("Saat relaunch, gunakan Manual Bidding dengan batas bid maksimal %s pada 5–10 kata kunci exact/spesifik berkonversi tinggi dan matikan penempatan tidak efisien.", formatIDR(maxIdealCPC)),
			ExpectedImpact: "Menekan CPA di bawah margin kontribusi per pesanan.",
		})
	}
	if finalHPP > 0 && contribPct < 20 {
		recs = append(recs, FunnelActionRecommendation{
			Priority:       "HIGH",
			Stage:          "PROFITABILITY",
			OwnerModule:    SourceProcure,
			Issue:          fmt.Sprintf("Margin kontribusi tipis (%.1f%%) dengan HPP Final %s sehingga Break-even ROAS tinggi (%.2fx).", contribPct, formatIDR(finalHPP), breakevenROAS),
			Action:         "Tinjau negosiasi harga beli supplier / biaya landed cost di PROViO Procure atau naikkan AOV melalui bundling 2 item sebelum menyalakan iklan berbayar.",
			ExpectedImpact: "Menurunkan Break-even ROAS agar ruang profit iklan lebih lebar.",
		})
	}
	if len(recs) == 0 {
		recs = append(recs, FunnelActionRecommendation{
			Priority:       "MEDIUM",
			Stage:          "PROFITABILITY",
			OwnerModule:    SourceShopeeAds,
			Issue:          "Evaluasi berkala pasca-pause untuk memastikan kesiapan kampanye.",
			Action:         "Uji ulang kampanye dengan budget harian konservatif (Rp25.000–Rp35.000/hari) selama 3 hari dan pantau apakah ROAS bertahan di atas titik impas.",
			ExpectedImpact: "Validasi profitabilitas dengan risiko pengeluaran terkukur.",
		})
	}

	execSummary := fmt.Sprintf(
		"Bottleneck utama berada pada tahap %s. Dalam %d hari terakhir kampanye mencatat %s tayangan, %s klik (CTR %.2f%%, CPC %s), %d pesanan (CVR %.2f%%), biaya iklan %s, omzet %s (ROAS %.2fx vs Impas %.2fx), dan laba bersih iklan %s.",
		bottleneckLabel, periodDays, formatIntID(impressions), formatIntID(clicks), ctr, formatIDR(cpc),
		adOrders, cvr, formatIDR(adSpend), formatIDR(adRevenue), roas, breakevenROAS, formatSignedIDR(adProfit),
	)

	return FunnelDiagnostic{
		PeriodDays:        periodDays,
		AnalysisPeriod:    analysisPeriod,
		BottleneckStage:   bottleneckStage,
		BottleneckLabel:   bottleneckLabel,
		HealthScore:       healthScore,
		ExecutiveSummary:  execSummary,
		Impressions:       impressions,
		Clicks:            clicks,
		CTR:               ctr,
		CPC:               cpc,
		CPM:               cpm,
		CVR:               cvr,
		AdSpend:           math.Round(adSpend),
		AdOrders:          adOrders,
		AdUnitsSold:       adUnitsSold,
		AOV:               aov,
		AdRevenue:         math.Round(adRevenue),
		ROAS:              roas,
		BreakevenROAS:     breakevenROAS,
		ACOS:              acos,
		MaxSafeACOS:       maxSafeACOS,
		CPA:               cpa,
		MaxSafeCPA:        maxSafeCPA,
		SellingPrice:      math.Round(sellingPrice),
		FinalHPP:          math.Round(finalHPP),
		ContributionPct:   contribPct,
		AdvertisingProfit: adProfit,
		NetAdvertisingROI: netAdROI,
		AvailableStock:    availStock,
		ReservedStock:     reservedStock,
		IncomingStock:     incomingStock,
		StockCoverageDays: round2(stockCoverageDays),
		Metrics:           metrics,
		ExcludedMetrics:   excluded,
		Recommendations:   recs,
	}
}

func defaultChecklistForFunnel(f FunnelDiagnostic) []ReviewChecklistItem {
	items := []ReviewChecklistItem{}
	for i, r := range f.Recommendations {
		items = append(items, ReviewChecklistItem{
			ID:       fmt.Sprintf("chk-%d", i+1),
			Category: r.Stage,
			Label:    r.Action,
			Done:     false,
		})
	}
	items = append(items, ReviewChecklistItem{
		ID:       fmt.Sprintf("chk-%d", len(items)+1),
		Category: "RELAUNCH_GATE",
		Label:    fmt.Sprintf("Verifikasi stok siap jual di PROViO Sentrix mencukupi dan target ROAS >= %.2fx sebelum aktivasi ulang.", f.BreakevenROAS),
		Done:     false,
	})
	return items
}

func (m *Module) loadCampaignFunnel(ctx context.Context, merchantID, campaignID string, periodDays int) FunnelDiagnostic {
	if periodDays <= 0 || periodDays > 180 {
		periodDays = 30
	}
	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	to := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -(periodDays - 1))
	periodLabel := fmt.Sprintf("%s s/d %s (%dH)", from.Format("2006-01-02"), to.Format("2006-01-02"), periodDays)

	var (
		extCampID                     int64
		channelAccountID, mappingStat string
		productID, variantID          string
		impr, clicks                  int64
		spend, rev                    float64
		orders, unitsSold             int
		sellPrice, hpp                float64
		availStock, resStock, incStk  int
	)
	_ = m.pool.QueryRow(ctx, `
		SELECT
			c.external_campaign_id,
			c.channel_account_id::text,
			c.mapping_status,
			COALESCE(c.product_id::text, ''),
			COALESCE(c.primary_variant_id::text, ''),
			COALESCE(pv.selling_price, 0)::float8,
			COALESCE(pv.cost_price, 0)::float8
		FROM growth.ads_campaigns c
		LEFT JOIN inventory.product_variants pv ON pv.id = c.primary_variant_id AND pv.merchant_id = c.merchant_id
		WHERE c.merchant_id = $1 AND c.id = $2::uuid`,
		merchantID, campaignID,
	).Scan(&extCampID, &channelAccountID, &mappingStat, &productID, &variantID, &sellPrice, &hpp)

	if channelAccountID != "" && extCampID > 0 {
		_ = m.pool.QueryRow(ctx, `
			SELECT
				COALESCE(SUM(impressions), 0)::bigint,
				COALESCE(SUM(clicks), 0)::bigint,
				COALESCE(SUM(expense), 0)::float8,
				COALESCE(SUM(broad_gmv), 0)::float8,
				COALESCE(SUM(broad_orders), 0)::int,
				COALESCE(SUM(broad_items_sold), 0)::int
			FROM insight.shopee_ads_campaign_daily
			WHERE merchant_id = $1
			  AND channel_account_id = $2::uuid
			  AND campaign_id = $3
			  AND date >= $4::date AND date <= $5::date`,
			merchantID, channelAccountID, extCampID, from.Format("2006-01-02"), to.Format("2006-01-02"),
		).Scan(&impr, &clicks, &spend, &rev, &orders, &unitsSold)
	}

	mapped := mappingStat == "MAPPED" && (variantID != "" || productID != "")
	var coverageDays float64
	if variantID != "" {
		_ = m.pool.QueryRow(ctx, `
			SELECT
				COALESCE(SUM(GREATEST(on_hand - reserved - damaged - locked, 0)), 0)::int,
				COALESCE(SUM(reserved), 0)::int
			FROM inventory.inventory_balances
			WHERE merchant_id = $1 AND variant_id = $2::uuid`,
			merchantID, variantID).Scan(&availStock, &resStock)
		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(GREATEST(poi.qty_ordered - poi.qty_received, 0)), 0)::int
			FROM procure.purchase_order_items poi
			JOIN procure.purchase_orders po ON po.id = poi.purchase_order_id AND po.merchant_id = poi.merchant_id
			WHERE poi.merchant_id = $1 AND poi.variant_id = $2::uuid
			  AND po.status IN ('APPROVED', 'ORDERED', 'PARTIALLY_RECEIVED')`,
			merchantID, variantID).Scan(&incStk)
		var units30d int
		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(oi.quantity), 0)::int
			FROM inventory.order_items oi
			JOIN inventory.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			WHERE oi.merchant_id = $1 AND oi.variant_id = $2::uuid
			  AND o.created_at >= now() - interval '30 days'
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')`,
			merchantID, variantID).Scan(&units30d)
		vel := float64(units30d) / 30.0
		if vel > 0 {
			coverageDays = float64(availStock) / vel
		} else if availStock > 0 {
			coverageDays = 90
		}
	}

	return buildFunnelDiagnostic(
		periodDays, periodLabel, impr, clicks, spend, rev, orders, unitsSold,
		sellPrice, hpp, 10.5, availStock, resStock, incStk, coverageDays, mapped,
	)
}

// ensurePauseReviewTask creates (or links execution_job_id to) a Campaign Review Task
// whenever a PAUSE_CAMPAIGN recommendation is approved.
func (m *Module) ensurePauseReviewTask(ctx context.Context, merchantID, approvalID, executionJobID, actorID string) error {
	appr, err := m.GetApproval(ctx, merchantID, approvalID)
	if err != nil {
		return err
	}
	rec := appr.Recommendation
	if rec.RecommendationType != RecPauseCampaign {
		return nil
	}

	funnel := m.loadCampaignFunnel(ctx, merchantID, rec.CampaignID, 30)
	checklist := defaultChecklistForFunnel(funnel)
	chkJSON, _ := json.Marshal(checklist)
	funJSON, _ := json.Marshal(funnel)

	relaunchBudget := shopeeMinAPIDailyBudgetIDR
	if rec.CurrentDailyBudget > shopeeMinAPIDailyBudgetIDR {
		relaunchBudget = math.Max(shopeeMinAPIDailyBudgetIDR, math.Round((rec.CurrentDailyBudget*0.8)/5000.0)*5000)
	}
	var curCampRoas float64
	_ = m.pool.QueryRow(ctx, `SELECT COALESCE(target_roas, 0)::float8 FROM growth.ads_campaigns WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, rec.CampaignID).Scan(&curCampRoas)
	relaunchRoas := curCampRoas
	if relaunchRoas <= 0 {
		relaunchRoas = math.Round(math.Max(funnel.BreakevenROAS*1.25, 4.0)*10) / 10
		if relaunchRoas > 30 {
			relaunchRoas = 6.0
		}
	}
	title := fmt.Sprintf("Review & Perbaikan Funnel: %s", rec.CampaignName)
	pauseReason := strings.TrimSpace(rec.BusinessProblem)
	if strings.TrimSpace(rec.RootCause) != "" {
		if pauseReason != "" {
			pauseReason += " — " + strings.TrimSpace(rec.RootCause)
		} else {
			pauseReason = strings.TrimSpace(rec.RootCause)
		}
	}
	if pauseReason == "" {
		pauseReason = funnel.ExecutiveSummary
	}

	var seq int
	_ = m.pool.QueryRow(ctx, `SELECT count(*) + 1 FROM growth.ads_campaign_review_tasks WHERE merchant_id = $1`, merchantID).Scan(&seq)
	taskCode := fmt.Sprintf("TSK-%s-%03d", time.Now().Format("060102"), seq)
	dueAt := time.Now().Add(48 * time.Hour)

	_, err = m.pool.Exec(ctx, `
		INSERT INTO growth.ads_campaign_review_tasks (
			task_code, merchant_id, seller_store_id, campaign_id,
			recommendation_id, approval_request_id, execution_job_id,
			product_id, variant_id, sku, title, pause_reason,
			bottleneck_stage, priority, status, checklist, funnel_snapshot,
			relaunch_daily_budget, relaunch_roas_target, due_at, created_by
		) VALUES (
			$1, $2, NULLIF($3,'')::uuid, $4::uuid,
			NULLIF($5,'')::uuid, $6::uuid, NULLIF($7,'')::uuid,
			NULLIF($8,'')::uuid, NULLIF($9,'')::uuid, NULLIF($10,''), $11, $12,
			$13, $14, 'OPEN', $15, $16,
			$17, $18, $19, NULLIF($20,'')::uuid
		)
		ON CONFLICT (approval_request_id) DO UPDATE SET
			execution_job_id = COALESCE(EXCLUDED.execution_job_id, growth.ads_campaign_review_tasks.execution_job_id),
			funnel_snapshot  = EXCLUDED.funnel_snapshot,
			updated_at       = now()`,
		taskCode, merchantID, rec.SellerStoreID, rec.CampaignID,
		rec.ID, appr.ID, executionJobID,
		rec.ProductID, rec.VariantID, rec.SKU, title, pauseReason,
		funnel.BottleneckStage, rec.Priority, chkJSON, funJSON,
		relaunchBudget, relaunchRoas, dueAt, actorID,
	)
	return err
}

// backfillPausedReviewTasks ensures any previously approved PAUSE_CAMPAIGN items
// (such as approvals completed before migration 0049) automatically appear in the Task List.
func (m *Module) backfillPausedReviewTasks(ctx context.Context, merchantID string) {
	rows, err := m.pool.Query(ctx, `
		SELECT
			ar.id::text,
			COALESCE((
				SELECT j.id::text FROM growth.ads_execution_jobs j
				WHERE j.approval_request_id = ar.id
				ORDER BY j.created_at DESC LIMIT 1
			), ''),
			COALESCE(ar.decided_by::text, '')
		FROM growth.ads_approval_requests ar
		JOIN growth.ads_recommendations r ON r.id = ar.recommendation_id
		LEFT JOIN growth.ads_campaign_review_tasks t ON t.approval_request_id = ar.id
		WHERE ar.merchant_id = $1
		  AND ar.status = 'APPROVED'
		  AND r.recommendation_type = 'PAUSE_CAMPAIGN'
		  AND t.id IS NULL`, merchantID)
	if err != nil {
		return
	}
	type pending struct{ apprID, jobID, actorID string }
	var list []pending
	for rows.Next() {
		var p pending
		if rows.Scan(&p.apprID, &p.jobID, &p.actorID) == nil {
			list = append(list, p)
		}
	}
	rows.Close()
	for _, p := range list {
		_ = m.ensurePauseReviewTask(ctx, merchantID, p.apprID, p.jobID, p.actorID)
	}
}

// ListReviewTasks returns the Campaign Review & Recovery queue plus store-wide aggregate Marketing Funnel.
func (m *Module) ListReviewTasks(ctx context.Context, merchantID, storeFilter, statusFilter string, periodDays int) (ReviewTasksOverview, error) {
	if periodDays <= 0 || periodDays > 180 {
		periodDays = 30
	}
	m.backfillPausedReviewTasks(ctx, merchantID)

	storeUUID, _ := m.resolveStoreUUID(ctx, merchantID, storeFilter)

	var out ReviewTasksOverview
	_ = m.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE t.status = 'OPEN')::int,
			COUNT(*) FILTER (WHERE t.status IN ('IN_REVIEW', 'ACTION_IN_PROGRESS'))::int,
			COUNT(*) FILTER (WHERE t.status = 'READY_TO_RELAUNCH')::int,
			COUNT(*) FILTER (WHERE t.status = 'RELAUNCHED')::int,
			COUNT(*) FILTER (WHERE t.status = 'ARCHIVED')::int,
			COALESCE(SUM(c.daily_budget) FILTER (WHERE t.status IN ('OPEN', 'IN_REVIEW', 'ACTION_IN_PROGRESS', 'READY_TO_RELAUNCH', 'ARCHIVED')), 0)::float8
		FROM growth.ads_campaign_review_tasks t
		JOIN growth.ads_campaigns c ON c.id = t.campaign_id
		WHERE t.merchant_id = $1
		  AND ($2 = '' OR t.seller_store_id = NULLIF($2,'')::uuid)`,
		merchantID, storeUUID,
	).Scan(&out.OpenCount, &out.InProgressCount, &out.ReadyToRelaunchCount, &out.RelaunchedCount, &out.ArchivedCount, &out.SavedDailyBurn)

	// Store-wide Aggregate Marketing Funnel across Shopee Ads campaigns in selected period
	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	to := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -(periodDays - 1))
	periodLabel := fmt.Sprintf("%s s/d %s (%dH)", from.Format("2006-01-02"), to.Format("2006-01-02"), periodDays)

	var aggImpr, aggClicks int64
	var aggSpend, aggRev, avgPrice, avgHPP float64
	var aggOrders, aggUnits, aggAvail, aggRes int
	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(d.impressions), 0)::bigint,
			COALESCE(SUM(d.clicks), 0)::bigint,
			COALESCE(SUM(d.expense), 0)::float8,
			COALESCE(SUM(d.broad_gmv), 0)::float8,
			COALESCE(SUM(d.broad_orders), 0)::int,
			COALESCE(SUM(d.broad_items_sold), 0)::int
		FROM insight.shopee_ads_campaign_daily d
		JOIN inventory.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND d.date >= $2::date AND d.date <= $3::date
		  AND ($4 = '' OR ca.seller_store_id = NULLIF($4,'')::uuid)`,
		merchantID, from.Format("2006-01-02"), to.Format("2006-01-02"), storeUUID,
	).Scan(&aggImpr, &aggClicks, &aggSpend, &aggRev, &aggOrders, &aggUnits)

	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(AVG(pv.selling_price) FILTER (WHERE pv.selling_price > 0), 145000)::float8,
			COALESCE(AVG(pv.cost_price) FILTER (WHERE pv.cost_price > 0), 88000)::float8
		FROM growth.ads_campaigns c
		JOIN inventory.product_variants pv ON pv.id = c.primary_variant_id AND pv.merchant_id = c.merchant_id
		WHERE c.merchant_id = $1
		  AND ($2 = '' OR c.seller_store_id = NULLIF($2,'')::uuid)`,
		merchantID, storeUUID).Scan(&avgPrice, &avgHPP)

	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(GREATEST(on_hand - reserved - damaged - locked, 0)), 0)::int,
			COALESCE(SUM(reserved), 0)::int
		FROM inventory.inventory_balances
		WHERE merchant_id = $1`, merchantID).Scan(&aggAvail, &aggRes)

	out.AggregateFunnel = buildFunnelDiagnostic(
		periodDays, periodLabel, aggImpr, aggClicks, aggSpend, aggRev, aggOrders, aggUnits,
		avgPrice, avgHPP, 10.5, aggAvail, aggRes, 0, 30, true,
	)

	stFilter := strings.ToUpper(strings.TrimSpace(statusFilter))
	if stFilter == "ALL" {
		stFilter = ""
	}
	rows, err := m.pool.Query(ctx, `
		SELECT
			t.id::text,
			t.task_code,
			t.merchant_id::text,
			COALESCE(t.seller_store_id::text, ''),
			COALESCE(ss.store_name, 'Semua Store'),
			t.campaign_id::text,
			c.external_campaign_id,
			c.campaign_name,
			c.status,
			c.daily_budget::float8,
			COALESCE(c.target_roas, 0)::float8,
			COALESCE(t.recommendation_id::text, ''),
			COALESCE(r.recommendation_code, ''),
			COALESCE(t.approval_request_id::text, ''),
			COALESCE(t.execution_job_id::text, ''),
			COALESCE(t.product_id::text, ''),
			COALESCE(t.variant_id::text, ''),
			COALESCE(t.sku, c.sku, ''),
			COALESCE(p.name, ''),
			t.title,
			t.pause_reason,
			t.bottleneck_stage,
			t.priority,
			t.status,
			COALESCE(t.assigned_to::text, ''),
			COALESCE(au.email, ''),
			t.review_notes,
			t.resolution_action,
			t.checklist,
			GREATEST(t.relaunch_daily_budget, 100000)::float8,
			COALESCE(t.relaunch_roas_target, COALESCE(c.target_roas, 0))::float8,
			t.due_at,
			COALESCE(ru.email, ''),
			t.resolved_at,
			t.created_at,
			t.updated_at
		FROM growth.ads_campaign_review_tasks t
		JOIN growth.ads_campaigns c ON c.id = t.campaign_id
		LEFT JOIN growth.ads_recommendations r ON r.id = t.recommendation_id
		LEFT JOIN inventory.seller_stores ss ON ss.id = t.seller_store_id AND ss.seller_id = t.merchant_id
		LEFT JOIN inventory.products p ON p.id = COALESCE(t.product_id, c.product_id) AND p.merchant_id = t.merchant_id
		LEFT JOIN identity.users au ON au.id = t.assigned_to
		LEFT JOIN identity.users ru ON ru.id = t.resolved_by
		WHERE t.merchant_id = $1
		  AND ($2 = '' OR t.seller_store_id = NULLIF($2,'')::uuid)
		  AND ($3 = '' OR t.status = $3)
		ORDER BY
			CASE t.status
				WHEN 'OPEN' THEN 1
				WHEN 'IN_REVIEW' THEN 2
				WHEN 'ACTION_IN_PROGRESS' THEN 3
				WHEN 'READY_TO_RELAUNCH' THEN 4
				WHEN 'RELAUNCHED' THEN 5
				ELSE 6
			END,
			t.created_at DESC`,
		merchantID, storeUUID, stFilter,
	)
	if err != nil {
		return out, fmt.Errorf("list review tasks: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var it CampaignReviewTask
		var chkB []byte
		if err := rows.Scan(
			&it.ID, &it.TaskCode, &it.MerchantID, &it.SellerStoreID, &it.StoreName,
			&it.CampaignID, &it.ExternalCampaignID, &it.CampaignName, &it.CampaignStatus, &it.CurrentDailyBudget, &it.CurrentTargetROAS,
			&it.RecommendationID, &it.RecommendationCode, &it.ApprovalRequestID, &it.ExecutionJobID,
			&it.ProductID, &it.VariantID, &it.SKU, &it.ProductName,
			&it.Title, &it.PauseReason, &it.BottleneckStage, &it.Priority, &it.Status,
			&it.AssignedTo, &it.AssignedEmail, &it.ReviewNotes, &it.ResolutionAction, &chkB,
			&it.RelaunchDailyBudget, &it.RelaunchRoasTarget, &it.DueAt, &it.ResolvedByEmail, &it.ResolvedAt,
			&it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return out, err
		}
		_ = json.Unmarshal(chkB, &it.Checklist)
		it.Funnel = m.loadCampaignFunnel(ctx, merchantID, it.CampaignID, periodDays)
		if it.RelaunchRoasTarget <= 0 && it.CurrentTargetROAS > 0 {
			it.RelaunchRoasTarget = it.CurrentTargetROAS
		} else if it.RelaunchRoasTarget <= 0 && it.Funnel.BreakevenROAS > 0 && it.Funnel.BreakevenROAS < 30 {
			it.RelaunchRoasTarget = math.Round(math.Max(it.Funnel.BreakevenROAS*1.25, 4.0)*10) / 10
		}
		if it.Funnel.BottleneckStage != "" {
			it.BottleneckStage = it.Funnel.BottleneckStage
		}
		if len(it.Checklist) == 0 {
			it.Checklist = defaultChecklistForFunnel(it.Funnel)
		}
		out.Tasks = append(out.Tasks, it)
	}
	if out.Tasks == nil {
		out.Tasks = []CampaignReviewTask{}
	}
	return out, rows.Err()
}

func (m *Module) GetReviewTask(ctx context.Context, merchantID, taskID string, periodDays int) (CampaignReviewTask, error) {
	ov, err := m.ListReviewTasks(ctx, merchantID, "", "ALL", periodDays)
	if err != nil {
		return CampaignReviewTask{}, err
	}
	for _, t := range ov.Tasks {
		if t.ID == taskID {
			return t, nil
		}
	}
	return CampaignReviewTask{}, ErrNotFound
}

// UpdateReviewTask saves review status, action notes, checklist completion & target relaunch budget.
func (m *Module) UpdateReviewTask(ctx context.Context, merchantID, taskID, actorID string, in UpdateReviewTaskInput) (CampaignReviewTask, error) {
	cur, err := m.GetReviewTask(ctx, merchantID, taskID, 30)
	if err != nil {
		return CampaignReviewTask{}, err
	}
	st := strings.ToUpper(strings.TrimSpace(in.Status))
	if st == "" {
		st = cur.Status
	}
	validSt := map[string]bool{
		"OPEN": true, "IN_REVIEW": true, "ACTION_IN_PROGRESS": true,
		"READY_TO_RELAUNCH": true, "RELAUNCHED": true, "ARCHIVED": true,
	}
	if !validSt[st] {
		return CampaignReviewTask{}, fmt.Errorf("%w: status task %s tidak valid", ErrInvalidInput, st)
	}
	prio := strings.ToUpper(strings.TrimSpace(in.Priority))
	if prio != "CRITICAL" && prio != "HIGH" && prio != "MEDIUM" && prio != "LOW" {
		prio = cur.Priority
	}
	chk := in.Checklist
	if chk == nil {
		chk = cur.Checklist
	}
	chkJSON, _ := json.Marshal(chk)
	budget := in.RelaunchDailyBudget
	if budget <= 0 {
		budget = cur.RelaunchDailyBudget
	}
	if budget < shopeeMinAPIDailyBudgetIDR {
		return CampaignReviewTask{}, fmt.Errorf("%w: Modal Harian Relaunch minimum Rp100.000", ErrInvalidInput)
	}
	roasTarget := cur.RelaunchRoasTarget
	if in.RelaunchRoasTarget != nil {
		if *in.RelaunchRoasTarget < 0 || *in.RelaunchRoasTarget > 100 {
			return CampaignReviewTask{}, fmt.Errorf("%w: Target ROAS harus antara 0 (Auto) hingga 100x", ErrInvalidInput)
		}
		roasTarget = round2(*in.RelaunchRoasTarget)
	}

	var resolvedAt any
	var resolvedBy string
	if st == "ARCHIVED" || st == "RELAUNCHED" {
		now := time.Now().UTC()
		resolvedAt = now
		resolvedBy = actorID
	}

	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE growth.ads_campaign_review_tasks
			SET status = $3,
			    priority = $4,
			    review_notes = $5,
			    resolution_action = $6,
			    checklist = $7,
			    relaunch_daily_budget = $8,
			    relaunch_roas_target = $9,
			    assigned_to = COALESCE(assigned_to, NULLIF($10,'')::uuid),
			    resolved_by = COALESCE(NULLIF($11,'')::uuid, resolved_by),
			    resolved_at = COALESCE($12, resolved_at),
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, taskID, st, prio, strings.TrimSpace(in.ReviewNotes),
			strings.TrimSpace(in.ResolutionAction), chkJSON, budget, roasTarget, actorID, resolvedBy, resolvedAt,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, cur.SellerStoreID, actorID, "USER",
			"REVIEW_TASK_UPDATED", "ads_campaign_review_task", taskID,
			map[string]any{"status": cur.Status, "priority": cur.Priority},
			map[string]any{"status": st, "priority": prio, "resolution_action": in.ResolutionAction},
			[]string{SourceInsight, SourceProcure, SourceSentrix})
	})
	if err != nil {
		return CampaignReviewTask{}, err
	}
	return m.GetReviewTask(ctx, merchantID, taskID, 30)
}

// RelaunchFromReviewTask validates stock readiness & minimum Rp100.000 budget, then resumes the
// paused Shopee campaign via Shopee Open API v2 (`resume` + `change_budget` + `change_roas_target`).
func (m *Module) RelaunchFromReviewTask(
	ctx context.Context,
	merchantID, taskID, actorID, actorEmail string,
	dailyBudget float64,
	roasTarget *float64,
	note string,
) (CampaignReviewTask, error) {
	task, err := m.GetReviewTask(ctx, merchantID, taskID, 30)
	if err != nil {
		return CampaignReviewTask{}, err
	}
	if dailyBudget <= 0 {
		dailyBudget = task.RelaunchDailyBudget
	}
	if dailyBudget < shopeeMinAPIDailyBudgetIDR {
		return CampaignReviewTask{}, fmt.Errorf("%w: Modal Harian Relaunch minimum Rp100.000 sesuai ketentuan Shopee Open API v2", ErrInvalidInput)
	}
	appliedRoas := task.RelaunchRoasTarget
	if roasTarget != nil {
		if *roasTarget < 0 || *roasTarget > 100 {
			return CampaignReviewTask{}, fmt.Errorf("%w: Target ROAS harus antara 0 (Auto ROAS) hingga 100x", ErrInvalidInput)
		}
		appliedRoas = round2(*roasTarget)
	}

	policy, _ := m.GetPolicy(ctx, merchantID)
	if policy.BlockOnZeroAvailableStock && task.VariantID != "" && task.Funnel.AvailableStock <= 0 {
		return CampaignReviewTask{}, fmt.Errorf("%w: relaunch diblokir karena Available Stock di PROViO Sentrix masih 0 pcs", ErrInvalidInput)
	}

	var channelAccountID, adType string
	_ = m.pool.QueryRow(ctx, `
		SELECT c.channel_account_id::text, COALESCE(c.ad_type, 'manual')
		FROM growth.ads_campaigns c
		WHERE c.merchant_id = $1 AND c.id = $2::uuid`,
		merchantID, task.CampaignID).Scan(&channelAccountID, &adType)

	if m.shopeeAds == nil || m.shopeeAds.provider == nil || channelAccountID == "" {
		return CampaignReviewTask{}, errors.New("provider live Shopee Ads tidak tersedia")
	}

	refID := fmt.Sprintf("relaunch-%s-%d", task.ID[:8], time.Now().Unix())
	mutRes, mutErr := m.shopeeAds.provider.MutateShopeeCampaign(
		ctx, merchantID, channelAccountID, task.ExternalCampaignID, adType, "resume", 0, refID,
	)
	if mutErr != nil && !strings.Contains(strings.ToLower(mutErr.Error()), "ongoing") {
		return CampaignReviewTask{}, fmt.Errorf("gagal mengaktifkan ulang di Shopee Open API v2: %w", mutErr)
	}
	if bRes, bErr := m.shopeeAds.provider.MutateShopeeCampaign(
		ctx, merchantID, channelAccountID, task.ExternalCampaignID, adType, "change_budget", dailyBudget, refID+"-b",
	); bErr == nil {
		mutRes = bRes
	} else {
		return CampaignReviewTask{}, fmt.Errorf("gagal mengatur Modal Harian di Shopee Open API v2: %w", bErr)
	}

	if roasTarget != nil || appliedRoas >= 0 {
		if rRes, rErr := m.shopeeAds.provider.SetShopeeCampaignRoasTarget(
			ctx, merchantID, channelAccountID, task.ExternalCampaignID, adType, appliedRoas, refID+"-roas",
		); rErr == nil {
			mutRes = rRes
			if rRes.VerifiedRoas > 0 || appliedRoas == 0 {
				appliedRoas = rRes.VerifiedRoas
			}
		}
	}

	verifiedStatus := mutRes.VerifiedStatus
	if verifiedStatus == "" {
		verifiedStatus = "ongoing"
	}

	roasLabel := "Auto ROAS"
	if appliedRoas > 0 {
		roasLabel = fmt.Sprintf("%.2fx", appliedRoas)
	}
	mergedNote := strings.TrimSpace(task.ReviewNotes)
	relaunchSummary := fmt.Sprintf("[Relaunch %s oleh %s · Modal %s · Target ROAS %s]",
		time.Now().Format("02 Jan 15:04"), nonEmptyEmail(actorEmail), formatIDR(dailyBudget), roasLabel)
	if strings.TrimSpace(note) != "" {
		relaunchSummary += ": " + strings.TrimSpace(note)
	}
	if mergedNote != "" {
		mergedNote += "\n" + relaunchSummary
	} else {
		mergedNote = relaunchSummary
	}

	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE growth.ads_campaigns
			SET status = $3,
			    daily_budget = $4,
			    target_roas = NULLIF($5, 0),
			    last_synced_at = now(),
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, task.CampaignID, verifiedStatus, dailyBudget, appliedRoas); err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `
			UPDATE insight.shopee_ads_campaigns
			SET status = $4,
			    daily_budget = $5,
			    roas_target = $6,
			    settings_synced = true,
			    updated_at = now()
			WHERE merchant_id = $1 AND channel_account_id = $2::uuid AND campaign_id = $3`,
			merchantID, channelAccountID, task.ExternalCampaignID, verifiedStatus, dailyBudget, appliedRoas)

		if _, err := tx.Exec(ctx, `
			UPDATE growth.ads_campaign_review_tasks
			SET status = 'RELAUNCHED',
			    resolution_action = 'RELAUNCHED_ON_SHOPEE',
			    review_notes = $3,
			    relaunch_daily_budget = $4,
			    relaunch_roas_target = $5,
			    resolved_by = NULLIF($6,'')::uuid,
			    resolved_at = now(),
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, taskID, mergedNote, dailyBudget, appliedRoas, actorID); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, task.SellerStoreID, actorID, "USER",
			"REVIEW_TASK_RELAUNCHED_SHOPEE", "ads_campaign_review_task", taskID,
			map[string]any{"status": task.Status, "campaign_status": task.CampaignStatus},
			map[string]any{"status": "RELAUNCHED", "campaign_status": verifiedStatus, "daily_budget": dailyBudget, "roas_target": appliedRoas, "request_id": mutRes.RequestID},
			[]string{SourceInsight, SourceProcure, SourceSentrix, SourceShopeeAds})
	})
	if err != nil {
		return CampaignReviewTask{}, err
	}
	return m.GetReviewTask(ctx, merchantID, taskID, 30)
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

func formatIntID(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if len(s) > rem {
			out = append(out, '.')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, '.')
		}
	}
	return string(out)
}

func formatSignedIDR(v float64) string {
	if v < 0 {
		return "-" + formatIDR(math.Abs(v))
	}
	if v > 0 {
		return "+" + formatIDR(v)
	}
	return "Rp0"
}

func ternaryStr(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
