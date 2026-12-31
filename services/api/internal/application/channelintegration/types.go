// Package channelintegration implements PROVIO's Channel Integration Service.
//
// All external marketplace authorization, token lifecycle (AEAD-encrypted
// storage and rotation), shop identity binding, and webhook verification live
// inside this service — never directly inside Inventory Service or Order Service.
package channelintegration

import (
	"context"
	"errors"
	"fmt"
	"time"

	"PROVIO/api/internal/ports/providers"
)

var (
	ErrNotConfigured           = errors.New("shopee application credentials are not configured")
	ErrInvalidInput            = errors.New("invalid channel integration input")
	ErrStoreNotFound           = errors.New("seller store not found")
	ErrStoreInactive           = errors.New("seller store is not active")
	ErrStoreCodeConflict       = errors.New("store code already exists for this seller")
	ErrStoreLimitReached       = errors.New("store marketplace connection limit reached")
	ErrInvalidOAuthState       = errors.New("invalid or expired oauth authorization state")
	ErrShopAlreadyConnected    = errors.New("external shopee shop is already connected to another store or seller")
	ErrAccountNotFound         = errors.New("channel account not found")
	ErrCredentialStoreDisabled = errors.New("encrypted credential vault is not configured")
	ErrInvalidWebhookSignature = errors.New("invalid shopee webhook signature")
	ErrStaleWebhookTimestamp   = errors.New("shopee webhook timestamp is missing or outside allowed 5-minute window")
)

// SellerPartnerConfig holds a Seller's decrypted Shopee Partner configuration
// loaded from PostgreSQL shopee_partner_configs. Secrets are redacted on print.
type SellerPartnerConfig struct {
	SellerID             string
	ActiveEnvironment    string
	StagingPartnerID     int64
	StagingPartnerKey    string
	StagingKeyVersion    int
	ProductionPartnerID  int64
	ProductionPartnerKey string
	ProductionKeyVersion int
	OAuthCallbackURL     string
	UpdatedAt            *time.Time
}

func (c SellerPartnerConfig) String() string {
	return fmt.Sprintf("SellerPartnerConfig{SellerID:%s Env:%s LivePartnerID:%d TestPartnerID:%d Keys:[REDACTED]}",
		c.SellerID, c.ActiveEnvironment, c.ProductionPartnerID, c.StagingPartnerID)
}
func (c SellerPartnerConfig) GoString() string { return c.String() }

// SavePartnerConfigInput carries Partner IDs and optional write-only Partner Keys
// to be encrypted with AES-256-GCM and stored in PostgreSQL.
type SavePartnerConfigInput struct {
	SellerID             string
	ActorUserID          string
	ActiveEnvironment    string
	ProductionPartnerID  int64
	ProductionPartnerKey string // empty preserves existing encrypted key in DB
	StagingPartnerID     int64
	StagingPartnerKey    string // empty preserves existing encrypted key in DB
	OAuthCallbackURL     string
}

func (in SavePartnerConfigInput) String() string {
	return fmt.Sprintf("SavePartnerConfigInput{SellerID:%s Env:%s LivePartnerID:%d TestPartnerID:%d Keys:[REDACTED]}",
		in.SellerID, in.ActiveEnvironment, in.ProductionPartnerID, in.StagingPartnerID)
}
func (in SavePartnerConfigInput) GoString() string { return in.String() }

// AppConfigStatus is a safe, non-secret projection of Shopee Open Platform configuration.
// PartnerKey is NEVER included here.
type AppConfigStatus struct {
	Configured              bool       `json:"configured"`
	ConfigSource            string     `json:"config_source"` // DATABASE | ENVIRONMENT | UNCONFIGURED
	PartnerID               int64      `json:"partner_id"`
	PartnerKeyConfigured    bool       `json:"partner_key_configured"`
	StagingPartnerID        int64      `json:"staging_partner_id"`
	StagingKeyConfigured    bool       `json:"staging_key_configured"`
	StagingKeyVersion       int        `json:"staging_key_version"`
	ProductionPartnerID     int64      `json:"production_partner_id"`
	ProductionKeyConfigured bool       `json:"production_key_configured"`
	ProductionKeyVersion    int        `json:"production_key_version"`
	Environment             string     `json:"environment"`
	ActiveBaseURL           string     `json:"active_base_url"`
	ProductionBaseURL       string     `json:"production_base_url"`
	StagingBaseURL          string     `json:"staging_base_url"`
	OAuthCallbackURL        string     `json:"oauth_callback_url"`
	ApplicationStatus       string     `json:"application_status"`
	GrantedPermissions      []string   `json:"granted_permissions"`
	UpdatedAt               *time.Time `json:"updated_at,omitempty"`
}

