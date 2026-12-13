package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/purchasing"
	"sentrix/api/internal/application/synchub"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/ports/repositories"
)

type purchasingHandlers struct {
	svc     *purchasing.Service
	syncHub *synchub.Service
}

const purchaseBodyLimit = 256 << 10

// writePurchaseError shows the Indonesian rule message without the generic
// English prefix of the wrapped sentinel error.
func writePurchaseError(w http.ResponseWriter, err error) {
	msg := err.Error()
	if i := strings.Index(msg, ": "); i >= 0 {
		msg = msg[i+2:]
	}
	switch {
	case errors.Is(err, apperr.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", msg)
	case errors.Is(err, repositories.ErrPrecondition):
		writeError(w, http.StatusConflict, "precondition_failed", msg)
	default:
		writeDomainError(w, err)
	}
}

// ---------------------------------------------------------------------------
// Suppliers
// ---------------------------------------------------------------------------

func (h *purchasingHandlers) listSuppliers(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ListSuppliers(r.Context(), p.MerchantID)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

// GET /api/v1/purchase/parent-skus?q=…: master products to link to a supplier.
func (h *purchasingHandlers) searchParentSKUs(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.svc.SearchParentSKUs(r.Context(), p.MerchantID, r.URL.Query().Get("q"), limit)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *purchasingHandlers) getSupplier(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	s, err := h.svc.GetSupplier(r.Context(), p.MerchantID, r.PathValue("id"))
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *purchasingHandlers) createSupplier(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in purchasing.SupplierInput
	if !decodeJSONLimit(w, r, &in, purchaseBodyLimit) {
		return
	}
	s, err := h.svc.CreateSupplier(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, s)
}

func (h *purchasingHandlers) updateSupplier(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in purchasing.SupplierInput
	if !decodeJSONLimit(w, r, &in, purchaseBodyLimit) {
		return
	}
	s, err := h.svc.UpdateSupplier(r.Context(), p.MerchantID, p.UserID, r.PathValue("id"), in)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *purchasingHandlers) deleteSupplier(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteSupplier(r.Context(), p.MerchantID, p.UserID, r.PathValue("id")); err != nil {
		writePurchaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Purchase orders
// ---------------------------------------------------------------------------

func poAllowedForPrincipal(p dom.Principal, po purchasing.PurchaseOrder) bool {
	if p.StoreScope() != dom.StoreScopeSelected {
		return true
	}
	return p.CanAccessStore(po.StoreID) || p.CanAccessStore(po.StoreCode)
}

func poMatchesActiveFilter(activeStore string, po purchasing.PurchaseOrder, allowGeneral bool) bool {
	if activeStore == "" {
		return true
	}
	if activeStore == NilStoreSentinelUUID {
		return false
	}
	if strings.EqualFold(po.StoreID, activeStore) || strings.EqualFold(po.StoreCode, activeStore) {
		return true
	}
	if allowGeneral && strings.TrimSpace(po.StoreID) == "" && strings.TrimSpace(po.StoreCode) == "" {
		return true
	}
	return false
}

func (h *purchasingHandlers) requireExistingPOAccess(w http.ResponseWriter, r *http.Request, p dom.Principal, poID string) (purchasing.PurchaseOrder, bool) {
	po, err := h.svc.GetPurchaseOrder(r.Context(), p.MerchantID, poID)
	if err != nil {
		writePurchaseError(w, err)
		return purchasing.PurchaseOrder{}, false
	}
	if !poAllowedForPrincipal(p, po) {
		writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke Purchase Order store tersebut.")
		return purchasing.PurchaseOrder{}, false
	}
	return po, true
}

func (h *purchasingHandlers) listOrders(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	activeStore := strings.TrimSpace(StoreIDFrom(r.Context()))
	if activeStore == NilStoreSentinelUUID {
		writeJSON(w, http.StatusOK, map[string]any{"items": []purchasing.PurchaseOrder{}})
		return
	}
	list, err := h.svc.ListPurchaseOrders(r.Context(), p.MerchantID)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	allowGeneral := p.StoreScope() != dom.StoreScopeSelected
	explicitQueryStore := strings.TrimSpace(r.URL.Query().Get("store_id"))
	filterByActive := explicitQueryStore != "" && !strings.EqualFold(explicitQueryStore, "ALL")
	filtered := make([]purchasing.PurchaseOrder, 0, len(list))
	for _, po := range list {
		if !poAllowedForPrincipal(p, po) {
			continue
		}
		if filterByActive && !poMatchesActiveFilter(activeStore, po, allowGeneral) {
			continue
		}
		filtered = append(filtered, po)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": filtered})
}

func (h *purchasingHandlers) getOrder(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	po, ok := h.requireExistingPOAccess(w, r, p, r.PathValue("id"))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, po)
}

func checkPOStoreAccess(w http.ResponseWriter, p interface {
	CanAccessStore(string) bool
}, storeID string) bool {
	trimmed := strings.TrimSpace(storeID)
	if trimmed == "" || strings.EqualFold(trimmed, "ALL") {
		// If user is restricted to SELECTED_STORES, CanAccessStore("*") is false.
		if !p.CanAccessStore("__all_stores_probe__") {
			writeError(w, http.StatusForbidden, "store_forbidden",
				"Akun Anda dibatasi pada store tertentu; silakan pilih salah satu store yang diizinkan.")
			return false
		}
		return true
	}
	if !p.CanAccessStore(trimmed) {
		writeError(w, http.StatusForbidden, "store_forbidden",
			"Akun Anda tidak memiliki akses ke store yang dipilih.")
		return false
	}
	return true
}

func (h *purchasingHandlers) createOrder(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in purchasing.POInput
	if !decodeJSONLimit(w, r, &in, purchaseBodyLimit) {
		return
	}
	if !checkPOStoreAccess(w, p, in.StoreID) {
		return
	}
	po, err := h.svc.CreatePurchaseOrder(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, po)
}

func (h *purchasingHandlers) updateOrder(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireExistingPOAccess(w, r, p, r.PathValue("id")); !ok {
		return
	}
	var in purchasing.POInput
	if !decodeJSONLimit(w, r, &in, purchaseBodyLimit) {
		return
	}
	if !checkPOStoreAccess(w, p, in.StoreID) {
		return
	}
	po, err := h.svc.UpdatePurchaseOrder(r.Context(), p.MerchantID, p.UserID, r.PathValue("id"), in)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, po)
}

func (h *purchasingHandlers) orderAction(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireExistingPOAccess(w, r, p, r.PathValue("id")); !ok {
		return
	}
	var req struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	po, err := h.svc.TransitionPurchaseOrder(r.Context(), p.MerchantID, p.UserID, r.PathValue("id"),
		purchasing.Action(req.Action), req.Note)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, po)
}

// ---------------------------------------------------------------------------
// Goods receiving
// ---------------------------------------------------------------------------

func (h *purchasingHandlers) listReceivings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	activeStore := strings.TrimSpace(StoreIDFrom(r.Context()))
	if activeStore == NilStoreSentinelUUID {
		writeJSON(w, http.StatusOK, map[string]any{"items": []purchasing.GoodsReceiving{}})
		return
	}
	list, err := h.svc.ListGoodsReceivings(r.Context(), p.MerchantID)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		pos, poErr := h.svc.ListPurchaseOrders(r.Context(), p.MerchantID)
		if poErr != nil {
			writePurchaseError(w, poErr)
			return
		}
		allowedPO := make(map[string]bool, len(pos))
		for _, po := range pos {
			if poAllowedForPrincipal(p, po) {
				allowedPO[po.ID] = true
			}
		}
		filtered := make([]purchasing.GoodsReceiving, 0, len(list))
		for _, g := range list {
			if allowedPO[g.POID] {
				filtered = append(filtered, g)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *purchasingHandlers) getReceiving(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	g, err := h.svc.GetGoodsReceiving(r.Context(), p.MerchantID, r.PathValue("id"))
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && g.POID != "" {
		if _, ok := h.requireExistingPOAccess(w, r, p, g.POID); !ok {
			return
		}
	}
	writeJSON(w, http.StatusOK, g)
}

func (h *purchasingHandlers) postReceiving(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in purchasing.GRNInput
	if !decodeJSONLimit(w, r, &in, purchaseBodyLimit) {
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && strings.TrimSpace(in.POID) != "" {
		if _, ok := h.requireExistingPOAccess(w, r, p, in.POID); !ok {
			return
		}
	}
	g, replayed, err := h.svc.PostGoodsReceiving(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	if h.syncHub != nil && !replayed {
		// Accepted units raise sellable stock: push it to the marketplaces like any
		// other warehouse movement. Damaged / rejected units do not change it.
		var variants []string
		for _, l := range g.Lines {
			if l.AcceptedQty > 0 {
				variants = append(variants, l.VariantID)
			}
		}
		if len(variants) > 0 {
			go func(sellerID string, ids []string) {
				bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				h.syncHub.TriggerAutoInventorySync(bgCtx, sellerID, ids, synchub.ReasonWarehouseMovement)
			}(p.MerchantID, variants)
		}
	}
	writeJSON(w, createdOrReplayed(replayed), map[string]any{"receiving": g, "replayed": replayed})
}

func (h *purchasingHandlers) listLocations(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ListLocations(r.Context(), p.MerchantID)
	if err != nil {
		writePurchaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

// POST /api/v1/purchase/orders/{id}/costs — an additional cost (import / local
// shipping, customs …) on an order that is not cancelled.
func (h *purchasingHandlers) addOrderCost(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireExistingPOAccess(w, r, p, r.PathValue("id")); !ok {
		return
	}
	var in purchasing.AdditionalCostInput
	if !decodeJSON(w, r, &in) {
		return
	}
	po, err := h.svc.AddAdditionalCost(r.Context(), p.MerchantID, p.UserID, r.PathValue("id"), in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, po)
}

// DELETE /api/v1/purchase/orders/{id}/costs/{costId}
func (h *purchasingHandlers) deleteOrderCost(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if _, ok := h.requireExistingPOAccess(w, r, p, r.PathValue("id")); !ok {
		return
	}
	po, err := h.svc.DeleteAdditionalCost(r.Context(), p.MerchantID, p.UserID, r.PathValue("id"), r.PathValue("costId"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, po)
}
