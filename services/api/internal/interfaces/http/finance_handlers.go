package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"PROVIO/api/internal/application/hpp"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/insight"
)

type financeHandlers struct {
	m       *finance.Module
	hpp     *hpp.Service
	insight *insight.Module
	logger  *slog.Logger
}

func (h *financeHandlers) routes(
	mux *http.ServeMux,
	read func(http.HandlerFunc) http.Handler,
	write func(http.HandlerFunc) http.Handler,
	calcRead func(http.HandlerFunc) http.Handler,
) {
	fp := &financeProfitHandlers{m: h.m, logger: h.logger}
	fl := &financeLedgerHandlers{m: h.m, logger: h.logger}
	// 1. Overview & P&L + Marketplace Settlement Reconciliation
	mux.Handle("GET /api/v1/finance/financial-overview", read(h.financialOverview))
	mux.Handle("GET /api/v1/finance/overview", read(h.overview))
	mux.Handle("GET /api/v1/finance/settlements", read(h.settlements))
	mux.Handle("GET /api/v1/finance/product-costs", read(h.productCosts))
	mux.Handle("GET /api/v1/finance/profit-overview", read(h.profitOverview))
	mux.Handle("GET /api/v1/finance/product-history", read(h.productHistory))
	mux.Handle("GET /api/v1/finance/calculator-defaults", calcRead(h.calculatorDefaults))
	mux.Handle("GET /api/v1/finance/balance", read(h.balance))
	mux.Handle("GET /api/v1/finance/balance/orders", read(h.balanceOrders))
	mux.Handle("GET /api/v1/finance/balance/movements", read(h.balanceMovements))

	// 2. Cost Management (schema finance: finance.costs, finance.cost_categories, etc.)
	mux.Handle("GET /api/v1/finance/parent-skus", read(h.searchParentSKUs))
	mux.Handle("GET /api/v1/finance/costs/categories", read(h.costCategories))
	mux.Handle("GET /api/v1/finance/costs/calculation-types", read(h.calculationTypes))
	mux.Handle("GET /api/v1/finance/costs/cost-source-types", read(h.costSourceTypes))
	mux.Handle("GET /api/v1/finance/costs", read(h.listCosts))
	mux.Handle("POST /api/v1/finance/costs", write(h.createCost))
	mux.Handle("PUT /api/v1/finance/costs/{id}", write(h.updateCost))
	mux.Handle("DELETE /api/v1/finance/costs/{id}", write(h.deleteCost))

	// 3. Operational Expense Ledger (finance.expense_entries)
	mux.Handle("GET /api/v1/finance/expenses", read(h.listExpenses))
	mux.Handle("POST /api/v1/finance/expenses", write(h.createExpense))
	mux.Handle("PUT /api/v1/finance/expenses/{id}", write(h.updateExpense))
	mux.Handle("DELETE /api/v1/finance/expenses/{id}", write(h.deleteExpense))

	// 4. Variant HPP & Fee Rates for Profit Calculator & Missing-HPP Reconciliation
	mux.Handle("GET /api/v1/finance/product-cost", calcRead(h.listProductCosts))
	mux.Handle("PUT /api/v1/finance/missing-hpp", write(h.updateMissingHPP))

	// 5. Profit Management & Profit Allocation (Ledger-based)
	mux.Handle("GET /api/v1/finance/profit-management/overview", read(fp.profitManagementOverview))
	mux.Handle("PUT /api/v1/finance/profit-management/categories", write(fp.saveProfitCategories))
	mux.Handle("DELETE /api/v1/finance/profit-management/categories/{id}", write(fp.deleteProfitCategory))
	mux.Handle("PUT /api/v1/finance/profit-management/rules", write(fp.saveProfitRules))
	mux.Handle("POST /api/v1/finance/profit-management/allocations", write(fp.postProfitAllocation))
	mux.Handle("POST /api/v1/finance/profit-management/allocations/{id}/reverse", write(fp.reverseProfitAllocation))
	mux.Handle("POST /api/v1/finance/profit-management/retained-earnings/entry", write(fp.retainedEarningsEntry))
	mux.Handle("POST /api/v1/finance/profit-management/distributions", write(fp.createProfitDistribution))
	mux.Handle("POST /api/v1/finance/profit-management/distributions/{id}/approve", write(fp.approveProfitDistribution))
	mux.Handle("POST /api/v1/finance/profit-management/distributions/{id}/pay", write(fp.payProfitDistribution))

	// 6. Asset Management (Current, Fixed, Intangible, Depreciation, Maintenance, Transfers, Disposal)
	mux.Handle("GET /api/v1/finance/assets/overview", read(fl.assetOverview))
	mux.Handle("POST /api/v1/finance/assets", write(fl.createAsset))
	mux.Handle("PUT /api/v1/finance/assets/{id}", write(fl.updateAsset))
	mux.Handle("POST /api/v1/finance/assets/depreciate", write(fl.runDepreciation))
	mux.Handle("POST /api/v1/finance/assets/{id}/maintenance", write(fl.recordAssetMaintenance))
	mux.Handle("POST /api/v1/finance/assets/{id}/transfer", write(fl.transferAsset))
	mux.Handle("POST /api/v1/finance/assets/{id}/dispose", write(fl.disposeAsset))

	// 7. Liability Management (AP, Short-term, Long-term, Loans, Tax, Accrued, Installments, Payments)
	mux.Handle("GET /api/v1/finance/liabilities/overview", read(fl.liabilityOverview))
	mux.Handle("POST /api/v1/finance/liabilities", write(fl.createLiability))
	mux.Handle("POST /api/v1/finance/liabilities/{id}/payments", write(fl.recordLiabilityPayment))
	mux.Handle("POST /api/v1/finance/liabilities/{id}/cancel", write(fl.cancelLiability))

	// 8. Cash Flow Management (Accounts, Inflow, Outflow, Transfers, Budgets, Reconciliation)
	mux.Handle("GET /api/v1/finance/cash-flow/overview", read(fl.cashFlowOverview))
	mux.Handle("POST /api/v1/finance/cash-flow/accounts", write(fl.createCashAccount))
	mux.Handle("PUT /api/v1/finance/cash-flow/accounts/{id}", write(fl.updateCashAccount))
	mux.Handle("DELETE /api/v1/finance/cash-flow/accounts/{id}", write(fl.deleteCashAccount))
	mux.Handle("POST /api/v1/finance/cash-flow/transactions", write(fl.recordCashTransaction))
	mux.Handle("POST /api/v1/finance/cash-flow/transactions/{id}/reverse", write(fl.reverseCashTransaction))
	mux.Handle("POST /api/v1/finance/cash-flow/transactions/{id}/reconcile", write(fl.toggleReconcileTransaction))
	mux.Handle("POST /api/v1/finance/cash-flow/budgets", write(fl.saveCashBudget))
	mux.Handle("POST /api/v1/finance/cash-flow/reconciliations", write(fl.confirmCashReconciliation))
}

