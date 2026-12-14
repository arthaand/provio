package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"sentrix/api/internal/application/stockadjustment"
	"sentrix/api/internal/application/synchub"
	"sentrix/api/internal/ports/repositories"
)

type stockAdjustmentHandlers struct {
	svc     *stockadjustment.Service
	syncHub *synchub.Service
}

// GET /api/v1/stock-adjustments?status=&limit=
func (h *stockAdjustmentHandlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.svc.List(r.Context(), p.MerchantID, r.URL.Query().Get("status"), limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/v1/stock-adjustments
func (h *stockAdjustmentHandlers) create(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		WarehouseID string `json:"warehouse_id"`
		SKU         string `json:"sku"`
		Type        string `json:"adjustment_type"`
		AdjustedQty int    `json:"adjusted_qty"`
		Reason      string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	adj, changedVariantID, err := h.svc.Create(r.Context(), p.MerchantID, repositories.CreateStockAdjustmentInput{
		WarehouseID: req.WarehouseID,
		SKU:         req.SKU,
		Type:        req.Type,
		AdjustedQty: req.AdjustedQty,
		Reason:      req.Reason,
		ActorID:     p.UserID,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	h.pushChanged(p.MerchantID, changedVariantID)
	writeJSON(w, http.StatusCreated, adj)
}

// POST /api/v1/stock-adjustments/{adjustmentId}/approve
func (h *stockAdjustmentHandlers) approve(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	adj, changedVariantID, err := h.svc.Approve(r.Context(), p.MerchantID, r.PathValue("adjustmentId"), p.UserID, req.Note)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	h.pushChanged(p.MerchantID, changedVariantID)
	writeJSON(w, http.StatusOK, adj)
}

// POST /api/v1/stock-adjustments/{adjustmentId}/reject
func (h *stockAdjustmentHandlers) reject(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	adj, err := h.svc.Reject(r.Context(), p.MerchantID, r.PathValue("adjustmentId"), p.UserID, req.Note)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, adj)
}

func (h *stockAdjustmentHandlers) pushChanged(merchantID, variantID string) {
	if variantID == "" || h.syncHub == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		h.syncHub.TriggerAutoInventorySync(ctx, merchantID, []string{variantID}, synchub.ReasonWarehouseMovement)
	}()
}
