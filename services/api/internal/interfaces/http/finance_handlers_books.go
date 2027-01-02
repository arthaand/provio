package httpapi

import (
	"net/http"
	"strings"

	"PROVIO/api/internal/finance"
)

// ---- Profit Management & Profit Allocation ---------------------------------

func (h *financeHandlers) profitManagementOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.m.GetProfitManagementOverview(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"))
	if err != nil {
		h.writeErr(w, "profit-management-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeHandlers) saveProfitCategories(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in finance.SaveAllocationCategoriesInput
	if !decodeJSONLimit(w, r, &in, 32<<10) {
		return
	}
	if err := h.m.SaveProfitAllocationCategories(r.Context(), p.MerchantID, p.UserID, in); err != nil {
		h.writeErr(w, "profit-management-categories", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) deleteProfitCategory(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.DeleteProfitAllocationCategory(r.Context(), p.MerchantID, p.UserID, r.PathValue("id")); err != nil {
		h.writeErr(w, "profit-management-category-delete", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) saveProfitRules(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in finance.SaveAllocationRuleInput
	if !decodeJSONLimit(w, r, &in, 16<<10) {
		return
	}
	rule, err := h.m.SaveProfitAllocationRule(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		h.writeErr(w, "profit-management-rules", err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (h *financeHandlers) postProfitAllocation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in finance.PostAllocationInput
	if !decodeJSONLimit(w, r, &in, 16<<10) {
		return
	}
	id, err := h.m.PostProfitAllocation(r.Context(), h.scopeFrom(r, p), p.UserID, p.RoleCode(), in)
	if err != nil {
		h.writeErr(w, "profit-management-post", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "status": "POSTED"})
}

func (h *financeHandlers) reverseProfitAllocation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSONLimit(w, r, &in, 8<<10)
	if err := h.m.ReverseProfitAllocation(r.Context(), p.MerchantID, p.UserID, r.PathValue("id"), in.Reason); err != nil {
		h.writeErr(w, "profit-management-reverse", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) retainedEarningsEntry(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		EntryType string  `json:"entry_type"`
		Amount    float64 `json:"amount"`
		Notes     string  `json:"notes"`
	}
	if !decodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	if err := h.m.RecordRetainedEarningsMutation(r.Context(), p.MerchantID, p.UserID, in.EntryType, in.Amount, in.Notes); err != nil {
		h.writeErr(w, "profit-management-retained-earnings", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeHandlers) createProfitDistribution(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in finance.CreateDistributionInput
	if !decodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	id, err := h.m.CreateProfitDistribution(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		h.writeErr(w, "profit-management-distribution-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (h *financeHandlers) approveProfitDistribution(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.ApproveProfitDistribution(r.Context(), p.MerchantID, p.UserID, p.RoleCode(), r.PathValue("id")); err != nil {
		h.writeErr(w, "profit-management-distribution-approve", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) payProfitDistribution(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.MarkProfitDistributionPaid(r.Context(), p.MerchantID, p.UserID, r.PathValue("id")); err != nil {
		h.writeErr(w, "profit-management-distribution-pay", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// -----------------------------------------------------------------------------
// Asset Management Handlers
// -----------------------------------------------------------------------------

func (h *financeHandlers) assetOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	forceRefresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true")
	res, err := h.m.GetAssetOverview(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"), forceRefresh)
	if err != nil {
		h.writeErr(w, "assets-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeHandlers) createAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.UpsertAssetRequest
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	item, err := h.m.CreateAsset(r.Context(), h.scopeFrom(r, p), p.UserID, req)
	if err != nil {
		h.writeErr(w, "assets-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *financeHandlers) updateAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.UpsertAssetRequest
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	if err := h.m.UpdateAsset(r.Context(), h.scopeFrom(r, p), p.UserID, r.PathValue("id"), req); err != nil {
		h.writeErr(w, "assets-update", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) runDepreciation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.RunDepreciationRequest
	if !decodeJSONLimit(w, r, &req, 8<<10) {
		return
	}
	count, total, err := h.m.RunDepreciation(r.Context(), h.scopeFrom(r, p), p.UserID, req)
	if err != nil {
		h.writeErr(w, "assets-depreciate", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"processed_count": count, "total_depreciation": total})
}

func (h *financeHandlers) recordAssetMaintenance(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.RecordMaintenanceRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.RecordMaintenance(r.Context(), h.scopeFrom(r, p), p.UserID, r.PathValue("id"), req); err != nil {
		h.writeErr(w, "assets-maintenance", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeHandlers) transferAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.TransferAssetRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.TransferAsset(r.Context(), h.scopeFrom(r, p), p.UserID, p.RoleCode(), r.PathValue("id"), req); err != nil {
		h.writeErr(w, "assets-transfer", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeHandlers) disposeAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.DisposeAssetRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.DisposeAsset(r.Context(), h.scopeFrom(r, p), p.UserID, p.RoleCode(), r.PathValue("id"), req); err != nil {
		h.writeErr(w, "assets-dispose", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

// -----------------------------------------------------------------------------
// Liability Management Handlers
// -----------------------------------------------------------------------------

func (h *financeHandlers) liabilityOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	forceRefresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true")
	res, err := h.m.GetLiabilityOverview(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"), forceRefresh)
	if err != nil {
		h.writeErr(w, "liabilities-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeHandlers) createLiability(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.UpsertLiabilityRequest
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	item, err := h.m.CreateLiability(r.Context(), h.scopeFrom(r, p), p.UserID, req)
	if err != nil {
		h.writeErr(w, "liabilities-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *financeHandlers) recordLiabilityPayment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.RecordLiabilityPaymentRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.RecordLiabilityPayment(r.Context(), h.scopeFrom(r, p), p.UserID, r.PathValue("id"), req); err != nil {
		h.writeErr(w, "liabilities-payment", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeHandlers) cancelLiability(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSONLimit(w, r, &req, 4<<10)
	if err := h.m.CancelLiability(r.Context(), h.scopeFrom(r, p), p.UserID, r.PathValue("id"), req.Reason); err != nil {
		h.writeErr(w, "liabilities-cancel", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// -----------------------------------------------------------------------------
// Cash Flow Management Handlers
// -----------------------------------------------------------------------------

func (h *financeHandlers) cashFlowOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	forceRefresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true")
	res, err := h.m.GetCashFlowOverview(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"), forceRefresh)
	if err != nil {
		h.writeErr(w, "cash-flow-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeHandlers) createCashAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.CreateCashAccountRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	id, err := h.m.CreateCashAccount(r.Context(), h.scopeFrom(r, p), p.UserID, req)
	if err != nil {
		h.writeErr(w, "cash-flow-account-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (h *financeHandlers) updateCashAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.CreateCashAccountRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.UpdateCashAccount(r.Context(), h.scopeFrom(r, p), p.UserID, r.PathValue("id"), req); err != nil {
		h.writeErr(w, "cash-flow-account-update", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) deleteCashAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.DeleteCashAccount(r.Context(), h.scopeFrom(r, p), p.UserID, r.PathValue("id")); err != nil {
		h.writeErr(w, "cash-flow-account-delete", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) recordCashTransaction(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.RecordCashTransactionRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	id, err := h.m.RecordCashTransaction(r.Context(), h.scopeFrom(r, p), p.UserID, req)
	if err != nil {
		h.writeErr(w, "cash-flow-tx-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (h *financeHandlers) reverseCashTransaction(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.ReverseCashTransaction(r.Context(), h.scopeFrom(r, p), p.UserID, r.PathValue("id")); err != nil {
		h.writeErr(w, "cash-flow-tx-reverse", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) toggleReconcileTransaction(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Reconciled bool `json:"reconciled"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	if err := h.m.ToggleReconcileTransaction(r.Context(), h.scopeFrom(r, p), r.PathValue("id"), req.Reconciled); err != nil {
		h.writeErr(w, "cash-flow-tx-reconcile", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeHandlers) saveCashBudget(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.SaveCashBudgetRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.SaveCashBudget(r.Context(), h.scopeFrom(r, p), p.UserID, req); err != nil {
		h.writeErr(w, "cash-flow-budget-save", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeHandlers) confirmCashReconciliation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.ConfirmReconciliationRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.ConfirmCashReconciliation(r.Context(), h.scopeFrom(r, p), p.UserID, p.RoleCode(), req); err != nil {
		h.writeErr(w, "cash-flow-recon-confirm", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}
