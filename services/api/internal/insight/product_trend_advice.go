package insight

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"PROVIO/api/internal/domain/settlement"
)

var classWords = map[string]string{
	ClassHot: "Naik cepat", ClassGrowing: "Naik", ClassStable: "Stabil", ClassSeasonal: "Sedang musimnya",
}

func fmtCount(v float64) string { return fmt.Sprintf("%.0f", v) }

func formatRupiah(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += "."
		}
		out += string(c)
	}
	if neg {
		return "-Rp" + out
	}
	return "Rp" + out
}

// trafficChange compares ad impressions per available day and ad conversion with the previous window (in %).
func trafficChange(cur, prev windowSum) (traffic, conv *float64) {
	if ca, pa := cur.availableDays(), prev.availableDays(); ca > 0 && pa > 0 && prev.impressions >= 500 {
		v := (cur.impressions/float64(ca))/(prev.impressions/float64(pa))*100 - 100
		traffic = &v
	}
	if cur.clicks >= 30 && prev.clicks >= 30 && prev.adOrders > 0 {
		v := (cur.adOrders/cur.clicks)/(prev.adOrders/prev.clicks)*100 - 100
		conv = &v
	}
	return
}

func availabilityScore(av *TrendAvailability, cover *float64, demand string) (float64, bool) {
	switch {
	case av.Status == AvailUnknown:
		return 0, false
	case av.Status == AvailOut && av.DemandInStock != nil:
		return 35, true // sales lost while empty, but demand is there
	case av.Status == AvailOut:
		return 20, true
	case demand == ClassDormant || demand == ClassDead:
		return 10, true // money in goods nobody buys
	case av.Status == AvailLow || av.Status == AvailPartial:
		return 55, true
	case cover == nil:
		return 40, true
	case *cover <= 60:
		return 100, true
	case *cover <= trendOverstock:
		return 75, true
	case *cover <= 180:
		return 40, true
	default:
		return 20, true
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func trendWord(v *float64, up, down float64, a, b, c string) string {
	switch {
	case v == nil:
		return ""
	case *v >= up:
		return a
	case *v <= down:
		return c
	default:
		return b
	}
}

func marginLabel(m *float64) string {
	switch {
	case m == nil:
		return ""
	case *m < 0:
		return "Rugi"
	case *m < 10:
		return "Tipis"
	case *m < 25:
		return "Sehat"
	default:
		return "Tinggi"
	}
}

func velocityPercentile(v float64, sorted []float64) float64 {
	if len(sorted) == 0 || v <= 0 {
		return 0
	}
	i := sort.SearchFloat64s(sorted, v)
	return float64(i+1) / float64(len(sorted)) * 100
}

func velocityLabel(v float64, sorted []float64) string {
	switch pct := velocityPercentile(v, sorted); {
	case v <= 0:
		return "Tidak terjual"
	case pct >= 80:
		return "Cepat"
	case pct >= 40:
		return "Sedang"
	default:
		return "Lambat"
	}
}

func seasonalityIndex(r *trendRaw, to time.Time) (float64, bool) {
	var total, thisMonth float64
	months := map[string]float64{}
	for d, x := range r.days {
		if len(d) >= 7 {
			months[d[:7]] += x.units
			total += x.units
		}
	}
	if len(months) < 12 || total == 0 {
		return 0, false
	}
	thisMonth = months[to.Format("2006-01")]
	return thisMonth / (total / float64(len(months))), true
}

// forecast projects daily demand: recent days weigh more, the momentum bends it, capped.
func forecast(r *trendRaw, velocity float64, momentum *float64, cur windowSum, margin *float64, to time.Time) TrendForecast {
	// The latest 14 days the product could be bought: empty shelves are not low demand.
	recent, seen := 0.0, 0.0
	for i := 0; i < 60 && seen < 14; i++ {
		d := to.AddDate(0, 0, -i)
		k := d.Format("2006-01-02")
		u := 0.0
		if x := r.days[k]; x != nil {
			u = r.trendUnits(x.units)
		}
		in, _, unknown := r.shares(d, k, u)
		if in+unknown < 0.3 {
			continue
		}
		recent += u
		seen += in + unknown
	}
	base := velocity
	if seen > 0 && r.stock > 0 {
		base = 0.6*recent/seen + 0.4*velocity
	}
	m := 0.0
	if momentum != nil {
		m = *momentum / 100
	}
	horizon := func(days int) float64 {
		f := clamp(1+m*float64(days)/7/2, 0.3, 2)
		return math.Round(base*float64(days)*f*10) / 10
	}
	f := TrendForecast{Units7: horizon(7), Units30: horizon(30), Units90: horizon(90),
		Method: "Rata-rata harian pada hari stok tersedia (14 hari terakhir 60%, periode 40%), disesuaikan dengan arah permintaan, dibatasi 0,3–2 kali."}
	price := 0.0
	if cur.units > 0 {
		price = cur.revenue / cur.units
	}
	if r.spikes > 0 {
		f.Method += " Pesanan besar sekali waktu tidak ikut diproyeksikan."
	}
	f.Revenue30 = math.Round(f.Units30 * price)
	if margin != nil {
		f.Profit30 = ptr(math.Round(f.Revenue30 * *margin / 100))
	}
	need := horizon(trendLeadDays+30) + base*trendSafetyDays
	f.RecommendStock = int(math.Max(0, math.Ceil(need-float64(r.stock))))
	if dead := float64(r.stock) - f.Units90; r.stock > 0 && dead > 0 {
		f.DeadStockUnits = int(math.Floor(dead))
		if r.unitCost > 0 {
			f.DeadStockValue = ptr(math.Round(float64(f.DeadStockUnits) * r.unitCost))
		}
	}
	return f
}

func trendConfidence(cur windowSum, days, period int, costKnown, adsKnown, comparable bool) (int, string) {
	c := math.Min(cur.orders/30, 1)*40 + math.Min(float64(days)/float64(period), 1)*25
	var missing []string
	if costKnown {
		c += 15
	} else {
		missing = append(missing, "HPP belum lengkap")
	}
	if comparable {
		c += 10
	} else {
		missing = append(missing, "periode pembanding kurang")
	}
	if adsKnown {
		c += 10
	} else {
		missing = append(missing, "tanpa data iklan")
	}
	note := fmt.Sprintf("%d pesanan dalam %d hari data", int(cur.orders), days)
	if cur.orders < 10 {
		missing = append(missing, "pesanan sedikit")
	}
	if cur.trend < cur.units*0.7 {
		c = math.Max(0, c-10)
		missing = append(missing, "sebagian besar unit dari pesanan besar sekali waktu")
	}
	if len(missing) > 0 {
		note += "; " + joinComma(missing)
	}
	return int(math.Round(c)), note
}

func joinComma(xs []string) string {
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += ", "
		}
		out += x
	}
	return out
}

