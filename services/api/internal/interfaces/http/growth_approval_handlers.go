package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/ports/repositories"
)

// growthApprovalHandlers serves the approval workflow of PROViO Growth:
// approvals, automation rules, the policy, executions and their evaluations.
// Split from growthHandlers so no handler type grows past 30 methods.
type growthApprovalHandlers struct {
	m     *growth.Module
	users repositories.UserRepository
}

func (h *growthApprovalHandlers) approvals(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx := growthScopedContext(r, p)
	list, err := h.m.ListApprovals(ctx, p.MerchantID, StoreIDFrom(r.Context()), r.URL.Query().Get("status"))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]growth.ApprovalItem, 0, len(list))
		for _, it := range list {
			if growthStorePermitted(p, it.Recommendation.SellerStoreID, it.Recommendation.StoreCode) {
				filtered = append(filtered, it)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": list})
}

func (h *growthApprovalHandlers) approval(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	item, err := h.m.GetApproval(r.Context(), p.MerchantID, r.PathValue("id"))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if !growthStorePermitted(p, item.Recommendation.SellerStoreID, item.Recommendation.StoreCode) {
		writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke approval store tersebut")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *growthApprovalHandlers) revalidateApproval(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if existing, err := h.m.GetApproval(r.Context(), p.MerchantID, r.PathValue("id")); err == nil {
		if !growthStorePermitted(p, existing.Recommendation.SellerStoreID, existing.Recommendation.StoreCode) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke approval store tersebut")
			return
		}
	}
	item, err := h.m.RevalidateApproval(r.Context(), p.MerchantID, r.PathValue("id"), p.UserID, growthActorEmail(h.users, r, p.UserID))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *growthApprovalHandlers) decideApproval(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if existing, err := h.m.GetApproval(r.Context(), p.MerchantID, r.PathValue("id")); err == nil {
		if !growthStorePermitted(p, existing.Recommendation.SellerStoreID, existing.Recommendation.StoreCode) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke approval store tersebut")
			return
		}
	}
	var body struct {
		Decision   string `json:"decision"`
		Note       string `json:"note"`
		ExecuteNow *bool  `json:"execute_now"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	execNow := true
	if body.ExecuteNow != nil {
		execNow = *body.ExecuteNow
	}
	appr, execJob, err := h.m.DecideApproval(r.Context(), p.MerchantID, r.PathValue("id"), body.Decision, body.Note, p.UserID, growthActorEmail(h.users, r, p.UserID), execNow)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"approval":  appr,
		"execution": execJob,
	})
}

func (h *growthApprovalHandlers) listRules(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	rules, err := h.m.ListRules(r.Context(), p.MerchantID)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	storeID := strings.ToLower(strings.TrimSpace(StoreIDFrom(r.Context())))
	allowed := AllowedStoreIDsFrom(r.Context())
	if storeID != "" || allowed != nil {
		allowedSet := make(map[string]struct{}, len(allowed))
		for _, id := range allowed {
			allowedSet[strings.ToLower(strings.TrimSpace(id))] = struct{}{}
		}
		filtered := make([]growth.AutomationRule, 0, len(rules))
		for _, rule := range rules {
			if strings.EqualFold(rule.ScopeType, "STORE") {
				sid := strings.ToLower(strings.TrimSpace(rule.ScopeID))
				if storeID != "" {
					if sid != storeID {
						continue
					}
				} else if _, ok := allowedSet[sid]; !ok {
					continue
				}
			}
			filtered = append(filtered, rule)
		}
		rules = filtered
	}
	policy, _ := h.m.GetPolicy(r.Context(), p.MerchantID)
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules, "policy": policy})
}

func (h *growthApprovalHandlers) createRule(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in growth.AutomationRule
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	in.ID = ""
	saved, err := h.m.SaveRule(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (h *growthApprovalHandlers) updateRule(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in growth.AutomationRule
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	in.ID = r.PathValue("id")
	saved, err := h.m.SaveRule(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (h *growthApprovalHandlers) deleteRule(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.DeleteRule(r.Context(), p.MerchantID, r.PathValue("id"), p.UserID); err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *growthApprovalHandlers) getPolicy(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	pol, err := h.m.GetPolicy(r.Context(), p.MerchantID)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pol)
}

func (h *growthApprovalHandlers) savePolicy(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in growth.AutomationPolicy
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	pol, err := h.m.SavePolicy(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pol)
}

func (h *growthApprovalHandlers) listExecutions(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx := growthScopedContext(r, p)
	list, err := h.m.ListExecutions(ctx, p.MerchantID, StoreIDFrom(r.Context()))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && StoreIDFrom(r.Context()) == "" {
		allowedRecs := map[string]bool{}
		if recs, rErr := h.m.ListRecommendations(ctx, p.MerchantID, "", "", ""); rErr == nil {
			for _, rec := range recs {
				if growthStorePermitted(p, rec.SellerStoreID, rec.StoreCode) {
					allowedRecs[rec.ID] = true
				}
			}
		}
		filtered := make([]growth.ExecutionJobItem, 0, len(list))
		for _, job := range list {
			if allowedRecs[job.RecommendationID] {
				filtered = append(filtered, job)
			} else if rec, gErr := h.m.GetRecommendation(ctx, p.MerchantID, job.RecommendationID); gErr == nil && growthStorePermitted(p, rec.SellerStoreID, rec.StoreCode) {
				filtered = append(filtered, job)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"executions": list})
}

func (h *growthApprovalHandlers) getExecution(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	job, err := h.m.GetExecution(r.Context(), p.MerchantID, r.PathValue("id"))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && job.RecommendationID != "" {
		if rec, gErr := h.m.GetRecommendation(r.Context(), p.MerchantID, job.RecommendationID); gErr == nil && !growthStorePermitted(p, rec.SellerStoreID, rec.StoreCode) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke eksekusi store tersebut")
			return
		}
	}
	writeJSON(w, http.StatusOK, job)
}

func (h *growthApprovalHandlers) runExecution(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if appr, aErr := h.m.GetApproval(r.Context(), p.MerchantID, r.PathValue("approvalId")); aErr == nil {
		if !growthStorePermitted(p, appr.Recommendation.SellerStoreID, appr.Recommendation.StoreCode) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke approval store tersebut")
			return
		}
	}
	job, err := h.m.ExecuteApprovedRequest(r.Context(), p.MerchantID, r.PathValue("approvalId"), p.UserID, growthActorEmail(h.users, r, p.UserID))
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h *growthApprovalHandlers) listEvaluations(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	list, err := h.m.ListEvaluations(r.Context(), p.MerchantID, 50)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]growth.PerformanceEvaluation, 0, len(list))
		for _, ev := range list {
			if rec, gErr := h.m.GetRecommendation(r.Context(), p.MerchantID, ev.RecommendationID); gErr == nil && growthStorePermitted(p, rec.SellerStoreID, rec.StoreCode) {
				filtered = append(filtered, ev)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"evaluations": list})
}
