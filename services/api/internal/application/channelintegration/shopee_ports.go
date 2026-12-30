package channelintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Shopee ports (architecture review R1). The adapter in
// infrastructure/channeladapters wraps the Shopee Open Platform v2 client and
// translates its payloads into the types below; the application never sees
// the provider model. ShopeeProvider is the auth role and doubles as the test
// seam for OAuth; ShopeeSession adds the shop-scoped roles.

// --- configuration ------------------------------------------------------------

type ShopeeEnvironment string

const (
	ShopeeStaging    ShopeeEnvironment = "STAGING"
	ShopeeProduction ShopeeEnvironment = "PRODUCTION"
)

type ShopeeAppStatus string

const (
	ShopeeAppInDevelopment ShopeeAppStatus = "IN_DEVELOPMENT"
	ShopeeAppTesting       ShopeeAppStatus = "TESTING"
	ShopeeAppLive          ShopeeAppStatus = "LIVE"
)

// defaultRefreshTokenTTL is used when the adapter reports no refresh lifetime.
const defaultRefreshTokenTTL = 30 * 24 * time.Hour

// ShopeeAppConfig is a Shopee partner app with optional Test (staging) and
// Live (production) credentials; PartnerID/PartnerKey are the active pair.
// Keys are redacted when printed.
type ShopeeAppConfig struct {
	PartnerID            int64
	PartnerKey           string
	StagingPartnerID     int64
	StagingPartnerKey    string
	ProductionPartnerID  int64
	ProductionPartnerKey string
	Environment          ShopeeEnvironment
	ProductionBaseURL    string
	StagingBaseURL       string
	CallbackURL          string
	ApplicationStatus    ShopeeAppStatus
	GrantedPermissions   []string
	Disabled             bool
}

// NewShopeeAppConfig builds a config with one credential pair for env.
func NewShopeeAppConfig(partnerID int64, partnerKey string, env ShopeeEnvironment, productionBaseURL, stagingBaseURL, callbackURL string, status ShopeeAppStatus, perms []string) ShopeeAppConfig {
	cfg := ShopeeAppConfig{
		PartnerID:          partnerID,
		PartnerKey:         strings.TrimSpace(partnerKey),
		Environment:        env,
		ProductionBaseURL:  strings.TrimSpace(productionBaseURL),
		StagingBaseURL:     strings.TrimSpace(stagingBaseURL),
		CallbackURL:        strings.TrimSpace(callbackURL),
		ApplicationStatus:  status,
		GrantedPermissions: perms,
	}
	if env == ShopeeProduction {
		cfg.ProductionPartnerID, cfg.ProductionPartnerKey = partnerID, cfg.PartnerKey
	} else {
		cfg.StagingPartnerID, cfg.StagingPartnerKey = partnerID, cfg.PartnerKey
	}
	return cfg
}

// NewShopeeDualAppConfig builds a config holding both credential pairs (e.g.
// decrypted from PostgreSQL) and activates env.
func NewShopeeDualAppConfig(env ShopeeEnvironment, stagingID int64, stagingKey string, prodID int64, prodKey string, productionBaseURL, stagingBaseURL, callbackURL string, status ShopeeAppStatus, perms []string) ShopeeAppConfig {
	cfg := ShopeeAppConfig{
		StagingPartnerID:     stagingID,
		StagingPartnerKey:    strings.TrimSpace(stagingKey),
		ProductionPartnerID:  prodID,
		ProductionPartnerKey: strings.TrimSpace(prodKey),
		Environment:          env,
		ProductionBaseURL:    strings.TrimSpace(productionBaseURL),
		StagingBaseURL:       strings.TrimSpace(stagingBaseURL),
		CallbackURL:          strings.TrimSpace(callbackURL),
		ApplicationStatus:    status,
		GrantedPermissions:   perms,
	}
	return cfg.WithEnvironment(env)
}

// WithEnvironment returns a copy switched to target, using that
// environment's credential pair when it is stored.
func (c ShopeeAppConfig) WithEnvironment(target ShopeeEnvironment) ShopeeAppConfig {
	next := c
	next.Environment = target
	if target == ShopeeProduction {
		if next.ProductionPartnerID > 0 && next.ProductionPartnerKey != "" {
			next.PartnerID, next.PartnerKey = next.ProductionPartnerID, next.ProductionPartnerKey
		}
		if next.ApplicationStatus == ShopeeAppInDevelopment || next.ApplicationStatus == ShopeeAppTesting {
			next.ApplicationStatus = ShopeeAppLive
		}
	} else {
		if next.StagingPartnerID > 0 && next.StagingPartnerKey != "" {
			next.PartnerID, next.PartnerKey = next.StagingPartnerID, next.StagingPartnerKey
		}
		if next.ApplicationStatus == ShopeeAppLive {
			next.ApplicationStatus = ShopeeAppTesting
		}
	}
	return next
}

