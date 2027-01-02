package httpapi

import (
	"net/http"

	dom "PROVIO/api/internal/domain/identity"
)

// registerIdentityRoutes registers sign-in, the session, members and platform tools.
func registerIdentityRoutes(mux *http.ServeMux, d *Deps, k *routeKit) {
	logger, auth, requireAuth, audit, protected, protectedModule, loginIPLimiter, captchaIPLimiter, forgotIPLimiter, resetInspectLimiter := k.logger, k.auth, k.requireAuth, k.audit, k.protected, k.protectedModule, k.loginIPLimiter, k.captchaIPLimiter, k.forgotIPLimiter, k.resetInspectLimiter
	mux.HandleFunc("GET /api/v1/auth/encryption-key", serveAuthEncryptionKey)
	mux.Handle("GET /api/v1/auth/captcha", RateLimit(captchaIPLimiter)(http.HandlerFunc(auth.serveCaptcha)))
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
	mux.Handle("GET /api/v1/me", requireAuth(http.HandlerFunc(auth.me)))
	mux.Handle("GET /api/v1/seller/members", requireAuth(http.HandlerFunc(auth.sellerMembers)))
	// Access reviews list every member's access: owners/admins only (same permission as recording one).
	mux.Handle("GET /api/v1/seller/access-reviews", requireAuth(RequirePermission(dom.PermMerchantManage)(http.HandlerFunc(auth.listAccessReviews))))
	mux.HandleFunc("POST /api/v1/auth/switch-seller", auth.switchMerchant)
	mux.HandleFunc("POST /api/v1/auth/switch-merchant", auth.switchMerchant)
	changePwHandler := RequireEncryptedAuthPayload("Data kata sandi")(http.HandlerFunc(auth.changePassword))
	mux.Handle("POST /api/v1/auth/change-password", changePwHandler)
	mux.Handle("PUT /api/v1/auth/change-password", changePwHandler)
	mux.Handle("POST /api/v1/seller/members", protected(dom.PermMerchantManage, withPlanCapacity(d.Backoffice, "users", auth.addSellerMember)))
	mux.Handle("POST /api/v1/seller/members/{memberId}/resend-invite", protected(dom.PermMerchantManage, auth.resendSellerMemberInvite))
	mux.Handle("PUT /api/v1/seller/members/{memberId}", protected(dom.PermMerchantManage, withMemberReactivation(d.Backoffice, auth.updateSellerMember)))
	mux.Handle("DELETE /api/v1/seller/members/{memberId}", protected(dom.PermMerchantManage, auth.revokeSellerMember))
	mux.Handle("POST /api/v1/seller/access-reviews", protected(dom.PermMerchantManage, auth.recordAccessReview))

	sheets := &spreadsheetHandlers{}
	mux.Handle("POST /api/v1/spreadsheets/parse", requireAuth(audit(RequireStoreAccess(http.HandlerFunc(sheets.parse)))))
	mux.Handle("POST /api/v1/spreadsheets/export-xlsx", requireAuth(audit(RequireStoreAccess(http.HandlerFunc(sheets.exportXLSX)))))

	if d.Audit != nil {
		mux.Handle("GET /api/v1/audit-logs", protectedModule(dom.ModulePROVIO, dom.PermLogsRead, auditLogsHandler(d.Audit, logger)))
	}
}
