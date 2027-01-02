package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/insight/models"
	"PROVIO/api/internal/ports/repositories"
)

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
		financeScopeFrom(r, p),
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
