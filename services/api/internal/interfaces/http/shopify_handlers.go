package httpapi

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"PROVIO/api/internal/application/channelintegration"
)

const (
	shopifyOAuthStateCookie = "PROVIO_shopify_oauth_state"
	shopifyOAuthCookiePath  = "/api/v1/integrations/shopify"
)

func (h *shopeeHandlers) shopifyConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	cfg, err := h.svc.ShopifyConfigStatus(r.Context(), p.MerchantID)
	if err != nil {
		h.writeShopifyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *shopeeHandlers) saveShopifyConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		ClientID         string `json:"client_id"`
		ClientSecret     string `json:"client_secret"`
		Scopes           string `json:"scopes"`
		APIVersion       string `json:"api_version"`
		OAuthCallbackURL string `json:"oauth_callback_url"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	cfg, err := h.svc.SaveShopifyConfig(r.Context(), channelintegration.SaveShopifyConfigInput{
		SellerID:         p.MerchantID,
		ActorUserID:      p.UserID,
		ClientID:         req.ClientID,
		ClientSecret:     req.ClientSecret,
		Scopes:           req.Scopes,
		APIVersion:       req.APIVersion,
		OAuthCallbackURL: req.OAuthCallbackURL,
	})
	if err != nil {
		h.writeShopifyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *shopeeHandlers) connectShopifyCustomApp(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		SellerStoreID string `json:"seller_store_id"`
		ShopDomain    string `json:"shop_domain"`
		AccessToken   string `json:"access_token"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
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
	acc, err := h.svc.ConnectShopifyCustomApp(r.Context(), p.MerchantID, req.SellerStoreID, req.ShopDomain, req.AccessToken)
	if err != nil {
		h.writeShopifyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (h *shopeeHandlers) startShopifyAuthorize(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		SellerStoreID string `json:"seller_store_id"`
		ShopDomain    string `json:"shop_domain"`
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

	authURL, state, err := h.svc.StartShopifyOAuth(r.Context(), p.MerchantID, req.SellerStoreID, req.ShopDomain, req.ReturnPath, req.RedirectURL)
	if err != nil {
		h.writeShopifyError(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     shopifyOAuthStateCookie,
		Value:    state,
		Path:     shopifyOAuthCookiePath,
		MaxAge:   600,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{
		"authorization_url": authURL,
	})
}

func (h *shopeeHandlers) exchangeShopifyCode(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		SellerStoreID string `json:"seller_store_id"`
		ShopDomain    string `json:"shop_domain"`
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
	acc, err := h.svc.ExchangeShopifyCode(r.Context(), p.MerchantID, req.SellerStoreID, req.ShopDomain, req.Code)
	if err != nil {
		h.writeShopifyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (h *shopeeHandlers) shopifyCallback(w http.ResponseWriter, r *http.Request) {
	var cookieState string
	if c, err := r.Cookie(shopifyOAuthStateCookie); err == nil {
		cookieState = c.Value
	}
	http.SetCookie(w, &http.Cookie{
		Name:     shopifyOAuthStateCookie,
		Value:    "",
		Path:     shopifyOAuthCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})

	q := r.URL.Query()
	if q.Get("error") != "" {
		h.renderCallbackRedirect(w, r, "/integrations?shopify_error=access_denied")
		return
	}
	if strings.TrimSpace(q.Get("code")) == "" {
		h.renderCallbackRedirect(w, r, "/integrations?shopify_error=missing_code")
		return
	}

	res, err := h.svc.HandleShopifyCallback(r.Context(), q, cookieState)
	if err != nil {
		reason := "token_exchange_failed"
		switch {
		case errors.Is(err, channelintegration.ErrShopifyNotConfigured):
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
		h.logger.Warn("shopify oauth callback failed", "reason", reason, "err", err)
		h.renderCallbackRedirect(w, r, "/integrations?shopify_error="+url.QueryEscape(reason))
		return
	}

	dest, err := url.Parse(channelintegration.SafeReturnPath(res.ReturnPath))
	if err != nil {
		dest = &url.URL{Path: "/integrations"}
	}
	dq := dest.Query()
	dq.Set("shopify_connected", res.Account.ShopName)
	dest.RawQuery = dq.Encode()
	h.renderCallbackRedirect(w, r, dest.String())
}

func (h *shopeeHandlers) syncShopifyAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := r.PathValue("accountId")
	if !h.requireAccountStoreAccess(w, r, p, accountID) {
		return
	}
	var req struct {
		DaysBack int `json:"days_back"`
	}
	if r.ContentLength > 0 {
		if !decodeJSONLimit(w, r, &req, 4<<10) {
			return
		}
	}
	summary, err := h.svc.SyncShopifyAccount(r.Context(), p.MerchantID, accountID, req.DaysBack)
	if err != nil {
		h.writeShopifyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *shopeeHandlers) shopifyWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid body")
		return
	}
	shopDomain := r.Header.Get("X-Shopify-Shop-Domain")
	topic := r.Header.Get("X-Shopify-Topic")
	sig := r.Header.Get("X-Shopify-Hmac-Sha256")
	webhookID := r.Header.Get("X-Shopify-Webhook-Id")
	if err := h.svc.VerifyAndHandleShopifyWebhook(r.Context(), shopDomain, topic, webhookID, sig, body); err != nil {
		h.logger.Warn("shopify webhook rejected", "shop", shopDomain, "topic", topic, "err", err)
		writeError(w, http.StatusUnauthorized, "invalid_signature", "webhook signature invalid")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *shopeeHandlers) writeShopifyError(w http.ResponseWriter, err error) {
	if errors.Is(err, channelintegration.ErrShopifyNotConfigured) {
		writeError(w, http.StatusPreconditionFailed, "shopify_not_configured", err.Error())
		return
	}
	h.writeIntegrationError(w, err)
}
