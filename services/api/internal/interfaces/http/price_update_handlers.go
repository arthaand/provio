package httpapi

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"

	"sentrix/api/internal/application/synchub"
	"sentrix/api/internal/finance"
)

// Price updates from the Profit Calculator: the listings of a SKU on the marketplaces,
// and sending a new price to the ones the user confirmed.
type priceUpdateHandlers struct {
	fin    *finance.Module
	sync   *synchub.Service
	logger *slog.Logger
}

const (
	minListingPrice = 100
	maxListingPrice = 1_000_000_000
)

// GET /api/v1/finance/price-targets?sku=…
func (h *priceUpdateHandlers) targets(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.fin.PriceTargets(r.Context(), (&financeHandlers{}).scopeFrom(r, p), r.URL.Query().Get("sku"))
	if err != nil {
		h.logger.Error("price targets failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Listing marketplace tidak dapat dimuat")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type priceUpdateResult struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// POST /api/v1/finance/price-update {sku, price, target_ids}
func (h *priceUpdateHandlers) update(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		SKU       string   `json:"sku"`
		Price     float64  `json:"price"`
		TargetIDs []string `json:"target_ids"`
	}
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	price := math.Round(req.Price)
	switch {
	case strings.TrimSpace(req.SKU) == "":
		writeError(w, http.StatusBadRequest, "invalid_input", "Pilih SKU terlebih dahulu")
		return
	case price < minListingPrice || price > maxListingPrice:
		writeError(w, http.StatusBadRequest, "invalid_input", "Harga harus antara Rp100 dan Rp1.000.000.000")
		return
	case len(req.TargetIDs) == 0 || len(req.TargetIDs) > 50:
		writeError(w, http.StatusBadRequest, "invalid_input", "Pilih listing marketplace yang akan diperbarui")
		return
	}
	// Only listings of this SKU in the user's stores can be changed.
	targets, err := h.fin.PriceTargets(r.Context(), (&financeHandlers{}).scopeFrom(r, p), req.SKU)
	if err != nil {
		h.logger.Error("price targets failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Listing marketplace tidak dapat dimuat")
		return
	}
	byID := map[string]finance.PriceTarget{}
	for _, t := range targets {
		byID[t.ID] = t
	}
	results := []priceUpdateResult{}
	for _, id := range req.TargetIDs {
		t, found := byID[id]
		res := priceUpdateResult{ID: id}
		switch {
		case !found:
			res.Error = "Listing tidak ditemukan untuk SKU ini"
		case !t.Supported:
			res.Error = "Update harga ke " + t.Channel + " belum didukung"
		case !t.Connected:
			res.Error = "Toko belum terhubung"
		default:
			if err := h.sync.PushVariantPrice(r.Context(), t.Channel, p.MerchantID, t.ChannelAccountID, t.ExternalProductID, t.ExternalVariantID, price); err != nil {
				if errors.Is(err, synchub.ErrPricePushUnsupported) {
					res.Error = err.Error()
				} else {
					res.Error = "Marketplace menolak: " + err.Error()
				}
				h.logger.Warn("price update failed", "target", id, "channel", t.Channel, "err", err)
			} else {
				res.OK = true
				if err := h.fin.RecordListingPrice(r.Context(), p.MerchantID, id, price); err != nil {
					h.logger.Warn("record listing price failed", "target", id, "err", err)
				}
				h.logger.Info("listing price updated", "target", id, "channel", t.Channel, "sku", req.SKU, "price", price, "actor", p.UserID)
			}
		}
		results = append(results, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"price": price, "results": results})
}

// GET /api/v1/finance/price-updates?channel_account_id=…
func (h *priceUpdateHandlers) history(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.fin.ListPriceUpdateImpacts(
		r.Context(),
		(&financeHandlers{}).scopeFrom(r, p),
		r.URL.Query().Get("channel_account_id"),
	)
	if err != nil {
		h.logger.Error("price update history failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Riwayat dampak update harga gagal dimuat")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
