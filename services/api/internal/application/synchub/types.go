// Package synchub implements PROVIO's Central Product & Inventory Synchronization Hub.
//
// Core invariants:
//  1. PROVIO is the single Central Product & Inventory Hub. Every cross-channel
//     flow routes through PROVIO (e.g. Shopee -> PROVIO -> Loopa); direct
//     channel-to-channel coupling is forbidden.
//  2. Available Stock = max(0, Physical Stock - Reserved Stock - Safety Stock).
//     Channel stock NEVER overwrites PROVIO master inventory automatically.
//  3. SKU matching uses validated SKU codes or explicit mappings — never product names.
//  4. External marketplace HTTP calls run strictly inside asynchronous background
//     workers with rate limiting, exponential backoff, idempotency keys, and DLQ —
//     never synchronously inside user HTTP request handlers.
package synchub

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidRoute        = errors.New("invalid synchronization route or channel selection")
	ErrInvalidScope        = errors.New("invalid synchronization scope or empty selection")
	ErrJobNotFound         = errors.New("synchronization job not found")
	ErrInvalidJobState     = errors.New("job state transition is not permitted")
	ErrConflictNotFound    = errors.New("synchronization conflict not found")
	ErrInventoryAuthority  = errors.New("channel stock cannot overwrite PROViO master inventory directly; use reconciliation")
	ErrDuplicateSKUMapping = errors.New("duplicate external SKU mapping conflict")
	// Manual / bulk SKU mapping checks (each maps to its own API error code).
	ErrListingNotFound        = errors.New("marketplace listing not found on this account")
	ErrListingVariantRequired = errors.New("marketplace listing has variants; choose the variant")
	ErrListingAlreadyMapped   = errors.New("marketplace listing is already mapped to another master SKU")
	ErrStoreAccessDenied      = errors.New("no access to this store's marketplace account")
	ErrVariantNotFound        = errors.New("master product variant not found")
	ErrChannelNotConnected    = errors.New("target marketplace channel is not connected")
)

// NewUUIDv7 generates an RFC 9562 time-ordered UUID v7 string.
func NewUUIDv7() string {
	var b [16]byte
	ms := uint64(time.Now().UTC().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		binary.BigEndian.PutUint64(b[8:], uint64(time.Now().UnixNano()))
	}
	b[6] = (b[6] & 0x0f) | 0x70 // version 7
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 / 9562 variant
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	)
}

// ComputeAvailableStock enforces the canonical PROVIO formula:
//
//	Available Stock = max(0, Physical Stock - Reserved Stock - Safety Stock)
func ComputeAvailableStock(physicalStock, reservedStock, safetyStock int) int {
	avail := max(0, physicalStock) - max(0, reservedStock) - max(0, safetyStock)
	if avail < 0 {
		return 0
	}
	return avail
}

// NormalizeSKU normalizes a SKU code for deterministic SKU-only matching (never product name!).
func NormalizeSKU(sku string) string {
	return strings.ToUpper(strings.TrimSpace(sku))
}

const (
	RouteShopeeToPROVIOToLoopa     = "SHOPEE_TO_PROVIO_TO_LOOPA"
	RouteShopeeToPROVIOToShopee    = "SHOPEE_TO_PROVIO_TO_SHOPEE"
	RouteLoopaToPROVIOToShopee     = "LOOPA_TO_PROVIO_TO_SHOPEE"
	RouteLoopaToPROVIOToLoopa      = "LOOPA_TO_PROVIO_TO_LOOPA"
	RouteShopeeToPROVIOToTikTok    = "SHOPEE_TO_PROVIO_TO_TIKTOK"
	RouteShopeeToPROVIOToTokopedia = "SHOPEE_TO_PROVIO_TO_TOKOPEDIA"
	RouteShopeeToPROVIOToShopify   = "SHOPEE_TO_PROVIO_TO_SHOPIFY"
	RouteShopeeToPROVIO            = "SHOPEE_TO_PROVIO"
	RouteLoopaToPROVIO             = "LOOPA_TO_PROVIO"
	RouteTikTokToPROVIO            = "TIKTOK_TO_PROVIO"
	RouteTokopediaToPROVIO         = "TOKOPEDIA_TO_PROVIO"
	RouteShopifyToPROVIO           = "SHOPIFY_TO_PROVIO"
	RoutePROVIOToShopee            = "PROVIO_TO_SHOPEE"
	RoutePROVIOToLoopa             = "PROVIO_TO_LOOPA"
	RoutePROVIOToTikTok            = "PROVIO_TO_TIKTOK"
	RoutePROVIOToTokopedia         = "PROVIO_TO_TOKOPEDIA"
	RoutePROVIOToShopify           = "PROVIO_TO_SHOPIFY"
	RoutePROVIOToAllChannels       = "PROVIO_TO_ALL_CHANNELS"
)

