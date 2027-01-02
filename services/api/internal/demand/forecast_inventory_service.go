package demand

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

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
