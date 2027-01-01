package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

type syncHubHandlers struct {
	svc    *synchub.Service
	logger *slog.Logger
}

func (h *syncHubHandlers) dashboard(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	storeID := StoreIDFrom(r.Context())
	if storeID == "" {
		storeID = r.URL.Query().Get("store_id")
	}
	sum, err := h.svc.Dashboard(r.Context(), p.MerchantID, storeID)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (h *syncHubHandlers) listProducts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	items, total, err := h.svc.ListProducts(
		r.Context(),
		p.MerchantID,
		StoreIDFrom(r.Context()),
		q.Get("source_account_id"),
		q.Get("q"),
		q.Get("category"),
		q.Get("sku"),
		q.Get("channel"),
		limit,
		offset,
	)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *syncHubHandlers) previewProductSync(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		RoutePattern   string   `json:"route_pattern"`
		Scope          string   `json:"scope"`
		SelectedFields []string `json:"selected_fields"`
		ProductIDs     []string `json:"product_ids"`
		CategoryFilter string   `json:"category_filter"`
		SearchQuery    string   `json:"search_query"`
		SellerStoreID  string   `json:"seller_store_id"`
		SourceAccount  string   `json:"source_account_id"`
		DestAccount    string   `json:"dest_account_id"`
	}
	if !decodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	storeID := strings.TrimSpace(req.SellerStoreID)
	if storeID != "" && !p.CanAccessStore(storeID) {
		writeError(w, http.StatusForbidden, "forbidden", "Anda tidak punya akses ke store ini")
		return
	}
	prev, err := h.svc.PreviewProductSync(r.Context(), synchub.StartProductSyncInput{
		SellerID:        p.MerchantID,
		ActorUserID:     p.UserID,
		RoutePattern:    req.RoutePattern,
		Scope:           req.Scope,
		SelectedFields:  req.SelectedFields,
		ProductIDs:      req.ProductIDs,
		CategoryFilter:  req.CategoryFilter,
		SearchQuery:     req.SearchQuery,
		StoreID:         storeID,
		SourceAccountID: strings.TrimSpace(req.SourceAccount),
		DestAccountID:   strings.TrimSpace(req.DestAccount),
	})
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, prev)
}

func (h *syncHubHandlers) startProductSync(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		RoutePattern   string   `json:"route_pattern"`
		Scope          string   `json:"scope"`
		SelectedFields []string `json:"selected_fields"`
		ProductIDs     []string `json:"product_ids"`
		CategoryFilter string   `json:"category_filter"`
		SearchQuery    string   `json:"search_query"`
		SellerStoreID  string   `json:"seller_store_id"`
		SourceAccount  string   `json:"source_account_id"`
		DestAccount    string   `json:"dest_account_id"`
		IdempotencyKey string   `json:"idempotency_key"`
	}
	if !decodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	storeID := strings.TrimSpace(req.SellerStoreID)
	if storeID != "" && !p.CanAccessStore(storeID) {
		writeError(w, http.StatusForbidden, "forbidden", "Anda tidak punya akses ke store ini")
		return
	}
	idem := strings.TrimSpace(req.IdempotencyKey)
	if idem == "" {
		idem = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	}
	// Enqueues asynchronously and returns HTTP 202 Accepted without blocking on marketplace HTTP!
	job, err := h.svc.StartProductSync(r.Context(), synchub.StartProductSyncInput{
		SellerID:        p.MerchantID,
		ActorUserID:     p.UserID,
		RoutePattern:    req.RoutePattern,
		Scope:           req.Scope,
		SelectedFields:  req.SelectedFields,
		ProductIDs:      req.ProductIDs,
		CategoryFilter:  req.CategoryFilter,
		SearchQuery:     req.SearchQuery,
		StoreID:         storeID,
		SourceAccountID: strings.TrimSpace(req.SourceAccount),
		DestAccountID:   strings.TrimSpace(req.DestAccount),
		IdempotencyKey:  idem,
	})
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (h *syncHubHandlers) listInventory(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	mismatchesOnly := q.Get("mismatches_only") == "true" || q.Get("mismatches_only") == "1"
	items, total, err := h.svc.ListInventory(
		r.Context(),
		p.MerchantID,
		StoreIDFrom(r.Context()),
		q.Get("q"),
		q.Get("warehouse_id"),
		q.Get("channel"),
		mismatchesOnly,
		limit,
		offset,
	)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *syncHubHandlers) startInventorySync(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		RoutePattern   string   `json:"route_pattern"`
		Mode           string   `json:"mode"`
		VariantIDs     []string `json:"variant_ids"`
		SKUs           []string `json:"skus"`
		WarehouseID    string   `json:"warehouse_id"`
		IdempotencyKey string   `json:"idempotency_key"`
		SellerStoreID  string   `json:"seller_store_id"`
	}
	if !decodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	storeID := strings.TrimSpace(req.SellerStoreID)
	if storeID != "" && !p.CanAccessStore(storeID) {
		writeError(w, http.StatusForbidden, "forbidden", "Anda tidak punya akses ke store ini")
		return
	}
	idem := strings.TrimSpace(req.IdempotencyKey)
	if idem == "" {
		idem = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	}
	job, err := h.svc.StartInventorySync(r.Context(), synchub.StartInventorySyncInput{
		SellerID:       p.MerchantID,
		ActorUserID:    p.UserID,
		RoutePattern:   req.RoutePattern,
		Mode:           req.Mode,
		VariantIDs:     req.VariantIDs,
		SKUs:           req.SKUs,
		WarehouseID:    req.WarehouseID,
		IdempotencyKey: idem,
		StoreID:        storeID,
	})
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (h *syncHubHandlers) listSKUMappings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	items, total, err := h.svc.ListSKUMappings(
		r.Context(),
		p.MerchantID,
		requestStoreID(r),
		q.Get("q"),
		q.Get("channel"),
		q.Get("validation_status"),
		limit,
		offset,
	)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *syncHubHandlers) listUnmappedSKUs(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, err := h.svc.ListUnmappedSKUs(r.Context(), p.MerchantID, requestStoreID(r), q.Get("account_id"), q.Get("channel"), q.Get("q"))
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *syncHubHandlers) listDuplicateSKUs(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListDuplicateSKUs(r.Context(), p.MerchantID, requestStoreID(r))
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *syncHubHandlers) autoMatchSKUs(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	matched, conflicts, err := h.svc.AutoMatchSKUs(r.Context(), p.MerchantID, p.UserID)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"matched_count":            matched,
		"duplicate_conflict_count": conflicts,
	})
}

