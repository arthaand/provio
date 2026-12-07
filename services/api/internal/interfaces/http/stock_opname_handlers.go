package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"sentrix/api/internal/application/stockopname"
	"sentrix/api/internal/application/synchub"
	"sentrix/api/internal/ports/repositories"
)

// stockOpnameHandlers serves physical stock counts.
type stockOpnameHandlers struct {
	svc     *stockopname.Service
	syncHub *synchub.Service
}

// GET /api/v1/stock-opnames?status=
func (h *stockOpnameHandlers) list(w http.ResponseWriter, r *http.Request) {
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

// GET /api/v1/stock-opnames/categories?warehouse_id=
func (h *stockOpnameHandlers) categories(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ScopeCategories(r.Context(), p.MerchantID, r.URL.Query().Get("warehouse_id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/v1/stock-opnames
func (h *stockOpnameHandlers) create(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		WarehouseID string   `json:"warehouse_id"`
		Type        string   `json:"opname_type"`
		Category    string   `json:"category"`
		SKULimit    int      `json:"sku_limit"`
		VariantIDs  []string `json:"variant_ids"`
		BlindCount  *bool    `json:"blind_count"`
		Notes       string   `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	blind := true
	if req.BlindCount != nil {
		blind = *req.BlindCount
	}
	o, err := h.svc.Create(r.Context(), p.MerchantID, repositories.CreateOpnameInput{
		WarehouseID: req.WarehouseID, Type: req.Type, Category: req.Category, SKULimit: req.SKULimit,
		VariantIDs: req.VariantIDs, BlindCount: blind, Notes: req.Notes, ActorID: p.UserID,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, o)
}

// GET /api/v1/stock-opnames/{opnameId}
func (h *stockOpnameHandlers) get(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	d, err := h.svc.Get(r.Context(), p.MerchantID, r.PathValue("opnameId"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// PUT /api/v1/stock-opnames/{opnameId}/items/{itemId}  {"counted_qty": 12 | null, "note": ""}
func (h *stockOpnameHandlers) count(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		CountedQty *int   `json:"counted_qty"`
		Note       string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	it, err := h.svc.Count(r.Context(), p.MerchantID, r.PathValue("opnameId"), r.PathValue("itemId"), req.CountedQty, req.Note, p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

// POST /api/v1/stock-opnames/{opnameId}/scan  {"code": "SKU-or-barcode", "qty": 1}
func (h *stockOpnameHandlers) scan(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Code string `json:"code"`
		Qty  int    `json:"qty"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	it, added, err := h.svc.Scan(r.Context(), p.MerchantID, r.PathValue("opnameId"), req.Code, req.Qty, p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": it, "added": added})
}

// POST /api/v1/stock-opnames/{opnameId}/{action}: submit, approve, reject, cancel.
func (h *stockOpnameHandlers) action(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
		id := r.PathValue("opnameId")
		var (
			o   repositories.OpnameSummary
			err error
		)
		switch action {
		case "submit":
			var changed []string
			o, changed, err = h.svc.Submit(r.Context(), p.MerchantID, id, p.UserID)
			h.pushChanged(err, p.MerchantID, changed)
		case "approve":
			var changed []string
			o, changed, err = h.svc.Approve(r.Context(), p.MerchantID, id, p.UserID, req.Note)
			h.pushChanged(err, p.MerchantID, changed)
		case "reject":
			o, err = h.svc.Reject(r.Context(), p.MerchantID, id, p.UserID, req.Note)
		case "cancel":
			o, err = h.svc.Cancel(r.Context(), p.MerchantID, id, p.UserID, req.Note)
		}
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, o)
	}
}

// pushChanged pushes the stock of variants changed by an approved count.
func (h *stockOpnameHandlers) pushChanged(err error, merchantID string, changed []string) {
	if err != nil || len(changed) == 0 || h.syncHub == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		h.syncHub.TriggerAutoInventorySync(ctx, merchantID, changed, synchub.ReasonWarehouseMovement)
	}()
}