type RouteSpec struct {
	RoutePattern       string
	SourceChannel      string // SHOPEE | LOOPA | TIKTOK | TOKOPEDIA | PROVIO
	DestinationChannel string // PROVIO | SHOPEE | LOOPA | TIKTOK | TOKOPEDIA | ALL_CHANNELS
	Direction          string // INBOUND | OUTBOUND | BRIDGE
	InboundChannel     string // non-empty when pulling through PROVIO first
	OutboundChannels   []string
}

func ParseProductRoute(route string) (RouteSpec, error) {
	switch strings.ToUpper(strings.TrimSpace(route)) {
	case RouteShopeeToPROVIOToLoopa:
		return RouteSpec{
			RoutePattern:       RouteShopeeToPROVIOToLoopa,
			SourceChannel:      "SHOPEE",
			DestinationChannel: "LOOPA",
			Direction:          "BRIDGE",
			InboundChannel:     "SHOPEE",
			OutboundChannels:   []string{"LOOPA"},
		}, nil
	case RouteShopeeToPROVIOToShopee:
		return RouteSpec{
			RoutePattern:       RouteShopeeToPROVIOToShopee,
			SourceChannel:      "SHOPEE",
			DestinationChannel: "SHOPEE",
			Direction:          "BRIDGE",
			InboundChannel:     "SHOPEE",
			OutboundChannels:   []string{"SHOPEE"},
		}, nil
	case RouteLoopaToPROVIOToShopee:
		return RouteSpec{
			RoutePattern:       RouteLoopaToPROVIOToShopee,
			SourceChannel:      "LOOPA",
			DestinationChannel: "SHOPEE",
			Direction:          "BRIDGE",
			InboundChannel:     "LOOPA",
			OutboundChannels:   []string{"SHOPEE"},
		}, nil
	case RouteLoopaToPROVIOToLoopa:
		return RouteSpec{
			RoutePattern:       RouteLoopaToPROVIOToLoopa,
			SourceChannel:      "LOOPA",
			DestinationChannel: "LOOPA",
			Direction:          "BRIDGE",
			InboundChannel:     "LOOPA",
			OutboundChannels:   []string{"LOOPA"},
		}, nil
	case RouteShopeeToPROVIOToTikTok:
		return RouteSpec{
			RoutePattern:       RouteShopeeToPROVIOToTikTok,
			SourceChannel:      "SHOPEE",
			DestinationChannel: "TIKTOK_SHOP",
			Direction:          "BRIDGE",
			InboundChannel:     "SHOPEE",
			OutboundChannels:   []string{"TIKTOK_SHOP"},
		}, nil
	case RouteShopeeToPROVIOToTokopedia:
		return RouteSpec{
			RoutePattern:       RouteShopeeToPROVIOToTokopedia,
			SourceChannel:      "SHOPEE",
			DestinationChannel: "TOKOPEDIA",
			Direction:          "BRIDGE",
			InboundChannel:     "SHOPEE",
			OutboundChannels:   []string{"TOKOPEDIA"},
		}, nil
	case RouteShopeeToPROVIOToShopify:
		return RouteSpec{
			RoutePattern:       RouteShopeeToPROVIOToShopify,
			SourceChannel:      "SHOPEE",
			DestinationChannel: "SHOPIFY",
			Direction:          "BRIDGE",
			InboundChannel:     "SHOPEE",
			OutboundChannels:   []string{"SHOPIFY"},
		}, nil
	case RouteShopeeToPROVIO:
		return RouteSpec{
			RoutePattern:       RouteShopeeToPROVIO,
			SourceChannel:      "SHOPEE",
			DestinationChannel: "PROVIO",
			Direction:          "INBOUND",
			InboundChannel:     "SHOPEE",
		}, nil
	case RouteLoopaToPROVIO:
		return RouteSpec{
			RoutePattern:       RouteLoopaToPROVIO,
			SourceChannel:      "LOOPA",
			DestinationChannel: "PROVIO",
			Direction:          "INBOUND",
			InboundChannel:     "LOOPA",
		}, nil
	case RouteTikTokToPROVIO:
		return RouteSpec{
			RoutePattern:       RouteTikTokToPROVIO,
			SourceChannel:      "TIKTOK_SHOP",
			DestinationChannel: "PROVIO",
			Direction:          "INBOUND",
			InboundChannel:     "TIKTOK_SHOP",
		}, nil
	case RouteTokopediaToPROVIO:
		return RouteSpec{
			RoutePattern:       RouteTokopediaToPROVIO,
			SourceChannel:      "TOKOPEDIA",
			DestinationChannel: "PROVIO",
			Direction:          "INBOUND",
			InboundChannel:     "TOKOPEDIA",
		}, nil
	case RouteShopifyToPROVIO:
		return RouteSpec{
			RoutePattern:       RouteShopifyToPROVIO,
			SourceChannel:      "SHOPIFY",
			DestinationChannel: "PROVIO",
			Direction:          "INBOUND",
			InboundChannel:     "SHOPIFY",
		}, nil
	case RoutePROVIOToShopee:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToShopee,
			SourceChannel:      "PROVIO",
			DestinationChannel: "SHOPEE",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"SHOPEE"},
		}, nil
	case RoutePROVIOToLoopa:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToLoopa,
			SourceChannel:      "PROVIO",
			DestinationChannel: "LOOPA",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"LOOPA"},
		}, nil
	case RoutePROVIOToTikTok:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToTikTok,
			SourceChannel:      "PROVIO",
			DestinationChannel: "TIKTOK_SHOP",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"TIKTOK_SHOP"},
		}, nil
	case RoutePROVIOToTokopedia:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToTokopedia,
			SourceChannel:      "PROVIO",
			DestinationChannel: "TOKOPEDIA",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"TOKOPEDIA"},
		}, nil
	case RoutePROVIOToShopify:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToShopify,
			SourceChannel:      "PROVIO",
			DestinationChannel: "SHOPIFY",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"SHOPIFY"},
		}, nil
	default:
		return RouteSpec{}, fmt.Errorf("%w: %s", ErrInvalidRoute, route)
	}
}

