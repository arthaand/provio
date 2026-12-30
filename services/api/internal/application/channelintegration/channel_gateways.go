package channelintegration

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

// Channel gateways are the ports to the marketplace APIs (architecture review
// R1). The adapters in infrastructure/channeladapters wrap the provider
// clients and translate marketplace payloads into the inputs below, so the
// marketplace model stays outside the application layer (anti-corruption
// layer). The composition root injects them with WithTikTokSupport and
// WithShopifySupport.

// ErrChannelGatewayMissing means the composition root did not inject the
// gateway a call needs.
var ErrChannelGatewayMissing = errors.New("channel gateway is not configured")

// MaskBuyerName shortens a buyer name or username for storage ("an***a").
// Adapters call it so every channel masks buyers the same way.
func MaskBuyerName(name string) string { return maskBuyerUsername(name) }

// --- TikTok Shop -------------------------------------------------------------

// TikTokAppConfig is a TikTok Shop Partner Center app.
type TikTokAppConfig struct {
	AppKey    string
	AppSecret string
	BaseURL   string
}

func (c TikTokAppConfig) Configured() bool {
	return strings.TrimSpace(c.AppKey) != "" && strings.TrimSpace(c.AppSecret) != ""
}

// TikTokToken is an access/refresh token pair with absolute expiries.
type TikTokToken struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  *time.Time
	RefreshExpiresAt *time.Time
}

// TikTokShop is one shop an authorization grants.
type TikTokShop struct {
	ID     string
	Cipher string
	Name   string
	Region string
}

// TikTokShopAuth identifies a shop on shop-scoped calls.
type TikTokShopAuth struct {
	ShopID      string
	ShopCipher  string
	AccessToken string
}

// TikTokGateway is the port to the TikTok Shop Open API.
type TikTokGateway interface {
	DefaultBaseURL() string
	// EnvConfig is the app configured through the process environment.
	EnvConfig() TikTokAppConfig
	AuthorizationURL(appKey, serviceID, state, redirectURL string) string
	ExchangeToken(ctx context.Context, app TikTokAppConfig, authCode string) (TikTokToken, error)
	RefreshToken(ctx context.Context, app TikTokAppConfig, refreshToken string) (TikTokToken, error)
	AuthorizedShops(ctx context.Context, app TikTokAppConfig, accessToken string) ([]TikTokShop, error)
	// Catalog lists the shop's products as sync input. truncated reports a
	// listing cut at the page limit; the items read so far are returned.
	Catalog(ctx context.Context, app TikTokAppConfig, auth TikTokShopAuth) (items []SyncedProductInput, truncated bool, err error)
}

// --- Shopify -----------------------------------------------------------------

// ShopifyAppConfig is a Shopify Partner App. Custom App connections (shpat_
// tokens) need only Scopes and APIVersion.
type ShopifyAppConfig struct {
	ClientID     string
	ClientSecret string
	Scopes       string
	APIVersion   string
}

func (c ShopifyAppConfig) Configured() bool {
	return strings.TrimSpace(c.ClientID) != "" && strings.TrimSpace(c.ClientSecret) != ""
}

// ShopifyShopAuth identifies a shop on Admin API calls.
type ShopifyShopAuth struct {
	ShopDomain  string
	AccessToken string
}

// ShopifyShop is the /shop.json identity of a store.
type ShopifyShop struct {
	ID                int64
	Name              string
	MyshopifyDomain   string
	PrimaryLocationID int64
}

// ShopifyToken is the result of an OAuth code exchange.
type ShopifyToken struct {
	AccessToken string
	Scope       string
}

// ShopifyGateway is the port to the Shopify Admin API. Order and catalog
// calls return PROViO inputs; the canonical order status is set by the adapter.
type ShopifyGateway interface {
	Defaults() (scopes, apiVersion string)
	// EnvConfig is the app configured through the process environment.
	EnvConfig() ShopifyAppConfig
	// NormalizeShopDomain accepts only "<shop>.myshopify.com" (SSRF guard).
	NormalizeShopDomain(raw string) (string, error)
	AuthorizationURL(shopDomain, clientID, scopes, redirectURI, state string) (string, error)
	VerifyOAuthQueryHMAC(clientSecret string, query url.Values) bool
	VerifyWebhookHMAC(secret string, body []byte, headerHMAC string) bool
	ExchangeToken(ctx context.Context, app ShopifyAppConfig, shopDomain, code string) (ShopifyToken, error)
	GetShop(ctx context.Context, app ShopifyAppConfig, auth ShopifyShopAuth) (ShopifyShop, error)
	// Catalog, OrdersCreatedSince and OrdersUpdatedSince report a listing cut
	// at the page limit with truncated=true and the items read so far.
	Catalog(ctx context.Context, app ShopifyAppConfig, auth ShopifyShopAuth) (items []SyncedProductInput, truncated bool, err error)
	OrdersCreatedSince(ctx context.Context, app ShopifyAppConfig, auth ShopifyShopAuth, since time.Time) (orders []SyncedShopifyOrderInput, warnings []string, truncated bool, err error)
	OrdersUpdatedSince(ctx context.Context, app ShopifyAppConfig, auth ShopifyShopAuth, since time.Time) (orders []SyncedShopifyOrderInput, warnings []string, truncated bool, err error)
	OrdersByIDs(ctx context.Context, app ShopifyAppConfig, auth ShopifyShopAuth, ids []int64) (orders []SyncedShopifyOrderInput, warnings []string, err error)
}
