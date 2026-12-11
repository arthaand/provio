package growth

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// What can be done about one simulated allocation. The simulation names the ideal
// budget; the action is the one step towards it that the seller's rules and Shopee
// allow today.
const (
	OptPause    = "PAUSE"
	OptResume   = "RESUME"
	OptIncrease = "INCREASE"
	OptDecrease = "DECREASE"
	OptManual   = "MANUAL"  // Seller Center only: Shopee's API takes no budget below Rp100.000
	OptBlocked  = "BLOCKED" // worth doing, but not yet
	OptNone     = "NONE"
)

const (
	opResumeCampaign = "SHOPEE_ADS_RESUME_CAMPAIGN"
	opUpdateBudget   = "SHOPEE_ADS_UPDATE_DAILY_BUDGET"
	opPauseCampaign  = "SHOPEE_ADS_PAUSE_CAMPAIGN"

	// A change needs some days of sales before the next one can be judged; without
	// this pause, repeated clicks would pile up steps the rules meant to space out.
	optimizationRest = 3 * 24 * time.Hour
	thinDataSpend    = 50000
	maxPicks         = 50
)

// OptimizationAction is the next step for one campaign.
type OptimizationAction struct {
	Kind       string  `json:"kind"`
	Budget     float64 `json:"budget"`      // daily budget after the step; 0 for a pause
	Partial    bool    `json:"partial"`     // the rules stop it short of the ideal budget
	Reason     string  `json:"reason"`      // why it is manual, blocked or nothing
	Check      string  `json:"check"`       // look at this first; left out of "select all"
	Pending    bool    `json:"pending"`     // a request for this campaign already waits
	ProfitLift float64 `json:"profit_lift"` // of this step, over the horizon

	spend, revenue, profit float64
}

// Runnable tells whether PROViO can do it through Shopee's API.
func (a OptimizationAction) Runnable() bool {
	return a.Kind == OptPause || a.Kind == OptResume || a.Kind == OptIncrease || a.Kind == OptDecrease
}

type optimizationHistory struct {
	changed  map[string]time.Time // last change made through PROViO
	inReview map[string]bool      // paused, being repaired in Campaign Recovery
	pending  map[string]bool
}