func ParseInventoryRoute(route string) (RouteSpec, error) {
	switch strings.ToUpper(strings.TrimSpace(route)) {
	case RouteShopeeToPROVIOToLoopa:
		return RouteSpec{
			RoutePattern:       RouteShopeeToPROVIOToLoopa,
			SourceChannel:      "SHOPEE",
			DestinationChannel: "LOOPA",
			Direction:          "HUB_RELAY",
			InboundChannel:     "SHOPEE",
			OutboundChannels:   []string{"LOOPA"},
		}, nil
	case RoutePROVIOToShopee:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToShopee,
			SourceChannel:      "PROVIO",
			DestinationChannel: "SHOPEE",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"SHOPEE"},
		}, nil
	case RoutePROVIOToLoopa:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToLoopa,
			SourceChannel:      "PROVIO",
			DestinationChannel: "LOOPA",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"LOOPA"},
		}, nil
	case RoutePROVIOToTikTok:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToTikTok,
			SourceChannel:      "PROVIO",
			DestinationChannel: "TIKTOK_SHOP",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"TIKTOK_SHOP"},
		}, nil
	case RoutePROVIOToTokopedia:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToTokopedia,
			SourceChannel:      "PROVIO",
			DestinationChannel: "TOKOPEDIA",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"TOKOPEDIA"},
		}, nil
	case RoutePROVIOToShopify:
		return RouteSpec{
			RoutePattern:       RoutePROVIOToShopify,
			SourceChannel:      "PROVIO",
			DestinationChannel: "SHOPIFY",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"SHOPIFY"},
		}, nil
	case RoutePROVIOToAllChannels, "PROVIO_TO_ALL":
		return RouteSpec{
			RoutePattern:       RoutePROVIOToAllChannels,
			SourceChannel:      "PROVIO",
			DestinationChannel: "ALL_CHANNELS",
			Direction:          "OUTBOUND",
			OutboundChannels:   []string{"SHOPEE", "LOOPA", "TIKTOK_SHOP", "TOKOPEDIA", "SHOPIFY"},
		}, nil
	default:
		return RouteSpec{}, fmt.Errorf("%w: %s", ErrInvalidRoute, route)
	}
}

