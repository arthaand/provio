package channelintegration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

var ErrShopifyNotConfigured = errors.New("kredensial Shopify Partner App (Client ID & Client Secret) belum dikonfigurasi")

// SellerShopifyConfig holds decrypted Shopify Partner App OAuth credentials (optional when using Custom App shpat_ tokens).
type SellerShopifyConfig struct {
	SellerID         string
	ClientID         string
	ClientSecret     string
	SecretVersion    int
	Scopes           string
	APIVersion       string
	OAuthCallbackURL string
	UpdatedAt        *time.Time
}

func (c SellerShopifyConfig) String() string {
	return fmt.Sprintf("SellerShopifyConfig{SellerID:%s ClientID:%s Secret:[REDACTED]}", c.SellerID, c.ClientID)
}

type SaveShopifyConfigInput struct {
	SellerID         string
	ActorUserID      string
	ClientID         string
	ClientSecret     string // empty preserves existing secret
	Scopes           string
	APIVersion       string
	OAuthCallbackURL string
}

type ShopifyConfigStatus struct {
	Configured             bool       `json:"configured"`
	ConfigSource           string     `json:"config_source"` // DATABASE | ENVIRONMENT | CUSTOM_APP_READY
	ClientID               string     `json:"client_id"`
	ClientSecretConfigured bool       `json:"client_secret_configured"`
	SecretVersion          int        `json:"secret_version"`
	Scopes                 string     `json:"scopes"`
	APIVersion             string     `json:"api_version"`
	OAuthCallbackURL       string     `json:"oauth_callback_url"`
	WebhookURL             string     `json:"webhook_url"`
	UpdatedAt              *time.Time `json:"updated_at,omitempty"`
}

type ConnectShopifyParams struct {
	SellerID          string
	SellerStoreID     string
	ShopID            string
	ShopDomain        string
	ShopName          string
	PrimaryLocationID int64
	AccessToken       string
	Scopes            string
}

type SyncedShopifyOrderItemInput struct {
	ProductID      string
	VariantID      string
	SKUCode        string
	ProductName    string
	VariantName    string
	Quantity       int
	OriginalPrice  float64
	DealPrice      float64
	SellerDiscount float64
}

type SyncedShopifyOrderInput struct {
	ExternalOrderSN    string    // Shopify order ID (globally unique), the order key
	ExternalOrderNo    string    // shop-scoped display name, e.g. "#1001"
	ExternalUpdateTime time.Time // Shopify updated_at; older snapshots never overwrite newer ones
	ExternalStatus     string
	CanonicalStatus    string
	OrderDate          time.Time
	Currency           string
	BuyerPaidAmount    float64
	BuyerMasked        string
	ShippingCity       string
	ShippingProv       string
	PaymentMethod      string
	RawPayload         []byte
	Items              []SyncedShopifyOrderItemInput
}

type ShopifyRepository interface {
	GetShopifyPartnerConfig(ctx context.Context, sellerID string) (SellerShopifyConfig, bool, error)
	SaveShopifyPartnerConfig(ctx context.Context, in SaveShopifyConfigInput) (SellerShopifyConfig, error)
	UpsertConnectedShopifyAccount(ctx context.Context, p ConnectShopifyParams) (ChannelAccountView, error)
	GetShopifyAccountAuth(ctx context.Context, sellerID, channelAccountID string) (integrationStoreID, sellerStoreID, shopName, shopDomain string, err error)
	FindShopifyAccountByDomain(ctx context.Context, shopDomain string) (sellerID, channelAccountID string, found bool, err error)
	UpsertSyncedShopifyOrders(ctx context.Context, sellerID, sellerStoreID, channelAccountID string, orders []SyncedShopifyOrderInput) (int, error)
	// QueueShopifyOrderEvent stores a verified orders/* webhook for the worker.
	QueueShopifyOrderEvent(ctx context.Context, merchantID, shopDomain, webhookID, orderID, topic string, updatedAt *time.Time) error
	// GetSyncCursor / SaveSyncCursor keep the per-account incremental checkpoint.
	GetSyncCursor(ctx context.Context, merchantID, channelAccountID, stream string) (time.Time, bool, error)
	SaveSyncCursor(ctx context.Context, merchantID, channelAccountID, stream string, at time.Time) error
}

