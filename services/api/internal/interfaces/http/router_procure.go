package httpapi

import (
	"net/http"

	dom "PROVIO/api/internal/domain/identity"
)

// registerProcureRoutes registers PROViO Procure: HPP and purchase management.
func registerProcureRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	protectedModule, refreshInsight := k.protectedModule, k.refreshInsight
	if d.HPP != nil {
		hh := &hppHandlers{svc: d.HPP}
		mux.Handle("GET /api/v1/purchase/costs", protectedModule(dom.ModuleProcure, dom.PermInventoryRead, hh.list))
		mux.Handle("PUT /api/v1/purchase/costs", protectedModule(dom.ModuleProcure, dom.PermCatalogWrite, refreshInsight(hh.update)))
		mux.Handle("POST /api/v1/purchase/costs/import", protectedModule(dom.ModuleProcure, dom.PermCatalogWrite, refreshInsight(hh.importCosts)))
		mux.Handle("POST /api/v1/purchase/costs/apply-last-purchase", protectedModule(dom.ModuleProcure, dom.PermCatalogWrite, refreshInsight(hh.applyLastPurchase)))
		mux.Handle("POST /api/v1/purchase/costs/apply-all", protectedModule(dom.ModuleProcure, dom.PermCatalogWrite, refreshInsight(hh.applyAll)))
		mux.Handle("GET /api/v1/purchase/costs/history", protectedModule(dom.ModuleProcure, dom.PermInventoryRead, hh.history))
		mux.Handle("GET /api/v1/purchase/costs/settings", protectedModule(dom.ModuleProcure, dom.PermInventoryRead, hh.settings))
		mux.Handle("PUT /api/v1/purchase/costs/settings", protectedModule(dom.ModuleProcure, dom.PermCatalogWrite, hh.saveSettings))
	}
	if d.Purchasing != nil {
		ph := &purchasingHandlers{svc: d.Purchasing, syncHub: d.SyncHub}
		mux.Handle("GET /api/v1/purchase/suppliers", protectedModule(dom.ModuleProcure, dom.PermCatalogRead, ph.listSuppliers))
		mux.Handle("GET /api/v1/purchase/parent-skus", protectedModule(dom.ModuleProcure, dom.PermCatalogRead, ph.searchParentSKUs))
		mux.Handle("POST /api/v1/purchase/suppliers", protectedModule(dom.ModuleProcure, dom.PermCatalogWrite, ph.createSupplier))
		mux.Handle("GET /api/v1/purchase/suppliers/{id}", protectedModule(dom.ModuleProcure, dom.PermCatalogRead, ph.getSupplier))
		mux.Handle("PUT /api/v1/purchase/suppliers/{id}", protectedModule(dom.ModuleProcure, dom.PermCatalogWrite, ph.updateSupplier))
		mux.Handle("DELETE /api/v1/purchase/suppliers/{id}", protectedModule(dom.ModuleProcure, dom.PermCatalogWrite, ph.deleteSupplier))
		mux.Handle("GET /api/v1/purchase/orders", protectedModule(dom.ModuleProcure, dom.PermInventoryRead, ph.listOrders))
		mux.Handle("POST /api/v1/purchase/orders", protectedModule(dom.ModuleProcure, dom.PermInventoryWrite, ph.createOrder))
		mux.Handle("GET /api/v1/purchase/orders/{id}", protectedModule(dom.ModuleProcure, dom.PermInventoryRead, ph.getOrder))
		mux.Handle("PUT /api/v1/purchase/orders/{id}", protectedModule(dom.ModuleProcure, dom.PermInventoryWrite, ph.updateOrder))
		mux.Handle("POST /api/v1/purchase/orders/{id}/actions", protectedModule(dom.ModuleProcure, dom.PermInventoryWrite, ph.orderAction))
		// Additional costs change HPP of received units, so Insight is refreshed.
		mux.Handle("POST /api/v1/purchase/orders/{id}/costs", protectedModule(dom.ModuleProcure, dom.PermInventoryWrite, refreshInsight(ph.addOrderCost)))
		mux.Handle("DELETE /api/v1/purchase/orders/{id}/costs/{costId}", protectedModule(dom.ModuleProcure, dom.PermInventoryWrite, ph.deleteOrderCost))
		mux.Handle("GET /api/v1/purchase/receivings", protectedModule(dom.ModuleProcure, dom.PermInventoryRead, ph.listReceivings))
		mux.Handle("POST /api/v1/purchase/receivings", protectedModule(dom.ModuleProcure, dom.PermInventoryWrite, ph.postReceiving))
		mux.Handle("GET /api/v1/purchase/receivings/{id}", protectedModule(dom.ModuleProcure, dom.PermInventoryRead, ph.getReceiving))
		mux.Handle("GET /api/v1/purchase/locations", protectedModule(dom.ModuleProcure, dom.PermInventoryRead, ph.listLocations))
	}
}
