package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/affiliate"
)

// AffiliateCookieName carries the separate affiliate partner session.
// It is scoped to /api/v1/affiliate so it is never sent to merchant or backoffice endpoints.
const AffiliateCookieName = "provio_affiliate_session"

const affiliateCookiePath = "/api/v1/affiliate"

type affiliatePartnerKey struct{}

type affiliateHandlers struct {
	m            *affiliate.Module
	acct         *affiliate.Accounts
	secureCookie bool
	acctLimiter  *TokenBucketLimiter
	logger       *slog.Logger
}

func affiliatePartnerFrom(ctx context.Context) affiliate.Partner {
	p, _ := ctx.Value(affiliatePartnerKey{}).(affiliate.Partner)
	return p
}

func (h *affiliateHandlers) auth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(AffiliateCookieName)
		if err != nil || strings.TrimSpace(c.Value) == "" {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Sesi affiliate berakhir. Silakan login kembali.")
			return
		}
		p, err := h.acct.Authenticate(r.Context(), c.Value)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Sesi affiliate berakhir. Silakan login kembali.")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), affiliatePartnerKey{}, p)))
	})
}

func (h *affiliateHandlers) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     AffiliateCookieName,
		Value:    value,
		Path:     affiliateCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *affiliateHandlers) fail(w http.ResponseWriter, err error) {
	var ve *affiliate.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", ve.Msg)
	case errors.Is(err, affiliate.ErrDuplicateEmail):
		writeError(w, http.StatusConflict, "email_exists", err.Error())
	case errors.Is(err, affiliate.ErrInvalidCreds):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email atau password salah.")
	case errors.Is(err, affiliate.ErrAccountBlocked):
		writeError(w, http.StatusForbidden, "account_blocked", "Akun affiliate Anda sedang dinonaktifkan.")
	case errors.Is(err, affiliate.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Sesi affiliate berakhir. Silakan login kembali.")
	default:
		h.logger.Error("affiliate request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan pada server.")
	}
}

func (h *affiliateHandlers) register(w http.ResponseWriter, r *http.Request) {
	var in affiliate.RegisterInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Format data tidak valid.")
		return
	}
	p, tok, err := h.acct.Register(r.Context(), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.setCookie(w, tok, int(affiliate.SessionTTL/time.Second))
	writeJSON(w, http.StatusCreated, map[string]any{"partner": p})
}

func (h *affiliateHandlers) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Format data tidak valid.")
		return
	}
	if h.acctLimiter != nil {
		key := strings.ToLower(strings.TrimSpace(in.Email))
		sum := sha256.Sum256([]byte("aff:" + key))
		if !h.acctLimiter.Allow(hex.EncodeToString(sum[:]), time.Now()) {
			writeError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak percobaan login untuk email ini. Coba lagi sebentar.")
			return
		}
	}
	p, tok, err := h.acct.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.setCookie(w, tok, int(affiliate.SessionTTL/time.Second))
	writeJSON(w, http.StatusOK, map[string]any{"partner": p})
}

func (h *affiliateHandlers) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(AffiliateCookieName); err == nil {
		h.acct.Logout(r.Context(), c.Value)
	}
	h.setCookie(w, "", -1)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *affiliateHandlers) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.acct.RequestPasswordReset(r.Context(), req.Email, ClientIPFromRequest(r)); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Jika email terdaftar sebagai akun affiliate aktif, tautan reset password telah dikirim ke email tersebut.",
	})
}

func (h *affiliateHandlers) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.acct.ResetPasswordWithToken(r.Context(), req.Token, req.NewPassword); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Password berhasil diperbarui. Silakan masuk dengan password baru Anda.",
	})
}

func (h *affiliateHandlers) me(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"partner": p, "min_payout_amount": affiliate.MinPayoutAmount})
}

func (h *affiliateHandlers) updateProfile(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	var in affiliate.ProfileInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Format data tidak valid.")
		return
	}
	updated, err := h.acct.UpdateProfile(r.Context(), p.ID, in)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"partner": updated})
}

