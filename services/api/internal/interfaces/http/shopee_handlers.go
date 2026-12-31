package httpapi

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"PROVIO/api/internal/application/channelintegration"
	appidentity "PROVIO/api/internal/application/identity"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

const (
	shopeeOAuthStateCookie = "PROVIO_shopee_oauth_state"
	shopeeOAuthCookiePath  = "/api/v1/integrations/shopee"
	maxWebhookBodyBytes    = 1 << 20
)

type shopeeHandlers struct {
	svc          *channelintegration.Service
	identity     *appidentity.Service
	secureCookie bool
	logger       *slog.Logger
}

func (h *shopeeHandlers) listSellerStores(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	stores, err := h.svc.ListSellerStores(r.Context(), p.MerchantID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	filtered := make([]channelintegration.SellerStore, 0, len(stores))
	for _, st := range stores {
		if p.CanAccessStore(st.ID) || p.CanAccessStore(st.StoreCode) {
			filtered = append(filtered, st)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": filtered})
}

func (h *shopeeHandlers) createSellerStore(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		StoreCode                 string `json:"store_code"`
		StoreName                 string `json:"store_name"`
		Description               string `json:"description"`
		InventoryMode             string `json:"inventory_mode"`
		DefaultWarehouseID        string `json:"default_warehouse_id"`
		MaxMarketplaceConnections int    `json:"max_marketplace_connections"`
		LogoURL                   string `json:"logo_url"`
	}
	if !decodeJSONLimit(w, r, &req, 512<<10) {
		return
	}
	store, err := h.svc.CreateSellerStore(r.Context(), channelintegration.CreateSellerStoreInput{
		SellerID:                  p.MerchantID,
		StoreCode:                 req.StoreCode,
		StoreName:                 req.StoreName,
		Description:               req.Description,
		InventoryMode:             req.InventoryMode,
		DefaultWarehouseID:        req.DefaultWarehouseID,
		MaxMarketplaceConnections: req.MaxMarketplaceConnections,
		LogoURL:                   req.LogoURL,
	})
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, store)
}

func effectiveStoreQueryArg(r *http.Request, p dom.Principal) string {
	storeID := strings.TrimSpace(StoreIDFrom(r.Context()))
	if storeID != "" {
		return storeID
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		refs := p.AllowedStoreRefs()
		if len(refs) == 0 {
			return NilStoreSentinelUUID
		}
		return strings.Join(refs, ",")
	}
	return ""
}

func (h *shopeeHandlers) requireAccountStoreAccess(w http.ResponseWriter, r *http.Request, p dom.Principal, accountID string) bool {
	if p.StoreScope() != dom.StoreScopeSelected {
		return true
	}
	accounts, err := h.svc.ListChannelAccounts(r.Context(), p.MerchantID, "")
	if err != nil {
		h.writeIntegrationError(w, err)
		return false
	}
	for _, acc := range accounts {
		if acc.ID == accountID {
			if p.CanAccessStore(acc.SellerStoreID) || p.CanAccessStore(acc.SellerStoreCode) {
				return true
			}
			writeError(w, http.StatusForbidden, "store_forbidden", "Akun Anda tidak memiliki akses ke Store dari kanal marketplace ini")
			return false
		}
	}
	return true
}

func (h *shopeeHandlers) listChannelAccounts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	activeStore := strings.TrimSpace(StoreIDFrom(r.Context()))
	queryStore := activeStore
	if queryStore == NilStoreSentinelUUID {
		writeJSON(w, http.StatusOK, map[string]any{"items": []channelintegration.ChannelAccountView{}})
		return
	}
	accounts, err := h.svc.ListChannelAccounts(r.Context(), p.MerchantID, "")
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	filtered := make([]channelintegration.ChannelAccountView, 0, len(accounts))
	for _, acc := range accounts {
		if p.StoreScope() == dom.StoreScopeSelected && !p.CanAccessStore(acc.SellerStoreID) && !p.CanAccessStore(acc.SellerStoreCode) {
			continue
		}
		if queryStore != "" && !strings.EqualFold(acc.SellerStoreID, queryStore) && !strings.EqualFold(acc.SellerStoreCode, queryStore) {
			continue
		}
		filtered = append(filtered, acc)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": filtered})
}

func (h *shopeeHandlers) shopeeConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	status, err := h.svc.SellerConfigStatus(r.Context(), p.MerchantID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *shopeeHandlers) saveShopeeConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		ActiveEnvironment    string `json:"active_environment"`
		ProductionPartnerID  int64  `json:"production_partner_id"`
		ProductionPartnerKey string `json:"production_partner_key"`
		StagingPartnerID     int64  `json:"staging_partner_id"`
		StagingPartnerKey    string `json:"staging_partner_key"`
		OAuthCallbackURL     string `json:"oauth_callback_url"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	status, err := h.svc.SavePartnerConfig(r.Context(), channelintegration.SavePartnerConfigInput{
		SellerID:             p.MerchantID,
		ActorUserID:          p.UserID,
		ActiveEnvironment:    req.ActiveEnvironment,
		ProductionPartnerID:  req.ProductionPartnerID,
		ProductionPartnerKey: req.ProductionPartnerKey,
		StagingPartnerID:     req.StagingPartnerID,
		StagingPartnerKey:    req.StagingPartnerKey,
		OAuthCallbackURL:     req.OAuthCallbackURL,
	})
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *shopeeHandlers) verifyShopeeEnvironments(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	results, err := h.svc.VerifySellerEnvironments(r.Context(), p.MerchantID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": results})
}

func (h *shopeeHandlers) switchShopeeEnvironment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Environment string `json:"environment"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	cfg, err := h.svc.SwitchSellerEnvironment(r.Context(), p.MerchantID, p.UserID, req.Environment)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *shopeeHandlers) startShopeeAuthorize(w http.ResponseWriter, r *http.Request) {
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

	authURL, state, err := h.svc.StartShopeeOAuth(r.Context(), p.MerchantID, req.SellerStoreID, req.ReturnPath, req.RedirectURL)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     shopeeOAuthStateCookie,
		Value:    state,
		Path:     shopeeOAuthCookiePath,
		MaxAge:   600,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{
		"authorization_url": authURL,
	})
}

