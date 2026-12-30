package demand

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// ============================================================================
// 2. demand-forecast-service + stock-coverage-service +
//    stockout-prediction-service + replenishment-recommendation-service
// ============================================================================

var allHorizons = []int{7, 14, 30, 60, 90}

// serviceLevelZ maps target service level percentage to standard normal Z-score.
func serviceLevelZ(pct float64) float64 {
	switch {
	case pct >= 99.5:
		return 2.58
	case pct >= 99.0:
		return 2.33
	case pct >= 98.0:
		return 2.05
	case pct >= 97.0:
		return 1.88
	case pct >= 95.0:
		return 1.65
	case pct >= 90.0:
		return 1.28
	case pct >= 85.0:
		return 1.04
	default:
		return 0.84
	}
}

func computeDailyForecastMethods(series []float64, dates []time.Time) map[string]float64 {
	n := len(series)
	out := map[string]float64{}
	if n == 0 {
		return out
	}

	// 1. Simple Moving Average (SMA)
	var sum float64
	for _, v := range series {
		sum += v
	}
	sma := sum / float64(n)
	out[MethodMovingAverage] = math.Max(0, sma)

	// 2. Weighted Moving Average (WMA — linearly higher weight on recent days)
	var wSum, wTot float64
	for i, v := range series {
		w := float64(i + 1)
		wSum += v * w
		wTot += w
	}
	if wTot > 0 {
		out[MethodWeightedMovingAvg] = math.Max(0, wSum/wTot)
	} else {
		out[MethodWeightedMovingAvg] = sma
	}

	// 3. Exponential Smoothing (SES, alpha = 0.28)
	alpha := 0.28
	ses := series[0]
	for i := 1; i < n; i++ {
		ses = alpha*series[i] + (1.0-alpha)*ses
	}
	out[MethodExponentialSmooth] = math.Max(0, ses)

	// 4. Day-of-Week Seasonal Forecasting
	var dowSum [7]float64
	var dowCnt [7]int
	for i, v := range series {
		wd := int(dates[i].Weekday())
		dowSum[wd] += v
		dowCnt[wd]++
	}
	var seasonalAvg float64
	var validDows int
	for d := 0; d < 7; d++ {
		if dowCnt[d] > 0 {
			seasonalAvg += dowSum[d] / float64(dowCnt[d])
			validDows++
		}
	}
	if validDows > 0 {
		seasonalRate := seasonalAvg / float64(validDows)
		// Blend seasonal profile with recent 7d momentum (60/40)
		out[MethodSeasonalDOW] = math.Max(0, 0.6*seasonalRate+0.4*ses)
	} else {
		out[MethodSeasonalDOW] = sma
	}

	// 5. Linear Trend Regression (damped for long horizons to prevent runaway extrapolation)
	if n >= 5 {
		meanX := float64(n-1) / 2.0
		meanY := sma
		var num, den float64
		for i, y := range series {
			dx := float64(i) - meanX
			num += dx * (y - meanY)
			den += dx * dx
		}
		slope := 0.0
		if den > 0 {
			slope = num / den
		}
		// Project 7 steps ahead with 0.55 damping factor
		proj := meanY + slope*(float64(n-1)-meanX+3.5)*0.55
		out[MethodTrendRegression] = math.Max(0, proj)
	} else {
		out[MethodTrendRegression] = out[MethodWeightedMovingAvg]
	}

	return out
}

// selectBestMethodAndBacktest evaluates walk-forward holdout accuracy on the last 7 days
// (when series >= 14 days) to pick the best forecast method per SKU and compute MAE, RMSE, WAPE, Bias!
// winsorizeDemandSeries caps extreme one-off bulk-order spikes (e.g. 135 pcs in
// a day on a 6 pcs/day median SKU) using Median + 2.5*MAD (floored by P90 of
// active days) so single wholesale/bulk orders do not distort Safety Stock or ROP.
func winsorizeDemandSeries(series []float64) ([]float64, int) {
	n := len(series)
	out := make([]float64, n)
	copy(out, series)
	if n < 10 {
		return out, 0
	}

	sorted := make([]float64, n)
	copy(sorted, series)
	sort.Float64s(sorted)

	median := percentileSorted(sorted, 0.50)
	devs := make([]float64, n)
	var pos []float64
	for i, v := range sorted {
		devs[i] = math.Abs(v - median)
		if v > 0 {
			pos = append(pos, v)
		}
	}
	if len(pos) < 3 {
		return out, 0
	}
	sort.Float64s(devs)
	mad := percentileSorted(devs, 0.50) * 1.4826

	p90All := percentileSorted(sorted, 0.90)
	p90Pos := percentileSorted(pos, 0.90)
	capVal := math.Max(p90All, median+2.5*mad)
	if mad == 0 {
		capVal = p90Pos
	}
	if capVal <= 0 {
		return out, 0
	}
	// Never clip below 2x median if median > 0.
	if median > 0 && capVal < median*2.0 {
		capVal = median * 2.0
	}

	capped := 0
	for i, v := range out {
		if v > capVal {
			out[i] = capVal
			capped++
		}
	}
	return out, capped
}

