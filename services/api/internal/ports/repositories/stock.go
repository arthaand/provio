package repositories

import (
	"context"
	"time"

	"PROVIO/api/internal/domain/ledger"
)

// ---------------------------------------------------------------------------
// Master data
// ---------------------------------------------------------------------------

type Warehouse struct {
	ID             string
	Code           string
	Name           string
	WarehouseType  string
	City           string
	Address        string
	ManagerName    string
	StaffCount     int
	CapacityUnits  int
	BinCount       int
	BinCapacity    int
	OccupiedUnits  int
	AvailableStock int
	ReservedStock  int
	Status         string
	CreatedAt      time.Time
}

type WarehouseUpdateInput struct {
	Name          string
	WarehouseType string
	City          string
	Address       string
	ManagerName   string
	StaffCount    int
	CapacityUnits int
	Status        string
}

type WarehouseLocation struct {
	ID            string    `json:"id"`
	WarehouseID   string    `json:"warehouse_id"`
	WarehouseCode string    `json:"warehouse_code"`
	WarehouseName string    `json:"warehouse_name"`
	LocationCode  string    `json:"location_code"`
	ZoneCode      string    `json:"zone_code"`
	AisleCode     string    `json:"aisle_code"`
	RackCode      string    `json:"rack_code"`
	BinCode       string    `json:"bin_code"`
	LocationType  string    `json:"location_type"`
	MaxCapacity   int       `json:"max_capacity"`
	OccupiedQty   int       `json:"occupied_qty"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type StockTransferView struct {
	ID              string    `json:"id"`
	TransferNo      string    `json:"transfer_no"`
	SKU             string    `json:"sku"`
	ProductName     string    `json:"product_name"`
	SourceWarehouse string    `json:"source_warehouse"`
	TargetWarehouse string    `json:"target_warehouse"`
	Quantity        int       `json:"quantity"`
	Reason          string    `json:"reason"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
}

type WarehouseLocationInput struct {
	WarehouseID  string
	LocationCode string
	ZoneCode     string
	AisleCode    string
	RackCode     string
	BinCode      string
	LocationType string
	MaxCapacity  int
	OccupiedQty  int
	Status       string
}

type VariantInput struct {
	SKU         string
	Barcode     string
	ImageURL    string
	Attributes  map[string]string
	Unit        string
	WeightGrams *int
	LengthMM    *int
	WidthMM     *int
	HeightMM    *int
}

// ProductUpdate edits a master product (Master SKU). SKU codes are not editable: they key marketplace
// mappings, the ledger and reports. Variants are matched by ID and must belong to the product.
type ProductUpdate struct {
	Name          string
	Brand         string
	Barcode       string
	Category      string
	Subcategory   string
	CategoryID    string
	SubcategoryID string
	CategoryCode  string
	UOM           string
	ImageURL      string
	Status        string // DRAFT | ACTIVE | INACTIVE
	Variants      []VariantUpdate
}

// VariantUpdate edits one variant's details (not its SKU).
type VariantUpdate struct {
	ID          string
	Barcode     string
	ImageURL    string
	Attributes  map[string]string
	Unit        string
	WeightGrams *int
	LengthMM    *int
	WidthMM     *int
	HeightMM    *int
}

type CategoryNode struct {
	ID            string         `json:"id"`
	ParentID      string         `json:"parent_id,omitempty"`
	Code          string         `json:"code"`
	Name          string         `json:"name"`
	Slug          string         `json:"slug"`
	Icon          string         `json:"icon,omitempty"`
	Color         string         `json:"color,omitempty"`
	Level         int            `json:"level"`
	SortOrder     int            `json:"sort_order"`
	IsLeaf        bool           `json:"is_leaf"`
	IsActive      bool           `json:"is_active"`
	Subcategories []CategoryNode `json:"subcategories,omitempty"`
}