func (h *syncHubHandlers) upsertSKUMapping(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		MasterVariantID   string `json:"master_variant_id"`
		ChannelAccountID  string `json:"channel_account_id"`
		ExternalProductID string `json:"external_product_id"`
		ExternalVariantID string `json:"external_variant_id"`
		ExternalSKU       string `json:"external_sku"`
	}
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	row, err := h.svc.UpsertSKUMapping(r.Context(), synchub.UpsertSKUMappingInput{
		SellerID:          p.MerchantID,
		ActorUserID:       p.UserID,
		MasterVariantID:   req.MasterVariantID,
		ChannelAccountID:  req.ChannelAccountID,
		ExternalProductID: req.ExternalProductID,
		ExternalVariantID: req.ExternalVariantID,
		ExternalSKU:       req.ExternalSKU,
		MappingMethod:     "MANUAL",
		AllowedStoreIDs:   requestAllowedStores(r),
	})
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (h *syncHubHandlers) bulkUpsertSKUMappings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Items []struct {
			MasterVariantID   string `json:"master_variant_id"`
			ChannelAccountID  string `json:"channel_account_id"`
			ExternalProductID string `json:"external_product_id"`
			ExternalVariantID string `json:"external_variant_id"`
			ExternalSKU       string `json:"external_sku"`
		} `json:"items"`
	}
	if !decodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	allowed := requestAllowedStores(r)
	in := make([]synchub.UpsertSKUMappingInput, 0, len(req.Items))
	for _, it := range req.Items {
		in = append(in, synchub.UpsertSKUMappingInput{
			SellerID:          p.MerchantID,
			ActorUserID:       p.UserID,
			MasterVariantID:   it.MasterVariantID,
			ChannelAccountID:  it.ChannelAccountID,
			ExternalProductID: it.ExternalProductID,
			ExternalVariantID: it.ExternalVariantID,
			ExternalSKU:       it.ExternalSKU,
			MappingMethod:     "BULK",
			AllowedStoreIDs:   allowed,
		})
	}
	cnt, err := h.svc.BulkUpsertSKUMappings(r.Context(), in)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied_count": cnt})
}