// --- Read Models & Payloads ---

type ChannelConnectionSummary struct {
	ChannelCode      string     `json:"channel_code"`
	ChannelName      string     `json:"channel_name"`
	Connected        bool       `json:"connected"`
	ConnectedCount   int        `json:"connected_count"`
	AccountID        string     `json:"account_id,omitempty"`
	StoreName        string     `json:"store_name,omitempty"`
	SellerStoreCode  string     `json:"seller_store_code,omitempty"`
	ExternalStoreID  string     `json:"external_store_id,omitempty"`
	APIHealth        string     `json:"api_health"`
	MappedSKUs       int        `json:"mapped_skus"`
	LastSynchronized *time.Time `json:"last_synchronized,omitempty"`
}

type SyncDashboardSummary struct {
	TotalMasterProducts    int                        `json:"total_master_products"`
	TotalMasterSKUs        int                        `json:"total_master_skus"`
	TotalConnectedProducts int                        `json:"total_connected_products"`
	ProductsNotSynced      int                        `json:"products_not_synced"`
	SyncFailedCount        int                        `json:"sync_failed_count"`
	InventoryMismatches    int                        `json:"inventory_mismatches"`
	OpenConflicts          int                        `json:"open_conflicts"`
	OpenDLQCount           int                        `json:"open_dlq_count"`
	LastSynchronization    *time.Time                 `json:"last_synchronization,omitempty"`
	ChannelStatuses        []ChannelConnectionSummary `json:"channel_statuses"`
	RecentJobs             []SyncJobSummary           `json:"recent_jobs"`
	ActionableErrors       []SyncErrorAlert           `json:"actionable_errors"`
}

type SyncErrorAlert struct {
	ID          string    `json:"id"`
	JobID       string    `json:"job_id"`
	ChannelCode string    `json:"channel_code"`
	InternalSKU string    `json:"internal_sku"`
	ProductName string    `json:"product_name"`
	ErrorType   string    `json:"error_type"`
	Message     string    `json:"message"`
	OccurredAt  time.Time `json:"occurred_at"`
}

type SyncableProductRow struct {
	ProductID        string             `json:"product_id"`
	MasterSKU        string             `json:"master_sku"`
	Name             string             `json:"name"`
	Description      string             `json:"description"`
	Category         string             `json:"category"`
	Brand            string             `json:"brand"`
	ImageURL         string             `json:"image_url"`
	Status           string             `json:"status"`
	SellingPrice     float64            `json:"selling_price"`
	VariantsCount    int                `json:"variants_count"`
	AvailableStock   int                `json:"available_stock"`
	MappedChannels   []string           `json:"mapped_channels"`
	ChannelSKUs      map[string]string  `json:"channel_skus"`
	ChannelPrices    map[string]float64 `json:"channel_prices"`
	ChannelTitles    map[string]string  `json:"channel_titles"`
	HasPriceConflict bool               `json:"has_price_conflict"`
	UpdatedAt        time.Time          `json:"updated_at"`
}

