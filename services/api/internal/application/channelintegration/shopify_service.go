package channelintegration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/providers/shopify"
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
	ExternalOrderSN string
	ExternalStatus  string
	CanonicalStatus string
	OrderDate       time.Time
	Currency        string
	BuyerPaidAmount float64
	BuyerMasked     string
	ShippingCity    string
	ShippingProv    string
	PaymentMethod   string
	RawPayload      []byte
	Items           []SyncedShopifyOrderItemInput
}

type ShopifyRepository interface {
	GetShopifyPartnerConfig(ctx context.Context, sellerID string) (SellerShopifyConfig, bool, error)
	SaveShopifyPartnerConfig(ctx context.Context, in SaveShopifyConfigInput) (SellerShopifyConfig, error)
	UpsertConnectedShopifyAccount(ctx context.Context, p ConnectShopifyParams) (ChannelAccountView, error)
	GetShopifyAccountAuth(ctx context.Context, sellerID, channelAccountID string) (integrationStoreID, sellerStoreID, shopName, shopDomain string, err error)
	FindShopifyAccountByDomain(ctx context.Context, shopDomain string) (sellerID, channelAccountID string, found bool, err error)
	UpsertSyncedShopifyOrders(ctx context.Context, sellerID, sellerStoreID, channelAccountID string, orders []SyncedShopifyOrderInput) (int, error)
}

func (s *Service) WithShopifySupport(repo ShopifyRepository) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shopifyRepo = repo
	return s
}