// financeScopeFrom is the merchant and store scope of a Finance request.
func financeScopeFrom(r *http.Request, p dom.Principal) finance.Scope {
	return finance.Scope{
		MerchantID:      p.MerchantID,
		StoreID:         strings.TrimSpace(StoreIDFrom(r.Context())),
		AllowedStoreIDs: p.AllowedStoreRefs(),
		Restricted:      p.StoreScope() == dom.StoreScopeSelected,
	}
}

func (h *financeHandlers) insightCostCtx(w http.ResponseWriter, r *http.Request, p dom.Principal) (context.Context, bool) {
	ctx := insight.WithMerchant(r.Context(), p.MerchantID)
	if storeID := strings.TrimSpace(StoreIDFrom(r.Context())); storeID != "" {
		resolved := storeID
		if h.insight != nil {
			resolved = h.insight.ResolveStoreID(ctx, p.MerchantID, storeID)
		} else if h.m != nil {
			resolved = h.m.ResolveStoreUUID(ctx, p.MerchantID, storeID)
		}
		var valid bool
		if ctx, valid = insight.WithStore(ctx, resolved); !valid {
			writeError(w, http.StatusBadRequest, "invalid_store", "Store tidak valid")
			return nil, false
		}
	} else if p.StoreScope() == dom.StoreScopeSelected {
		var valid bool
		if ctx, valid = insight.WithAllowedStores(ctx, p.AllowedStoreIDs()); !valid {
			writeError(w, http.StatusBadRequest, "invalid_store_scope", "Cakupan store tidak valid")
			return nil, false
		}
	}
	return ctx, true
}

func writeFinanceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, finance.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, finance.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "finance_error", err.Error())
	}
}

func (h *financeHandlers) writeErr(w http.ResponseWriter, endpoint string, err error) {
	writeFinanceEndpointErr(h.logger, w, endpoint, err)
}

// writeFinanceEndpointErr logs a failed Finance endpoint and answers with its status.
func writeFinanceEndpointErr(logger *slog.Logger, w http.ResponseWriter, endpoint string, err error) {
	if logger != nil {
		logger.Error("provio finance endpoint failed", "endpoint", endpoint, "err", err)
	}
	writeFinanceErr(w, err)
}