// WithShopifySupport injects the Shopify repository and Admin API gateway.
func (s *Service) WithShopifySupport(repo ShopifyRepository, gw ShopifyGateway) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shopifyRepo = repo
	s.shopifyGW = gw
	return s
}

func (s *shopifyChannel) shopifyGateway() (ShopifyGateway, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.shopifyGW == nil {
		return nil, ErrChannelGatewayMissing
	}
	return s.shopifyGW, nil
}

func (s *shopifyChannel) resolveShopifyConfig(ctx context.Context, sellerID string) (ShopifyAppConfig, string, SellerShopifyConfig, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	gw, err := s.shopifyGateway()
	if err != nil {
		return ShopifyAppConfig{}, "", SellerShopifyConfig{}, err
	}
	defScopes, defVersion := gw.Defaults()

	envCfg := gw.EnvConfig()
	envCallback := strings.TrimSpace(os.Getenv("SHOPIFY_OAUTH_CALLBACK_URL"))

	if shRepo != nil && strings.TrimSpace(sellerID) != "" {
		dbCfg, ok, err := shRepo.GetShopifyPartnerConfig(ctx, sellerID)
		if err != nil {
			return ShopifyAppConfig{}, "", SellerShopifyConfig{}, err
		}
		if ok && strings.TrimSpace(dbCfg.ClientID) != "" && strings.TrimSpace(dbCfg.ClientSecret) != "" {
			ver := strings.TrimSpace(dbCfg.APIVersion)
			if ver == "" {
				ver = defVersion
			}
			scopes := strings.TrimSpace(dbCfg.Scopes)
			if scopes == "" {
				scopes = defScopes
			}
			return ShopifyAppConfig{
				ClientID:     strings.TrimSpace(dbCfg.ClientID),
				ClientSecret: strings.TrimSpace(dbCfg.ClientSecret),
				Scopes:       scopes,
				APIVersion:   ver,
			}, "DATABASE", dbCfg, nil
		}
		if envCfg.Configured() {
			return envCfg, "ENVIRONMENT", SellerShopifyConfig{
				SellerID:         sellerID,
				ClientID:         envCfg.ClientID,
				ClientSecret:     envCfg.ClientSecret,
				Scopes:           envCfg.Scopes,
				APIVersion:       envCfg.APIVersion,
				OAuthCallbackURL: envCallback,
			}, nil
		}
		return ShopifyAppConfig{APIVersion: defVersion, Scopes: defScopes}, "CUSTOM_APP_READY", dbCfg, nil
	}

	if envCfg.Configured() {
		return envCfg, "ENVIRONMENT", SellerShopifyConfig{
			SellerID:         sellerID,
			ClientID:         envCfg.ClientID,
			ClientSecret:     envCfg.ClientSecret,
			Scopes:           envCfg.Scopes,
			APIVersion:       envCfg.APIVersion,
			OAuthCallbackURL: envCallback,
		}, nil
	}
	return ShopifyAppConfig{APIVersion: defVersion, Scopes: defScopes}, "CUSTOM_APP_READY", SellerShopifyConfig{}, nil
}

func (s *shopifyChannel) ShopifyConfigStatus(ctx context.Context, sellerID string) (ShopifyConfigStatus, error) {
	cfg, source, raw, err := s.resolveShopifyConfig(ctx, sellerID)
	if err != nil {
		return ShopifyConfigStatus{}, err
	}
	scopes := strings.TrimSpace(raw.Scopes)
	if scopes == "" {
		scopes = cfg.Scopes
	}
	ver := strings.TrimSpace(raw.APIVersion)
	if ver == "" {
		ver = cfg.APIVersion
	}
	return ShopifyConfigStatus{
		Configured:             true, // Custom App shpat_ token connection is always ready even before OAuth app config
		ConfigSource:           source,
		ClientID:               raw.ClientID,
		ClientSecretConfigured: strings.TrimSpace(raw.ClientSecret) != "",
		SecretVersion:          raw.SecretVersion,
		Scopes:                 scopes,
		APIVersion:             ver,
		OAuthCallbackURL:       raw.OAuthCallbackURL,
		WebhookURL:             "/api/v1/webhooks/shopify",
		UpdatedAt:              raw.UpdatedAt,
	}, nil
}