type EnvironmentCheckResult struct {
	Environment      string             `json:"environment"`
	PartnerID        int64              `json:"partner_id"`
	BaseURL          string             `json:"base_url"`
	Configured       bool               `json:"configured"`
	Reachable        bool               `json:"reachable"`
	SignatureValid   bool               `json:"signature_valid"`
	AuthedShopsCount int                `json:"authed_shops_count"`
	AuthedShops      []ShopeeAuthedShop `json:"authed_shops"`
	SampleAuthURL    string             `json:"sample_auth_url,omitempty"`
	RequestID        string             `json:"request_id,omitempty"`
	Message          string             `json:"message"`
}

// SellerStore represents one Store belonging to a Seller (One Seller -> Multiple Stores).
type SellerStore struct {
	ID                        string               `json:"id"`
	SellerID                  string               `json:"seller_id"`
	StoreCode                 string               `json:"store_code"`
	StoreName                 string               `json:"store_name"`
	Description               string               `json:"description"`
	InventoryMode             string               `json:"inventory_mode"`
	DefaultWarehouseID        string               `json:"default_warehouse_id,omitempty"`
	MaxMarketplaceConnections int                  `json:"max_marketplace_connections"`
	ConnectedChannelsCount    int                  `json:"connected_channels_count"`
	Status                    string               `json:"status"`
	CreatedAt                 time.Time            `json:"created_at"`
	LogoURL                   string               `json:"logo_url,omitempty"`
	ChannelAccounts           []ChannelAccountView `json:"channel_accounts"`
}

type CreateSellerStoreInput struct {
	SellerID                  string
	StoreCode                 string
	StoreName                 string
	Description               string
	InventoryMode             string
	DefaultWarehouseID        string
	MaxMarketplaceConnections int
	LogoURL                   string // optional data:image/(png|jpeg|webp);base64,...
}

// ChannelAccountView represents one connected Marketplace Account under a Seller Store.
// Tokens are NEVER exposed in this read model.
type ChannelAccountView struct {
	ID                  string     `json:"id"`
	SellerID            string     `json:"seller_id"`
	SellerStoreID       string     `json:"seller_store_id"`
	SellerStoreCode     string     `json:"seller_store_code"`
	SellerStoreName     string     `json:"seller_store_name"`
	IntegrationStoreID  string     `json:"integration_store_id,omitempty"`
	ChannelCode         string     `json:"channel_code"`
	ChannelName         string     `json:"channel_name"`
	ExternalShopID      string     `json:"external_shop_id"`
	AccountIdentifier   string     `json:"account_identifier"`
	ShopName            string     `json:"shop_name"`
	CustomName          bool       `json:"custom_name"`
	ConnectionStatus    string     `json:"connection_status"`
	AuthorizationStatus string     `json:"authorization_status"`
	APIStatus           string     `json:"api_status"`
	HasEncryptedToken   bool       `json:"has_encrypted_token"`
	AccessExpiresAt     *time.Time `json:"access_expires_at,omitempty"`
	RefreshExpiresAt    *time.Time `json:"refresh_expires_at,omitempty"`
	ConnectedAt         *time.Time `json:"connected_at,omitempty"`
	LastSyncedAt        *time.Time `json:"last_synced_at,omitempty"`
	// DisconnectedAt is when the account was disconnected (connection_status DISCONNECTED), else nil.
	DisconnectedAt     *time.Time `json:"disconnected_at,omitempty"`
	GrantedPermissions []string   `json:"granted_permissions"`
}

// OAuthStateRecord binds an outgoing Shopee OAuth flow to an authenticated Seller and Store.
type OAuthStateRecord struct {
	SellerID      string
	SellerStoreID string
	ReturnPath    string
}

type ConnectShopeeParams struct {
	SellerID           string
	SellerStoreID      string
	ShopID             int64
	ShopName           string
	AccessToken        string
	RefreshToken       string
	AccessExpiresAt    time.Time
	RefreshExpiresAt   time.Time
	GrantedPermissions []string
}

type StoredShopeeAccount struct {
	ChannelAccountID   string
	SellerID           string
	SellerStoreID      string
	IntegrationStoreID string
	ExternalShopID     int64
	ShopName           string
}

// Repository persists encrypted Shopee Partner configs, Seller Stores, Channel Accounts,
// single-use OAuth states, encrypted shop tokens, and verified webhook events.
// Role interfaces (interface segregation, architecture review R2). Code that
// needs one concern depends on its role interface; Repository composes them
// for the Service, and the PostgreSQL store implements all of them.

// PartnerConfigRepository stores per-seller marketplace app credentials.
type PartnerConfigRepository interface {
	GetPartnerConfig(ctx context.Context, sellerID string) (SellerPartnerConfig, bool, error)
	SavePartnerConfig(ctx context.Context, in SavePartnerConfigInput) (SellerPartnerConfig, error)
	FindSellerByShopID(ctx context.Context, shopID int64) (string, error)
}