func (s *Service) resolveShopifyConfig(ctx context.Context, sellerID string) (shopify.Config, string, SellerShopifyConfig, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()

	envCfg := shopify.LoadConfigFromEnv()
	envCallback := strings.TrimSpace(os.Getenv("SHOPIFY_OAUTH_CALLBACK_URL"))

	if shRepo != nil && strings.TrimSpace(sellerID) != "" {
		dbCfg, ok, err := shRepo.GetShopifyPartnerConfig(ctx, sellerID)
		if err != nil {
			return shopify.Config{}, "", SellerShopifyConfig{}, err
		}
		if ok && strings.TrimSpace(dbCfg.ClientID) != "" && strings.TrimSpace(dbCfg.ClientSecret) != "" {
			ver := strings.TrimSpace(dbCfg.APIVersion)
			if ver == "" {
				ver = shopify.DefaultAPIVersion
			}
			scopes := strings.TrimSpace(dbCfg.Scopes)
			if scopes == "" {
				scopes = shopify.DefaultScopes
			}
			return shopify.Config{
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
		return shopify.Config{APIVersion: shopify.DefaultAPIVersion, Scopes: shopify.DefaultScopes}, "CUSTOM_APP_READY", dbCfg, nil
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
	return shopify.Config{APIVersion: shopify.DefaultAPIVersion, Scopes: shopify.DefaultScopes}, "CUSTOM_APP_READY", SellerShopifyConfig{}, nil
}

func (s *Service) ShopifyConfigStatus(ctx context.Context, sellerID string) (ShopifyConfigStatus, error) {
	cfg, source, raw, err := s.resolveShopifyConfig(ctx, sellerID)
	if err != nil {
		return ShopifyConfigStatus{}, err
	}
	scopes := strings.TrimSpace(raw.Scopes)
	if scopes == "" {
		scopes = cfg.Scopes
	}
	if scopes == "" {
		scopes = shopify.DefaultScopes
	}
	ver := strings.TrimSpace(raw.APIVersion)
	if ver == "" {
		ver = cfg.APIVersion
	}
	if ver == "" {
		ver = shopify.DefaultAPIVersion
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

func (s *Service) SaveShopifyConfig(ctx context.Context, in SaveShopifyConfigInput) (ShopifyConfigStatus, error) {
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
	if in.Scopes == "" {
		in.Scopes = shopify.DefaultScopes
	}
	if in.APIVersion == "" {
		in.APIVersion = shopify.DefaultAPIVersion
	}
	if _, err := shRepo.SaveShopifyPartnerConfig(ctx, in); err != nil {
		return ShopifyConfigStatus{}, err
	}
	return s.ShopifyConfigStatus(ctx, in.SellerID)
}

// ConnectShopifyCustomApp connects a Shopify store directly using its *.myshopify.com domain
// and a Custom App Admin API Access Token (shpat_...), verifying live connectivity via /shop.json.
func (s *Service) ConnectShopifyCustomApp(ctx context.Context, sellerID, sellerStoreID, shopDomain, accessToken string) (ChannelAccountView, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return ChannelAccountView{}, ErrCredentialStoreDisabled
	}
	normDomain, err := shopify.NormalizeShopDomain(shopDomain)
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
	client := shopify.NewClient(cfg)
	shopInfo, err := client.GetShop(ctx, shopify.ShopAuth{
		ShopDomain:  normDomain,
		AccessToken: tok,
	})
	if err != nil {
		return ChannelAccountView{}, fmt.Errorf("%w: gagal memverifikasi toko Shopify (%s): %v", ErrInvalidInput, normDomain, err)
	}

	finalDomain := normDomain
	if d, dErr := shopify.NormalizeShopDomain(shopInfo.MyshopifyDomain); dErr == nil && d != "" {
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

func (s *Service) StartShopifyOAuth(ctx context.Context, sellerID, sellerStoreID, shopDomain, returnPath, redirectURL string) (string, string, error) {
	normDomain, err := shopify.NormalizeShopDomain(shopDomain)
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
	authURL, err := shopify.AuthorizationURL(normDomain, cfg.ClientID, cfg.Scopes, cb, state)
	if err != nil {
		return "", "", err
	}
	return authURL, state, nil
}

func (s *Service) HandleShopifyCallback(ctx context.Context, query url.Values, cookieState string) (CallbackResult, error) {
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
	if query.Get("hmac") != "" && !shopify.VerifyOAuthQueryHMAC(cfg.ClientSecret, query) {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	shopDomain := verified.ShopDomain
	if qShop := strings.TrimSpace(query.Get("shop")); qShop != "" {
		normQ, err := shopify.NormalizeShopDomain(qShop)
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

func (s *Service) ExchangeShopifyCode(ctx context.Context, sellerID, sellerStoreID, shopDomain, authCode string) (ChannelAccountView, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return ChannelAccountView{}, ErrCredentialStoreDisabled
	}
	normDomain, err := shopify.NormalizeShopDomain(shopDomain)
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
	client := shopify.NewClient(cfg)
	tok, err := client.ExchangeToken(ctx, normDomain, authCode)
	if err != nil {
		return ChannelAccountView{}, err
	}
	shopInfo, err := client.GetShop(ctx, shopify.ShopAuth{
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

func mapShopifyOrderStatus(finStatus string, fulfillStatus *string, cancelledAt *time.Time) (canonical, external string) {
	fin := strings.ToLower(strings.TrimSpace(finStatus))
	ful := ""
	if fulfillStatus != nil {
		ful = strings.ToLower(strings.TrimSpace(*fulfillStatus))
	}
	ext := strings.ToUpper(fin)
	if ful != "" {
		ext = ext + "/" + strings.ToUpper(ful)
	}
	if ext == "" {
		ext = "OPEN"
	}
	if cancelledAt != nil && !cancelledAt.IsZero() {
		return "CANCELLED", "CANCELLED"
	}
	switch fin {
	case "refunded", "voided":
		return "CANCELLED", ext
	case "pending", "authorized":
		return "UNPAID", ext
	}
	switch ful {
	case "fulfilled":
		return "COMPLETED", ext
	case "partial":
		return "SHIPPED", ext
	default:
		return "READY_TO_SHIP", ext
	}
}

func stripShopifyHTML(raw string) string {
	if raw == "" {
		return ""
	}
	var out strings.Builder
	inTag := false
	for _, r := range raw {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			continue
		}
		if !inTag {
			out.WriteRune(r)
		}
	}
	return strings.TrimSpace(out.String())
}

// SyncShopifyAccount pulls Products, Variants/SKUs, Inventory Quantities, and Orders
// from Shopify Admin API into PostgreSQL.
func (s *Service) SyncShopifyAccount(ctx context.Context, sellerID, channelAccountID string, daysBack int) (SyncSummary, error) {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return SyncSummary{}, ErrCredentialStoreDisabled
	}
	if daysBack <= 0 || daysBack > 180 {
		daysBack = defaultSyncDaysBack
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
	client := shopify.NewClient(cfg)
	auth := shopify.ShopAuth{
		ShopDomain:  shopDomain,
		AccessToken: cred.AccessToken,
	}

	products, err := client.ListProducts(ctx, auth, 250)
	if err != nil {
		return SyncSummary{}, err
	}

	items := make([]SyncedProductInput, 0, len(products))
	for _, prod := range products {
		var mainImg string
		if prod.Image != nil {
			mainImg = strings.TrimSpace(prod.Image.Src)
		}
		imgURLs := make([]string, 0, len(prod.Images))
		for _, im := range prod.Images {
			if u := strings.TrimSpace(im.Src); u != "" {
				imgURLs = append(imgURLs, u)
				if mainImg == "" {
					mainImg = u
				}
			}
		}

		vars := make([]SyncedVariantInput, 0, len(prod.Variants))
		parentSKU := ""
		parentWeight := 0
		for _, v := range prod.Variants {
			vTitle := strings.TrimSpace(v.Title)
			if strings.EqualFold(vTitle, "Default Title") {
				vTitle = ""
			}
			vSKU := strings.TrimSpace(v.SKU)
			if parentSKU == "" && vSKU != "" {
				parentSKU = vSKU
			}
			if parentWeight == 0 && v.Grams > 0 {
				parentWeight = v.Grams
			}
			price := shopify.ParseFloat(v.Price)
			origPrice := price
			if v.CompareAtPrice != nil {
				if cp := shopify.ParseFloat(*v.CompareAtPrice); cp > price {
					origPrice = cp
				}
			}
			vars = append(vars, SyncedVariantInput{
				ModelID:       v.ID,
				VariationName: vTitle,
				SKU:           vSKU,
				ExternalSKU:   vSKU,
				ImageURL:      mainImg,
				Price:         price,
				OrigPrice:     origPrice,
				WeightGrams:   v.Grams,
				Available:     max(0, v.InventoryQuantity),
			})
		}

		items = append(items, SyncedProductInput{
			ItemID:      prod.ID,
			ItemName:    strings.TrimSpace(prod.Title),
			Description: stripShopifyHTML(prod.BodyHTML),
			ImageURL:    mainImg,
			ImageURLs:   imgURLs,
			InternalSKU: parentSKU,
			ExternalSKU: parentSKU,
			BrandName:   strings.TrimSpace(prod.Vendor),
			Category:    strings.TrimSpace(prod.ProductType),
			WeightGrams: parentWeight,
			Variants:    vars,
		})
	}

	productsCount, variantsCount, err := s.repo.UpsertSyncedCatalog(ctx, sellerID, sellerStoreID, channelAccountID, intStoreID, items)
	if err != nil {
		return SyncSummary{}, err
	}

	var warnings []string
	var ordersSynced int
	createdMin := s.now().Add(-time.Duration(daysBack) * 24 * time.Hour)
	ordersResp, oErr := client.ListOrders(ctx, auth, createdMin, 250)
	if oErr != nil {
		warnings = append(warnings, "Pesanan belum tersinkron (pastikan scope read_orders aktif): "+oErr.Error())
	} else if len(ordersResp) > 0 {
		ordersIn := make([]SyncedShopifyOrderInput, 0, len(ordersResp))
		for _, ord := range ordersResp {
			orderSN := strings.TrimSpace(ord.Name)
			if orderSN == "" {
				orderSN = fmt.Sprintf("SHPF-%d", ord.ID)
			}
			canonStatus, extStatus := mapShopifyOrderStatus(ord.FinancialStatus, ord.FulfillmentStatus, ord.CancelledAt)
			buyerMasked := ""
			if ord.Customer != nil {
				full := strings.TrimSpace(ord.Customer.FirstName + " " + ord.Customer.LastName)
				if full == "" {
					full = ord.Customer.Email
				}
				buyerMasked = maskBuyerUsername(full)
			}
			var city, prov string
			if ord.ShippingAddress != nil {
				city = strings.TrimSpace(ord.ShippingAddress.City)
				prov = strings.TrimSpace(ord.ShippingAddress.Province)
			}
			rawBytes, _ := json.Marshal(ord)

			lineItems := make([]SyncedShopifyOrderItemInput, 0, len(ord.LineItems))
			for _, li := range ord.LineItems {
				unitPrice := shopify.ParseFloat(li.Price)
				disc := shopify.ParseFloat(li.TotalDiscount)
				qty := max(1, li.Quantity)
				dealUnit := math.Max(0, unitPrice-(disc/float64(qty)))
				vTitle := strings.TrimSpace(li.VariantTitle)
				if strings.EqualFold(vTitle, "Default Title") {
					vTitle = ""
				}
				var pIDStr, vIDStr string
				if li.ProductID > 0 {
					pIDStr = fmt.Sprintf("%d", li.ProductID)
				}
				if li.VariantID > 0 {
					vIDStr = fmt.Sprintf("%d", li.VariantID)
				}
				lineItems = append(lineItems, SyncedShopifyOrderItemInput{
					ProductID:      pIDStr,
					VariantID:      vIDStr,
					SKUCode:        strings.TrimSpace(li.SKU),
					ProductName:    strings.TrimSpace(li.Title),
					VariantName:    vTitle,
					Quantity:       qty,
					OriginalPrice:  unitPrice,
					DealPrice:      dealUnit,
					SellerDiscount: disc,
				})
			}

			ordersIn = append(ordersIn, SyncedShopifyOrderInput{
				ExternalOrderSN: orderSN,
				ExternalStatus:  extStatus,
				CanonicalStatus: canonStatus,
				OrderDate:       ord.CreatedAt,
				Currency:        strings.TrimSpace(ord.Currency),
				BuyerPaidAmount: shopify.ParseFloat(ord.TotalPrice),
				BuyerMasked:     buyerMasked,
				ShippingCity:    city,
				ShippingProv:    prov,
				PaymentMethod:   strings.TrimSpace(ord.Gateway),
				RawPayload:      rawBytes,
				Items:           lineItems,
			})
		}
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

// VerifyAndHandleShopifyWebhook validates X-Shopify-Hmac-Sha256 and triggers an incremental sync when matched.
func (s *Service) VerifyAndHandleShopifyWebhook(ctx context.Context, shopDomain, topic, hmacHeader string, body []byte) error {
	s.mu.RLock()
	shRepo := s.shopifyRepo
	s.mu.RUnlock()
	if shRepo == nil {
		return ErrCredentialStoreDisabled
	}
	normDomain, err := shopify.NormalizeShopDomain(shopDomain)
	if err != nil {
		return ErrInvalidInput
	}
	sellerID, accountID, found, err := shRepo.FindShopifyAccountByDomain(ctx, normDomain)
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
	if secret == "" || !shopify.VerifyWebhookHMAC(secret, body, hmacHeader) {
		return ErrInvalidOAuthState
	}
	// Trigger background refresh for order/product webhook topics.
	if strings.HasPrefix(topic, "orders/") || strings.HasPrefix(topic, "products/") || strings.HasPrefix(topic, "inventory_levels/") {
		_, _ = s.SyncShopifyAccount(ctx, sellerID, accountID, 14)
	}
	return nil
}