type RegenerateSKUsResult struct {
	ProductsClassified int `json:"products_classified"`
	ParentSKUsUpdated  int `json:"parent_skus_updated"`
	VariantSKUsUpdated int `json:"variant_skus_updated"`
}

type VariantCostPriceUpdate struct {
	VariantID string  `json:"variant_id,omitempty"`
	SKU       string  `json:"sku,omitempty"`
	ParentSKU string  `json:"parent_sku,omitempty"`
	CostPrice float64 `json:"cost_price"`
}

type VariantCostPriceResult struct {
	Updated  int      `json:"updated"`
	NotFound []string `json:"not_found"`
}

type ProductInput struct {
	InternalSKU   string
	Name          string
	Barcode       string
	ImageURL      string
	ImageURLs     []string // gallery, hosted by a marketplace; the first is ImageURL
	VideoURL      string   // hosted by a marketplace
	Brand         string
	Category      string
	Subcategory   string
	CategoryID    string
	SubcategoryID string
	CategoryCode  string
	UOM           string
	ProductType   string
	TrackingType  string
	Status        string // DRAFT (PROViO only, not posted), ACTIVE or INACTIVE; empty = ACTIVE
	Variants      []VariantInput
}

type VariantView struct {
	ID          string
	ProductID   string
	SKU         string
	Barcode     string
	ImageURL    string
	Attributes  map[string]string
	Unit        string
	WeightGrams *int
	LengthMM    *int
	WidthMM     *int
	HeightMM    *int
	Status      string
}

type ProductView struct {
	ID            string
	InternalSKU   string
	Name          string
	Barcode       string
	ImageURL      string
	Brand         string
	Category      string
	Subcategory   string
	CategoryID    string
	SubcategoryID string
	CategoryCode  string
	UOM           string
	ProductType   string
	TrackingType  string
	Status        string
	CreatedAt     time.Time
	Variants      []VariantView
}

// WarehouseRepository manages warehouses, their bin locations and transfer history.
type WarehouseRepository interface {
	CreateWarehouse(ctx context.Context, merchantID, code, name string) (Warehouse, error)
	UpdateWarehouse(ctx context.Context, merchantID, warehouseID string, in WarehouseUpdateInput) (Warehouse, error)
	ListWarehouses(ctx context.Context, merchantID string) ([]Warehouse, error)
	ListTransfers(ctx context.Context, merchantID string, limit int) ([]StockTransferView, error)
	ListWarehouseLocations(ctx context.Context, merchantID, warehouseID string) ([]WarehouseLocation, error)
	CreateWarehouseLocation(ctx context.Context, merchantID string, in WarehouseLocationInput) (WarehouseLocation, error)
	UpdateWarehouseLocation(ctx context.Context, merchantID, locationID string, in WarehouseLocationInput) (WarehouseLocation, error)
	DeleteWarehouseLocation(ctx context.Context, merchantID, locationID string) error
}

// CatalogRepository manages categories, products, variants and their SKUs.
type CatalogRepository interface {
	ListCategories(ctx context.Context) ([]CategoryNode, error)
	UpsertCategories(ctx context.Context, roots []CategoryNode) (int, error)
	ReclassifyAndRegenerateSKUs(ctx context.Context, merchantID string) (RegenerateSKUsResult, error)
	BulkUpdateVariantCostPrices(ctx context.Context, merchantID string, items []VariantCostPriceUpdate) (VariantCostPriceResult, error)
	CreateProduct(ctx context.Context, merchantID string, in ProductInput) (ProductView, error)
	ListProducts(ctx context.Context, merchantID, afterSKU string, limit int) ([]ProductView, error)
	GetProduct(ctx context.Context, merchantID, productID string) (ProductView, error)
	// FindVariantBySKU returns ErrNotFound for an unknown SKU.
	FindVariantBySKU(ctx context.Context, merchantID, sku string) (VariantView, error)
}

// MasterDataRepository composes the master data roles (interface segregation).
type MasterDataRepository interface {
	WarehouseRepository
	CatalogRepository
}

