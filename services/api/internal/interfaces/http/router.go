// Package httpapi exposes the PROVIO REST API. Handlers contain no business logic.
//
// Business endpoints must be registered behind Authenticate and
// RequirePermission. Do not add unprotected business routes.
package httpapi

import (
	"PROVIO/api/internal/affiliate"
	"PROVIO/api/internal/application/approval"
	"PROVIO/api/internal/application/hpp"
	"PROVIO/api/internal/application/orderreturns"
	"PROVIO/api/internal/application/stockadjustment"
	"PROVIO/api/internal/application/stockopname"
	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/ports/providers"
	"encoding/json"
	"log/slog"
	"net/http"

	catalogapp "PROVIO/api/internal/application/catalog"
	"PROVIO/api/internal/application/channelintegration"
	appidentity "PROVIO/api/internal/application/identity"
	inventoryapp "PROVIO/api/internal/application/inventory"
	"PROVIO/api/internal/application/purchasing"
	reconapp "PROVIO/api/internal/application/reconciliation"
	stockapp "PROVIO/api/internal/application/stock"
	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/demand"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/notifications"
	"PROVIO/api/internal/ports/repositories"
	"PROVIO/api/internal/pushnotify"
	"PROVIO/api/internal/rag"
	"PROVIO/api/internal/reports"
)

// Deps are the collaborators required by the HTTP layer. Mappings and Inventory
// are optional; their routes are only registered when they are set.
type Deps struct {
	Identity            *appidentity.Service
	Google              *appidentity.GoogleLogin // nil disables "Sign in with Google"
	ChannelIntegration  *channelintegration.Service
	SyncHub             *synchub.Service
	Mappings            *catalogapp.MappingService
	CategoryMappings    *catalogapp.CategoryMappingService // nil disables the marketplace category routes
	SellingPrices       *catalogapp.SellingPriceService    // nil disables the selling price route
	Inventory           *inventoryapp.Service
	Sync                *syncapp.Service
	Recon               *reconapp.Service
	Stock               *stockapp.Service
	Purchasing          *purchasing.Service     // nil disables the purchase management routes
	Insight             *insight.Module         // nil disables the PROViO Insight routes
	Growth              *growth.Module          // nil disables the PROViO Growth (Ads Automation) routes
	Finance             *finance.Module         // nil disables the PROViO Finance routes
	Commerce            *commerce.Module        // nil disables the PROViO Commerce routes
	Demand              *demand.Module          // nil disables the PROViO PROVIO Demand Engine routes
	Approvals           *approval.Service       // Settings > Approval; nil disables the routes
	Notifications       *notifications.Module   // toolbar bell; nil disables the route
	Push                *pushnotify.Module      // Web Push of the profit; nil disables the routes
	Reports             *reports.Module         // Settings > Laporan Email; nil disables the routes
	RAG                 *rag.Service            // AI RAG + Remote MCP routes; nil disables the routes
	ChatModel           providers.ChatModel     // AI Copilot model; nil answers with built-in rules
	Backoffice          *backoffice.Module      // PROViO platform backoffice (/api/v1/backoffice); nil disables the routes
	SupportChat         *backoffice.SupportChat // live chat merchant users <-> PROViO team; nil disables it
	Affiliate           *affiliate.Module       // PROViO affiliate portal (/api/v1/affiliate); nil disables the routes
	Overview            repositories.OverviewRepository
	OrderStock          repositories.OrderStockMonitor // nil disables the order deduction check
	Returns             *orderreturns.Service          // nil disables the returns routes
	StockOpname         *stockopname.Service           // nil disables the stock opname routes
	StockAdjustment     *stockadjustment.Service       // nil disables the stock adjustment routes
	HPP                 *hpp.Service                   // nil disables the HPP (unit cost) routes
	Audit               repositories.AuditRepository   // nil disables audit logging (tests only)
	RateLimiter         *TokenBucketLimiter            // nil uses default 120 rps / 240 burst limiter
	DistributedLimiter  DistributedRateLimiter         // optional Redis backing for API & login limiters
	EnableLoginSecurity bool                           // enables 3x3 visual CAPTCHA + progressive wrong-password cooldown
	LoginSecurity       *LoginSecurityGuard            // optional pre-configured guard (auto-created when EnableLoginSecurity is true)
	CookieSecure        bool                           // true in production (HTTPS only). false only for local HTTP.
	Logger              *slog.Logger
}

