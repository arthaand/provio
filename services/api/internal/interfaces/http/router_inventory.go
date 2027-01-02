package httpapi

import (
	"net/http"

	"PROVIO/api/internal/application/synchub"
	dom "PROVIO/api/internal/domain/identity"
)

// registerInventoryRoutes registers PROViO Inventory: mappings, stock, warehouses, products, opname, adjustments, returns and reconciliation.
func registerInventoryRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	requireAuth, audit, protected, protectedModule, protectedAnyModule, refreshInsight := k.requireAuth, k.audit, k.protected, k.protectedModule, k.protectedAnyModule, k.refreshInsight
	if d.Mappings != nil {
		c := &catalogHandlers{mappings: d.Mappings}
		mux.Handle("POST /api/v1/mappings/variants", protectedModule(dom.ModulePROVIO, dom.PermMappingsWrite, c.createVariants))
		mux.Handle("GET /api/v1/mappings/variants", protectedModule(dom.ModulePROVIO, dom.PermMappingsRead, c.listVariants))
	}
	if d.Inventory != nil {
		inv := &inventoryHandlers{inv: d.Inventory}
		mux.Handle("GET /api/v1/inventory/{sku}/allocations", protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleCommerce}, dom.PermInventoryRead, inv.getAllocations))
		mux.Handle("PUT /api/v1/inventory/{sku}/allocations", protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleCommerce}, dom.PermInventoryWrite, inv.setAllocations))
		mux.Handle("PUT /api/v1/inventory/{sku}/snapshot", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, inv.setSnapshot))
		mux.Handle("POST /api/v1/inventory/{sku}/snapshot/refresh", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, inv.refreshSnapshot))
	}
	if d.Sync != nil {
		sh := &syncHandlers{svc: d.Sync}
		mux.Handle("POST /api/v1/synchronizations", protectedModule(dom.ModulePROVIO, dom.PermSyncRun, sh.create))
		mux.Handle("GET /api/v1/synchronizations", protectedModule(dom.ModulePROVIO, dom.PermSyncRead, sh.list))
		mux.Handle("GET /api/v1/synchronizations/{jobId}", protectedModule(dom.ModulePROVIO, dom.PermSyncRead, sh.get))
		mux.Handle("POST /api/v1/synchronizations/{jobId}/retry", protectedModule(dom.ModulePROVIO, dom.PermSyncRun, sh.retry))
		mux.Handle("GET /api/v1/sync-logs", protectedModule(dom.ModulePROVIO, dom.PermLogsRead, sh.logs))
	}
	if d.Overview != nil {
		oh := &overviewHandlers{repo: d.Overview}
		mux.Handle("GET /api/v1/dashboard", protectedModule(dom.ModulePROVIO, dom.PermIntegrationsRead, oh.dashboard))
		mux.Handle("GET /api/v1/stores", protected(dom.PermIntegrationsRead, oh.stores))
		mux.Handle("GET /api/v1/stores/{storeId}", protected(dom.PermIntegrationsRead, oh.store))
		mux.Handle("GET /api/v1/integrations/providers", protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleCommerce}, dom.PermIntegrationsRead, oh.providers))
		mux.Handle("GET /api/v1/inventory", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, oh.inventory))
	}
	if d.StockOpname != nil {
		oh := &stockOpnameHandlers{svc: d.StockOpname, syncHub: d.SyncHub}
		mux.Handle("GET /api/v1/stock-opnames", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, oh.list))
		mux.Handle("GET /api/v1/stock-opnames/categories", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, oh.categories))
		mux.Handle("POST /api/v1/stock-opnames", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, oh.create))
		mux.Handle("GET /api/v1/stock-opnames/{opnameId}", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, oh.get))
		mux.Handle("PUT /api/v1/stock-opnames/{opnameId}/items/{itemId}", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, oh.count))
		mux.Handle("POST /api/v1/stock-opnames/{opnameId}/scan", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, oh.scan))
		mux.Handle("POST /api/v1/stock-opnames/{opnameId}/submit", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, oh.action("submit")))
		mux.Handle("POST /api/v1/stock-opnames/{opnameId}/cancel", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, oh.action("cancel")))
		// Approving posts stock adjustments: a separate permission from counting.
		mux.Handle("POST /api/v1/stock-opnames/{opnameId}/approve", protectedModule(dom.ModulePROVIO, dom.PermReconciliationApprove, oh.action("approve")))
		mux.Handle("POST /api/v1/stock-opnames/{opnameId}/reject", protectedModule(dom.ModulePROVIO, dom.PermReconciliationApprove, oh.action("reject")))
	}
	if d.StockAdjustment != nil {
		ah := &stockAdjustmentHandlers{svc: d.StockAdjustment, syncHub: d.SyncHub}
		mux.Handle("GET /api/v1/stock-adjustments", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, ah.list))
		mux.Handle("POST /api/v1/stock-adjustments", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, refreshInsight(ah.create)))
		mux.Handle("POST /api/v1/stock-adjustments/{adjustmentId}/approve", protectedModule(dom.ModulePROVIO, dom.PermReconciliationApprove, refreshInsight(ah.approve)))
		mux.Handle("POST /api/v1/stock-adjustments/{adjustmentId}/reject", protectedModule(dom.ModulePROVIO, dom.PermReconciliationApprove, ah.reject))
	}
	if d.Returns != nil {
		rh := &orderReturnHandlers{svc: d.Returns, syncHub: d.SyncHub}
		mux.Handle("GET /api/v1/returns", protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleCommerce}, dom.PermInventoryRead, rh.list))
		mux.Handle("POST /api/v1/returns/{returnId}/receive", protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleCommerce}, dom.PermInventoryWrite, rh.receive))
		mux.Handle("POST /api/v1/returns/{returnId}/close", protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleCommerce}, dom.PermInventoryWrite, rh.close))
	}
	if d.OrderStock != nil {
		osh := &orderStockHandlers{repo: d.OrderStock}
		mux.Handle("GET /api/v1/inventory/order-deductions", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, osh.daily))
	}
	if d.Stock != nil {
		st := &stockHandlers{svc: d.Stock, channel: d.ChannelIntegration, syncHub: d.SyncHub}
		mux.Handle("POST /api/v1/warehouses", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.createWarehouse))
		mux.Handle("PUT /api/v1/warehouses/{warehouseId}", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.updateWarehouse))
		mux.Handle("GET /api/v1/warehouses", protected(dom.PermCatalogRead, st.listWarehouses))
		mux.Handle("GET /api/v1/warehouse-locations", protected(dom.PermCatalogRead, st.listWarehouseLocations))
		mux.Handle("POST /api/v1/warehouse-locations", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.createWarehouseLocation))
		mux.Handle("PUT /api/v1/warehouse-locations/{locationId}", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.updateWarehouseLocation))
		mux.Handle("DELETE /api/v1/warehouse-locations/{locationId}", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.deleteWarehouseLocation))
		mux.Handle("GET /api/v1/categories", protected(dom.PermCatalogRead, st.listCategories))
		mux.Handle("POST /api/v1/categories/sync-loopa", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.syncLoopaCategories))
		mux.Handle("POST /api/v1/products/regenerate-skus", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.regenerateProductSKUs))
		mux.Handle("PUT /api/v1/products/variants/cost-price", requireAuth(audit(RequireAnyModule(dom.ModuleProcure, dom.ModuleFinance, dom.ModulePROVIO)(RequireStoreAccess(
			RequireAnyPermission(dom.PermCatalogWrite, dom.PermIntegrationsWrite, dom.PermInventoryWrite)(refreshInsight(st.bulkUpdateVariantCostPrices)),
		)))))
		if d.SellingPrices != nil {
			sp := &sellingPriceHandlers{svc: d.SellingPrices}
			mux.Handle("PUT /api/v1/products/variants/selling-price", requireAuth(audit(RequireModule(dom.ModulePROVIO)(RequireStoreAccess(
				RequireAnyPermission(dom.PermCatalogWrite)(http.HandlerFunc(sp.update)),
			)))))
		}
		mux.Handle("POST /api/v1/products", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.createProduct))
		mux.Handle("GET /api/v1/products", protected(dom.PermCatalogRead, st.listProducts))
		mux.Handle("GET /api/v1/products/{productId}", protected(dom.PermCatalogRead, st.getProduct))
		mux.Handle("PUT /api/v1/products/{productId}", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.updateProduct))
		mux.Handle("DELETE /api/v1/products/{productId}", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, st.deleteProduct))
		mux.Handle("GET /api/v1/inventory/balances", protected(dom.PermInventoryRead, st.balances))
		mux.Handle("GET /api/v1/inventory/intelligence", protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleInsight}, dom.PermInventoryRead, st.inventoryIntelligence))
		mux.Handle("PUT /api/v1/inventory/balances/safety-stock", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, st.setSafetyStock))
		mux.Handle("POST /api/v1/inventory/movements", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, st.postMovement))
		mux.Handle("GET /api/v1/inventory/transfers", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, st.listTransfers))
		mux.Handle("POST /api/v1/inventory/transfers", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, st.transfer))
		mux.Handle("GET /api/v1/inventory/ledger", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, st.ledgerEntries))
		mux.Handle("POST /api/v1/inventory/ledger/{entryId}/reverse", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, st.reverse))
		mux.Handle("POST /api/v1/reservations", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, st.reserve))
		mux.Handle("GET /api/v1/reservations", protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, st.listReservations))
		mux.Handle("POST /api/v1/reservations/{reservationId}/commit", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, st.transition(true)))
		mux.Handle("POST /api/v1/reservations/{reservationId}/release", protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, st.transition(false)))
	}
	if d.Recon != nil {
		rh := &reconHandlers{svc: d.Recon}
		mux.Handle("POST /api/v1/reconciliations", protectedModule(dom.ModulePROVIO, dom.PermReconciliationWrite, rh.run))
		mux.Handle("GET /api/v1/reconciliations", protectedModule(dom.ModulePROVIO, dom.PermReconciliationRead, rh.list))
		mux.Handle("GET /api/v1/reconciliations/{id}", protectedModule(dom.ModulePROVIO, dom.PermReconciliationRead, rh.get))
		mux.Handle("POST /api/v1/reconciliations/{id}/resolve", protectedModule(dom.ModulePROVIO, dom.PermReconciliationWrite, rh.resolve))
		mux.Handle("POST /api/v1/reconciliations/{id}/actions/{actionId}/approve",
			protectedModule(dom.ModulePROVIO, dom.PermReconciliationApprove, rh.approve))
	}
}

