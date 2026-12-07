package httpapi

import (
	"net/http"

	"sentrix/api/internal/application/inventory"
	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/ports/repositories"
)

type overviewHandlers struct {
	repo repositories.OverviewRepository
}

func storeJSON(v repositories.StoreView) map[string]any {
	return map[string]any{
		"id": v.ID, "provider": v.ProviderCode, "provider_name": v.ProviderName, "store_name": v.StoreName,
		"external_store_id": v.ExternalStoreID, "merchant_name": v.MerchantName,
		"connection_status": v.ConnectionStatus, "authorization_status": v.AuthorizationStatus,
		"health_status": v.HealthStatus, "has_credential": v.HasCredential,
		"connected_at": v.ConnectedAt, "last_synced_at": v.LastSyncedAt, "created_at": v.CreatedAt,
		"mapped_variants": v.MappedVariants,
	}
}

func (h *overviewHandlers) stores(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	stores, err := h.repo.ListStores(r.Context(), p.MerchantID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(stores))
	for _, s := range stores {
		items = append(items, storeJSON(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *overviewHandlers) store(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("storeId")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "validation_error", "storeId must be a UUID")
		return
	}
	s, err := h.repo.GetStore(r.Context(), p.MerchantID, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, storeJSON(s))
}

func (h *overviewHandlers) providers(w http.ResponseWriter, r *http.Request) {
	list, err := h.repo.ListProviders(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, pv := range list {
		items = append(items, map[string]any{
			"code": pv.Code, "name": pv.Name, "status": pv.Status, "capabilities": pv.Capabilities,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// inventory lists SKUs with snapshot, allocation preview and Shopee sync state.
// Use ?after=<last sku> for the next page.
func (h *overviewHandlers) inventory(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	if limit == 0 || limit > 200 {
		limit = 50
	}
	rows, err := h.repo.ListInventory(r.Context(), p.MerchantID, r.URL.Query().Get("after"), limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		allocatable, _ := row.Snapshot.Allocatable()
		item := map[string]any{
			"sku": row.SKU, "external_sku": row.ExternalSKU, "warehouse": row.Warehouse,
			"physical": row.Snapshot.Physical, "reserved": row.Snapshot.Reserved,
			"safety_stock": row.Snapshot.SafetyStock, "allocatable": allocatable,
			"source": row.Source, "captured_at": row.CapturedAt,
			"shopee_store_id": row.ShopeeStore, "sync_status": row.SyncStatus,
			"shopee_confirmed_qty": row.ShopeeQty, "last_synced_at": row.LastSyncedAt,
			"rules": len(row.Rules),
		}
		res, err := allocation.Compute(row.Snapshot, inventory.DomainRules(row.Rules))
		if err != nil {
			item["allocation_warning"] = err.Error()
		} else {
			item["allocations"] = res.Allocations
			item["allocated_total"] = res.Total
			if q, ok := res.Allocations[row.ShopeeStore]; ok {
				item["shopee_allocated"] = q
			}
		}
		items = append(items, item)
	}
	resp := map[string]any{"items": items}
	if len(rows) == limit {
		resp["next_after"] = rows[len(rows)-1].SKU
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *overviewHandlers) dashboard(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	d, err := h.repo.Dashboard(r.Context(), p.MerchantID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"shopee_stores_connected":  d.ShopeeStoresConnected,
		"loopa_stores_connected":   d.LoopaStoresConnected,
		"stores_needing_attention": d.StoresNeedingAttention,
		"mapped_skus":              d.MappedSKUs,
		"unmapped_skus":            d.UnmappedSKUs,
		"sync_succeeded_24h":       d.SyncSucceeded24h,
		"sync_failed_24h":          d.SyncFailed24h,
		"sync_pending":             d.SyncPending,
		"open_conflicts":           d.OpenConflicts,
		"discrepancies":            d.Discrepancies,
		"last_successful_sync":     d.LastSuccessfulSync,
		"daily":                    d.Daily,
	})
}