// ---------------------------------------------------------------------------
// Ledger
// ---------------------------------------------------------------------------

type MovementInput struct {
	WarehouseID     string
	VariantID       string
	Type            ledger.MovementType
	Quantity        int
	Deltas          ledger.Deltas
	ReferenceType   string
	ReferenceID     string
	IdempotencyKey  string
	ActorType       string // USER, SYSTEM, CHANNEL
	ActorID         string
	Reason          string
	ReversesEntryID string
	CorrelationID   string
}

type LedgerEntry struct {
	ID              string
	WarehouseID     string
	WarehouseCode   string
	VariantID       string
	SKU             string
	ProductName     string
	VariantName     string
	Type            ledger.MovementType
	Quantity        int
	Deltas          ledger.Deltas
	OnHandAfter     int
	ReservedAfter   int
	DamagedAfter    int
	ReferenceType   string
	ReferenceID     string
	IdempotencyKey  string
	ActorType       string
	ActorID         string
	Reason          string
	ReversesEntryID string
	ReversedBy      string
	CreatedAt       time.Time
}

type BalanceView struct {
	WarehouseID   string
	WarehouseCode string
	VariantID     string
	SKU           string
	ledger.Balance
	UpdatedAt time.Time
}

type LedgerFilter struct {
	SKU         string
	WarehouseID string
	Before      *time.Time
	Limit       int
}

// BalanceCheck runs with the locked balance before move i is applied and can
// reject the whole operation.
type BalanceCheck func(i int, before ledger.Balance) error

type ReservationInput struct {
	MerchantID     string
	WarehouseID    string
	VariantID      string
	OrderRef       string
	ChannelCode    string
	StoreID        string
	Quantity       int
	ExpiresAt      time.Time
	IdempotencyKey string
	ActorType      string
	ActorID        string
}

type ReservationView struct {
	ID            string
	WarehouseID   string
	WarehouseCode string
	VariantID     string
	SKU           string
	OrderRef      string
	ChannelCode   string
	StoreID       string
	Quantity      int
	Status        string
	ExpiresAt     time.Time
	CreatedAt     time.Time
	FinishedAt    *time.Time
	// Marketplace order holds: order number and status, managed automatically.
	OrderSN      string
	OrderStatus  string
	OrderManaged bool
	ProductName  string
	VariantName  string
}

type ReservationFilter struct {
	Status   string
	OrderRef string
	Limit    int
}

type LedgerRepository interface {
	// Post writes all moves atomically and updates balances, the snapshot
	// projection and the outbox. If the first move's idempotency key was used
	// before, the existing entries are returned with replayed=true.
	Post(ctx context.Context, merchantID string, moves []MovementInput, check BalanceCheck) (entries []LedgerEntry, replayed bool, err error)
	GetEntry(ctx context.Context, merchantID, entryID string) (LedgerEntry, error)
	ListEntries(ctx context.Context, merchantID string, f LedgerFilter) ([]LedgerEntry, error)
	ListBalances(ctx context.Context, merchantID, sku string, limit int) ([]BalanceView, error)
	SetSafetyStock(ctx context.Context, merchantID, warehouseID, variantID string, qty int) (BalanceView, error)

	// Reserve atomically checks availability and holds stock (SALES_RESERVATION).
	Reserve(ctx context.Context, in ReservationInput) (res ReservationView, replayed bool, err error)
	// Transition moves a PENDING reservation to COMMITTED, RELEASED or EXPIRED.
	// Repeating the same target is a no-op.
	Transition(ctx context.Context, merchantID, reservationID, to, actorType, actorID string) (ReservationView, error)
	DueReservations(ctx context.Context, now time.Time, limit int) ([]ReservationRef, error)
	ListReservations(ctx context.Context, merchantID string, f ReservationFilter) ([]ReservationView, error)
}

type ReservationRef struct {
	ID         string
	MerchantID string
}