// SellerStoreRepository manages PROViO stores that channel accounts attach to.
type SellerStoreRepository interface {
	ListSellerStores(ctx context.Context, sellerID string) ([]SellerStore, error)
	CreateSellerStore(ctx context.Context, in CreateSellerStoreInput) (SellerStore, error)
	UpdateSellerStore(ctx context.Context, in UpdateSellerStoreInput) (SellerStore, error)
	DeleteSellerStore(ctx context.Context, sellerID, storeID, confirmCode string) (DeleteSellerStoreResult, error)
	VerifyStoreReadyForConnect(ctx context.Context, sellerID, sellerStoreID string) (SellerStore, error)
}

// OAuthStateRepository keeps one-time OAuth state tokens.
type OAuthStateRepository interface {
	SaveOAuthState(ctx context.Context, stateHash string, rec OAuthStateRecord, expiresAt time.Time) error
	ConsumeOAuthState(ctx context.Context, stateHash string, now time.Time) (OAuthStateRecord, error)
}

// ChannelAccountRepository manages connected marketplace accounts and their
// encrypted credentials.
type ChannelAccountRepository interface {
	UpsertConnectedShopeeAccount(ctx context.Context, p ConnectShopeeParams) (ChannelAccountView, error)
	ListChannelAccounts(ctx context.Context, sellerID, sellerStoreID string) ([]ChannelAccountView, error)
	GetShopeeAccount(ctx context.Context, sellerID, channelAccountID string) (StoredShopeeAccount, error)
	GetShopCredential(ctx context.Context, sellerID, integrationStoreID string) (providers.ShopCredential, error)
	SaveShopCredential(ctx context.Context, sellerID, integrationStoreID string, cred providers.ShopCredential) error
	DisconnectChannelAccount(ctx context.Context, sellerID, channelAccountID string) error
	RenameChannelAccount(ctx context.Context, sellerID, actorUserID, channelAccountID, name string) error
	MoveChannelAccount(ctx context.Context, sellerID, actorUserID, channelAccountID, targetStoreID string) error
	TouchChannelSynced(ctx context.Context, sellerID, channelAccountID, integrationStoreID string) error
}

// OrderEventRepository queues marketplace order webhooks (audit F-07).
type OrderEventRepository interface {
	RecordShopeeWebhook(ctx context.Context, externalEventID, eventType string, shopID int64, rawPayload []byte, occurredAt time.Time) (duplicate bool, err error)
	PendingOrderEvents(ctx context.Context, limit int) ([]ChannelOrderEvent, error)
	// FinishOrderEvents marks events PROCESSED or STALE, or counts a failed
	// attempt (RETRY; FAILED after 5 attempts).
	FinishOrderEvents(ctx context.Context, ids []string, status, errMsg string) error
	// OrderUpdateTimes returns the stored channel update_time per order SN.
	OrderUpdateTimes(ctx context.Context, sellerID, channelCode string, orderSNs []string) (map[string]time.Time, error)
}

// ChannelOrderRepository stores pulled orders and their settlements.
type ChannelOrderRepository interface {
	UpsertSyncedOrders(ctx context.Context, sellerID, sellerStoreID, channelAccountID string, orders []SyncedOrderInput) (ordersCount, escrowsCount int, err error)
	UnitemisedOrders(ctx context.Context, sellerID, channelAccountID string, limit int) ([]string, error)
	SaveSettlements(ctx context.Context, sellerID, channelAccountID string, orders []SyncedOrderInput) (int, error)
}

// CatalogRepository stores pulled channel listings.
type CatalogRepository interface {
	UpsertSyncedCatalog(ctx context.Context, sellerID, sellerStoreID, channelAccountID, integrationStoreID string, items []SyncedProductInput) (productsCount, variantsCount int, err error)
}

// WalletRepository stores marketplace wallet movements.
type WalletRepository interface {
	WalletCoverage(ctx context.Context, channelAccountID string) (from, to time.Time, err error)
	SaveWallet(ctx context.Context, sellerID, channelAccountID string, from, to time.Time, moves []WalletMovement) error
	FinishWallet(ctx context.Context, sellerID, channelAccountID string, pending *float64, syncErr error) error
}

// ChannelReadModel serves list views of orders and mappings.
type ChannelReadModel interface {
	ListUnifiedOrders(ctx context.Context, sellerID, sellerStoreID string) ([]UnifiedOrderView, error)
	ListSalesOrders(ctx context.Context, sellerID, sellerStoreID string) ([]SalesOrderView, error)
	ListChannelMappings(ctx context.Context, sellerID string) ([]ChannelMappingView, error)
}

// Repository is everything the channel integration Service persists.
type Repository interface {
	PartnerConfigRepository
	SellerStoreRepository
	OAuthStateRepository
	ChannelAccountRepository
	OrderEventRepository
	ChannelOrderRepository
	CatalogRepository
	WalletRepository
	ChannelReadModel
}
