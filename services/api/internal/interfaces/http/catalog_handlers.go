package httpapi

import (
	"net/http"
	"strconv"

	catalogapp "sentrix/api/internal/application/catalog"
	"sentrix/api/internal/domain/mapping"
)

const maxBatchBody = 512 << 10 // room for a 500-item batch

type catalogHandlers struct {
	mappings *catalogapp.MappingService
}

type variantItemDTO struct {
	Shopee struct {
		ItemID  int64  `json:"item_id"`
		ModelID int64  `json:"model_id"`
		SKU     string `json:"sku"`
	} `json:"shopee"`
	Loopa struct {
		MerchantID string `json:"merchant_id"`
		StoreID    string `json:"store_id"`
		ProductID  string `json:"product_id"`
		VariantID  string `json:"variant_id"`
		SKU        string `json:"sku"`
	} `json:"loopa"`
}

type variantBatchDTO struct {
	IntegrationStoreID string           `json:"integration_store_id"`
	Items              []variantItemDTO `json:"items"`
}

// createVariants stores a batch of Shopee variation -> Loopa variant mappings.
// The shop ID is derived from the store on the server side.
func (h *catalogHandlers) createVariants(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req variantBatchDTO
	if !decodeJSONLimit(w, r, &req, maxBatchBody) {
		return
	}
	if !uuidPattern.MatchString(req.IntegrationStoreID) {
		writeError(w, http.StatusBadRequest, "validation_error", "integration_store_id must be a UUID")
		return
	}

	batch := make([]mapping.VariantMapping, 0, len(req.Items))
	for _, it := range req.Items {
		batch = append(batch, mapping.VariantMapping{
			Shopee: mapping.ShopeeRef{ItemID: it.Shopee.ItemID, ModelID: it.Shopee.ModelID, SKU: it.Shopee.SKU},
			Loopa: mapping.LoopaRef{
				MerchantID: it.Loopa.MerchantID, StoreID: it.Loopa.StoreID,
				ProductID: it.Loopa.ProductID, VariantID: it.Loopa.VariantID, SKU: it.Loopa.SKU,
			},
		})
	}

	if err := h.mappings.CreateVariantMappings(r.Context(), p.MerchantID, req.IntegrationStoreID, batch); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"created": len(batch)})
}

func (h *catalogHandlers) listVariants(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "validation_error", "limit must be a positive integer")
			return
		}
		limit = n
	}

	rows, err := h.mappings.ListVariantMappings(r.Context(), p.MerchantID, limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]any{
			"integration_store_id": row.StoreID,
			"shop_id":              row.ShopID,
			"item_id":              row.ItemID,
			"model_id":             row.ModelID,
			"shopee_sku":           row.ShopeeSKU,
			"loopa_store_id":       row.LoopaStoreID,
			"loopa_product_id":     row.LoopaProductID,
			"loopa_variant_id":     row.LoopaVariantID,
			"internal_sku":         row.InternalSKU,
			"status":               row.Status,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
