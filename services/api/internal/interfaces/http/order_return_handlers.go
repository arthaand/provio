package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"sentrix/api/internal/application/orderreturns"
	"sentrix/api/internal/application/synchub"
	"sentrix/api/internal/ports/repositories"
)

// orderReturnHandlers serves returned order lines (audit F-05).
type orderReturnHandlers struct {
	svc     *orderreturns.Service
	syncHub *synchub.Service
}

// GET /api/v1/returns?status=AWAITING
func (h *orderReturnHandlers) list(w http.ResponseWriter, r *http.Request) {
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

// POST /api/v1/returns/{returnId}/receive
func (h *orderReturnHandlers) receive(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		WarehouseID string `json:"warehouse_id"`
		Sellable    int    `json:"sellable_qty"`
		Damaged     int    `json:"damaged_qty"`
		Note        string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ret, err := h.svc.Receive(r.Context(), p.MerchantID, r.PathValue("returnId"), repositories.ReceiveReturnInput{
		WarehouseID: req.WarehouseID, Sellable: req.Sellable, Damaged: req.Damaged, Note: req.Note, ActorID: p.UserID,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if h.syncHub != nil && ret.QtySellable > 0 {
		go func(sellerID, variantID string) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			h.syncHub.TriggerAutoInventorySync(ctx, sellerID, []string{variantID}, synchub.ReasonWarehouseMovement)
		}(p.MerchantID, ret.VariantID)
	}
	writeJSON(w, http.StatusOK, ret)
}

// POST /api/v1/returns/{returnId}/close
func (h *orderReturnHandlers) close(w http.ResponseWriter, r *http.Request) {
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
	ret, err := h.svc.Close(r.Context(), p.MerchantID, r.PathValue("returnId"), req.Note, p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ret)
}
