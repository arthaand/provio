package growth

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/settlement"
)

type generatedCandidate struct {
	Ctx                 UnifiedIntelligenceContext
	RecType             string
	ActionType          string
	OperationCode       string
	Priority            string
	RiskLevel           string
	ConfidencePct       float64
	InsightUsed         bool
	ProcureUsed         bool
	SentricUsed         bool
	CurrentDailyBudget  float64
	ProposedDailyBudget float64
	BudgetDeltaPct      float64
	ExpectedAdSpend     float64
	ExpectedRevenue     float64
	ExpectedAdProfit    float64
	ExpectedProfitDelta float64
	BusinessProblem     string
	RootCause           string
	Opportunity         string
	ProposedAction      string
	ExpectedImpact      string
	RiskAssessment      string
	InventoryImpact     string
	GuardrailNotes      string
	CurrentConfig       map[string]any
	ProposedConfig      map[string]any
	Score               float64
}

func formatIDR(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := "Rp" + strings.Join(parts, ".")
	if neg {
		return "-" + out
	}
	return out
}

// shopeeMinAPIDailyBudgetIDR is Shopee Indonesia Open API v2's minimum modifiable daily budget
// for Product Ads (error_daily_budget_range: budget must be >= 100000 IDR or 0 for unlimited).
const shopeeMinAPIDailyBudgetIDR = 100000.0

func roundBudget5k(v float64) float64 {
	if v <= 0 {
		return 0
	}
	return math.Max(shopeeMinAPIDailyBudgetIDR, math.Round(v/5000.0)*5000)
}

