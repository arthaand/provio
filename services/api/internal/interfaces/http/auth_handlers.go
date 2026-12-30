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
	dom "PROVIO/api/internal/domain/identity"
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

	now := time.Now()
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

func (h *authHandlers) sellerMembers(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	items, err := h.svc.MerchantMembers(r.Context(), p.MerchantID)
	if err != nil {
		h.logger.Error("list merchant members failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}
	// Non-Owner members only receive their own membership record (no tenant member enumeration).
	if !p.Can(dom.PermMerchantManage) {
		own := make([]repositories.MerchantMember, 0, 1)
		for _, m := range items {
			if m.UserID == p.UserID {
				own = append(own, m)
				break
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": own})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *authHandlers) addSellerMember(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	var req struct {
		Email             string   `json:"email"`
		RoleCode          string   `json:"role_code"`
		StoreAccessScope  string   `json:"store_access_scope"`
		AllowedStoreCodes []string `json:"allowed_store_codes"`
		AllowedModules    []string `json:"allowed_modules"`
		DeniedFeatures    []string `json:"denied_features"`
	}
	if !decodeJSONLimit(w, r, &req, maxMemberRequestBody) {
		return
	}
	member, err := h.svc.InviteMerchantMember(r.Context(), appidentity.InviteMemberRequest{
		MerchantID:        p.MerchantID,
		ActorUserID:       p.UserID,
		Email:             req.Email,
		RoleCode:          req.RoleCode,
		StoreAccessScope:  req.StoreAccessScope,
		AllowedStoreCodes: req.AllowedStoreCodes,
		AllowedModules:    req.AllowedModules,
		DeniedFeatures:    req.DeniedFeatures,
	})
	switch {
	case errors.Is(err, repositories.ErrAlreadyMember):
		writeError(w, http.StatusConflict, "already_member", "Email ini sudah terdaftar sebagai anggota aktif pada Seller ini")
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, appidentity.ErrInvitationDeliveryFail):
		h.logger.Error("invite member email delivery failed", "merchant_id", p.MerchantID, "email", req.Email, "err", err)
		writeError(w, http.StatusServiceUnavailable, "invitation_delivery_failed",
			"Gagal mengirim email tautan verifikasi ke alamat tersebut. Periksa koneksi/konfigurasi SMTP lalu coba lagi.")
	case err != nil:
		h.logger.Error("invite merchant member failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal mengundang anggota")
	default:
		writeJSON(w, http.StatusCreated, member)
	}
}

func (h *authHandlers) resendSellerMemberInvite(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	memberID := strings.TrimSpace(r.PathValue("memberId"))
	if !uuidPattern.MatchString(memberID) {
		writeError(w, http.StatusBadRequest, "validation_error", "memberId harus berupa UUID")
		return
	}
	member, err := h.svc.ResendMemberInvitation(r.Context(), p.MerchantID, memberID, p.UserID)
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "Anggota tidak ditemukan pada Seller ini")
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, appidentity.ErrInvitationDeliveryFail):
		h.logger.Error("resend member invite email failed", "merchant_id", p.MerchantID, "member_id", memberID, "err", err)
		writeError(w, http.StatusServiceUnavailable, "invitation_delivery_failed",
			"Gagal mengirim ulang email tautan verifikasi. Periksa koneksi SMTP lalu coba lagi.")
	case err != nil:
		h.logger.Error("resend member invitation failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal mengirim ulang undangan")
	default:
		writeJSON(w, http.StatusOK, member)
	}
}

func (h *authHandlers) inspectInvitation(w http.ResponseWriter, r *http.Request) {
	rawToken := strings.TrimSpace(r.URL.Query().Get("token"))
	if rawToken == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "token undangan wajib disertakan")
		return
	}
	detail, err := h.svc.InspectInvitation(r.Context(), rawToken)
	switch {
	case errors.Is(err, repositories.ErrInvitationInvalid):
		writeError(w, http.StatusGone, "invitation_invalid",
			"Tautan undangan tidak valid, sudah pernah diverifikasi, atau telah kedaluwarsa.")
	case err != nil:
		h.logger.Error("inspect invitation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memeriksa tautan undangan")
	default:
		writeJSON(w, http.StatusOK, detail)
	}
}