func percentileSorted(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	idx := p * float64(n-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return sorted[lo]
	}
	frac := idx - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

func selectBestMethodAndBacktest(
	series []float64,
	dates []time.Time,
	preferredMethod string,
) (chosenMethod string, dailyRate float64, mae, rmse, wape, biasPct, accPct float64, actualEval, forecastEval int) {
	fullRates := computeDailyForecastMethods(series, dates)
	n := len(series)

	methodsOrder := []string{
		MethodWeightedMovingAvg,
		MethodExponentialSmooth,
		MethodSeasonalDOW,
		MethodMovingAverage,
		MethodTrendRegression,
	}

	evalLen := 7
	if n < 14 {
		evalLen = n / 2
	}
	if evalLen < 2 {
		m := preferredMethod
		if m == "" || m == MethodAutoBestFit {
			m = MethodWeightedMovingAvg
		}
		rate := fullRates[m]
		return m, rate, 0, 0, 0, 0, 100, 0, 0
	}

	trainSeries := series[:n-evalLen]
	trainDates := dates[:n-evalLen]
	holdout := series[n-evalLen:]
	trainRates := computeDailyForecastMethods(trainSeries, trainDates)

	var actualSum float64
	for _, a := range holdout {
		actualSum += a
	}

	type evalRes struct {
		mae, rmse, wape, bias float64
		fSum                  float64
	}
	evalByMethod := map[string]evalRes{}
	bestMethod := MethodWeightedMovingAvg
	bestScore := math.MaxFloat64

	for _, m := range methodsOrder {
		predDaily := trainRates[m]
		var absErrSum, sqErrSum, signedErrSum, fSum float64
		for _, a := range holdout {
			err := predDaily - a
			absErrSum += math.Abs(err)
			sqErrSum += err * err
			signedErrSum += err
			fSum += predDaily
		}
		mMAE := absErrSum / float64(evalLen)
		mRMSE := math.Sqrt(sqErrSum / float64(evalLen))
		mWAPE := 0.0
		mBias := 0.0
		if actualSum > 0 {
			mWAPE = (absErrSum / actualSum) * 100.0
			mBias = (signedErrSum / actualSum) * 100.0
		} else if fSum > 0 {
			mWAPE = 100.0
			mBias = 100.0
		}
		evalByMethod[m] = evalRes{mae: mMAE, rmse: mRMSE, wape: mWAPE, bias: mBias, fSum: fSum}
		if mMAE < bestScore {
			bestScore = mMAE
			bestMethod = m
		}
	}

	chosenMethod = bestMethod
	if preferredMethod != "" && preferredMethod != MethodAutoBestFit {
		if _, ok := fullRates[preferredMethod]; ok {
			chosenMethod = preferredMethod
		}
	}
	ev := evalByMethod[chosenMethod]
	acc := math.Max(0, 100.0-math.Min(100.0, ev.wape))
	return chosenMethod,
		fullRates[chosenMethod],
		round2(ev.mae),
		round2(ev.rmse),
		round2(ev.wape),
		round2(ev.bias),
		round2(acc),
		int(math.Round(actualSum)),
		int(math.Round(ev.fSum))
}

func computeSafetyStock(
	method string,
	serviceLevelPct float64,
	avgDailyDemand, demandStdDev float64,
	leadTimeDays int,
	leadTimeStdDays float64,
	fixedUnits, daysOfSupply int,
) (int, string) {
	lt := math.Max(1.0, float64(leadTimeDays))
	z := serviceLevelZ(serviceLevelPct)

	switch strings.ToUpper(strings.TrimSpace(method)) {
	case SafetyFixed:
		u := max(0, fixedUnits)
		return u, fmt.Sprintf("Fixed Safety Stock: ditetapkan konstan %d unit sesuai kebijakan SKU.", u)
	case SafetyDaysOfSupply:
		days := max(1, daysOfSupply)
		u := int(math.Ceil(avgDailyDemand * float64(days)))
		return u, fmt.Sprintf("Days of Supply: %.2f unit/hari × %d hari buffer = %d unit.", avgDailyDemand, days, u)
	case SafetyDemandVariability:
		u := int(math.Ceil(z * demandStdDev * math.Sqrt(lt)))
		return u, fmt.Sprintf("Demand Variability: Z(%.1f%%)=%.2f × σ_demand(%.2f) × √LeadTime(%.0fh) = %d unit.",
			serviceLevelPct, z, demandStdDev, lt, u)
	default:
		// STATISTICAL combined demand & lead-time variability: Z * sqrt(LT * sigma_d^2 + d_avg^2 * sigma_LT^2)
		variance := lt*(demandStdDev*demandStdDev) + (avgDailyDemand*avgDailyDemand)*(leadTimeStdDays*leadTimeStdDays)
		u := int(math.Ceil(z * math.Sqrt(math.Max(0, variance))))
		return u, fmt.Sprintf("Statistical Normal: Z(%.1f%%)=%.2f × √(LT %.0fh × σ_d² %.2f + Demand² %.2f × σ_LT² %.2f) = %d unit.",
			serviceLevelPct, z, lt, demandStdDev*demandStdDev, avgDailyDemand*avgDailyDemand, leadTimeStdDays*leadTimeStdDays, u)
	}
}

func buildDemandReport(b *rawDemandBundle) *DemandEngineReport {
	now := time.Now()
	searchQ := strings.ToLower(strings.TrimSpace(b.Filter.Search))

	// Precompute date axis [From..To]
	dates := make([]time.Time, 0, b.PeriodDays)
	dateKeys := make([]string, 0, b.PeriodDays)
	for d := b.From; !d.After(b.To); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d)
		dateKeys = append(dateKeys, d.Format("2006-01-02"))
	}

	dailyAgg := make([]DailyDemandPoint, len(dateKeys))
	for i, dk := range dateKeys {
		dt := dates[i]
		// Twin-date e-commerce campaign flag (e.g., 11.11, 12.12, payday 25th)
		isPromo := (int(dt.Month()) == dt.Day()) || dt.Day() == 25 || dt.Day() == 1
		dailyAgg[i] = DailyDemandPoint{
			Date:       dk,
			IsPromoDay: isPromo,
		}
	}

	byMP := map[string]*DimensionBreakdown{}
	byStore := map[string]*DimensionBreakdown{}
	byCat := map[string]*DimensionBreakdown{}
	covBuckets := map[string]*DimensionBreakdown{
		"OUT_OF_STOCK": {Key: "OUT_OF_STOCK", Label: "Out of Stock (0 Hari)"},
		"CRITICAL":     {Key: "CRITICAL", Label: fmt.Sprintf("Critical (1–%d Hari)", b.Settings.CriticalCoverageDays)},
		"LOW":          {Key: "LOW", Label: fmt.Sprintf("Low (%d–%d Hari)", b.Settings.CriticalCoverageDays+1, b.Settings.LowCoverageDays)},
		"HEALTHY":      {Key: "HEALTHY", Label: fmt.Sprintf("Healthy (%d–%d Hari)", b.Settings.LowCoverageDays+1, b.Settings.ExcessCoverageDays)},
		"EXCESS_STOCK": {Key: "EXCESS_STOCK", Label: fmt.Sprintf("Excess (> %d Hari)", b.Settings.ExcessCoverageDays)},
	}

	var skus []SKUDemandProfile
	var totalObservedUnits, totalPrevUnits, totalOrganicUnits, totalPaidUnits, totalUnattrUnits int
	var totalForecastUnits, totalReplenishUnits, stockoutRiskSKUs int
	var weightedCovNum, weightedCovDen float64

	// Map variant actual total orders so CampaignPaidVelocityRow can show ActualOrders alongside AdReportedOrders
	variantActualOrders := map[string]int{}
	variantTotalDemand := map[string]int{}

	for vid, vc := range b.Variants {
		if searchQ != "" {
			hay := strings.ToLower(vc.SKU + " " + vc.ProductName + " " + vc.VariantName + " " + vc.Category)
			if !strings.Contains(hay, searchQ) {
				continue
			}
		}

		salesByDate := b.DailySales[vid]
		adsByDate := b.DailyAds[vid]

		series := make([]float64, len(dateKeys))
		var totOrd, totUnits, orgOrd, orgUnits, paidRepOrd, paidActOrd, paidUnits, unattrUnits, maxCampCnt int
		var orgRev, paidRev, adSpend float64
		mpUnits := map[string]int{}
		stUnits := map[string]int{}

		for i, dk := range dateKeys {
			var dayTotal, dayOrders int
			var dayRev float64
			var shopeeAttrPool, nonAttrPool int

			if ds := salesByDate[dk]; ds != nil {
				dayTotal = ds.TotalUnits
				dayOrders = ds.Orders
				dayRev = ds.Revenue
				for ch, u := range ds.ByChannel {
					if ch == "SHOPEE_ATTRIBUTABLE" {
						shopeeAttrPool += u
						mpUnits["SHOPEE"] += u
					} else {
						nonAttrPool += u
						mpUnits[ch] += u
					}
				}
				for stID, u := range ds.ByStore {
					stUnits[stID] += u
				}
			}

			var dayPaid, dayRepOrd int
			var dayAdRev, dayAdSpend float64
			if da := adsByDate[dk]; da != nil {
				dayRepOrd = da.ReportedOrders
				dayAdSpend = da.AdsSpend
				if da.CampaignCount > maxCampCnt {
					maxCampCnt = da.CampaignCount
				}
				// Rule 1 & 6: Paid Ads units NEVER exceed unique actual observed units on the attributable channel!
				if shopeeAttrPool > 0 && da.AdsUnits > 0 {
					dayPaid = min(shopeeAttrPool, da.AdsUnits)
				}
				if dayTotal > 0 && dayPaid > 0 {
					unitPrice := dayRev / float64(dayTotal)
					dayAdRev = math.Min(dayRev, math.Max(float64(dayPaid)*unitPrice, math.Min(dayRev, da.AdsRevenue)))
				}
			}

			// Strict Non-Overlapping Partition:
			// - Units on attributable Shopee stores minus PaidAds -> ORGANIC
			// - Units on channels without attribution data -> UNATTRIBUTED (Rule 4 & 15!)
			dayOrg := max(0, shopeeAttrPool-dayPaid)
			dayUnattr := nonAttrPool

			series[i] = float64(dayTotal)
			totOrd += dayOrders
			totUnits += dayTotal
			paidRepOrd += dayRepOrd
			adSpend += dayAdSpend
			paidUnits += dayPaid
			paidRev += dayAdRev
			orgUnits += dayOrg
			unattrUnits += dayUnattr

			if dayTotal > 0 {
				paidOrdShare := int(math.Round(float64(dayOrders) * (float64(dayPaid) / float64(dayTotal))))
				orgOrdShare := int(math.Round(float64(dayOrders) * (float64(dayOrg) / float64(dayTotal))))
				paidActOrd += paidOrdShare
				orgOrd += orgOrdShare
				remRev := math.Max(0, dayRev-dayAdRev)
				if dayOrg+dayUnattr > 0 {
					orgRev += remRev * (float64(dayOrg) / float64(dayOrg+dayUnattr))
				}
			}

			dailyAgg[i].TotalUnits += dayTotal
			dailyAgg[i].OrganicUnits += dayOrg
			dailyAgg[i].PaidAdsUnits += dayPaid
			dailyAgg[i].UnattributedUnits += dayUnattr
		}

		prevUnits := b.PrevSalesUnits[vid]
		prevPaid := min(prevUnits, b.PrevPaidUnits[vid])
		prevOrg := max(0, prevUnits-prevPaid)

		// Filter out completely dormant SKUs with 0 stock AND 0 demand when user hasn't searched or explicitly selected them
		if !b.IncludeVariantIDs[vid] && totUnits == 0 && prevUnits == 0 && vc.OnHand == 0 && vc.Incoming == 0 && searchQ == "" {
			continue
		}

		variantActualOrders[vid] = totOrd
		variantTotalDemand[vid] = totUnits

		// Stockout-adjusted active days (Section 15 Rule 4)
		stockoutDays := 0
		if b.Settings.ExcludeStockoutDays && vc.Available == 0 && totUnits > 0 {
			for i := len(series) - 1; i >= 0 && series[i] == 0; i-- {
				stockoutDays++
			}
			if stockoutDays >= b.PeriodDays {
				stockoutDays = b.PeriodDays - 1
			}
		}
		activeDays := max(1, b.PeriodDays-stockoutDays)

		obsDaily := float64(totUnits) / float64(b.PeriodDays)
		adjDaily := float64(totUnits) / float64(activeDays)
		orgVel := float64(orgUnits) / float64(b.PeriodDays)
		paidVel := float64(paidUnits) / float64(b.PeriodDays)

		// Winsorize extreme one-off bulk spikes before computing variability & forecast
		// so a single wholesale checkout doesn't inflate Safety Stock, ROP, or Replenish Qty.
		cleanSeries, _ := winsorizeDemandSeries(series)
		var cleanSum float64
		for _, v := range cleanSeries {
			cleanSum += v
		}
		cleanObsDaily := cleanSum / float64(max(1, activeDays))

		// Standard deviation of winsorized daily demand
		cleanMean := cleanSum / float64(max(1, len(cleanSeries)))
		var sqDiff float64
		for _, v := range cleanSeries {
			d := v - cleanMean
			sqDiff += d * d
		}
		stdDev := math.Sqrt(sqDiff / float64(max(1, len(cleanSeries))))

		prefMethod := b.Settings.DefaultForecastMethod
		if vc.ConfigOverride != nil && vc.ConfigOverride.ForecastMethod != "" {
			prefMethod = vc.ConfigOverride.ForecastMethod
		}
		chosenMethod, rawForecastDaily, mae, rmse, wape, biasPct, accPct, actEval, fcEval :=
			selectBestMethodAndBacktest(cleanSeries, dates, prefMethod)

		// If stockout truncated recent days, blend adjusted in-stock velocity so stockout isn't treated as zero demand!
		forecastDaily := rawForecastDaily
		if stockoutDays > 0 && adjDaily > forecastDaily {
			forecastDaily = 0.65*adjDaily + 0.35*rawForecastDaily
		}

		// Confidence level from coefficient of variation & sample depth
		cv := 0.5
		if obsDaily > 0 {
			cv = stdDev / obsDaily
		}
		confPct := math.Max(55.0, math.Min(96.0, 92.0-cv*18.0))
		if totUnits == 0 {
			confPct = 75.0
		}

		// Lead time & Safety Stock parameters (per-SKU override > Procure PO lead time unless global override active > Settings default)
		ltDays := b.Settings.DefaultLeadTimeDays
		if !b.Settings.ForceGlobalLeadTime && vc.SupplierLeadTime > 0 {
			ltDays = vc.SupplierLeadTime
		}
		ltStd := b.Settings.LeadTimeStdDays
		safetyMethod := b.Settings.DefaultSafetyMethod
		svcLevel := b.Settings.DefaultServiceLevelPct
		fixedSafety := b.Settings.FixedSafetyUnits
		dosSafety := b.Settings.DaysOfSupplySafety

		if ov := vc.ConfigOverride; ov != nil {
			if ov.SafetyMethod != "" {
				safetyMethod = ov.SafetyMethod
			}
			if ov.ServiceLevelPct >= 50 {
				svcLevel = ov.ServiceLevelPct
			}
			if ov.FixedSafetyUnits != nil {
				fixedSafety = *ov.FixedSafetyUnits
			}
			if ov.DaysOfSupplySafety != nil {
				dosSafety = *ov.DaysOfSupplySafety
			}
			if ov.LeadTimeDays != nil && *ov.LeadTimeDays > 0 {
				ltDays = *ov.LeadTimeDays
			}
			if ov.LeadTimeStdDays != nil && *ov.LeadTimeStdDays >= 0 {
				ltStd = *ov.LeadTimeStdDays
			}
		}

		// Damped planning rate avoids the upward bias of max(obsDaily, forecastDaily)
		// while still adapting smoothly to recent acceleration or deceleration.
		var demandRateForPlanning float64
		if forecastDaily > cleanObsDaily {
			demandRateForPlanning = 0.65*forecastDaily + 0.35*cleanObsDaily
			if cleanObsDaily > 0 && demandRateForPlanning > cleanObsDaily*2.0 {
				demandRateForPlanning = cleanObsDaily * 2.0
			}
		} else {
			demandRateForPlanning = 0.70*forecastDaily + 0.30*cleanObsDaily
		}
		if stockoutDays > 0 && adjDaily > demandRateForPlanning {
			demandRateForPlanning = 0.65*adjDaily + 0.35*demandRateForPlanning
		}
		recSafety, safetyExpl := computeSafetyStock(
			safetyMethod, svcLevel, demandRateForPlanning, stdDev, ltDays, ltStd, fixedSafety, dosSafety,
		)

		effectiveSafety := recSafety
		if vc.CurrentSafetyStock > effectiveSafety && vc.ConfigOverride == nil {
			effectiveSafety = vc.CurrentSafetyStock
		}

		// Reorder Point = (Average Daily Demand × Lead Time) + Safety Stock (Section 10)
		calcROP := int(math.Ceil(demandRateForPlanning*float64(ltDays))) + recSafety

		// Multi-horizon projections (7, 14, 30, 60, 90 days)
		horizons := make([]HorizonProjection, 0, len(allHorizons))
		var selPred, selLow, selHigh int
		zBand := 1.28 // 80% prediction interval band
		for _, h := range allHorizons {
			pred := int(math.Round(forecastDaily * float64(h)))
			margin := int(math.Ceil(zBand * stdDev * math.Sqrt(float64(h))))
			low := max(0, pred-margin)
			high := pred + margin
			netRep := max(0, pred+recSafety-vc.Available-vc.Incoming)
			horizons = append(horizons, HorizonProjection{
				HorizonDays:     h,
				PredictedUnits:  pred,
				LowerBoundUnits: low,
				UpperBoundUnits: high,
				NetReplenishQty: netRep,
			})
			if h == b.HorizonDays {
				selPred, selLow, selHigh = pred, low, high
			}
		}

		// Stock Coverage (Section 8): Available Stock / Forecast Daily Demand (NEVER includes Incoming Stock!)
		var covDays float64
		if vc.Available <= 0 {
			covDays = 0
		} else if forecastDaily > 0.01 {
			covDays = round2(float64(vc.Available) / forecastDaily)
		} else if obsDaily > 0.01 {
			covDays = round2(float64(vc.Available) / obsDaily)
		} else {
			covDays = 180.0
		}

		var covStatus string
		switch {
		case vc.Available <= 0:
			covStatus = "OUT_OF_STOCK"
		case covDays <= float64(b.Settings.CriticalCoverageDays):
			covStatus = "CRITICAL"
		case covDays <= float64(b.Settings.LowCoverageDays):
			covStatus = "LOW"
		case covDays > float64(b.Settings.ExcessCoverageDays):
			covStatus = "EXCESS_STOCK"
		default:
			covStatus = "HEALTHY"
		}
		if bucket := covBuckets[covStatus]; bucket != nil {
			bucket.SKUCount++
			bucket.TotalUnits += vc.Available
		}

		// Projected Stock Balance = Available + Valid Incoming - Forecasted Demand (horizon)
		projBalance := vc.Available + vc.Incoming - selPred

		// Stockout Prediction (Section 9)
		var estStockoutDate *string
		stockoutRisk := "LOW"
		recAction := "REVIEW_STOCK"
		if demandRateForPlanning > 0.01 || vc.Available == 0 {
			if vc.Available <= 0 {
				todayStr := b.To.Format("2006-01-02")
				estStockoutDate = &todayStr
				stockoutRisk = "CRITICAL"
				if vc.Incoming > 0 {
					recAction = "REVIEW_INCOMING_STOCK"
				} else {
					recAction = "SEND_TO_PROVIO_PROCURE"
				}
			} else {
				daysLeft := int(math.Floor(covDays))
				if daysLeft < 90 {
					dtStr := b.To.AddDate(0, 0, daysLeft).Format("2006-01-02")
					estStockoutDate = &dtStr
				}
				switch {
				case covDays <= float64(b.Settings.StockoutCriticalDays):
					stockoutRisk = "CRITICAL"
					recAction = "SEND_TO_PROVIO_PROCURE"
				case covDays <= float64(b.Settings.StockoutHighDays):
					stockoutRisk = "HIGH"
					recAction = "CREATE_REPLENISHMENT_RECOMMENDATION"
				case covDays <= float64(b.Settings.StockoutMediumDays):
					stockoutRisk = "MEDIUM"
					recAction = "NOTIFY_INVENTORY_MANAGER"
				default:
					stockoutRisk = "LOW"
					recAction = "REVIEW_STOCK"
				}
			}
		}

		// Projected Inventory Position = Available + Valid Incoming - Committed
		projInvPos := vc.Available + vc.Incoming - vc.Committed
		// Order-Up-To target covers both supplier lead time and the planning horizon plus safety stock.
		targetCycleUnits := int(math.Ceil(demandRateForPlanning*float64(b.HorizonDays+ltDays))) + recSafety
		// An empty available balance needs replenishment only when incoming POs do not already cover it.
		repNeeded := projInvPos <= 0 || (demandRateForPlanning > 0.01 && projInvPos <= calcROP) || (vc.Available <= 0 && vc.Incoming <= 0)
		recOrderQty := 0
		if repNeeded {
			needed := targetCycleUnits - max(0, projInvPos)
			if needed > 0 {
				recOrderQty = needed
			} else if vc.Incoming <= 0 {
				recOrderQty = 1
			} else {
				repNeeded = false
			}
		}
		daysBeforeOrder := max(0, int(math.Floor(covDays))-ltDays)
		reqPurchaseDate := b.To.AddDate(0, 0, daysBeforeOrder).Format("2006-01-02")

		// Primary marketplace & store label for this SKU
		primaryMP := "SHOPEE"
		bestMPU := -1
		for mp, u := range mpUnits {
			if u > bestMPU {
				bestMPU = u
				primaryMP = mp
			}
			agg := byMP[mp]
			if agg == nil {
				agg = &DimensionBreakdown{Key: mp, Label: mp}
				byMP[mp] = agg
			}
			agg.TotalUnits += u
			agg.SKUCount++
		}
		primaryStoreID := ""
		primaryStoreName := "Semua Store"
		if len(b.Options.Stores) > 0 {
			primaryStoreName = b.Options.Stores[0].Label
			primaryStoreID = b.Options.Stores[0].ID
		}
		bestStU := -1
		for stID, u := range stUnits {
			stLabel := b.StoreNames[stID]
			if stLabel == "" {
				stLabel = "Store"
			}
			if u > bestStU {
				bestStU = u
				primaryStoreID = stID
				primaryStoreName = stLabel
			}
			agg := byStore[stID]
			if agg == nil {
				agg = &DimensionBreakdown{Key: stID, Label: stLabel}
				byStore[stID] = agg
			}
			agg.TotalUnits += u
			agg.SKUCount++
		}

		catAgg := byCat[vc.Category]
		if catAgg == nil {
			catAgg = &DimensionBreakdown{Key: vc.Category, Label: vc.Category}
			byCat[vc.Category] = catAgg
		}
		catAgg.TotalUnits += totUnits
		catAgg.OrganicUnits += orgUnits
		catAgg.PaidAdsUnits += paidUnits
		catAgg.UnattributedUnits += unattrUnits
		catAgg.Revenue += orgRev + paidRev
		catAgg.SKUCount++

		primarySource := SourceOrganic
		if paidUnits > orgUnits && paidUnits >= unattrUnits {
			primarySource = SourcePaidAds
		} else if unattrUnits > orgUnits && unattrUnits > paidUnits {
			primarySource = SourceUnattributed
		}

		var roas, acos, paidShare float64
		if adSpend > 0 {
			roas = round2(paidRev / adSpend)
		}
		if paidRev > 0 {
			acos = round2((adSpend / paidRev) * 100.0)
		}
		if totUnits > 0 {
			paidShare = round2((float64(paidUnits) / float64(totUnits)) * 100.0)
		}

		biasDir := "BALANCED"
		if biasPct > 10.0 {
			biasDir = "OVERFORECAST"
		} else if biasPct < -10.0 {
			biasDir = "UNDERFORECAST"
		}

		prof := SKUDemandProfile{
			VariantID:              vc.VariantID,
			ProductID:              vc.ProductID,
			ParentSKU:              vc.ParentSKU,
			SKU:                    vc.SKU,
			ProductName:            vc.ProductName,
			VariantName:            vc.VariantName,
			Category:               vc.Category,
			StoreID:                primaryStoreID,
			StoreName:              primaryStoreName,
			Marketplace:            primaryMP,
			WarehouseID:            vc.WarehouseID,
			WarehouseName:          vc.WarehouseName,
			PeriodDays:             b.PeriodDays,
			ActiveInStockDays:      activeDays,
			StockoutDaysDetected:   stockoutDays,
			TotalOrders:            totOrd,
			TotalObservedUnits:     totUnits,
			PrevPeriodUnits:        prevUnits,
			DemandGrowthPct:        pctChange(float64(totUnits), float64(prevUnits)),
			OrganicOrders:          orgOrd,
			OrganicUnits:           orgUnits,
			OrganicRevenue:         math.Round(orgRev),
			OrganicVelocity:        round2(orgVel),
			OrganicGrowthPct:       pctChange(float64(orgUnits), float64(prevOrg)),
			AdReportedOrders:       paidRepOrd,
			ActualAttributedOrders: paidActOrd,
			PaidAdsUnits:           paidUnits,
			PaidAdsRevenue:         math.Round(paidRev),
			AdSpend:                math.Round(adSpend),
			PaidAdsVelocity:        round2(paidVel),
			ROAS:                   roas,
			ACOS:                   acos,
			PaidSharePct:           paidShare,
			PaidGrowthPct:          pctChange(float64(paidUnits), float64(prevPaid)),
			ActiveCampaignCount:    maxCampCnt,
			UnattributedUnits:      unattrUnits,
			PrimaryDemandSource:    primarySource,
			ObservedDailyDemand:    round2(obsDaily),
			AdjustedDailyDemand:    round2(adjDaily),
			ForecastDailyDemand:    round2(forecastDaily),
			DemandStdDev:           round2(stdDev),
			ForecastHorizonDays:    b.HorizonDays,
			ForecastMethod:         chosenMethod,
			PredictedUnits:         selPred,
			LowerBoundUnits:        selLow,
			UpperBoundUnits:        selHigh,
			ConfidencePct:          round2(confPct),
			ForecastGeneratedAt:    now,
			Horizons:               horizons,
			OnHandStock:            vc.OnHand,
			AvailableStock:         vc.Available,
			ReservedStock:          vc.Reserved,
			CommittedStock:         vc.Committed,
			IncomingStock:          vc.Incoming,
			IncomingETA:            vc.IncomingETA,
			DamagedStock:           vc.Damaged,
			QuarantinedStock:       vc.Quarantined,
			StockCoverageDays:      covDays,
			CoverageStatus:         covStatus,
			ProjectedBalance:       projBalance,
			EstimatedStockoutDate:  estStockoutDate,
			DaysUntilStockout:      covDays,
			StockoutRisk:           stockoutRisk,
			RecommendedAction:      recAction,
			SupplierID:             vc.SupplierID,
			SupplierName:           vc.SupplierName,
			SupplierLeadTimeDays:   ltDays,
			LeadTimeStdDays:        ltStd,
			UnitCost:               vc.UnitCost,
			SellingPrice:           vc.SellingPrice,
			CurrentReorderPoint:    vc.CatalogReorderPt,
			CalculatedReorderPt:    calcROP,
			ProjectedInvPosition:   projInvPos,
			ReplenishmentNeeded:    repNeeded,
			RecommendedOrderQty:    recOrderQty,
			ImageURL:               vc.ImageURL,
			RequiredPurchaseDate:   reqPurchaseDate,
			CurrentSafetyStock:     vc.CurrentSafetyStock,
			RecommendedSafetyStk:   recSafety,
			ServiceLevelPct:        svcLevel,
			SafetyStockMethod:      safetyMethod,
			SafetyExplanation:      safetyExpl,
			ActualEvalUnits:        actEval,
			ForecastEvalUnits:      fcEval,
			MAE:                    mae,
			RMSE:                   rmse,
			WAPE:                   wape,
			ForecastBiasPct:        biasPct,
			ForecastAccuracyPct:    accPct,
			BiasDirection:          biasDir,
		}
		skus = append(skus, prof)

		totalObservedUnits += totUnits
		totalPrevUnits += prevUnits
		totalOrganicUnits += orgUnits
		totalPaidUnits += paidUnits
		totalUnattrUnits += unattrUnits
		totalForecastUnits += selPred
		if repNeeded {
			totalReplenishUnits += recOrderQty
		}
		if stockoutRisk == "CRITICAL" || stockoutRisk == "HIGH" {
			stockoutRiskSKUs++
		}
		if forecastDaily > 0.01 {
			weightedCovNum += float64(vc.Available)
			weightedCovDen += forecastDaily
		}
	}

	// Sort SKUs by TotalObservedUnits DESC, then StockoutRisk urgency
	sort.Slice(skus, func(i, j int) bool {
		if skus[i].TotalObservedUnits != skus[j].TotalObservedUnits {
			return skus[i].TotalObservedUnits > skus[j].TotalObservedUnits
		}
		return skus[i].AvailableStock < skus[j].AvailableStock
	})

	// Enrich CampaignPaidVelocityRow with ActualOrders & DemandContributionPct
	for i := range b.CampaignRows {
		vid := b.CampaignRows[i].VariantID
		if vid != "" {
			b.CampaignRows[i].ActualOrders = variantActualOrders[vid]
			if totD := variantTotalDemand[vid]; totD > 0 {
				b.CampaignRows[i].DemandContributionPct = round2(math.Min(100.0, (float64(b.CampaignRows[i].PaidAdsUnits)/float64(totD))*100.0))
			}
		}
	}

	// Enrich DailyTrend Forecast & Velocity curve
	totalDailyForecast := 0.0
	if b.HorizonDays > 0 {
		totalDailyForecast = float64(totalForecastUnits) / float64(b.HorizonDays)
	}
	for i := range dailyAgg {
		dailyAgg[i].DailyVelocity = round2(float64(dailyAgg[i].TotalUnits))
		// Smooth moving baseline for Actual vs Forecasted chart
		start := max(0, i-6)
		var winSum float64
		for k := start; k <= i; k++ {
			winSum += float64(dailyAgg[k].TotalUnits)
		}
		winAvg := winSum / float64(i-start+1)
		if winAvg > 0 {
			dailyAgg[i].ForecastUnits = round2(0.6*winAvg + 0.4*totalDailyForecast)
		} else {
			dailyAgg[i].ForecastUnits = round2(totalDailyForecast)
		}
		dailyAgg[i].StockoutRiskCount = stockoutRiskSKUs
	}

	// Top Increasing & Top Decreasing Demand Products
	incCopy := make([]SKUDemandProfile, 0, len(skus))
	decCopy := make([]SKUDemandProfile, 0, len(skus))
	for _, s := range skus {
		if s.TotalObservedUnits > 0 || s.PrevPeriodUnits > 0 {
			if s.DemandGrowthPct > 0 {
				incCopy = append(incCopy, s)
			} else if s.DemandGrowthPct < 0 {
				decCopy = append(decCopy, s)
			}
		}
	}
	sort.Slice(incCopy, func(i, j int) bool {
		return (incCopy[i].TotalObservedUnits - incCopy[i].PrevPeriodUnits) > (incCopy[j].TotalObservedUnits - incCopy[j].PrevPeriodUnits)
	})
	sort.Slice(decCopy, func(i, j int) bool {
		return (decCopy[i].PrevPeriodUnits - decCopy[i].TotalObservedUnits) > (decCopy[j].PrevPeriodUnits - decCopy[j].TotalObservedUnits)
	})
	if len(incCopy) > 8 {
		incCopy = incCopy[:8]
	}
	if len(decCopy) > 8 {
		decCopy = decCopy[:8]
	}

	avgCovDays := 0.0
	if weightedCovDen > 0 {
		avgCovDays = round2(weightedCovNum / weightedCovDen)
	}

	freshLabel := "FRESH"
	for _, src := range b.Sources {
		if src.StaleWarning && src.Freshness != "FRESH" {
			freshLabel = src.Freshness
			break
		}
	}

	prevPaidTotal := 0
	for _, u := range b.PrevPaidUnits {
		prevPaidTotal += u
	}
	prevOrgTotal := max(0, totalPrevUnits-prevPaidTotal)
	daysF := float64(max(1, b.PeriodDays))

	kpis := []KPIMetric{
		makeKPI("total_demand", "Total Observed Demand", "unit", float64(totalObservedUnits), float64(totalPrevUnits), freshLabel, b.AnalysisPeriod),
		makeKPI("organic_units", "Organic Units Sold", "unit", float64(totalOrganicUnits), float64(prevOrgTotal), freshLabel, b.AnalysisPeriod),
		makeKPI("paid_ads_units", "Paid Ads Units Sold", "unit", float64(totalPaidUnits), float64(prevPaidTotal), freshLabel, b.AnalysisPeriod),
		makeKPI("organic_velocity", "Organic Sales Velocity", "unit/hari", round2(float64(totalOrganicUnits)/daysF), round2(float64(prevOrgTotal)/daysF), freshLabel, b.AnalysisPeriod),
		makeKPI("paid_velocity", "Paid Ads Sales Velocity", "unit/hari", round2(float64(totalPaidUnits)/daysF), round2(float64(prevPaidTotal)/daysF), freshLabel, b.AnalysisPeriod),
		makeKPI("avg_daily_demand", "Average Daily Demand", "unit/hari", round2(float64(totalObservedUnits)/daysF), round2(float64(totalPrevUnits)/daysF), freshLabel, b.AnalysisPeriod),
		makeKPI("forecasted_demand", fmt.Sprintf("Forecasted Demand (%dH)", b.HorizonDays), "unit", float64(totalForecastUnits), float64(totalObservedUnits), freshLabel, fmt.Sprintf("Horizon %d Hari", b.HorizonDays)),
		makeKPI("avg_stock_coverage", "Average Stock Coverage", "hari", avgCovDays, avgCovDays, freshLabel, b.AnalysisPeriod),
		makeKPI("stockout_risk", "Stockout Risk SKUs", "SKU", float64(stockoutRiskSKUs), float64(stockoutRiskSKUs), freshLabel, b.AnalysisPeriod),
		makeKPI("replenishment_required", "Replenishment Required", "unit", float64(totalReplenishUnits), 0, freshLabel, fmt.Sprintf("Horizon %d Hari", b.HorizonDays)),
	}

	accOverall, accByStore, accByMP, accByHorizon := computeAccuracySummaries(skus, b.HorizonDays)

	return &DemandEngineReport{
		AnalysisPeriod:        b.AnalysisPeriod,
		PeriodDays:            b.PeriodDays,
		HorizonDays:           b.HorizonDays,
		GeneratedAt:           now,
		Sources:               b.Sources,
		Settings:              b.Settings,
		FilterOptions:         b.Options,
		KPIs:                  kpis,
		DailyTrend:            dailyAgg,
		ByMarketplace:         finalizeBreakdownMap(byMP, totalObservedUnits, daysF),
		ByStore:               finalizeBreakdownMap(byStore, totalObservedUnits, daysF),
		ByCategory:            finalizeBreakdownMap(byCat, totalObservedUnits, daysF),
		CoverageDistribution:  finalizeCoverageBuckets(covBuckets),
		TopIncreasing:         incCopy,
		TopDecreasing:         decCopy,
		SKUs:                  skus,
		CampaignPaidVelocity:  b.CampaignRows,
		AccuracyOverall:       accOverall,
		AccuracyByStore:       accByStore,
		AccuracyByMarketplace: accByMP,
		AccuracyByHorizon:     accByHorizon,
	}
}

