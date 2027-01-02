package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/ports/repositories"
)

type growthHandlers struct {
	m       *growth.Module
	insight *insight.Module
	users   repositories.UserRepository
	logger  *slog.Logger
}

func (h *growthHandlers) routes(
	mux *http.ServeMux,
	read func(http.HandlerFunc) http.Handler,
	write func(http.HandlerFunc) http.Handler,
	approve func(http.HandlerFunc) http.Handler,
) {
	mux.Handle("GET /api/v1/growth/overview", read(h.overview))
	mux.Handle("GET /api/v1/growth/campaigns", read(h.campaigns))
	mux.Handle("POST /api/v1/growth/campaigns/sync", write(h.syncCampaigns))
	mux.Handle("GET /api/v1/growth/recommendations", read(h.recommendations))
	mux.Handle("GET /api/v1/growth/recommendations/{id}", read(h.recommendation))
	mux.Handle("POST /api/v1/growth/recommendations/generate", write(h.generateRecommendations))
	mux.Handle("POST /api/v1/growth/profit-optimization/simulate", read(h.simulateOptimization))
	mux.Handle("POST /api/v1/growth/profit-optimization/apply", write(h.applyOptimization))
	mux.Handle("POST /api/v1/growth/profit-optimization/target-plan", read(h.generateTargetProfitPlan))
	mux.Handle("POST /api/v1/growth/profit-optimization/target-plan/apply", write(h.applyTargetProfitPlan))
	mux.Handle("GET /api/v1/growth/promotions/cross-sell", read(h.smartCrossSelling))
	mux.Handle("GET /api/v1/growth/sales-analysis", read(h.salesAnalysis))
	ga := &growthApprovalHandlers{m: h.m, users: h.users}
	mux.Handle("GET /api/v1/growth/approvals", read(ga.approvals))
	mux.Handle("GET /api/v1/growth/approvals/{id}", read(ga.approval))
	mux.Handle("POST /api/v1/growth/approvals/{id}/revalidate", write(ga.revalidateApproval))
	mux.Handle("POST /api/v1/growth/approvals/{id}/decide", approve(ga.decideApproval))
	mux.Handle("GET /api/v1/growth/review-tasks", read(h.listReviewTasks))
	mux.Handle("GET /api/v1/growth/review-tasks/{id}", read(h.getReviewTask))
	mux.Handle("PUT /api/v1/growth/review-tasks/{id}", write(h.updateReviewTask))
	mux.Handle("POST /api/v1/growth/review-tasks/{id}/relaunch", approve(h.relaunchReviewTask))
	mux.Handle("GET /api/v1/growth/rules", read(ga.listRules))
	mux.Handle("POST /api/v1/growth/rules", write(ga.createRule))
	mux.Handle("PUT /api/v1/growth/rules/{id}", write(ga.updateRule))
	mux.Handle("DELETE /api/v1/growth/rules/{id}", write(ga.deleteRule))
	mux.Handle("GET /api/v1/growth/policy", read(ga.getPolicy))
	mux.Handle("PUT /api/v1/growth/policy", write(ga.savePolicy))
	mux.Handle("GET /api/v1/growth/executions", read(ga.listExecutions))
	mux.Handle("GET /api/v1/growth/executions/{id}", read(ga.getExecution))
	mux.Handle("POST /api/v1/growth/executions/run/{approvalId}", write(ga.runExecution))
	mux.Handle("GET /api/v1/growth/evaluations", read(ga.listEvaluations))
	mux.Handle("GET /api/v1/growth/settings", read(h.settings))
	mux.Handle("GET /api/v1/growth/boost", read(h.boostShops))
	mux.Handle("GET /api/v1/growth/boost/{accountId}", read(h.boostDetail))
	mux.Handle("PUT /api/v1/growth/boost/{accountId}", write(h.saveBoost))
	mux.Handle("POST /api/v1/growth/boost/{accountId}/run", write(h.runBoost))
	h.promotionRoutes(mux, read, write)
}

func parseDaysParam(r *http.Request) int {
	d, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("days")))
	if d <= 0 || d > 180 {
		return 30
	}
	return d
}

// growthActorEmail is the e-mail of the user who acts (audit trail of approvals and rules).
func growthActorEmail(users repositories.UserRepository, r *http.Request, userID string) string {
	if users == nil || userID == "" {
		return ""
	}
	if u, err := users.FindByID(r.Context(), userID); err == nil {
		return u.Email
	}
	return ""
}

func writeGrowthErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, growth.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, growth.ErrRevalidationRequired):
		writeError(w, http.StatusConflict, "revalidation_required", err.Error())
	case errors.Is(err, growth.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "growth_error", err.Error())
	}
}

func growthScopedContext(r *http.Request, p dom.Principal) context.Context {
	ctx := r.Context()
	if p.StoreScope() == dom.StoreScopeSelected {
		ctx = growth.WithAllowedStores(ctx, p.AllowedStoreRefs())
	}
	return ctx
}