func (h *authHandlers) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := h.svc.AcceptInvitation(r.Context(), appidentity.AcceptInvitationRequest{
		RawToken:               req.Token,
		Username:               req.Username,
		Password:               req.Password,
		ExistingRawDeviceToken: readTrustedDeviceCookie(r),
		UserAgent:              r.UserAgent(),
		ClientIP:               ClientIPFromRequest(r),
	})
	switch {
	case errors.Is(err, repositories.ErrInvitationInvalid):
		writeError(w, http.StatusGone, "invitation_invalid",
			"Tautan undangan tidak valid, sudah pernah diverifikasi, atau telah kedaluwarsa.")
	case errors.Is(err, appidentity.ErrPasswordRequired):
		writeError(w, http.StatusBadRequest, "password_required", err.Error())
	case errors.Is(err, dom.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password", "Kata sandi minimal 12 karakter.")
	case errors.Is(err, repositories.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username_taken", "Username tersebut sudah digunakan oleh akun lain.")
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case err != nil:
		h.logger.Error("accept invitation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal mengaktifkan undangan akun")
	default:
		if res.RawDeviceToken != "" {
			h.setTrustedDeviceCookie(w, res.RawDeviceToken, res.DeviceExpiresAt)
		}
		h.setSessionCookie(w, res.SessionToken, res.SessionExpiresAt)
		recordSecurityAudit(r, h.audit, h.logger, res.MerchantID, res.UserID, "LOGIN_SUCCESS", res.UserID, map[string]any{
			"method": "INVITATION_VERIFIED", "role_code": res.RoleCode, "allowed_modules": res.AllowedModules, "status": http.StatusOK,
		})
		writeJSON(w, http.StatusOK, map[string]any{
			"user_id":         res.UserID,
			"email":           res.Email,
			"seller_id":       res.MerchantID,
			"seller_name":     res.MerchantName,
			"role_code":       res.RoleCode,
			"role_name":       res.RoleName,
			"allowed_modules": res.AllowedModules,
			"expires_at":      res.SessionExpiresAt.UTC().Format(time.RFC3339),
		})
	}
}

func (h *authHandlers) updateSellerMember(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	memberID := strings.TrimSpace(r.PathValue("memberId"))
	if !uuidPattern.MatchString(memberID) {
		writeError(w, http.StatusBadRequest, "validation_error", "memberId harus berupa UUID")
		return
	}
	var req struct {
		RoleCode          string   `json:"role_code"`
		StoreAccessScope  string   `json:"store_access_scope"`
		AllowedStoreCodes []string `json:"allowed_store_codes"`
		AllowedModules    []string `json:"allowed_modules"`
		DeniedFeatures    []string `json:"denied_features"` // omitted keeps the current switches
		Status            string   `json:"status"`
	}
	if !decodeJSONLimit(w, r, &req, maxMemberRequestBody) {
		return
	}
	member, err := h.svc.UpdateMerchantMember(r.Context(), repositories.UpdateMemberInput{
		MerchantID:        p.MerchantID,
		ActorUserID:       p.UserID,
		TargetUserID:      memberID,
		RoleCode:          req.RoleCode,
		StoreAccessScope:  req.StoreAccessScope,
		AllowedStoreCodes: req.AllowedStoreCodes,
		AllowedModules:    req.AllowedModules,
		DeniedFeatures:    req.DeniedFeatures,
		Status:            req.Status,
	})
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "Anggota tidak ditemukan pada Seller ini")
	case errors.Is(err, repositories.ErrLastOwner):
		writeError(w, http.StatusConflict, "last_owner", "Tidak dapat menurunkan role Owner terakhir pada Seller ini")
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case err != nil:
		h.logger.Error("update merchant member failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memperbarui hak akses anggota")
	default:
		writeJSON(w, http.StatusOK, member)
	}
}

