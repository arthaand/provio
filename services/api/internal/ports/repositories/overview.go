package repositories

import (
	"context"
	"time"

	"sentrix/api/internal/domain/allocation"
)

type StoreView struct {
	ID                  string
	ProviderCode        string
	ProviderName        string
	StoreName           string
	ExternalStoreID     string
	MerchantName        string
	ConnectionStatus    string
	AuthorizationStatus string
	HealthStatus        string
	HasCredential       bool
	ConnectedAt         *time.Time
	LastSyncedAt        *time.Time
	CreatedAt           time.Time
	MappedVariants      int
}

type CapabilityView struct {
	Code       string     `json:"code"`
	Status     string     `json:"status"`
	VerifiedAt *time.Time `json:"verified_at"`
}

type ProviderView struct {
	Code         string
	Name         string
	Status       string
	Capabilities []CapabilityView
}

type InventoryRow struct {
	SKU          string
	ExternalSKU  string
	Warehouse    string
	Snapshot     allocation.Snapshot
	Source       string
	CapturedAt   time.Time
	Rules        []AllocationRule
	ShopeeStore  string
	SyncStatus   string
	ShopeeQty    *int
	LastSyncedAt *time.Time
}

type DashboardData struct {
	ShopeeStoresConnected  int
	LoopaStoresConnected   int
	StoresNeedingAttention int
	MappedSKUs             int
	UnmappedSKUs           int
	SyncSucceeded24h       int
	SyncFailed24h          int
	SyncPending            int
	OpenConflicts          int
	Discrepancies          *int
	LastSuccessfulSync     *time.Time
	Daily                  []DailySyncCount
}

type DailySyncCount struct {
	Day       time.Time `json:"day"`
	Succeeded int       `json:"succeeded"`
	Failed    int       `json:"failed"`
}

type OverviewRepository interface {
	ListStores(ctx context.Context, merchantID string) ([]StoreView, error)
	GetStore(ctx context.Context, merchantID, storeID string) (StoreView, error)
	ListProviders(ctx context.Context) ([]ProviderView, error)
	ListInventory(ctx context.Context, merchantID, afterSKU string, limit int) ([]InventoryRow, error)
	Dashboard(ctx context.Context, merchantID string) (DashboardData, error)
}
