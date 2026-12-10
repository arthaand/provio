package repositories

import (
	"context"
	"time"

	"sentrix/api/internal/domain/costing"
)

// HPP (unit cost) sources recorded in the cost history.
const (
	CostSourceManual       = "MANUAL"        // set by hand
	CostSourceImport       = "IMPORT"        // CSV import
	CostSourceGRNAverage   = "GRN_AVERAGE"   // goods receipt, moving average
	CostSourceGRNLast      = "GRN_LAST"      // goods receipt, last purchase method
	CostSourceLastPurchase = "LAST_PURCHASE" // copied from the last purchase on request
	CostSourceLandedCost   = "LANDED_COST"   // additional PO cost on units already received
)

type CostRow struct {
	VariantID        string     `json:"variant_id"`
	SKU              string     `json:"sku"`
	ParentSKU        string     `json:"parent_sku"`
	ProductName      string     `json:"product_name"`
	VariantName      string     `json:"variant_name"`
	ImageURL         string     `json:"image_url"` // variant image, else product image
	Category         string     `json:"category"`
	OnHand           int        `json:"on_hand"`
	Cost             float64    `json:"cost"`
	CostSource       string     `json:"cost_source"`
	CostUpdatedAt    *time.Time `json:"cost_updated_at"`
	SellingPrice     float64    `json:"selling_price"`
	MarginPct        *float64   `json:"margin_pct"`
	StockValue       float64    `json:"stock_value"`
	LastPurchaseCost *float64   `json:"last_purchase_cost"`
	LastPurchaseAt   *time.Time `json:"last_purchase_at"`
	LastSupplier     string     `json:"last_supplier"`
	LastGRN          string     `json:"last_grn"`
}

// CostFilter: Status ALL | MISSING (no HPP) | SET | DEVIATION (HPP differs
// over 10% from the last purchase) | NEGATIVE_MARGIN (HPP above selling price).
type CostFilter struct {
	Search     string
	Category   string
	Status     string
	Sort       string   // STOCK_VALUE | SKU | ON_HAND | COST | UPDATED
	StoreRefs  []string // empty = all stores; non-empty = store IDs or store_codes
	ProductIDs []string // master products, empty = all
	Limit      int
	Offset     int
}

type costStoreScopeKey struct{}

// WithCostStoreRefs scopes CostRepository operations to the given Seller Store IDs or store_codes.
// An empty slice leaves ctx unscoped ("Semua Store").
func WithCostStoreRefs(ctx context.Context, storeRefs []string) context.Context {
	if len(storeRefs) == 0 {
		return ctx
	}
	cp := append([]string{}, storeRefs...)
	return context.WithValue(ctx, costStoreScopeKey{}, cp)
}

// CostStoreRefsFrom returns the active Seller Store filter attached to ctx, if any.
func CostStoreRefsFrom(ctx context.Context) []string {
	v, _ := ctx.Value(costStoreScopeKey{}).([]string)
	return v
}

type CostSummary struct {
	TotalSKUs        int     `json:"total_skus"`
	WithCost         int     `json:"with_cost"`
	MissingCost      int     `json:"missing_cost"`
	MissingWithStock int     `json:"missing_with_stock"`
	InventoryValue   float64 `json:"inventory_value"`
	ChangedLast30d   int     `json:"changed_last_30d"`
}

type CostPage struct {
	Items      []CostRow   `json:"items"`
	Total      int         `json:"total"`
	Summary    CostSummary `json:"summary"`
	Categories []string    `json:"categories"`
}

// CostUpdate targets one variant (VariantID or SKU) or every variant of a
// product (ParentSKU; a SKU that matches no variant is tried as parent SKU).
type CostUpdate struct {
	VariantID string  `json:"variant_id,omitempty"`
	SKU       string  `json:"sku,omitempty"`
	ParentSKU string  `json:"parent_sku,omitempty"`
	Cost      float64 `json:"cost"`
}

type CostUpdateResult struct {
	Updated   int      `json:"updated"`
	Unchanged int      `json:"unchanged"`
	NotFound  []string `json:"not_found"`
}

// ApplyAllInput sets one HPP on several SKUs at once. Scope SELECTED targets
// the given variants; PRODUCT targets every variant of their product. All
// targets must have the same product name.
type ApplyAllInput struct {
	VariantIDs []string
	Cost       float64
	Scope      string // SELECTED | PRODUCT
	Note       string
	ActorID    string
}

type ApplyAllResult struct {
	CostUpdateResult
	ProductName string `json:"product_name"`
	Variants    int    `json:"variants"`
}

type CostHistoryRow struct {
	ID               string    `json:"id"`
	VariantID        string    `json:"variant_id"`
	SKU              string    `json:"sku"`
	ProductName      string    `json:"product_name"`
	OldCost          float64   `json:"old_cost"`
	NewCost          float64   `json:"new_cost"`
	Source           string    `json:"source"`
	ReferenceType    string    `json:"reference_type"`
	ReferenceID      string    `json:"reference_id"`
	Qty              *int      `json:"qty"`
	UnitPurchaseCost *float64  `json:"unit_purchase_cost"`
	StockBefore      *int      `json:"stock_before"`
	Note             string    `json:"note"`
	Actor            string    `json:"actor"`
	CreatedAt        time.Time `json:"created_at"`
}

type CostRepository interface {
	GetCostSettings(ctx context.Context, merchantID string) (costing.Settings, error)
	SaveCostSettings(ctx context.Context, merchantID string, s costing.Settings, actorID string) (costing.Settings, error)
	ListCosts(ctx context.Context, merchantID string, f CostFilter) (CostPage, error)
	UpdateCosts(ctx context.Context, merchantID string, items []CostUpdate, source, note, actorID string) (CostUpdateResult, error)
	// ApplyLastPurchaseCosts sets HPP to the last landed purchase cost; with no
	// variant IDs it fills every SKU without HPP that has a purchase.
	ApplyLastPurchaseCosts(ctx context.Context, merchantID string, variantIDs []string, actorID string) (CostUpdateResult, error)
	ListCostHistory(ctx context.Context, merchantID, variantID string, limit int) ([]CostHistoryRow, error)
	// ApplyCostToAll refuses (ErrPrecondition) when the targets belong to
	// products with different names.
	ApplyCostToAll(ctx context.Context, merchantID string, in ApplyAllInput) (ApplyAllResult, error)
}

// StoreProduct is a product that can be chosen for a report.
type StoreProduct struct {
	ID       string `json:"id"`
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	ImageURL string `json:"image_url"`
	Sold30d  int64  `json:"sold_30d"` // units, last 30 days
}

// StockHealth is the stock position of a merchant now.
type StockHealth struct {
	Units       int64 // on hand
	SKUsInStock int64
	// SKUs sold in the last 30 days of the reference date that have nothing
	// available, or run out within two weeks at that pace.
	SoldOutSKUs int64
	AtRiskSKUs  int64
}
