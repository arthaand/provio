package insight

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

func finishTrendReport(rep ProductTrendReport, raws map[string]*trendRaw) ProductTrendReport {
	from, _ := time.ParseInLocation("2006-01-02", rep.From, wib)
	to, _ := time.ParseInLocation("2006-01-02", rep.To, wib)
	prevFrom, _ := time.ParseInLocation("2006-01-02", rep.PrevFrom, wib)
	prevTo, _ := time.ParseInLocation("2006-01-02", rep.PrevTo, wib)
	hist, _ := time.ParseInLocation("2006-01-02", rep.HistoryStart, wib)
	rep.Overview = TrendOverview{ByClass: map[string]int{}, ByStage: map[string]int{}, ByAction: map[string]int{}, ByAvailability: map[string]int{}, ByRecovery: map[string]int{}}
	if len(raws) == 0 {
		return rep
	}
	for _, r := range raws {
		inferOutBeforeLedger(r, hist) // idempotent; also set when the data is loaded
	}
	// Days of the windows that hold data.
	effFrom := from
	if hist.After(from) {
		effFrom = hist
	}
	curDays := int(to.Sub(effFrom).Hours()/24) + 1
	prevDays := 0
	if !hist.After(prevTo) {
		pf := prevFrom
		if hist.After(pf) {
			pf = hist
		}
		prevDays = int(prevTo.Sub(pf).Hours()/24) + 1
	}

	// The shop's typical conversion and velocity, to read each product against.
	var convs, velos []float64
	for _, r := range raws {
		s := sumWindow(r, from, to)
		if s.clicks >= 30 {
			convs = append(convs, s.adOrders/s.clicks*100)
		}
		if s.units > 0 {
			velos = append(velos, s.units/float64(curDays))
		}
	}
	medianConv := median(convs)
	sort.Float64s(velos)

	var total float64
	for _, r := range raws {
		r.setSpikeCap(prevFrom, to)
		p := analyseProduct(rep, r, from, to, effFrom, prevFrom, prevTo, curDays, prevDays, medianConv, velos)
		rep.Products = append(rep.Products, p)
		if p.NeverSold {
			rep.Overview.NeverSold++
			rep.Overview.NeverSoldStock += p.Stock
		}
		rep.Overview.Analyzed++
		total += float64(p.Score)
		rep.Overview.ByClass[p.Class]++
		if p.Stage != "" {
			rep.Overview.ByStage[p.Stage]++
		}
		rep.Overview.ByAction[p.Recommendation.Action]++
		rep.Overview.ByAvailability[p.Availability.Status]++
		if p.Recovery != nil {
			rep.Overview.ByRecovery[p.Recovery.Action]++
		}
		rep.Overview.LostRevenue += p.Availability.LostRevenue
		// At risk: no demand while available. Dormant needs a look, it is not dead.
		if p.Class == ClassDead || p.Class == ClassDormant {
			rep.Overview.DeadRisk++
		}
	}
	if rep.Overview.Analyzed > 0 {
		rep.Overview.AverageScore = round1(total / float64(rep.Overview.Analyzed))
	}
	sort.Slice(rep.Products, func(i, j int) bool {
		if rep.Products[i].Score != rep.Products[j].Score {
			return rep.Products[i].Score > rep.Products[j].Score
		}
		return rep.Products[i].Units > rep.Products[j].Units
	})
	return rep
}