func pct(v *float64) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf("%+.1f%%", *v)
}

func recommend(p TrendProduct, margin, conv *float64, medianConv float64, cover, cpcChange, priceTrend *float64, cur windowSum, trafficDrop, convDrop *float64) (TrendRecommendation, *TrendRecovery) {
	mt := p.Metrics
	av := p.Availability
	ind := []TrendIndicator{
		{Name: "Ketersediaan stok", Value: availabilityText(av), Positive: av.Status == AvailIn},
		{Name: "Permintaan saat stok ada", Value: demandText(av.DemandInStock), Positive: av.DemandInStock != nil && *av.DemandInStock > 0},
		{Name: "Arah permintaan / minggu", Value: pct(mt.DemandMomentum.Value), Positive: mt.DemandMomentum.Value != nil && *mt.DemandMomentum.Value > 0},
	}
	if mt.SalesGrowth.Value != nil {
		ind = append(ind, TrendIndicator{Name: "Pertumbuhan penjualan", Value: pct(mt.SalesGrowth.Value), Positive: *mt.SalesGrowth.Value > 0})
	}
	if margin != nil {
		ind = append(ind, TrendIndicator{Name: "Margin bersih", Value: fmt.Sprintf("%.1f%%", *margin), Positive: *margin >= 10})
	} else {
		ind = append(ind, TrendIndicator{Name: "Margin bersih", Value: "HPP belum lengkap"})
	}
	if conv != nil {
		ind = append(ind, TrendIndicator{Name: "Konversi iklan", Value: fmt.Sprintf("%.1f%%", *conv), Positive: medianConv > 0 && *conv >= medianConv})
	}
	if cpcChange != nil {
		ind = append(ind, TrendIndicator{Name: "Biaya per klik", Value: pct(cpcChange), Positive: *cpcChange < 0})
	}
	if av.LostRevenue > 0 {
		ind = append(ind, TrendIndicator{Name: "Penjualan hilang (stok habis)", Value: formatRupiah(av.LostRevenue)})
	}
	roas := 0.0
	if cur.spend > 0 {
		roas = cur.revenue / cur.spend
	}
	breakEven := 0.0
	if margin != nil && cur.revenue > 0 {
		before := *margin/100 + settlement.AdsCost(cur.spend)/cur.revenue
		if before > 0 {
			breakEven = settlement.AdsCost(1) / before
		}
	}
	growing := p.DemandStatus == ClassHot || p.DemandStatus == ClassGrowing
	enough := cur.orders >= 5 || (av.DemandInStock != nil && *av.DemandInStock >= 0.2)
	rec := TrendRecommendation{Indicators: ind, Confidence: p.Confidence}
	var recovery *TrendRecovery
	set := func(action, reason string) { rec.Action, rec.Reason = action, reason }
	recover := func(action, reason string) { recovery = &TrendRecovery{Action: action, Reason: reason} }

	// Why a product with stock does not sell: exposure, listing or price.
	diagnose := func() {
		switch {
		case cur.impressions == 0:
			recover(RecAds, "Belum ada data tayangan karena produk tidak diiklankan. Coba iklan dengan anggaran kecil untuk mengukur minat pembeli.")
		case trafficDrop != nil && *trafficDrop <= -25:
			recover(RecAds, fmt.Sprintf("Tayangan per hari turun %.0f%%. Periksa anggaran, bid, dan kata kunci iklan.", -*trafficDrop))
		case cur.impressions > 0 && cur.clicks/cur.impressions < 0.01:
			recover(RecListing, fmt.Sprintf("Banyak dilihat (%.0f tayangan) tetapi jarang diklik. Perbaiki foto utama dan judul.", cur.impressions))
		case priceTrend != nil && *priceTrend >= 5:
			recover(RecPrice, fmt.Sprintf("Harga jual naik %.0f%% sejak periode sebelumnya. Tinjau harga terhadap pesaing.", *priceTrend))
		case (convDrop != nil && *convDrop <= -25) || (conv != nil && medianConv > 0 && *conv < medianConv*0.7):
			recover(RecListing, "Diklik tetapi jarang dibeli. Periksa harga, deskripsi, ulasan, dan variasi.")
		default:
			recover(RecPrice, "Bandingkan harga dan penawaran dengan produk sejenis di marketplace.")
		}
	}

	switch {
	case p.Class == ClassDiscontinued:
		set(ActStop, "Produk sudah tidak dijual. "+p.ClassReason)
		if p.Stock > 0 {
			recover(RecClearance, fmt.Sprintf("Masih ada %d unit di gudang: habiskan dengan promo atau bundling.", p.Stock))
		}
	case p.Class == ClassOutOfStock && av.DemandInStock != nil && *av.DemandInStock < 0.2:
		set(ActMaintain, fmt.Sprintf("Stok habis dengan permintaan rendah (%.2f unit/hari saat stok ada). Isi ulang hanya bila produk ini tetap ingin dijual.", *av.DemandInStock))
		recover(RecRestock, fmt.Sprintf("Bila tetap dijual, cukup isi %d unit.", av.Replenish))
	case p.Class == ClassOutOfStock && av.DemandInStock != nil && (margin == nil || *margin >= 0):
		set(ActBuyMore, fmt.Sprintf("Stok habis padahal permintaannya %.2f unit/hari. Isi ulang sekitar %d unit.", *av.DemandInStock, av.Replenish))
		recover(RecRestock, fmt.Sprintf("Pesan %d unit untuk 14 hari pengiriman + 30 hari penjualan + 7 hari cadangan.", av.Replenish))
	case p.Class == ClassOutOfStock && av.DemandInStock != nil:
		set(ActOptimize, fmt.Sprintf("Stok habis, tetapi setiap penjualan rugi (margin %.1f%%). Perbaiki harga atau HPP sebelum mengisi ulang.", *margin))
		recover(RecPrice, "Naikkan harga atau turunkan HPP sampai margin positif, baru isi ulang stok.")
	case p.Class == ClassOutOfStock:
		set(ActMaintain, "Stok habis dan permintaannya belum terukur. Isi sedikit untuk menguji pasar, atau biarkan.")
	case p.Class == ClassLowStock && av.Status == AvailPartial && enough && (margin == nil || *margin >= 0):
		set(ActBuyMore, fmt.Sprintf("Varian yang dicari pembeli habis: %s. Isi ulang varian itu, bukan menambah varian yang masih ada.", outVariantNames(av.Variants)))
		recover(RecRestock, fmt.Sprintf("Pesan sekitar %d unit, dibagi per varian sesuai permintaannya (lihat tabel varian).", av.Replenish))
	case p.Class == ClassLowStock && enough && (margin == nil || *margin >= 10):
		set(ActBuyMore, fmt.Sprintf("Permintaan %s tetapi stok hanya cukup %s. Tambah sekitar %d unit sebelum habis.", strings.ToLower(classWords[p.DemandStatus]), coverText(cover), av.Replenish))
		recover(RecRestock, fmt.Sprintf("Pesan %d unit sekarang agar tidak kehabisan.", av.Replenish))
	case p.DemandStatus == ClassInsufficient:
		set(ActMaintain, "Data belum cukup untuk menilai produk ini. "+p.ClassReason)
	case p.DemandStatus == ClassSeasonalInactive:
		set(ActMaintain, "Sedang di luar musimnya. Jangan tambah stok sekarang; siapkan untuk musim berikutnya.")
		recover(RecSeasonal, "Aktifkan kembali iklan dan stok menjelang musimnya.")
	case p.DemandStatus == ClassDead:
		set(ActStop, p.ClassReason)
		if p.Stock > 0 {
			recover(RecClearance, fmt.Sprintf("Habiskan %d unit dengan diskon, bundling, atau voucher, lalu hentikan.", p.Stock))
		} else {
			recover(RecDiscontinue, "Nonaktifkan listing dan jangan beli lagi.")
		}
	case p.DemandStatus == ClassDormant:
		set(ActOptimize, p.ClassReason)
		diagnose()
	case p.DemandStatus == ClassDeclining && margin != nil && *margin < 0:
		set(ActStop, fmt.Sprintf("Permintaan turun saat stok tersedia dan setiap penjualan rugi (margin %.1f%%). Hentikan pembelian dan iklan.", *margin))
		if p.Stock > 0 {
			recover(RecClearance, fmt.Sprintf("Habiskan %d unit tersisa.", p.Stock))
		}
	case p.DemandStatus == ClassDeclining:
		set(ActReduce, p.ClassReason+" Kurangi pembelian berikutnya.")
		diagnose()
	case cover != nil && *cover > trendOverstock && !growing:
		set(ActReduce, fmt.Sprintf("Stok cukup untuk %.0f hari pada permintaan sekarang. Kurangi pembelian berikutnya.", *cover))
		if *cover > 180 {
			recover(RecClearance, "Stok sangat berlebih: pertimbangkan promo untuk membebaskan modal.")
		}
	case enough && growing && margin != nil && *margin >= 10 && cover != nil && *cover < trendLeadDays+trendSafetyDays:
		set(ActBuyMore, fmt.Sprintf("Permintaan naik dengan margin %.1f%%, stok cukup %s. Tambah sekitar %d unit.", *margin, coverText(cover), av.Replenish))
		recover(RecRestock, fmt.Sprintf("Pesan %d unit.", av.Replenish))
	case enough && (growing || p.DemandStatus == ClassStable || p.DemandStatus == ClassSeasonal) && margin != nil && *margin >= 15 && cover != nil && *cover >= trendLeadDays && (cur.spend == 0 || roas > breakEven*1.2):
		if cur.spend > 0 {
			set(ActScaleAds, fmt.Sprintf("Margin %.1f%% dan ROAS %.1fx di atas batas impas %.1fx, stok cukup. Iklan bisa ditambah bertahap.", *margin, roas, breakEven))
		} else {
			set(ActScaleAds, fmt.Sprintf("Margin %.1f%% dan stok cukup, tetapi belum diiklankan. Coba iklan dengan anggaran kecil.", *margin))
		}
	case margin == nil && cur.units > 0:
		set(ActOptimize, "Lengkapi HPP produk ini dulu: tanpa HPP, untung-ruginya tidak bisa dinilai.")
	case margin != nil && *margin < 5:
		set(ActOptimize, fmt.Sprintf("Margin hanya %.1f%%. Tinjau harga, biaya iklan, atau HPP.", *margin))
		recover(RecPrice, "Naikkan harga bertahap atau turunkan biaya iklan sampai margin di atas 10%.")
	case p.DemandStatus == ClassSaturated:
		set(ActOptimize, p.ClassReason+" Bedakan produk atau perbaiki listing.")
		if cpcChange != nil && *cpcChange >= 20 {
			recover(RecAds, fmt.Sprintf("Biaya per klik naik %.0f%%: pindahkan anggaran ke kata kunci yang lebih spesifik.", *cpcChange))
		} else {
			recover(RecListing, "Tonjolkan pembeda produk di foto dan judul, atau buat bundling.")
		}
	case conv != nil && medianConv > 0 && *conv < medianConv*0.7:
		set(ActOptimize, fmt.Sprintf("Konversi iklan %.1f%%, di bawah rata-rata toko %.1f%%.", *conv, medianConv))
		recover(RecListing, "Perbaiki foto, judul, dan deskripsi listing.")
	case !enough && cur.units > 0:
		set(ActMaintain, fmt.Sprintf("Baru %d pesanan di periode ini: terlalu sedikit untuk menambah stok atau iklan. Pantau dulu.", int(cur.orders)))
	default:
		set(ActMaintain, "Penjualan, margin, dan stok dalam kondisi wajar. Pertahankan.")
	}

	switch {
	case p.Confidence < 40 || (margin != nil && *margin < 0) || p.Class == ClassDead || p.Class == ClassOutOfStock:
		rec.Risk = "HIGH"
	case p.Confidence < 70 || p.Class == ClassDeclining || p.Class == ClassSaturated || p.Class == ClassLowStock || p.Class == ClassDormant:
		rec.Risk = "MEDIUM"
	default:
		rec.Risk = "LOW"
	}
	switch rec.Action {
	case ActBuyMore:
		rec.RiskNote = "Jika permintaan berbalik turun, stok tambahan bisa menumpuk. Beli bertahap."
	case ActScaleAds:
		rec.RiskNote = "Biaya per klik bisa naik saat anggaran ditambah. Pantau ROAS setiap minggu."
	case ActReduce:
		rec.RiskNote = "Terlalu sedikit stok bisa membuat penjualan hilang bila permintaan pulih."
	case ActStop:
		rec.RiskNote = "Pastikan produk benar-benar tersedia dan listing aktif sebelum menghentikannya."
	case ActOptimize:
		rec.RiskNote = "Perubahan harga atau listing butuh 1–2 minggu sebelum hasilnya terlihat."
	default:
		rec.RiskNote = "Tetap pantau stok dan permintaan."
	}
	if p.Confidence < 40 {
		rec.RiskNote = "Data masih sedikit, perlakukan sebagai indikasi awal. " + rec.RiskNote
	}
	return rec, recovery
}

func availabilityText(av TrendAvailability) string {
	switch av.Status {
	case AvailOut:
		return "Habis"
	case AvailLow:
		return fmt.Sprintf("Menipis (%d unit)", av.CurrentStock)
	case AvailPartial:
		return fmt.Sprintf("%d dari %d varian habis", av.VariantsOut, av.VariantsTotal)
	case AvailUnknown:
		return "Tidak diketahui"
	}
	if av.RatePct != nil {
		return fmt.Sprintf("Tersedia (%.0f%% hari)", *av.RatePct)
	}
	return fmt.Sprintf("Tersedia (%d unit)", av.CurrentStock)
}

func demandText(v *float64) string {
	if v == nil {
		return "Belum terukur"
	}
	return fmt.Sprintf("%.2f unit/hari", *v)
}

func coverText(cover *float64) string {
	if cover == nil || *cover <= 0 {
		return "habis"
	}
	return fmt.Sprintf("%.0f hari", *cover)
}
