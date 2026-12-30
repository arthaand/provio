package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"PROVIO/api/internal/affiliate"
	appidentity "PROVIO/api/internal/application/identity"
	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/infrastructure/providers/midtrans"
)

// BackofficeCookieName carries the backoffice admin session. It is scoped to
// /api/v1/backoffice so it is never sent to merchant endpoints, and merchant
// session cookies never authenticate backoffice endpoints.
const BackofficeCookieName = "provio_bo_session"

const backofficeCookiePath = "/api/v1/backoffice"

type boAdminKey struct{}

type backofficeHandlers struct {
	m            *backoffice.Module
	identity     *appidentity.Service
	affiliate    *affiliate.Module
	secureCookie bool
	acctLimiter  *TokenBucketLimiter
	logger       *slog.Logger
}

func boAdminFrom(ctx context.Context) backoffice.Admin {
	a, _ := ctx.Value(boAdminKey{}).(backoffice.Admin)
	return a
}

// boAuth requires a valid backoffice session and, when menus are given, that
// the admin's role grants at least one of them.
func (h *backofficeHandlers) boAuth(menus ...string) func(http.HandlerFunc) http.Handler {
	return func(next http.HandlerFunc) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(BackofficeCookieName)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "Sesi backoffice berakhir. Silakan login kembali.")
				return
			}
			a, err := h.m.Authenticate(r.Context(), c.Value)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "Sesi backoffice berakhir. Silakan login kembali.")
				return
			}
			if len(menus) > 0 {
				ok := false
				for _, menu := range menus {
					ok = ok || a.CanAccess(menu)
				}
				if !ok {
					writeError(w, http.StatusForbidden, "forbidden", "Role Anda tidak memiliki akses ke menu ini.")
					return
				}
			}
			next(w, r.WithContext(context.WithValue(r.Context(), boAdminKey{}, a)))
		})
	}
}

func (h *backofficeHandlers) fail(w http.ResponseWriter, err error) {
	var ve *backoffice.ValidationError
	var ave *affiliate.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", ve.Msg)
	case errors.As(err, &ave):
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", ave.Msg)
	case errors.Is(err, backoffice.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Data tidak ditemukan.")
	case errors.Is(err, backoffice.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "Data sudah ada.")
	case errors.Is(err, backoffice.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email atau password salah.")
	default:
		h.logger.Error("backoffice request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan pada server.")
	}
}

func (h *backofficeHandlers) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     BackofficeCookieName,
		Value:    value,
		Path:     backofficeCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
}