func analyseProduct(rep ProductTrendReport, r *trendRaw, from, to, effFrom, prevFrom, prevTo time.Time, curDays, prevDays int, medianConv float64, velos []float64) TrendProduct {
	hist, _ := time.ParseInLocation("2006-01-02", rep.HistoryStart, wib)
	cur := sumWindow(r, effFrom, to)
	prev := windowSum{}
	if prevDays > 0 {
		prev = sumWindow(r, maxTime(prevFrom, hist), prevTo)
	}
	p := TrendProduct{
		ProductID: r.id, Name: r.name, SKU: r.sku, Category: r.category, ImageURL: r.image,
		Units: int(cur.units), PrevUnits: int(prev.units), Orders: int(cur.orders), Revenue: math.Round(cur.revenue), Stock: r.stock,
		Stores: keys(r.stores), Channels: keys(r.channels), Evidence: []TrendIndicator{},
	}
	if !r.first.IsZero() {
		p.FirstSale = r.first.Format("2006-01-02")
	}
	p.NeverSold = r.first.IsZero() && cur.units == 0 && prev.units == 0
	mt := &p.Metrics

	// Demand is measured on the days the product could be bought.
	// Days count by the share of demand their stock could serve: a day the best-selling
	// variant was out is only part of a day.
	served := cur.servedDays()
	availDays := int(math.Round(served))
	velocity := 0.0
	if served > 0 {
		velocity = cur.trend / served
	}
	demandBefore, demandDays := inStockDemand(r, to, hist.AddDate(0, 0, -1))

	var growth *float64
	prevAvail := prev.servedDays()
	if rep.Comparable && prevAvail*2 >= float64(prevDays) && prevAvail > 0 && prev.units > 0 && served > 0 {
		g := (velocity/(prev.trend/prevAvail) - 1) * 100
		growth = &g
	} else if rep.Comparable && prevAvail*2 >= float64(prevDays) && prev.units == 0 && cur.units >= 3 {
		g := 100.0
		growth = &g
	}
	mt.SalesGrowth = TrendMetric{Value: growth, Source: "Pesanan, hanya hari stok tersedia", Label: trendWord(growth, 15, -15, "Naik", "Stabil", "Turun")}
	if growth == nil {
		mt.SalesGrowth.Note = "Periode pembanding belum punya cukup hari dengan stok tersedia."
	}
	mt.SalesVelocity = TrendMetric{Value: ptr(round1(velocity*100) / 100), Source: "Unit ÷ hari stok tersedia (per varian)", Label: velocityLabel(velocity, velos)}
	spikeNote := ""
	if r.spikes > 0 {
		spikeNote = fmt.Sprintf("%d hari dengan pesanan besar (di atas %.0f unit) dibatasi agar tidak dianggap tren.", r.spikes, r.cap)
		mt.SalesVelocity.Note = spikeNote
	}
	var momentum *float64
	if mo, ok := weeklyMomentum(r, effFrom, to); ok && cur.units >= 5 && cur.inDays >= 7 {
		momentum = ptr(round1(clamp(mo, -100, 200)))
	}
	mt.DemandMomentum = TrendMetric{Value: momentum, Source: "Pesanan harian, tanpa hari stok habis", Label: trendWord(momentum, 5, -5, "Menguat", "Datar", "Melemah"), Note: spikeNote}
	if momentum == nil {
		mt.DemandMomentum.Note = "Butuh minimal 7 hari stok terbukti tersedia dan 5 unit terjual."
	}

	margin := unitMargin(r, effFrom, to)
	if margin != nil {
		profit := math.Round(cur.revenue * *margin / 100)
		p.Profit = &profit
		margin = ptr(round1(*margin))
	}
	mt.ProfitMargin = TrendMetric{Value: margin, Source: "HPP, biaya marketplace, iklan + PPN", Label: marginLabel(margin)}
	if margin == nil {
		if cur.units == 0 {
			mt.ProfitMargin.Note = "Tidak ada penjualan di periode ini."
		} else {
			mt.ProfitMargin.Note = "HPP belum lengkap untuk sebagian besar unit."
		}
	}

	var conv *float64
	if cur.clicks >= 30 {
		conv = ptr(round1(cur.adOrders/cur.clicks*1000) / 10)
	}
	mt.ConversionRate = TrendMetric{Value: conv, Source: "Shopee Ads (pesanan iklan ÷ klik)"}
	switch {
	case conv == nil:
		mt.ConversionRate.Note = "Butuh minimal 30 klik iklan."
	case medianConv > 0 && *conv >= medianConv*1.2:
		mt.ConversionRate.Label = "Di atas rata-rata toko"
	case medianConv > 0 && *conv <= medianConv*0.7:
		mt.ConversionRate.Label = "Di bawah rata-rata toko"
	default:
		mt.ConversionRate.Label = "Sekitar rata-rata toko"
	}
	var cpcChange *float64
	if cur.clicks >= 30 && prev.clicks >= 30 {
		cpcChange = ptr(round1((cur.spend/cur.clicks)/(prev.spend/prev.clicks)*100 - 100))
	}
	mt.Competition = TrendMetric{Value: cpcChange, Source: "Biaya per klik Shopee Ads"}
	switch {
	case cpcChange == nil:
		mt.Competition.Note = "Butuh data iklan di periode ini dan sebelumnya."
	case *cpcChange >= 20:
		mt.Competition.Label = "Tinggi"
	case *cpcChange <= -10:
		mt.Competition.Label = "Rendah"
	default:
		mt.Competition.Label = "Sedang"
	}
	var priceTrend *float64
	if cur.units > 0 && prev.units > 0 {
		priceTrend = ptr(round1((cur.revenue/cur.units)/(prev.revenue/prev.units)*100 - 100))
	}
	mt.PriceTrend = TrendMetric{Value: priceTrend, Source: "Harga jual toko sendiri", Label: trendWord(priceTrend, 3, -3, "Naik", "Stabil", "Turun"), Note: "Harga pesaing belum tersedia."}

	// Availability (UAC-016/017).
	av := &p.Availability
	av.CurrentStock, av.SafetyStock, av.InStockDays, av.OutOfStockDays, av.UnknownDays = r.stock, r.safety, cur.inDays, cur.outDays, cur.unknownDays
	if !r.stockFrom.IsZero() {
		av.KnownSince = r.stockFrom.Format("2006-01-02")
	}
	if known := cur.inDays + cur.outDays; known > 0 && !r.stockFrom.IsZero() {
		av.RatePct = ptr(round1(float64(cur.inDays) / float64(known) * 100))
	}
	if known := cur.inW + cur.outW; known > 0 && len(r.variants) > 1 {
		av.VariantRatePct = ptr(round1(cur.inW / known * 100))
	}
	rate := velocity
	if demandBefore != nil && (velocity == 0 || r.stock <= 0) {
		rate = *demandBefore
	}
	if rate > 0 {
		av.DemandInStock = ptr(round1(rate*100) / 100)
	}
	var cover *float64
	if r.stock > 0 && rate > 0 {
		cover = ptr(round1(float64(r.stock) / rate))
	}
	av.CoverDays = cover
	switch {
	case !r.hasBalance:
		av.Status, av.Note = AvailUnknown, "Produk belum punya catatan stok di gudang."
	case r.stock <= 0:
		av.Status = AvailOut
	case (r.safety > 0 && r.stock <= r.safety) || (cover != nil && *cover < trendLeadDays+trendSafetyDays):
		av.Status = AvailLow
	default:
		av.Status = AvailIn
	}
	price := 0.0
	if cur.units > 0 {
		price = cur.revenue / cur.units
	} else if prev.units > 0 {
		price = prev.revenue / prev.units
	}
	if cur.outDays > 0 && demandBefore != nil {
		av.LostUnits = round1(float64(cur.outDays) * *demandBefore)
		av.LostRevenue = math.Round(av.LostUnits * price)
	}
	// Per variant: stock of one variant does not serve buyers of another.
	variantReplenish := 0
	if len(r.variants) > 1 {
		av.Variants = []TrendVariant{}
		var lost, outShare float64
		for _, v := range r.variants {
			if v.share == 0 && v.stock <= 0 {
				continue
			}
			tv := TrendVariant{VariantID: v.id, SKU: v.sku, Name: v.name, SharePct: round1(v.share * 100), Stock: v.stock, DemandPerDay: round1(rate*v.share*100) / 100}
			for d := effFrom; !d.After(to); d = d.AddDate(0, 0, 1) {
				k := d.Format("2006-01-02")
				tv.Units += int(v.units[k])
				switch {
				case v.units[k] > 0:
					tv.InStockDays++
				case (r.stockFrom.IsZero() || d.Before(r.stockFrom)) && !v.outSince.IsZero() && !d.Before(v.outSince):
					tv.OutOfStockDays++
				case r.stockFrom.IsZero() || d.Before(r.stockFrom):
				case v.free[k] > 0:
					tv.InStockDays++
				default:
					tv.OutOfStockDays++
				}
			}
			demand := rate * v.share
			if demand > 0 && v.stock > 0 {
				tv.CoverDays = ptr(round1(float64(v.stock) / demand))
			}
			switch {
			case v.stock <= 0:
				tv.Status = AvailOut
				if v.share > 0 {
					av.VariantsOut++
					outShare += v.share
				}
			case tv.CoverDays != nil && *tv.CoverDays < trendLeadDays+trendSafetyDays:
				tv.Status = AvailLow
			default:
				tv.Status = AvailIn
			}
			tv.LostUnits = round1(float64(tv.OutOfStockDays) * demand)
			tv.LostRevenue = math.Round(tv.LostUnits * price)
			lost += tv.LostUnits
			if demand > 0 {
				tv.Replenish = int(math.Max(0, math.Ceil(demand*float64(trendLeadDays+30+trendSafetyDays)-float64(v.stock))))
				variantReplenish += tv.Replenish
			}
			av.Variants = append(av.Variants, tv)
		}
		sort.Slice(av.Variants, func(i, j int) bool {
			if av.Variants[i].SharePct != av.Variants[j].SharePct {
				return av.Variants[i].SharePct > av.Variants[j].SharePct
			}
			return av.Variants[i].Stock > av.Variants[j].Stock
		})
		av.VariantsTotal = len(av.Variants)
		if len(av.Variants) > 40 {
			av.Variants = av.Variants[:40]
		}
		if av.VariantsTotal > 0 {
			av.OutSharePct = ptr(round1(outShare * 100))
		}
		if demandBefore != nil || rate > 0 {
			av.LostUnits = round1(lost)
			av.LostRevenue = math.Round(lost * price)
		}
		// In stock, but the variants that sell are not.
		if av.Status == AvailIn && outShare >= 0.3 {
			av.Status = AvailPartial
		}
	}
	if rate > 0 {
		need := rate*float64(trendLeadDays+30) + rate*trendSafetyDays
		av.Replenish = int(math.Max(0, math.Ceil(need-float64(r.stock))))
	}
	invLabel := map[string]string{AvailIn: "Tersedia", AvailLow: "Menipis", AvailOut: "Habis", AvailUnknown: "Tidak diketahui", AvailPartial: "Sebagian varian habis"}[av.Status]
	if av.Status == AvailIn && cover != nil && *cover > trendOverstock {
		invLabel = "Berlebih"
	}
	mt.InventoryHealth = TrendMetric{Value: cover, Label: invLabel, Source: "Stok gudang & ledger harian", Note: "Nilai = hari stok bertahan pada permintaan saat stok tersedia."}

	mt.Seasonality = TrendMetric{Source: "Penjualan bulanan", Note: fmt.Sprintf("Butuh %d hari riwayat; tersedia %d hari.", seasonalMinDays, rep.HistoryDays)}
	seasonIdx := 0.0
	seasonKnown := false
	if rep.HistoryDays >= seasonalMinDays {
		if idx, ok := seasonalityIndex(r, to); ok {
			seasonIdx, seasonKnown = idx, true
			mt.Seasonality = TrendMetric{Value: ptr(round1(idx)), Source: "Penjualan bulanan 12 bulan"}
			switch {
			case idx >= 1.5:
				mt.Seasonality.Label = "Musim ramai"
			case idx <= 0.6:
				mt.Seasonality.Label = "Musim sepi"
			default:
				mt.Seasonality.Label = "Normal"
			}
		}
	}

	// Demand status (UAC-018 to UAC-021), on available days only.
	g := 0.0
	if growth != nil {
		g = *growth
	} else if momentum != nil {
		g = *momentum * float64(availDays) / 7 / 2
	}
	mom := 0.0
	if momentum != nil {
		mom = *momentum
	}
	ev := func(name, value string, positive bool) {
		p.Evidence = append(p.Evidence, TrendIndicator{Name: name, Value: value, Positive: positive})
	}
	ev("Hari stok tersedia", fmt.Sprintf("%d dari %d hari", cur.inDays, curDays), cur.inDays*2 >= curDays)
	if cur.outDays > 0 {
		ev("Hari stok habis", fmt.Sprintf("%d hari", cur.outDays), false)
	}
	if cur.unknownDays > 0 {
		ev("Hari tanpa data stok", fmt.Sprintf("%d hari", cur.unknownDays), false)
	}
	ev("Unit terjual", fmt.Sprintf("%d unit", int(cur.units)), cur.units > 0)
	if cur.impressions > 0 || cur.clicks > 0 {
		ev("Tayangan / klik iklan", fmt.Sprintf("%s / %s", fmtCount(cur.impressions), fmtCount(cur.clicks)), cur.clicks > 0)
	}
	// Recent days with (almost) no sales although available.
	quiet := sumWindow(r, maxTime(to.AddDate(0, 0, 1-deadMinDays), hist), to)
	trafficDrop, convDrop := trafficChange(cur, prev)
	reasonTraffic := ""
	if trafficDrop != nil && *trafficDrop <= -25 {
		reasonTraffic = fmt.Sprintf(" Tayangan iklan per hari turun %.0f%%.", -*trafficDrop)
	}
	if convDrop != nil && *convDrop <= -25 {
		reasonTraffic += fmt.Sprintf(" Konversi iklan turun %.0f%%.", -*convDrop)
	}

	// A fall in sales only counts as falling demand when it shows on the days stock was
	// sufficient: not out, not running low, and for the variants that sell. Judged
	// against the product's usual demand (the higher of this period and the last).
	usual := velocity
	if prevAvail > 0 && prev.trend/prevAvail > usual {
		usual = prev.trend / prevAvail
	}
	okUnits, okDays := stockOKWindow(r, effFrom, to, usual)
	var okGrowth, okMom *float64
	expected := 0.0 // units the days with sufficient stock would have sold at last period's rate
	if rep.Comparable && okDays >= 7 {
		if pu, pd := stockOKWindow(r, maxTime(prevFrom, hist), prevTo, usual); pd >= 7 && pu > 0 {
			okGrowth = ptr(round1(((okUnits/okDays)/(pu/pd) - 1) * 100))
			expected = pu / pd * okDays
		}
	}
	// A drop is real only when it is larger than chance: sales on a day are roughly
	// Poisson, so fewer units than expected − 1.645·√expected (one-sided 95%) and
	// enough volume to tell (at least 8 units expected).
	significant := expected >= declineMinExpected && okUnits <= expected-1.645*math.Sqrt(expected)
	if mo, ok := stockOKMomentum(r, effFrom, to, usual); ok && cur.units >= 5 && okDays >= 7 {
		okMom = ptr(round1(clamp(mo, -100, 200)))
	}
	limitedDays := float64(curDays) - okDays // out of stock or running low, weighted by demand share
	stockHit := limitedDays >= math.Max(2, 0.1*float64(curDays)) || av.Status == AvailLow || av.Status == AvailPartial
	if limitedDays >= 1 {
		ev("Hari stok cukup", fmt.Sprintf("%.0f dari %d hari", okDays, curDays), limitedDays < 0.1*float64(curDays))
	}
	if okGrowth != nil {
		ev("Permintaan saat stok cukup", fmt.Sprintf("%+.0f%%", *okGrowth), *okGrowth > -20)
	}
	stockNote := ""

	introduced := !r.first.IsZero() && to.Sub(r.first) < 21*24*time.Hour
	// No sales is judged over at least 30 days, whatever the period shown.
	idleDays := rep.Period
	if idleDays < 30 {
		idleDays = 30
	}
	idle := sumWindow(r, maxTime(to.AddDate(0, 0, 1-idleDays), hist), to)
	// Which variants "usually sell" is only known from enough sales; with fewer, judge the
	// product as a whole.
	variantEvidence := len(r.variants) > 1 && sumWindow(r, hist, to).units >= variantMinUnits
	stocked := func(s windowSum) float64 {
		if variantEvidence {
			return s.stockedDays()
		}
		return float64(s.inDays)
	}
	minSeen := minObservedDays
	if rep.Period < minSeen {
		minSeen = rep.Period
	}
	switch {
	case cur.units == 0 && r.stock <= 0 && demandBefore != nil && *demandBefore > 0:
		p.DemandStatus = ClassStable
		p.ClassReason = fmt.Sprintf("Tidak terjual karena stok habis. Sebelum habis, permintaannya %.2f unit/hari.", *demandBefore)
	case cur.units == 0 && r.stock > 0 && variantEvidence && idle.outW > 0 && idle.outW >= idle.inW:
		// Stock left, but only of variants nobody buys: not a demand problem.
		p.DemandStatus = ClassStable
		p.ClassReason = fmt.Sprintf("Tidak terjual karena varian yang biasanya laku habis: stok yang ada hanya melayani %.0f%% permintaan produk ini.", 100*idle.inW/(idle.inW+idle.outW))
	case cur.units == 0 && idle.units > 0:
		p.DemandStatus = ClassStable
		p.ClassReason = fmt.Sprintf("Tidak terjual di %d hari ini, tetapi terjual %d unit dalam %d hari terakhir: terlalu jarang untuk dibaca sebagai tren.", rep.Period, int(idle.units), idleDays)
	case cur.units == 0 && stocked(idle) < minObservedDays:
		p.DemandStatus = ClassInsufficient
		p.ClassReason = fmt.Sprintf("Baru %.0f hari terbukti tersedia dalam %d hari terakhir (butuh %d). Ketersediaan stok di hari lain belum tercatat, jadi tidak adanya penjualan belum bisa dinilai.", stocked(idle), idleDays, minObservedDays)
	case cur.units == 0 && seasonKnown && seasonIdx <= 0.6:
		p.DemandStatus = ClassSeasonalInactive
		p.ClassReason = "Tidak terjual di bulan yang biasanya sepi untuk produk ini; permintaan diperkirakan kembali di musimnya."
	// Dead needs proof: available for months, (almost) nothing sold, so it cannot earn its keep.
	case stocked(quiet) >= deadMinDays && rep.HistoryDays >= deadMinHistory && (quiet.units <= 1 || (quiet.units <= 3 && (margin == nil || *margin < 10))):
		p.DemandStatus = ClassDead
		p.ClassReason = fmt.Sprintf("Tersedia %.0f hari dengan hanya %d unit terjual dalam riwayat %d hari: permintaan sangat rendah dan tidak cukup untuk menutup biaya menyimpan stok.", stocked(quiet), int(quiet.units), rep.HistoryDays)
		if !seasonKnown {
			p.ClassReason += " Pola musiman belum bisa dipastikan (butuh 12 bulan)."
		}
	case cur.units == 0:
		p.DemandStatus = ClassDormant
		p.ClassReason = fmt.Sprintf("Tersedia %.0f hari dalam %d hari terakhir tanpa satu pun penjualan. Perlu dicek: tayangan, harga, listing, dan persaingan.", stocked(idle), idleDays)
		if cur.impressions == 0 {
			p.ClassReason += " Produk ini tidak diiklankan, jadi tidak ada data tayangan."
		}
	case availDays < minSeen && cur.units < 10:
		p.DemandStatus = ClassInsufficient
		p.ClassReason = fmt.Sprintf("Baru %d hari data dan %d unit terjual: terlalu sedikit untuk menilai tren.", availDays, int(cur.units))
	case seasonKnown && seasonIdx >= 1.5:
		p.DemandStatus = ClassSeasonal
		p.ClassReason = fmt.Sprintf("Sedang musim ramai: penjualan bulan ini %.1f kali rata-rata bulanan.", seasonIdx)
	case seasonKnown && seasonIdx <= 0.6 && g < 0:
		p.DemandStatus = ClassSeasonalInactive
		p.ClassReason = fmt.Sprintf("Penjualan turun di musim sepi (%.1f kali rata-rata bulanan), bukan karena permintaan hilang.", seasonIdx)
	case g >= 50 && mom >= 0 && (margin == nil || *margin > 0) && cur.units >= 10:
		p.DemandStatus = ClassHot
		p.ClassReason = "Permintaan naik cepat pada hari-hari stok tersedia."
	case (g >= 15 || mom >= 10) && cur.units >= 5:
		p.DemandStatus = ClassGrowing
		p.ClassReason = "Permintaan naik pada hari-hari stok tersedia."
	case (g <= -20 && mom <= 0) || (growth == nil && mom <= -10):
		okDecline := (okGrowth != nil && *okGrowth <= -20 && (okMom == nil || *okMom <= 0) && significant) ||
			(okGrowth == nil && okMom != nil && *okMom <= -10 && cur.units >= declineMinExpected)
		tooFew := (okGrowth != nil && *okGrowth <= -20 && !significant) || (okGrowth == nil && cur.units < declineMinExpected)
		switch {
		case okDecline && okDays >= float64(minSeen):
			p.DemandStatus = ClassDeclining
			drop := ""
			if okGrowth != nil {
				drop = fmt.Sprintf(" %.0f%%", -*okGrowth)
			}
			p.ClassReason = fmt.Sprintf("Permintaan turun%s pada %.0f hari dengan stok cukup; hari stok habis atau menipis tidak dihitung, jadi penurunan ini bukan karena stok.%s", drop, okDays, reasonTraffic)
		case stockHit:
			// Sales fell while the shelf (or the variants that sell) ran low: restock, do not phase out.
			p.DemandStatus = ClassStable
			stockNote = fmt.Sprintf("Penjualan turun, tetapi stok habis atau menipis pada %.0f dari %d hari", limitedDays, curDays)
			if av.VariantsOut > 0 && av.OutSharePct != nil {
				stockNote += fmt.Sprintf(" (%d varian habis, %.0f%% permintaan)", av.VariantsOut, *av.OutSharePct)
			}
			stockNote += ". Pada hari stok cukup permintaannya tidak turun, jadi penurunan ini karena stok, bukan karena produk tidak laku."
			p.ClassReason = stockNote
		case tooFew && okDays >= float64(minSeen):
			p.DemandStatus = ClassInsufficient
			p.ClassReason = fmt.Sprintf("Penjualan turun dari %d menjadi %d unit, tetapi volumenya terlalu kecil untuk memastikan penurunan permintaan (perbedaan ini masih bisa terjadi secara kebetulan).", int(prev.units), int(cur.units))
		case okDays < float64(minSeen):
			p.DemandStatus = ClassInsufficient
			p.ClassReason = fmt.Sprintf("Penjualan terlihat turun, tetapi baru %.0f hari dengan stok cukup (butuh %d). Penurunan belum bisa dipastikan bukan karena stok.", okDays, minSeen)
		default:
			p.DemandStatus = ClassStable
			p.ClassReason = "Penjualan sempat turun, tetapi tidak konsisten pada hari-hari stok cukup."
		}
	case math.Abs(g) < 15 && ((cpcChange != nil && *cpcChange >= 20) || (priceTrend != nil && *priceTrend <= -5) || (margin != nil && *margin < 5)):
		p.DemandStatus = ClassSaturated
		p.ClassReason = "Pertumbuhan datar sementara biaya per klik naik, harga turun, atau margin tipis."
	default:
		p.DemandStatus = ClassStable
		p.ClassReason = "Permintaan stabil pada hari-hari stok tersedia."
	}

	// Final status: catalog, then availability, then demand.
	switch {
	case r.status != "ACTIVE" || (r.listings == 0 && cur.units == 0 && !p.NeverSold):
		p.Class = ClassDiscontinued
		if r.status != "ACTIVE" {
			p.ClassReason = "Produk dihentikan di katalog (" + r.status + ")."
		} else {
			p.ClassReason = "Tidak ada listing aktif di marketplace mana pun."
		}
	case av.Status == AvailOut:
		p.Class = ClassOutOfStock
		switch {
		case av.DemandInStock != nil:
			p.ClassReason = fmt.Sprintf("Stok habis. Permintaan saat stok tersedia %.2f unit/hari, jadi produk ini tidak bisa dijual meski masih dicari.", *av.DemandInStock)
		default:
			p.ClassReason = "Stok habis. Belum cukup data untuk mengukur permintaannya."
		}
		if av.LostRevenue > 0 {
			p.ClassReason += fmt.Sprintf(" Perkiraan penjualan hilang %.0f unit (%s) selama %d hari stok habis.", av.LostUnits, formatRupiah(av.LostRevenue), cur.outDays)
		}
	case av.Status == AvailPartial && (p.DemandStatus == ClassHot || p.DemandStatus == ClassGrowing || p.DemandStatus == ClassStable || p.DemandStatus == ClassSeasonal):
		p.Class = ClassLowStock
		p.ClassReason = fmt.Sprintf("Masih ada %d unit, tetapi %d varian yang mencakup %.0f%% permintaan habis: %s.", r.stock, av.VariantsOut, *av.OutSharePct, outVariantNames(av.Variants))
		if av.LostRevenue > 0 {
			p.ClassReason += fmt.Sprintf(" Perkiraan penjualan hilang %s.", formatRupiah(av.LostRevenue))
		}
	case av.Status == AvailLow && (p.DemandStatus == ClassHot || p.DemandStatus == ClassGrowing || p.DemandStatus == ClassStable || p.DemandStatus == ClassSeasonal):
		p.Class = ClassLowStock
		p.ClassReason = fmt.Sprintf("Stok tinggal %d unit, cukup untuk %s, sementara permintaan %s.", r.stock, coverText(cover), strings.ToLower(classWords[p.DemandStatus]))
	default:
		p.Class = p.DemandStatus
	}
	if stockNote != "" && p.Class == ClassLowStock {
		p.ClassReason += " " + stockNote
	}
	if p.Class == ClassDead || p.Class == ClassDiscontinued || p.Class == ClassDormant {
		p.Score = 0 // set below
	}

	// Score: demand first, then profit and availability risk. Revenue is not a part of it.
	type part struct{ w, v float64 }
	var parts []part
	if growth != nil {
		parts = append(parts, part{20, 50 + 50*math.Tanh(*growth/50)})
	}
	if momentum != nil {
		parts = append(parts, part{15, 50 + 50*math.Tanh(*momentum/25)})
	}
	if margin != nil {
		parts = append(parts, part{25, clamp((*margin+10)/50*100, 0, 100)})
	}
	parts = append(parts, part{10, velocityPercentile(rate, velos)})
	if conv != nil && medianConv > 0 {
		parts = append(parts, part{10, 50 + 50*math.Tanh(*conv/medianConv-1)})
	}
	if cpcChange != nil {
		parts = append(parts, part{5, 50 - 50*math.Tanh(*cpcChange/50)})
	}
	if v, ok := availabilityScore(av, cover, p.DemandStatus); ok {
		parts = append(parts, part{15, v})
	}
	var sw, sv float64
	for _, x := range parts {
		sw += x.w
		sv += x.w * x.v
	}
	orders := cur.orders
	if orders == 0 && demandBefore != nil {
		orders = float64(demandDays) * *demandBefore // sold before it ran out
	}
	p.Score = int(math.Round(50 + (sv/sw-50)*math.Min(1, orders/10)))
	switch p.Class {
	case ClassDead, ClassDiscontinued:
		p.Score = int(math.Min(float64(p.Score), 20))
	case ClassDormant:
		p.Score = int(math.Min(float64(p.Score), 35))
	}

	switch {
	case p.DemandStatus == ClassInsufficient || p.DemandStatus == ClassDormant || p.Class == ClassDiscontinued:
		p.Stage = "" // not enough sales to place it
	case introduced:
		p.Stage = StageIntroduction
	case p.DemandStatus == ClassHot || p.DemandStatus == ClassGrowing:
		p.Stage = StageGrowth
	case p.DemandStatus == ClassSaturated:
		p.Stage = StageSaturation
	case p.DemandStatus == ClassDeclining || p.DemandStatus == ClassDead:
		p.Stage = StageDecline
	default:
		p.Stage = StageMaturity
	}

	// The trend bends the forecast only once two weeks of availability back it.
	forecastMomentum := momentum
	if cur.inDays < minObservedDays || r.stock <= 0 {
		forecastMomentum = nil
	}
	p.Forecast = forecast(r, rate, forecastMomentum, cur, margin, to)
	if len(av.Variants) > 0 && variantReplenish > p.Forecast.RecommendStock {
		p.Forecast.RecommendStock = variantReplenish // stock of other variants does not cover the ones that run out
	}
	av.Replenish = p.Forecast.RecommendStock // one figure for the page and the advice
	p.Confidence, p.ConfidenceNote = trendConfidence(cur, curDays, rep.Period, margin != nil, cur.clicks >= 30, growth != nil)
	if cur.unknownDays > 0 && curDays > 0 {
		penalty := 20 * float64(cur.unknownDays) / float64(curDays)
		p.Confidence = int(math.Max(0, math.Round(float64(p.Confidence)-penalty)))
		p.ConfidenceNote += fmt.Sprintf("; %d hari tanpa data stok", cur.unknownDays)
	}
	if p.Class == ClassInsufficient {
		p.Confidence = int(math.Min(float64(p.Confidence), 35))
	}
	p.Recommendation, p.Recovery = recommend(p, margin, conv, medianConv, cover, cpcChange, priceTrend, cur, trafficDrop, convDrop)
	return p
}

func outVariantNames(vs []TrendVariant) string {
	var names []string
	for _, v := range vs {
		if v.Status == AvailOut && v.SharePct > 0 && len(names) < 3 {
			name := v.Name
			if name == "" {
				name = v.SKU
			}
			names = append(names, fmt.Sprintf("%s (%.0f%%)", name, v.SharePct))
		}
	}
	return joinComma(names)
}
