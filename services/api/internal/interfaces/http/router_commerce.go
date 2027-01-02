package httpapi

import (
	"net/http"

	dom "PROVIO/api/internal/domain/identity"
)

// registerCommerceRoutes registers PROViO Commerce.
func registerCommerceRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, requireAuth, audit, protectedAnyModule := k.logger, k.requireAuth, k.audit, k.protectedAnyModule
	if d.Commerce != nil {
		ch := &commerceHandlers{
			m:          d.Commerce,
			orderStock: d.OrderStock,
			syncHub:    d.SyncHub,
			insight:    d.Insight,
			logger:     logger,
		}
		ch.routes(mux,
			func(h http.HandlerFunc) http.Handler {
				return requireAuth(audit(RequireModule(dom.ModuleCommerce)(RequireStoreAccess(
					RequireAnyPermission(dom.PermIntegrationsRead, dom.PermInventoryRead)(h),
				))))
			},
			func(h http.HandlerFunc) http.Handler {
				return requireAuth(audit(RequireModule(dom.ModuleCommerce)(RequireStoreAccess(
					RequireAnyPermission(dom.PermIntegrationsWrite, dom.PermInventoryWrite, dom.PermCatalogWrite)(h),
				))))
			},
		)
		// Package labels and courier handover sheets for the orders page: the
		// same modules and permission as GET /api/v1/orders.
		mux.Handle("POST /api/v1/orders/shipping-labels", protectedAnyModule(
			[]string{dom.ModuleCommerce, dom.ModulePROVIO}, dom.PermIntegrationsRead, withOrderQuota(d.Backoffice, ch.shippingLabels)))
	}
}

