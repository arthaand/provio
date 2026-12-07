// Package providers declares the outbound ports to sales channels (Shopee) and
// to the inventory owner (Loopa). Adapters live in internal/infrastructure/providers.
// Nothing here exposes a provider's wire format.
package providers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// ---------------------------------------------------------------------------
// Stock push (SENTRIX allocation -> sales channel)
// ---------------------------------------------------------------------------

// StockPushTarget is one variation on one channel store and the quantity to set.
type StockPushTarget struct {
	StoreID         string // SENTRIX integration_store_id
	ExternalStoreID string // channel store ID, for Shopee the shop_id
	ItemID          int64
	ModelID         int64  // 0 for an item without models
	LocationID      string // empty when the seller has no warehouses
	Quantity        int64
}

// StockPushResult is what the channel confirmed.
type StockPushResult struct {
	ConfirmedQty int64
}

// StockPusher sets the seller stock of one variation. A failed call returns a
// *synchronization.ProviderFailure so the caller can decide whether to retry.
type StockPusher interface {
	PushStock(ctx context.Context, merchantID string, target StockPushTarget) (StockPushResult, error)
}

// ---------------------------------------------------------------------------
// Inventory source (Loopa owns the inventory ledger)
// ---------------------------------------------------------------------------

// ErrStockUnknown means the source did not confirm the stock (for example the
// SKU does not exist there). Callers must not treat it as zero stock.
var ErrStockUnknown = errors.New("stock not confirmed by the inventory source")

// SourceStock is the inventory owner's view of one SKU.
type SourceStock struct {
	SKUID     string
	StoreID   string
	OnHand    int
	Reserved  int
	Available int
}

type InventorySource interface {
	GetStock(ctx context.Context, skuID string) (SourceStock, error)
}

// ---------------------------------------------------------------------------
// Credentials
// ---------------------------------------------------------------------------

// ShopCredential holds a store's tokens. It never prints its secrets.
type ShopCredential struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

const redacted = "[REDACTED]"

func (c ShopCredential) String() string {
	return fmt.Sprintf("ShopCredential{AccessToken:%s RefreshToken:%s AccessExpiresAt:%s}",
		redacted, redacted, c.AccessExpiresAt.Format(time.RFC3339))
}
func (c ShopCredential) GoString() string           { return c.String() }
func (c ShopCredential) Format(f fmt.State, _ rune) { _, _ = fmt.Fprint(f, c.String()) }
func (c ShopCredential) LogValue() slog.Value       { return slog.StringValue(c.String()) }

// CredentialStore keeps provider credentials encrypted at rest.
// GetShopCredential returns repositories.ErrNotFound when none is stored.
type CredentialStore interface {
	SaveShopCredential(ctx context.Context, merchantID, storeID string, c ShopCredential) error
	GetShopCredential(ctx context.Context, merchantID, storeID string) (ShopCredential, error)
}