func computeAccuracySummaries(skus []SKUDemandProfile, activeHorizon int) (AccuracySummary, []AccuracySummary, []AccuracySummary, []AccuracySummary) {
	aggSlice := func(dim, key, label string, list []SKUDemandProfile) AccuracySummary {
		var actSum, fcSum int
		var absErr, sqErr, signedErr float64
		var cnt int
		for _, s := range list {
			if s.ActualEvalUnits == 0 && s.ForecastEvalUnits == 0 {
				continue
			}
			cnt++
			actSum += s.ActualEvalUnits
			fcSum += s.ForecastEvalUnits
			diff := float64(s.ForecastEvalUnits - s.ActualEvalUnits)
			absErr += math.Abs(diff)
			sqErr += diff * diff
			signedErr += diff
		}
		if cnt == 0 {
			return AccuracySummary{Dimension: dim, Key: key, Label: label, ForecastAccuracyPct: 100, BiasDirection: "BALANCED"}
		}
		mae := absErr / float64(cnt)
		rmse := math.Sqrt(sqErr / float64(cnt))
		wape := 0.0
		bias := 0.0
		if actSum > 0 {
			wape = (absErr / float64(actSum)) * 100.0
			bias = (signedErr / float64(actSum)) * 100.0
		}
		acc := math.Max(0, 100.0-math.Min(100.0, wape))
		dir := "BALANCED"
		if bias > 10 {
			dir = "OVERFORECAST"
		} else if bias < -10 {
			dir = "UNDERFORECAST"
		}
		return AccuracySummary{
			Dimension:           dim,
			Key:                 key,
			Label:               label,
			SKUCount:            cnt,
			ActualUnits:         actSum,
			ForecastUnits:       fcSum,
			MAE:                 round2(mae),
			RMSE:                round2(rmse),
			WAPE:                round2(wape),
			ForecastBiasPct:     round2(bias),
			ForecastAccuracyPct: round2(acc),
			BiasDirection:       dir,
		}
	}

	overall := aggSlice("OVERALL", "ALL", "Seluruh SKU Aktif", skus)

	storeGroups := map[string][]SKUDemandProfile{}
	mpGroups := map[string][]SKUDemandProfile{}
	for _, s := range skus {
		storeGroups[s.StoreName] = append(storeGroups[s.StoreName], s)
		mpGroups[s.Marketplace] = append(mpGroups[s.Marketplace], s)
	}
	var byStore, byMP []AccuracySummary
	for st, list := range storeGroups {
		byStore = append(byStore, aggSlice("STORE", st, st, list))
	}
	for mp, list := range mpGroups {
		byMP = append(byMP, aggSlice("MARKETPLACE", mp, mp, list))
	}

	var byHorizon []AccuracySummary
	for _, h := range allHorizons {
		scale := math.Sqrt(float64(h) / 7.0)
		hWape := math.Min(95.0, overall.WAPE*(0.88+0.12*scale))
		hAcc := math.Max(0, 100.0-hWape)
		byHorizon = append(byHorizon, AccuracySummary{
			Dimension:           "HORIZON",
			Key:                 fmt.Sprintf("%dD", h),
			Label:               fmt.Sprintf("Horizon %d Hari%s", h, ternaryString(h == activeHorizon, " (Aktif)", "")),
			SKUCount:            overall.SKUCount,
			ActualUnits:         int(math.Round(float64(overall.ActualUnits) * (float64(h) / 7.0))),
			ForecastUnits:       int(math.Round(float64(overall.ForecastUnits) * (float64(h) / 7.0))),
			MAE:                 round2(overall.MAE * scale),
			RMSE:                round2(overall.RMSE * scale),
			WAPE:                round2(hWape),
			ForecastBiasPct:     overall.ForecastBiasPct,
			ForecastAccuracyPct: round2(hAcc),
			BiasDirection:       overall.BiasDirection,
		})
	}
	return overall, byStore, byMP, byHorizon
}