func (s *shopifyChannel) SaveShopifyConfig(ctx context.Context, in SaveShopifyConfigInput) (ShopifyConfigStatus, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return ShopifyConfigStatus{}, ErrCredentialStoreDisabled
	}
	in.SellerID = strings.TrimSpace(in.SellerID)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.ClientSecret = strings.TrimSpace(in.ClientSecret)
	in.Scopes = strings.TrimSpace(in.Scopes)
	in.APIVersion = strings.TrimSpace(in.APIVersion)
	in.OAuthCallbackURL = strings.TrimSpace(in.OAuthCallbackURL)
	if in.SellerID == "" || in.ClientID == "" {
		return ShopifyConfigStatus{}, fmt.Errorf("%w: client_id wajib diisi", ErrInvalidInput)
	}
	gw, err := s.shopifyGateway()
	if err != nil {
		return ShopifyConfigStatus{}, err
	}
	defScopes, defVersion := gw.Defaults()
	if in.Scopes == "" {
		in.Scopes = defScopes
	}
	if in.APIVersion == "" {
		in.APIVersion = defVersion
	}
	if _, err := shRepo.SaveShopifyPartnerConfig(ctx, in); err != nil {
		return ShopifyConfigStatus{}, err
	}
	return s.ShopifyConfigStatus(ctx, in.SellerID)
}

// ConnectShopifyCustomApp connects a Shopify store directly using its *.myshopify.com domain
// and a Custom App Admin API Access Token (shpat_...), verifying live connectivity via /shop.json.
func (s *shopifyChannel) ConnectShopifyCustomApp(ctx context.Context, sellerID, sellerStoreID, shopDomain, accessToken string) (ChannelAccountView, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return ChannelAccountView{}, ErrCredentialStoreDisabled
	}
	gw, err := s.shopifyGateway()
	if err != nil {
		return ChannelAccountView{}, err
	}
	normDomain, err := gw.NormalizeShopDomain(shopDomain)
	if err != nil {
		return ChannelAccountView{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	tok := strings.TrimSpace(accessToken)
	if tok == "" {
		return ChannelAccountView{}, fmt.Errorf("%w: Admin API Access Token (shpat_...) wajib diisi", ErrInvalidInput)
	}
	if _, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, sellerStoreID); err != nil {
		return ChannelAccountView{}, err
	}

	cfg, _, _, _ := s.resolveShopifyConfig(ctx, sellerID)
	shopInfo, err := gw.GetShop(ctx, cfg, ShopifyShopAuth{
		ShopDomain:  normDomain,
		AccessToken: tok,
	})
	if err != nil {
		return ChannelAccountView{}, fmt.Errorf("%w: gagal memverifikasi toko Shopify (%s): %v", ErrInvalidInput, normDomain, err)
	}

	finalDomain := normDomain
	if d, dErr := gw.NormalizeShopDomain(shopInfo.MyshopifyDomain); dErr == nil && d != "" {
		finalDomain = d
	}
	shopID := finalDomain
	if shopInfo.ID > 0 {
		shopID = fmt.Sprintf("%d", shopInfo.ID)
	}
	shopName := strings.TrimSpace(shopInfo.Name)
	if shopName == "" {
		shopName = finalDomain
	}

	return shRepo.UpsertConnectedShopifyAccount(ctx, ConnectShopifyParams{
		SellerID:          sellerID,
		SellerStoreID:     sellerStoreID,
		ShopID:            shopID,
		ShopDomain:        finalDomain,
		ShopName:          shopName,
		PrimaryLocationID: shopInfo.PrimaryLocationID,
		AccessToken:       tok,
	})
}

