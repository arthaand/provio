package channelintegration

import (
	"context"
	"errors"
	"fmt"
	"time"

	"PROVIO/api/internal/ports/repositories"
)

var (
	ErrLoopaNotConfigured = errors.New("loopa PROVIO-providers credentials are not configured")
	ErrLoopaStoreTaken    = errors.New("external loopa store is already connected to another store or seller")
	// Errors the Loopa adapter wraps provider failures in.
	ErrLoopaPartnerUnauthorized = errors.New("loopa partner signature or credentials rejected")
	ErrLoopaStoreNotFound       = errors.New("loopa store not found")
	ErrLoopaStoreInactive       = errors.New("loopa store is not active")
)

// LoopaPartnerConfig is the PROVIO-providers partner app on Loopa.
type LoopaPartnerConfig struct {
	BaseURL    string
	PartnerID  string
	PartnerKey string
}

func (c LoopaPartnerConfig) Configured() bool {
	return c.BaseURL != "" && c.PartnerID != "" && len(c.PartnerKey) >= 16
}

func (c LoopaPartnerConfig) String() string {
	return fmt.Sprintf("LoopaPartnerConfig{BaseURL:%s PartnerID:%s Key:[REDACTED]}", c.BaseURL, c.PartnerID)
}
func (c LoopaPartnerConfig) GoString() string { return c.String() }

// LoopaUpstreamHealth is the health of one Loopa service behind the gateway.
type LoopaUpstreamHealth struct {
	Service   string `json:"service"`
	BaseURL   string `json:"base_url"`
	Healthy   bool   `json:"healthy"`
	LatencyMs int64  `json:"latency_ms"`
	Message   string `json:"message,omitempty"`
}

// LoopaContract is the gateway's contract and health report.
type LoopaContract struct {
	ContractVersion string
	GrantedScopes   []string
	Upstreams       []LoopaUpstreamHealth
	AllHealthy      bool
}

// LoopaStore is a Loopa store the partner may connect.
type LoopaStore struct {
	ID                 string
	Name               string
	OwnerEmail         string
	DomainSlug         string
	Location           string
	Badge              string
	Status             string
	RegisteredBusiness bool
	ProductCount       int
	SKUCount           int
	TotalAvailable     int
}

// LoopaGrant is a store authorization (token pair) from Loopa.
type LoopaGrant struct {
	StoreID          string
	StoreName        string
	DomainSlug       string
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
	GrantedScopes    []string
}

type SellerLoopaConfig struct {
	SellerID        string
	ProviderBaseURL string
	PartnerID       string
	PartnerKey      string
	KeyVersion      int
	UpdatedAt       *time.Time
}

func (c SellerLoopaConfig) String() string {
	return fmt.Sprintf("SellerLoopaConfig{SellerID:%s BaseURL:%s PartnerID:%s Key:[REDACTED]}",
		c.SellerID, c.ProviderBaseURL, c.PartnerID)
}
func (c SellerLoopaConfig) GoString() string { return c.String() }

type SaveLoopaConfigInput struct {
	SellerID        string
	ActorUserID     string
	ProviderBaseURL string
	PartnerID       string
	PartnerKey      string // empty preserves existing encrypted key in DB
}

func (in SaveLoopaConfigInput) String() string {
	return fmt.Sprintf("SaveLoopaConfigInput{SellerID:%s BaseURL:%s PartnerID:%s Key:[REDACTED]}",
		in.SellerID, in.ProviderBaseURL, in.PartnerID)
}
func (in SaveLoopaConfigInput) GoString() string { return in.String() }

// LoopaConfigStatus is a safe, non-secret projection of Loopa PROVIO-providers configuration.
// PartnerKey is NEVER included here.
type LoopaConfigStatus struct {
	Configured           bool       `json:"configured"`
	ConfigSource         string     `json:"config_source"` // DATABASE | ENVIRONMENT | UNCONFIGURED
	ProviderBaseURL      string     `json:"provider_base_url"`
	PartnerID            string     `json:"partner_id"`
	PartnerKeyConfigured bool       `json:"partner_key_configured"`
	KeyVersion           int        `json:"key_version"`
	UpdatedAt            *time.Time `json:"updated_at,omitempty"`
}

type LoopaStoreChoice struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	OwnerEmail         string `json:"owner_email,omitempty"`
	DomainSlug         string `json:"domain_slug"`
	Location           string `json:"location,omitempty"`
	Badge              string `json:"badge,omitempty"`
	Status             string `json:"status"`
	RegisteredBusiness bool   `json:"registered_business"`
	ProductCount       int    `json:"product_count"`
	SKUCount           int    `json:"sku_count"`
	TotalAvailable     int    `json:"total_available"`
	AlreadyConnected   bool   `json:"already_connected"`
	ConnectedStoreCode string `json:"connected_store_code,omitempty"`
}