// evaluateCampaignContext evaluates the 4 AI dimensions (Advertising Efficiency,
// Product Profitability, Inventory Readiness, Business Growth Opportunity) on one
// UnifiedIntelligenceContext and returns the highest-value actionable candidate.
func evaluateCampaignContext(u UnifiedIntelligenceContext, rule AutomationRule, policy AutomationPolicy) (generatedCandidate, bool) {
	isOngoing := strings.EqualFold(u.CampaignStatus, "ongoing")
	hasSpend := u.Insight.AdSpend > 0
	hasHPP := u.Procure.Meta.Available && u.Procure.FinalHPP > 0 && u.Insight.SellingPrice > 0
	hasStock := u.Sentrix.Meta.Available

	curBudget := u.CurrentDailyBudget
	if curBudget <= 0 {
		curBudget = 35000
	}
	horizon := 14.0 // 14-day forward projection window

	baseConf := 64.0
	if hasSpend {
		baseConf += 12
	}
	if hasHPP {
		baseConf += 12
	}
	if hasStock {
		baseConf += 10
	}
	if u.FreshnessStatus == "FRESH" {
		baseConf += 2
	}
	baseConf = math.Min(98, baseConf)

	curConfig := map[string]any{
		"campaign_id":  u.ExternalCampaignID,
		"status":       u.CampaignStatus,
		"daily_budget": curBudget,
		"bidding_mode": u.BiddingMode,
		"placement":    u.Placement,
	}

	// -------------------------------------------------------------------------
	// 1. PAUSE CAMPAIGN — Out of Stock or Severe Advertising Loss (Section 6C)
	// -------------------------------------------------------------------------
	if isOngoing && hasStock && u.Sentrix.AvailableStock <= 0 && policy.BlockOnZeroAvailableStock {
		savedSpend := curBudget * horizon
		if u.Insight.AdSpend > 0 && u.Insight.ActiveDays > 0 {
			savedSpend = (u.Insight.AdSpend / float64(u.Insight.ActiveDays)) * horizon
		}
		incomingNote := ""
		if u.Sentrix.IncomingStock > 0 {
			incomingNote = fmt.Sprintf(" Terdapat %d pcs Incoming Stock dari PO aktif, namun sesuai kebijakan Sentrix stok incoming tidak dihitung sebagai Available Stock sebelum GRN diposting.", u.Sentrix.IncomingStock)
		}
		return generatedCandidate{
			Ctx:                 u,
			RecType:             RecPauseCampaign,
			ActionType:          "PAUSE_CAMPAIGN",
			OperationCode:       "SHOPEE_ADS_PAUSE_CAMPAIGN",
			Priority:            "CRITICAL",
			RiskLevel:           "HIGH",
			ConfidencePct:       baseConf,
			InsightUsed:         true,
			ProcureUsed:         hasHPP,
			SentricUsed:         true,
			CurrentDailyBudget:  curBudget,
			ProposedDailyBudget: 0,
			BudgetDeltaPct:      -100,
			ExpectedAdSpend:     0,
			ExpectedRevenue:     0,
			ExpectedAdProfit:    0,
			ExpectedProfitDelta: math.Round(settlement.AdsCost(savedSpend)),
			BusinessProblem:     fmt.Sprintf("Kampanye '%s' masih berstatus ONGOING padahal Available Stock di gudang PROViO Sentrix adalah 0 pcs.", u.CampaignName),
			RootCause:           fmt.Sprintf("Stok fisik terpakai/tereservasi habis (On-Hand %d pcs, Reserved %d pcs, Available 0 pcs).%s", u.Sentrix.OnHandStock, u.Sentrix.ReservedStock, incomingNote),
			Opportunity:         fmt.Sprintf("Menghentikan pemborosan biaya iklan sia-sia sebesar ~%s selama 14 hari ke depan sampai stok diterima gudang.", formatIDR(savedSpend)),
			ProposedAction:      "Jeda (PAUSE) kampanye Shopee Ads segera hingga stok jual (Available Stock) kembali di atas batas aman.",
			ExpectedImpact:      fmt.Sprintf("Penghematan langsung biaya iklan %s dan mencegah penalti pembatalan pesanan marketplace.", formatIDR(savedSpend)),
			RiskAssessment:      "Risiko sangat rendah untuk menjeda iklan saat stok kosong; membiarkan aktif justru berisiko rugi klik tanpa konversi.",
			InventoryImpact:     fmt.Sprintf("Available Stock 0 pcs (Reserved %d pcs, Incoming %d pcs) — tidak ada kapasitas pemenuhan.", u.Sentrix.ReservedStock, u.Sentrix.IncomingStock),
			GuardrailNotes:      "Zero Available Stock Guardrail aktif (Incoming Stock dikecualikan dari Available Stock).",
			CurrentConfig:       curConfig,
			ProposedConfig:      map[string]any{"campaign_id": u.ExternalCampaignID, "status": "paused", "daily_budget": 0},
			Score:               1000 + savedSpend/1000,
		}, true
	}

	if (isOngoing || hasSpend) && hasSpend && u.Insight.AdSpend >= 50000 {
		severeLoss := (hasHPP && u.Insight.ActualAdProfit < -35000 && (u.Insight.ROAS < u.Insight.BreakevenROAS*0.75 || u.Insight.ContributionMarginPct <= 0)) ||
			(!hasHPP && u.Insight.AdOrders == 0 && u.Insight.AdSpend >= 90000) ||
			(u.Insight.ROAS > 0 && u.Insight.ROAS < rule.MinROAS*0.55 && u.Insight.AdSpend >= 100000)
		if severeLoss && isOngoing {
			lossPrevented := math.Abs(u.Insight.ActualAdProfit)
			if lossPrevented < settlement.AdsCost(u.Insight.AdSpend)*0.5 {
				lossPrevented = settlement.AdsCost(u.Insight.AdSpend) * 0.6
			}
			problem := fmt.Sprintf("Kampanye membakar biaya iklan %s dengan ROAS %.2fx jauh di bawah ambang sehat.", formatIDR(u.Insight.AdSpend), u.Insight.ROAS)
			cause := fmt.Sprintf("Konversi iklan rendah (%d pesanan dari %d klik, CVR %.2f%%) sehingga pendapatan iklan (%s) tidak menutup biaya klik.", u.Insight.AdOrders, u.Insight.Clicks, u.Insight.ConversionRate, formatIDR(u.Insight.AdRevenue))
			if hasHPP {
				problem = fmt.Sprintf("Kampanye mengalami kerugian iklan bersih %s (Actual ROAS %.2fx vs Break-even ROAS %.2fx).", formatIDR(u.Insight.ActualAdProfit), u.Insight.ROAS, u.Insight.BreakevenROAS)
				cause = fmt.Sprintf("Dengan HPP final %s dan harga jual %s (Contribution Margin %.1f%%), setiap rupiah iklan menghasilkan margin negatif.", formatIDR(u.Procure.FinalHPP), formatIDR(u.Insight.SellingPrice), u.Insight.ContributionMarginPct)
			}
			return generatedCandidate{
				Ctx:                 u,
				RecType:             RecPauseCampaign,
				ActionType:          "PAUSE_CAMPAIGN",
				OperationCode:       "SHOPEE_ADS_PAUSE_CAMPAIGN",
				Priority:            "CRITICAL",
				RiskLevel:           "HIGH",
				ConfidencePct:       baseConf,
				InsightUsed:         true,
				ProcureUsed:         hasHPP,
				SentricUsed:         hasStock,
				CurrentDailyBudget:  curBudget,
				ProposedDailyBudget: 0,
				BudgetDeltaPct:      -100,
				ExpectedAdSpend:     0,
				ExpectedRevenue:     0,
				ExpectedAdProfit:    0,
				ExpectedProfitDelta: math.Round(lossPrevented),
				BusinessProblem:     problem,
				RootCause:           cause,
				Opportunity:         fmt.Sprintf("Menghentikan kebocoran profit ~%s dan mengalihkan budget ke SKU bermargin tinggi.", formatIDR(lossPrevented)),
				ProposedAction:      "Pause kampanye ini dan evaluasi ulang kata kunci, foto utama, serta struktur harga/HPP sebelum diaktifkan kembali.",
				ExpectedImpact:      fmt.Sprintf("Pemulihan net profit langsung sebesar +%s melalui eliminasi rugi iklan.", formatIDR(lossPrevented)),
				RiskAssessment:      "Penurunan impresi berbayar pada SKU yang merugi; trafik organik tetap berjalan normal.",
				InventoryImpact:     inventorySummaryText(u),
				GuardrailNotes:      "Negative Advertising Profit & Sub-Breakeven ROAS Guardrail.",
				CurrentConfig:       curConfig,
				ProposedConfig:      map[string]any{"campaign_id": u.ExternalCampaignID, "status": "paused", "daily_budget": 0},
				Score:               920 + lossPrevented/1000,
			}, true
		}
	}

	// -------------------------------------------------------------------------
	// 2. PROCUREMENT COST ALERT — HPP / Landed Cost Spike (Section 6F)
	// -------------------------------------------------------------------------
	spikeThreshold := policy.HPPSpikeAlertThresholdPct
	if spikeThreshold <= 0 {
		spikeThreshold = 8.0
	}
	if hasHPP && u.Procure.HPPChangePct >= spikeThreshold && (isOngoing || hasSpend) {
		cutPct := math.Min(rule.MaxBudgetDecreasePct, 20.0)
		newBudget := curBudget
		actionCode := "REVIEW_TARGET_ROAS_AND_BUDGET"
		if u.Insight.ROAS < u.Insight.BreakevenROAS*1.15 || u.Insight.ContributionMarginPct < rule.MinProfitMarginPct {
			newBudget = roundBudget5k(curBudget * (1.0 - cutPct/100.0))
			actionCode = "SHOPEE_ADS_UPDATE_DAILY_BUDGET"
		}
		deltaPct := math.Round(((newBudget-curBudget)/curBudget)*1000) / 10
		projSpend := newBudget * horizon
		projRev := projSpend * math.Max(u.Insight.ROAS, 1.5)
		projProfit := projRev*(u.Insight.ContributionMarginPct/100.0) - settlement.AdsCost(projSpend)
		curProjProfit := (curBudget*horizon)*u.Insight.ROAS*(u.Insight.ContributionMarginPct/100.0) - (curBudget * horizon)
		return generatedCandidate{
			Ctx:                 u,
			RecType:             RecProcurementCostAlert,
			ActionType:          "ADJUST_BUDGET_FOR_HPP_SPIKE",
			OperationCode:       actionCode,
			Priority:            "HIGH",
			RiskLevel:           "HIGH",
			ConfidencePct:       baseConf,
			InsightUsed:         true,
			ProcureUsed:         true,
			SentricUsed:         hasStock,
			CurrentDailyBudget:  curBudget,
			ProposedDailyBudget: newBudget,
			BudgetDeltaPct:      deltaPct,
			ExpectedAdSpend:     math.Round(projSpend),
			ExpectedRevenue:     math.Round(projRev),
			ExpectedAdProfit:    math.Round(projProfit),
			ExpectedProfitDelta: math.Round(math.Max(15000, projProfit-curProjProfit)),
			BusinessProblem:     fmt.Sprintf("HPP / Landed Cost SKU %s naik +%.1f%% (dari %s menjadi %s), menggerus margin iklan.", u.SKU, u.Procure.HPPChangePct, formatIDR(u.Procure.PreviousHPP), formatIDR(u.Procure.FinalHPP)),
			RootCause:           fmt.Sprintf("Kenaikan biaya pengadaan terbaru di PROViO Procure (sumber %s) menaikkan Break-even ROAS menjadi %.2fx (Contribution Margin kini %.1f%%).", u.Procure.CostSource, u.Insight.BreakevenROAS, u.Insight.ContributionMarginPct),
			Opportunity:         "Menyesuaikan plafon budget harian & target ROAS sebelum biaya pengadaan baru membuat kampanye merugi.",
			ProposedAction:      fmt.Sprintf("Sesuaikan budget harian dari %s ke %s (%.1f%%) dan naikkan target ROAS minimum ke %.2fx.", formatIDR(curBudget), formatIDR(newBudget), deltaPct, math.Max(rule.MinROAS, u.Insight.BreakevenROAS*1.25)),
			ExpectedImpact:      fmt.Sprintf("Menjaga profitabilitas iklan tetap positif (%s / 14 hari) pasca kenaikan HPP.", formatIDR(projProfit)),
			RiskAssessment:      "Tanpa penyesuaian, ROAS historis yang sebelumnya untung dapat berubah menjadi rugi bersih.",
			InventoryImpact:     inventorySummaryText(u),
			GuardrailNotes:      fmt.Sprintf("HPP Spike Threshold (+%.1f%% >= %.1f%%) terdeteksi dari PROViO Procure.", u.Procure.HPPChangePct, spikeThreshold),
			CurrentConfig:       curConfig,
			ProposedConfig:      map[string]any{"campaign_id": u.ExternalCampaignID, "status": u.CampaignStatus, "daily_budget": newBudget, "required_min_roas": math.Round(u.Insight.BreakevenROAS*1.25*100) / 100},
			Score:               820 + u.Procure.HPPChangePct*5,
		}, true
	}

	// -------------------------------------------------------------------------
	// 3. STOCK-AWARE BUDGET OPTIMIZATION — High ROAS but Tight Stock (Section 6G)
	// -------------------------------------------------------------------------
	if isOngoing && hasSpend && hasStock && curBudget > shopeeMinAPIDailyBudgetIDR && u.Insight.ROAS >= rule.MinROAS &&
		(u.Sentrix.AvailableStock > 0 && (u.Sentrix.AvailableStock < rule.MinAvailableStock || (u.Sentrix.DailySalesVelocity > 0 && u.Sentrix.StockCoverageDays < 10))) {
		safeBudget := roundBudget5k(curBudget * 0.75)
		if safeBudget >= curBudget {
			safeBudget = math.Max(shopeeMinAPIDailyBudgetIDR, roundBudget5k(curBudget-10000))
		}
		deltaPct := math.Round(((safeBudget-curBudget)/curBudget)*1000) / 10
		saved := (curBudget - safeBudget) * horizon
		return generatedCandidate{
			Ctx:                 u,
			RecType:             RecStockAwareOptimization,
			ActionType:          "CAP_BUDGET_BY_STOCK",
			OperationCode:       "SHOPEE_ADS_UPDATE_DAILY_BUDGET",
			Priority:            "HIGH",
			RiskLevel:           "MEDIUM",
			ConfidencePct:       baseConf,
			InsightUsed:         true,
			ProcureUsed:         hasHPP,
			SentricUsed:         true,
			CurrentDailyBudget:  curBudget,
			ProposedDailyBudget: safeBudget,
			BudgetDeltaPct:      deltaPct,
			ExpectedAdSpend:     math.Round(safeBudget * horizon),
			ExpectedRevenue:     math.Round(safeBudget * horizon * u.Insight.ROAS),
			ExpectedAdProfit:    math.Round(estimateProfit(u, safeBudget*horizon, safeBudget*horizon*u.Insight.ROAS)),
			ExpectedProfitDelta: math.Round(math.Max(20000, saved*0.65)),
			BusinessProblem:     fmt.Sprintf("ROAS kampanye tinggi (%.2fx), namun Available Stock tinggal %d pcs (coverage %.1f hari) di bawah batas aman (%d pcs).", u.Insight.ROAS, u.Sentrix.AvailableStock, u.Sentrix.StockCoverageDays, rule.MinAvailableStock),
			RootCause:           fmt.Sprintf("Kecepatan jual %.2f pcs/hari menghabiskan stok lebih cepat daripada jadwal restock (Reserved %d pcs, Incoming %d pcs belum siap jual).", u.Sentrix.DailySalesVelocity, u.Sentrix.ReservedStock, u.Sentrix.IncomingStock),
			Opportunity:         "Menahan laju spend iklan agar stok tidak kehabisan mendadak (stockout) sekaligus menjaga margin tanpa perang CPC.",
			ProposedAction:      fmt.Sprintf("Tahan ekspansi budget dan batasi daily budget dari %s menjadi %s (%.1f%%) serta percepat PO restock di PROViO Procure.", formatIDR(curBudget), formatIDR(safeBudget), deltaPct),
			ExpectedImpact:      fmt.Sprintf("Memperpanjang ketahanan stok hingga barang PO masuk dan menghemat biaya klik berlebih ~%s.", formatIDR(saved)),
			RiskAssessment:      "Menaikkan budget saat stok tipis hanya akan menaikkan CPC tanpa tambahan unit yang bisa dijual.",
			InventoryImpact:     inventorySummaryText(u),
			GuardrailNotes:      "Stock-Aware Cap mencegah scale-up iklan saat Stock Coverage < 10 hari.",
			CurrentConfig:       curConfig,
			ProposedConfig:      map[string]any{"campaign_id": u.ExternalCampaignID, "status": "ongoing", "daily_budget": safeBudget},
			Score:               760 + u.Insight.ROAS*15,
		}, true
	}

	// -------------------------------------------------------------------------
	// 4. HIGH MARGIN PRODUCT PRIORITIZATION (Section 6E)
	// -------------------------------------------------------------------------
	if hasHPP && hasStock && hasSpend &&
		u.Insight.ContributionMarginPct >= math.Max(28.0, rule.MinProfitMarginPct+12.0) &&
		u.Insight.ROAS >= rule.TargetROAS &&
		u.Insight.ActualAdProfit > 0 &&
		u.Sentrix.AvailableStock >= rule.MinAvailableStock*2 &&
		u.Sentrix.StockCoverageDays >= 18 {
		incPct := math.Min(rule.MaxBudgetIncreasePct, 20.0)
		newBudget := math.Min(rule.MaxDailyBudget, roundBudget5k(curBudget*(1.0+incPct/100.0)))
		if newBudget <= curBudget {
			newBudget = math.Min(rule.MaxDailyBudget, curBudget+10000)
		}
		deltaPct := math.Round(((newBudget-curBudget)/curBudget)*1000) / 10
		// Non-linear diminishing returns (alpha = 0.76)
		curSpendH := curBudget * horizon
		newSpendH := newBudget * horizon
		curRevH := curSpendH * u.Insight.ROAS
		newRevH := curRevH * math.Pow(newSpendH/math.Max(1, curSpendH), 0.76)
		curProf := estimateProfit(u, curSpendH, curRevH)
		newProf := estimateProfit(u, newSpendH, newRevH)
		newStatus := "ongoing"
		opCode := "SHOPEE_ADS_PRIORITIZE_HIGH_MARGIN"
		actionVerb := fmt.Sprintf("Prioritaskan budget iklan harian naik +%.1f%% (%s -> %s)", deltaPct, formatIDR(curBudget), formatIDR(newBudget))
		if !isOngoing {
			actionVerb = fmt.Sprintf("Aktifkan kembali (RESUME) & prioritaskan budget harian %s pada kampanye bermargin tinggi ini", formatIDR(newBudget))
		}
		return generatedCandidate{
			Ctx:                 u,
			RecType:             RecHighMarginPrioritization,
			ActionType:          "PRIORITIZE_HIGH_MARGIN_SKU",
			OperationCode:       opCode,
			Priority:            "HIGH",
			RiskLevel:           "LOW",
			ConfidencePct:       baseConf,
			InsightUsed:         true,
			ProcureUsed:         true,
			SentricUsed:         true,
			CurrentDailyBudget:  curBudget,
			ProposedDailyBudget: newBudget,
			BudgetDeltaPct:      deltaPct,
			ExpectedAdSpend:     math.Round(newSpendH),
			ExpectedRevenue:     math.Round(newRevH),
			ExpectedAdProfit:    math.Round(newProf),
			ExpectedProfitDelta: math.Round(math.Max(25000, newProf-curProf)),
			BusinessProblem:     fmt.Sprintf("SKU bermargin kontribusi sangat tinggi (%.1f%%) dengan ROAS %.2fx masih dibatasi budget harian %s.", u.Insight.ContributionMarginPct, u.Insight.ROAS, formatIDR(curBudget)),
			RootCause:           fmt.Sprintf("HPP final kompetitif (%s vs harga jual %s, Break-even ROAS hanya %.2fx) dan stok gudang sangat siap (%d pcs).", formatIDR(u.Procure.FinalHPP), formatIDR(u.Insight.SellingPrice), u.Insight.BreakevenROAS, u.Sentrix.AvailableStock),
			Opportunity:         fmt.Sprintf("Mengamankan tambahan net advertising profit +%s dalam 14 hari dengan risiko stok nol.", formatIDR(math.Max(25000, newProf-curProf))),
			ProposedAction:      actionVerb,
			ExpectedImpact:      fmt.Sprintf("Proyeksi omzet iklan %s dan net advertising profit %s (14 hari).", formatIDR(newRevH), formatIDR(newProf)),
			RiskAssessment:      fmt.Sprintf("Risiko rendah: buffer ROAS %.2fx di atas break-even (%.2fx) dan stok mencukupi %.0f hari.", u.Insight.ROAS-u.Insight.BreakevenROAS, u.Insight.BreakevenROAS, u.Sentrix.StockCoverageDays),
			InventoryImpact:     inventorySummaryText(u),
			GuardrailNotes:      "High-Margin Priority Engine: Margin >= 28%, ROAS >= Target, Coverage >= 18 hari.",
			CurrentConfig:       curConfig,
			ProposedConfig:      map[string]any{"campaign_id": u.ExternalCampaignID, "status": newStatus, "daily_budget": newBudget, "priority_tier": "TIER_1_HIGH_MARGIN"},
			Score:               710 + (newProf-curProf)/1000 + u.Insight.ContributionMarginPct,
		}, true
	}

	// -------------------------------------------------------------------------
	// 5. INCREASE BUDGET — Sustainable Profitable Growth (Section 6A)
	// -------------------------------------------------------------------------
	if isOngoing && hasSpend && hasHPP && hasStock &&
		u.Insight.ActualAdProfit > 0 &&
		u.Insight.ROAS >= math.Max(rule.MinROAS, u.Insight.BreakevenROAS*1.30) &&
		u.Insight.ContributionMarginPct >= rule.MinProfitMarginPct &&
		u.Sentrix.AvailableStock >= rule.MinAvailableStock &&
		u.Sentrix.StockCoverageDays >= 14 {
		stepPct := math.Min(rule.MaxBudgetIncreasePct, 12.0)
		if u.Insight.ROAS >= rule.TargetROAS*1.2 {
			stepPct = math.Min(rule.MaxBudgetIncreasePct, 15.0)
		}
		newBudget := math.Min(rule.MaxDailyBudget, roundBudget5k(curBudget*(1.0+stepPct/100.0)))
		if newBudget > curBudget {
			deltaPct := math.Round(((newBudget-curBudget)/curBudget)*1000) / 10
			curSpendH := curBudget * horizon
			newSpendH := newBudget * horizon
			curRevH := curSpendH * u.Insight.ROAS
			newRevH := curRevH * math.Pow(newSpendH/math.Max(1, curSpendH), 0.74)
			curProf := estimateProfit(u, curSpendH, curRevH)
			newProf := estimateProfit(u, newSpendH, newRevH)
			if newProf > curProf {
				return generatedCandidate{
					Ctx:                 u,
					RecType:             RecIncreaseBudget,
					ActionType:          "INCREASE_DAILY_BUDGET",
					OperationCode:       "SHOPEE_ADS_UPDATE_DAILY_BUDGET",
					Priority:            "MEDIUM",
					RiskLevel:           "LOW",
					ConfidencePct:       baseConf,
					InsightUsed:         true,
					ProcureUsed:         true,
					SentricUsed:         true,
					CurrentDailyBudget:  curBudget,
					ProposedDailyBudget: newBudget,
					BudgetDeltaPct:      deltaPct,
					ExpectedAdSpend:     math.Round(newSpendH),
					ExpectedRevenue:     math.Round(newRevH),
					ExpectedAdProfit:    math.Round(newProf),
					ExpectedProfitDelta: math.Round(newProf - curProf),
					BusinessProblem:     fmt.Sprintf("Kampanye konsisten menghasilkan profit iklan bersih (%s) dengan ROAS %.2fx (di atas Break-even %.2fx), namun ekspansi impresi tertahan plafon harian.", formatIDR(u.Insight.ActualAdProfit), u.Insight.ROAS, u.Insight.BreakevenROAS),
					RootCause:           fmt.Sprintf("CVR %.2f%%, HPP %s, Harga Jual %s (Margin %.1f%%), dan Available Stock %d pcs siap memenuhi kenaikan pesanan.", u.Insight.ConversionRate, formatIDR(u.Procure.FinalHPP), formatIDR(u.Insight.SellingPrice), u.Insight.ContributionMarginPct, u.Sentrix.AvailableStock),
					Opportunity:         fmt.Sprintf("Meningkatkan laba iklan bersih secara bertahap +%s per 14 hari tanpa melampaui kapasitas stok.", formatIDR(newProf-curProf)),
					ProposedAction:      fmt.Sprintf("Naikkan daily budget secara bertahap sebesar +%.1f%% dari %s menjadi %s.", deltaPct, formatIDR(curBudget), formatIDR(newBudget)),
					ExpectedImpact:      fmt.Sprintf("Estimasi tambahan omzet +%s dan tambahan net profit iklan +%s (model diminishing-returns non-linear).", formatIDR(newRevH-curRevH), formatIDR(newProf-curProf)),
					RiskAssessment:      "Kenaikan bertahap 10–15% menjaga stabilitas algoritma CPC Shopee tanpa memicu lonjakan biaya klik.",
					InventoryImpact:     inventorySummaryText(u),
					GuardrailNotes:      "Step-up bertahap <= MaxBudgetIncreasePct dengan validasi stok & margin.",
					CurrentConfig:       curConfig,
					ProposedConfig:      map[string]any{"campaign_id": u.ExternalCampaignID, "status": "ongoing", "daily_budget": newBudget},
					Score:               620 + (newProf-curProf)/1000,
				}, true
			}
		}
	}

	// -------------------------------------------------------------------------
	// 6. DECREASE BUDGET — Thin Margin / Near Breakeven ROAS (Section 6B)
	// -------------------------------------------------------------------------
	if isOngoing && hasSpend && u.Insight.AdSpend >= 30000 && curBudget > shopeeMinAPIDailyBudgetIDR {
		nearBreakeven := (hasHPP && (u.Insight.ActualAdProfit <= 0 || u.Insight.ROAS < u.Insight.BreakevenROAS*1.15 || u.Insight.ContributionMarginPct < rule.MinProfitMarginPct)) ||
			(!hasHPP && u.Insight.ROAS > 0 && u.Insight.ROAS < rule.MinROAS)
		if nearBreakeven {
			cutPct := math.Min(rule.MaxBudgetDecreasePct, 25.0)
			newBudget := roundBudget5k(curBudget * (1.0 - cutPct/100.0))
			if newBudget >= curBudget && curBudget > shopeeMinAPIDailyBudgetIDR {
				newBudget = math.Max(shopeeMinAPIDailyBudgetIDR, curBudget-10000)
			}
			deltaPct := math.Round(((newBudget-curBudget)/curBudget)*1000) / 10
			curSpendH := curBudget * horizon
			newSpendH := newBudget * horizon
			// Cutting inefficient tail clicks improves marginal ROAS (~1.08x)
			improvedROAS := math.Max(u.Insight.ROAS*1.08, 1.2)
			newRevH := newSpendH * improvedROAS
			curProf := estimateProfit(u, curSpendH, curSpendH*u.Insight.ROAS)
			newProf := estimateProfit(u, newSpendH, newRevH)
			gain := math.Max(15000, newProf-curProf)
			return generatedCandidate{
				Ctx:                 u,
				RecType:             RecDecreaseBudget,
				ActionType:          "DECREASE_DAILY_BUDGET",
				OperationCode:       "SHOPEE_ADS_UPDATE_DAILY_BUDGET",
				Priority:            "MEDIUM",
				RiskLevel:           "MEDIUM",
				ConfidencePct:       baseConf,
				InsightUsed:         true,
				ProcureUsed:         hasHPP,
				SentricUsed:         hasStock,
				CurrentDailyBudget:  curBudget,
				ProposedDailyBudget: newBudget,
				BudgetDeltaPct:      deltaPct,
				ExpectedAdSpend:     math.Round(newSpendH),
				ExpectedRevenue:     math.Round(newRevH),
				ExpectedAdProfit:    math.Round(newProf),
				ExpectedProfitDelta: math.Round(gain),
				BusinessProblem:     fmt.Sprintf("Efisiensi biaya iklan menurun (Actual ROAS %.2fx mendekati/di bawah target minimum %.2fx) sehingga laba bersih tipis.", u.Insight.ROAS, rule.MinROAS),
				RootCause:           fmt.Sprintf("CPC rata-rata %s dengan CVR %.2f%% membuat porsi biaya iklan (ACOS %.1f%%) memakan hampir seluruh margin produk.", formatIDR(u.Insight.CPC), u.Insight.ConversionRate, u.Insight.ACOS),
				Opportunity:         fmt.Sprintf("Memangkas klik ekor-panjang berbiaya mahal untuk memperbaiki net profit sebesar +%s.", formatIDR(gain)),
				ProposedAction:      fmt.Sprintf("Kurangi daily budget sebesar %.1f%% dari %s menjadi %s untuk memfokuskan tayangan pada kueri konversi tertinggi.", math.Abs(deltaPct), formatIDR(curBudget), formatIDR(newBudget)),
				ExpectedImpact:      fmt.Sprintf("Penghematan ad spend %s per 14 hari dengan peningkatan efisiensi ROAS.", formatIDR(curSpendH-newSpendH)),
				RiskAssessment:      "Sedikit penurunan tayangan broad match, namun klik berniat beli tinggi tetap terlayani.",
				InventoryImpact:     inventorySummaryText(u),
				GuardrailNotes:      "Thin-Margin / Near-Breakeven Budget Trimming.",
				CurrentConfig:       curConfig,
				ProposedConfig:      map[string]any{"campaign_id": u.ExternalCampaignID, "status": "ongoing", "daily_budget": newBudget},
				Score:               540 + gain/1000,
			}, true
		}
	}

	// -------------------------------------------------------------------------
	// 7. INVENTORY CLEARANCE CAMPAIGN — Overstock + Mandatory Post-Promo Margin Check (Section 6D)
	// -------------------------------------------------------------------------
	if hasStock && hasHPP &&
		(u.Sentrix.OverstockAlert || (u.Sentrix.AvailableStock >= 50 && u.Sentrix.DaysOfInventory > float64(rule.MaxStockCoverageDays))) {
		// Mandatory check: margin after simulated 8% promo discount AND estimated 10% ad ACOS
		promoDiscountPct := 8.0
		estAdCostPct := 10.0
		if u.Insight.ACOS > 0 && u.Insight.ACOS < 25 {
			estAdCostPct = u.Insight.ACOS
		}
		discountedPrice := u.Insight.SellingPrice * (1.0 - promoDiscountPct/100.0)
		feeAfterPromo := discountedPrice * (u.Insight.EffectivePlatformFeePct / 100.0)
		adCostPerUnit := settlement.AdsCost(discountedPrice * (estAdCostPct / 100.0))
		netUnitAfterPromoAndAds := discountedPrice - u.Procure.FinalHPP - feeAfterPromo - adCostPerUnit
		postPromoMarginPct := 0.0
		if discountedPrice > 0 {
			postPromoMarginPct = (netUnitAfterPromoAndAds / discountedPrice) * 100.0
		}

		minPostPromo := policy.ClearanceMinPostPromoMarginPct
		if minPostPromo <= 0 {
			minPostPromo = 5.0
		}
		if postPromoMarginPct >= minPostPromo {
			newBudget := math.Min(rule.MaxDailyBudget, roundBudget5k(math.Max(curBudget*1.15, 45000)))
			deltaPct := math.Round(((newBudget-curBudget)/curBudget)*1000) / 10
			projSpend := newBudget * horizon
			targetClearanceROAS := math.Max(u.Insight.ROAS, 100.0/estAdCostPct)
			projRev := projSpend * targetClearanceROAS
			projProf := projRev * (postPromoMarginPct / 100.0)
			capitalReleased := math.Min(float64(u.Sentrix.AvailableStock)*0.25, projRev/math.Max(1, discountedPrice)) * u.Procure.FinalHPP

			return generatedCandidate{
				Ctx:                 u,
				RecType:             RecInventoryClearance,
				ActionType:          "LAUNCH_CLEARANCE_BOOST",
				OperationCode:       "SHOPEE_ADS_CLEARANCE_BOOST",
				Priority:            "MEDIUM",
				RiskLevel:           "LOW",
				ConfidencePct:       baseConf - 3,
				InsightUsed:         true,
				ProcureUsed:         true,
				SentricUsed:         true,
				CurrentDailyBudget:  curBudget,
				ProposedDailyBudget: newBudget,
				BudgetDeltaPct:      deltaPct,
				ExpectedAdSpend:     math.Round(projSpend),
				ExpectedRevenue:     math.Round(projRev),
				ExpectedAdProfit:    math.Round(projProf),
				ExpectedProfitDelta: math.Round(math.Max(20000, projProf*0.5)),
				BusinessProblem:     fmt.Sprintf("Overstock terdeteksi di PROViO Sentrix: Available Stock %d pcs dengan Days of Inventory %.0f hari (melebihi batas %d hari).", u.Sentrix.AvailableStock, u.Sentrix.DaysOfInventory, rule.MaxStockCoverageDays),
				RootCause:           fmt.Sprintf("Perputaran stok lambat (%.2f pcs/hari) mengikat modal kerja persediaan sebesar %s.", u.Sentrix.DailySalesVelocity, formatIDR(float64(u.Sentrix.AvailableStock)*u.Procure.FinalHPP)),
				Opportunity:         fmt.Sprintf("Validasi margin lulus: setelah simulasi promo %.0f%% + biaya iklan %.1f%%, margin bersih masih positif +%.1f%% (%s/pcs) dan mencairkan modal stok ~%s.", promoDiscountPct, estAdCostPct, postPromoMarginPct, formatIDR(netUnitAfterPromoAndAds), formatIDR(capitalReleased)),
				ProposedAction:      fmt.Sprintf("Aktifkan kampanye percepatan perputaran stok dengan daily budget %s (+ voucher toko maks %.0f%%).", formatIDR(newBudget), promoDiscountPct),
				ExpectedImpact:      fmt.Sprintf("Mempercepat inventory turnover, mencairkan modal HPP ~%s, dan tetap mencetak laba bersih +%s.", formatIDR(capitalReleased), formatIDR(projProf)),
				RiskAssessment:      fmt.Sprintf("Aman dari jual-rugi karena margin pasca-promosi & iklan (%.1f%%) berada di atas ambang minimum %.1f%%.", postPromoMarginPct, minPostPromo),
				InventoryImpact:     inventorySummaryText(u),
				GuardrailNotes:      fmt.Sprintf("Post-Promo & Ad Cost Margin Check LULUS (%.1f%% >= %.1f%%).", postPromoMarginPct, minPostPromo),
				CurrentConfig:       curConfig,
				ProposedConfig:      map[string]any{"campaign_id": u.ExternalCampaignID, "status": "ongoing", "daily_budget": newBudget, "max_promo_discount_pct": promoDiscountPct, "verified_net_margin_pct": math.Round(postPromoMarginPct*100) / 100},
				Score:               460 + float64(u.Sentrix.AvailableStock)*0.4,
			}, true
		}
	}

	return generatedCandidate{}, false
}