type shopifyOAuthStatePayload struct {
	SellerID      string `json:"s"`
	SellerStoreID string `json:"st"`
	ShopDomain    string `json:"sh"`
	ReturnPath    string `json:"r"`
	IssuedAt      int64  `json:"iat"`
}

func signShopifyState(secret string, p shopifyOAuthStatePayload) (string, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(b)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("shopify-oauth-state|" + enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return enc + "." + sig, nil
}

func verifyShopifyState(secret, token string) (shopifyOAuthStatePayload, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 {
		return shopifyOAuthStatePayload{}, ErrInvalidOAuthState
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("shopify-oauth-state|" + parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return shopifyOAuthStatePayload{}, ErrInvalidOAuthState
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return shopifyOAuthStatePayload{}, ErrInvalidOAuthState
	}
	var p shopifyOAuthStatePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return shopifyOAuthStatePayload{}, ErrInvalidOAuthState
	}
	if time.Since(time.Unix(p.IssuedAt, 0)) > 15*time.Minute {
		return shopifyOAuthStatePayload{}, ErrInvalidOAuthState
	}
	return p, nil
}

func (s *shopifyChannel) StartShopifyOAuth(ctx context.Context, sellerID, sellerStoreID, shopDomain, returnPath, redirectURL string) (string, string, error) {
	gw, err := s.shopifyGateway()
	if err != nil {
		return "", "", err
	}
	normDomain, err := gw.NormalizeShopDomain(shopDomain)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if _, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, sellerStoreID); err != nil {
		return "", "", err
	}
	cfg, _, raw, err := s.resolveShopifyConfig(ctx, sellerID)
	if err != nil {
		return "", "", err
	}
	if !cfg.Configured() {
		return "", "", ErrShopifyNotConfigured
	}
	cb := strings.TrimSpace(redirectURL)
	if cb == "" {
		cb = strings.TrimSpace(raw.OAuthCallbackURL)
	}
	state, err := signShopifyState(cfg.ClientSecret, shopifyOAuthStatePayload{
		SellerID:      sellerID,
		SellerStoreID: sellerStoreID,
		ShopDomain:    normDomain,
		ReturnPath:    SafeReturnPath(returnPath),
		IssuedAt:      s.now().Unix(),
	})
	if err != nil {
		return "", "", err
	}
	authURL, err := gw.AuthorizationURL(normDomain, cfg.ClientID, cfg.Scopes, cb, state)
	if err != nil {
		return "", "", err
	}
	return authURL, state, nil
}

