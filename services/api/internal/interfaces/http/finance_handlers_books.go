package httpapi

import (
	"log/slog"
	"net/http"
	"strings"

	"PROVIO/api/internal/finance"
)

// financeProfitHandlers serves profit management: categories, allocation
// rules, allocations, retained earnings and profit distributions.
type financeProfitHandlers struct {
	m      *finance.Module
	logger *slog.Logger
}

// financeLedgerHandlers serves the balance-sheet books: fixed assets,
// liabilities and cash flow (accounts, transactions, budgets, reconciliation).
type financeLedgerHandlers struct {
	m      *finance.Module
	logger *slog.Logger
}

// ---- Profit Management & Profit Allocation ---------------------------------

func (h *financeProfitHandlers) profitManagementOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.m.GetProfitManagementOverview(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"))
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "profit-management-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeProfitHandlers) saveProfitCategories(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in finance.SaveAllocationCategoriesInput
	if !decodeJSONLimit(w, r, &in, 32<<10) {
		return
	}
	if err := h.m.SaveProfitAllocationCategories(r.Context(), p.MerchantID, p.UserID, in); err != nil {
		writeFinanceEndpointErr(h.logger, w, "profit-management-categories", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeProfitHandlers) deleteProfitCategory(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.DeleteProfitAllocationCategory(r.Context(), p.MerchantID, p.UserID, r.PathValue("id")); err != nil {
		writeFinanceEndpointErr(h.logger, w, "profit-management-category-delete", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeProfitHandlers) saveProfitRules(w http.ResponseWriter, r *http.Request) {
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
		writeFinanceEndpointErr(h.logger, w, "profit-management-rules", err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (h *financeProfitHandlers) postProfitAllocation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in finance.PostAllocationInput
	if !decodeJSONLimit(w, r, &in, 16<<10) {
		return
	}
	id, err := h.m.PostProfitAllocation(r.Context(), financeScopeFrom(r, p), p.UserID, p.RoleCode(), in)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "profit-management-post", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "status": "POSTED"})
}

func (h *financeProfitHandlers) reverseProfitAllocation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSONLimit(w, r, &in, 8<<10)
	if err := h.m.ReverseProfitAllocation(r.Context(), p.MerchantID, p.UserID, r.PathValue("id"), in.Reason); err != nil {
		writeFinanceEndpointErr(h.logger, w, "profit-management-reverse", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeProfitHandlers) retainedEarningsEntry(w http.ResponseWriter, r *http.Request) {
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
		writeFinanceEndpointErr(h.logger, w, "profit-management-retained-earnings", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeProfitHandlers) createProfitDistribution(w http.ResponseWriter, r *http.Request) {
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
		writeFinanceEndpointErr(h.logger, w, "profit-management-distribution-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (h *financeProfitHandlers) approveProfitDistribution(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.ApproveProfitDistribution(r.Context(), p.MerchantID, p.UserID, p.RoleCode(), r.PathValue("id")); err != nil {
		writeFinanceEndpointErr(h.logger, w, "profit-management-distribution-approve", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeProfitHandlers) payProfitDistribution(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.MarkProfitDistributionPaid(r.Context(), p.MerchantID, p.UserID, r.PathValue("id")); err != nil {
		writeFinanceEndpointErr(h.logger, w, "profit-management-distribution-pay", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// -----------------------------------------------------------------------------
// Asset Management Handlers
// -----------------------------------------------------------------------------

func (h *financeLedgerHandlers) assetOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	forceRefresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true")
	res, err := h.m.GetAssetOverview(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), forceRefresh)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "assets-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeLedgerHandlers) createAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.UpsertAssetRequest
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	item, err := h.m.CreateAsset(r.Context(), financeScopeFrom(r, p), p.UserID, req)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "assets-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *financeLedgerHandlers) updateAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.UpsertAssetRequest
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	if err := h.m.UpdateAsset(r.Context(), financeScopeFrom(r, p), p.UserID, r.PathValue("id"), req); err != nil {
		writeFinanceEndpointErr(h.logger, w, "assets-update", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) runDepreciation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.RunDepreciationRequest
	if !decodeJSONLimit(w, r, &req, 8<<10) {
		return
	}
	count, total, err := h.m.RunDepreciation(r.Context(), financeScopeFrom(r, p), p.UserID, req)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "assets-depreciate", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"processed_count": count, "total_depreciation": total})
}

func (h *financeLedgerHandlers) recordAssetMaintenance(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.RecordMaintenanceRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.RecordMaintenance(r.Context(), financeScopeFrom(r, p), p.UserID, r.PathValue("id"), req); err != nil {
		writeFinanceEndpointErr(h.logger, w, "assets-maintenance", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) transferAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.TransferAssetRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.TransferAsset(r.Context(), financeScopeFrom(r, p), p.UserID, p.RoleCode(), r.PathValue("id"), req); err != nil {
		writeFinanceEndpointErr(h.logger, w, "assets-transfer", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) disposeAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.DisposeAssetRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.DisposeAsset(r.Context(), financeScopeFrom(r, p), p.UserID, p.RoleCode(), r.PathValue("id"), req); err != nil {
		writeFinanceEndpointErr(h.logger, w, "assets-dispose", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

// -----------------------------------------------------------------------------
// Liability Management Handlers
// -----------------------------------------------------------------------------

func (h *financeLedgerHandlers) liabilityOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	forceRefresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true")
	res, err := h.m.GetLiabilityOverview(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), forceRefresh)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "liabilities-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeLedgerHandlers) createLiability(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.UpsertLiabilityRequest
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	item, err := h.m.CreateLiability(r.Context(), financeScopeFrom(r, p), p.UserID, req)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "liabilities-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *financeLedgerHandlers) recordLiabilityPayment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.RecordLiabilityPaymentRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.RecordLiabilityPayment(r.Context(), financeScopeFrom(r, p), p.UserID, r.PathValue("id"), req); err != nil {
		writeFinanceEndpointErr(h.logger, w, "liabilities-payment", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) cancelLiability(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSONLimit(w, r, &req, 4<<10)
	if err := h.m.CancelLiability(r.Context(), financeScopeFrom(r, p), p.UserID, r.PathValue("id"), req.Reason); err != nil {
		writeFinanceEndpointErr(h.logger, w, "liabilities-cancel", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// -----------------------------------------------------------------------------
// Cash Flow Management Handlers
// -----------------------------------------------------------------------------

func (h *financeLedgerHandlers) cashFlowOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	forceRefresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true")
	res, err := h.m.GetCashFlowOverview(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), forceRefresh)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeLedgerHandlers) createCashAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.CreateCashAccountRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	id, err := h.m.CreateCashAccount(r.Context(), financeScopeFrom(r, p), p.UserID, req)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-account-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (h *financeLedgerHandlers) updateCashAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.CreateCashAccountRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.UpdateCashAccount(r.Context(), financeScopeFrom(r, p), p.UserID, r.PathValue("id"), req); err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-account-update", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) deleteCashAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.DeleteCashAccount(r.Context(), financeScopeFrom(r, p), p.UserID, r.PathValue("id")); err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-account-delete", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) recordCashTransaction(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.RecordCashTransactionRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	id, err := h.m.RecordCashTransaction(r.Context(), financeScopeFrom(r, p), p.UserID, req)
	if err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-tx-create", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (h *financeLedgerHandlers) reverseCashTransaction(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.ReverseCashTransaction(r.Context(), financeScopeFrom(r, p), p.UserID, r.PathValue("id")); err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-tx-reverse", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) toggleReconcileTransaction(w http.ResponseWriter, r *http.Request) {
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
	if err := h.m.ToggleReconcileTransaction(r.Context(), financeScopeFrom(r, p), r.PathValue("id"), req.Reconciled); err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-tx-reconcile", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) saveCashBudget(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.SaveCashBudgetRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.SaveCashBudget(r.Context(), financeScopeFrom(r, p), p.UserID, req); err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-budget-save", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (h *financeLedgerHandlers) confirmCashReconciliation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req finance.ConfirmReconciliationRequest
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	if err := h.m.ConfirmCashReconciliation(r.Context(), financeScopeFrom(r, p), p.UserID, p.RoleCode(), req); err != nil {
		writeFinanceEndpointErr(h.logger, w, "cash-flow-recon-confirm", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}
