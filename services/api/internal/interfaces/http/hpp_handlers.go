package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"sentrix/api/internal/application/hpp"
	"sentrix/api/internal/domain/costing"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/ports/repositories"
)

// hppHandlers serves HPP management of PROViO Procure, scoped to the active Seller Store.
type hppHandlers struct {
	svc *hpp.Service
}

// costStoreScopeContext resolves the requested Store (X-Store-ID or ?store_id=...) or,
// when omitted/"ALL" by a SELECTED_STORES member, enforces their allowed store list.
func costStoreScopeContext(r *http.Request, p dom.Principal) (context.Context, []string) {
	storeID := strings.TrimSpace(StoreIDFrom(r.Context()))
	if storeID == "" {
		storeID = strings.TrimSpace(r.URL.Query().Get("store_id"))
	}
	var refs []string
	if storeID != "" && !strings.EqualFold(storeID, "ALL") && !strings.EqualFold(storeID, "ALL_STORES") {
		refs = []string{storeID}
	} else if p.StoreScope() == dom.StoreScopeSelected {
		refs = p.AllowedStoreRefs()
		if len(refs) == 0 {
			refs = []string{NilStoreSentinelUUID}
		}
	}
	return repositories.WithCostStoreRefs(r.Context(), refs), refs
}

// GET /api/v1/purchase/costs?q=&category=&status=&sort=&store_id=&limit=&offset=
func (h *hppHandlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx, storeRefs := costStoreScopeContext(r, p)
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	page, err := h.svc.List(ctx, p.MerchantID, repositories.CostFilter{
		Search:    q.Get("q"),
		Category:  q.Get("category"),
		Status:    q.Get("status"),
		Sort:      q.Get("sort"),
		StoreRefs: storeRefs,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// PUT /api/v1/purchase/costs {"items": [{"variant_id"|"sku"|"parent_sku", "cost"}], "note"}
func (h *hppHandlers) update(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Items []repositories.CostUpdate `json:"items"`
		Note  string                    `json:"note"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<20) {
		return
	}
	ctx, _ := costStoreScopeContext(r, p)
	res, err := h.svc.Update(ctx, p.MerchantID, req.Items, req.Note, p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// POST /api/v1/purchase/costs/import {"rows": [{"sku", "cost"}], "note"}
func (h *hppHandlers) importCosts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Rows []hpp.ImportRow `json:"rows"`
		Note string          `json:"note"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<20) {
		return
	}
	ctx, _ := costStoreScopeContext(r, p)
	res, err := h.svc.Import(ctx, p.MerchantID, req.Rows, req.Note, p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// POST /api/v1/purchase/costs/apply-last-purchase {"variant_ids": []}
func (h *hppHandlers) applyLastPurchase(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		VariantIDs []string `json:"variant_ids"`
	}
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	ctx, _ := costStoreScopeContext(r, p)
	res, err := h.svc.ApplyLastPurchase(ctx, p.MerchantID, req.VariantIDs, p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// GET /api/v1/purchase/costs/history?variant_id=&store_id=&limit=
func (h *hppHandlers) history(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx, _ := costStoreScopeContext(r, p)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.svc.History(ctx, p.MerchantID, r.URL.Query().Get("variant_id"), limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GET /api/v1/purchase/costs/settings
func (h *hppHandlers) settings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	set, err := h.svc.Settings(r.Context(), p.MerchantID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

// PUT /api/v1/purchase/costs/settings
func (h *hppHandlers) saveSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req costing.Settings
	if !decodeJSON(w, r, &req) {
		return
	}
	set, err := h.svc.SaveSettings(r.Context(), p.MerchantID, req, p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

// POST /api/v1/purchase/costs/apply-all {"variant_ids", "cost", "scope": "SELECTED"|"PRODUCT", "note"}
func (h *hppHandlers) applyAll(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		VariantIDs []string `json:"variant_ids"`
		Cost       float64  `json:"cost"`
		Scope      string   `json:"scope"`
		Note       string   `json:"note"`
	}
	if !decodeJSONLimit(w, r, &req, 1<<20) {
		return
	}
	ctx, _ := costStoreScopeContext(r, p)
	res, err := h.svc.ApplyAll(ctx, p.MerchantID, repositories.ApplyAllInput{
		VariantIDs: req.VariantIDs, Cost: req.Cost, Scope: req.Scope, Note: req.Note, ActorID: p.UserID,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
