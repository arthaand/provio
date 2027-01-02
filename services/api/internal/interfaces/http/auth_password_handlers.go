package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	appidentity "PROVIO/api/internal/application/identity"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/ports/repositories"
)

// serveCaptcha handles GET /api/v1/auth/captcha (3x3 visual challenge modeled on Loopa Seller).
func (h *authHandlers) serveCaptcha(w http.ResponseWriter, r *http.Request) {
	guard := h.securityGuard
	var svc *AuthCaptchaService
	now := time.Now()
	if guard != nil {
		svc = guard.Captcha
		now = guard.Now()
	}
	if svc == nil {
		svc = NewAuthCaptchaService()
	}
	ch, err := svc.Issue(ClientIPFromRequest(r), now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "captcha_error", "Gagal membuat tantangan CAPTCHA")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, ch)
}

func (h *authHandlers) verifyRequestCaptcha(w http.ResponseWriter, clientIP, token string, answer []int, now time.Time) bool {
	if h.securityGuard == nil || h.securityGuard.Captcha == nil {
		return true
	}
	if strings.TrimSpace(token) == "" {
		writeErrorDetails(w, http.StatusBadRequest, "captcha_required",
			"Silakan selesaikan verifikasi keamanan (CAPTCHA) terlebih dahulu.",
			map[string]any{"field": "captcha", "captcha_required": true},
		)
		return false
	}
	err := h.securityGuard.Captcha.Verify(token, answer, clientIP, now)
	if err == nil {
		return true
	}
	switch {
	case errors.Is(err, errCaptchaWrong):
		writeErrorDetails(w, http.StatusBadRequest, "captcha_wrong",
			"Pilihan gambar belum tepat, coba tantangan baru ya.",
			map[string]any{"field": "captcha", "captcha_required": true},
		)
	case errors.Is(err, errCaptchaTooFast):
		writeErrorDetails(w, http.StatusBadRequest, "captcha_too_fast",
			"Terlalu cepat! Pilih gambar dengan santai ya.",
			map[string]any{"field": "captcha", "captcha_required": true},
		)
	default:
		writeErrorDetails(w, http.StatusBadRequest, "captcha_expired",
			"Tantangan CAPTCHA kedaluwarsa, silakan coba tantangan baru.",
			map[string]any{"field": "captcha", "captcha_required": true},
		)
	}
	return false
}