func (h *affiliateHandlers) changePassword(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	var in struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Format data tidak valid.")
		return
	}
	var keepTok string
	if c, err := r.Cookie(AffiliateCookieName); err == nil {
		keepTok = c.Value
	}
	if err := h.acct.ChangePassword(r.Context(), p.ID, keepTok, in.CurrentPassword, in.NewPassword); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *affiliateHandlers) dashboard(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	days := 14
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && (n == 7 || n == 14 || n == 30) {
			days = n
		}
	}
	stats, err := h.m.Dashboard(r.Context(), p.ID, days)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"partner":           p,
		"stats":             stats,
		"days":              days,
		"min_payout_amount": affiliate.MinPayoutAmount,
	})
}

func parseAffiliateLimit(r *http.Request) int {
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			return n
		}
	}
	return 100
}

func (h *affiliateHandlers) listReferrals(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	items, err := h.m.ListReferrals(r.Context(), p.ID, parseAffiliateLimit(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *affiliateHandlers) listCommissions(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	items, err := h.m.ListCommissions(r.Context(), p.ID, parseAffiliateLimit(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *affiliateHandlers) listPayouts(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	items, err := h.m.ListPayouts(r.Context(), p.ID, parseAffiliateLimit(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items, "min_payout_amount": affiliate.MinPayoutAmount})
}

func (h *affiliateHandlers) requestPayout(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	var in struct {
		Amount          int64  `json:"amount"`
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Format data tidak valid.")
		return
	}
	out, err := h.m.RequestPayout(r.Context(), p.ID, in.Amount, in.CurrentPassword)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"payout": out})
}

func (h *affiliateHandlers) revealPayoutBank(w http.ResponseWriter, r *http.Request) {
	p := affiliatePartnerFrom(r.Context())
	id := strings.TrimSpace(r.PathValue("id"))
	res, err := h.m.RevealPayoutBank(r.Context(), p.ID, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *affiliateHandlers) recordClick(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReferralCode string `json:"referral_code"`
		LandingPath  string `json:"landing_path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Format data tidak valid.")
		return
	}
	ip := ExtractClientIP(r, nil)
	sum := sha256.Sum256([]byte(ip))
	if err := h.m.RecordClick(r.Context(), in.ReferralCode, hex.EncodeToString(sum[:]), r.UserAgent(), in.LandingPath); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func registerAffiliateRoutes(mux *http.ServeMux, h *affiliateHandlers, ipLimiter *TokenBucketLimiter) {
	mux.Handle("POST /api/v1/affiliate/click", RateLimit(ipLimiter)(http.HandlerFunc(h.recordClick)))
	mux.Handle("POST /api/v1/affiliate/auth/register", RateLimit(ipLimiter)(http.HandlerFunc(h.register)))
	mux.Handle("POST /api/v1/affiliate/auth/login", RateLimit(ipLimiter)(http.HandlerFunc(h.login)))
	mux.Handle("POST /api/v1/affiliate/auth/forgot-password", RateLimit(ipLimiter)(http.HandlerFunc(h.forgotPassword)))
	mux.Handle("POST /api/v1/affiliate/auth/reset-password", RateLimit(ipLimiter)(http.HandlerFunc(h.resetPassword)))
	mux.HandleFunc("POST /api/v1/affiliate/auth/logout", h.logout)

	mux.Handle("GET /api/v1/affiliate/me", h.auth(h.me))
	mux.Handle("PUT /api/v1/affiliate/profile", h.auth(h.updateProfile))
	mux.Handle("PUT /api/v1/affiliate/password", h.auth(h.changePassword))
	mux.Handle("GET /api/v1/affiliate/dashboard", h.auth(h.dashboard))
	mux.Handle("GET /api/v1/affiliate/referrals", h.auth(h.listReferrals))
	mux.Handle("GET /api/v1/affiliate/commissions", h.auth(h.listCommissions))
	mux.Handle("GET /api/v1/affiliate/payouts", h.auth(h.listPayouts))
	mux.Handle("POST /api/v1/affiliate/payouts", h.auth(h.requestPayout))
	mux.Handle("POST /api/v1/affiliate/payouts/{id}/reveal-bank", h.auth(h.revealPayoutBank))
}