// registerChannelRoutes registers seller stores, marketplace integrations, orders and webhooks.
func registerChannelRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, requireAuth, protectedModule, protectedAnyModule := k.logger, k.requireAuth, k.protectedModule, k.protectedAnyModule
	if d.ChannelIntegration != nil {
		ci := &shopeeHandlers{svc: d.ChannelIntegration, identity: d.Identity, secureCookie: d.CookieSecure, logger: logger}
		salesMods := []string{dom.ModuleCommerce, dom.ModulePROVIO}
		mux.Handle("GET /api/v1/seller-stores", requireAuth(http.HandlerFunc(ci.listSellerStores)))
		mux.Handle("POST /api/v1/seller-stores", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, withPlanCapacity(d.Backoffice, "stores", ci.createSellerStore)))
		ssh := &sellerStoreHandlers{svc: d.ChannelIntegration, identity: d.Identity}
		// Store deletion re-checks the owner's password: encrypted like login, and rate limited per IP.
		storeDeleteLimiter := NewTokenBucketLimiter(0.1, 5).WithDistributed(d.DistributedLimiter, "http:rl:store_delete:ip")
		mux.Handle("PATCH /api/v1/seller-stores/{storeId}", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ssh.updateSellerStore))
		mux.Handle("POST /api/v1/seller-stores/{storeId}/delete", RateLimit(storeDeleteLimiter)(RequireEncryptedAuthPayload("Konfirmasi hapus toko")(
			protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ssh.deleteSellerStore))))
		mux.Handle("GET /api/v1/integrations/channel-accounts", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.listChannelAccounts))
		mux.Handle("PUT /api/v1/integrations/channel-accounts/{accountId}", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.renameChannelAccount))
		mux.Handle("POST /api/v1/integrations/channel-accounts/{accountId}/disconnect", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.disconnectShopeeAccount))
		mux.Handle("GET /api/v1/integrations/shopee/config", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.shopeeConfig))
		mux.Handle("PUT /api/v1/integrations/shopee/config", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.saveShopeeConfig))
		mux.Handle("POST /api/v1/integrations/shopee/verify", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.verifyShopeeEnvironments))
		mux.Handle("POST /api/v1/integrations/shopee/environment", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.switchShopeeEnvironment))
		mux.Handle("POST /api/v1/integrations/shopee/authorize", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.startShopeeAuthorize))
		mux.Handle("POST /api/v1/integrations/shopee/exchange", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.exchangeShopeeCode))
		mux.HandleFunc("GET /api/v1/integrations/shopee/callback", ci.shopeeCallback)
		mux.Handle("POST /api/v1/integrations/shopee/accounts/{accountId}/refresh", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.refreshShopeeToken))
		mux.Handle("POST /api/v1/integrations/shopee/accounts/{accountId}/sync", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.syncShopeeAccount))
		mux.Handle("POST /api/v1/integrations/shopee/sync-all", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.syncAllShopeeAccounts))
		mux.Handle("POST /api/v1/integrations/shopee/accounts/{accountId}/disconnect", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.disconnectShopeeAccount))
		mux.Handle("GET /api/v1/integrations/loopa/config", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.loopaConfig))
		mux.Handle("PUT /api/v1/integrations/loopa/config", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.saveLoopaConfig))
		mux.Handle("POST /api/v1/integrations/loopa/verify", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.verifyLoopaConnection))
		mux.Handle("GET /api/v1/integrations/loopa/stores", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.listLoopaStores))
		mux.Handle("POST /api/v1/integrations/loopa/connect", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.connectLoopaStore))
		mux.Handle("POST /api/v1/integrations/loopa/accounts/{accountId}/sync", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.syncLoopaAccount))
		mux.Handle("POST /api/v1/integrations/loopa/accounts/{accountId}/push-stock", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.pushLoopaStock))
		mux.Handle("POST /api/v1/integrations/loopa/accounts/{accountId}/disconnect", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.disconnectShopeeAccount))
		mux.Handle("GET /api/v1/integrations/tiktok/config", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.tiktokConfig))
		mux.Handle("PUT /api/v1/integrations/tiktok/config", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.saveTikTokConfig))
		mux.Handle("POST /api/v1/integrations/tiktok/authorize", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.startTikTokAuthorize))
		mux.Handle("POST /api/v1/integrations/tiktok/exchange", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.exchangeTikTokCode))
		mux.HandleFunc("GET /api/v1/integrations/tiktok/callback", ci.tiktokCallback)
		mux.Handle("POST /api/v1/integrations/tiktok/accounts/{accountId}/refresh", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.refreshTikTokToken))
		mux.Handle("POST /api/v1/integrations/tiktok/accounts/{accountId}/sync", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.syncTikTokAccount))
		mux.Handle("POST /api/v1/integrations/tiktok/accounts/{accountId}/disconnect", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.disconnectShopeeAccount))
		mux.Handle("GET /api/v1/integrations/shopify/config", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.shopifyConfig))
		mux.Handle("PUT /api/v1/integrations/shopify/config", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.saveShopifyConfig))
		mux.Handle("POST /api/v1/integrations/shopify/connect", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.connectShopifyCustomApp))
		mux.Handle("POST /api/v1/integrations/shopify/authorize", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.startShopifyAuthorize))
		mux.Handle("POST /api/v1/integrations/shopify/exchange", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.exchangeShopifyCode))
		mux.HandleFunc("GET /api/v1/integrations/shopify/callback", ci.shopifyCallback)
		mux.Handle("POST /api/v1/integrations/shopify/accounts/{accountId}/sync", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.syncShopifyAccount))
		mux.Handle("POST /api/v1/integrations/shopify/accounts/{accountId}/disconnect", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, ci.disconnectShopeeAccount))
		mux.Handle("GET /api/v1/integrations/mappings", protectedAnyModule([]string{dom.ModuleCommerce, dom.ModulePROVIO, dom.ModuleProcure, dom.ModuleInsight}, dom.PermIntegrationsRead, ci.listChannelMappings))
		mux.Handle("GET /api/v1/orders", protectedAnyModule(salesMods, dom.PermIntegrationsRead, ci.listUnifiedOrders))
		op := &orderPageHandlers{ci: ci}
		mux.Handle("GET /api/v1/orders/summary", protectedAnyModule(salesMods, dom.PermIntegrationsRead, op.summary))
		mux.Handle("GET /api/v1/orders/{orderId}/raw", protectedAnyModule(salesMods, dom.PermIntegrationsRead, op.raw))
		bk := &bookingHandlers{ci: ci}
		mux.Handle("GET /api/v1/orders/bookings", protectedAnyModule(salesMods, dom.PermIntegrationsRead, bk.list))
		mux.Handle("POST /api/v1/orders/bookings/arrange", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, bk.arrange))
		mux.Handle("POST /api/v1/orders/bookings/airway-bills", protectedAnyModule(salesMods, dom.PermIntegrationsRead, bk.airwayBills))
		// Marketplace airway bills (resi) of selected orders; calls Shopee, so
		// it answers 409 while the marketplace integration is switched off.
		// Product images & videos go straight to a connected marketplace store;
		// PROViO keeps only the returned URL (409 while the integration is off).
		media := &marketplaceMediaHandlers{ci: ci}
		mux.Handle("POST /api/v1/marketplace-media", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, media.upload))
		if d.CategoryMappings != nil {
			cm := &categoryMappingHandlers{svc: d.CategoryMappings, ci: ci}
			mux.Handle("GET /api/v1/marketplace-categories", protectedModule(dom.ModulePROVIO, dom.PermCatalogRead, cm.search))
			mux.Handle("POST /api/v1/marketplace-categories/sync", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, cm.sync))
			mux.Handle("GET /api/v1/category-mappings", protectedModule(dom.ModulePROVIO, dom.PermCatalogRead, cm.suggestions))
			mux.Handle("PUT /api/v1/category-mappings", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, cm.save))
			mux.Handle("POST /api/v1/categories", protectedModule(dom.ModulePROVIO, dom.PermCatalogWrite, cm.create))
		}
		awb := &airwayBillHandlers{ci: ci}
		mux.Handle("POST /api/v1/orders/airway-bills", protectedAnyModule(salesMods, dom.PermIntegrationsRead, withOrderQuota(d.Backoffice, awb.airwayBills)))
		// Arranging a Shopee shipment (pickup / drop-off) changes the order at
		// Shopee: it needs the write permission.
		mux.Handle("GET /api/v1/orders/{id}/shipping-options", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, awb.shippingOptions))
		mux.Handle("POST /api/v1/orders/arrange-shipment", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, withOrderQuota(d.Backoffice, awb.arrangeShipment)))
		mux.Handle("GET /api/v1/sales/orders", protectedAnyModule([]string{dom.ModuleCommerce, dom.ModulePROVIO, dom.ModuleProcure, dom.ModuleInsight, dom.ModuleFinance}, dom.PermIntegrationsRead, ci.listSalesOrders))
		mux.HandleFunc("POST /api/v1/webhooks/shopee", ci.shopeeWebhook)
		mux.HandleFunc("POST /api/v1/webhooks/shopify", ci.shopifyWebhook)
	}
}