func growthStorePermitted(p dom.Principal, storeID, storeCode string) bool {
	if p.StoreScope() != dom.StoreScopeSelected {
		return true
	}
	return p.CanAccessStore(storeID) || p.CanAccessStore(storeCode)
}

func (h *growthHandlers) overview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx := growthScopedContext(r, p)
	res, err := h.m.GetOverview(ctx, p.MerchantID, StoreIDFrom(r.Context()), parseDaysParam(r))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && StoreIDFrom(r.Context()) == "" {
		filteredTop := make([]growth.Recommendation, 0, len(res.TopRecommendations))
		for _, rec := range res.TopRecommendations {
			if growthStorePermitted(p, rec.SellerStoreID, rec.StoreCode) {
				filteredTop = append(filteredTop, rec)
			}
		}
		res.TopRecommendations = filteredTop
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *growthHandlers) campaigns(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx := growthScopedContext(r, p)
	q := r.URL.Query()
	list, err := h.m.ListCampaigns(ctx, p.MerchantID, StoreIDFrom(r.Context()), q.Get("q"), q.Get("status"), parseDaysParam(r))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaigns": list})
}

func (h *growthHandlers) syncCampaigns(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		Days int `json:"days"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
	if body.Days <= 0 || body.Days > 90 {
		body.Days = 30
	}
	var syncRes any
	var syncWarning string
	if h.insight != nil {
		res, err := h.insight.SyncShopeeAds(r.Context(), p.MerchantID, body.Days)
		syncRes = res
		if err != nil {
			syncWarning = err.Error()
		}
	}
	ctx := growthScopedContext(r, p)
	_ = h.m.SyncLiveSettings(ctx, p.MerchantID)
	list, err := h.m.ListCampaigns(ctx, p.MerchantID, StoreIDFrom(r.Context()), "", "", body.Days)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"synced":       syncRes,
		"sync_warning": syncWarning,
		"campaigns":    list,
	})
}

func (h *growthHandlers) recommendations(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx := growthScopedContext(r, p)
	q := r.URL.Query()
	list, err := h.m.ListRecommendations(ctx, p.MerchantID, StoreIDFrom(r.Context()), q.Get("status"), q.Get("type"))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]growth.Recommendation, 0, len(list))
		for _, rec := range list {
			if growthStorePermitted(p, rec.SellerStoreID, rec.StoreCode) {
				filtered = append(filtered, rec)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"recommendations": list})
}

func (h *growthHandlers) recommendation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	rec, err := h.m.GetRecommendation(r.Context(), p.MerchantID, r.PathValue("id"))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if !growthStorePermitted(p, rec.SellerStoreID, rec.StoreCode) {
		writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke rekomendasi store tersebut")
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (h *growthHandlers) generateRecommendations(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		PeriodDays int `json:"period_days"`
		Limit      int `json:"limit"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
	if body.PeriodDays <= 0 {
		body.PeriodDays = 30
	}
	ctx := growthScopedContext(r, p)
	list, err := h.m.GenerateRecommendations(ctx, p.MerchantID, StoreIDFrom(r.Context()), p.UserID, body.PeriodDays, body.Limit)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]growth.Recommendation, 0, len(list))
		for _, rec := range list {
			if growthStorePermitted(p, rec.SellerStoreID, rec.StoreCode) {
				filtered = append(filtered, rec)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"recommendations": list})
}

