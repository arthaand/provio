package httpapi

import (
	"context"
	"net/http"
	"time"

	"sentrix/api/internal/growth"
)

// Product Boost (Naikkan Produk) of PROViO Growth.

// GET /api/v1/growth/boost
func (h *growthHandlers) boostShops(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	shops, err := h.m.BoostShops(growthScopedContext(r, p), p.MerchantID)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shops": shops})
}

// GET /api/v1/growth/boost/{accountId}?mode=…&live=1 (mode: rank as if it were chosen; live: ask
// Shopee what is boosted now)
func (h *growthHandlers) boostDetail(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(growthScopedContext(r, p), 25*time.Second)
	defer cancel()
	d, err := h.m.BoostDetail(ctx, p.MerchantID, r.PathValue("accountId"), growth.BoostMode(r.URL.Query().Get("mode")), r.URL.Query().Get("live") == "1")
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// PUT /api/v1/growth/boost/{accountId}
func (h *growthHandlers) saveBoost(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var s growth.BoostSettings
	if !decodeJSONLimit(w, r, &s, 16<<10) {
		return
	}
	if err := h.m.SaveBoostSettings(growthScopedContext(r, p), p.MerchantID, p.UserID, r.PathValue("accountId"), s); err != nil {
		writeGrowthErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/v1/growth/boost/{accountId}/run {"product_ids": […]}; empty = the
// first products of the saved mode.
func (h *growthHandlers) runBoost(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		ProductIDs []string `json:"product_ids"`
	}
	if !decodeJSONLimit(w, r, &body, 4<<10) {
		return
	}
	ctx, cancel := context.WithTimeout(growthScopedContext(r, p), 25*time.Second)
	defer cancel()
	run, err := h.m.BoostNow(ctx, p.MerchantID, p.UserID, r.PathValue("accountId"), body.ProductIDs)
	if err != nil {
		writeGrowthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}
