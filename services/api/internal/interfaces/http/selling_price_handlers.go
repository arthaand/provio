package httpapi

import (
	"net/http"

	catalogapp "PROVIO/api/internal/application/catalog"
	"PROVIO/api/internal/ports/repositories"
)

// sellingPriceHandlers change the selling price PROViO keeps for variants.
// Its own type so stockHandlers does not grow.
type sellingPriceHandlers struct{ svc *catalogapp.SellingPriceService }

// update: PUT /api/v1/products/variants/selling-price {items: [{variant_id|sku|parent_sku, selling_price}]}
func (h *sellingPriceHandlers) update(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Items []repositories.VariantSellingPriceUpdate `json:"items"`
	}
	if !decodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	res, err := h.svc.Update(r.Context(), p.MerchantID, req.Items)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