func estimateProfit(u UnifiedIntelligenceContext, spend, rev float64) float64 {
	marginRatio := 0.22 // fallback conservative margin only when HPP absent
	if u.Procure.Meta.Available && u.Insight.SellingPrice > 0 {
		marginRatio = u.Insight.ContributionMarginPct / 100.0
	}
	return rev*marginRatio - settlement.AdsCost(spend)
}

func inventorySummaryText(u UnifiedIntelligenceContext) string {
	if !u.Sentrix.Meta.Available {
		return "Data stok gudang PROViO Sentrix: UNAVAILABLE (listing belum terpetakan ke Master SKU)."
	}
	return fmt.Sprintf("Available: %d pcs · Reserved: %d pcs · Incoming: %d pcs · Coverage: %.1f hari (%s)",
		u.Sentrix.AvailableStock, u.Sentrix.ReservedStock, u.Sentrix.IncomingStock, u.Sentrix.StockCoverageDays, u.Sentrix.ReorderStatus)
}

func buildEvidenceList(c generatedCandidate) []EvidenceItem {
	u := c.Ctx
	var ev []EvidenceItem
	numPtr := func(v float64) *float64 { x := v; return &x }

	// PROViO Insight Evidence (always included when InsightUsed)
	if c.InsightUsed {
		m := u.Insight.Meta
		ev = append(ev,
			EvidenceItem{SourceModule: SourceInsight, MetricKey: "ad_spend", MetricLabel: "Ad Spend", MetricValue: formatIDR(u.Insight.AdSpend), NumericValue: numPtr(u.Insight.AdSpend), Unit: "IDR", Availability: "AVAILABLE", SourceSnapshotID: m.SnapshotID, DataFreshness: m.Freshness, AnalysisPeriod: m.AnalysisPeriod, SourceUpdatedAt: m.LastUpdated},
			EvidenceItem{SourceModule: SourceInsight, MetricKey: "ad_revenue", MetricLabel: "Ad Revenue (GMV)", MetricValue: formatIDR(u.Insight.AdRevenue), NumericValue: numPtr(u.Insight.AdRevenue), Unit: "IDR", Availability: "AVAILABLE", SourceSnapshotID: m.SnapshotID, DataFreshness: m.Freshness, AnalysisPeriod: m.AnalysisPeriod, SourceUpdatedAt: m.LastUpdated},
			EvidenceItem{SourceModule: SourceInsight, MetricKey: "roas", MetricLabel: "Actual ROAS", MetricValue: fmt.Sprintf("%.2fx", u.Insight.ROAS), NumericValue: numPtr(u.Insight.ROAS), Unit: "x", Availability: "AVAILABLE", SourceSnapshotID: m.SnapshotID, DataFreshness: m.Freshness, AnalysisPeriod: m.AnalysisPeriod, SourceUpdatedAt: m.LastUpdated},
			EvidenceItem{SourceModule: SourceInsight, MetricKey: "ad_orders", MetricLabel: "Attributed Orders & CVR", MetricValue: fmt.Sprintf("%d pesanan (CVR %.2f%%)", u.Insight.AdOrders, u.Insight.ConversionRate), NumericValue: numPtr(float64(u.Insight.AdOrders)), Unit: "orders", Availability: "AVAILABLE", SourceSnapshotID: m.SnapshotID, DataFreshness: m.Freshness, AnalysisPeriod: m.AnalysisPeriod, SourceUpdatedAt: m.LastUpdated},
		)
		if u.Procure.Meta.Available && u.Insight.SellingPrice > 0 {
			ev = append(ev,
				EvidenceItem{SourceModule: SourceInsight, MetricKey: "actual_ad_profit", MetricLabel: "Actual Advertising Profit", MetricValue: formatIDR(u.Insight.ActualAdProfit), NumericValue: numPtr(u.Insight.ActualAdProfit), Unit: "IDR", Availability: "AVAILABLE", SourceSnapshotID: m.SnapshotID, DataFreshness: m.Freshness, AnalysisPeriod: m.AnalysisPeriod, SourceUpdatedAt: m.LastUpdated},
				EvidenceItem{SourceModule: SourceInsight, MetricKey: "breakeven_roas", MetricLabel: "Break-even ROAS", MetricValue: fmt.Sprintf("%.2fx (Margin %.1f%%)", u.Insight.BreakevenROAS, u.Insight.ContributionMarginPct), NumericValue: numPtr(u.Insight.BreakevenROAS), Unit: "x", Availability: "AVAILABLE", SourceSnapshotID: m.SnapshotID, DataFreshness: m.Freshness, AnalysisPeriod: m.AnalysisPeriod, SourceUpdatedAt: m.LastUpdated},
			)
		} else {
			ev = append(ev, EvidenceItem{SourceModule: SourceInsight, MetricKey: "actual_ad_profit", MetricLabel: "Actual Advertising Profit", MetricValue: "UNAVAILABLE (menunggu HPP Procure)", Availability: "UNAVAILABLE", SourceSnapshotID: m.SnapshotID, DataFreshness: "UNAVAILABLE", AnalysisPeriod: m.AnalysisPeriod})
		}
	}

	// PROViO Procure Evidence
	if c.ProcureUsed {
		pm := u.Procure.Meta
		if pm.Available {
			landedText := "Termasuk dalam HPP Final (" + u.Procure.CostMethod + ")"
			if u.Procure.LastLandedUnitCost > 0 {
				landedText = formatIDR(u.Procure.LastLandedUnitCost) + " (" + u.Procure.CostMethod + ")"
			}
			trendText := "Stabil (0.0%)"
			if u.Procure.HPPChangePct != 0 {
				trendText = fmt.Sprintf("%+.1f%% (sebelumnya %s)", u.Procure.HPPChangePct, formatIDR(u.Procure.PreviousHPP))
			}
			ev = append(ev,
				EvidenceItem{SourceModule: SourceProcure, MetricKey: "final_hpp", MetricLabel: "HPP Final", MetricValue: formatIDR(u.Procure.FinalHPP), NumericValue: numPtr(u.Procure.FinalHPP), Unit: "IDR", Availability: "AVAILABLE", SourceSnapshotID: pm.SnapshotID, DataFreshness: pm.Freshness, AnalysisPeriod: pm.AnalysisPeriod, SourceUpdatedAt: pm.LastUpdated},
				EvidenceItem{SourceModule: SourceProcure, MetricKey: "landed_cost", MetricLabel: "Landed Cost", MetricValue: landedText, Availability: "AVAILABLE", SourceSnapshotID: pm.SnapshotID, DataFreshness: pm.Freshness, AnalysisPeriod: pm.AnalysisPeriod, SourceUpdatedAt: pm.LastUpdated},
				EvidenceItem{SourceModule: SourceProcure, MetricKey: "supplier_cost_trend", MetricLabel: "Supplier Cost / HPP Trend", MetricValue: trendText, NumericValue: numPtr(u.Procure.HPPChangePct), Unit: "%", Availability: "AVAILABLE", SourceSnapshotID: pm.SnapshotID, DataFreshness: pm.Freshness, AnalysisPeriod: pm.AnalysisPeriod, SourceUpdatedAt: pm.LastUpdated},
			)
		}
	}

	// PROViO Sentrix Evidence
	if c.SentricUsed {
		sm := u.Sentrix.Meta
		if sm.Available {
			ev = append(ev,
				EvidenceItem{SourceModule: SourceSentrix, MetricKey: "available_stock", MetricLabel: "Available Stock (Siap Jual)", MetricValue: fmt.Sprintf("%d pcs", u.Sentrix.AvailableStock), NumericValue: numPtr(float64(u.Sentrix.AvailableStock)), Unit: "pcs", Availability: "AVAILABLE", SourceSnapshotID: sm.SnapshotID, DataFreshness: sm.Freshness, AnalysisPeriod: sm.AnalysisPeriod, SourceUpdatedAt: sm.LastUpdated},
				EvidenceItem{SourceModule: SourceSentrix, MetricKey: "reserved_incoming", MetricLabel: "Reserved / Incoming Stock", MetricValue: fmt.Sprintf("Reserved %d pcs · Incoming %d pcs", u.Sentrix.ReservedStock, u.Sentrix.IncomingStock), NumericValue: numPtr(float64(u.Sentrix.ReservedStock)), Unit: "pcs", Availability: "AVAILABLE", SourceSnapshotID: sm.SnapshotID, DataFreshness: sm.Freshness, AnalysisPeriod: sm.AnalysisPeriod, SourceUpdatedAt: sm.LastUpdated},
				EvidenceItem{SourceModule: SourceSentrix, MetricKey: "days_of_inventory", MetricLabel: "Days of Inventory & Coverage", MetricValue: fmt.Sprintf("%.1f hari (%.2f pcs/hari · %s)", u.Sentrix.DaysOfInventory, u.Sentrix.DailySalesVelocity, u.Sentrix.ReorderStatus), NumericValue: numPtr(u.Sentrix.DaysOfInventory), Unit: "days", Availability: "AVAILABLE", SourceSnapshotID: sm.SnapshotID, DataFreshness: sm.Freshness, AnalysisPeriod: sm.AnalysisPeriod, SourceUpdatedAt: sm.LastUpdated},
			)
		}
	}
	return ev
}