func (h *financeHandlers) financialOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	opts := finance.FinancialOverviewOpts{
		ForceRefresh:      q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true"),
		Lite:              q.Get("lite") == "1" || strings.EqualFold(q.Get("lite"), "true"),
		IncludeDashExtras: q.Get("include_dash_extras") == "1" || strings.EqualFold(q.Get("include_dash_extras"), "true"),
	}
	res, err := h.m.GetFinancialOverviewOpts(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), opts)
	if err != nil {
		h.writeErr(w, "financial-overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeHandlers) overview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	var (
		ov  finance.FinanceOverview
		err error
	)
	if q.Get("slim") == "1" || strings.EqualFold(q.Get("slim"), "true") {
		ov, err = h.m.GetOverviewSlim(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"))
	} else {
		ov, err = h.m.GetOverview(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"))
	}
	if err != nil {
		h.writeErr(w, "overview", err)
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

// productCosts is the /finance profit and loss of each product, for ProfitOS.
func (h *financeHandlers) productCosts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.m.ProductCosts(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), q.Get("basis") == "completed", q.Get("level") == "variant")
	if err != nil {
		h.writeErr(w, "product costs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *financeHandlers) profitOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	out, err := h.m.ProfitOverview(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), q.Get("basis") == "completed")
	if err != nil {
		h.writeErr(w, "profit overview", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *financeHandlers) productHistory(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	key := strings.TrimSpace(q.Get("key"))
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pilih produk"})
		return
	}
	out, err := h.m.ProductHistory(r.Context(), financeScopeFrom(r, p), key, q.Get("from"), q.Get("to"))
	if err != nil {
		h.writeErr(w, "product history", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *financeHandlers) calculatorDefaults(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	out, err := h.m.CalculatorDefaults(r.Context(), financeScopeFrom(r, p), r.URL.Query().Get("sku"))
	if err != nil {
		h.writeErr(w, "calculator defaults", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *financeHandlers) settlements(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	feeType := strings.TrimSpace(q.Get("fee_type"))
	var (
		res finance.SettlementPage
		err error
	)
	if feeType != "" {
		res, err = h.m.ListSettlementsByFee(
			r.Context(),
			financeScopeFrom(r, p),
			q.Get("from"),
			q.Get("to"),
			q.Get("status"),
			q.Get("q"),
			feeType,
			limit,
			offset,
		)
	} else if raw := strings.TrimSpace(q.Get("order_ids")); raw != "" {
		// Profit per order is what the orders page shows; a member can have it turned off.
		if !p.CanUseFeature(dom.FeatureOrderProfit) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "profit pesanan tidak diaktifkan untuk akun ini"})
			return
		}
		ids, ok := settlementOrderIDs(raw)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "order_ids tidak valid (maks 200 UUID)"})
			return
		}
		res, err = h.m.ListSettlementsWithProfit(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), "", "", 0, 0, ids)
	} else {
		listSettlements := h.m.ListSettlements
		if strings.EqualFold(q.Get("include_profit"), "true") {
			listSettlements = func(ctx context.Context, sc finance.Scope, from, to, ver, search string, limit, offset int) (finance.SettlementPage, error) {
				return h.m.ListSettlementsWithProfit(ctx, sc, from, to, ver, search, limit, offset, nil)
			}
		}
		res, err = listSettlements(
			r.Context(),
			financeScopeFrom(r, p),
			q.Get("from"),
			q.Get("to"),
			q.Get("status"),
			q.Get("q"),
			limit,
			offset,
		)
	}
	if err != nil {
		h.writeErr(w, "settlements", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

var settlementIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// settlementOrderIDs parses a comma-separated list of at most 200 order UUIDs.
func settlementOrderIDs(raw string) ([]string, bool) {
	parts := strings.Split(raw, ",")
	if len(parts) > 200 {
		return nil, false
	}
	ids := make([]string, 0, len(parts))
	for _, s := range parts {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !settlementIDPattern.MatchString(s) {
			return nil, false
		}
		ids = append(ids, s)
	}
	return ids, len(ids) > 0
}

// ---- Seller balance and reconciliation (finance.wallet_transactions) ---------

func (h *financeHandlers) balance(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.m.BalanceInfo(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"))
	if err != nil {
		h.writeErr(w, "balance", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *financeHandlers) balanceOrders(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, total, err := h.m.Payouts(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), q.Get("status"), q.Get("q"))
	if err != nil {
		h.writeErr(w, "balance orders", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *financeHandlers) balanceMovements(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, total, err := h.m.BalanceMovements(r.Context(), financeScopeFrom(r, p), q.Get("from"), q.Get("to"), q.Get("category"), q.Get("q"))
	if err != nil {
		h.writeErr(w, "balance movements", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// ---- Cost Management (finance.costs) ---------------------------------------

func (h *financeHandlers) searchParentSKUs(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.m.SearchParentSKUs(r.Context(), p.MerchantID, r.URL.Query().Get("q"), limit)
	if err != nil {
		h.writeErr(w, "parent-skus", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
