package httpapi

import (
	"net/http"

	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/insight"
)

// registerInsightRoutes registers PROViO Insight.
func registerInsightRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, protectedModule, protectedAnyModule := k.logger, k.protectedModule, k.protectedAnyModule
	if d.Insight != nil {
		ih := &insightHandlers{m: d.Insight, rfm: insight.NewRFM(d.Insight), logger: logger}
		ih.routes(mux,
			func(h http.HandlerFunc) http.Handler {
				return protectedModule(dom.ModuleInsight, dom.PermIntegrationsRead, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedModule(dom.ModuleInsight, dom.PermIntegrationsWrite, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleInsight}, dom.PermIntegrationsRead, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedAnyModule([]string{dom.ModuleGrowth, dom.ModuleInsight}, dom.PermIntegrationsRead, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedAnyModule([]string{dom.ModuleGrowth, dom.ModuleInsight}, dom.PermIntegrationsWrite, h)
			},
		)
	}
}

// registerGrowthRoutes registers PROViO Growth.
func registerGrowthRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, protectedModule := k.logger, k.protectedModule
	if d.Growth != nil {
		gh := &growthHandlers{m: d.Growth, insight: d.Insight, logger: logger}
		gh.routes(mux,
			func(h http.HandlerFunc) http.Handler {
				return protectedModule(dom.ModuleGrowth, dom.PermIntegrationsRead, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedModule(dom.ModuleGrowth, dom.PermIntegrationsWrite, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedModule(dom.ModuleGrowth, dom.PermReconciliationApprove, h)
			},
		)
	}
}

// registerFinanceRoutes registers PROViO Finance and marketplace price updates.
func registerFinanceRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, requireAuth, audit, protectedModule, protectedAnyModule := k.logger, k.requireAuth, k.audit, k.protectedModule, k.protectedAnyModule
	if d.Finance != nil {
		fh := &financeHandlers{m: d.Finance, hpp: d.HPP, insight: d.Insight, logger: logger}
		fh.routes(mux,
			func(h http.HandlerFunc) http.Handler {
				return protectedModule(dom.ModuleFinance, dom.PermIntegrationsRead, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return requireAuth(audit(RequireModule(dom.ModuleFinance)(RequireStoreAccess(
					RequireAnyPermission(dom.PermCatalogWrite, dom.PermIntegrationsWrite)(h),
				))))
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedAnyModule([]string{dom.ModuleGrowth, dom.ModuleFinance}, dom.PermIntegrationsRead, h)
			},
		)
	}
	if d.Finance != nil && d.SyncHub != nil {
		ph := &priceUpdateHandlers{fin: d.Finance, sync: d.SyncHub, logger: logger}
		mux.Handle("GET /api/v1/finance/price-targets", protectedAnyModule([]string{dom.ModuleGrowth, dom.ModuleFinance}, dom.PermIntegrationsRead, ph.targets))
		mux.Handle("GET /api/v1/finance/price-updates", protectedAnyModule([]string{dom.ModuleGrowth, dom.ModuleFinance}, dom.PermIntegrationsRead, ph.history))
		// Changes live marketplace prices: needs sync or write permission, and is audited.
		mux.Handle("POST /api/v1/finance/price-update", requireAuth(audit(RequireAnyModule(dom.ModuleGrowth, dom.ModuleFinance)(RequireStoreAccess(
			RequireAnyPermission(dom.PermSyncRun, dom.PermIntegrationsWrite, dom.PermCatalogWrite)(http.HandlerFunc(ph.update)),
		)))))
	}
}

// registerDemandRoutes registers the Demand Engine.
func registerDemandRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	protectedModule, protectedAnyModule := k.protectedModule, k.protectedAnyModule
	if d.Demand != nil {
		dh := &demandHandlers{m: d.Demand}
		dh.routes(mux,
			func(h http.HandlerFunc) http.Handler {
				return protectedModule(dom.ModulePROVIO, dom.PermInventoryRead, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedModule(dom.ModulePROVIO, dom.PermInventoryWrite, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleProcure}, dom.PermInventoryRead, h)
			},
			func(h http.HandlerFunc) http.Handler {
				return protectedAnyModule([]string{dom.ModulePROVIO, dom.ModuleProcure}, dom.PermInventoryWrite, h)
			},
		)
	}
}
