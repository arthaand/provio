package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"sentrix/api/internal/application/hpp"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/finance"
	"sentrix/api/internal/insight"
	"sentrix/api/internal/insight/models"
	"sentrix/api/internal/ports/repositories"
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
) {
	// 1. Overview & P&L + Marketplace Settlement Reconciliation
	mux.Handle("GET /api/v1/finance/overview", read(h.overview))
	mux.Handle("GET /api/v1/finance/settlements", read(h.settlements))
	mux.Handle("GET /api/v1/finance/product-costs", read(h.productCosts))
	mux.Handle("GET /api/v1/finance/profit-overview", read(h.profitOverview))
	mux.Handle("GET /api/v1/finance/product-history", read(h.productHistory))
	mux.Handle("GET /api/v1/finance/calculator-defaults", read(h.calculatorDefaults))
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

	// 4. Variant HPP & Fee Rates for Profit Calculator & Missing-HPP Reconciliation in PROViO Finance
	mux.Handle("GET /api/v1/finance/product-cost", read(h.listProductCosts))
	mux.Handle("PUT /api/v1/finance/missing-hpp", write(h.updateMissingHPP))
}

func (h *financeHandlers) scopeFrom(r *http.Request, p dom.Principal) finance.Scope {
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
	if h.logger != nil {
		h.logger.Error("provio finance endpoint failed", "endpoint", endpoint, "err", err)
	}
	writeFinanceErr(w, err)
}