// registerBackofficeRoutes mounts /api/v1/backoffice/*.
func registerBackofficeRoutes(mux *http.ServeMux, h *backofficeHandlers, loginIPLimiter *TokenBucketLimiter) {
	const p = "/api/v1/backoffice"
	auth := h.boAuth
	mux.Handle("POST "+p+"/auth/login", RateLimit(loginIPLimiter)(RequireEncryptedAuthPayload("Data login backoffice")(http.HandlerFunc(h.login))))
	mux.Handle("POST "+p+"/auth/forgot-password", RateLimit(loginIPLimiter)(http.HandlerFunc(h.forgotPassword)))
	mux.Handle("POST "+p+"/auth/reset-password", RateLimit(loginIPLimiter)(http.HandlerFunc(h.resetPassword)))
	mux.HandleFunc("POST "+p+"/auth/logout", h.logout)
	mux.Handle("GET "+p+"/auth/me", auth()(h.me))
	mux.Handle("POST "+p+"/auth/change-password", RateLimit(loginIPLimiter)(auth()(h.changePassword)))

	mux.Handle("GET "+p+"/insight", auth(backoffice.MenuInsight)(h.insight))

	mux.Handle("GET "+p+"/plans", auth(backoffice.MenuPlans, backoffice.MenuSubscriptions, backoffice.MenuTransactions)(h.listPlans))
	mux.Handle("POST "+p+"/plans", auth(backoffice.MenuPlans)(h.createPlan))
	mux.Handle("PUT "+p+"/plans/{id}", auth(backoffice.MenuPlans)(h.updatePlan))
	mux.Handle("DELETE "+p+"/plans/{id}", auth(backoffice.MenuPlans)(h.deletePlan))
	mux.Handle("GET "+p+"/retention-runs", auth(backoffice.MenuPlans)(h.listRetentionRuns))
	mux.Handle("POST "+p+"/retention/preview", auth(backoffice.MenuPlans)(h.previewRetention))

	mux.Handle("GET "+p+"/merchants", auth(backoffice.MenuSubscriptions, backoffice.MenuTransactions)(h.listMerchants))
	mux.Handle("GET "+p+"/merchants/{id}/members", auth(backoffice.MenuSubscriptions)(h.merchantMembers))
	mux.Handle("DELETE "+p+"/merchants/{id}", auth(backoffice.MenuSubscriptions)(h.deleteMerchant))
	mux.Handle("PUT "+p+"/merchants/{id}/status", auth(backoffice.MenuSubscriptions)(h.setMerchantStatus))
	mux.Handle("PUT "+p+"/merchants/{id}/subscription", auth(backoffice.MenuSubscriptions)(h.assignPlan))
	mux.Handle("DELETE "+p+"/merchants/{id}/subscription", auth(backoffice.MenuSubscriptions)(h.cancelSubscription))

	mux.Handle("GET "+p+"/transactions", auth(backoffice.MenuTransactions)(h.listTransactions))
	mux.Handle("POST "+p+"/transactions", auth(backoffice.MenuTransactions)(h.createTransaction))
	mux.Handle("PUT "+p+"/transactions/{id}/status", auth(backoffice.MenuTransactions)(h.setTransactionStatus))
	mux.Handle("POST "+p+"/transactions/{invoice}/refresh", auth(backoffice.MenuTransactions)(h.refreshPayment))

	mux.Handle("GET "+p+"/token-packages", auth(backoffice.MenuTokens)(h.listTokenPackages))
	mux.Handle("POST "+p+"/token-packages", auth(backoffice.MenuTokens)(h.createTokenPackage))
	mux.Handle("PUT "+p+"/token-packages/{id}", auth(backoffice.MenuTokens)(h.updateTokenPackage))
	mux.Handle("DELETE "+p+"/token-packages/{id}", auth(backoffice.MenuTokens)(h.deleteTokenPackage))
	mux.Handle("GET "+p+"/token-wallets", auth(backoffice.MenuTokens)(h.listTokenWallets))
	mux.Handle("POST "+p+"/token-wallets/{merchantId}/adjust", auth(backoffice.MenuTokens)(h.adjustTokens))
	mux.Handle("GET "+p+"/token-ledger", auth(backoffice.MenuTokens)(h.tokenLedger))

	mux.Handle("GET "+p+"/tickets", auth(backoffice.MenuTickets)(h.listTickets))
	mux.Handle("GET "+p+"/tickets/{id}", auth(backoffice.MenuTickets)(h.getTicket))
	mux.Handle("PUT "+p+"/tickets/{id}", auth(backoffice.MenuTickets)(h.updateTicket))

	mux.Handle("GET "+p+"/feedback", auth(backoffice.MenuFeedback)(h.listFeedback))
	mux.Handle("POST "+p+"/feedback/{id}/review", auth(backoffice.MenuFeedback)(h.reviewFeedback))

	mux.Handle("GET "+p+"/blogs", auth(backoffice.MenuBlogs)(h.listBlogs))
	mux.Handle("POST "+p+"/blogs", auth(backoffice.MenuBlogs)(h.createBlog))
	mux.Handle("PUT "+p+"/blogs/{id}", auth(backoffice.MenuBlogs)(h.updateBlog))
	mux.Handle("DELETE "+p+"/blogs/{id}", auth(backoffice.MenuBlogs)(h.deleteBlog))

	mux.Handle("GET "+p+"/roles", auth(backoffice.MenuRBAC)(h.listRoles))
	mux.Handle("POST "+p+"/roles", auth(backoffice.MenuRBAC)(h.createRole))
	mux.Handle("PUT "+p+"/roles/{id}", auth(backoffice.MenuRBAC)(h.updateRole))
	mux.Handle("DELETE "+p+"/roles/{id}", auth(backoffice.MenuRBAC)(h.deleteRole))
	mux.Handle("GET "+p+"/admins", auth(backoffice.MenuRBAC)(h.listAdmins))
	mux.Handle("POST "+p+"/admins", auth(backoffice.MenuRBAC)(h.createAdmin))
	mux.Handle("PUT "+p+"/admins/{id}", auth(backoffice.MenuRBAC)(h.updateAdmin))
	mux.Handle("POST "+p+"/admins/{id}/reset-password", auth(backoffice.MenuRBAC)(h.resetAdminPassword))
	mux.Handle("DELETE "+p+"/admins/{id}", auth(backoffice.MenuRBAC)(h.deleteAdmin))
	mux.Handle("GET "+p+"/audit", auth(backoffice.MenuRBAC)(h.listAudit))
	mux.Handle("GET "+p+"/settings/access", auth(backoffice.MenuRBAC)(h.getAccessSettings))
	mux.Handle("PUT "+p+"/settings/access", auth(backoffice.MenuRBAC)(h.updateAccessSettings))

	if h.affiliate != nil {
		mux.Handle("GET "+p+"/affiliates/summary", auth(backoffice.MenuAffiliates)(h.affiliateSummary))
		mux.Handle("GET "+p+"/affiliates/partners", auth(backoffice.MenuAffiliates)(h.listAffiliatePartners))
		mux.Handle("PUT "+p+"/affiliates/partners/{id}", auth(backoffice.MenuAffiliates)(h.updateAffiliatePartner))
		mux.Handle("POST "+p+"/affiliates/partners/{id}/reveal-bank", auth(backoffice.MenuAffiliates)(h.revealAffiliatePartnerBank))
		mux.Handle("GET "+p+"/affiliates/commissions", auth(backoffice.MenuAffiliates)(h.listAffiliateCommissions))
		mux.Handle("PUT "+p+"/affiliates/commissions/{id}", auth(backoffice.MenuAffiliates)(h.updateAffiliateCommission))
		mux.Handle("GET "+p+"/affiliates/payouts", auth(backoffice.MenuAffiliates)(h.listAffiliatePayouts))
		mux.Handle("PUT "+p+"/affiliates/payouts/{id}", auth(backoffice.MenuAffiliates)(h.updateAffiliatePayout))
		mux.Handle("POST "+p+"/affiliates/payouts/{id}/reveal-bank", auth(backoffice.MenuAffiliates)(h.revealAffiliatePayoutBank))
	}
}

