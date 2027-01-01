// Package httpapi exposes the PROVIO REST API. Handlers contain no business logic.
//
// Business endpoints must be registered behind Authenticate and
// RequirePermission. Do not add unprotected business routes.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"PROVIO/api/internal/affiliate"
	"PROVIO/api/internal/application/approval"
	catalogapp "PROVIO/api/internal/application/catalog"
	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/application/hpp"
	appidentity "PROVIO/api/internal/application/identity"
	inventoryapp "PROVIO/api/internal/application/inventory"
	"PROVIO/api/internal/application/orderreturns"
	"PROVIO/api/internal/application/purchasing"
	reconapp "PROVIO/api/internal/application/reconciliation"
	stockapp "PROVIO/api/internal/application/stock"
	"PROVIO/api/internal/application/stockadjustment"
	"PROVIO/api/internal/application/stockopname"
	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/demand"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/notifications"
	"PROVIO/api/internal/ports/providers"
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

// routeKit holds what every module's routes share: the authenticated-user
// and permission guards, audit logging, the login limiters and the handlers of
// sign-in. NewRouter builds it once and passes it to each module's registrar.
type routeKit struct {
	logger                                *slog.Logger
	auth                                  *authHandlers
	requireAuth, audit                    func(http.Handler) http.Handler
	protected                             func(dom.Permission, http.HandlerFunc) http.Handler
	protectedModule                       func(string, dom.Permission, http.HandlerFunc) http.Handler
	protectedAnyModule                    func([]string, dom.Permission, http.HandlerFunc) http.Handler
	refreshInsight                        func(http.HandlerFunc) http.HandlerFunc
	loginIPLimiter, loginAcctLimiter      *TokenBucketLimiter
	captchaIPLimiter, forgotIPLimiter     *TokenBucketLimiter
	resetInspectLimiter, billingIPLimiter *TokenBucketLimiter
	midtransWebhookLimiter                *TokenBucketLimiter
}

// moduleRoutes registers the routes of each module (see router_*.go). Each
// registrar checks its own dependencies and skips its routes when they are nil.
var moduleRoutes = []func(*http.ServeMux, *Deps, *routeKit){
	registerIdentityRoutes,
	registerPlatformRoutes,
	registerSettingsRoutes,
	registerInventoryRoutes,
	registerSyncHubRoutes,
	registerProcureRoutes,
	registerInsightRoutes,
	registerGrowthRoutes,
	registerFinanceRoutes,
	registerDemandRoutes,
	registerCommerceRoutes,
	registerChannelRoutes,
	registerAIRoutes,
}

// NewRouter returns the HTTP handler with all public and protected routes.
func NewRouter(d Deps) http.Handler {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	if d.RateLimiter == nil && d.DistributedLimiter != nil {
		d.RateLimiter = NewTokenBucketLimiter(120, 240).WithDistributed(d.DistributedLimiter, "http:rl:api")
	}
	k := newRouteKit(&d, logger)
	for _, register := range moduleRoutes {
		register(mux, &d, k)
	}
	return withRequestID(RateLimit(d.RateLimiter)(requireJSONForUnsafeMethods(marketplaceIntegrationGuard(mux))))
}

func newRouteKit(d *Deps, logger *slog.Logger) *routeKit {
	k := &routeKit{logger: logger}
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
	k.auth = &authHandlers{
		svc:              d.Identity,
		audit:            d.Audit,
		secureCookie:     d.CookieSecure,
		loginPairLimiter: loginPairLimiter,
		loginAcctLimiter: loginAcctLimiter,
		securityGuard:    secGuard,
		logger:           logger,
	}
	k.loginIPLimiter, k.loginAcctLimiter, k.captchaIPLimiter = loginIPLimiter, loginAcctLimiter, captchaIPLimiter
	k.forgotIPLimiter, k.resetInspectLimiter = forgotIPLimiter, resetInspectLimiter
	k.billingIPLimiter, k.midtransWebhookLimiter = billingIPLimiter, midtransWebhookLimiter

	requireAuth := Authenticate(d.Identity)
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
	k.requireAuth, k.audit = requireAuth, audit
	k.protected, k.protectedModule, k.protectedAnyModule = protected, protectedModule, protectedAnyModule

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
	k.refreshInsight = refreshInsight
	return k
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