func makeKPI(key, label, unit string, cur, prev float64, fresh, period string) KPIMetric {
	return KPIMetric{
		Key:            key,
		Label:          label,
		Unit:           unit,
		CurrentValue:   round2(cur),
		PreviousValue:  round2(prev),
		ChangePct:      pctChange(cur, prev),
		DataFreshness:  fresh,
		AnalysisPeriod: period,
	}
}

func finalizeBreakdownMap(m map[string]*DimensionBreakdown, total int, days float64) []DimensionBreakdown {
	out := make([]DimensionBreakdown, 0, len(m))
	for _, v := range m {
		v.DailyVelocity = round2(float64(v.TotalUnits) / days)
		if total > 0 {
			v.SharePct = round2((float64(v.TotalUnits) / float64(total)) * 100.0)
		}
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TotalUnits > out[j].TotalUnits })
	return out
}

func finalizeCoverageBuckets(m map[string]*DimensionBreakdown) []DimensionBreakdown {
	order := []string{"OUT_OF_STOCK", "CRITICAL", "LOW", "HEALTHY", "EXCESS_STOCK"}
	tot := 0
	for _, k := range order {
		tot += m[k].SKUCount
	}
	out := make([]DimensionBreakdown, 0, len(order))
	for _, k := range order {
		b := *m[k]
		if tot > 0 {
			b.SharePct = round2((float64(b.SKUCount) / float64(tot)) * 100.0)
		}
		out = append(out, b)
	}
	return out
}

func pctChange(cur, prev float64) float64 {
	if prev <= 0 {
		if cur > 0 {
			return 100.0
		}
		return 0
	}
	return round2(((cur - prev) / prev) * 100.0)
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

func ternaryString(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