type LoopaVerificationResult struct {
	Configured      bool                  `json:"configured"`
	Reachable       bool                  `json:"reachable"`
	SignatureValid  bool                  `json:"signature_valid"`
	ProviderBaseURL string                `json:"provider_base_url"`
	PartnerID       string                `json:"partner_id"`
	ContractVersion string                `json:"contract_version,omitempty"`
	GrantedScopes   []string              `json:"granted_scopes"`
	Upstreams       []LoopaUpstreamHealth `json:"upstreams"`
	AllHealthy      bool                  `json:"all_healthy"`
	AvailableStores []LoopaStoreChoice    `json:"available_stores"`
	Message         string                `json:"message"`
}

type ConnectLoopaParams struct {
	SellerID           string
	SellerStoreID      string
	LoopaStoreID       string
	StoreName          string
	DomainSlug         string
	AccessToken        string
	RefreshToken       string
	AccessExpiresAt    time.Time
	RefreshExpiresAt   time.Time
	GrantedPermissions []string
}

type StoredLoopaAccount struct {
	ChannelAccountID   string
	SellerID           string
	SellerStoreID      string
	IntegrationStoreID string
	LoopaStoreID       string
	StoreName          string
}

type SyncedLoopaVariantInput struct {
	SKUID        string
	SKUCode      string
	VariantName  string
	Price        float64
	ComparePrice float64
	WeightGrams  int
	OnHand       int
	Reserved     int
	Available    int
	Damaged      int
	Quarantined  int
	ImageURL     string
}

type SyncedLoopaProductInput struct {
	ProductID   string
	ProductName string
	ParentSKU   string
	BrandName   string
	Category    string
	WeightGrams int
	ImageURL    string
	Status      string
	Variants    []SyncedLoopaVariantInput
}

type SyncedLoopaOrderItemInput struct {
	ProductID      string
	SKUID          string
	SKUCode        string
	ProductName    string
	VariantName    string
	Quantity       int
	OriginalPrice  float64
	DealPrice      float64
	SellerDiscount float64
}

type SyncedLoopaOrderInput struct {
	ExternalOrderSN    string
	ExternalUpdateTime time.Time // Loopa updated_at; older snapshots never overwrite newer ones
	ExternalStatus     string
	CanonicalStatus    string
	OrderDate          time.Time
	BuyerPaidAmount    float64
	BuyerMasked        string
	ShippingFee        float64
	SellerDiscount     float64
	RawPayload         []byte
	Items              []SyncedLoopaOrderItemInput
}

// LoopaProvider is the port to one Loopa PROVIO-providers partner session.
// The adapter translates Loopa payloads into PROViO inputs and wraps
// failures in ErrLoopaPartnerUnauthorized / ErrLoopaStoreNotFound /
// ErrLoopaStoreInactive.
type LoopaProvider interface {
	GetContractStatus(ctx context.Context) (LoopaContract, error)
	ListCategories(ctx context.Context) ([]repositories.CategoryNode, error)
	ListStores(ctx context.Context, query, ownerEmail string, limit int) ([]LoopaStore, error)
	AuthorizeStore(ctx context.Context, storeID string) (LoopaGrant, error)
	RefreshStoreToken(ctx context.Context, storeID, refreshToken string) (LoopaGrant, error)
	// StoreCatalog returns the store's products that have at least one SKU.
	StoreCatalog(ctx context.Context, storeID, storeToken string) ([]SyncedLoopaProductInput, error)
	UpdateSKUStock(ctx context.Context, storeID, skuID string, quantity int, reason, storeToken string) error
	StoreOrders(ctx context.Context, storeID, storeToken string) ([]SyncedLoopaOrderInput, error)
}

// LoopaGateway builds Loopa sessions and knows the platform defaults.
type LoopaGateway interface {
	DefaultBaseURL() string
	DefaultPartnerID() string
	// EnvConfig is the partner app configured through the process environment.
	EnvConfig() LoopaPartnerConfig
	Connect(cfg LoopaPartnerConfig) (LoopaProvider, error)
}

type LoopaRepository interface {
	GetLoopaPartnerConfig(ctx context.Context, sellerID string) (SellerLoopaConfig, bool, error)
	SaveLoopaPartnerConfig(ctx context.Context, in SaveLoopaConfigInput) (SellerLoopaConfig, error)
	ListGlobalChannelOwners(ctx context.Context, channelCode string) (map[string]string, error)
	UpsertConnectedLoopaAccount(ctx context.Context, p ConnectLoopaParams) (ChannelAccountView, error)
	GetLoopaAccount(ctx context.Context, sellerID, channelAccountID string) (StoredLoopaAccount, error)
	UpsertSyncedLoopaCatalog(
		ctx context.Context,
		sellerID, sellerStoreID, channelAccountID, integrationStoreID string,
		items []SyncedLoopaProductInput,
	) (productsCount, variantsCount int, err error)
	UpsertSyncedLoopaOrders(
		ctx context.Context,
		sellerID, sellerStoreID, channelAccountID string,
		orders []SyncedLoopaOrderInput,
	) (ordersCount int, err error)
}
