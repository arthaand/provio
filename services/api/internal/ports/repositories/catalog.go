package repositories

import (
	"context"
	"errors"

	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/domain/mapping"
)

// ErrConflict means the write collides with existing data (for example a Shopee
// variation already mapped to another Loopa variant).
var ErrConflict = errors.New("conflict with existing data")

// StoreRef is a connected store that belongs to one merchant.
type StoreRef struct {
	ID              string
	ProviderCode    string
	ExternalStoreID string
}

// VariantMappingRow is a stored variant mapping, returned for listing.
type VariantMappingRow struct {
	StoreID        string
	ShopID         string
	ItemID         int64
	ModelID        int64
	ShopeeSKU      string
	LoopaStoreID   string
	LoopaProductID string
	LoopaVariantID string
	InternalSKU    string
	Status         string
}

type MappingRepository interface {
	// GetStore returns ErrNotFound when the store does not belong to merchantID.
	GetStore(ctx context.Context, merchantID, storeID string) (StoreRef, error)
	// CreateVariantMappings writes the whole batch atomically or not at all.
	CreateVariantMappings(ctx context.Context, merchantID, storeID string, batch []mapping.VariantMapping) error
	ListVariantMappings(ctx context.Context, merchantID string, limit int) ([]VariantMappingRow, error)
}

// AllocationRule is the stored allocation for one channel (store) of one SKU.
type AllocationRule struct {
	StoreID string
	Mode    allocation.Mode
	Value   int
	Min     int
	Max     *int
}

// AllocationState is the current snapshot and rules of one SKU at one warehouse.
type AllocationState struct {
	Snapshot allocation.Snapshot
	Rules    []AllocationRule
}

type InventoryRepository interface {
	UpsertSnapshot(ctx context.Context, merchantID, sku, warehouse string, snap allocation.Snapshot) error
	// GetAllocationState returns ErrNotFound when no snapshot exists for the SKU.
	GetAllocationState(ctx context.Context, merchantID, sku, warehouse string) (AllocationState, error)
	// ReplaceAllocations locks the snapshot row, runs compute on it, and replaces
	// the rules only if compute succeeds. Everything happens in one transaction.
	ReplaceAllocations(ctx context.Context, merchantID, sku, warehouse string,
		rules []AllocationRule, compute func(allocation.Snapshot) (allocation.Result, error)) (allocation.Result, error)
}

// LoopaVariantRef is the Loopa side of a SKU mapping.
type LoopaVariantRef struct {
	VariantID string // Loopa ProductSKU.id, used as sku_id by Loopa inventory
	StoreID   string
}

type LoopaRefResolver interface {
	// FindLoopaVariant returns ErrNotFound when the SKU has no active mapping.
	FindLoopaVariant(ctx context.Context, merchantID, sku string) (LoopaVariantRef, error)
}

// SnapshotSourceWriter records stock read from the inventory owner while
// keeping the merchant's safety stock.
type SnapshotSourceWriter interface {
	UpsertSnapshotFromSource(ctx context.Context, merchantID, sku, warehouse string, onHand, reserved int) (allocation.Snapshot, error)
}