// ActiveBaseURL is the API base URL of the active environment ("" lets the
// adapter use the platform default).
func (c ShopeeAppConfig) ActiveBaseURL() string {
	if c.Environment == ShopeeProduction {
		return strings.TrimRight(c.ProductionBaseURL, "/")
	}
	return strings.TrimRight(c.StagingBaseURL, "/")
}

func (c ShopeeAppConfig) Configured() bool {
	return !c.Disabled && c.PartnerID > 0 && c.PartnerKey != "" && c.CallbackURL != ""
}

func (c ShopeeAppConfig) String() string {
	return fmt.Sprintf("ShopeeAppConfig{PartnerID:%d Env:%s Status:%s PartnerKey:[REDACTED]}", c.PartnerID, c.Environment, c.ApplicationStatus)
}
func (c ShopeeAppConfig) GoString() string { return c.String() }

// --- errors -------------------------------------------------------------------

// ShopeeAPIError is an error Shopee answered with. Error() keeps the full
// original message; Unwrap returns the provider error.
type ShopeeAPIError struct {
	Code      string
	Message   string
	RequestID string
	Retryable bool
	Err       error
}

func (e *ShopeeAPIError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("shopee %s: %s [request_id=%s]", e.Code, e.Message, e.RequestID)
}
func (e *ShopeeAPIError) Unwrap() error { return e.Err }

// IsShopeePermissionError reports a call refused for missing app permission
// or authorization.
func IsShopeePermissionError(err error) bool {
	if err == nil {
		return false
	}
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "permission") || strings.Contains(m, "error_auth") ||
		strings.Contains(m, "no access") || strings.Contains(m, "not authorized") || strings.Contains(m, "invalid_access")
}

// --- auth ---------------------------------------------------------------------

// ShopeeShopAuth identifies a shop on shop-scoped calls.
type ShopeeShopAuth struct {
	ShopID      int64
	AccessToken string
}

// ShopeeToken is an access/refresh token pair from OAuth.
type ShopeeToken struct {
	AccessToken      string
	RefreshToken     string
	ExpireInSec      int64
	ShopID           int64
	RefreshExpiresIn time.Duration // 0 = defaultRefreshTokenTTL
}

// ShopeeShopInfo is the identity and authorization expiry of a shop.
type ShopeeShopInfo struct {
	ShopName   string
	Region     string
	Status     string
	ExpireTime int64 // Unix seconds; 0 = not reported
}

// ShopeeAuthedShop is a shop that authorized the partner app.
type ShopeeAuthedShop struct {
	ShopID     int64  `json:"shop_id"`
	Region     string `json:"region"`
	AuthTime   int64  `json:"auth_time"`
	ExpireTime int64  `json:"expire_time"`
}

// ShopeePartnerShops is one page of authorized shops.
type ShopeePartnerShops struct {
	Shops     []ShopeeAuthedShop
	RequestID string
}

// ShopeeProvider is the OAuth and push-verification role of the Shopee API.
type ShopeeProvider interface {
	AuthorizationURL(callbackURL, state string) (string, error)
	ExchangeCode(ctx context.Context, code string, shopID int64) (ShopeeToken, error)
	RefreshAccessToken(ctx context.Context, refreshToken string, shopID int64) (ShopeeToken, error)
	GetShopInfo(ctx context.Context, auth ShopeeShopAuth) (ShopeeShopInfo, error)
	VerifyPushSignature(callbackURL string, rawBody []byte, authorizationHeader string) bool
}

// ShopeePartnerAPI lists the shops that authorized the app.
type ShopeePartnerAPI interface {
	ShopsByPartner(ctx context.Context, pageNo, pageSize int) (ShopeePartnerShops, error)
}

// --- catalog and orders -----------------------------------------------------

// ShopeeCatalogAPI reads a shop's listings as sync input.
type ShopeeCatalogAPI interface {
	// Catalog returns the shop's products; warning explains a partial read.
	Catalog(ctx context.Context, auth ShopeeShopAuth) (items []SyncedProductInput, warning string)
}