func (h *syncHubHandlers) deleteSKUMapping(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteSKUMapping(r.Context(), p.MerchantID, p.UserID, r.PathValue("mappingId"), requestAllowedStores(r)); err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *syncHubHandlers) listConflicts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListConflicts(r.Context(), p.MerchantID, requestStoreID(r), r.URL.Query().Get("status"), r.URL.Query().Get("type"))
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *syncHubHandlers) resolveConflict(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Strategy string `json:"strategy"`
		Note     string `json:"note"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	res, err := h.svc.ResolveConflict(r.Context(), synchub.ResolveConflictInput{
		SellerID:    p.MerchantID,
		ConflictID:  r.PathValue("conflictId"),
		ActorUserID: p.UserID,
		Strategy:    req.Strategy,
		Note:        req.Note,
	})
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *syncHubHandlers) listJobs(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := h.svc.ListJobs(r.Context(), p.MerchantID, requestStoreID(r), q.Get("status"), q.Get("type"), limit)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *syncHubHandlers) getJobDetail(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	det, err := h.svc.GetJobDetail(r.Context(), p.MerchantID, r.PathValue("jobId"))
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, det)
}

func (h *syncHubHandlers) controlJob(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Action string `json:"action"` // PAUSE | RESUME | CANCEL
	}
	if !decodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	job, err := h.svc.ControlJob(r.Context(), p.MerchantID, r.PathValue("jobId"), req.Action, p.UserID)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (h *syncHubHandlers) retryFailedItems(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	job, err := h.svc.RetryFailedItems(r.Context(), p.MerchantID, r.PathValue("jobId"), p.UserID)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (h *syncHubHandlers) getSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	settings, fields, err := h.svc.GetSettings(r.Context(), p.MerchantID)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings, "field_mappings": fields})
}

func (h *syncHubHandlers) saveSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Settings      []synchub.SyncSettingRecord      `json:"settings"`
		FieldMappings []synchub.SyncFieldMappingRecord `json:"field_mappings"`
	}
	if !decodeJSONLimit(w, r, &req, 128<<10) {
		return
	}
	settings, fields, err := h.svc.SaveSettings(r.Context(), p.MerchantID, p.UserID, req.Settings, req.FieldMappings)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings, "field_mappings": fields})
}

func (h *syncHubHandlers) writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, synchub.ErrInvalidRoute), errors.Is(err, synchub.ErrInvalidScope):
		writeError(w, http.StatusBadRequest, "invalid_sync_input", err.Error())
	case errors.Is(err, synchub.ErrJobNotFound), errors.Is(err, synchub.ErrConflictNotFound), errors.Is(err, synchub.ErrVariantNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, synchub.ErrListingNotFound):
		writeError(w, http.StatusUnprocessableEntity, "listing_not_found", err.Error())
	case errors.Is(err, synchub.ErrListingVariantRequired):
		writeError(w, http.StatusUnprocessableEntity, "listing_variant_required", err.Error())
	case errors.Is(err, synchub.ErrListingAlreadyMapped):
		writeError(w, http.StatusConflict, "listing_already_mapped", err.Error())
	case errors.Is(err, synchub.ErrStoreAccessDenied):
		writeError(w, http.StatusForbidden, "store_access_denied", err.Error())
	case errors.Is(err, synchub.ErrInvalidJobState), errors.Is(err, synchub.ErrDuplicateSKUMapping):
		writeError(w, http.StatusConflict, "state_conflict", err.Error())
	case errors.Is(err, synchub.ErrInventoryAuthority):
		writeError(w, http.StatusUnprocessableEntity, "inventory_authority_violation", err.Error())
	case errors.Is(err, synchub.ErrChannelNotConnected):
		writeError(w, http.StatusConflict, "channel_not_connected", err.Error())
	case errors.Is(err, marketplaceguard.ErrDisabled):
		writeError(w, http.StatusConflict, "marketplace_integration_disabled", marketplaceguard.ErrDisabled.Error())
	default:
		h.logger.Error("synchub request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada Synchronization Hub")
	}
}

// GET /api/v1/sync-hub/quarantine?status=ACTIVE (audit F-10)
func (h *syncHubHandlers) listQuarantine(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListQuarantine(r.Context(), p.MerchantID, r.URL.Query().Get("status"), 500)
	if err != nil {
		h.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/v1/sync-hub/quarantine/{quarantineId}/release
func (h *syncHubHandlers) releaseQuarantine(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	row, err := h.svc.ReleaseQuarantine(r.Context(), p.MerchantID, r.PathValue("quarantineId"), p.UserID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, row)
}