type FieldDiff struct {
	Field       string `json:"field"`
	BeforeValue any    `json:"before_value"`
	AfterValue  any    `json:"after_value"`
	Changed     bool   `json:"changed"`
	Conflict    bool   `json:"conflict"`
}

type ProductSyncPreviewItem struct {
	ProductID          string      `json:"product_id"`
	ProductName        string      `json:"product_name"`
	MasterSKU          string      `json:"master_sku"`
	SourceChannel      string      `json:"source_channel"`
	DestinationChannel string      `json:"destination_channel"`
	SourceSKU          string      `json:"source_sku"`
	DestinationSKU     string      `json:"destination_sku"`
	Category           string      `json:"category"`
	VariantsCount      int         `json:"variants_count"`
	ImageURL           string      `json:"image_url"`
	Action             string      `json:"action"` // CREATE_LISTING | UPDATE_FIELDS | INBOUND_IMPORT | NO_CHANGE
	FieldChanges       []FieldDiff `json:"field_changes"`
	HasConflict        bool        `json:"has_conflict"`
}

type ProductSyncPreviewResponse struct {
	RoutePattern       string                   `json:"route_pattern"`
	SourceChannel      string                   `json:"source_channel"`
	DestinationChannel string                   `json:"destination_channel"`
	Scope              string                   `json:"scope"`
	SelectedFields     []string                 `json:"selected_fields"`
	TotalCandidates    int                      `json:"total_candidates"`
	WillModifyCount    int                      `json:"will_modify_count"`
	ConflictsDetected  int                      `json:"conflicts_detected"`
	Items              []ProductSyncPreviewItem `json:"items"`
}

type StartProductSyncInput struct {
	SellerID        string
	StoreID         string // optional Seller Store the sync is limited to
	SourceAccountID string // optional explicit source channel account
	DestAccountID   string // optional explicit destination channel account
	ActorUserID     string
	ActorName       string
	RoutePattern    string
	Scope           string   // FULL | SELECTIVE
	SelectedFields  []string // name, description, images, category, attributes, variants, sku, status, selling_price
	ProductIDs      []string
	CategoryFilter  string
	SearchQuery     string
	IdempotencyKey  string
}

type InventorySyncRow struct {
	VariantID            string         `json:"variant_id"`
	ProductID            string         `json:"product_id"`
	ParentSKU            string         `json:"parent_sku"`
	MasterSKU            string         `json:"master_sku"`
	ProductName          string         `json:"product_name"`
	VariantName          string         `json:"variant_name"`
	ImageURL             string         `json:"image_url"`
	Category             string         `json:"category"`
	WarehouseID          string         `json:"warehouse_id"`
	WarehouseCode        string         `json:"warehouse_code"`
	WarehouseName        string         `json:"warehouse_name"`
	PhysicalStock        int            `json:"physical_stock"`
	ReservedStock        int            `json:"reserved_stock"`
	SafetyStock          int            `json:"safety_stock"`
	AvailableStock       int            `json:"available_stock"`
	ChannelAllocation    map[string]int `json:"channel_allocation"`
	ChannelReported      map[string]int `json:"channel_reported"`
	ShopeeWarehouseStock map[string]int `json:"shopee_warehouse_stock"`
	LastSyncedStock      map[string]int `json:"last_synced_stock"`
	MappedChannels       []string       `json:"mapped_channels"`
	HasMismatch          bool           `json:"has_mismatch"`
	LastSyncedAt         *time.Time     `json:"last_synced_at,omitempty"`
}