// ShopeeOrderAPI reads orders with their details and settlement.
type ShopeeOrderAPI interface {
	// OrdersBy lists the orders created (field "create_time") or changed
	// ("update_time") in [from, to] and loads detail and escrow.
	OrdersBy(ctx context.Context, auth ShopeeShopAuth, field string, from, to time.Time) (orders []SyncedOrderInput, warning string)
	OrdersBySN(ctx context.Context, auth ShopeeShopAuth, orderSNs []string) (orders []SyncedOrderInput, warning string)
	// Settlements returns the escrow of confirmed orders only (no order detail).
	Settlements(ctx context.Context, auth ShopeeShopAuth, orderSNs []string) ([]SyncedOrderInput, error)
}

// --- wallet -------------------------------------------------------------------

// ShopeeWalletTransaction is one movement of a shop's seller balance.
type ShopeeWalletTransaction struct {
	Type         string // ESCROW_VERIFIED_ADD, WITHDRAWAL_CREATED, …
	Tab          string // wallet_order_income, …
	Status       string
	At           time.Time
	Amount       float64 // below zero: money out
	Balance      float64 // after the movement
	OrderSN      string
	RefundSN     string
	WithdrawalID int64
	Title        string
	Reason       string
	Fee          float64
}

// ShopeeFinanceAPI reads the seller balance.
type ShopeeFinanceAPI interface {
	// WalletWindow is the longest period one WalletTransactions call covers.
	WalletWindow() time.Duration
	WalletTransactions(ctx context.Context, auth ShopeeShopAuth, from, to time.Time) ([]ShopeeWalletTransaction, error)
	PendingIncome(ctx context.Context, auth ShopeeShopAuth) (float64, error)
}

// --- ads ----------------------------------------------------------------------

// ShopeeAdsMetrics is ads performance of one day (or one hour).
type ShopeeAdsMetrics struct {
	Date        time.Time
	Impressions int64
	Clicks      int64
	Expense     float64 // ad spend
	// Broad = all attributed orders; direct = orders of the advertised item.
	BroadOrders    int64
	DirectOrders   int64
	BroadItemsSold int64
	DirectItemSold int64
	BroadGMV       float64
	DirectGMV      float64
}

// ShopeeAdsHourMetrics is ads performance of one hour.
type ShopeeAdsHourMetrics struct {
	Hour int
	ShopeeAdsMetrics
}

// ShopeeAdsCampaign is a product ads campaign with its daily performance.
type ShopeeAdsCampaign struct {
	CampaignID    int64
	AdType        string // auto | manual
	Name          string
	Status        string
	Placement     string
	BiddingMethod string
	DailyBudget   float64
	RoasTarget    float64
	ItemIDs       []int64
	Daily         []ShopeeAdsMetrics
}

// ShopeeCampaignEdit is a campaign change (start, pause, change_budget, …).
type ShopeeCampaignEdit struct {
	ReferenceID string
	CampaignID  int64
	EditAction  string
	Budget      float64
	RoasTarget  *float64
}

// ShopeeCampaignEditResult is Shopee's answer to a campaign change.
type ShopeeCampaignEditResult struct {
	Endpoint   string
	RequestID  string
	CampaignID int64
	Response   json.RawMessage
}

// ShopeeAdsAPI reads and changes Shopee Ads.
type ShopeeAdsAPI interface {
	AdsTotalBalance(ctx context.Context, auth ShopeeShopAuth) (float64, error)
	CPCAdsDaily(ctx context.Context, auth ShopeeShopAuth, from, to time.Time) ([]ShopeeAdsMetrics, error)
	CPCAdsHourly(ctx context.Context, auth ShopeeShopAuth, date time.Time) ([]ShopeeAdsHourMetrics, error)
	// LastAdsRaw is the raw body of the last ads call (diagnostics).
	LastAdsRaw() []byte
	ProductCampaigns(ctx context.Context, auth ShopeeShopAuth) ([]ShopeeAdsCampaign, error)
	// ProductCampaignDaily appends the daily performance of [from, to] to
	// each campaign's Daily.
	ProductCampaignDaily(ctx context.Context, auth ShopeeShopAuth, camps []ShopeeAdsCampaign, from, to time.Time) error
	ProductCampaignHourly(ctx context.Context, auth ShopeeShopAuth, campaignIDs []int64, date time.Time) (map[int64][]ShopeeAdsHourMetrics, error)
	ProductCampaignSetting(ctx context.Context, auth ShopeeShopAuth, campaignID int64) (ShopeeAdsCampaign, json.RawMessage, error)
	EditProductCampaign(ctx context.Context, auth ShopeeShopAuth, adType string, req ShopeeCampaignEdit) (ShopeeCampaignEditResult, error)
}

// --- promotions and boost -----------------------------------------------------

