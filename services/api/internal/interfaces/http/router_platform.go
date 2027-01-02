package httpapi

import (
	"net/http"

	"PROVIO/api/internal/affiliate"
	dom "PROVIO/api/internal/domain/identity"
)

// registerPlatformRoutes registers the backoffice, affiliate portal, support and billing.
func registerPlatformRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, requireAuth, audit, loginIPLimiter, loginAcctLimiter, billingIPLimiter, midtransWebhookLimiter := k.logger, k.requireAuth, k.audit, k.loginIPLimiter, k.loginAcctLimiter, k.billingIPLimiter, k.midtransWebhookLimiter
	var boh *backofficeHandlers
	if d.Backoffice != nil {
		boh = &backofficeHandlers{
			m: d.Backoffice, identity: d.Identity, affiliate: d.Affiliate, secureCookie: d.CookieSecure, acctLimiter: loginAcctLimiter, logger: logger,
		}
		registerBackofficeRoutes(mux, boh, loginIPLimiter)
	}
	registerSiteAnalyticsRoutes(mux, d.Backoffice, boh)
	if d.Affiliate != nil {
		registerAffiliateRoutes(mux, &affiliateHandlers{
			m: d.Affiliate, acct: affiliate.NewAccounts(d.Affiliate), secureCookie: d.CookieSecure, acctLimiter: loginAcctLimiter, logger: logger,
		}, loginIPLimiter)
	}
	if d.Backoffice != nil {
		mux.Handle("POST /api/v1/support/tickets", requireAuth(auditMutations(d.Audit, logger)(submitSupportTicket(d.Backoffice))))
		mux.Handle("POST /api/v1/support/feedback", requireAuth(auditMutations(d.Audit, logger)(submitFeedback(d.Backoffice))))
		sup := &merchantSupportHandlers{m: d.Backoffice, identity: d.Identity}
		mux.Handle("GET /api/v1/support/tickets", requireAuth(http.HandlerFunc(sup.listTickets)))
		mux.Handle("GET /api/v1/support/tickets/{id}", requireAuth(http.HandlerFunc(sup.getTicket)))
		mux.Handle("POST /api/v1/support/tickets/{id}/reply", requireAuth(auditMutations(d.Audit, logger)(http.HandlerFunc(sup.reply))))
		mux.Handle("GET /api/v1/subscription", requireAuth(http.HandlerFunc(sup.subscription)))
		mux.Handle("GET /api/v1/billing/config", requireAuth(http.HandlerFunc(sup.billingConfig)))
		mux.Handle("GET /api/v1/billing/plans", requireAuth(http.HandlerFunc(sup.billingPlans)))
		mux.Handle("POST /api/v1/payments/midtrans/notification", RateLimit(midtransWebhookLimiter)(http.HandlerFunc(midtransNotification(d.Backoffice))))
		if d.SupportChat != nil {
			// Per-client ceiling on chat sends; the moderator adds per-user spam limits on top.
			chatSendLimiter := NewTokenBucketLimiter(1.0, 20).WithDistributed(d.DistributedLimiter, "http:rl:chat:send")
			registerSupportChatRoutes(mux, &supportChatHandlers{chat: d.SupportChat, bo: boh}, requireAuth, chatSendLimiter)
		}
	}
	if d.Backoffice != nil {
		bill := &merchantSupportHandlers{m: d.Backoffice, identity: d.Identity}
		ownerOnly := func(h http.HandlerFunc) http.Handler {
			return requireAuth(audit(RequireOwnerOnly(h)))
		}
		mux.Handle("GET /api/v1/billing/transactions", ownerOnly(bill.billingTransactions))
		mux.Handle("POST /api/v1/billing/checkout", RateLimit(billingIPLimiter)(ownerOnly(bill.checkout)))
		mux.Handle("POST /api/v1/billing/free-plan", RateLimit(billingIPLimiter)(ownerOnly(bill.activateFreePlan)))
		mux.Handle("GET /api/v1/billing/tokens", requireAuth(http.HandlerFunc(bill.tokenOverview)))
		mux.Handle("GET /api/v1/billing/tokens/ledger", ownerOnly(bill.tokenLedger))
		mux.Handle("POST /api/v1/billing/tokens/checkout", RateLimit(billingIPLimiter)(ownerOnly(bill.topupCheckout)))
		mux.Handle("POST /api/v1/billing/transactions/{invoice}/refresh", RateLimit(billingIPLimiter)(ownerOnly(bill.refreshPayment)))
	}
}