func (h *growthHandlers) smartCrossSelling(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	days, _ := strconv.Atoi(q.Get("days"))
	storeID := strings.TrimSpace(q.Get("store_id"))
	if storeID == "" {
		storeID = strings.TrimSpace(StoreIDFrom(r.Context()))
	}
	res, err := h.m.GetSmartCrossSelling(r.Context(), p.MerchantID, storeID, days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "growth_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *growthHandlers) salesAnalysis(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	storeID := strings.TrimSpace(q.Get("store_id"))
	if storeID == "" {
		storeID = strings.TrimSpace(StoreIDFrom(r.Context()))
	}
	ctx := growthScopedContext(r, p)
	res, err := h.m.GetSalesAnalysis(
		ctx,
		p.MerchantID,
		storeID,
		q.Get("from_a"),
		q.Get("to_a"),
		q.Get("from_b"),
		q.Get("to_b"),
	)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *growthHandlers) generateTargetProfitPlan(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req growth.TargetProfitPlanRequest
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	if strings.TrimSpace(req.StoreID) == "" {
		req.StoreID = strings.TrimSpace(StoreIDFrom(r.Context()))
	}
	res, err := h.m.GenerateTargetProfitPlan(r.Context(), p.MerchantID, req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "growth_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *growthHandlers) applyTargetProfitPlan(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req growth.ApplyTargetPlanRequest
	if !decodeJSONLimit(w, r, &req, 128<<10) {
		return
	}
	planID, err := h.m.ApplyTargetProfitPlan(r.Context(), p.MerchantID, p.UserID, req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "growth_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plan_id": planID, "status": "applied"})
}

func (h *growthHandlers) simulateOptimization(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in growth.ProfitOptimizationInput
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in)
	if storeID := StoreIDFrom(r.Context()); storeID != "" {
		in.StoreID = storeID
	} else if in.StoreID != "" && !p.CanAccessStore(in.StoreID) {
		writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke Store tersebut")
		return
	}
	ctx := growthScopedContext(r, p)
	res, err := h.m.SimulateProfitOptimization(ctx, p.MerchantID, in)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// applyOptimization files the chosen changes as approval requests; approving and
// sending them to Shopee stays with the approval endpoint and its permission.
func (h *growthHandlers) applyOptimization(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		growth.ProfitOptimizationInput
		Picks []growth.OptimizationPick `json:"picks"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	if storeID := StoreIDFrom(r.Context()); storeID != "" {
		in.StoreID = storeID
	} else if in.StoreID != "" && !p.CanAccessStore(in.StoreID) {
		writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke Store tersebut")
		return
	}
	items, err := h.m.ApplyProfitOptimization(growthScopedContext(r, p), p.MerchantID, p.UserID, in.ProfitOptimizationInput, in.Picks,
		func(storeID, storeCode string) bool { return growthStorePermitted(p, storeID, storeCode) })
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *growthHandlers) settings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx := growthScopedContext(r, p)
	storeID := StoreIDFrom(r.Context())
	accounts, err := h.m.ListAdsAccounts(ctx, p.MerchantID, storeID)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]growth.AdsAccountStatus, 0, len(accounts))
		for _, acc := range accounts {
			if growthStorePermitted(p, acc.StoreID, acc.StoreCode) {
				filtered = append(filtered, acc)
			}
		}
		accounts = filtered
	}
	ov, _ := h.m.GetOverview(ctx, p.MerchantID, storeID, 30)
	policy, _ := h.m.GetPolicy(ctx, p.MerchantID)
	audits, _ := h.m.ListAuditLogs(ctx, p.MerchantID, 30)
	writeJSON(w, http.StatusOK, map[string]any{
		"accounts":   accounts,
		"adapters":   ov.Adapters,
		"policy":     policy,
		"audit_logs": audits,
	})
}

func (h *growthHandlers) listReviewTasks(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx := growthScopedContext(r, p)
	res, err := h.m.ListReviewTasks(ctx, p.MerchantID, StoreIDFrom(r.Context()), r.URL.Query().Get("status"), parseDaysParam(r))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && StoreIDFrom(r.Context()) == "" {
		filtered := make([]growth.CampaignReviewTask, 0, len(res.Tasks))
		res.OpenCount, res.InProgressCount, res.ReadyToRelaunchCount, res.RelaunchedCount, res.ArchivedCount = 0, 0, 0, 0, 0
		res.SavedDailyBurn = 0
		for _, t := range res.Tasks {
			if !p.CanAccessStore(t.SellerStoreID) {
				continue
			}
			filtered = append(filtered, t)
			switch t.Status {
			case "OPEN":
				res.OpenCount++
				res.SavedDailyBurn += t.CurrentDailyBudget
			case "IN_PROGRESS":
				res.InProgressCount++
				res.SavedDailyBurn += t.CurrentDailyBudget
			case "READY_TO_RELAUNCH":
				res.ReadyToRelaunchCount++
				res.SavedDailyBurn += t.CurrentDailyBudget
			case "RELAUNCHED":
				res.RelaunchedCount++
			case "ARCHIVED":
				res.ArchivedCount++
			}
		}
		res.Tasks = filtered
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *growthHandlers) getReviewTask(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	task, err := h.m.GetReviewTask(r.Context(), p.MerchantID, r.PathValue("id"), parseDaysParam(r))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && !p.CanAccessStore(task.SellerStoreID) {
		writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke review task store tersebut")
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *growthHandlers) updateReviewTask(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		if existing, gErr := h.m.GetReviewTask(r.Context(), p.MerchantID, r.PathValue("id"), 30); gErr == nil && !p.CanAccessStore(existing.SellerStoreID) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke review task store tersebut")
			return
		}
	}
	var in growth.UpdateReviewTaskInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	task, err := h.m.UpdateReviewTask(r.Context(), p.MerchantID, r.PathValue("id"), p.UserID, in)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *growthHandlers) relaunchReviewTask(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		if existing, gErr := h.m.GetReviewTask(r.Context(), p.MerchantID, r.PathValue("id"), 30); gErr == nil && !p.CanAccessStore(existing.SellerStoreID) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke review task store tersebut")
			return
		}
	}
	var body struct {
		DailyBudget float64  `json:"daily_budget"`
		RoasTarget  *float64 `json:"roas_target"`
		Note        string   `json:"note"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
	task, err := h.m.RelaunchFromReviewTask(r.Context(), p.MerchantID, r.PathValue("id"), p.UserID, growthActorEmail(h.users, r, p.UserID), body.DailyBudget, body.RoasTarget, body.Note)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}
