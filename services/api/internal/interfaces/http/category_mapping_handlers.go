package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"PROVIO/api/internal/application/apperr"
	catalogapp "PROVIO/api/internal/application/catalog"
	"PROVIO/api/internal/application/channelintegration"
)

// categoryMappingHandlers serve the marketplace category pickers of the
// product form: search a marketplace's categories, read the category mapped to
// a PROViO category, save the seller's choice, and sync a marketplace's tree.
type categoryMappingHandlers struct {
	svc *catalogapp.CategoryMappingService
	ci  *shopeeHandlers // integration error mapping for the sync
}

// search: GET /api/v1/marketplace-categories?channel=SHOPEE&q=kaos&limit=30[&scope=root]
func (h *categoryMappingHandlers) search(w http.ResponseWriter, r *http.Request) {
	if _, ok := requirePrincipal(w, r); !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := h.svc.SearchCategories(r.Context(), q.Get("channel"), q.Get("q"), q.Get("scope") == "root", limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// suggestions: GET /api/v1/category-mappings?category_id=..&subcategory_id=..
func (h *categoryMappingHandlers) suggestions(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, counts, err := h.svc.Suggestions(r.Context(), p.MerchantID, q.Get("category_id"), q.Get("subcategory_id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "catalog_counts": counts})
}

// save: PUT /api/v1/category-mappings {category_id, items: [{channel_code, external_category_id}]}
func (h *categoryMappingHandlers) save(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		CategoryID string                     `json:"category_id"`
		Items      []catalogapp.MappingChoice `json:"items"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "body tidak valid")
		return
	}
	saved, err := h.svc.SaveMappings(r.Context(), p.MerchantID, req.CategoryID, req.Items)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": saved})
}

// sync: POST /api/v1/marketplace-categories/sync {channel_account_id}
func (h *categoryMappingHandlers) sync(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		ChannelAccountID string `json:"channel_account_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "body tidak valid")
		return
	}
	channel, n, err := h.svc.SyncCategories(r.Context(), p.MerchantID, req.ChannelAccountID)
	switch {
	case errors.Is(err, channelintegration.ErrIntegrationDisabled):
		writeError(w, http.StatusConflict, "marketplace_integration_disabled", err.Error())
	case errors.Is(err, channelintegration.ErrInvalidInput), errors.Is(err, apperr.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case err != nil:
		h.ci.writeIntegrationError(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"channel_code": channel, "synced": n})
	}
}

// create: POST /api/v1/categories {name, parent_id?, channel_code?, external_category_id?}
func (h *categoryMappingHandlers) create(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req catalogapp.NewCategoryInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "body tidak valid")
		return
	}
	cat, err := h.svc.CreateCategory(r.Context(), p.MerchantID, req)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cat)
}
