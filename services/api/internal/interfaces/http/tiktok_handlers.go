package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"sentrix/api/internal/application/channelintegration"
)

const (
	tiktokOAuthStateCookie = "sentrix_tiktok_oauth_state"
	tiktokOAuthCookiePath  = "/api/v1/integrations/tiktok"
)

func (h *shopeeHandlers) tiktokConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	cfg, err := h.svc.TikTokConfigStatus(r.Context(), p.MerchantID)
	if err != nil {
		h.writeTikTokError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *shopeeHandlers) saveTikTokConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		AppKey           string `json:"app_key"`
		AppSecret        string `json:"app_secret"`
		ServiceID        string `json:"service_id"`
		APIBaseURL       string `json:"api_base_url"`
		OAuthCallbackURL string `json:"oauth_callback_url"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	cfg, err := h.svc.SaveTikTokConfig(r.Context(), channelintegration.SaveTikTokConfigInput{
		SellerID:         p.MerchantID,
		ActorUserID:      p.UserID,
		AppKey:           req.AppKey,
		AppSecret:        req.AppSecret,
		ServiceID:        req.ServiceID,
		APIBaseURL:       req.APIBaseURL,
		OAuthCallbackURL: req.OAuthCallbackURL,
	})
	if err != nil {
		h.writeTikTokError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *shopeeHandlers) startTikTokAuthorize(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		SellerStoreID string `json:"seller_store_id"`
		ReturnPath    string `json:"return_path"`
		RedirectURL   string `json:"redirect_url"`
	}
	if !decodeJSONLimit(w, r, &req, 8<<10) {
		return
	}
	req.SellerStoreID = strings.TrimSpace(req.SellerStoreID)
	if req.SellerStoreID == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "seller_store_id wajib dipilih")
		return
	}
	if !p.CanAccessStore(req.SellerStoreID) {
		writeError(w, http.StatusForbidden, "store_forbidden", "akun Anda tidak memiliki akses ke store tersebut")
		return
	}

	authURL, state, err := h.svc.StartTikTokOAuth(r.Context(), p.MerchantID, req.SellerStoreID, req.ReturnPath, req.RedirectURL)
	if err != nil {
		h.writeTikTokError(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     tiktokOAuthStateCookie,
		Value:    state,
		Path:     tiktokOAuthCookiePath,
		MaxAge:   600,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{
		"authorization_url": authURL,
	})
}

func (h *shopeeHandlers) exchangeTikTokCode(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		SellerStoreID string `json:"seller_store_id"`
		Code          string `json:"code"`
	}
	if !decodeJSONLimit(w, r, &req, 8<<10) {
		return
	}
	req.SellerStoreID = strings.TrimSpace(req.SellerStoreID)
	if req.SellerStoreID == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "seller_store_id wajib dipilih")
		return
	}
	if !p.CanAccessStore(req.SellerStoreID) {
		writeError(w, http.StatusForbidden, "store_forbidden", "akun Anda tidak memiliki akses ke store tersebut")
		return
	}
	acc, err := h.svc.ExchangeTikTokCode(r.Context(), p.MerchantID, req.SellerStoreID, req.Code)
	if err != nil {
		h.writeTikTokError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (h *shopeeHandlers) tiktokCallback(w http.ResponseWriter, r *http.Request) {
	var cookieState string
	if c, err := r.Cookie(tiktokOAuthStateCookie); err == nil {
		cookieState = c.Value
	}
	http.SetCookie(w, &http.Cookie{
		Name:     tiktokOAuthStateCookie,
		Value:    "",
		Path:     tiktokOAuthCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})

	q := r.URL.Query()
	if q.Get("error") != "" {
		h.renderCallbackRedirect(w, r, "/integrations?tiktok_error=access_denied")
		return
	}
	code := strings.TrimSpace(q.Get("code"))
	if code == "" {
		code = strings.TrimSpace(q.Get("auth_code"))
	}
	if code == "" {
		h.renderCallbackRedirect(w, r, "/integrations?tiktok_error=missing_code")
		return
	}

	res, err := h.svc.HandleTikTokCallback(r.Context(), q.Get("state"), cookieState, code)
	if err != nil {
		reason := "token_exchange_failed"
		switch {
		case errors.Is(err, channelintegration.ErrTikTokNotConfigured):
			reason = "not_configured"
		case errors.Is(err, channelintegration.ErrInvalidOAuthState):
			reason = "invalid_state"
		case errors.Is(err, channelintegration.ErrShopAlreadyConnected):
			reason = "shop_already_connected"
		case errors.Is(err, channelintegration.ErrStoreLimitReached):
			reason = "store_limit_reached"
		case errors.Is(err, channelintegration.ErrStoreNotFound), errors.Is(err, channelintegration.ErrStoreInactive):
			reason = "store_unavailable"
		}
		h.logger.Warn("tiktok oauth callback failed", "reason", reason, "err", err)
		h.renderCallbackRedirect(w, r, "/integrations?tiktok_error="+url.QueryEscape(reason))
		return
	}

	dest, err := url.Parse(channelintegration.SafeReturnPath(res.ReturnPath))
	if err != nil {
		dest = &url.URL{Path: "/integrations"}
	}
	dq := dest.Query()
	dq.Set("tiktok_connected", res.Account.ShopName)
	dest.RawQuery = dq.Encode()
	h.renderCallbackRedirect(w, r, dest.String())
}

func (h *shopeeHandlers) refreshTikTokToken(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := r.PathValue("accountId")
	if !h.requireAccountStoreAccess(w, r, p, accountID) {
		return
	}
	if err := h.svc.RefreshTikTokToken(r.Context(), p.MerchantID, accountID); err != nil {
		h.writeTikTokError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "refreshed"})
}

func (h *shopeeHandlers) syncTikTokAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := r.PathValue("accountId")
	if !h.requireAccountStoreAccess(w, r, p, accountID) {
		return
	}
	summary, err := h.svc.SyncTikTokAccount(r.Context(), p.MerchantID, accountID)
	if err != nil {
		h.writeTikTokError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *shopeeHandlers) writeTikTokError(w http.ResponseWriter, err error) {
	if errors.Is(err, channelintegration.ErrTikTokNotConfigured) {
		writeError(w, http.StatusPreconditionFailed, "tiktok_not_configured", err.Error())
		return
	}
	h.writeIntegrationError(w, err)
}
