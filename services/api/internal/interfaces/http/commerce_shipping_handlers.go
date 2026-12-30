package httpapi

import (
	"encoding/json"
	"net/http"
)

// shippingLabels returns what the package labels and the courier handover
// sheet of the selected orders show (POST so a bulk job of up to
// commerce.MaxShippingLabels ids fits in the body).
func (h *commerceHandlers) shippingLabels(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		OrderIDs []string `json:"order_ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "body harus berisi order_ids")
		return
	}
	res, err := h.m.ShippingLabels(r.Context(), h.scopeFrom(r, p), req.OrderIDs)
	if err != nil {
		h.writeErr(w, "commerce_shipping_labels", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
