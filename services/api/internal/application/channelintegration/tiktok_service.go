package channelintegration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/providers/tiktok"
)

var ErrTikTokNotConfigured = errors.New("kredensial TikTok Shop Partner Center (App Key & App Secret) belum dikonfigurasi")

// SellerTikTokConfig holds decrypted TikTok Shop Partner Center credentials.
type SellerTikTokConfig struct {
	SellerID         string
	AppKey           string
	AppSecret        string
	SecretVersion    int
	ServiceID        string
	APIBaseURL       string
	OAuthCallbackURL string
	UpdatedAt        *time.Time
}

func (c SellerTikTokConfig) String() string {
	return fmt.Sprintf("SellerTikTokConfig{SellerID:%s AppKey:%s Secret:[REDACTED]}", c.SellerID, c.AppKey)
}

type SaveTikTokConfigInput struct {
	SellerID         string
	ActorUserID      string
	AppKey           string
	AppSecret        string // empty preserves existing secret
	ServiceID        string
	APIBaseURL       string
	OAuthCallbackURL string
}

type TikTokConfigStatus struct {
	Configured          bool       `json:"configured"`
	ConfigSource        string     `json:"config_source"` // DATABASE | ENVIRONMENT | UNCONFIGURED
	AppKey              string     `json:"app_key"`
	AppSecretConfigured bool       `json:"app_secret_configured"`
	SecretVersion       int        `json:"secret_version"`
	ServiceID           string     `json:"service_id"`
	APIBaseURL          string     `json:"api_base_url"`
	OAuthCallbackURL    string     `json:"oauth_callback_url"`
	UpdatedAt           *time.Time `json:"updated_at,omitempty"`
}

type ConnectTikTokParams struct {
	SellerID         string
	SellerStoreID    string
	ShopID           string
	ShopCipher       string
	ShopName         string
	Region           string
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  *time.Time
	RefreshExpiresAt *time.Time
}

type TikTokRepository interface {
	GetTikTokPartnerConfig(ctx context.Context, sellerID string) (SellerTikTokConfig, bool, error)
	SaveTikTokPartnerConfig(ctx context.Context, in SaveTikTokConfigInput) (SellerTikTokConfig, error)
	UpsertConnectedTikTokAccount(ctx context.Context, p ConnectTikTokParams) (ChannelAccountView, error)
	GetTikTokRefreshToken(ctx context.Context, sellerID, channelAccountID string) (integrationStoreID, refreshToken, shopID, shopCipher string, err error)
	UpdateTikTokTokens(ctx context.Context, sellerID, integrationStoreID, accessToken, refreshToken string, accessExp, refreshExp *time.Time) error
}

func (s *Service) WithTikTokSupport(repo TikTokRepository) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tiktokRepo = repo
	return s
}

func (s *Service) resolveTikTokConfig(ctx context.Context, sellerID string) (tiktok.Config, string, SellerTikTokConfig, error) {
	s.mu.RLock()
	tRepo := s.tiktokRepo
	s.mu.RUnlock()

	envCfg := tiktok.LoadConfigFromEnv()
	envServiceID := strings.TrimSpace(os.Getenv("TIKTOK_SERVICE_ID"))
	envCallback := strings.TrimSpace(os.Getenv("TIKTOK_OAUTH_CALLBACK_URL"))

	if tRepo != nil && strings.TrimSpace(sellerID) != "" {
		dbCfg, ok, err := tRepo.GetTikTokPartnerConfig(ctx, sellerID)
		if err != nil {
			return tiktok.Config{}, "", SellerTikTokConfig{}, err
		}
		if ok && strings.TrimSpace(dbCfg.AppKey) != "" && strings.TrimSpace(dbCfg.AppSecret) != "" {
			baseURL := strings.TrimSpace(dbCfg.APIBaseURL)
			if baseURL == "" {
				baseURL = tiktok.DefaultBaseURL
			}
			return tiktok.Config{
				AppKey:    strings.TrimSpace(dbCfg.AppKey),
				AppSecret: strings.TrimSpace(dbCfg.AppSecret),
				BaseURL:   strings.TrimRight(baseURL, "/"),
			}, "DATABASE", dbCfg, nil
		}
		if envCfg.Configured() {
			return envCfg, "ENVIRONMENT", SellerTikTokConfig{
				SellerID:         sellerID,
				AppKey:           envCfg.AppKey,
				AppSecret:        envCfg.AppSecret,
				ServiceID:        envServiceID,
				APIBaseURL:       envCfg.BaseURL,
				OAuthCallbackURL: envCallback,
			}, nil
		}
		return tiktok.Config{}, "UNCONFIGURED", dbCfg, nil
	}

	if envCfg.Configured() {
		return envCfg, "ENVIRONMENT", SellerTikTokConfig{
			SellerID:         sellerID,
			AppKey:           envCfg.AppKey,
			AppSecret:        envCfg.AppSecret,
			ServiceID:        envServiceID,
			APIBaseURL:       envCfg.BaseURL,
			OAuthCallbackURL: envCallback,
		}, nil
	}
	return tiktok.Config{}, "UNCONFIGURED", SellerTikTokConfig{APIBaseURL: tiktok.DefaultBaseURL}, nil
}