type ShopeePromoKind string

const (
	ShopeePromoDiscount    ShopeePromoKind = "DISCOUNT"
	ShopeePromoVoucher     ShopeePromoKind = "VOUCHER"
	ShopeePromoBundle      ShopeePromoKind = "BUNDLE"
	ShopeePromoAddOn       ShopeePromoKind = "ADD_ON"
	ShopeePromoTopPicks    ShopeePromoKind = "TOP_PICKS"
	ShopeePromoFollowPrize ShopeePromoKind = "FOLLOW_PRIZE"
	ShopeePromoFlashSale   ShopeePromoKind = "FLASH_SALE"
)

// ShopeePromo is a seller promotion of any kind; fields not used by a kind stay zero.
type ShopeePromo struct {
	Kind       ShopeePromoKind
	ID         int64
	Name       string
	Start, End time.Time
	Status     string // upcoming | ongoing | expired, when read
	ByShopee   bool   // created by Shopee, not by the seller

	Items []ShopeePromoItem // DISCOUNT, FLASH_SALE, ADD_ON: what is sold at a promotion price
	// ItemIDs: products of VOUCHER (none = whole shop), BUNDLE and TOP_PICKS, and
	// the main products of ADD_ON.
	ItemIDs []int64

	Code        string  // VOUCHER
	Amount      float64 // rupiah off: VOUCHER, FOLLOW_PRIZE
	Percent     int     // percent off: VOUCHER, FOLLOW_PRIZE, BUNDLE
	MaxDiscount float64 // of a percentage
	MinSpend    float64 // VOUCHER, FOLLOW_PRIZE
	Quantity    int     // VOUCHER, FOLLOW_PRIZE: how many can be used
	Used        int
	MinItems    int // BUNDLE: units to buy
	BuyerLimit  int // BUNDLE: deals per buyer; ADD_ON: add-ons per order
	TimeslotID  int64
	Active      bool // TOP_PICKS
}

// ShopeePromoItem is a product (variation) sold at a promotion price.
type ShopeePromoItem struct {
	ItemID  int64
	ModelID int64   // 0 = the item has no variations
	Price   float64 // DISCOUNT, FLASH_SALE and the add-on products of ADD_ON
	Stock   int     // FLASH_SALE
	Limit   int     // per buyer, 0 = none
}

// ShopeePromoFailure is a product Shopee refused in a promotion.
type ShopeePromoFailure struct {
	ItemID, ModelID int64
	Reason          string
}

// ShopeeFlashSlot is a flash sale session.
type ShopeeFlashSlot struct {
	ID         int64
	Start, End time.Time
}

// ShopeeBoostedItem is a product boosted now.
type ShopeeBoostedItem struct {
	ItemID          int64 `json:"item_id"`
	CoolDownSeconds int64 `json:"cool_down_second"`
}

// ShopeeBoostResult reports a boost request.
type ShopeeBoostResult struct {
	Boosted []int64
	Failed  map[int64]string // reason
}

// ShopeeMarketingAPI runs seller promotions and product boosts.
type ShopeeMarketingAPI interface {
	CreatePromo(ctx context.Context, auth ShopeeShopAuth, p ShopeePromo) (int64, []ShopeePromoFailure, error)
	UpdatePromo(ctx context.Context, auth ShopeeShopAuth, p ShopeePromo) error
	EndPromo(ctx context.Context, auth ShopeeShopAuth, kind ShopeePromoKind, id int64, upcoming bool) error
	ListPromos(ctx context.Context, auth ShopeeShopAuth, kind ShopeePromoKind, now time.Time) ([]ShopeePromo, error)
	FlashSlots(ctx context.Context, auth ShopeeShopAuth, from, to time.Time) ([]ShopeeFlashSlot, error)
	BoostedList(ctx context.Context, auth ShopeeShopAuth) ([]ShopeeBoostedItem, error)
	BoostItems(ctx context.Context, auth ShopeeShopAuth, itemIDs []int64) (ShopeeBoostResult, error)
}

// --- session and gateway ------------------------------------------------------

// ShopeeSession is the Shopee API for one partner app configuration.
type ShopeeSession interface {
	ShopeeProvider
	ShopeePartnerAPI
	ShopeeCatalogAPI
	ShopeeOrderAPI
	ShopeeFinanceAPI
	ShopeeAdsAPI
	ShopeeMarketingAPI
}

// ShopeeGateway builds Shopee sessions.
type ShopeeGateway interface {
	Connect(cfg ShopeeAppConfig) (ShopeeSession, error)
}
