package growth

import (
	"context"
	"fmt"
	"math"
	"time"

	"PROVIO/api/internal/domain/settlement"
)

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
		bottleneckLabel = "Kesiapan Stok Gudang (Out of Stock di PROViO Inventory)"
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
			Role:           "Stok siap jual aktual di gudang (PROViO Inventory, tanpa menghitung stok incoming PO) untuk kesiapan relaunch",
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
			Reason: "Dihapus dari perhitungan stok siap iklan sesuai kebijakan PROViO Inventory; stok yang masih dalam perjalanan supplier belum bisa memenuhi pesanan pelanggan.",
		},
	}

	var recs []FunnelActionRecommendation
	if mapped && availStock <= 0 {
		recs = append(recs, FunnelActionRecommendation{
			Priority:       "CRITICAL",
			Stage:          "INVENTORY_READINESS",
			OwnerModule:    SourcePROVIO,
			Issue:          "Available Stock = 0 pcs di gudang PROViO Inventory.",
			Action:         "Pertahankan status Paused hingga penerimaan barang (Goods Receipt) terkonfirmasi menjadi stok siap jual di PROViO Inventory.",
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
		Label:    fmt.Sprintf("Verifikasi stok siap jual di PROViO Inventory mencukupi dan target ROAS >= %.2fx sebelum aktivasi ulang.", f.BreakevenROAS),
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
			FROM insight.ads_campaign_daily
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
			FROM commerce.order_items oi
			JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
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