func (s *Service) TikTokConfigStatus(ctx context.Context, sellerID string) (TikTokConfigStatus, error) {
	cfg, source, raw, err := s.resolveTikTokConfig(ctx, sellerID)
	if err != nil {
		return TikTokConfigStatus{}, err
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = raw.APIBaseURL
	}
	if baseURL == "" {
		baseURL = tiktok.DefaultBaseURL
	}
	return TikTokConfigStatus{
		Configured:          cfg.Configured(),
		ConfigSource:        source,
		AppKey:              raw.AppKey,
		AppSecretConfigured: strings.TrimSpace(raw.AppSecret) != "",
		SecretVersion:       raw.SecretVersion,
		ServiceID:           raw.ServiceID,
		APIBaseURL:          baseURL,
		OAuthCallbackURL:    raw.OAuthCallbackURL,
		UpdatedAt:           raw.UpdatedAt,
	}, nil
}

func (s *Service) SaveTikTokConfig(ctx context.Context, in SaveTikTokConfigInput) (TikTokConfigStatus, error) {
	s.mu.RLock()
	tRepo := s.tiktokRepo
	s.mu.RUnlock()
	if tRepo == nil {
		return TikTokConfigStatus{}, ErrCredentialStoreDisabled
	}
	in.SellerID = strings.TrimSpace(in.SellerID)
	in.AppKey = strings.TrimSpace(in.AppKey)
	in.AppSecret = strings.TrimSpace(in.AppSecret)
	in.ServiceID = strings.TrimSpace(in.ServiceID)
	in.APIBaseURL = strings.TrimSpace(in.APIBaseURL)
	in.OAuthCallbackURL = strings.TrimSpace(in.OAuthCallbackURL)
	if in.SellerID == "" || in.AppKey == "" {
		return TikTokConfigStatus{}, fmt.Errorf("%w: app_key wajib diisi", ErrInvalidInput)
	}
	if in.APIBaseURL == "" {
		in.APIBaseURL = tiktok.DefaultBaseURL
	}
	if _, err := tRepo.SaveTikTokPartnerConfig(ctx, in); err != nil {
		return TikTokConfigStatus{}, err
	}
	return s.TikTokConfigStatus(ctx, in.SellerID)
}

type tiktokOAuthStatePayload struct {
	SellerID      string `json:"s"`
	SellerStoreID string `json:"st"`
	ReturnPath    string `json:"r"`
	IssuedAt      int64  `json:"iat"`
}

func signTikTokState(secret string, p tiktokOAuthStatePayload) (string, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(b)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("tiktok-oauth-state|" + enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return enc + "." + sig, nil
}

func verifyTikTokState(secret, token string) (tiktokOAuthStatePayload, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 {
		return tiktokOAuthStatePayload{}, ErrInvalidOAuthState
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("tiktok-oauth-state|" + parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return tiktokOAuthStatePayload{}, ErrInvalidOAuthState
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return tiktokOAuthStatePayload{}, ErrInvalidOAuthState
	}
	var p tiktokOAuthStatePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return tiktokOAuthStatePayload{}, ErrInvalidOAuthState
	}
	if time.Since(time.Unix(p.IssuedAt, 0)) > 15*time.Minute {
		return tiktokOAuthStatePayload{}, ErrInvalidOAuthState
	}
	return p, nil
}

func (s *Service) StartTikTokOAuth(ctx context.Context, sellerID, sellerStoreID, returnPath, redirectURL string) (string, string, error) {
	if _, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, sellerStoreID); err != nil {
		return "", "", err
	}
	cfg, _, raw, err := s.resolveTikTokConfig(ctx, sellerID)
	if err != nil {
		return "", "", err
	}
	if !cfg.Configured() {
		return "", "", ErrTikTokNotConfigured
	}
	cb := strings.TrimSpace(redirectURL)
	if cb == "" {
		cb = strings.TrimSpace(raw.OAuthCallbackURL)
	}
	state, err := signTikTokState(cfg.AppSecret, tiktokOAuthStatePayload{
		SellerID:      sellerID,
		SellerStoreID: sellerStoreID,
		ReturnPath:    SafeReturnPath(returnPath),
		IssuedAt:      s.now().Unix(),
	})
	if err != nil {
		return "", "", err
	}
	return tiktok.AuthorizationURL(cfg.AppKey, raw.ServiceID, state, cb), state, nil
}

