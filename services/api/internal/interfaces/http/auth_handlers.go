package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	appidentity "PROVIO/api/internal/application/identity"
	"PROVIO/api/internal/ports/repositories"
)

const (
	maxJSONBody             = 4 << 10 // 4 KiB is ample for credentials
	maxMemberRequestBody    = 64 << 10
	TrustedDeviceCookieName = "PROVIO_device_trust"
	trustedDeviceCookiePath = "/api/v1/auth"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type authHandlers struct {
	svc              *appidentity.Service
	audit            repositories.AuditRepository
	secureCookie     bool
	loginPairLimiter *TokenBucketLimiter // per-(clientIP + emailHash) throttle
	loginAcctLimiter *TokenBucketLimiter // per-emailHash distributed credential-stuffing throttle
	securityGuard    *LoginSecurityGuard // optional CAPTCHA + progressive wrong-password cooldown guard
	logger           *slog.Logger
}

// loginClock is the time the login throttles see. Tests freeze it so the
// token buckets do not refill while password hashing takes its time.
var loginClock = time.Now

func hashLoginIdentifier(email string) string {
	norm := strings.ToLower(strings.TrimSpace(email))
	sum := sha256.Sum256([]byte("PROVIO-login-throttle|" + norm))
	return hex.EncodeToString(sum[:12])
}

type loginRequest struct {
	Email         string `json:"email"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	MerchantID    string `json:"merchant_id"`
	CaptchaToken  string `json:"captcha_token"`
	CaptchaAnswer []int  `json:"captcha_answer"`
}

func readTrustedDeviceCookie(r *http.Request) string {
	c, err := r.Cookie(TrustedDeviceCookieName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}

func (h *authHandlers) setTrustedDeviceCookie(w http.ResponseWriter, rawToken string, expires time.Time) {
	if strings.TrimSpace(rawToken) == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     TrustedDeviceCookieName,
		Value:    rawToken,
		Path:     trustedDeviceCookiePath,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
}

// login issues a session when the device is already trusted, or triggers a 6-digit
// Email OTP challenge when logging in from a new/different device.
func (h *authHandlers) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	identifier := strings.TrimSpace(req.Email)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Username)
	}
	if identifier == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "email/username and password are required")
		return
	}
	// merchant_id is optional: without it the user's default merchant is used.
	if req.MerchantID != "" && !uuidPattern.MatchString(req.MerchantID) {
		writeError(w, http.StatusBadRequest, "validation_error", "merchant_id must be a UUID")
		return
	}

	now := loginClock()
	if h.securityGuard != nil {
		now = h.securityGuard.Now()
	}
	clientIP := ClientIPFromRequest(r)
	emailHash := hashLoginIdentifier(identifier)

	// 1. Progressive wrong-password cooldown check (before touching token buckets or PBKDF2)
	if h.securityGuard != nil {
		if cooldownSec, attempts := h.securityGuard.ActiveCooldown(identifier, now); cooldownSec > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(cooldownSec))
			writeErrorDetails(w, http.StatusTooManyRequests, "login_cooldown",
				fmt.Sprintf("Terlalu banyak percobaan kata sandi salah (%dx). Silakan tunggu %d detik sebelum mencoba lagi.", attempts, cooldownSec),
				map[string]any{
					"retry_after_seconds": cooldownSec,
					"captcha_required":    true,
					"failed_attempts":     attempts,
				},
			)
			return
		}
		if h.securityGuard.RequiresLoginCaptcha(identifier, clientIP, now) {
			if !h.verifyRequestCaptcha(w, clientIP, req.CaptchaToken, req.CaptchaAnswer, now) {
				return
			}
		}
	}

	if h.loginPairLimiter != nil && !h.loginPairLimiter.Allow(clientIP+"|"+emailHash, now) {
		uid, mid := h.svc.AuditLookupByEmail(r.Context(), identifier, req.MerchantID)
		recordSecurityAudit(r, h.audit, h.logger, mid, uid, "LOGIN_FAILED", uid, map[string]any{
			"method": "PASSWORD", "reason": "rate_limited_pair", "email_hash": emailHash, "status": http.StatusTooManyRequests,
		})
		w.Header().Set("Retry-After", "5")
		writeErrorDetails(w, http.StatusTooManyRequests, "rate_limited",
			"Terlalu banyak percobaan login dari alamat ini untuk akun tersebut. Silakan coba beberapa saat lagi.",
			map[string]any{"retry_after_seconds": 5},
		)
		return
	}
	if h.loginAcctLimiter != nil && !h.loginAcctLimiter.Allow(emailHash, now) {
		uid, mid := h.svc.AuditLookupByEmail(r.Context(), identifier, req.MerchantID)
		recordSecurityAudit(r, h.audit, h.logger, mid, uid, "LOGIN_FAILED", uid, map[string]any{
			"method": "PASSWORD", "reason": "rate_limited_account", "email_hash": emailHash, "status": http.StatusTooManyRequests,
		})
		w.Header().Set("Retry-After", "10")
		writeErrorDetails(w, http.StatusTooManyRequests, "rate_limited",
			"Akun ini sedang menerima terlalu banyak percobaan login. Silakan tunggu sebentar lalu coba lagi.",
			map[string]any{"retry_after_seconds": 10},
		)
		return
	}

	res, err := h.svc.LoginWithDeviceCheck(r.Context(), appidentity.LoginDeviceInput{
		Identifier:     identifier,
		Password:       req.Password,
		MerchantID:     req.MerchantID,
		RawDeviceToken: readTrustedDeviceCookie(r),
		UserAgent:      r.UserAgent(),
		ClientIP:       clientIP,
	})
	switch {
	case errors.Is(err, appidentity.ErrAccountNotAllowed):
		uid, mid := h.svc.AuditLookupByEmail(r.Context(), identifier, req.MerchantID)
		recordSecurityAudit(r, h.audit, h.logger, mid, uid, "LOGIN_FAILED", uid, map[string]any{
			"method": "PASSWORD", "reason": "account_not_allowed", "email_hash": emailHash, "status": http.StatusForbidden,
		})
		writeError(w, http.StatusForbidden, "account_not_allowed",
			"Akses ditolak. Saat ini hanya akun utama dan email yang telah menerima undangan resmi yang dapat masuk ke PROViO.")
		return
	case errors.Is(err, appidentity.ErrInvalidCredentials):
		uid, mid := h.svc.AuditLookupByEmail(r.Context(), identifier, req.MerchantID)
		recordSecurityAudit(r, h.audit, h.logger, mid, uid, "LOGIN_FAILED", uid, map[string]any{
			"method": "PASSWORD", "reason": "invalid_credentials", "email_hash": emailHash, "status": http.StatusUnauthorized,
		})
		if h.securityGuard != nil {
			needCaptcha, attempts, cooldownSec := h.securityGuard.RecordLoginFailure(identifier, clientIP, now)
			if cooldownSec > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(cooldownSec))
				writeErrorDetails(w, http.StatusTooManyRequests, "login_cooldown",
					fmt.Sprintf("Kata sandi salah %dx berturut-turut. Demi keamanan akun, login ditahan sementara selama %d detik.", attempts, cooldownSec),
					map[string]any{
						"retry_after_seconds": cooldownSec,
						"captcha_required":    true,
						"failed_attempts":     attempts,
					},
				)
				return
			}
			writeErrorDetails(w, http.StatusUnauthorized, "invalid_credentials",
				"Email/username atau kata sandi salah.",
				map[string]any{
					"captcha_required": needCaptcha,
					"failed_attempts":  attempts,
				},
			)
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email/username or password is incorrect")
		return
	case errors.Is(err, appidentity.ErrNoMembership):
		uid, mid := h.svc.AuditLookupByEmail(r.Context(), identifier, req.MerchantID)
		recordSecurityAudit(r, h.audit, h.logger, mid, uid, "LOGIN_FAILED", uid, map[string]any{
			"method": "PASSWORD", "reason": "no_membership", "email_hash": emailHash, "requested_merchant_id": req.MerchantID, "status": http.StatusForbidden,
		})
		writeError(w, http.StatusForbidden, "no_membership", "account has no access to this merchant")
		return
	case errors.Is(err, appidentity.ErrOTPDeliveryFail):
		h.logger.Error("login otp email delivery failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "otp_delivery_failed",
			"Gagal mengirim kode OTP ke email akun Anda. Pastikan koneksi internet aktif lalu coba lagi.")
		return
	case err != nil:
		h.logger.Error("login failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}

	if h.securityGuard != nil {
		h.securityGuard.ResetLogin(identifier, clientIP)
	}

	if res.OTPRequired {
		recordSecurityAudit(r, h.audit, h.logger, res.ResolvedMerchant, res.AuthenticatedUser, "LOGIN_OTP_CHALLENGE_SENT", res.AuthenticatedUser, map[string]any{
			"method": "PASSWORD_NEW_DEVICE", "device_label": res.DeviceLabel, "masked_email": res.MaskedEmail, "status": http.StatusAccepted,
		})
		writeJSON(w, http.StatusAccepted, map[string]any{
			"otp_required":         true,
			"challenge_id":         res.ChallengeID,
			"masked_email":         res.MaskedEmail,
			"device_label":         res.DeviceLabel,
			"expires_in_seconds":   res.ExpiresInSeconds,
			"resend_after_seconds": res.ResendAfterSec,
		})
		return
	}

	recordSecurityAudit(r, h.audit, h.logger, res.ResolvedMerchant, res.AuthenticatedUser, "LOGIN_SUCCESS", res.AuthenticatedUser, map[string]any{
		"method": "PASSWORD", "trusted_device": res.RawDeviceToken != "", "email_hash": emailHash, "status": http.StatusOK,
	})
	if res.RawDeviceToken != "" {
		h.setTrustedDeviceCookie(w, res.RawDeviceToken, res.DeviceExpiresAt)
	}
	h.setSessionCookie(w, res.SessionToken, res.SessionExpiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"otp_required": false,
		"expires_at":   res.SessionExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h *authHandlers) verifyLoginOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChallengeID string `json:"challenge_id"`
		OTPCode     string `json:"otp_code"`
		TrustDevice *bool  `json:"trust_device"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !uuidPattern.MatchString(strings.TrimSpace(req.ChallengeID)) {
		writeError(w, http.StatusBadRequest, "validation_error", "challenge_id tidak valid")
		return
	}
	trustDevice := true
	if req.TrustDevice != nil {
		trustDevice = *req.TrustDevice
	}
	res, err := h.svc.VerifyLoginOTP(r.Context(), appidentity.VerifyOTPInput{
		ChallengeID:            req.ChallengeID,
		OTPCode:                req.OTPCode,
		ExistingRawDeviceToken: readTrustedDeviceCookie(r),
		TrustDevice:            trustDevice,
		UserAgent:              r.UserAgent(),
		ClientIP:               ClientIPFromRequest(r),
	})
	switch {
	case errors.Is(err, appidentity.ErrInvalidOTP):
		recordSecurityAudit(r, h.audit, h.logger, "", "", "LOGIN_OTP_FAILED", req.ChallengeID, map[string]any{
			"reason": "invalid_otp", "status": http.StatusUnauthorized,
		})
		writeError(w, http.StatusUnauthorized, "invalid_otp", "Kode OTP salah. Periksa kembali 6 digit kode di email Anda.")
		return
	case errors.Is(err, appidentity.ErrOTPExpired):
		recordSecurityAudit(r, h.audit, h.logger, "", "", "LOGIN_OTP_FAILED", req.ChallengeID, map[string]any{
			"reason": "expired_or_locked", "status": http.StatusGone,
		})
		writeError(w, http.StatusGone, "otp_expired", "Kode OTP telah kedaluwarsa atau melebihi batas percobaan. Silakan masuk ulang.")
		return
	case err != nil:
		h.logger.Error("verify login otp failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}

	if res.RawDeviceToken != "" {
		h.setTrustedDeviceCookie(w, res.RawDeviceToken, res.DeviceExpiresAt)
	}
	h.setSessionCookie(w, res.SessionToken, res.SessionExpiresAt)
	recordSecurityAudit(r, h.audit, h.logger, res.ResolvedMerchant, res.AuthenticatedUser, "LOGIN_SUCCESS", res.AuthenticatedUser, map[string]any{
		"method": "PASSWORD_OTP_VERIFIED", "device_trusted": res.RawDeviceToken != "", "status": http.StatusOK,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"expires_at": res.SessionExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h *authHandlers) resendLoginOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChallengeID string `json:"challenge_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !uuidPattern.MatchString(strings.TrimSpace(req.ChallengeID)) {
		writeError(w, http.StatusBadRequest, "validation_error", "challenge_id tidak valid")
		return
	}
	res, err := h.svc.ResendLoginOTP(r.Context(), req.ChallengeID, ClientIPFromRequest(r))
	switch {
	case errors.Is(err, appidentity.ErrOTPCooldown):
		writeError(w, http.StatusTooManyRequests, "otp_cooldown", "Tunggu sebentar sebelum meminta pengiriman ulang kode OTP.")
	case errors.Is(err, appidentity.ErrOTPMaxResends):
		writeError(w, http.StatusTooManyRequests, "otp_max_resends", "Batas pengiriman ulang OTP tercapai. Silakan masuk ulang.")
	case errors.Is(err, appidentity.ErrOTPExpired):
		writeError(w, http.StatusGone, "otp_expired", "Sesi verifikasi OTP telah berakhir. Silakan masuk ulang.")
	case errors.Is(err, appidentity.ErrOTPDeliveryFail):
		h.logger.Error("resend login otp email failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "otp_delivery_failed", "Gagal mengirim ulang kode OTP ke email.")
	case err != nil:
		h.logger.Error("resend login otp failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	default:
		recordSecurityAudit(r, h.audit, h.logger, res.ResolvedMerchant, res.AuthenticatedUser, "LOGIN_OTP_RESENT", res.AuthenticatedUser, map[string]any{
			"masked_email": res.MaskedEmail, "status": http.StatusOK,
		})
		writeJSON(w, http.StatusOK, map[string]any{
			"challenge_id":         res.ChallengeID,
			"masked_email":         res.MaskedEmail,
			"expires_in_seconds":   res.ExpiresInSeconds,
			"resend_after_seconds": res.ResendAfterSec,
		})
	}
}

func (h *authHandlers) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil {
		if err := h.svc.Logout(r.Context(), c.Value); err != nil {
			h.logger.Error("logout failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

// me returns the current principal and the merchants the user can switch to.
func (h *authHandlers) me(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	perms := make([]string, 0, len(p.Permissions()))
	for _, perm := range p.Permissions() {
		perms = append(perms, string(perm))
	}
	access, err := h.svc.Memberships(r.Context(), p.UserID)
	if err != nil {
		h.logger.Error("list memberships failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}
	sellerName := ""
	merchants := make([]map[string]string, 0, len(access))
	sellers := make([]map[string]string, 0, len(access))
	for _, a := range access {
		merchants = append(merchants, map[string]string{"merchant_id": a.MerchantID, "name": a.MerchantName})
		sellers = append(sellers, map[string]string{"seller_id": a.MerchantID, "name": a.MerchantName})
		if a.MerchantID == p.MerchantID {
			sellerName = a.MerchantName
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":             p.UserID,
		"email":               h.svc.UserEmail(r.Context(), p.UserID),
		"username":            h.svc.UserUsername(r.Context(), p.UserID),
		"has_password":        h.svc.UserHasPassword(r.Context(), p.UserID),
		"role_code":           p.RoleCode(),
		"role_name":           p.RoleName(),
		"is_owner":            p.IsOwner(),
		"store_access_scope":  string(p.StoreScope()),
		"allowed_store_codes": p.AllowedStoreCodes(),
		"allowed_modules":     p.AllowedModules(),
		"denied_features":     p.DeniedFeatures(),
		"seller_id":           p.MerchantID,
		"seller_name":         sellerName,
		"sellers":             sellers,
		"merchant_id":         p.MerchantID,
		"merchant_name":       sellerName,
		"merchants":           merchants,
		"permissions":         perms,
	})
}

func (h *authHandlers) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeJSONLimit(w, r, dst, maxJSONBody)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeErrorDetails(w http.ResponseWriter, status int, code, message string, extra map[string]any) {
	errObj := map[string]any{
		"code":    code,
		"message": message,
	}
	for k, v := range extra {
		errObj[k] = v
	}
	writeJSON(w, status, map[string]any{"error": errObj})
}