func (m *Module) loadOptimizationHistory(ctx context.Context, merchantID string) (optimizationHistory, error) {
	h := optimizationHistory{changed: map[string]time.Time{}, inReview: map[string]bool{}, pending: map[string]bool{}}
	rows, err := m.pool.Query(ctx, `
		SELECT 'CHANGED', campaign_id::text, MAX(finished_at) FROM growth.ads_execution_jobs
		WHERE merchant_id = $1 AND status = 'EXECUTED' AND finished_at > $2 GROUP BY campaign_id
		UNION ALL
		SELECT DISTINCT 'REVIEW', campaign_id::text, NULL::timestamptz FROM growth.ads_campaign_review_tasks
		WHERE merchant_id = $1 AND status <> 'RELAUNCHED'
		UNION ALL
		SELECT DISTINCT 'PENDING', campaign_id::text, NULL::timestamptz FROM growth.ads_approval_requests
		WHERE merchant_id = $1 AND status = 'PENDING' AND expires_at > now()`,
		merchantID, time.Now().Add(-optimizationRest))
	if err != nil {
		return h, fmt.Errorf("optimization history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind, id string
		var at *time.Time
		if err := rows.Scan(&kind, &id, &at); err != nil {
			return h, err
		}
		switch {
		case kind == "REVIEW":
			h.inReview[id] = true
		case kind == "PENDING":
			h.pending[id] = true
		case at != nil:
			h.changed[id] = *at
		}
	}
	return h, rows.Err()
}

// planOptimizationAction turns the ideal budget into the step to take now.
func planOptimizationAction(u UnifiedIntelligenceContext, rule AutomationRule, ideal, hpp, margin, confidence float64, h optimizationHistory) OptimizationAction {
	cur := u.CurrentDailyBudget
	ongoing, paused := strings.EqualFold(u.CampaignStatus, "ongoing"), strings.EqualFold(u.CampaignStatus, "paused")
	a := OptimizationAction{Kind: OptNone, Budget: cur, Pending: h.pending[u.CampaignUUID]}
	stop := func(kind, reason string, args ...any) OptimizationAction {
		a.Kind, a.Reason = kind, fmt.Sprintf(reason, args...)
		return a
	}
	hasHPP := u.Procure.Meta.Available && hpp > 0

	switch {
	case !ongoing && !paused:
		return stop(OptNone, "Kampanye sudah berakhir. Untuk beriklan lagi, buat kampanye baru di Seller Center.")
	case u.ExternalCampaignID <= 0 || u.ChannelAccountID == "":
		return stop(OptNone, "Kampanye ini tidak terhubung ke akun Shopee.")
	case paused && ideal <= 0:
		return stop(OptNone, "Sudah dijeda.")
	case ongoing && ideal <= 0:
		a.Kind, a.Budget = OptPause, 0
		switch {
		case margin < 0:
			a.Check = "Margin negatif. Pastikan HPP dan harga jual SKU ini benar."
		case !hasHPP && u.Sentrix.AvailableStock > 0:
			a.Check = "HPP belum ada, margin memakai perkiraan 20%."
		case u.Insight.AdSpend < thinDataSpend:
			a.Check = fmt.Sprintf("Data masih sedikit: belanja iklan baru %s.", formatIDR(u.Insight.AdSpend))
		}
		return a
	}

	if at, ok := h.changed[u.CampaignUUID]; ok {
		wib := time.FixedZone("WIB", 7*3600)
		return stop(OptBlocked, "Baru diubah %s. Tunggu hasilnya sampai %s.", at.In(wib).Format("02/01 15:04"), at.Add(optimizationRest).In(wib).Format("02/01 15:04"))
	}
	if cur <= 0 {
		return stop(OptNone, "Budget harian di Shopee tidak dibatasi atau belum terbaca. Atur dulu di Seller Center.")
	}

	if paused || ideal > cur*1.05 {
		switch {
		case paused && h.inReview[u.CampaignUUID]:
			return stop(OptBlocked, "Sedang diperbaiki di Campaign Recovery. Aktifkan lagi dari sana.")
		case !hasHPP:
			return stop(OptBlocked, "Isi HPP dulu, supaya untung ruginya bisa dihitung.")
		case !u.Sentrix.Meta.Available:
			return stop(OptBlocked, "Stok produk ini belum terhubung.")
		case u.Sentrix.AvailableStock < rule.MinAvailableStock:
			return stop(OptBlocked, "Stok %d pcs, di bawah batas %d pcs pada Rules.", u.Sentrix.AvailableStock, rule.MinAvailableStock)
		case confidence < rule.MinDataConfidencePct:
			return stop(OptBlocked, "Data belum cukup yakin (%.0f%%, batas %.0f%%).", confidence, rule.MinDataConfidencePct)
		}
	}
	switch {
	case paused:
		a.Kind = OptResume
		a.Check = "Dulu dijeda. Pastikan alasannya sudah tidak berlaku."
	case ideal > cur*1.05:
		want := math.Floor(math.Min(ideal, math.Min(cur*(1+rule.MaxBudgetIncreasePct/100), rule.MaxDailyBudget))/5000) * 5000
		if want <= cur {
			return stop(OptNone, "Sudah di batas budget pada Rules.")
		}
		a.Kind, a.Budget, a.Partial = OptIncrease, want, want < ideal
	case ideal < cur*0.95:
		step := math.Ceil(math.Max(ideal, cur*(1-rule.MaxBudgetDecreasePct/100))/5000) * 5000
		want := step
		if cur > shopeeMinAPIDailyBudgetIDR {
			want = math.Max(step, shopeeMinAPIDailyBudgetIDR)
		}
		if want >= cur {
			return stop(OptNone, "Selisihnya terlalu kecil untuk diubah.")
		}
		a.Kind, a.Budget, a.Partial = OptDecrease, want, want > ideal
		switch {
		case !hasHPP:
			a.Check = "HPP belum ada, margin memakai perkiraan 20%."
		case u.Sentrix.IncomingStock > 0:
			a.Check = fmt.Sprintf("Ada %d pcs stok dalam perjalanan yang belum dihitung.", u.Sentrix.IncomingStock)
		}
	default:
		return stop(OptNone, "Budget sudah tepat.")
	}
	if a.Kind != OptResume && a.Budget < shopeeMinAPIDailyBudgetIDR {
		return stop(OptManual, "API Shopee tidak menerima budget di bawah %s. Ubah sendiri di Seller Center.", formatIDR(shopeeMinAPIDailyBudgetIDR))
	}
	return a
}

// exactAlreadyDone explains why nothing needs sending: the campaign on Shopee already
// stands where the confirmed change would put it, or beyond. shown is the budget the
// person saw, which tells the direction they agreed to.
func exactAlreadyDone(verified bool, action, status string, budget, target, shown float64) string {
	switch {
	case !verified:
	case action == "resume" && strings.EqualFold(status, "ongoing"):
		return "Kampanye sudah berjalan di Shopee."
	case action == "change_budget" && budget > 0 &&
		(target > shown && budget >= target || target < shown && budget <= target):
		return fmt.Sprintf("Budget di Shopee sudah %s, jadi tidak diubah lagi.", formatIDR(budget))
	}
	return ""
}

// OptimizationPick is a change the person saw and chose.
type OptimizationPick struct {
	CampaignID string  `json:"campaign_id"`
	Kind       string  `json:"kind"`
	Budget     float64 `json:"budget"`
}

// OptimizationApplied tells what became of one pick. Without an approval id it was
// left out, for the reason in Message.
type OptimizationApplied struct {
	CampaignID string `json:"campaign_id"`
	ApprovalID string `json:"approval_id"`
	Message    string `json:"message"`
}

// ApplyProfitOptimization files the chosen changes as approval requests. It computes
// the simulation again and leaves out every change that no longer comes out the same,
// so nobody approves something other than what they saw. Nothing is sent to Shopee here.
func (m *Module) ApplyProfitOptimization(ctx context.Context, merchantID, actorID string, in ProfitOptimizationInput, picks []OptimizationPick, mayUse func(storeID, storeCode string) bool) ([]OptimizationApplied, error) {
	if len(picks) == 0 || len(picks) > maxPicks {
		return nil, fmt.Errorf("%w: pilih 1 sampai %d kampanye", ErrInvalidInput, maxPicks)
	}
	res, contexts, err := m.simulateProfitOptimization(ctx, merchantID, in)
	if err != nil {
		return nil, err
	}
	now := map[string]CampaignAllocationSim{}
	for _, al := range res.Allocations {
		now[al.CampaignID] = al
	}
	rules, err := m.ListRules(ctx, merchantID)
	if err != nil {
		return nil, err
	}

	out := make([]OptimizationApplied, 0, len(picks))
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		seen, filed := map[string]bool{}, 0
		for _, p := range picks {
			if seen[p.CampaignID] {
				continue
			}
			seen[p.CampaignID] = true
			al, ok := now[p.CampaignID]
			u := contexts[p.CampaignID]
			if !ok || !mayUse(u.SellerStoreID, u.StoreCode) {
				out = append(out, OptimizationApplied{CampaignID: p.CampaignID, Message: "Kampanye tidak ditemukan."})
				continue
			}
			if !al.Action.Runnable() || al.Action.Kind != p.Kind || math.Abs(al.Action.Budget-p.Budget) > 0.5 {
				out = append(out, OptimizationApplied{CampaignID: p.CampaignID, Message: "Datanya sudah berubah, jadi tidak dikirim. Periksa lagi rekomendasinya."})
				continue
			}
			hours := resolveEffectiveRule(rules, u).RecommendationExpirationHours
			if hours <= 0 {
				hours = 24
			}
			filed++
			id, err := m.insertCandidateTx(ctx, tx, merchantID, actorID,
				fmt.Sprintf("OPT-%s-%03d", time.Now().UTC().Format("060102150405"), filed), res.AnalysisPeriod,
				time.Now().UTC().Add(time.Duration(hours)*time.Hour), optimizationCandidate(u, al, res.HorizonDays),
				"PROFIT_OPTIMIZATION", "PROFIT_OPTIMIZATION", "Dipilih di Profit Optimization")
			if err != nil {
				return err
			}
			out = append(out, OptimizationApplied{CampaignID: p.CampaignID, ApprovalID: id})
		}
		if filed == 0 {
			return nil
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, "", actorID, "USER",
			"PROFIT_OPTIMIZATION_REQUESTED", "recommendations_batch", res.AnalysisPeriod,
			nil, map[string]any{"requested_count": filed, "input": in},
			[]string{SourceInsight, SourceProcure, SourceSentrix, SourceShopeeAds})
	})
	return out, err
}