// registerSyncHubRoutes registers Product & Inventory Sync (SyncHub).
func registerSyncHubRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, protectedAnyModule := k.logger, k.protectedAnyModule
	if d.SyncHub != nil {
		sh := &syncHubHandlers{svc: d.SyncHub, maps: synchub.NewSKUMappings(d.SyncHub), ops: synchub.NewOperations(d.SyncHub), logger: logger}
		// Product & Inventory Sync lives in PROViO Commerce; PROVIO keeps API access for its own pages.
		syncHubMods := []string{dom.ModuleCommerce, dom.ModulePROVIO}
		mux.Handle("GET /api/v1/sync-hub/dashboard", protectedAnyModule(append(syncHubMods, dom.ModuleInsight), dom.PermSyncRead, sh.dashboard))
		mux.Handle("GET /api/v1/sync-hub/products", protectedAnyModule(syncHubMods, dom.PermCatalogRead, sh.listProducts))
		mux.Handle("POST /api/v1/sync-hub/products/preview", protectedAnyModule(syncHubMods, dom.PermSyncRead, sh.previewProductSync))
		mux.Handle("POST /api/v1/sync-hub/products/sync", protectedAnyModule(syncHubMods, dom.PermSyncRun, sh.startProductSync))
		mux.Handle("GET /api/v1/sync-hub/inventory", protectedAnyModule(syncHubMods, dom.PermInventoryRead, sh.listInventory))
		mux.Handle("POST /api/v1/sync-hub/inventory/sync", protectedAnyModule(syncHubMods, dom.PermSyncRun, sh.startInventorySync))
		mux.Handle("GET /api/v1/sync-hub/sku-mappings", protectedAnyModule(syncHubMods, dom.PermMappingsRead, sh.listSKUMappings))
		mux.Handle("GET /api/v1/sync-hub/sku-mappings/unmapped", protectedAnyModule(syncHubMods, dom.PermMappingsRead, sh.listUnmappedSKUs))
		mux.Handle("GET /api/v1/sync-hub/sku-mappings/duplicates", protectedAnyModule(syncHubMods, dom.PermMappingsRead, sh.listDuplicateSKUs))
		mux.Handle("POST /api/v1/sync-hub/sku-mappings/auto-match", protectedAnyModule(syncHubMods, dom.PermMappingsWrite, sh.autoMatchSKUs))
		mux.Handle("POST /api/v1/sync-hub/sku-mappings", protectedAnyModule(syncHubMods, dom.PermMappingsWrite, sh.upsertSKUMapping))
		mux.Handle("POST /api/v1/sync-hub/sku-mappings/bulk", protectedAnyModule(syncHubMods, dom.PermMappingsWrite, sh.bulkUpsertSKUMappings))
		mux.Handle("DELETE /api/v1/sync-hub/sku-mappings/{mappingId}", protectedAnyModule(syncHubMods, dom.PermMappingsWrite, sh.deleteSKUMapping))
		mux.Handle("GET /api/v1/sync-hub/conflicts", protectedAnyModule(syncHubMods, dom.PermSyncRead, sh.listConflicts))
		mux.Handle("POST /api/v1/sync-hub/conflicts/{conflictId}/resolve", protectedAnyModule(syncHubMods, dom.PermSyncRun, sh.resolveConflict))
		mux.Handle("GET /api/v1/sync-hub/quarantine", protectedAnyModule(syncHubMods, dom.PermSyncRead, sh.listQuarantine))
		mux.Handle("POST /api/v1/sync-hub/quarantine/{quarantineId}/release", protectedAnyModule(syncHubMods, dom.PermSyncRun, sh.releaseQuarantine))
		mux.Handle("GET /api/v1/sync-hub/jobs", protectedAnyModule(syncHubMods, dom.PermSyncRead, sh.listJobs))
		mux.Handle("GET /api/v1/sync-hub/jobs/{jobId}", protectedAnyModule(syncHubMods, dom.PermSyncRead, sh.getJobDetail))
		mux.Handle("POST /api/v1/sync-hub/jobs/{jobId}/control", protectedAnyModule(syncHubMods, dom.PermSyncRun, sh.controlJob))
		mux.Handle("POST /api/v1/sync-hub/jobs/{jobId}/retry", protectedAnyModule(syncHubMods, dom.PermSyncRun, sh.retryFailedItems))
		mux.Handle("GET /api/v1/sync-hub/settings", protectedAnyModule(syncHubMods, dom.PermSyncRead, sh.getSettings))
		mux.Handle("PUT /api/v1/sync-hub/settings", protectedAnyModule(syncHubMods, dom.PermSyncRun, sh.saveSettings))
	}
}
