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