func optimizationCandidate(u UnifiedIntelligenceContext, al CampaignAllocationSim, horizon int) generatedCandidate {
	a, cur := al.Action, u.CurrentDailyBudget
	c := generatedCandidate{
		Ctx: u, Priority: "MEDIUM", RiskLevel: al.RiskLevel, ConfidencePct: al.ConfidencePct,
		InsightUsed: true, ProcureUsed: u.Procure.Meta.Available, SentricUsed: u.Sentrix.Meta.Available,
		CurrentDailyBudget: cur, ProposedDailyBudget: a.Budget,
		ExpectedAdSpend: math.Round(a.spend), ExpectedRevenue: math.Round(a.revenue), ExpectedAdProfit: math.Round(a.profit),
		ExpectedProfitDelta: a.ProfitLift,
		BusinessProblem:     al.DecisionReason,
		RootCause:           fmt.Sprintf("ROAS %.2fx, break-even %.2fx, margin %.1f%%.", al.HistoricalROAS, al.BreakevenROAS, al.ContributionMarginPct),
		Opportunity:         fmt.Sprintf("Budget ideal menurut simulasi: %s per hari.", formatIDR(al.RecommendedDailyBudget)),
		ExpectedImpact:      fmt.Sprintf("Perkiraan perubahan laba iklan %s dalam %d hari.", formatIDR(a.ProfitLift), horizon),
		RiskAssessment:      a.Check,
		InventoryImpact:     fmt.Sprintf("Stok tersedia %d pcs.", al.AvailableStock),
		GuardrailNotes:      "Budget dikirim persis seperti yang disetujui.",
		CurrentConfig:       map[string]any{"campaign_id": u.ExternalCampaignID, "status": u.CampaignStatus, "daily_budget": cur, "bidding_mode": u.BiddingMode, "placement": u.Placement},
	}
	if c.RiskAssessment == "" {
		c.RiskAssessment = "Hasil nyata bisa berbeda dari simulasi. Pantau selama 3 hari."
	}
	if math.Abs(a.ProfitLift) >= 500000 {
		c.Priority = "HIGH"
	}
	status := "ongoing"
	switch a.Kind {
	case OptPause:
		status = "paused"
		c.RecType, c.OperationCode = RecPauseCampaign, opPauseCampaign
		c.ProposedAction = "Jeda kampanye."
	case OptResume:
		c.RecType, c.OperationCode = RecIncreaseBudget, opResumeCampaign
		c.ProposedAction = fmt.Sprintf("Aktifkan lagi dengan budget %s per hari.", formatIDR(a.Budget))
	case OptIncrease:
		c.RecType, c.OperationCode = RecIncreaseBudget, opUpdateBudget
		c.ProposedAction = fmt.Sprintf("Naikkan budget dari %s ke %s per hari.", formatIDR(cur), formatIDR(a.Budget))
	case OptDecrease:
		c.RecType, c.OperationCode = RecDecreaseBudget, opUpdateBudget
		c.ProposedAction = fmt.Sprintf("Turunkan budget dari %s ke %s per hari.", formatIDR(cur), formatIDR(a.Budget))
	}
	c.ActionType = c.OperationCode
	if cur > 0 {
		c.BudgetDeltaPct = math.Round((a.Budget-cur)/cur*1000) / 10
	}
	c.ProposedConfig = map[string]any{"campaign_id": u.ExternalCampaignID, "status": status, "daily_budget": a.Budget, "exact": true}
	return c
}
