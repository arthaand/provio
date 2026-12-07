package repositories

import (
	"context"
	"time"
)

// Stock opname (physical count) sessions. Status flow:
// IN_PROGRESS → PENDING_APPROVAL → COMPLETED (variance posted to the ledger),
// PENDING_APPROVAL → IN_PROGRESS (rejected for a recount), or → CANCELLED.

type OpnameSummary struct {
	ID              string     `json:"id"`
	OpnameNo        string     `json:"opname_no"`
	WarehouseID     string     `json:"warehouse_id"`
	WarehouseCode   string     `json:"warehouse_code"`
	WarehouseName   string     `json:"warehouse_name"`
	Type            string     `json:"opname_type"` // FULL_OPNAME | CYCLE_COUNT | SPOT_CHECK
	Status          string     `json:"status"`
	CategoryFilter  string     `json:"category_filter"`
	BlindCount      bool       `json:"blind_count"`
	Notes           string     `json:"notes"`
	DecisionNote    string     `json:"decision_note"`
	CreatedBy       string     `json:"created_by"`
	SubmittedBy     string     `json:"submitted_by"`
	ApprovedBy      string     `json:"approved_by"`
	StartedAt       time.Time  `json:"started_at"`
	SubmittedAt     *time.Time `json:"submitted_at"`
	CompletedAt     *time.Time `json:"completed_at"`
	TotalItems      int        `json:"total_items"`
	CountedItems    int        `json:"counted_items"`
	VarianceItems   int        `json:"variance_items"`
	SurplusUnits    int        `json:"surplus_units"`
	ShortageUnits   int        `json:"shortage_units"`
	VarianceValue   float64    `json:"variance_value"` // net, at cost
	MissingCostSKUs int        `json:"missing_cost_skus"`
	// VarianceHidden: a blind count still being counted; system quantities
	// and variances are not shown to the counters.
	VarianceHidden bool `json:"variance_hidden"`
}

type OpnameItem struct {
	ID               string     `json:"id"`
	VariantID        string     `json:"variant_id"`
	SKU              string     `json:"sku"`
	Barcode          string     `json:"barcode"`
	ProductName      string     `json:"product_name"`
	VariantName      string     `json:"variant_name"`
	Category         string     `json:"category"`
	SystemQty        *int       `json:"system_qty"`          // on_hand when the session opened (hidden in a blind count)
	SystemQtyAtCount *int       `json:"system_qty_at_count"` // on_hand when the item was counted (hidden in a blind count)
	CountedQty       *int       `json:"counted_qty"`
	Variance         *int       `json:"variance"`
	CostPrice        float64    `json:"cost_price"`
	Note             string     `json:"note"`
	CountedBy        string     `json:"counted_by"`
	CountedAt        *time.Time `json:"counted_at"`
	AdjustedQty      *int       `json:"adjusted_qty"`
}

type OpnameDetail struct {
	OpnameSummary
	Items []OpnameItem `json:"items"`
}

type CreateOpnameInput struct {
	WarehouseID string
	Type        string
	Category    string
	SKULimit    int      // CYCLE_COUNT
	VariantIDs  []string // SPOT_CHECK
	BlindCount  bool
	Notes       string
	ActorID     string
}

type OpnameCategory struct {
	Name string `json:"name"`
	SKUs int    `json:"skus"`
}

type StockOpnameRepository interface {
	ListOpnames(ctx context.Context, merchantID, status string, limit int) ([]OpnameSummary, error)
	ScopeCategories(ctx context.Context, merchantID, warehouseID string) ([]OpnameCategory, error)
	CreateOpname(ctx context.Context, merchantID string, in CreateOpnameInput) (OpnameSummary, error)
	GetOpname(ctx context.Context, merchantID, opnameID string) (OpnameDetail, error)
	// OpnameState returns whether the session is a blind count and its status.
	OpnameState(ctx context.Context, merchantID, opnameID string) (blind bool, status string, err error)
	// CountItem records (or clears, with nil) the counted quantity of an item.
	CountItem(ctx context.Context, merchantID, opnameID, itemID string, counted *int, note, actorID string) (OpnameItem, error)
	// ScanItem adds qty to the item whose SKU or barcode is code, adding the
	// SKU to the session when it was not listed.
	ScanItem(ctx context.Context, merchantID, opnameID, code string, qty int, actorID string) (OpnameItem, bool, error)
	SubmitOpname(ctx context.Context, merchantID, opnameID, actorID string) (OpnameSummary, error)
	// ApproveOpname posts every counted variance as STOCK_COUNT_ADJUSTMENT and
	// returns the variants whose stock changed.
	// requireSeparate refuses an approval by the user who submitted the count.
	ApproveOpname(ctx context.Context, merchantID, opnameID, actorID, note string, requireSeparate bool) (OpnameSummary, []string, error)
	RejectOpname(ctx context.Context, merchantID, opnameID, actorID, note string) (OpnameSummary, error)
	CancelOpname(ctx context.Context, merchantID, opnameID, actorID, note string) (OpnameSummary, error)
}