type StartInventorySyncInput struct {
	SellerID       string
	StoreID        string
	ActorUserID    string
	ActorName      string
	RoutePattern   string // PROVIO_TO_SHOPEE | PROVIO_TO_LOOPA | PROVIO_TO_ALL_CHANNELS
	Mode           string // FULL | SELECTIVE | SINGLE | BULK
	VariantIDs     []string
	SKUs           []string
	WarehouseID    string
	IdempotencyKey string
	// TriggerType records what started the job: MANUAL (a user), EVENT (a stock
	// change in PROVIO), or SCHEDULED (the interval scheduler). Empty means MANUAL.
	TriggerType string
}

type SKUMappingRow struct {
	ID                string    `json:"id"`
	MasterProductID   string    `json:"master_product_id"`
	MasterVariantID   string    `json:"master_variant_id"`
	ParentSKU         string    `json:"parent_sku"`
	MasterSKU         string    `json:"master_sku"`
	ProductName       string    `json:"product_name"`
	VariantName       string    `json:"variant_name"`
	ChannelAccountID  string    `json:"channel_account_id"`
	ChannelCode       string    `json:"channel_code"`
	StoreName         string    `json:"store_name"`
	ExternalProductID string    `json:"external_product_id"`
	ExternalVariantID string    `json:"external_variant_id"`
	ExternalSKU       string    `json:"external_sku"`
	MappingMethod     string    `json:"mapping_method"`
	ValidationStatus  string    `json:"validation_status"`
	SyncEnabled       bool      `json:"sync_enabled"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type UnmappedChannelSKURow struct {
	ChannelVariantID  string  `json:"channel_variant_id"`
	ChannelAccountID  string  `json:"channel_account_id"`
	ChannelCode       string  `json:"channel_code"`
	StoreName         string  `json:"store_name"`
	ExternalProductID string  `json:"external_product_id"`
	ExternalVariantID string  `json:"external_variant_id"`
	ExternalSKU       string  `json:"external_sku"`
	ListingName       string  `json:"listing_name"`
	VariantName       string  `json:"variant_name"`
	SellingPrice      float64 `json:"selling_price"`
	ChannelQty        int     `json:"channel_qty"`
	ImageURL          string  `json:"image_url"`
	SuggestedMasterID string  `json:"suggested_master_variant_id,omitempty"`
	SuggestedSKU      string  `json:"suggested_master_sku,omitempty"`
}

type DuplicateSKURow struct {
	ExternalSKU string   `json:"external_sku"`
	ChannelCode string   `json:"channel_code"`
	StoreName   string   `json:"store_name"`
	Occurrences int      `json:"occurrences"`
	ListingIDs  []string `json:"listing_ids"`
}

type UpsertSKUMappingInput struct {
	SellerID          string
	ActorUserID       string
	MasterVariantID   string
	ChannelAccountID  string
	ExternalProductID string
	ExternalVariantID string
	ExternalSKU       string
	MappingMethod     string // MANUAL | BULK | AUTO_SKU
	// AllowedStoreIDs, when set, limits the channel account to these Seller Stores (the caller's access).
	AllowedStoreIDs []string
}

type SyncConflictRow struct {
	ID                 string     `json:"id"`
	JobID              string     `json:"job_id,omitempty"`
	ChannelCode        string     `json:"channel_code"`
	ProductID          string     `json:"product_id,omitempty"`
	VariantID          string     `json:"variant_id,omitempty"`
	InternalSKU        string     `json:"internal_sku"`
	ExternalSKU        string     `json:"external_sku"`
	ProductName        string     `json:"product_name"`
	ConflictType       string     `json:"conflict_type"`
	FieldName          string     `json:"field_name"`
	PROVIOValue        any        `json:"PROVIO_value"`
	SourceValue        any        `json:"source_value"`
	Status             string     `json:"status"`
	ResolutionStrategy string     `json:"resolution_strategy,omitempty"`
	ResolutionNote     string     `json:"resolution_note,omitempty"`
	ResolvedAt         *time.Time `json:"resolved_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

type ResolveConflictInput struct {
	SellerID    string
	ConflictID  string
	ActorUserID string
	Strategy    string // KEEP_PROVIO | USE_SOURCE | MANUAL_REVIEW
	Note        string
}

type SyncJobSummary struct {
	ID                 string     `json:"id"`
	SourceChannel      string     `json:"source_channel"`
	DestinationChannel string     `json:"destination_channel"`
	RoutePattern       string     `json:"route_pattern"`
	JobType            string     `json:"job_type"` // PRODUCT_SYNC | INVENTORY_SYNC
	SyncScope          string     `json:"sync_scope"`
	SelectedFields     []string   `json:"selected_fields"`
	TotalItems         int        `json:"total_items"`
	ProcessedItems     int        `json:"processed_items"`
	SuccessItems       int        `json:"success_items"`
	FailedItems        int        `json:"failed_items"`
	PendingItems       int        `json:"pending_items"`
	Status             string     `json:"status"`
	InitiatedByName    string     `json:"initiated_by_name"`
	DurationMs         int64      `json:"duration_ms"`
	ErrorSummary       string     `json:"error_summary,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	StartedAt          *time.Time `json:"started_at,omitempty"`
	FinishedAt         *time.Time `json:"finished_at,omitempty"`
}

type SyncJobItemDetail struct {
	ID           string         `json:"id"`
	ProductID    string         `json:"product_id,omitempty"`
	VariantID    string         `json:"variant_id,omitempty"`
	InternalSKU  string         `json:"internal_sku"`
	ExternalSKU  string         `json:"external_sku"`
	ProductName  string         `json:"product_name"`
	ActionType   string         `json:"action_type"`
	PreviousQty  *int           `json:"previous_qty,omitempty"`
	RequestedQty int            `json:"requested_qty"`
	AppliedQty   *int           `json:"applied_qty,omitempty"`
	Status       string         `json:"status"`
	ErrorCode    string         `json:"error_code,omitempty"`
	ErrorMessage string         `json:"error_message,omitempty"`
	AttemptCount int            `json:"attempt_count"`
	BeforeData   map[string]any `json:"before_data"`
	AfterData    map[string]any `json:"after_data"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type SyncJobDetail struct {
	Job   SyncJobSummary      `json:"job"`
	Items []SyncJobItemDetail `json:"items"`
}

type SyncSettingRecord struct {
	ID                     string `json:"id"`
	ChannelCode            string `json:"channel_code"` // GLOBAL | SHOPEE | LOOPA
	SyncMode               string `json:"sync_mode"`    // AUTO | MANUAL | SCHEDULED
	AutoSyncEnabled        bool   `json:"auto_sync_enabled"`
	ScheduledCron          string `json:"scheduled_cron"`
	SyncIntervalMinutes    int    `json:"sync_interval_minutes"`
	DefaultSourceOfTruth   string `json:"default_source_of_truth"`
	InventorySyncRule      string `json:"inventory_sync_rule"`
	ConflictResolutionRule string `json:"conflict_resolution_rule"`
	SyncSellingPrice       bool   `json:"sync_selling_price"`
	MaxRetries             int    `json:"max_retries"`
	BackoffBaseSeconds     int    `json:"backoff_base_seconds"`
	RateLimitPerMinute     int    `json:"rate_limit_per_minute"`
	// OrderPullIntervalSeconds controls how often new marketplace orders are pulled (0 = paused).
	OrderPullIntervalSeconds int       `json:"order_pull_interval_seconds"`
	UpdatedAt                time.Time `json:"updated_at"`
}

type SyncFieldMappingRecord struct {
	ID            string `json:"id"`
	ChannelCode   string `json:"channel_code"`
	PROVIOField   string `json:"PROVIO_field"`
	ChannelField  string `json:"channel_field"`
	SyncDirection string `json:"sync_direction"`
	AuthorityRule string `json:"authority_rule"`
	Enabled       bool   `json:"enabled"`
}

// ControlledProductFields are the listing fields a seller can choose to keep per store
// in Sync Settings → Sinkronisasi Produk.
var ControlledProductFields = []string{"name", "description", "selling_price"}