// NewRouter returns the HTTP handler with all public and protected routes.
func NewRouter(d Deps) http.Handler {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", healthz)

	// Multi-layer login anti-brute-force (SEC-02):
	// 1. Coarse per-client-IP guard (burst 30, 1 rps) protects ECDH envelope decryption without
	//    locking out co-located users behind a shared NAT or local Next.js rewrite proxy.
	// 2. Per-(clientIP + emailHash) bucket (burst 8, 12/min) blocks targeted IP+account guessing.
	// 3. Per-emailHash bucket (burst 8, 9/min) blocks distributed credential stuffing across rotating IPs.
	loginIPLimiter := NewTokenBucketLimiter(1.0, 30).WithDistributed(d.DistributedLimiter, "http:rl:login:ip")
	loginPairLimiter := NewTokenBucketLimiter(0.2, 8).WithDistributed(d.DistributedLimiter, "http:rl:login:pair")
	loginAcctLimiter := NewTokenBucketLimiter(0.15, 8).WithDistributed(d.DistributedLimiter, "http:rl:login:acct")
	captchaIPLimiter := NewTokenBucketLimiter(0.5, 15).WithDistributed(d.DistributedLimiter, "http:rl:captcha:ip")
	forgotIPLimiter := NewTokenBucketLimiter(5.0/60.0, 5).WithDistributed(d.DistributedLimiter, "http:rl:forgot:ip")
	resetInspectLimiter := NewTokenBucketLimiter(0.35, 15).WithDistributed(d.DistributedLimiter, "http:rl:reset_inspect:ip")
	billingIPLimiter := NewTokenBucketLimiter(10.0/60.0, 10).WithDistributed(d.DistributedLimiter, "http:rl:billing:ip")
	midtransWebhookLimiter := NewTokenBucketLimiter(1.0, 60).WithDistributed(d.DistributedLimiter, "http:rl:midtrans_wh:ip")

	secGuard := d.LoginSecurity
	if secGuard == nil && d.EnableLoginSecurity {
		secGuard = NewLoginSecurityGuard()
	}
	auth := &authHandlers{
		svc:              d.Identity,
		audit:            d.Audit,
		secureCookie:     d.CookieSecure,
		loginPairLimiter: loginPairLimiter,
		loginAcctLimiter: loginAcctLimiter,
		securityGuard:    secGuard,
		logger:           logger,
	}
	mux.HandleFunc("GET /api/v1/auth/encryption-key", serveAuthEncryptionKey)
	mux.Handle("GET /api/v1/auth/captcha", RateLimit(captchaIPLimiter)(http.HandlerFunc(auth.serveCaptcha)))
	if d.RateLimiter == nil && d.DistributedLimiter != nil {
		d.RateLimiter = NewTokenBucketLimiter(120, 240).WithDistributed(d.DistributedLimiter, "http:rl:api")
	}
	mux.Handle("POST /api/v1/auth/login", RateLimit(loginIPLimiter)(RequireEncryptedAuthPayload("Data login")(http.HandlerFunc(auth.login))))
	mux.Handle("POST /api/v1/auth/login/verify-otp", RateLimit(loginIPLimiter)(RequireEncryptedAuthPayload("Kode OTP")(http.HandlerFunc(auth.verifyLoginOTP))))
	mux.Handle("POST /api/v1/auth/login/resend-otp", RateLimit(loginIPLimiter)(RequireEncryptedAuthPayload("Permintaan OTP")(http.HandlerFunc(auth.resendLoginOTP))))
	forgotHandler := RateLimit(forgotIPLimiter)(RequireEncryptedAuthPayload("Permintaan reset kata sandi")(http.HandlerFunc(auth.forgotPassword)))
	mux.Handle("POST /api/v1/auth/password/forgot", forgotHandler)
	mux.Handle("POST /api/v1/auth/forgot-password", forgotHandler)
	mux.Handle("GET /api/v1/auth/password/reset/inspect", RateLimit(resetInspectLimiter)(http.HandlerFunc(auth.inspectPasswordReset)))
	resetPwHandler := RateLimit(forgotIPLimiter)(RequireEncryptedAuthPayload("Data reset kata sandi")(http.HandlerFunc(auth.resetPassword)))
	mux.Handle("POST /api/v1/auth/password/reset", resetPwHandler)
	mux.Handle("POST /api/v1/auth/reset-password", resetPwHandler)
	mux.Handle("GET /api/v1/auth/invitations/inspect", RateLimit(loginIPLimiter)(http.HandlerFunc(auth.inspectInvitation)))
	mux.Handle("POST /api/v1/auth/invitations/accept", RateLimit(loginIPLimiter)(RequireEncryptedAuthPayload("Data aktivasi undangan")(http.HandlerFunc(auth.acceptInvitation))))
	mux.HandleFunc("POST /api/v1/auth/logout", auth.logout)
	mux.HandleFunc("GET /api/v1/auth/providers", providersHandler(d.Google != nil))
	if d.Google != nil {
		g := &googleHandlers{login: d.Google, identity: d.Identity, affiliate: d.Affiliate, audit: d.Audit, secureCookie: d.CookieSecure, logger: logger}
		mux.HandleFunc("GET /api/v1/auth/google/start", g.start)
		mux.HandleFunc("GET /api/v1/auth/google/callback", g.callback)
		if d.Affiliate != nil {
			mux.Handle("GET /api/v1/affiliate/auth/google/start", RateLimit(loginIPLimiter)(http.HandlerFunc(g.affiliateStart)))
		}
	}

	var boh *backofficeHandlers
	if d.Backoffice != nil {
		boh = &backofficeHandlers{
			m: d.Backoffice, identity: d.Identity, affiliate: d.Affiliate, secureCookie: d.CookieSecure, acctLimiter: loginAcctLimiter, logger: logger,
		}
		registerBackofficeRoutes(mux, boh, loginIPLimiter)
	}
	if d.Affiliate != nil {
		registerAffiliateRoutes(mux, &affiliateHandlers{
			m: d.Affiliate, secureCookie: d.CookieSecure, acctLimiter: loginAcctLimiter, logger: logger,
		}, loginIPLimiter)
	}

	requireAuth := Authenticate(d.Identity)
	mux.Handle("GET /api/v1/me", requireAuth(http.HandlerFunc(auth.me)))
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
	mux.Handle("GET /api/v1/seller/members", requireAuth(http.HandlerFunc(auth.sellerMembers)))
	// Access reviews list every member's access: owners/admins only (same permission as recording one).
	mux.Handle("GET /api/v1/seller/access-reviews", requireAuth(RequirePermission(dom.PermMerchantManage)(http.HandlerFunc(auth.listAccessReviews))))
	mux.HandleFunc("POST /api/v1/auth/switch-seller", auth.switchMerchant)
	mux.HandleFunc("POST /api/v1/auth/switch-merchant", auth.switchMerchant)
	changePwHandler := RequireEncryptedAuthPayload("Data kata sandi")(http.HandlerFunc(auth.changePassword))
	mux.Handle("POST /api/v1/auth/change-password", changePwHandler)
	mux.Handle("PUT /api/v1/auth/change-password", changePwHandler)

	// Every business route is wrapped in authentication plus a permission check.
	// Audit sits after authentication and before the permission check, so denied
	// attempts by an authenticated user are recorded too.
	audit := auditMutations(d.Audit, logger)
	protected := func(perm dom.Permission, h http.HandlerFunc) http.Handler {
		return requireAuth(audit(RequireStoreAccess(RequirePermission(perm)(h))))
	}
	protectedModule := func(module string, perm dom.Permission, h http.HandlerFunc) http.Handler {
		return requireAuth(audit(RequireModule(module)(RequireStoreAccess(RequirePermission(perm)(h)))))
	}
	protectedAnyModule := func(modules []string, perm dom.Permission, h http.HandlerFunc) http.Handler {
		return requireAuth(audit(RequireAnyModule(modules...)(RequireStoreAccess(RequirePermission(perm)(h)))))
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
	mux.Handle("POST /api/v1/seller/members", protected(dom.PermMerchantManage, withPlanCapacity(d.Backoffice, "users", auth.addSellerMember)))
	mux.Handle("POST /api/v1/seller/members/{memberId}/resend-invite", protected(dom.PermMerchantManage, auth.resendSellerMemberInvite))
	mux.Handle("PUT /api/v1/seller/members/{memberId}", protected(dom.PermMerchantManage, auth.updateSellerMember))
	mux.Handle("DELETE /api/v1/seller/members/{memberId}", protected(dom.PermMerchantManage, auth.revokeSellerMember))
	mux.Handle("POST /api/v1/seller/access-reviews", protected(dom.PermMerchantManage, auth.recordAccessReview))

	sheets := &spreadsheetHandlers{}
	mux.Handle("POST /api/v1/spreadsheets/parse", requireAuth(audit(RequireStoreAccess(http.HandlerFunc(sheets.parse)))))
	mux.Handle("POST /api/v1/spreadsheets/export-xlsx", requireAuth(audit(RequireStoreAccess(http.HandlerFunc(sheets.exportXLSX)))))

	if d.Audit != nil {
		mux.Handle("GET /api/v1/audit-logs", protectedModule(dom.ModulePROVIO, dom.PermLogsRead, auditLogsHandler(d.Audit, logger)))
	}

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
	// refreshInsight re-runs the PROViO Insight batch of the merchant after a
	// successful HPP change, so ProfitOS shows the new HPP within seconds.
	refreshInsight := func(h http.HandlerFunc) http.HandlerFunc {
		if d.Insight == nil {
			return h
		}
		return func(w http.ResponseWriter, r *http.Request) {
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			h(rec, r)
			if p, ok := PrincipalFrom(r.Context()); ok && rec.status < 300 {
				d.Insight.RefreshSoon(p.MerchantID, "HPP", logger)
			}
		}
	}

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
		mux.Handle("GET /api/v1/settings/reports", protected(dom.PermMerchantManage, rh.list))
		mux.Handle("GET /api/v1/settings/reports/products", protected(dom.PermMerchantManage, rh.products))
		mux.Handle("POST /api/v1/settings/reports", protected(dom.PermMerchantManage, rh.save))
		mux.Handle("PUT /api/v1/settings/reports/{id}", protected(dom.PermMerchantManage, rh.save))
		mux.Handle("DELETE /api/v1/settings/reports/{id}", protected(dom.PermMerchantManage, rh.delete))
		mux.Handle("POST /api/v1/settings/reports/preview", protected(dom.PermMerchantManage, rh.preview))
		mux.Handle("POST /api/v1/settings/reports/test", protected(dom.PermMerchantManage, rh.test))
	}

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
	if d.Insight != nil {
		ih := &insightHandlers{m: d.Insight, logger: logger}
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
			[]string{dom.ModuleCommerce, dom.ModulePROVIO}, dom.PermIntegrationsRead, ch.shippingLabels))
	}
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
	if d.Recon != nil {
		rh := &reconHandlers{svc: d.Recon}
		mux.Handle("POST /api/v1/reconciliations", protectedModule(dom.ModulePROVIO, dom.PermReconciliationWrite, rh.run))
		mux.Handle("GET /api/v1/reconciliations", protectedModule(dom.ModulePROVIO, dom.PermReconciliationRead, rh.list))
		mux.Handle("GET /api/v1/reconciliations/{id}", protectedModule(dom.ModulePROVIO, dom.PermReconciliationRead, rh.get))
		mux.Handle("POST /api/v1/reconciliations/{id}/resolve", protectedModule(dom.ModulePROVIO, dom.PermReconciliationWrite, rh.resolve))
		mux.Handle("POST /api/v1/reconciliations/{id}/actions/{actionId}/approve",
			protectedModule(dom.ModulePROVIO, dom.PermReconciliationApprove, rh.approve))
	}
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
		mux.Handle("POST /api/v1/orders/airway-bills", protectedAnyModule(salesMods, dom.PermIntegrationsRead, awb.airwayBills))
		// Arranging a Shopee shipment (pickup / drop-off) changes the order at
		// Shopee: it needs the write permission.
		mux.Handle("GET /api/v1/orders/{id}/shipping-options", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, awb.shippingOptions))
		mux.Handle("POST /api/v1/orders/arrange-shipment", protectedAnyModule(salesMods, dom.PermIntegrationsWrite, awb.arrangeShipment))
		mux.Handle("GET /api/v1/sales/orders", protectedAnyModule([]string{dom.ModuleCommerce, dom.ModulePROVIO, dom.ModuleProcure, dom.ModuleInsight, dom.ModuleFinance}, dom.PermIntegrationsRead, ci.listSalesOrders))
		mux.HandleFunc("POST /api/v1/webhooks/shopee", ci.shopeeWebhook)
		mux.HandleFunc("POST /api/v1/webhooks/shopify", ci.shopifyWebhook)
	}
	if d.SyncHub != nil {
		sh := &syncHubHandlers{svc: d.SyncHub, logger: logger}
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
	if d.RAG != nil {
		ah := &aiHandlers{rag: d.RAG, chat: d.ChatModel, mux: mux}
		// The knowledge base is merchant-wide and feeds every member's AI answers: reading it needs
		// catalog:read, changing it catalog:write. Chat and MCP tools re-enter the API (or check access
		// themselves, see ai_access.go), so they run with the caller's own modules, permissions and stores.
		mux.Handle("GET /api/v1/ai/rag/search", protected(dom.PermCatalogRead, ah.searchRAG))
		mux.Handle("POST /api/v1/ai/rag/sync-catalog", protected(dom.PermCatalogWrite, ah.syncRAGCatalog))
		mux.Handle("POST /api/v1/ai/rag/chunks", protected(dom.PermCatalogWrite, ah.upsertRAGChunk))
		mux.Handle("POST /api/v1/mcp", requireAuth(audit(RequireStoreAccess(http.HandlerFunc(ah.handleMCP)))))
		mux.Handle("POST /api/v1/ai/chat", requireAuth(RequireStoreAccess(http.HandlerFunc(ah.chatAI))))
	}

	return withRequestID(RateLimit(d.RateLimiter)(requireJSONForUnsafeMethods(marketplaceIntegrationGuard(mux))))
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
