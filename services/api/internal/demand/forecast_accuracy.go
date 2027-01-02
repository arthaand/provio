package demand

import (
	"fmt"
	"math"
	"sort"
)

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