// forgotPassword handles POST /api/v1/auth/password/forgot.
func (h *authHandlers) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email         string `json:"email"`
		CaptchaToken  string `json:"captcha_token"`
		CaptchaAnswer []int  `json:"captcha_answer"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || !strings.Contains(email, "@") {
		writeError(w, http.StatusBadRequest, "validation_error", "Masukkan alamat email akun yang valid.")
		return
	}

	now := time.Now()
	if h.securityGuard != nil {
		now = h.securityGuard.Now()
	}
	clientIP := ClientIPFromRequest(r)

	if h.securityGuard != nil && h.securityGuard.RequiresForgotCaptcha(clientIP, now) {
		if !h.verifyRequestCaptcha(w, clientIP, req.CaptchaToken, req.CaptchaAnswer, now) {
			return
		}
	}

	var nextNeedCaptcha bool
	if h.securityGuard != nil {
		nextNeedCaptcha = h.securityGuard.RecordForgotAttempt(clientIP, now)
	}

	res, err := h.svc.RequestPasswordReset(r.Context(), email, clientIP, r.UserAgent())
	var cdErr *appidentity.PasswordResetCooldownError
	switch {
	case errors.As(err, &cdErr):
		w.Header().Set("Retry-After", strconv.Itoa(cdErr.RetryAfterSec))
		writeErrorDetails(w, http.StatusTooManyRequests, "reset_cooldown",
			fmt.Sprintf("Tautan reset baru saja dikirim. Silakan tunggu %d detik sebelum meminta pengiriman ulang.", cdErr.RetryAfterSec),
			map[string]any{
				"retry_after_seconds": cdErr.RetryAfterSec,
				"captcha_required":    nextNeedCaptcha,
			},
		)
		return
	case errors.Is(err, appidentity.ErrAccountNotAllowed):
		uid, mid := h.svc.AuditLookupByEmail(r.Context(), email, "")
		recordSecurityAudit(r, h.audit, h.logger, mid, uid, "PASSWORD_RESET_DENIED", email, map[string]any{
			"reason": "account_not_allowed", "status": http.StatusForbidden,
		})
		writeErrorDetails(w, http.StatusForbidden, "account_not_allowed",
			"Akses ditolak. Saat ini hanya akun utama dan email yang telah menerima undangan resmi yang dapat memulihkan kata sandi di PROViO.",
			map[string]any{"captcha_required": nextNeedCaptcha},
		)
		return
	case errors.Is(err, appidentity.ErrResetNotConfigured), errors.Is(err, appidentity.ErrResetDeliveryFail):
		h.logger.Error("password reset email delivery failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "reset_delivery_failed",
			"Gagal mengirim email reset kata sandi. Pastikan konfigurasi SMTP dan koneksi internet aktif.")
		return
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "validation_error", "Masukkan alamat email akun yang valid.")
		return
	case err != nil:
		h.logger.Error("request password reset failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Permintaan reset kata sandi gagal diproses.")
		return
	}

	uid, mid := h.svc.AuditLookupByEmail(r.Context(), email, "")
	recordSecurityAudit(r, h.audit, h.logger, mid, uid, "PASSWORD_RESET_REQUESTED", uid, map[string]any{
		"masked_email": res.MaskedEmail, "status": http.StatusOK,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"sent":                 true,
		"masked_email":         res.MaskedEmail,
		"expires_in_seconds":   res.ExpiresInSeconds,
		"resend_after_seconds": res.ResendAfterSec,
		"captcha_required":     nextNeedCaptcha,
		"message":              "Tautan untuk mengatur ulang kata sandi telah dikirim ke email Anda (berlaku 15 menit).",
	})
}

// inspectPasswordReset handles GET /api/v1/auth/password/reset/inspect?token=...
func (h *authHandlers) inspectPasswordReset(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	res, err := h.svc.InspectPasswordResetToken(r.Context(), token)
	switch {
	case errors.Is(err, appidentity.ErrResetTokenInvalid):
		writeError(w, http.StatusGone, "reset_token_expired",
			"Tautan reset kata sandi ini sudah tidak berlaku atau sudah pernah dipakai. Silakan minta tautan baru.")
		return
	case errors.Is(err, appidentity.ErrResetNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "reset_not_configured", "Layanan pemulihan kata sandi belum dikonfigurasi.")
		return
	case err != nil:
		h.logger.Error("inspect password reset token failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Gagal memverifikasi tautan reset kata sandi.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, res)
}

// resetPassword handles POST /api/v1/auth/password/reset (encrypted payload).
func (h *authHandlers) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	consumed, err := h.svc.ConfirmPasswordReset(r.Context(), req.Token, req.NewPassword)
	switch {
	case errors.Is(err, appidentity.ErrResetTokenInvalid):
		writeError(w, http.StatusGone, "reset_token_expired",
			"Tautan reset kata sandi ini sudah tidak berlaku atau sudah pernah dipakai. Silakan minta tautan baru.")
		return
	case errors.Is(err, appidentity.ErrPasswordPolicy), errors.Is(err, dom.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password",
			"Kata sandi baru wajib minimal 12 karakter serta mengandung huruf besar, huruf kecil, dan angka.")
		return
	case errors.Is(err, appidentity.ErrResetNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "reset_not_configured", "Layanan pemulihan kata sandi belum dikonfigurasi.")
		return
	case err != nil:
		h.logger.Error("confirm password reset failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Gagal menyimpan kata sandi baru.")
		return
	}

	if h.securityGuard != nil {
		h.securityGuard.ResetLogin(consumed.Email, ClientIPFromRequest(r))
	}
	// Clear any active browser session cookie so the user signs in cleanly with the new password.
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
	_, mid := h.svc.AuditLookupByEmail(r.Context(), consumed.Email, "")
	recordSecurityAudit(r, h.audit, h.logger, mid, consumed.UserID, "PASSWORD_RESET_COMPLETED", consumed.UserID, map[string]any{
		"all_sessions_revoked": true, "status": http.StatusOK,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"reset":   true,
		"message": "Kata sandi berhasil diperbarui dan semua sesi lama telah dikeluarkan.",
	})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// changePassword sets a new password for the signed-in user; other sessions
// of the user are revoked.
func (h *authHandlers) changePassword(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	var req changePasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	actorPrincipal, actorErr := h.svc.Authenticate(r.Context(), c.Value)
	err = h.svc.ChangePassword(r.Context(), c.Value, req.CurrentPassword, req.NewPassword)
	switch {
	case err == nil:
		if actorErr == nil {
			recordSecurityAudit(r, h.audit, h.logger, actorPrincipal.MerchantID, actorPrincipal.UserID, "PASSWORD_CHANGED", actorPrincipal.UserID, map[string]any{
				"other_sessions_revoked": true, "status": http.StatusNoContent,
			})
		}
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, appidentity.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
	case errors.Is(err, appidentity.ErrWrongPassword):
		if actorErr == nil {
			recordSecurityAudit(r, h.audit, h.logger, actorPrincipal.MerchantID, actorPrincipal.UserID, "PASSWORD_CHANGE_FAILED", actorPrincipal.UserID, map[string]any{
				"reason": "wrong_password", "status": http.StatusBadRequest,
			})
		}
		writeError(w, http.StatusBadRequest, "wrong_password", "current password is incorrect")
	case errors.Is(err, dom.ErrWeakPassword):
		if actorErr == nil {
			recordSecurityAudit(r, h.audit, h.logger, actorPrincipal.MerchantID, actorPrincipal.UserID, "PASSWORD_CHANGE_FAILED", actorPrincipal.UserID, map[string]any{
				"reason": "weak_password", "status": http.StatusBadRequest,
			})
		}
		writeError(w, http.StatusBadRequest, "weak_password", "new password must be at least 12 characters")
	default:
		h.logger.Error("change password failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}