func (s *Service) HandleTikTokCallback(ctx context.Context, stateParam, cookieState, authCode string) (CallbackResult, error) {
	if strings.TrimSpace(stateParam) == "" || strings.TrimSpace(cookieState) == "" || stateParam != cookieState {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	parts := strings.Split(strings.TrimSpace(stateParam), ".")
	if len(parts) != 2 {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	rawJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	var peek tiktokOAuthStatePayload
	if err := json.Unmarshal(rawJSON, &peek); err != nil || peek.SellerID == "" || peek.SellerStoreID == "" {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	cfg, _, _, err := s.resolveTikTokConfig(ctx, peek.SellerID)
	if err != nil {
		return CallbackResult{}, err
	}
	if !cfg.Configured() {
		return CallbackResult{}, ErrTikTokNotConfigured
	}
	verified, err := verifyTikTokState(cfg.AppSecret, stateParam)
	if err != nil {
		return CallbackResult{}, err
	}
	acc, err := s.ExchangeTikTokCode(ctx, verified.SellerID, verified.SellerStoreID, authCode)
	if err != nil {
		return CallbackResult{}, err
	}
	return CallbackResult{Account: acc, ReturnPath: verified.ReturnPath}, nil
}

func (s *Service) ExchangeTikTokCode(ctx context.Context, sellerID, sellerStoreID, authCode string) (ChannelAccountView, error) {
	s.mu.RLock()
	tRepo := s.tiktokRepo
	s.mu.RUnlock()
	if tRepo == nil {
		return ChannelAccountView{}, ErrCredentialStoreDisabled
	}
	authCode = strings.TrimSpace(authCode)
	if authCode == "" {
		return ChannelAccountView{}, fmt.Errorf("%w: authorization code wajib diisi", ErrInvalidInput)
	}
	if _, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, sellerStoreID); err != nil {
		return ChannelAccountView{}, err
	}
	cfg, _, _, err := s.resolveTikTokConfig(ctx, sellerID)
	if err != nil {
		return ChannelAccountView{}, err
	}
	if !cfg.Configured() {
		return ChannelAccountView{}, ErrTikTokNotConfigured
	}
	client := tiktok.NewClient(cfg)
	tok, err := client.ExchangeToken(ctx, authCode)
	if err != nil {
		return ChannelAccountView{}, err
	}
	shops, err := client.GetAuthorizedShops(ctx, tok.AccessToken)
	if err != nil {
		return ChannelAccountView{}, err
	}
	if len(shops) == 0 {
		return ChannelAccountView{}, fmt.Errorf("%w: tidak ada toko TikTok Shop yang diotorisasi", ErrInvalidInput)
	}

	var accessExp, refreshExp *time.Time
	if tok.AccessTokenExpireIn > 0 {
		t := time.Unix(tok.AccessTokenExpireIn, 0).UTC()
		accessExp = &t
	}
	if tok.RefreshTokenExpireIn > 0 {
		t := time.Unix(tok.RefreshTokenExpireIn, 0).UTC()
		refreshExp = &t
	}

	var lastAcc ChannelAccountView
	for _, sh := range shops {
		acc, err := tRepo.UpsertConnectedTikTokAccount(ctx, ConnectTikTokParams{
			SellerID:         sellerID,
			SellerStoreID:    sellerStoreID,
			ShopID:           sh.ID,
			ShopCipher:       sh.Cipher,
			ShopName:         sh.Name,
			Region:           sh.Region,
			AccessToken:      tok.AccessToken,
			RefreshToken:     tok.RefreshToken,
			AccessExpiresAt:  accessExp,
			RefreshExpiresAt: refreshExp,
		})
		if err != nil {
			return ChannelAccountView{}, err
		}
		lastAcc = acc
	}
	return lastAcc, nil
}

func (s *Service) RefreshTikTokToken(ctx context.Context, sellerID, channelAccountID string) error {
	s.mu.RLock()
	tRepo := s.tiktokRepo
	s.mu.RUnlock()
	if tRepo == nil {
		return ErrCredentialStoreDisabled
	}
	cfg, _, _, err := s.resolveTikTokConfig(ctx, sellerID)
	if err != nil {
		return err
	}
	if !cfg.Configured() {
		return ErrTikTokNotConfigured
	}
	intStoreID, refreshTok, _, _, err := tRepo.GetTikTokRefreshToken(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(refreshTok) == "" {
		return fmt.Errorf("%w: refresh token tidak tersedia; silakan hubungkan ulang toko TikTok Shop", ErrInvalidInput)
	}
	client := tiktok.NewClient(cfg)
	tok, err := client.RefreshToken(ctx, refreshTok)
	if err != nil {
		return err
	}
	var accessExp, refreshExp *time.Time
	if tok.AccessTokenExpireIn > 0 {
		t := time.Unix(tok.AccessTokenExpireIn, 0).UTC()
		accessExp = &t
	}
	if tok.RefreshTokenExpireIn > 0 {
		t := time.Unix(tok.RefreshTokenExpireIn, 0).UTC()
		refreshExp = &t
	}
	return tRepo.UpdateTikTokTokens(ctx, sellerID, intStoreID, tok.AccessToken, tok.RefreshToken, accessExp, refreshExp)
}

func (s *Service) SyncTikTokAccount(ctx context.Context, sellerID, channelAccountID string) (SyncSummary, error) {
	s.mu.RLock()
	tRepo := s.tiktokRepo
	s.mu.RUnlock()
	if tRepo == nil {
		return SyncSummary{}, ErrCredentialStoreDisabled
	}
	cfg, _, _, err := s.resolveTikTokConfig(ctx, sellerID)
	if err != nil {
		return SyncSummary{}, err
	}
	if !cfg.Configured() {
		return SyncSummary{}, ErrTikTokNotConfigured
	}
	intStoreID, _, shopID, shopCipher, err := tRepo.GetTikTokRefreshToken(ctx, sellerID, channelAccountID)
	if err != nil {
		return SyncSummary{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, intStoreID)
	if err != nil {
		return SyncSummary{}, err
	}
	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return SyncSummary{}, err
	}
	var sellerStoreID, shopName string
	for _, a := range accounts {
		if a.ID == channelAccountID {
			sellerStoreID = a.SellerStoreID
			shopName = a.ShopName
			break
		}
	}

	client := tiktok.NewClient(cfg)
	auth := tiktok.ShopAuth{
		ShopID:      shopID,
		ShopCipher:  shopCipher,
		AccessToken: cred.AccessToken,
	}
	resp, err := client.SearchAllProducts(ctx, auth)
	if err != nil && !errors.Is(err, tiktok.ErrPageLimitReached) {
		return SyncSummary{}, err
	}

	items := make([]SyncedProductInput, 0, len(resp.Products))
	for _, prod := range resp.Products {
		itemID, _ := strconv.ParseInt(strings.TrimSpace(prod.ID), 10, 64)
		vars := make([]SyncedVariantInput, 0, len(prod.SKUs))
		for _, sku := range prod.SKUs {
			modelID, _ := strconv.ParseInt(strings.TrimSpace(sku.ID), 10, 64)
			vars = append(vars, SyncedVariantInput{
				ModelID:       modelID,
				VariationName: sku.SellerSKU,
				SKU:           sku.SellerSKU,
				ExternalSKU:   sku.SellerSKU,
			})
		}
		items = append(items, SyncedProductInput{
			ItemID:   itemID,
			ItemName: prod.Title,
			Variants: vars,
		})
	}
	productsCount, variantsCount, err := s.repo.UpsertSyncedCatalog(ctx, sellerID, sellerStoreID, channelAccountID, intStoreID, items)
	if err != nil {
		return SyncSummary{}, err
	}
	if err := s.repo.TouchChannelSynced(ctx, sellerID, channelAccountID, intStoreID); err != nil {
		return SyncSummary{}, err
	}
	return SyncSummary{
		ChannelAccountID: channelAccountID,
		ShopName:         shopName,
		ProductsSynced:   productsCount,
		VariantsSynced:   variantsCount,
		SyncedAt:         s.now(),
	}, nil
}