// GenerateRecommendations runs multi-source analysis across active/mapped Shopee Ads
// campaigns, supersedes stale unacted recommendations of the same campaign, and
// enqueues every new recommendation into Approval Center (default MANUAL_APPROVAL).
func (m *Module) GenerateRecommendations(ctx context.Context, merchantID, storeFilter, actorUserID string, periodDays, maxToCreate int) ([]Recommendation, error) {
	if periodDays <= 0 {
		periodDays = 30
	}
	if maxToCreate <= 0 || maxToCreate > 60 {
		maxToCreate = 25
	}

	contexts, periodStr, err := m.BuildUnifiedContexts(ctx, merchantID, storeFilter, periodDays)
	if err != nil {
		return nil, err
	}
	rules, _ := m.ListRules(ctx, merchantID)
	policy, _ := m.GetPolicy(ctx, merchantID)

	// Skip campaigns currently sitting in Campaign Review & Funnel Task List (paused & awaiting human review)
	inReviewCamp := map[string]bool{}
	if tRows, tErr := m.pool.Query(ctx, `
		SELECT campaign_id::text
		FROM growth.ads_campaign_review_tasks
		WHERE merchant_id = $1 AND status <> 'RELAUNCHED'`, merchantID); tErr == nil {
		for tRows.Next() {
			var cid string
			if tRows.Scan(&cid) == nil {
				inReviewCamp[cid] = true
			}
		}
		tRows.Close()
	}

	var candidates []generatedCandidate
	for _, u := range contexts {
		if inReviewCamp[u.CampaignUUID] {
			continue
		}
		rule := resolveEffectiveRule(rules, u)
		if cand, ok := evaluateCampaignContext(u, rule, policy); ok {
			if cand.ConfidencePct >= rule.MinDataConfidencePct {
				candidates = append(candidates, cand)
			}
		}
	}

	// Diversify across the 7 recommendation types while prioritizing highest business impact
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Score > candidates[j].Score
	})
	selected := selectBalancedCandidates(candidates, maxToCreate)

	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		for idx, c := range selected {
			u := c.Ctx
			rule := resolveEffectiveRule(rules, u)
			expHours := rule.RecommendationExpirationHours
			if expHours <= 0 {
				expHours = 24
			}
			expiresAt := time.Now().UTC().Add(time.Duration(expHours) * time.Hour)

			recCode := fmt.Sprintf("REC-%s-%03d", time.Now().UTC().Format("060102"), idx+1)
			if _, err := m.insertCandidateTx(ctx, tx, merchantID, actorUserID, recCode, periodStr, expiresAt, c,
				"AI_RECOMMENDATION_ENGINE", "AI_RECOMMENDATION",
				fmt.Sprintf("Rekomendasi %s dibuat otomatis dari Unified Intelligence Context (%s)", c.RecType, periodStr)); err != nil {
				return err
			}
		}

		return m.recordGrowthAuditTx(ctx, tx, merchantID, "", actorUserID, "USER",
			"AI_RECOMMENDATIONS_GENERATED", "recommendations_batch", periodStr,
			nil, map[string]any{"generated_count": len(selected), "analysis_period": periodStr},
			[]string{SourceInsight, SourceProcure, SourceSentrix, SourceShopeeAds})
	})
	if err != nil {
		return nil, err
	}

	return m.ListRecommendations(ctx, merchantID, storeFilter, "", "")
}