func (h *financeHandlers) overview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	ov, err := h.m.GetOverview(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"))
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
	items, err := h.m.ProductCosts(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"), q.Get("basis") == "completed", q.Get("level") == "variant")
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
	out, err := h.m.ProfitOverview(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"), q.Get("basis") == "completed")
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
	out, err := h.m.ProductHistory(r.Context(), h.scopeFrom(r, p), key, q.Get("from"), q.Get("to"))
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
	out, err := h.m.CalculatorDefaults(r.Context(), h.scopeFrom(r, p), r.URL.Query().Get("sku"))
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
	listSettlements := h.m.ListSettlements
	if strings.EqualFold(q.Get("include_profit"), "true") {
		listSettlements = h.m.ListSettlementsWithProfit
	}
	res, err := listSettlements(
		r.Context(),
		h.scopeFrom(r, p),
		q.Get("from"),
		q.Get("to"),
		q.Get("status"),
		q.Get("q"),
		limit,
		offset,
	)
	if err != nil {
		h.writeErr(w, "settlements", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---- Seller balance and reconciliation (finance.wallet_transactions) ---------

func (h *financeHandlers) balance(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.m.BalanceInfo(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"))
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
	items, total, err := h.m.Payouts(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"), q.Get("status"), q.Get("q"))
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
	items, total, err := h.m.BalanceMovements(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"), q.Get("category"), q.Get("q"))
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

func (h *financeHandlers) costCategories(w http.ResponseWriter, r *http.Request) {
	if h.insight == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	items, err := h.insight.Costs.GetCategories(r.Context())
	if err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *financeHandlers) calculationTypes(w http.ResponseWriter, r *http.Request) {
	if h.insight == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	items, err := h.insight.Costs.GetCalculationTypes(r.Context())
	if err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *financeHandlers) costSourceTypes(w http.ResponseWriter, r *http.Request) {
	if h.insight == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	items, err := h.insight.Costs.GetCostSourceTypes(r.Context())
	if err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *financeHandlers) listCosts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok || h.insight == nil {
		return
	}
	ctx, ok := h.insightCostCtx(w, r, p)
	if !ok {
		return
	}
	limit, page := queryInt(r, "limit", 50), queryInt(r, "page", 1)
	costs, total, err := h.insight.Costs.GetCosts(
		ctx,
		p.MerchantID,
		r.URL.Query().Get("search"),
		queryDefault(r, "sortBy", "name"),
		queryDefault(r, "direction", "asc"),
		limit,
		(page-1)*limit,
	)
	if err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": costs, "total": total})
}

func (h *financeHandlers) createCost(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok || h.insight == nil {
		return
	}
	ctx, ok := h.insightCostCtx(w, r, p)
	if !ok {
		return
	}
	if insight.StoreFrom(ctx) == "" || insight.StoreFrom(ctx) == NilStoreSentinelUUID {
		writeError(w, http.StatusBadRequest, "store_required", "Pilih satu Store di bagian atas untuk menambahkan aturan biaya.")
		return
	}
	var c models.Cost
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	if err := h.insight.Costs.CreateCost(ctx, p.MerchantID, c); err != nil {
		writeFinanceErr(w, err)
		return
	}
	h.insight.Cache.Invalidate(p.MerchantID)
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Biaya berhasil disimpan ke PROViO Finance"})
}

func (h *financeHandlers) updateCost(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok || h.insight == nil {
		return
	}
	ctx, ok := h.insightCostCtx(w, r, p)
	if !ok {
		return
	}
	if insight.StoreFrom(ctx) == "" || insight.StoreFrom(ctx) == NilStoreSentinelUUID {
		writeError(w, http.StatusBadRequest, "store_required", "Pilih satu Store di bagian atas untuk mengubah aturan biaya.")
		return
	}
	id, validID := pathInt(r, "id")
	if !validID {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID biaya tidak valid")
		return
	}
	var c models.Cost
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	if err := h.insight.Costs.UpdateCost(ctx, p.MerchantID, int64(id), c); err != nil {
		writeFinanceErr(w, err)
		return
	}
	h.insight.Cache.Invalidate(p.MerchantID)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Biaya berhasil diperbarui"})
}

func (h *financeHandlers) deleteCost(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok || h.insight == nil {
		return
	}
	ctx, ok := h.insightCostCtx(w, r, p)
	if !ok {
		return
	}
	if insight.StoreFrom(ctx) == "" || insight.StoreFrom(ctx) == NilStoreSentinelUUID {
		writeError(w, http.StatusBadRequest, "store_required", "Pilih satu Store di bagian atas untuk menghapus aturan biaya.")
		return
	}
	id, validID := pathInt(r, "id")
	if !validID {
		writeError(w, http.StatusBadRequest, "invalid_id", "ID biaya tidak valid")
		return
	}
	if err := h.insight.Costs.DeleteCost(ctx, p.MerchantID, int64(id)); err != nil {
		writeFinanceErr(w, err)
		return
	}
	h.insight.Cache.Invalidate(p.MerchantID)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Biaya berhasil dihapus"})
}

// ---- Operational Expenses (finance.expense_entries) ------------------------

func (h *financeHandlers) listExpenses(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	catID, _ := strconv.ParseInt(strings.TrimSpace(q.Get("category_id")), 10, 64)
	items, err := h.m.ListExpenses(
		r.Context(),
		h.scopeFrom(r, p),
		q.Get("from"),
		q.Get("to"),
		q.Get("status"),
		q.Get("q"),
		catID,
	)
	if err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *financeHandlers) validateExpenseStoreAccess(w http.ResponseWriter, r *http.Request, p dom.Principal, in *finance.ExpenseInput) bool {
	if strings.TrimSpace(in.SellerStoreID) == "" {
		active := strings.TrimSpace(StoreIDFrom(r.Context()))
		if active != "" && active != NilStoreSentinelUUID {
			in.SellerStoreID = active
		}
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		if strings.TrimSpace(in.SellerStoreID) == "" || !p.CanAccessStore(in.SellerStoreID) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Pilih salah satu Store yang diizinkan pada akun Anda.")
			return false
		}
	}
	return true
}

func (h *financeHandlers) createExpense(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in finance.ExpenseInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	if !h.validateExpenseStoreAccess(w, r, p, &in) {
		return
	}
	saved, err := h.m.CreateExpense(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (h *financeHandlers) updateExpense(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if p.StoreScope() == dom.StoreScopeSelected {
		existing, gErr := h.m.GetExpense(r.Context(), p.MerchantID, id)
		if gErr != nil {
			writeFinanceErr(w, gErr)
			return
		}
		if !p.CanAccessStore(existing.SellerStoreID) && !p.CanAccessStore(existing.StoreCode) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke jurnal pengeluaran Store tersebut.")
			return
		}
	}
	var in finance.ExpenseInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	if !h.validateExpenseStoreAccess(w, r, p, &in) {
		return
	}
	saved, err := h.m.UpdateExpense(r.Context(), p.MerchantID, p.UserID, id, in)
	if err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (h *financeHandlers) deleteExpense(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if p.StoreScope() == dom.StoreScopeSelected {
		existing, gErr := h.m.GetExpense(r.Context(), p.MerchantID, id)
		if gErr != nil {
			writeFinanceErr(w, gErr)
			return
		}
		if !p.CanAccessStore(existing.SellerStoreID) && !p.CanAccessStore(existing.StoreCode) {
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke jurnal pengeluaran Store tersebut.")
			return
		}
	}
	if err := h.m.DeleteExpense(r.Context(), p.MerchantID, p.UserID, id); err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *financeHandlers) listProductCosts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok || h.insight == nil {
		return
	}
	ctx, ok := h.insightCostCtx(w, r, p)
	if !ok {
		return
	}
	limit, page := min(max(queryInt(r, "limit", 10), 1), 200), max(queryInt(r, "page", 1), 1)
	list, total, err := h.insight.ProductCosts(ctx, p.MerchantID, r.URL.Query().Get("search"), limit, (page-1)*limit)
	if err != nil {
		writeFinanceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list, "total": total, "page": page, "limit": limit})
}

func (h *financeHandlers) updateMissingHPP(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if h.hpp == nil {
		writeError(w, http.StatusServiceUnavailable, "hpp_unavailable", "Layanan manajemen HPP belum tersedia")
		return
	}
	var req struct {
		Items []repositories.CostUpdate `json:"items"`
		Note  string                    `json:"note"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<20) {
		return
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = "Diperbarui dari PROViO Finance (Rekonsiliasi SKU Tanpa Harga Modal)"
	}
	ctx := r.Context()
	if p.StoreScope() == dom.StoreScopeSelected {
		refs := p.AllowedStoreRefs()
		if len(refs) == 0 {
			refs = []string{NilStoreSentinelUUID}
		}
		ctx = repositories.WithCostStoreRefs(ctx, refs)
	}
	res, err := h.hpp.Update(ctx, p.MerchantID, req.Items, note, p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if h.insight != nil {
		h.insight.RefreshSoon(p.MerchantID, "HPP", h.logger)
	}
	writeJSON(w, http.StatusOK, res)
}
