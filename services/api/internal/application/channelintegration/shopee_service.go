package channelintegration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/ports/providers"
)

const (
	oauthStateTTL         = 10 * time.Minute
	defaultAccessTokenTTL = 4 * time.Hour
	defaultReturnPath     = "/integrations"
)

var storeCodePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,49}$`)

// ShopeeProvider abstracts the official Shopee Open Platform v2 client operations
// used by the Channel Integration Service.
type ShopeeProvider interface {
	AuthorizationURL(callbackURL, state string) (string, error)
	ExchangeCode(ctx context.Context, code string, shopID int64) (shopee.TokenResponse, error)
	RefreshAccessToken(ctx context.Context, refreshToken string, shopID int64) (shopee.TokenResponse, error)
	GetShopInfo(ctx context.Context, auth shopee.ShopAuth) (shopee.ShopInfo, error)
	VerifyPushSignature(callbackURL string, rawBody []byte, authorizationHeader string) bool
}

// LiveShopeeProvider adapts *shopee.Client and *shopee.Signer to ShopeeProvider.
type LiveShopeeProvider struct {
	Client *shopee.Client
	Signer *shopee.Signer
}

func (p LiveShopeeProvider) AuthorizationURL(callbackURL, state string) (string, error) {
	return p.Client.AuthorizationURL(callbackURL, state)
}

func (p LiveShopeeProvider) ExchangeCode(ctx context.Context, code string, shopID int64) (shopee.TokenResponse, error) {
	return p.Client.ExchangeCode(ctx, code, shopID)
}

func (p LiveShopeeProvider) RefreshAccessToken(ctx context.Context, refreshToken string, shopID int64) (shopee.TokenResponse, error) {
	return p.Client.RefreshAccessToken(ctx, refreshToken, shopID)
}

func (p LiveShopeeProvider) GetShopInfo(ctx context.Context, auth shopee.ShopAuth) (shopee.ShopInfo, error) {
	return p.Client.GetShopInfo(ctx, auth)
}

func (p LiveShopeeProvider) VerifyPushSignature(callbackURL string, rawBody []byte, authorizationHeader string) bool {
	return p.Signer.VerifyPushSignature(callbackURL, rawBody, authorizationHeader)
}

type CallbackResult struct {
	Account    ChannelAccountView
	ReturnPath string
}

type WebhookResult struct {
	Duplicate bool   `json:"duplicate"`
	EventType string `json:"event_type"`
	ShopID    int64  `json:"shop_id"`
}

// Service orchestrates Seller Store management and Shopee Open Platform v2
// OAuth authorization, encrypted Partner & Shop credential lifecycle, and webhook verification.
type Service struct {
	mu          sync.RWMutex
	cfg         shopee.AppConfig
	repo        Repository
	provider    ShopeeProvider // optional test double; when nil or LiveShopeeProvider, per-seller DB config builds its own client
	loopaCfg    LoopaPartnerConfig
	loopaGW     LoopaGateway
	loopaRepo   LoopaRepository
	loopaProv   LoopaProvider
	tiktokRepo  TikTokRepository
	tiktokGW    TikTokGateway
	shopifyRepo ShopifyRepository
	shopifyGW   ShopifyGateway
	logger      *slog.Logger
	now         func() time.Time
	// enabled is the marketplace integration switch, injected by the
	// composition root (WithIntegrationSwitch); nil means enabled.
	enabled func() bool
	// urls validates user-supplied URLs against SSRF (injected; fail-closed).
	urls URLPolicy
}

// URLPolicy is the port for validating URLs a seller types in (gateway base
// URLs, OAuth callbacks) against SSRF. The netguard package implements it.
type URLPolicy interface {
	ValidateGatewayURL(rawURL string) error
	ValidateOAuthCallbackURL(rawURL string) error
}

// errURLPolicyMissing keeps validation fail-closed when no policy is wired.
var errURLPolicyMissing = errors.New("url policy not configured")

// WithURLPolicy injects the SSRF URL policy.
func (s *Service) WithURLPolicy(p URLPolicy) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.urls = p
	return s
}

func (s *Service) urlPolicy() URLPolicy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.urls
}

func (s *Service) validateCallbackURL(raw string) error {
	p := s.urlPolicy()
	if p == nil {
		return errURLPolicyMissing
	}
	return p.ValidateOAuthCallbackURL(raw)
}

func (s *Service) validateGatewayURL(raw string) error {
	p := s.urlPolicy()
	if p == nil {
		return errURLPolicyMissing
	}
	return p.ValidateGatewayURL(raw)
}

// WithIntegrationSwitch injects the marketplace integration switch used by
// background order polling and webhook processing.
func (s *Service) WithIntegrationSwitch(enabled func() bool) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enabled = enabled
	return s
}

func (s *Service) integrationEnabled() bool {
	s.mu.RLock()
	fn := s.enabled
	s.mu.RUnlock()
	return fn == nil || fn()
}

func NewService(cfg shopee.AppConfig, repo Repository, provider ShopeeProvider, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		cfg:      cfg,
		repo:     repo,
		provider: provider,
		logger:   logger,
		now:      time.Now,
	}
}

func (s *Service) isTestProvider() bool {
	s.mu.RLock()
	p := s.provider
	s.mu.RUnlock()
	if p == nil {
		return false
	}
	_, isLive := p.(LiveShopeeProvider)
	return !isLive
}

// resolveSellerConfig loads the Seller's encrypted Shopee Partner configuration from
// PostgreSQL first, falling back to process environment defaults when no DB row exists.
func (s *Service) resolveSellerConfig(ctx context.Context, sellerID string) (shopee.AppConfig, ShopeeProvider, string, SellerPartnerConfig, error) {
	s.mu.RLock()
	baseCfg := s.cfg
	baseProv := s.provider
	s.mu.RUnlock()

	if baseCfg.Disabled {
		return baseCfg, nil, "DISABLED", SellerPartnerConfig{}, nil
	}

	if s.repo != nil && strings.TrimSpace(sellerID) != "" {
		dbCfg, found, err := s.repo.GetPartnerConfig(ctx, sellerID)
		if err != nil && !errors.Is(err, ErrCredentialStoreDisabled) {
			return shopee.AppConfig{}, nil, "", SellerPartnerConfig{}, err
		}
		if found {
			env := shopee.EnvProduction
			if strings.EqualFold(dbCfg.ActiveEnvironment, "STAGING") {
				env = shopee.EnvStaging
			}
			cbURL := strings.TrimSpace(dbCfg.OAuthCallbackURL)
			if cbURL == "" {
				cbURL = baseCfg.CallbackURL
			}
			appStatus := shopee.AppStatusLive
			if env == shopee.EnvStaging {
				appStatus = shopee.AppStatusTesting
			}
			merged := shopee.NewDualAppConfig(
				env,
				dbCfg.StagingPartnerID,
				dbCfg.StagingPartnerKey,
				dbCfg.ProductionPartnerID,
				dbCfg.ProductionPartnerKey,
				baseCfg.ProductionBaseURL,
				baseCfg.StagingBaseURL,
				cbURL,
				appStatus,
				baseCfg.GrantedPermissions,
			)
			if s.isTestProvider() {
				return merged, baseProv, "DATABASE", dbCfg, nil
			}
			if !merged.Configured() {
				return merged, nil, "DATABASE", dbCfg, nil
			}
			signer, err := shopee.NewSigner(merged.PartnerID, merged.PartnerKey())
			if err != nil {
				return merged, nil, "DATABASE", dbCfg, err
			}
			client, err := shopee.NewClient(merged.ActiveBaseURL(), nil, signer)
			if err != nil {
				return merged, nil, "DATABASE", dbCfg, err
			}
			return merged, LiveShopeeProvider{Client: client, Signer: signer}, "DATABASE", dbCfg, nil
		}
	}

	source := "UNCONFIGURED"
	if baseCfg.Configured() {
		source = "ENVIRONMENT"
		if baseProv == nil {
			if signer, err := shopee.NewSigner(baseCfg.PartnerID, baseCfg.PartnerKey()); err == nil {
				if client, err := shopee.NewClient(baseCfg.ActiveBaseURL(), nil, signer); err == nil {
					baseProv = LiveShopeeProvider{Client: client, Signer: signer}
				}
			}
		}
	}
	return baseCfg, baseProv, source, SellerPartnerConfig{}, nil
}

// SellerConfigStatus returns the Seller's safe, non-secret Shopee configuration status.
func (s *Service) SellerConfigStatus(ctx context.Context, sellerID string) (AppConfigStatus, error) {
	cfg, prov, source, dbRec, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return AppConfigStatus{}, err
	}
	perms := make([]string, len(cfg.GrantedPermissions))
	copy(perms, cfg.GrantedPermissions)
	if perms == nil {
		perms = []string{}
	}
	return AppConfigStatus{
		Configured:              cfg.Configured() && prov != nil,
		ConfigSource:            source,
		PartnerID:               cfg.PartnerID,
		PartnerKeyConfigured:    cfg.PartnerKey() != "",
		StagingPartnerID:        cfg.StagingPartnerID,
		StagingKeyConfigured:    cfg.StagingPartnerKey() != "",
		StagingKeyVersion:       dbRec.StagingKeyVersion,
		ProductionPartnerID:     cfg.ProductionPartnerID,
		ProductionKeyConfigured: cfg.ProductionPartnerKey() != "",
		ProductionKeyVersion:    dbRec.ProductionKeyVersion,
		Environment:             string(cfg.Environment),
		ActiveBaseURL:           cfg.ActiveBaseURL(),
		ProductionBaseURL:       cfg.ProductionBaseURL,
		StagingBaseURL:          cfg.StagingBaseURL,
		OAuthCallbackURL:        cfg.CallbackURL,
		ApplicationStatus:       string(cfg.ApplicationStatus),
		GrantedPermissions:      perms,
		UpdatedAt:               dbRec.UpdatedAt,
	}, nil
}

// ConfigStatus returns process-level non-secret configuration status (when no Seller context is present).
func (s *Service) ConfigStatus() AppConfigStatus {
	st, _ := s.SellerConfigStatus(context.Background(), "")
	return st
}

// SavePartnerConfig validates and persists Live Partner ID & Live API Partner Key
// (and optional Test/Staging credentials) encrypted with AES-256-GCM in PostgreSQL.
func (s *Service) SavePartnerConfig(ctx context.Context, in SavePartnerConfigInput) (AppConfigStatus, error) {
	in.SellerID = strings.TrimSpace(in.SellerID)
	if in.SellerID == "" {
		return AppConfigStatus{}, fmt.Errorf("%w: seller_id is required", ErrInvalidInput)
	}
	if in.ProductionPartnerID < 0 || in.StagingPartnerID < 0 {
		return AppConfigStatus{}, fmt.Errorf("%w: partner_id must be a positive integer", ErrInvalidInput)
	}
	if in.ProductionPartnerID == 0 && in.StagingPartnerID == 0 {
		return AppConfigStatus{}, fmt.Errorf("%w: minimal Live Partner ID atau Test Partner ID wajib diisi", ErrInvalidInput)
	}
	if cb := strings.TrimSpace(in.OAuthCallbackURL); cb != "" {
		if err := s.validateCallbackURL(cb); err != nil {
			return AppConfigStatus{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}

	env := strings.ToUpper(strings.TrimSpace(in.ActiveEnvironment))
	switch env {
	case "", "PRODUCTION", "PROD", "LIVE":
		in.ActiveEnvironment = "PRODUCTION"
	case "STAGING", "SANDBOX", "TEST":
		in.ActiveEnvironment = "STAGING"
	default:
		return AppConfigStatus{}, fmt.Errorf("%w: active_environment harus PRODUCTION atau STAGING", ErrInvalidInput)
	}

	// Ensure newly created Partner ID also supplies a Partner Key if none is stored yet.
	existing, found, err := s.repo.GetPartnerConfig(ctx, in.SellerID)
	if err != nil {
		return AppConfigStatus{}, err
	}
	if in.ActiveEnvironment == "PRODUCTION" {
		hasKey := strings.TrimSpace(in.ProductionPartnerKey) != "" || (found && existing.ProductionPartnerKey != "")
		if in.ProductionPartnerID <= 0 || !hasKey {
			return AppConfigStatus{}, fmt.Errorf("%w: Live Partner ID dan Live API Partner Key wajib diisi untuk environment PRODUCTION", ErrInvalidInput)
		}
	} else {
		hasKey := strings.TrimSpace(in.StagingPartnerKey) != "" || (found && existing.StagingPartnerKey != "")
		if in.StagingPartnerID <= 0 || !hasKey {
			return AppConfigStatus{}, fmt.Errorf("%w: Test Partner ID dan Test API Partner Key wajib diisi untuk environment STAGING", ErrInvalidInput)
		}
	}

	if _, err := s.repo.SavePartnerConfig(ctx, in); err != nil {
		return AppConfigStatus{}, err
	}
	return s.SellerConfigStatus(ctx, in.SellerID)
}

// SwitchSellerEnvironment switches the Seller's active Shopee environment in PostgreSQL
// (when stored in DB) or process memory fallback.
func (s *Service) SwitchSellerEnvironment(ctx context.Context, sellerID, actorUserID, target string) (AppConfigStatus, error) {
	var env shopee.Environment
	switch strings.ToUpper(strings.TrimSpace(target)) {
	case "STAGING", "SANDBOX", "TEST":
		env = shopee.EnvStaging
	case "PRODUCTION", "PROD", "LIVE":
		env = shopee.EnvProduction
	default:
		return AppConfigStatus{}, fmt.Errorf("%w: environment must be STAGING or PRODUCTION", ErrInvalidInput)
	}

	if s.repo != nil && strings.TrimSpace(sellerID) != "" {
		existing, found, err := s.repo.GetPartnerConfig(ctx, sellerID)
		if err != nil && !errors.Is(err, ErrCredentialStoreDisabled) {
			return AppConfigStatus{}, err
		}
		if found {
			if env == shopee.EnvProduction && (existing.ProductionPartnerID <= 0 || existing.ProductionPartnerKey == "") {
				return AppConfigStatus{}, fmt.Errorf("%w: Live Partner ID & Live API Partner Key belum disimpan di database", ErrNotConfigured)
			}
			if env == shopee.EnvStaging && (existing.StagingPartnerID <= 0 || existing.StagingPartnerKey == "") {
				return AppConfigStatus{}, fmt.Errorf("%w: Test Partner ID & Test API Partner Key belum disimpan di database", ErrNotConfigured)
			}
			if _, err := s.repo.SavePartnerConfig(ctx, SavePartnerConfigInput{
				SellerID:          sellerID,
				ActorUserID:       actorUserID,
				ActiveEnvironment: string(env),
			}); err != nil {
				return AppConfigStatus{}, err
			}
			return s.SellerConfigStatus(ctx, sellerID)
		}
	}

	s.mu.Lock()
	nextCfg := s.cfg.WithEnvironment(env)
	if !nextCfg.Configured() {
		s.mu.Unlock()
		return AppConfigStatus{}, ErrNotConfigured
	}
	signer, err := shopee.NewSigner(nextCfg.PartnerID, nextCfg.PartnerKey())
	if err != nil {
		s.mu.Unlock()
		return AppConfigStatus{}, err
	}
	client, err := shopee.NewClient(nextCfg.ActiveBaseURL(), nil, signer)
	if err != nil {
		s.mu.Unlock()
		return AppConfigStatus{}, err
	}
	s.cfg = nextCfg
	s.provider = LiveShopeeProvider{Client: client, Signer: signer}
	s.mu.Unlock()

	return s.SellerConfigStatus(ctx, sellerID)
}

// VerifyEnvironments tests both Staging (Test) and Production (Live) Partner
// credentials (resolved from PostgreSQL when sellerID is provided) directly against
// Shopee Open Platform v2 (/api/v2/public/get_shops_by_partner).
func (s *Service) VerifySellerEnvironments(ctx context.Context, sellerID string) ([]EnvironmentCheckResult, error) {
	baseCfg, _, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return nil, err
	}

	targets := []shopee.Environment{shopee.EnvProduction, shopee.EnvStaging}
	results := make([]EnvironmentCheckResult, 0, len(targets))
	for _, env := range targets {
		envCfg := baseCfg.WithEnvironment(env)
		res := EnvironmentCheckResult{
			Environment: string(env),
			PartnerID:   envCfg.PartnerID,
			BaseURL:     envCfg.ActiveBaseURL(),
			Configured:  envCfg.Configured(),
			AuthedShops: []shopee.AuthedPartnerShop{},
		}
		if !envCfg.Configured() {
			res.Message = "Partner ID atau Partner Key belum disimpan di database untuk environment ini"
			results = append(results, res)
			continue
		}
		signer, err := shopee.NewSigner(envCfg.PartnerID, envCfg.PartnerKey())
		if err != nil {
			res.Message = err.Error()
			results = append(results, res)
			continue
		}
		client, err := shopee.NewClient(envCfg.ActiveBaseURL(), nil, signer)
		if err != nil {
			res.Message = err.Error()
			results = append(results, res)
			continue
		}
		if sampleURL, err := client.AuthorizationURL(envCfg.CallbackURL, "verify-preview"); err == nil {
			res.SampleAuthURL = sampleURL
		}

		shops, err := client.GetShopsByPartner(ctx, 1, 20)
		if err != nil {
			var apiErr *shopee.APIError
			if errors.As(err, &apiErr) {
				res.Reachable = apiErr.Code != "error_network"
				res.RequestID = apiErr.RequestID
				res.Message = fmt.Sprintf("%s: %s", apiErr.Code, apiErr.Message)
			} else {
				res.Message = err.Error()
			}
			results = append(results, res)
			continue
		}
		res.Reachable = true
		res.SignatureValid = true
		res.AuthedShopsCount = len(shops.AuthedShopList)
		res.AuthedShops = shops.AuthedShopList
		res.RequestID = shops.RequestID
		res.Message = fmt.Sprintf("Signature HMAC-SHA256 valid & Partner ID %d terverifikasi oleh Shopee (%d toko terotorisasi)",
			envCfg.PartnerID, len(shops.AuthedShopList))
		results = append(results, res)
	}
	return results, nil
}

func (s *Service) VerifyEnvironments(ctx context.Context) []EnvironmentCheckResult {
	res, _ := s.VerifySellerEnvironments(ctx, "")
	return res
}

func (s *Service) ListSellerStores(ctx context.Context, sellerID string) ([]SellerStore, error) {
	if strings.TrimSpace(sellerID) == "" {
		return nil, fmt.Errorf("%w: seller_id is required", ErrInvalidInput)
	}
	return s.repo.ListSellerStores(ctx, sellerID)
}

func (s *Service) CreateSellerStore(ctx context.Context, in CreateSellerStoreInput) (SellerStore, error) {
	in.SellerID = strings.TrimSpace(in.SellerID)
	in.StoreCode = strings.ToUpper(strings.TrimSpace(in.StoreCode))
	in.StoreName = strings.TrimSpace(in.StoreName)
	in.InventoryMode = strings.ToUpper(strings.TrimSpace(in.InventoryMode))
	if in.InventoryMode == "" {
		in.InventoryMode = "CENTRALIZED"
	}
	if in.MaxMarketplaceConnections <= 0 {
		in.MaxMarketplaceConnections = 15
	}

	if in.SellerID == "" {
		return SellerStore{}, fmt.Errorf("%w: seller_id is required", ErrInvalidInput)
	}
	if !storeCodePattern.MatchString(in.StoreCode) {
		return SellerStore{}, fmt.Errorf("%w: store_code must be 2..50 uppercase letters, digits, '-' or '_'", ErrInvalidInput)
	}
	if len(in.StoreName) < 2 || len(in.StoreName) > 200 {
		return SellerStore{}, fmt.Errorf("%w: store_name must be between 2 and 200 characters", ErrInvalidInput)
	}
	switch in.InventoryMode {
	case "INHERIT_SELLER", "CENTRALIZED", "BY_STORE_WAREHOUSE":
	default:
		return SellerStore{}, fmt.Errorf("%w: invalid inventory_mode", ErrInvalidInput)
	}
	if in.MaxMarketplaceConnections > 50 {
		return SellerStore{}, fmt.Errorf("%w: max_marketplace_connections must not exceed 50", ErrInvalidInput)
	}
	return s.repo.CreateSellerStore(ctx, in)
}

func (s *Service) ListChannelAccounts(ctx context.Context, sellerID, sellerStoreID string) ([]ChannelAccountView, error) {
	if strings.TrimSpace(sellerID) == "" {
		return nil, fmt.Errorf("%w: seller_id is required", ErrInvalidInput)
	}
	storeFilter := strings.TrimSpace(sellerStoreID)
	if strings.EqualFold(storeFilter, "ALL") {
		storeFilter = ""
	}
	return s.repo.ListChannelAccounts(ctx, sellerID, storeFilter)
}

// StartShopeeOAuth executes Steps 5-6 of the Connect Shopee workflow using the Seller's
// DB-stored encrypted Partner ID & Key (or env fallback). If customRedirectURL is provided,
// it is validated and used as the redirect parameter for /api/v2/shop/auth_partner.
func (s *Service) StartShopeeOAuth(ctx context.Context, sellerID, sellerStoreID, returnPath, customRedirectURL string) (authURL, rawState string, err error) {
	sellerID = strings.TrimSpace(sellerID)
	sellerStoreID = strings.TrimSpace(sellerStoreID)
	if sellerID == "" || sellerStoreID == "" {
		return "", "", fmt.Errorf("%w: seller_store_id is required", ErrInvalidInput)
	}

	if cb := strings.TrimSpace(customRedirectURL); cb != "" {
		if err := s.validateCallbackURL(cb); err != nil {
			return "", "", fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		if s.repo != nil {
			_, _ = s.repo.SavePartnerConfig(ctx, SavePartnerConfigInput{
				SellerID:         sellerID,
				OAuthCallbackURL: cb,
			})
		}
	}

	cfg, prov, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return "", "", err
	}
	if !cfg.Configured() || prov == nil {
		return "", "", ErrNotConfigured
	}

	redirectTarget := cfg.CallbackURL
	if cb := strings.TrimSpace(customRedirectURL); cb != "" {
		redirectTarget = cb
	}

	store, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, sellerStoreID)
	if err != nil {
		return "", "", err
	}
	if store.ConnectedChannelsCount >= store.MaxMarketplaceConnections {
		return "", "", ErrStoreLimitReached
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", "", fmt.Errorf("generate oauth state: %w", err)
	}
	rawState = base64.RawURLEncoding.EncodeToString(rawBytes)
	stateHash := sha256Hex(rawState)

	now := s.now()
	if err := s.repo.SaveOAuthState(ctx, stateHash, OAuthStateRecord{
		SellerID:      sellerID,
		SellerStoreID: sellerStoreID,
		ReturnPath:    SafeReturnPath(returnPath),
	}, now.Add(oauthStateTTL)); err != nil {
		return "", "", err
	}

	authURL, err = prov.AuthorizationURL(redirectTarget, rawState)
	if err != nil {
		return "", "", err
	}
	return authURL, rawState, nil
}

// ExchangeAuthorizedShop exchanges a Shopee authorization code + shop_id directly for
// an authenticated Seller & Store (useful when the Shopee Console Redirect URL Domain
// points to an external domain rather than localhost during local testing).
func (s *Service) ExchangeAuthorizedShop(ctx context.Context, sellerID, sellerStoreID, code string, shopID int64) (ChannelAccountView, error) {
	sellerID = strings.TrimSpace(sellerID)
	sellerStoreID = strings.TrimSpace(sellerStoreID)
	code = strings.TrimSpace(code)
	if sellerID == "" || sellerStoreID == "" || code == "" || shopID <= 0 {
		return ChannelAccountView{}, fmt.Errorf("%w: seller_store_id, code, dan shop_id wajib diisi", ErrInvalidInput)
	}

	store, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, sellerStoreID)
	if err != nil {
		return ChannelAccountView{}, err
	}
	if store.ConnectedChannelsCount >= store.MaxMarketplaceConnections {
		return ChannelAccountView{}, ErrStoreLimitReached
	}

	cfg, prov, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return ChannelAccountView{}, err
	}
	if !cfg.Configured() || prov == nil {
		return ChannelAccountView{}, ErrNotConfigured
	}

	tok, err := prov.ExchangeCode(ctx, code, shopID)
	if err != nil {
		return ChannelAccountView{}, fmt.Errorf("exchange shopee authorization code: %w", err)
	}
	resolvedShopID := tok.ShopID
	if resolvedShopID <= 0 {
		resolvedShopID = shopID
	}

	now := s.now()
	shopName := fmt.Sprintf("Shopee Shop %d", resolvedShopID)
	info, infoErr := prov.GetShopInfo(ctx, shopee.ShopAuth{
		ShopID:      resolvedShopID,
		AccessToken: tok.AccessToken,
	})
	if infoErr != nil {
		s.logger.Warn("shopee get_shop_info unavailable during exchange; using fallback shop label",
			"shop_id", resolvedShopID, "err", infoErr)
	} else if trimmed := strings.TrimSpace(info.ShopName); trimmed != "" {
		shopName = trimmed
	}

	accessTTL := defaultAccessTokenTTL
	if tok.ExpireInSec > 0 {
		accessTTL = time.Duration(tok.ExpireInSec) * time.Second
	}
	refreshExpiresAt := now.Add(shopee.DefaultRefreshTokenTTL)
	if infoErr == nil && info.ExpireTime > now.Unix() {
		authExpire := time.Unix(info.ExpireTime, 0)
		if authExpire.Before(refreshExpiresAt) {
			refreshExpiresAt = authExpire
		}
	}

	return s.repo.UpsertConnectedShopeeAccount(ctx, ConnectShopeeParams{
		SellerID:           sellerID,
		SellerStoreID:      sellerStoreID,
		ShopID:             resolvedShopID,
		ShopName:           shopName,
		AccessToken:        tok.AccessToken,
		RefreshToken:       tok.RefreshToken,
		AccessExpiresAt:    now.Add(accessTTL),
		RefreshExpiresAt:   refreshExpiresAt,
		GrantedPermissions: cfg.GrantedPermissions,
	})
}

// HandleShopeeCallback executes Steps 10-13 of the Connect Shopee workflow:
// consumes the one-time state to identify the Seller & Store, loads that Seller's
// encrypted Partner credentials from PostgreSQL, exchanges the code, and saves tokens.
func (s *Service) HandleShopeeCallback(ctx context.Context, queryState, cookieState, code string, shopID int64) (CallbackResult, error) {
	queryState = strings.TrimSpace(queryState)
	cookieState = strings.TrimSpace(cookieState)
	code = strings.TrimSpace(code)

	if queryState == "" {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	if cookieState != "" && subtle.ConstantTimeCompare([]byte(queryState), []byte(cookieState)) != 1 {
		return CallbackResult{}, ErrInvalidOAuthState
	}
	if code == "" || shopID <= 0 {
		return CallbackResult{}, fmt.Errorf("%w: code and positive shop_id are required", ErrInvalidInput)
	}

	now := s.now()
	stateRec, err := s.repo.ConsumeOAuthState(ctx, sha256Hex(queryState), now)
	if err != nil {
		return CallbackResult{}, err
	}

	cfg, prov, _, _, err := s.resolveSellerConfig(ctx, stateRec.SellerID)
	if err != nil {
		return CallbackResult{}, err
	}
	if !cfg.Configured() || prov == nil {
		return CallbackResult{}, ErrNotConfigured
	}

	tok, err := prov.ExchangeCode(ctx, code, shopID)
	if err != nil {
		return CallbackResult{}, fmt.Errorf("exchange shopee authorization code: %w", err)
	}
	resolvedShopID := tok.ShopID
	if resolvedShopID <= 0 {
		resolvedShopID = shopID
	}

	shopName := fmt.Sprintf("Shopee Shop %d", resolvedShopID)
	info, infoErr := prov.GetShopInfo(ctx, shopee.ShopAuth{
		ShopID:      resolvedShopID,
		AccessToken: tok.AccessToken,
	})
	if infoErr != nil {
		s.logger.Warn("shopee get_shop_info unavailable during callback; using fallback shop label",
			"shop_id", resolvedShopID, "err", infoErr)
	} else if trimmed := strings.TrimSpace(info.ShopName); trimmed != "" {
		shopName = trimmed
	}

	accessTTL := defaultAccessTokenTTL
	if tok.ExpireInSec > 0 {
		accessTTL = time.Duration(tok.ExpireInSec) * time.Second
	}
	refreshExpiresAt := now.Add(shopee.DefaultRefreshTokenTTL)
	if infoErr == nil && info.ExpireTime > now.Unix() {
		authExpire := time.Unix(info.ExpireTime, 0)
		if authExpire.Before(refreshExpiresAt) {
			refreshExpiresAt = authExpire
		}
	}

	account, err := s.repo.UpsertConnectedShopeeAccount(ctx, ConnectShopeeParams{
		SellerID:           stateRec.SellerID,
		SellerStoreID:      stateRec.SellerStoreID,
		ShopID:             resolvedShopID,
		ShopName:           shopName,
		AccessToken:        tok.AccessToken,
		RefreshToken:       tok.RefreshToken,
		AccessExpiresAt:    now.Add(accessTTL),
		RefreshExpiresAt:   refreshExpiresAt,
		GrantedPermissions: cfg.GrantedPermissions,
	})
	if err != nil {
		return CallbackResult{}, err
	}

	if !s.isTestProvider() {
		go func(sellerID, accID string) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if _, syncErr := s.SyncShopeeAccount(bgCtx, sellerID, accID, defaultSyncDaysBack); syncErr != nil {
				s.logger.Warn("initial background shopee sync after oauth finished with warning", "account_id", accID, "err", syncErr)
			}
		}(stateRec.SellerID, account.ID)
	}

	return CallbackResult{
		Account:    account,
		ReturnPath: SafeReturnPath(stateRec.ReturnPath),
	}, nil
}

// RefreshShopeeToken rotates both access_token and single-use refresh_token via
// POST /api/v2/auth/access_token/get using the Seller's DB-stored Partner credentials.
func (s *Service) RefreshShopeeToken(ctx context.Context, sellerID, channelAccountID string) (ChannelAccountView, error) {
	cfg, prov, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return ChannelAccountView{}, err
	}
	if !cfg.Configured() || prov == nil {
		return ChannelAccountView{}, ErrNotConfigured
	}

	acc, err := s.repo.GetShopeeAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return ChannelAccountView{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
	if err != nil {
		return ChannelAccountView{}, err
	}

	tok, err := prov.RefreshAccessToken(ctx, cred.RefreshToken, acc.ExternalShopID)
	if err != nil {
		return ChannelAccountView{}, fmt.Errorf("refresh shopee access token: %w", err)
	}

	now := s.now()
	accessTTL := defaultAccessTokenTTL
	if tok.ExpireInSec > 0 {
		accessTTL = time.Duration(tok.ExpireInSec) * time.Second
	}
	if err := s.repo.SaveShopCredential(ctx, sellerID, acc.IntegrationStoreID, providers.ShopCredential{
		AccessToken:      tok.AccessToken,
		RefreshToken:     tok.RefreshToken,
		AccessExpiresAt:  now.Add(accessTTL),
		RefreshExpiresAt: now.Add(shopee.DefaultRefreshTokenTTL),
	}); err != nil {
		return ChannelAccountView{}, err
	}

	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, acc.SellerStoreID)
	if err != nil {
		return ChannelAccountView{}, err
	}
	for _, item := range accounts {
		if item.ID == channelAccountID {
			return item, nil
		}
	}
	return ChannelAccountView{ID: channelAccountID, SellerID: sellerID, ConnectionStatus: "CONNECTED"}, nil
}

// RenameChannelAccount changes only the display name of a channel account. The
// external shop identity (shop_id / account identifier) is bound to the
// marketplace OAuth grant and cannot be edited.
func (s *Service) RenameChannelAccount(ctx context.Context, sellerID, actorUserID, channelAccountID, name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if strings.TrimSpace(sellerID) == "" || strings.TrimSpace(channelAccountID) == "" {
		return "", fmt.Errorf("%w: channel account id is required", ErrInvalidInput)
	}
	if name == "" {
		return "", fmt.Errorf("%w: nama channel account wajib diisi", ErrInvalidInput)
	}
	if utf8.RuneCountInString(name) > 200 {
		return "", fmt.Errorf("%w: nama channel account maksimal 200 karakter", ErrInvalidInput)
	}
	if err := s.repo.RenameChannelAccount(ctx, sellerID, actorUserID, channelAccountID, name); err != nil {
		return "", err
	}
	return name, nil
}

// MoveChannelAccount moves a channel account to another Seller Store, e.g. to
// group the Shopee and Loopa accounts of the same brand under one store.
func (s *Service) MoveChannelAccount(ctx context.Context, sellerID, actorUserID, channelAccountID, targetStoreID string) error {
	sellerID = strings.TrimSpace(sellerID)
	channelAccountID = strings.TrimSpace(channelAccountID)
	targetStoreID = strings.TrimSpace(targetStoreID)
	if sellerID == "" || channelAccountID == "" || targetStoreID == "" {
		return fmt.Errorf("%w: channel account dan store tujuan wajib diisi", ErrInvalidInput)
	}
	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return err
	}
	var acc *ChannelAccountView
	for i := range accounts {
		if accounts[i].ID == channelAccountID {
			acc = &accounts[i]
			break
		}
	}
	if acc == nil {
		return ErrAccountNotFound
	}
	if acc.SellerStoreID == targetStoreID {
		return nil
	}
	target, err := s.repo.VerifyStoreReadyForConnect(ctx, sellerID, targetStoreID)
	if err != nil {
		return err
	}
	if acc.ChannelCode == "LOOPA" {
		for _, a := range accounts {
			if a.ID != acc.ID && a.SellerStoreID == targetStoreID && a.ChannelCode == "LOOPA" && a.ConnectionStatus == "CONNECTED" {
				return fmt.Errorf("%w: Store %s sudah terhubung ke toko Loopa '%s' (1 Store = 1 toko Loopa)", ErrInvalidInput, target.StoreCode, a.ShopName)
			}
		}
	}
	return s.repo.MoveChannelAccount(ctx, sellerID, actorUserID, channelAccountID, targetStoreID)
}

func (s *Service) DisconnectChannelAccount(ctx context.Context, sellerID, channelAccountID string) error {
	if strings.TrimSpace(sellerID) == "" || strings.TrimSpace(channelAccountID) == "" {
		return fmt.Errorf("%w: channel account id is required", ErrInvalidInput)
	}
	return s.repo.DisconnectChannelAccount(ctx, sellerID, channelAccountID)
}

const MaxShopeeWebhookAge = 5 * time.Minute

// HandleShopeeWebhook verifies Shopee Push Mechanism's HMAC-SHA256 signature using
// the owning Seller's DB-stored Partner Key (or env fallback), enforces a 5-minute
// timestamp freshness window against replay attacks (SEC-08), and records the event idempotently.
func (s *Service) HandleShopeeWebhook(ctx context.Context, callbackURL, authHeader string, rawBody []byte) (WebhookResult, error) {
	var envelope struct {
		Code      int    `json:"code"`
		ShopID    int64  `json:"shop_id"`
		Timestamp int64  `json:"timestamp"`
		MsgID     string `json:"msg_id"`
	}
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		return WebhookResult{}, fmt.Errorf("%w: malformed webhook json", ErrInvalidInput)
	}

	var sellerID string
	if s.repo != nil && envelope.ShopID > 0 {
		if id, err := s.repo.FindSellerByShopID(ctx, envelope.ShopID); err == nil {
			sellerID = id
		}
	}

	cfg, prov, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return WebhookResult{}, err
	}
	if !cfg.Configured() || prov == nil {
		return WebhookResult{}, ErrNotConfigured
	}
	if !prov.VerifyPushSignature(callbackURL, rawBody, authHeader) {
		return WebhookResult{}, ErrInvalidWebhookSignature
	}
	if envelope.Timestamp < 0 {
		return WebhookResult{}, fmt.Errorf("%w: timestamp tidak valid", ErrStaleWebhookTimestamp)
	}

	now := s.now()
	occurredAt := now
	// Shopee's Push Mechanism callback verifier can send a signed test payload
	// without a timestamp. Signature verification above still authenticates it;
	// use receive time for storage and keep hash/message-id deduplication.
	if envelope.Timestamp > 0 {
		occurredAt = time.Unix(envelope.Timestamp, 0)
		skew := now.Sub(occurredAt)
		if skew < 0 {
			skew = -skew
		}
		if skew > MaxShopeeWebhookAge {
			return WebhookResult{}, fmt.Errorf("%w: selisih waktu %s melebihi batas 5 menit", ErrStaleWebhookTimestamp, skew.Truncate(time.Second))
		}
	}

	eventID := strings.TrimSpace(envelope.MsgID)
	if eventID == "" {
		eventID = sha256Hex(string(rawBody))
	}
	eventType := shopeePushEventName(envelope.Code)

	dup, err := s.repo.RecordShopeeWebhook(ctx, eventID, eventType, envelope.ShopID, rawBody, occurredAt)
	if err != nil {
		return WebhookResult{}, err
	}
	return WebhookResult{
		Duplicate: dup,
		EventType: eventType,
		ShopID:    envelope.ShopID,
	}, nil
}

// SafeReturnPath restricts post-OAuth redirects to same-origin relative paths.
func SafeReturnPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "\\\r\n") {
		return defaultReturnPath
	}
	return p
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// shopeePushEventName maps official Shopee Open Platform Push Mechanism integer codes.
func shopeePushEventName(code int) string {
	switch code {
	case 1:
		return "shop_authorization_push"
	case 2:
		return "shop_authorization_canceled_push"
	case 3:
		return "order_status_push"
	case 4:
		return "order_trackingno_push"
	case 5:
		return "shopee_updates"
	case 8:
		return "reserved_stock_change_push"
	case 12:
		return "open_api_authorization_expiry"
	default:
		return "code_" + strconv.Itoa(code)
	}
}
