package growth

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"sentrix/api/internal/domain/settlement"
)

// ============================================================================
// Profit Optimization Intelligence (Section 7)
//
// Maximizes sustainable net advertising profit across campaigns subject to:
//   - Total Marketing Budget ceiling
//   - Minimum Profit Margin & Minimum ROAS
//   - Available Stock fulfillment ceiling (Incoming Stock excluded)
//   - Maximum Stock Coverage & Business Policy
//   - Non-linear diminishing marginal returns: Rev(B) = R0 * (B / B0)^alpha
// ============================================================================

const diminishingAlpha = 0.72

// breakEvenROAS is the ROAS, as Shopee shows it, at which the margin of the sales just
// pays for the ads and their PPN.
func breakEvenROAS(marginRatio float64) float64 {
	return math.Round(settlement.AdsCost(1)/marginRatio*100) / 100
}

func (m *Module) SimulateProfitOptimization(ctx context.Context, merchantID string, in ProfitOptimizationInput) (ProfitOptimizationResult, error) {
	res, _, err := m.simulateProfitOptimization(ctx, merchantID, in)
	return res, err
}

// simulateProfitOptimization also returns the campaigns' contexts by campaign id.
func (m *Module) simulateProfitOptimization(ctx context.Context, merchantID string, in ProfitOptimizationInput) (ProfitOptimizationResult, map[string]UnifiedIntelligenceContext, error) {
	if in.PeriodDays <= 0 || in.PeriodDays > 180 {
		in.PeriodDays = 30
	}
	if in.HorizonDays <= 0 || in.HorizonDays > 90 {
		in.HorizonDays = 14
	}
	rules, _ := m.ListRules(ctx, merchantID)
	baseRule := DefaultAutomationRule(merchantID)
	for _, r := range rules {
		if r.IsActive && r.ScopeType == "SELLER" {
			baseRule = r
			break
		}
	}
	if in.MinProfitMarginPct <= 0 {
		in.MinProfitMarginPct = baseRule.MinProfitMarginPct
	}
	if in.MinROAS <= 0 {
		in.MinROAS = baseRule.MinROAS
	}
	if in.MaxStockCoverageDays <= 0 {
		in.MaxStockCoverageDays = float64(baseRule.MaxStockCoverageDays)
	}

	contexts, periodStr, err := m.BuildUnifiedContexts(ctx, merchantID, in.StoreID, in.PeriodDays)
	if err != nil {
		return ProfitOptimizationResult{}, nil, err
	}

	// Filter to active or historically active campaigns so the simulation focuses on live portfolio
	type optState struct {
		u                  UnifiedIntelligenceContext
		baseDaily          float64
		baseROAS           float64
		adjHPP             float64
		marginRatio        float64
		breakevenROAS      float64
		sellingPrice       float64
		maxStockDaily      float64 // daily budget ceiling imposed by AvailableStock
		maxRuleDaily       float64
		allocDaily         float64
		eligible           bool
		stockCapped        bool
		pauseReason        string
		unconstrainedDaily float64
	}

	var states []*optState
	var curDailySum float64

	for _, u := range contexts {
		isOngoing := strings.EqualFold(u.CampaignStatus, "ongoing")
		if !isOngoing && u.Insight.AdSpend <= 0 {
			continue
		}
		b0 := u.CurrentDailyBudget
		if b0 <= 0 {
			b0 = 30000
		}
		if isOngoing {
			curDailySum += b0
		}

		adjHPP := u.Procure.FinalHPP * (1.0 + in.SimulatedHPPDeltaPct/100.0)
		price := u.Insight.SellingPrice
		marginRatio := 0.0
		beROAS := 99.99
		if u.Procure.Meta.Available && adjHPP > 0 && price > 0 {
			fee := price * (u.Insight.EffectivePlatformFeePct / 100.0)
			marginRatio = (price - adjHPP - fee) / price
			if marginRatio > 0.01 {
				beROAS = breakEvenROAS(marginRatio)
			}
		} else {
			marginRatio = 0.20
			beROAS = breakEvenROAS(marginRatio)
		}

		histROAS := u.Insight.ROAS
		if histROAS <= 0 && u.Insight.ProductConfirmedOrders > 0 {
			histROAS = baseRule.MinROAS
		}

		st := &optState{
			u:             u,
			baseDaily:     b0,
			baseROAS:      histROAS,
			adjHPP:        math.Round(adjHPP),
			marginRatio:   marginRatio,
			breakevenROAS: beROAS,
			sellingPrice:  price,
			maxRuleDaily:  math.Min(baseRule.MaxDailyBudget, roundBudget5k(b0*1.60)),
		}
		if st.maxRuleDaily < 50000 {
			st.maxRuleDaily = 75000
		}

		// Stock-based daily budget ceiling over HorizonDays (never counts IncomingStock!)
		if u.Sentrix.Meta.Available {
			if u.Sentrix.AvailableStock <= 0 {
				st.eligible = false
				st.pauseReason = "Available Stock 0 pcs (Out of Stock)"
			} else if price > 0 && histROAS > 0 {
				maxSellableRev := float64(u.Sentrix.AvailableStock) * price
				maxTotalSpend := maxSellableRev / histROAS
				st.maxStockDaily = math.Max(25000, roundBudget5k(maxTotalSpend/float64(in.HorizonDays)))
			} else {
				st.maxStockDaily = st.maxRuleDaily
			}
		} else {
			st.maxStockDaily = roundBudget5k(b0) // unmapped inventory: do not scale above baseline
		}

		// Eligibility check for positive sustainable profit
		if st.pauseReason == "" {
			switch {
			case marginRatio*100.0 < in.MinProfitMarginPct:
				st.eligible = false
				st.pauseReason = fmt.Sprintf("Contribution Margin %.1f%% < batas minimum %.1f%%", marginRatio*100.0, in.MinProfitMarginPct)
			case histROAS <= 0 || histROAS < math.Max(in.MinROAS*0.75, beROAS):
				st.eligible = false
				st.pauseReason = fmt.Sprintf("ROAS %.2fx di bawah Break-even/Minimum (%.2fx)", histROAS, math.Max(in.MinROAS, beROAS))
			default:
				st.eligible = true
				st.allocDaily = 25000 // minimum viable daily slot for profitable campaigns
			}
		}

		// Compute unconstrained profit-optimal daily budget (ignoring stock cap) to detect Lost Sales from Stock Cap!
		if st.eligible && histROAS > 0 && marginRatio > 0 {
			// With t = what one rupiah of ads costs including PPN:
			// d/dB [ R0 * (B/B0)^alpha * marginRatio - t*B ] = 0, where R0 = B0 * histROAS
			// => (B/B0)^(1-alpha) = alpha * histROAS * marginRatio / t
			ratio := math.Pow(diminishingAlpha*histROAS*marginRatio/settlement.AdsCost(1), 1.0/(1.0-diminishingAlpha))
			st.unconstrainedDaily = math.Min(st.maxRuleDaily, roundBudget5k(b0*ratio))
		}

		states = append(states, st)
	}

	if in.TotalDailyBudget <= 0 {
		if curDailySum > 0 {
			in.TotalDailyBudget = roundBudget5k(curDailySum)
		} else {
			in.TotalDailyBudget = 750000
		}
	}

	// Water-filling marginal profit maximization in Rp 5,000 steps
	const step = 5000.0
	var allocatedSum float64
	for _, st := range states {
		if st.eligible {
			allocatedSum += st.allocDaily
		}
	}
	// If initial minimums exceed TotalDailyBudget, keep highest-margin-ROAS campaigns first
	if allocatedSum > in.TotalDailyBudget {
		sort.Slice(states, func(i, j int) bool {
			return states[i].baseROAS*states[i].marginRatio > states[j].baseROAS*states[j].marginRatio
		})
		allocatedSum = 0
		for _, st := range states {
			if !st.eligible {
				continue
			}
			if allocatedSum+25000 <= in.TotalDailyBudget {
				allocatedSum += 25000
			} else {
				st.allocDaily = 0
			}
		}
	}

	profitAtDaily := func(st *optState, dailyB float64) (spendH, revH, profH float64) {
		if dailyB <= 0 || st.baseROAS <= 0 {
			return 0, 0, 0
		}
		spendH = dailyB * float64(in.HorizonDays)
		baseSpendH := st.baseDaily * float64(in.HorizonDays)
		baseRevH := baseSpendH * st.baseROAS
		revH = baseRevH * math.Pow(spendH/math.Max(1, baseSpendH), diminishingAlpha)
		if st.u.Sentrix.Meta.Available && st.sellingPrice > 0 {
			maxRev := float64(st.u.Sentrix.AvailableStock) * st.sellingPrice
			if revH > maxRev {
				revH = maxRev
			}
		}
		profH = revH*st.marginRatio - settlement.AdsCost(spendH)
		return spendH, revH, profH
	}

	for allocatedSum+step <= in.TotalDailyBudget {
		var best *optState
		bestMarginalProfit := 0.0
		for _, st := range states {
			if !st.eligible || st.allocDaily <= 0 {
				continue
			}
			ceiling := math.Min(st.maxRuleDaily, st.maxStockDaily)
			if st.allocDaily+step > ceiling {
				if st.maxStockDaily < st.maxRuleDaily && st.unconstrainedDaily > st.maxStockDaily {
					st.stockCapped = true
				}
				continue
			}
			_, _, pNow := profitAtDaily(st, st.allocDaily)
			_, _, pNext := profitAtDaily(st, st.allocDaily+step)
			dProf := pNext - pNow
			// Stop allocating when marginal advertising profit is no longer positive!
			if dProf > bestMarginalProfit {
				bestMarginalProfit = dProf
				best = st
			}
		}
		if best == nil || bestMarginalProfit <= 250 { // minimum positive marginal return per Rp 5k/day over horizon
			break
		}
		best.allocDaily += step
		allocatedSum += step
	}

	res := ProfitOptimizationResult{
		AnalysisPeriod:        periodStr,
		HorizonDays:           in.HorizonDays,
		DailyBudgetLimit:      in.TotalDailyBudget,
		TotalBudgetLimit:      in.TotalDailyBudget * float64(in.HorizonDays),
		CurrentDailyBudgetSum: math.Round(curDailySum),
		RecommendedDailySum:   math.Round(allocatedSum),
	}

	history, err := m.loadOptimizationHistory(ctx, merchantID)
	if err != nil {
		return ProfitOptimizationResult{}, nil, err
	}
	byCampaign := make(map[string]UnifiedIntelligenceContext, len(states))

	for _, st := range states {
		u := st.u
		byCampaign[u.CampaignUUID] = u
		isOngoing := strings.EqualFold(u.CampaignStatus, "ongoing")
		curDaily := 0.0
		if isOngoing {
			curDaily = st.baseDaily
		}
		curSpend, curRev, curProf := profitAtDaily(st, curDaily)
		recSpend, recRev, recProf := profitAtDaily(st, st.allocDaily)

		res.CurrentExpectedSpend += curSpend
		res.CurrentExpectedRevenue += curRev
		res.CurrentExpectedProfit += curProf
		res.ExpectedAdSpend += recSpend
		res.ExpectedRevenue += recRev
		res.ExpectedAdProfit += recProf

		reqUnits := 0
		if st.sellingPrice > 0 && recRev > 0 {
			reqUnits = int(math.Ceil(recRev / st.sellingPrice))
		}
		res.TotalInventoryRequired += reqUnits

		// Lost sales & lost profit due to stock limitation
		lostUnits := 0
		lostProfit := 0.0
		if st.unconstrainedDaily > st.allocDaily && st.maxStockDaily < st.unconstrainedDaily && st.sellingPrice > 0 {
			st.stockCapped = true
			_, uncRev, uncProf := func() (float64, float64, float64) {
				sp := st.unconstrainedDaily * float64(in.HorizonDays)
				bsp := st.baseDaily * float64(in.HorizonDays)
				rv := (bsp * st.baseROAS) * math.Pow(sp/math.Max(1, bsp), diminishingAlpha)
				return sp, rv, rv*st.marginRatio - settlement.AdsCost(sp)
			}()
			uncUnits := int(math.Ceil(uncRev / st.sellingPrice))
			if uncUnits > u.Sentrix.AvailableStock {
				lostUnits = uncUnits - u.Sentrix.AvailableStock
				if uncProf > recProf {
					lostProfit = math.Round(uncProf - recProf)
				}
			}
		}
		res.TotalLostProfitStockCap += lostProfit

		decision := "MAINTAIN"
		reason := "Alokasi saat ini sudah berada pada titik marginal profit optimal."
		switch {
		case st.allocDaily <= 0:
			decision = "PAUSE"
			reason = st.pauseReason
			if reason == "" {
				reason = "Marginal profit negatif atau kalah prioritas dibanding SKU bermargin tinggi."
			}
			res.LossMakingCampaigns++
		case st.stockCapped:
			decision = "STOCK_CAPPED"
			reason = fmt.Sprintf("Dibatasi kapasitas Available Stock (%d pcs); potensi tambahan %d pcs tertahan stok.", u.Sentrix.AvailableStock, lostUnits)
			res.StockCappedCampaigns++
			res.ProfitableCampaigns++
		case st.allocDaily > curDaily*1.05:
			decision = "SCALE_UP"
			reason = fmt.Sprintf("ROAS %.2fx > Break-even %.2fx, Margin %.1f%%, Stok siap (%d pcs).", st.baseROAS, st.breakevenROAS, st.marginRatio*100, u.Sentrix.AvailableStock)
			res.ProfitableCampaigns++
		case st.allocDaily < curDaily*0.95:
			decision = "REDUCE"
			reason = "Diminishing returns terdeteksi; pengurangan budget meningkatkan net advertising profit."
			res.ProfitableCampaigns++
		default:
			res.ProfitableCampaigns++
		}

		chgPct := 0.0
		if curDaily > 0 {
			chgPct = math.Round(((st.allocDaily-curDaily)/curDaily)*1000) / 10
		} else if st.allocDaily > 0 {
			chgPct = 100.0
		}

		conf := 68.0
		if u.Insight.AdSpend > 0 {
			conf += 10
		}
		if u.Procure.Meta.Available {
			conf += 12
		}
		if u.Sentrix.Meta.Available {
			conf += 8
		}
		risk := "LOW"
		if !u.Procure.Meta.Available || !u.Sentrix.Meta.Available {
			risk = "MEDIUM"
		}
		if decision == "PAUSE" || st.stockCapped {
			risk = "MEDIUM"
		}

		act := planOptimizationAction(u, resolveEffectiveRule(rules, u), st.allocDaily, st.adjHPP, st.marginRatio, conf, history)
		switch act.Kind {
		case OptPause:
			act.ProfitLift = math.Round(-curProf)
			if st.baseROAS <= 0 { // no sales at all: the spend itself is what is saved
				act.ProfitLift = math.Round(settlement.AdsCost(u.Insight.AdSpend) / float64(in.PeriodDays) * float64(in.HorizonDays))
			}
		case OptResume, OptIncrease, OptDecrease, OptManual:
			act.spend, act.revenue, act.profit = profitAtDaily(st, act.Budget)
			act.ProfitLift = math.Round(act.profit - curProf)
			if act.Kind == OptResume && act.ProfitLift <= 0 {
				act.Kind, act.ProfitLift, act.Check = OptBlocked, 0, ""
				act.Reason = "Budget lamanya terlalu besar untuk untung. Kecilkan dulu di Seller Center, baru aktifkan."
			}
		}

		res.Allocations = append(res.Allocations, CampaignAllocationSim{
			Action:                  act,
			CampaignID:              u.CampaignUUID,
			ExternalCampaignID:      u.ExternalCampaignID,
			CampaignName:            u.CampaignName,
			StoreName:               u.StoreName,
			SKU:                     u.SKU,
			ProductName:             u.Sentrix.ProductName,
			Decision:                decision,
			DecisionReason:          reason,
			CurrentDailyBudget:      math.Round(curDaily),
			RecommendedDailyBudget:  math.Round(st.allocDaily),
			BudgetChangePct:         chgPct,
			CurrentPeriodSpend:      math.Round(u.Insight.AdSpend),
			ExpectedAdSpend:         math.Round(recSpend),
			ExpectedRevenue:         math.Round(recRev),
			ExpectedAdProfit:        math.Round(recProf),
			CurrentAdProfit:         math.Round(curProf),
			ProfitLift:              math.Round(recProf - curProf),
			HistoricalROAS:          st.baseROAS,
			BreakevenROAS:           st.breakevenROAS,
			ContributionMarginPct:   math.Round(st.marginRatio*10000) / 100,
			FinalHPP:                st.adjHPP,
			AvailableStock:          u.Sentrix.AvailableStock,
			IncomingStock:           u.Sentrix.IncomingStock,
			InventoryRequiredUnits:  reqUnits,
			LostSalesUnitsFromStock: lostUnits,
			LostProfitFromStock:     lostProfit,
			ConfidencePct:           conf,
			RiskLevel:               risk,
		})
	}

	// Sort allocations by highest ProfitLift, then ExpectedAdProfit
	sort.Slice(res.Allocations, func(i, j int) bool {
		if res.Allocations[i].ProfitLift != res.Allocations[j].ProfitLift {
			return res.Allocations[i].ProfitLift > res.Allocations[j].ProfitLift
		}
		return res.Allocations[i].ExpectedAdProfit > res.Allocations[j].ExpectedAdProfit
	})
	if len(res.Allocations) > 300 {
		res.Allocations = res.Allocations[:300]
	}

	res.CurrentExpectedSpend = math.Round(res.CurrentExpectedSpend)
	res.ExpectedAdSpend = math.Round(res.ExpectedAdSpend)
	res.CurrentExpectedRevenue = math.Round(res.CurrentExpectedRevenue)
	res.ExpectedRevenue = math.Round(res.ExpectedRevenue)
	res.CurrentExpectedProfit = math.Round(res.CurrentExpectedProfit)
	res.ExpectedAdProfit = math.Round(res.ExpectedAdProfit)
	res.NetProfitUplift = math.Round(res.ExpectedAdProfit - res.CurrentExpectedProfit)
	res.TotalLostProfitStockCap = math.Round(res.TotalLostProfitStockCap)
	res.PortfolioRiskLevel = "LOW"
	if res.StockCappedCampaigns > 3 || in.SimulatedHPPDeltaPct >= 10 {
		res.PortfolioRiskLevel = "MEDIUM"
	}
	return res, byCampaign, nil
}