func (s *shopifyChannel) HandleShopifyCallback(ctx context.Context, query url.Values, cookieState string) (CallbackResult, error) {
	stateParam := strings.TrimSpace(query.Get("state"))
	if stateParam == "" || strings.TrimSpace(cookieState) == "" || stateParam != cookieState {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	parts := strings.Split(stateParam, ".")
	if len(parts) != 2 {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	rawJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	var peek shopifyOAuthStatePayload
	if err := json.Unmarshal(rawJSON, &peek); err != nil || peek.SellerID == "" || peek.SellerStoreID == "" {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	cfg, _, _, err := s.resolveShopifyConfig(ctx, peek.SellerID)
	if err != nil {
		return CallbackResult{}, err
	}
	if !cfg.Configured() {
		return CallbackResult{}, ErrShopifyNotConfigured
	}
	verified, err := verifyShopifyState(cfg.ClientSecret, stateParam)
	if err != nil {
		return CallbackResult{}, err
	}
	gw := s.shopifyGW // set: resolveShopifyConfig succeeded
	if query.Get("hmac") != "" && !gw.VerifyOAuthQueryHMAC(cfg.ClientSecret, query) {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	shopDomain := verified.ShopDomain
	if qShop := strings.TrimSpace(query.Get("shop")); qShop != "" {
		normQ, err := gw.NormalizeShopDomain(qShop)
		if err != nil || (shopDomain != "" && normQ != shopDomain) {
			return CallbackResult{}, ErrInvalidOAuthState
		}
		shopDomain = normQ
	}
	acc, err := s.ExchangeShopifyCode(ctx, verified.SellerID, verified.SellerStoreID, shopDomain, query.Get("code"))
	if err != nil {
		return CallbackResult{}, err
	}
	return CallbackResult{Account: acc, ReturnPath: verified.ReturnPath}, nil
}

func (s *shopifyChannel) ExchangeShopifyCode(ctx context.Context, sellerID, sellerStoreID, shopDomain, authCode string) (ChannelAccountView, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return ChannelAccountView{}, ErrCredentialStoreDisabled
	}
	gw, err := s.shopifyGateway()
	if err != nil {
		return ChannelAccountView{}, err
	}
	normDomain, err := gw.NormalizeShopDomain(shopDomain)
	if err != nil {
		return ChannelAccountView{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	authCode = strings.TrimSpace(authCode)
	if authCode == "" {
		return ChannelAccountView{}, fmt.Errorf("%w: authorization code wajib diisi", ErrInvalidInput)
	}
	if _, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, sellerStoreID); err != nil {
		return ChannelAccountView{}, err
	}
	cfg, _, _, err := s.resolveShopifyConfig(ctx, sellerID)
	if err != nil {
		return ChannelAccountView{}, err
	}
	if !cfg.Configured() {
		return ChannelAccountView{}, ErrShopifyNotConfigured
	}
	tok, err := gw.ExchangeToken(ctx, cfg, normDomain, authCode)
	if err != nil {
		return ChannelAccountView{}, err
	}
	shopInfo, err := gw.GetShop(ctx, cfg, ShopifyShopAuth{
		ShopDomain:  normDomain,
		AccessToken: tok.AccessToken,
	})
	if err != nil {
		return ChannelAccountView{}, err
	}
	shopID := normDomain
	if shopInfo.ID > 0 {
		shopID = fmt.Sprintf("%d", shopInfo.ID)
	}
	shopName := strings.TrimSpace(shopInfo.Name)
	if shopName == "" {
		shopName = normDomain
	}
	return shRepo.UpsertConnectedShopifyAccount(ctx, ConnectShopifyParams{
		SellerID:          sellerID,
		SellerStoreID:     sellerStoreID,
		ShopID:            shopID,
		ShopDomain:        normDomain,
		ShopName:          shopName,
		PrimaryLocationID: shopInfo.PrimaryLocationID,
		AccessToken:       tok.AccessToken,
		Scopes:            tok.Scope,
	})
}

// SyncShopifyAccount pulls Products, Variants/SKUs, Inventory Quantities, and Orders
// from Shopify Admin API into PostgreSQL.
func (s *shopifyChannel) SyncShopifyAccount(ctx context.Context, sellerID, channelAccountID string, daysBack int) (SyncSummary, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return SyncSummary{}, ErrCredentialStoreDisabled
	}
	if daysBack <= 0 || daysBack > 180 {
		daysBack = defaultSyncDaysBack
	}
	gw, err := s.shopifyGateway()
	if err != nil {
		return SyncSummary{}, err
	}

	intStoreID, sellerStoreID, shopName, shopDomain, err := shRepo.GetShopifyAccountAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return SyncSummary{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, intStoreID)
	if err != nil {
		return SyncSummary{}, err
	}

	cfg, _, _, _ := s.resolveShopifyConfig(ctx, sellerID)
	auth := ShopifyShopAuth{
		ShopDomain:  shopDomain,
		AccessToken: cred.AccessToken,
	}

	items, catalogTruncated, err := gw.Catalog(ctx, cfg, auth)
	if err != nil {
		return SyncSummary{}, err
	}

	productsCount, variantsCount, err := s.repo.UpsertSyncedCatalog(ctx, sellerID, sellerStoreID, channelAccountID, intStoreID, items)
	if err != nil {
		return SyncSummary{}, err
	}

	var warnings []string
	if catalogTruncated {
		warnings = append(warnings, "Katalog Shopify melebihi batas halaman; hanya sebagian produk yang tersinkron.")
	}
	var ordersSynced int
	createdMin := s.now().Add(-time.Duration(daysBack) * 24 * time.Hour)
	ordersIn, orderWarnings, ordersTruncated, oErr := gw.OrdersCreatedSince(ctx, cfg, auth, createdMin)
	if ordersTruncated {
		warnings = append(warnings, "Pesanan Shopify melebihi batas halaman; hanya sebagian pesanan yang tersinkron.")
	}
	if oErr != nil {
		warnings = append(warnings, "Pesanan belum tersinkron (pastikan scope read_orders aktif): "+oErr.Error())
	} else if len(ordersIn) > 0 {
		warnings = append(warnings, orderWarnings...)
		if cnt, upErr := shRepo.UpsertSyncedShopifyOrders(ctx, sellerID, sellerStoreID, channelAccountID, ordersIn); upErr != nil {
			warnings = append(warnings, "Gagal menyimpan sebagian pesanan Shopify: "+upErr.Error())
		} else {
			ordersSynced = cnt
		}
	}

	if err := s.repo.TouchChannelSynced(ctx, sellerID, channelAccountID, intStoreID); err != nil {
		return SyncSummary{}, err
	}

	return SyncSummary{
		ChannelAccountID: channelAccountID,
		ShopName:         shopName,
		ProductsSynced:   productsCount,
		VariantsSynced:   variantsCount,
		OrdersSynced:     ordersSynced,
		Warnings:         warnings,
		SyncedAt:         s.now(),
	}, nil
}

// VerifyAndHandleShopifyWebhook validates X-Shopify-Hmac-Sha256 and queues
// orders/* topics in channel_order_events; the worker fetches the order
// (ProcessOrderEvents). The request does no Shopify API call, so it answers
// fast, and a redelivered webhook (same X-Shopify-Webhook-Id) is a no-op.
// products/* and inventory_levels/* are acknowledged: catalog changes come in
// through the catalog sync.
func (s *shopifyChannel) VerifyAndHandleShopifyWebhook(ctx context.Context, shopDomain, topic, webhookID, hmacHeader string, body []byte) error {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return ErrCredentialStoreDisabled
	}
	gw, err := s.shopifyGateway()
	if err != nil {
		return err
	}
	normDomain, err := gw.NormalizeShopDomain(shopDomain)
	if err != nil {
		return ErrInvalidInput
	}
	sellerID, _, found, err := shRepo.FindShopifyAccountByDomain(ctx, normDomain)
	if err != nil || !found {
		return ErrAccountNotFound
	}
	cfg, _, _, err := s.resolveShopifyConfig(ctx, sellerID)
	if err != nil {
		return err
	}
	secret := strings.TrimSpace(cfg.ClientSecret)
	if secret == "" {
		secret = strings.TrimSpace(os.Getenv("SHOPIFY_WEBHOOK_SECRET"))
	}
	if secret == "" || !gw.VerifyWebhookHMAC(secret, body, hmacHeader) {
		return ErrInvalidOAuthState
	}
	if !strings.HasPrefix(topic, "orders/") {
		return nil
	}
	var payload struct {
		ID        int64      `json:"id"`
		UpdatedAt *time.Time `json:"updated_at"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.ID <= 0 {
		return nil // nothing to act on
	}
	if strings.TrimSpace(webhookID) == "" {
		// Older deliveries without the header: derive a stable key.
		webhookID = fmt.Sprintf("%s|%d|%s", topic, payload.ID, updatedAtKey(payload.UpdatedAt))
	}
	return shRepo.QueueShopifyOrderEvent(ctx, sellerID, normDomain, webhookID, strconv.FormatInt(payload.ID, 10), topic, payload.UpdatedAt)
}

func updatedAtKey(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