// registerSettingsRoutes registers approvals, push notifications, the bell and e-mail reports.
func registerSettingsRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, requireAuth, audit, protected, protectedModule := k.logger, k.requireAuth, k.audit, k.protected, k.protectedModule
	if d.Approvals != nil {
		ah := &approvalHandlers{svc: d.Approvals}
		// Every user may read the rules (the screens adapt to them); only a
		// merchant manager changes them.
		mux.Handle("GET /api/v1/settings/approvals", protected(dom.PermInventoryRead, ah.list))
		mux.Handle("PUT /api/v1/settings/approvals/{module}", protected(dom.PermMerchantManage, ah.save))
	}

	if d.Push != nil {
		pu := &pushHandlers{m: d.Push, logger: logger}
		mux.Handle("GET /api/v1/push/public-key", protectedModule(dom.ModuleFinance, dom.PermIntegrationsRead, pu.publicKey))
		mux.Handle("POST /api/v1/push/subscriptions", protectedModule(dom.ModuleFinance, dom.PermIntegrationsRead, pu.subscribe))
		mux.Handle("DELETE /api/v1/push/subscriptions", protectedModule(dom.ModuleFinance, dom.PermIntegrationsRead, pu.unsubscribe))
		mux.Handle("PUT /api/v1/push/subscriptions/message", protectedModule(dom.ModuleFinance, dom.PermIntegrationsRead, pu.setChoice))
		mux.Handle("POST /api/v1/push/test", protectedModule(dom.ModuleFinance, dom.PermIntegrationsRead, pu.test))
	}
	if d.Notifications != nil {
		mux.Handle("GET /api/v1/notifications", requireAuth(audit(listNotifications(d.Notifications, logger))))
	}
	if d.Reports != nil {
		rh := &reportHandlers{m: d.Reports, logger: logger}
		mux.Handle("GET /api/v1/settings/reports", requireAuth(requirePlan(d.Backoffice, businessReportPlanCodes, protected(dom.PermMerchantManage, rh.list))))
		mux.Handle("GET /api/v1/settings/reports/products", requireAuth(requirePlan(d.Backoffice, businessReportPlanCodes, protected(dom.PermMerchantManage, rh.products))))
		mux.Handle("POST /api/v1/settings/reports", requireAuth(requirePlan(d.Backoffice, businessReportPlanCodes, protected(dom.PermMerchantManage, rh.save))))
		mux.Handle("PUT /api/v1/settings/reports/{id}", requireAuth(requirePlan(d.Backoffice, businessReportPlanCodes, protected(dom.PermMerchantManage, rh.save))))
		mux.Handle("DELETE /api/v1/settings/reports/{id}", requireAuth(requirePlan(d.Backoffice, businessReportPlanCodes, protected(dom.PermMerchantManage, rh.delete))))
		mux.Handle("POST /api/v1/settings/reports/preview", requireAuth(requirePlan(d.Backoffice, businessReportPlanCodes, protected(dom.PermMerchantManage, rh.preview))))
		mux.Handle("POST /api/v1/settings/reports/test", requireAuth(requirePlan(d.Backoffice, businessReportPlanCodes, protected(dom.PermMerchantManage, rh.test))))
	}
}

// registerAIRoutes registers the RAG knowledge base, MCP and the AI Copilot.
func registerAIRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	requireAuth, audit, protected := k.requireAuth, k.audit, k.protected
	if d.RAG != nil {
		ah := &aiHandlers{rag: d.RAG, chat: d.ChatModel, mux: mux}
		// The knowledge base is merchant-wide and feeds every member's AI answers: reading it needs
		// catalog:read, changing it catalog:write. Chat and MCP tools re-enter the API (or check access
		// themselves, see ai_access.go), so they run with the caller's own modules, permissions and stores.
		// Every AI route is behind the server switch and the plan (requireAICopilot).
		ai := func(h http.Handler) http.Handler { return requireAICopilot(d.Backoffice, h) }
		mux.Handle("GET /api/v1/ai/rag/search", requireAuth(ai(protected(dom.PermCatalogRead, ah.searchRAG))))
		mux.Handle("POST /api/v1/ai/rag/sync-catalog", requireAuth(ai(protected(dom.PermCatalogWrite, ah.syncRAGCatalog))))
		mux.Handle("POST /api/v1/ai/rag/chunks", requireAuth(ai(protected(dom.PermCatalogWrite, ah.upsertRAGChunk))))
		mux.Handle("POST /api/v1/mcp", requireAuth(ai(audit(RequireStoreAccess(http.HandlerFunc(ah.handleMCP))))))
		mux.Handle("POST /api/v1/ai/chat", requireAuth(ai(RequireStoreAccess(http.HandlerFunc(ah.chatAI)))))
	}
}