func (h *shopeeHandlers) exchangeShopeeCode(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		SellerStoreID string `json:"seller_store_id"`
		Code          string `json:"code"`
		ShopID        int64  `json:"shop_id"`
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
	acc, err := h.svc.ExchangeAuthorizedShop(r.Context(), p.MerchantID, req.SellerStoreID, req.Code, req.ShopID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (h *shopeeHandlers) shopeeCallback(w http.ResponseWriter, r *http.Request) {
	// Single-use state cookie: always clear immediately on callback.
	var cookieState string
	if c, err := r.Cookie(shopeeOAuthStateCookie); err == nil {
		cookieState = c.Value
	}
	http.SetCookie(w, &http.Cookie{
		Name:     shopeeOAuthStateCookie,
		Value:    "",
		Path:     shopeeOAuthCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})

	q := r.URL.Query()
	if q.Get("error") != "" {
		h.renderCallbackRedirect(w, r, "/integrations?shopee_error=access_denied")
		return
	}

	shopID, err := strconv.ParseInt(strings.TrimSpace(q.Get("shop_id")), 10, 64)
	if err != nil || shopID <= 0 {
		h.renderCallbackRedirect(w, r, "/integrations?shopee_error=missing_shop_id")
		return
	}

	res, err := h.svc.HandleShopeeCallback(r.Context(), q.Get("state"), cookieState, q.Get("code"), shopID)
	if err != nil {
		reason := "token_exchange_failed"
		switch {
		case errors.Is(err, channelintegration.ErrNotConfigured):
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
		h.logger.Warn("shopee oauth callback failed", "reason", reason, "shop_id", shopID, "err", err)
		h.renderCallbackRedirect(w, r, "/integrations?shopee_error="+url.QueryEscape(reason))
		return
	}

	dest, err := url.Parse(channelintegration.SafeReturnPath(res.ReturnPath))
	if err != nil {
		dest = &url.URL{Path: "/integrations"}
	}
	dq := dest.Query()
	dq.Set("shopee", "connected")
	dq.Set("shop_id", res.Account.ExternalShopID)
	dq.Set("shop_name", res.Account.ShopName)
	dq.Set("store_id", res.Account.SellerStoreID)
	dest.RawQuery = dq.Encode()
	h.renderCallbackRedirect(w, r, dest.String())
}

func (h *shopeeHandlers) refreshShopeeToken(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(r.PathValue("accountId"))
	if !h.requireAccountStoreAccess(w, r, p, accountID) {
		return
	}
	acc, err := h.svc.RefreshShopeeToken(r.Context(), p.MerchantID, accountID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (h *shopeeHandlers) disconnectShopeeAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(r.PathValue("accountId"))
	if !h.requireAccountStoreAccess(w, r, p, accountID) {
		return
	}
	if err := h.svc.DisconnectChannelAccount(r.Context(), p.MerchantID, accountID); err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "DISCONNECTED"})
}

func (h *shopeeHandlers) renameChannelAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(r.PathValue("accountId"))
	var req struct {
		ShopName      *string `json:"shop_name"`
		SellerStoreID *string `json:"seller_store_id"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	if req.ShopName == nil && req.SellerStoreID == nil {
		h.writeIntegrationError(w, fmt.Errorf("%w: shop_name atau seller_store_id wajib diisi", channelintegration.ErrInvalidInput))
		return
	}
	out := map[string]any{"id": accountID}
	if req.SellerStoreID != nil {
		target := strings.TrimSpace(*req.SellerStoreID)
		if !p.CanAccessStore(target) {
			writeError(w, http.StatusForbidden, "forbidden", "Anda tidak punya akses ke store tujuan")
			return
		}
		if err := h.svc.MoveChannelAccount(r.Context(), p.MerchantID, p.UserID, accountID, target); err != nil {
			h.writeIntegrationError(w, err)
			return
		}
		out["seller_store_id"] = target
	}
	if req.ShopName != nil {
		name, err := h.svc.RenameChannelAccount(r.Context(), p.MerchantID, p.UserID, accountID, *req.ShopName)
		if err != nil {
			h.writeIntegrationError(w, err)
			return
		}
		out["shop_name"] = name
		out["custom_name"] = true
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *shopeeHandlers) syncShopeeAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(r.PathValue("accountId"))
	if !h.requireAccountStoreAccess(w, r, p, accountID) {
		return
	}
	var req struct {
		DaysBack int `json:"days_back"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	summary, err := h.svc.SyncShopeeAccount(r.Context(), p.MerchantID, accountID, req.DaysBack)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *shopeeHandlers) syncAllShopeeAccounts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		DaysBack int `json:"days_back"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	items, err := h.svc.SyncAllShopeeAccounts(r.Context(), p.MerchantID, req.DaysBack)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *shopeeHandlers) listUnifiedOrders(w http.ResponseWriter, r *http.Request) {
	// ?tab=…: one tab, filtered in SQL, without the raw payloads (orders page).
	if r.URL.Query().Has("tab") {
		(&orderPageHandlers{ci: h}).list(w, r)
		return
	}
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	storeArg := effectiveStoreQueryArg(r, p)
	if storeArg == NilStoreSentinelUUID {
		writeJSON(w, http.StatusOK, map[string]any{"items": []channelintegration.UnifiedOrderView{}})
		return
	}
	items, err := h.svc.ListUnifiedOrders(r.Context(), p.MerchantID, storeArg)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	activeStore := strings.TrimSpace(StoreIDFrom(r.Context()))
	if p.StoreScope() == dom.StoreScopeSelected || activeStore != "" {
		filtered := make([]channelintegration.UnifiedOrderView, 0, len(items))
		for _, it := range items {
			if p.StoreScope() == dom.StoreScopeSelected && !p.CanAccessStore(it.SellerStoreCode) {
				continue
			}
			filtered = append(filtered, it)
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *shopeeHandlers) listSalesOrders(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	storeArg := effectiveStoreQueryArg(r, p)
	if storeArg == NilStoreSentinelUUID {
		writeJSON(w, http.StatusOK, map[string]any{"items": []channelintegration.SalesOrderView{}})
		return
	}
	items, err := h.svc.ListSalesOrders(r.Context(), p.MerchantID, storeArg)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]channelintegration.SalesOrderView, 0, len(items))
		for _, it := range items {
			if !p.CanAccessStore(it.SellerStoreCode) {
				continue
			}
			filtered = append(filtered, it)
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *shopeeHandlers) listChannelMappings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	activeStore := strings.TrimSpace(StoreIDFrom(r.Context()))
	if activeStore == NilStoreSentinelUUID {
		writeJSON(w, http.StatusOK, map[string]any{"items": []channelintegration.ChannelMappingView{}})
		return
	}
	items, err := h.svc.ListChannelMappings(r.Context(), p.MerchantID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]channelintegration.ChannelMappingView, 0, len(items))
		for _, it := range items {
			if p.CanAccessStore(it.SellerStoreCode) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *shopeeHandlers) shopeeWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "unable to read webhook payload")
		return
	}

	callbackURL := strings.TrimSpace(os.Getenv("SHOPEE_WEBHOOK_URL"))
	if callbackURL == "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		callbackURL = scheme + "://" + r.Host + r.URL.RequestURI()
	}

	res, err := h.svc.HandleShopeeWebhook(r.Context(), callbackURL, r.Header.Get("Authorization"), rawBody)
	if err != nil {
		switch {
		case errors.Is(err, channelintegration.ErrInvalidWebhookSignature):
			h.logger.Warn("shopee webhook rejected", "reason", "invalid_signature", "callback_url", callbackURL,
				"request_path", r.URL.RequestURI(), "body_bytes", len(rawBody), "authorization_bytes", len(r.Header.Get("Authorization")))
			writeError(w, http.StatusUnauthorized, "invalid_signature", "webhook signature verification failed")
		case errors.Is(err, channelintegration.ErrStaleWebhookTimestamp):
			h.logger.Warn("shopee webhook rejected", "reason", "stale_timestamp", "callback_url", callbackURL,
				"request_path", r.URL.RequestURI(), "body_bytes", len(rawBody), "err", err)
			writeError(w, http.StatusUnauthorized, "stale_webhook_timestamp", err.Error())
		case errors.Is(err, channelintegration.ErrNotConfigured):
			writeError(w, http.StatusServiceUnavailable, "not_configured", "shopee partner configuration is inactive")
		case errors.Is(err, channelintegration.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_payload", err.Error())
		default:
			h.logger.Error("shopee webhook failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "webhook processing failed")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":      0,
		"message":   "success",
		"duplicate": res.Duplicate,
	})
}

func (h *shopeeHandlers) renderCallbackRedirect(w http.ResponseWriter, r *http.Request, targetPath string) {
	cleanPath := channelintegration.SafeReturnPath(targetPath)
	// In local development (cookie_secure=false), if the OAuth callback arrived via a
	// public tunnel (e.g. trycloudflare.com) while the user's session lives on localhost:5000,
	// return the browser directly to http://localhost:5000 so the active session is preserved.
	destURL := cleanPath
	if !h.secureCookie && !strings.HasPrefix(r.Host, "localhost") && !strings.HasPrefix(r.Host, "127.0.0.1") {
		if _, err := r.Cookie(SessionCookieName); err != nil {
			localOrigin := strings.TrimRight(os.Getenv("PROVIO_LOCAL_WEB_ORIGIN"), "/")
			if localOrigin == "" {
				localOrigin = "http://localhost:5000"
			}
			destURL = localOrigin + cleanPath
		}
	}
	page := redirectPage{
		Title:     "Menghubungkan Shopee ke PROViO",
		Badge:     "Otorisasi Shopee diterima",
		Heading:   "Menghubungkan toko Shopee",
		Message:   "Mengalihkan kembali ke PROViO…",
		LinkLabel: "Lanjutkan ke PROViO",
	}
	if strings.Contains(targetPath, "shopee_error=") {
		page.Badge, page.Heading, page.Warning = "Otorisasi Shopee belum selesai", "Kembali ke Marketplace Integration", true
		page.Message = "Detail kendala ditampilkan di halaman integrasi."
	}
	writeRedirectPage(w, destURL, page)
}

func (h *shopeeHandlers) writeIntegrationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, marketplaceguard.ErrDisabled):
		writeError(w, http.StatusConflict, "marketplace_integration_disabled", marketplaceguard.ErrDisabled.Error())
	case errors.Is(err, channelintegration.ErrNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "shopee_not_configured",
			"SHOPEE_PARTNER_ID dan SHOPEE_PARTNER_KEY belum dikonfigurasi pada environment server")
	case errors.Is(err, channelintegration.ErrLoopaNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "loopa_not_configured",
			"Kredensial Partner Loopa (PROVIO-providers) belum dikonfigurasi. Simpan Partner ID & Partner Key Loopa terlebih dahulu.")
	case errors.Is(err, channelintegration.ErrLoopaStoreTaken):
		writeError(w, http.StatusConflict, "loopa_store_already_connected",
			"Toko Loopa ini sudah terhubung ke Store atau Seller lain (aturan 1 Channel Account = 1 Loopa Store ID)")
	case errors.Is(err, channelintegration.ErrCredentialStoreDisabled):
		writeError(w, http.StatusServiceUnavailable, "credential_vault_disabled",
			"PROVIO_CREDENTIAL_KEYS belum dikonfigurasi untuk enkripsi token")
	case errors.Is(err, channelintegration.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, channelintegration.ErrStoreNotFound):
		writeError(w, http.StatusNotFound, "store_not_found", "Store tidak ditemukan untuk Seller ini")
	case errors.Is(err, channelintegration.ErrStoreInactive):
		writeError(w, http.StatusConflict, "store_inactive", "Store tidak aktif")
	case errors.Is(err, channelintegration.ErrStoreCodeConflict):
		writeError(w, http.StatusConflict, "store_code_conflict", "Kode Store sudah digunakan pada akun Seller ini")
	case errors.Is(err, channelintegration.ErrStoreLimitReached):
		writeError(w, http.StatusConflict, "store_limit_reached", "Batas kuota koneksi marketplace pada Store ini telah tercapai")
	case errors.Is(err, channelintegration.ErrShopAlreadyConnected):
		writeError(w, http.StatusConflict, "shop_already_connected", "Akun toko Shopee ini sudah terhubung ke Store atau Seller lain")
	case errors.Is(err, channelintegration.ErrAccountNotFound):
		writeError(w, http.StatusNotFound, "account_not_found", "Akun kanal marketplace tidak ditemukan")
	default:
		h.logger.Error("channel integration request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "terjadi kesalahan pada layanan integrasi kanal")
	}
}