// insertCandidateTx stores one candidate as a recommendation with its evidence,
// action and a pending approval request, and returns the approval request's id.
// Anything still pending for the same campaign gives way to it.
func (m *Module) insertCandidateTx(ctx context.Context, tx pgx.Tx, merchantID, actorUserID, recCode, periodStr string,
	expiresAt time.Time, c generatedCandidate, origin, trigger, note string) (string, error) {
	u := c.Ctx

	// Supersede older untouched PENDING_APPROVAL recommendation on the same campaign
	_, _ = tx.Exec(ctx, `
		UPDATE growth.ads_approval_requests
		SET status = 'EXPIRED', updated_at = now()
		WHERE merchant_id = $1 AND campaign_id = $2::uuid AND status = 'PENDING'`,
		merchantID, u.CampaignUUID)
	_, _ = tx.Exec(ctx, `
		UPDATE growth.ads_recommendations
		SET status = 'SUPERSEDED', updated_at = now()
		WHERE merchant_id = $1 AND campaign_id = $2::uuid AND status = 'PENDING_APPROVAL'`,
		merchantID, u.CampaignUUID)

	intelSnapID, campSnapID, err := m.persistSnapshotsTx(ctx, tx, u, trigger)
	if err != nil {
		return "", err
	}

	var beROAS, actROAS any
	if u.Insight.BreakevenROAS > 0 {
		beROAS = u.Insight.BreakevenROAS
	}
	if u.Insight.ROAS > 0 {
		actROAS = u.Insight.ROAS
	}

	var recID string
	err = tx.QueryRow(ctx, `
		INSERT INTO growth.ads_recommendations (
			recommendation_code, merchant_id, seller_store_id, campaign_id,
			product_id, variant_id, sku, intelligence_snapshot_id, campaign_snapshot_id,
			recommendation_type, action_type, priority, risk_level, confidence_pct,
			status, insight_used, procure_used, sentric_used,
			current_daily_budget, proposed_daily_budget, budget_delta_pct,
			expected_ad_spend, expected_revenue, expected_ad_profit, expected_profit_delta,
			breakeven_roas, actual_roas,
			business_problem, root_cause, opportunity, proposed_action, expected_impact, risk_assessment,
			analysis_period, expires_at
		) VALUES (
			$1, $2, NULLIF($3,'')::uuid, $4::uuid,
			NULLIF($5,'')::uuid, NULLIF($6,'')::uuid, NULLIF($7,''), $8::uuid, $9::uuid,
			$10, $11, $12, $13, $14,
			'PENDING_APPROVAL', $15, $16, $17,
			$18, $19, $20,
			$21, $22, $23, $24,
			$25, $26,
			$27, $28, $29, $30, $31, $32,
			$33, $34
		) RETURNING id::text`,
		recCode, merchantID, u.SellerStoreID, u.CampaignUUID,
		u.ProductID, u.VariantID, u.SKU, intelSnapID, campSnapID,
		c.RecType, c.ActionType, c.Priority, c.RiskLevel, c.ConfidencePct,
		c.InsightUsed, c.ProcureUsed, c.SentricUsed,
		c.CurrentDailyBudget, c.ProposedDailyBudget, c.BudgetDeltaPct,
		c.ExpectedAdSpend, c.ExpectedRevenue, c.ExpectedAdProfit, c.ExpectedProfitDelta,
		beROAS, actROAS,
		c.BusinessProblem, c.RootCause, c.Opportunity, c.ProposedAction, c.ExpectedImpact, c.RiskAssessment,
		periodStr, expiresAt,
	).Scan(&recID)
	if err != nil {
		return "", fmt.Errorf("insert recommendation: %w", err)
	}

	// Evidence rows
	for _, ev := range buildEvidenceList(c) {
		if _, err := tx.Exec(ctx, `
			INSERT INTO growth.ads_recommendation_evidence (
				merchant_id, recommendation_id, source_module, metric_key, metric_label,
				metric_value, numeric_value, unit, availability,
				source_snapshot_id, data_freshness, analysis_period, source_updated_at
			) VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			merchantID, recID, ev.SourceModule, ev.MetricKey, ev.MetricLabel,
			ev.MetricValue, ev.NumericValue, ev.Unit, ev.Availability,
			ev.SourceSnapshotID, ev.DataFreshness, ev.AnalysisPeriod, ev.SourceUpdatedAt,
		); err != nil {
			return "", fmt.Errorf("insert evidence: %w", err)
		}
	}

	// Action payload
	curJSON, _ := json.Marshal(c.CurrentConfig)
	propJSON, _ := json.Marshal(c.ProposedConfig)
	if _, err := tx.Exec(ctx, `
		INSERT INTO growth.ads_recommendation_actions (
			merchant_id, recommendation_id, operation_code, target_entity, target_id,
			current_config, proposed_config, guardrail_notes
		) VALUES ($1, $2::uuid, $3, 'CAMPAIGN', $4, $5, $6, $7)`,
		merchantID, recID, c.OperationCode, fmt.Sprintf("%d", u.ExternalCampaignID),
		curJSON, propJSON, c.GuardrailNotes,
	); err != nil {
		return "", fmt.Errorf("insert recommendation action: %w", err)
	}

	// Approval Center Request (default MANUAL_APPROVAL)
	var approvalID string
	err = tx.QueryRow(ctx, `
		INSERT INTO growth.ads_approval_requests (
			merchant_id, seller_store_id, recommendation_id, campaign_id,
			status, priority, risk_level, estimated_profit_impact,
			inventory_impact, risk_assessment, requested_by, expires_at
		) VALUES (
			$1, NULLIF($2,'')::uuid, $3::uuid, $4::uuid,
			'PENDING', $5, $6, $7,
			$8, $9, NULLIF($10,'')::uuid, $11
		) RETURNING id::text`,
		merchantID, u.SellerStoreID, recID, u.CampaignUUID,
		c.Priority, c.RiskLevel, c.ExpectedProfitDelta,
		c.InventoryImpact, c.RiskAssessment, actorUserID, expiresAt,
	).Scan(&approvalID)
	if err != nil {
		return "", fmt.Errorf("insert approval request: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO growth.ads_approval_history (
			merchant_id, approval_request_id, recommendation_id,
			action, from_status, to_status, actor_user_id, actor_email, note
		) VALUES ($1, $2::uuid, $3::uuid, 'CREATED', '', 'PENDING', NULLIF($4,'')::uuid, $5, $6)`,
		merchantID, approvalID, recID, actorUserID, origin, note,
	); err != nil {
		return "", fmt.Errorf("insert approval history: %w", err)
	}

	return approvalID, nil
}

func selectBalancedCandidates(all []generatedCandidate, limit int) []generatedCandidate {
	if len(all) <= limit {
		return all
	}
	picked := make([]bool, len(all))
	var out []generatedCandidate

	// First pass: include up to 3 top candidates from each present recommendation type
	counts := map[string]int{}
	for i, c := range all {
		if len(out) >= limit {
			break
		}
		if counts[c.RecType] < 3 {
			picked[i] = true
			counts[c.RecType]++
			out = append(out, c)
		}
	}
	// Second pass: fill remaining slots strictly by business impact score
	for i, c := range all {
		if len(out) >= limit {
			break
		}
		if !picked[i] {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Score > out[j].Score
	})
	return out
}

func resolveEffectiveRule(rules []AutomationRule, u UnifiedIntelligenceContext) AutomationRule {
	def := DefaultAutomationRule(u.MerchantID)
	for _, r := range rules {
		if !r.IsActive {
			continue
		}
		if r.ScopeType == "CAMPAIGN" && r.ScopeID == u.CampaignUUID {
			return r
		}
	}
	for _, r := range rules {
		if !r.IsActive {
			continue
		}
		if r.ScopeType == "PRODUCT" && u.ProductID != "" && r.ScopeID == u.ProductID {
			return r
		}
	}
	for _, r := range rules {
		if !r.IsActive {
			continue
		}
		if r.ScopeType == "STORE" && u.SellerStoreID != "" && r.ScopeID == u.SellerStoreID {
			return r
		}
	}
	for _, r := range rules {
		if r.IsActive && r.ScopeType == "SELLER" {
			return r
		}
	}
	return def
}

func DefaultAutomationRule(merchantID string) AutomationRule {
	return AutomationRule{
		MerchantID:                    merchantID,
		ScopeType:                     "SELLER",
		RuleName:                      "Default Sustainable Profit Rule",
		MinROAS:                       2.50,
		TargetROAS:                    4.20,
		MinProfitMarginPct:            12.00,
		MaxAdSpend:                    15000000,
		MaxBudgetIncreasePct:          20.00,
		MaxBudgetDecreasePct:          35.00,
		MinAvailableStock:             15,
		MaxStockCoverageDays:          90,
		MaxDailyBudget:                1000000,
		MinDataConfidencePct:          70.00,
		RecommendationExpirationHours: 24,
		ApprovalMode:                  "MANUAL_APPROVAL",
		IsActive:                      true,
	}
}