func (h *backofficeHandlers) getAccessSettings(w http.ResponseWriter, r *http.Request) {
	enabled, err := h.m.InviteOnlyLoginEnabled(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invite_only_login": enabled})
}

func (h *backofficeHandlers) updateAccessSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InviteOnlyLogin bool `json:"invite_only_login"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	admin := boAdminFrom(r.Context())
	if err := h.m.SetInviteOnlyLoginEnabled(r.Context(), admin, req.InviteOnlyLogin); err != nil {
		h.fail(w, err)
		return
	}
	if h.identity != nil {
		h.identity.SetInviteOnlyEnabled(req.InviteOnlyLogin)
	}
	writeJSON(w, http.StatusOK, map[string]any{"invite_only_login": req.InviteOnlyLogin})
}

// ------------------------------------------------------------------ auth

func (h *backofficeHandlers) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	key := "bo|" + hashLoginIdentifier(strings.ToLower(strings.TrimSpace(req.Email)))
	if h.acctLimiter != nil && !h.acctLimiter.Allow(key, time.Now()) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak percobaan login. Coba lagi beberapa menit lagi.")
		return
	}
	token, admin, err := h.m.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, backoffice.ErrInvalidCredentials) {
			h.logger.Warn("backoffice login failed", "email_hash", key, "ip", ClientIPFromRequest(r))
		}
		h.fail(w, err)
		return
	}
	h.setCookie(w, token, int(backoffice.SessionTTL.Seconds()))
	writeJSON(w, http.StatusOK, map[string]any{"admin": admin, "menus": backoffice.AllMenus()})
}

func (h *backofficeHandlers) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.m.RequestPasswordReset(r.Context(), req.Email, ClientIPFromRequest(r)); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Jika email terdaftar sebagai akun backoffice aktif, tautan reset password telah dikirim ke email tersebut.",
	})
}

func (h *backofficeHandlers) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.m.ResetPasswordWithToken(r.Context(), req.Token, req.NewPassword); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Password berhasil diperbarui. Silakan masuk dengan password baru Anda.",
	})
}

func (h *backofficeHandlers) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(BackofficeCookieName); err == nil {
		h.m.Logout(r.Context(), c.Value)
	}
	h.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (h *backofficeHandlers) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"admin": boAdminFrom(r.Context()), "menus": backoffice.AllMenus()})
}

func (h *backofficeHandlers) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	c, _ := r.Cookie(BackofficeCookieName)
	if err := h.m.ChangePassword(r.Context(), boAdminFrom(r.Context()), c.Value, req.OldPassword, req.NewPassword); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ------------------------------------------------------------------ helpers

func (h *backofficeHandlers) ok(w http.ResponseWriter, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *backofficeHandlers) created(w http.ResponseWriter, id string, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func list[T any](h *backofficeHandlers, w http.ResponseWriter, items []T, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []T{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

// ------------------------------------------------------------------ insight

func (h *backofficeHandlers) insight(w http.ResponseWriter, r *http.Request) {
	out, err := h.m.Insight(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ------------------------------------------------------------------ plans

func (h *backofficeHandlers) listPlans(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListPlans(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) createPlan(w http.ResponseWriter, r *http.Request) {
	var in backoffice.PlanInput
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.m.CreatePlan(r.Context(), boAdminFrom(r.Context()), in)
	h.created(w, id, err)
}

func (h *backofficeHandlers) updatePlan(w http.ResponseWriter, r *http.Request) {
	var in backoffice.PlanInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.ok(w, h.m.UpdatePlan(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), in))
}

func (h *backofficeHandlers) deletePlan(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.DeletePlan(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

// ------------------------------------------------------------------ merchants

func (h *backofficeHandlers) listMerchants(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListMerchants(r.Context(), r.URL.Query().Get("search"))
	list(h, w, items, err)
}

func (h *backofficeHandlers) merchantMembers(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.MerchantMembers(r.Context(), r.PathValue("id"))
	list(h, w, items, err)
}

func (h *backofficeHandlers) deleteMerchant(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.DeleteMerchant(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

func (h *backofficeHandlers) setMerchantStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	h.ok(w, h.m.SetMerchantStatus(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), req.Status, req.Reason))
}

func (h *backofficeHandlers) assignPlan(w http.ResponseWriter, r *http.Request) {
	var in backoffice.AssignPlanInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.ok(w, h.m.AssignPlan(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), in))
}

func (h *backofficeHandlers) cancelSubscription(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.CancelSubscription(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

// ------------------------------------------------------------------ transactions

func (h *backofficeHandlers) listTransactions(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListTransactions(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) createTransaction(w http.ResponseWriter, r *http.Request) {
	var in backoffice.TransactionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.ok(w, h.m.CreateTransaction(r.Context(), boAdminFrom(r.Context()), in))
}

func (h *backofficeHandlers) setTransactionStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	h.ok(w, h.m.SetTransactionStatus(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), req.Status))
}

// ------------------------------------------------------------------ tickets & feedback

func (h *backofficeHandlers) listTickets(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListTickets(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) getTicket(w http.ResponseWriter, r *http.Request) {
	t, err := h.m.GetTicket(r.Context(), r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if t.Replies == nil {
		t.Replies = []backoffice.TicketReply{}
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *backofficeHandlers) updateTicket(w http.ResponseWriter, r *http.Request) {
	var in backoffice.TicketUpdate
	if !decodeJSON(w, r, &in) {
		return
	}
	h.ok(w, h.m.UpdateTicket(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), in))
}

func (h *backofficeHandlers) listFeedback(w http.ResponseWriter, r *http.Request) {
	items, summary, err := h.m.ListFeedback(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.Feedback{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items, "summary": summary})
}

func (h *backofficeHandlers) reviewFeedback(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.MarkFeedbackReviewed(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

// ------------------------------------------------------------------ blogs

func (h *backofficeHandlers) listBlogs(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListBlogs(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) createBlog(w http.ResponseWriter, r *http.Request) {
	var in backoffice.BlogInput
	if !decodeJSONLimit(w, r, &in, 1<<20) {
		return
	}
	id, err := h.m.CreateBlog(r.Context(), boAdminFrom(r.Context()), in)
	h.created(w, id, err)
}

func (h *backofficeHandlers) updateBlog(w http.ResponseWriter, r *http.Request) {
	var in backoffice.BlogInput
	if !decodeJSONLimit(w, r, &in, 1<<20) {
		return
	}
	h.ok(w, h.m.UpdateBlog(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), in))
}

func (h *backofficeHandlers) deleteBlog(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.DeleteBlog(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

// ------------------------------------------------------------------ RBAC

func (h *backofficeHandlers) listRoles(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListRoles(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) createRole(w http.ResponseWriter, r *http.Request) {
	var in backoffice.RoleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.m.CreateRole(r.Context(), boAdminFrom(r.Context()), in)
	h.created(w, id, err)
}

func (h *backofficeHandlers) updateRole(w http.ResponseWriter, r *http.Request) {
	var in backoffice.RoleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.ok(w, h.m.UpdateRole(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), in))
}

func (h *backofficeHandlers) deleteRole(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.DeleteRole(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

func (h *backofficeHandlers) listAdmins(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListAdmins(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) createAdmin(w http.ResponseWriter, r *http.Request) {
	var in backoffice.AdminInput
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.m.CreateAdmin(r.Context(), boAdminFrom(r.Context()), in)
	h.created(w, id, err)
}

func (h *backofficeHandlers) updateAdmin(w http.ResponseWriter, r *http.Request) {
	var in backoffice.AdminInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.ok(w, h.m.UpdateAdmin(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), in))
}

func (h *backofficeHandlers) resetAdminPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	h.ok(w, h.m.ResetAdminPassword(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), req.Password))
}

func (h *backofficeHandlers) deleteAdmin(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.DeleteAdmin(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

func (h *backofficeHandlers) listAudit(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListAudit(r.Context(), 300)
	list(h, w, items, err)
}

// ------------------------------------------------------------------ merchant-facing support

// submitSupportTicket lets a signed-in merchant user open a support ticket that
// appears in Backoffice > Bantuan & Tiket.
func submitSupportTicket(m *backoffice.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		var in backoffice.TicketSubmission
		if !decodeJSON(w, r, &in) {
			return
		}
		no, err := m.SubmitTicket(r.Context(), p.MerchantID, p.UserID, in)
		var ve *backoffice.ValidationError
		switch {
		case errors.As(err, &ve):
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", ve.Msg)
		case err != nil:
			slog.Default().Error("submit ticket", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Tiket belum bisa dikirim.")
		default:
			writeJSON(w, http.StatusCreated, map[string]string{"ticket_no": no})
		}
	}
}

// submitFeedback stores a merchant user's CSAT / NPS / UX feedback.
func submitFeedback(m *backoffice.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		var in backoffice.FeedbackSubmission
		if !decodeJSON(w, r, &in) {
			return
		}
		err := m.SubmitFeedback(r.Context(), p.MerchantID, p.UserID, in)
		var ve *backoffice.ValidationError
		switch {
		case errors.As(err, &ve):
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", ve.Msg)
		case err != nil:
			slog.Default().Error("submit feedback", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Feedback belum bisa dikirim.")
		default:
			writeJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
		}
	}
}

// ------------------------------------------------------------------ plan limits & merchant support

// withPlanCapacity refuses the request with 403 plan_limit_reached when adding
// one more user ("users") or store ("stores") would exceed the Seller's plan.
// A nil module (backoffice disabled) leaves the handler unchanged.
func withPlanCapacity(m *backoffice.Module, kind string, next http.HandlerFunc) http.HandlerFunc {
	if m == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		err := m.CheckCapacity(r.Context(), p.MerchantID, kind)
		var le *backoffice.PlanLimitError
		switch {
		case errors.As(err, &le):
			writeError(w, http.StatusForbidden, "plan_limit_reached", le.Msg)
			return
		case err != nil:
			// Fail open: a lookup failure must not block normal work.
			slog.Default().Warn("plan capacity check failed", "merchant_id", p.MerchantID, "err", err)
		}
		next(w, r)
	}
}

type merchantSupportHandlers struct {
	m        *backoffice.Module
	identity interface {
		UserEmail(ctx context.Context, userID string) string
	}
}

func (h *merchantSupportHandlers) fail(w http.ResponseWriter, err error) {
	var ve *backoffice.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", ve.Msg)
	case errors.Is(err, backoffice.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Tiket tidak ditemukan.")
	default:
		slog.Default().Error("merchant support request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan pada server.")
	}
}

func (h *merchantSupportHandlers) listTickets(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.m.ListMerchantTickets(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.Ticket{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *merchantSupportHandlers) getTicket(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	t, err := h.m.GetMerchantTicket(r.Context(), p.MerchantID, r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if t.Replies == nil {
		t.Replies = []backoffice.TicketReply{}
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *merchantSupportHandlers) reply(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	name := h.identity.UserEmail(r.Context(), p.UserID)
	if err := h.m.ReplyAsMerchant(r.Context(), p.MerchantID, p.UserID, name, r.PathValue("id"), req.Message); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *merchantSupportHandlers) subscription(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	e, err := h.m.Entitlement(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

// ------------------------------------------------------------------ billing (Midtrans)

func (h *merchantSupportHandlers) billingConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.m.Gateway())
}

func (h *merchantSupportHandlers) billingPlans(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListPublicPlans(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.PublicPlan{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *merchantSupportHandlers) checkout(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in backoffice.CheckoutInput
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := h.m.Checkout(r.Context(), p.MerchantID, p.UserID, h.identity.UserEmail(r.Context(), p.UserID), in)
	if errors.Is(err, backoffice.ErrGatewayDisabled) {
		writeError(w, http.StatusServiceUnavailable, "gateway_disabled", "Pembayaran online belum diaktifkan. Hubungi tim PROViO.")
		return
	}
	var ve *backoffice.ValidationError
	if err != nil && !errors.As(err, &ve) {
		slog.Default().Error("midtrans checkout failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusBadGateway, "gateway_error", "Gagal membuat pembayaran di Midtrans. Coba lagi beberapa saat.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (h *merchantSupportHandlers) billingTransactions(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.m.ListMerchantTransactions(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.MerchantTransaction{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *merchantSupportHandlers) refreshPayment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	status, err := h.m.RefreshPayment(r.Context(), p.MerchantID, r.PathValue("invoice"))
	if errors.Is(err, backoffice.ErrGatewayDisabled) {
		writeError(w, http.StatusServiceUnavailable, "gateway_disabled", "Pembayaran online belum diaktifkan.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}

// midtransNotification receives Midtrans HTTP notifications (public; the
// signature is verified and the status re-read from Midtrans).
func midtransNotification(m *backoffice.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var n midtrans.Status
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)) // unknown fields are expected
		if err := dec.Decode(&n); err != nil || n.OrderID == "" {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid notification")
			return
		}
		err := m.HandleNotification(r.Context(), n)
		var ve *backoffice.ValidationError
		switch {
		case err == nil:
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		case errors.Is(err, backoffice.ErrNotFound):
			// Not one of ours (e.g. a dashboard test notification): acknowledge so Midtrans stops retrying.
			writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		case errors.As(err, &ve):
			slog.Default().Warn("midtrans notification rejected", "order_id", n.OrderID, "reason", ve.Msg, "client_ip", ClientIPFromRequest(r))
			writeError(w, http.StatusForbidden, "rejected", "notification rejected")
		default:
			slog.Default().Error("midtrans notification failed", "order_id", n.OrderID, "err", err, "client_ip", ClientIPFromRequest(r))
			writeError(w, http.StatusInternalServerError, "internal_error", "retry later") // Midtrans retries
		}
	}
}

func (h *backofficeHandlers) refreshPayment(w http.ResponseWriter, r *http.Request) {
	status, err := h.m.RefreshPayment(r.Context(), "", r.PathValue("invoice"))
	if errors.Is(err, backoffice.ErrGatewayDisabled) {
		writeError(w, http.StatusServiceUnavailable, "gateway_disabled", "Midtrans belum dikonfigurasi.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}

// ------------------------------------------------------------------ tokens (merchant)

func (h *merchantSupportHandlers) tokenOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	sum, err := h.m.TokenSummaryFor(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, err)
		return
	}
	pkgs, err := h.m.ListTokenPackages(r.Context(), true)
	if err != nil {
		h.fail(w, err)
		return
	}
	if pkgs == nil {
		pkgs = []backoffice.TokenPackage{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": sum, "packages": pkgs})
}

func (h *merchantSupportHandlers) tokenLedger(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.m.TokenLedger(r.Context(), p.MerchantID, 500)
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.TokenLedgerEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *merchantSupportHandlers) topupCheckout(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in backoffice.TopupInput
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := h.m.TopupCheckout(r.Context(), p.MerchantID, p.UserID, h.identity.UserEmail(r.Context(), p.UserID), in)
	if errors.Is(err, backoffice.ErrGatewayDisabled) {
		writeError(w, http.StatusServiceUnavailable, "gateway_disabled", "Pembayaran online belum diaktifkan. Hubungi tim PROViO.")
		return
	}
	var ve *backoffice.ValidationError
	if err != nil && !errors.As(err, &ve) {
		slog.Default().Error("midtrans topup checkout failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusBadGateway, "gateway_error", "Gagal membuat pembayaran di Midtrans. Coba lagi beberapa saat.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// ------------------------------------------------------------------ tokens (backoffice)

func (h *backofficeHandlers) listTokenPackages(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListTokenPackages(r.Context(), false)
	list(h, w, items, err)
}

func (h *backofficeHandlers) createTokenPackage(w http.ResponseWriter, r *http.Request) {
	var in backoffice.TokenPackageInput
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.m.CreateTokenPackage(r.Context(), boAdminFrom(r.Context()), in)
	h.created(w, id, err)
}

func (h *backofficeHandlers) updateTokenPackage(w http.ResponseWriter, r *http.Request) {
	var in backoffice.TokenPackageInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.ok(w, h.m.UpdateTokenPackage(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), in))
}

func (h *backofficeHandlers) deleteTokenPackage(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.DeleteTokenPackage(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

func (h *backofficeHandlers) listTokenWallets(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListTokenWallets(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) tokenLedger(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.TokenLedger(r.Context(), r.URL.Query().Get("merchant_id"), 1000)
	list(h, w, items, err)
}

func (h *backofficeHandlers) adjustTokens(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Delta int64  `json:"delta"`
		Notes string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	balance, err := h.m.AdjustTokens(r.Context(), boAdminFrom(r.Context()), r.PathValue("merchantId"), req.Delta, req.Notes)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"balance": balance})
}

func (h *merchantSupportHandlers) activateFreePlan(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		PlanID           string `json:"plan_id"`
		ConfirmDowngrade bool   `json:"confirm_downgrade"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.m.ActivateFreePlan(r.Context(), p.MerchantID, h.identity.UserEmail(r.Context(), p.UserID), req.PlanID, req.ConfirmDowngrade); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ------------------------------------------------------------------ data retention

func (h *backofficeHandlers) listRetentionRuns(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListRetentionRuns(r.Context(), 300)
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.RetentionRun{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items, "delete_enabled": backoffice.RetentionDeleteEnabled()})
}

