package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	appidentity "sentrix/api/internal/application/identity"
	"sentrix/api/internal/ports/repositories"
)

const (
	oauthStateCookie = "sentrix_oauth_state"
	oauthCookiePath  = "/api/v1/auth/google"
)

type googleHandlers struct {
	login        *appidentity.GoogleLogin
	identity     *appidentity.Service
	audit        repositories.AuditRepository
	secureCookie bool
	logger       *slog.Logger
}

// providers tells the login page which sign-in methods are enabled.
func providersHandler(googleEnabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"password": true, "google": googleEnabled})
	}
}

// start redirects to Google. The state is also set in a SameSite=Lax cookie:
// Lax (not Strict) is required because Google's redirect back is a cross-site
// navigation, and the cookie must accompany it.
func (h *googleHandlers) start(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	authURL, state, err := h.login.Start(r.Context(), q.Get("merchant_id"), q.Get("next"))
	if err != nil {
		if errors.Is(err, appidentity.ErrOAuthState) {
			redirectLogin(w, r, "google_merchant")
			return
		}
		h.logger.Error("google login start failed", "err", err)
		redirectLogin(w, r, "google_failed")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: oauthStateCookie, Value: state, Path: oauthCookiePath, MaxAge: 600,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	})
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *googleHandlers) callback(w http.ResponseWriter, r *http.Request) {
	// The state cookie is single-use: clear it whatever the outcome.
	http.SetCookie(w, &http.Cookie{
		Name: oauthStateCookie, Value: "", Path: oauthCookiePath, MaxAge: -1,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	})
	q := r.URL.Query()
	if q.Get("error") != "" { // e.g. access_denied when the user cancels
		redirectLogin(w, r, "google_denied")
		return
	}
	var cookieState string
	if c, err := r.Cookie(oauthStateCookie); err == nil {
		cookieState = c.Value
	}

	token, expires, next, err := h.login.Finish(r.Context(), q.Get("state"), cookieState, q.Get("code"))
	if err != nil {
		reason := "google_failed"
		var pe *appidentity.ProviderError
		switch {
		case errors.Is(err, appidentity.ErrOAuthState):
			reason = "google_state"
		case errors.Is(err, appidentity.ErrAccountNotAllowed):
			reason = "google_not_invited"
		case errors.Is(err, appidentity.ErrNoAccount), errors.Is(err, appidentity.ErrInvalidCredentials):
			reason = "google_no_account"
		case errors.Is(err, appidentity.ErrNoMembership):
			reason = "google_no_membership"
		case errors.As(err, &pe):
			reason = "google_" + pe.Reason
		}
		if reason == "google_failed" {
			h.logger.Error("google login failed", "err", err)
		} else {
			h.logger.Info("google login rejected", "reason", reason)
		}
		recordSecurityAudit(r, h.audit, h.logger, "", "", "LOGIN_FAILED", "", map[string]any{
			"method": "GOOGLE_OIDC", "reason": reason, "status": http.StatusSeeOther,
		})
		redirectLogin(w, r, reason)
		return
	}

	if h.identity != nil {
		if p, pErr := h.identity.Authenticate(r.Context(), token); pErr == nil {
			recordSecurityAudit(r, h.audit, h.logger, p.MerchantID, p.UserID, "LOGIN_SUCCESS", p.UserID, map[string]any{
				"method": "GOOGLE_OIDC", "status": http.StatusSeeOther,
			})
			if rawDev, devExp, dErr := h.identity.TrustBrowserDevice(r.Context(), p.UserID, readTrustedDeviceCookie(r), r.UserAgent(), ClientIPFromRequest(r)); dErr == nil && rawDev != "" {
				http.SetCookie(w, &http.Cookie{
					Name: TrustedDeviceCookieName, Value: rawDev, Path: trustedDeviceCookiePath,
					Expires: devExp, MaxAge: int(time.Until(devExp).Seconds()),
					HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteStrictMode,
				})
			}
		}
	}

	http.SetCookie(w, &http.Cookie{
		Name: SessionCookieName, Value: token, Path: "/", Expires: expires,
		MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true, Secure: h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	})
	// A SameSite=Strict cookie is not sent on further redirects of a navigation
	// that started on another site (Google). A small page that navigates again
	// starts a same-site navigation, so the new session cookie is sent.
	writeRedirectPage(w, appidentity.SafeNext(next), redirectPage{
		Title:     "Masuk ke PROViO",
		Badge:     "Login berhasil",
		Heading:   "Selamat datang di PROViO",
		Message:   "Menyiapkan ruang kerja Anda…",
		LinkLabel: "Lanjutkan ke PROViO",
	})
}

// redirectLogin sends the browser to the login page with a reason code. The
// Location is relative, so it stays on the host the browser used.
func redirectLogin(w http.ResponseWriter, _ *http.Request, reason string) {
	w.Header().Set("Location", "/login?error="+url.QueryEscape(reason))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusSeeOther)
}