func (h *authHandlers) revokeSellerMember(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	memberID := strings.TrimSpace(r.PathValue("memberId"))
	if !uuidPattern.MatchString(memberID) {
		writeError(w, http.StatusBadRequest, "validation_error", "memberId harus berupa UUID")
		return
	}
	err := h.svc.RevokeMerchantMember(r.Context(), p.MerchantID, memberID, p.UserID)
	switch {
	case errors.Is(err, repositories.ErrSelfRevoke):
		writeError(w, http.StatusConflict, "cannot_revoke_self", "Anda tidak dapat mencabut akses akun Anda sendiri")
	case errors.Is(err, repositories.ErrLastOwner):
		writeError(w, http.StatusConflict, "last_owner", "Seller wajib memiliki minimal satu Owner aktif")
	case errors.Is(err, repositories.ErrNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "Anggota tidak ditemukan pada Seller ini")
	case err != nil:
		h.logger.Error("revoke merchant member failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal mencabut akses anggota")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"status": "revoked", "user_id": memberID})
	}
}

func (h *authHandlers) listAccessReviews(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	summary, err := h.svc.AccessReviewSummary(r.Context(), p.MerchantID)
	if err != nil {
		h.logger.Error("list access reviews failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *authHandlers) recordAccessReview(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	var req struct {
		Notes        string `json:"notes"`
		RevokedCount int    `json:"revoked_count"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	rec, err := h.svc.CompleteQuarterlyAccessReview(r.Context(), p.MerchantID, p.UserID, req.Notes, req.RevokedCount)
	if err != nil {
		h.logger.Error("record quarterly access review failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal menyimpan attestasi review akses triwulanan")
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

type switchMerchantRequest struct {
	SellerID   string `json:"seller_id"`
	MerchantID string `json:"merchant_id"`
}

// switchMerchant replaces the session with one for another seller organization
// of the same user; the old session is revoked.
func (h *authHandlers) switchMerchant(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	var req switchMerchantRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	targetID := req.SellerID
	if targetID == "" {
		targetID = req.MerchantID
	}
	if !uuidPattern.MatchString(targetID) {
		writeError(w, http.StatusBadRequest, "validation_error", "seller_id must be a UUID")
		return
	}
	prevPrincipal, prevErr := h.svc.Authenticate(r.Context(), c.Value)
	token, expires, err := h.svc.SwitchMerchant(r.Context(), c.Value, targetID)
	switch {
	case errors.Is(err, appidentity.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	case errors.Is(err, appidentity.ErrNoMembership):
		if prevErr == nil {
			recordSecurityAudit(r, h.audit, h.logger, prevPrincipal.MerchantID, prevPrincipal.UserID, "SELLER_SWITCH_DENIED", targetID, map[string]any{
				"from_seller_id": prevPrincipal.MerchantID, "attempted_seller_id": targetID, "status": http.StatusForbidden,
			})
		}
		writeError(w, http.StatusForbidden, "no_membership", "account has no access to this merchant")
		return
	case err != nil:
		h.logger.Error("switch merchant failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}
	if prevErr == nil {
		recordSecurityAudit(r, h.audit, h.logger, targetID, prevPrincipal.UserID, "SELLER_SWITCHED", targetID, map[string]any{
			"from_seller_id": prevPrincipal.MerchantID, "to_seller_id": targetID, "status": http.StatusOK,
		})
	}
	h.setSessionCookie(w, token, expires)
	writeJSON(w, http.StatusOK, map[string]any{"seller_id": targetID, "merchant_id": targetID, "expires_at": expires.UTC().Format(time.RFC3339)})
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