// previewRetention counts what the job would remove right now. It never deletes.
func (h *backofficeHandlers) previewRetention(w http.ResponseWriter, r *http.Request) {
	runs, err := h.m.RunRetention(r.Context(), false, h.logger)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "retention.preview", "", fmt.Sprintf("%d merchant", len(runs)))
	writeJSON(w, http.StatusOK, map[string]any{"data": runs})
}

// ------------------------------------------------------------------ affiliates

func (h *backofficeHandlers) affiliateSummary(w http.ResponseWriter, r *http.Request) {
	stats, err := h.affiliate.AdminSummary(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *backofficeHandlers) listAffiliatePartners(w http.ResponseWriter, r *http.Request) {
	items, err := h.affiliate.AdminListPartners(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) updateAffiliatePartner(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status        string  `json:"status"`
		CommissionPct float64 `json:"commission_pct"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.affiliate.AdminUpdatePartner(r.Context(), id, strings.ToUpper(strings.TrimSpace(req.Status)), req.CommissionPct); err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.partner.update", id, fmt.Sprintf("status=%s commission_pct=%.2f", strings.ToUpper(strings.TrimSpace(req.Status)), req.CommissionPct))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *backofficeHandlers) listAffiliateCommissions(w http.ResponseWriter, r *http.Request) {
	items, err := h.affiliate.AdminListCommissions(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) updateAffiliateCommission(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if err := h.affiliate.AdminUpdateCommissionStatus(r.Context(), id, status); err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.commission.update", id, "status="+status)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *backofficeHandlers) listAffiliatePayouts(w http.ResponseWriter, r *http.Request) {
	items, err := h.affiliate.AdminListPayouts(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) updateAffiliatePayout(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
		Notes  string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	notes := strings.TrimSpace(req.Notes)
	if err := h.affiliate.AdminUpdatePayoutStatus(r.Context(), id, status, notes); err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.payout.update", id, fmt.Sprintf("status=%s notes=%s", status, notes))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *backofficeHandlers) revealAffiliatePartnerBank(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := h.affiliate.AdminRevealPartnerBank(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.partner.reveal_bank", id, "bank="+res.BankName)
	writeJSON(w, http.StatusOK, res)
}

func (h *backofficeHandlers) revealAffiliatePayoutBank(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := h.affiliate.AdminRevealPayoutBank(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.payout.reveal_bank", id, "bank="+res.BankName)
	writeJSON(w, http.StatusOK, res)
}
