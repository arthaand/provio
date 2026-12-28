package repositories

import (
	"context"
	"time"
)

// StockAdjustment represents a single stock adjustment / write-off document in
// inventory.stock_adjustments. Status flow:
// PENDING_APPROVAL → APPLIED (posted to inventory_ledger & synced to channels)
// PENDING_APPROVAL → REJECTED (closed without changing stock).
type StockAdjustment struct {
	ID            string     `json:"id"`
	AdjustmentNo  string     `json:"adjustment_no"`
	WarehouseID   string     `json:"warehouse_id"`
	WarehouseCode string     `json:"warehouse_code"`
	WarehouseName string     `json:"warehouse_name"`
	VariantID     string     `json:"variant_id"`
	SKU           string     `json:"sku"`
	ProductName   string     `json:"product_name"`
	VariantName   string     `json:"variant_name"`
	Type          string     `json:"adjustment_type"` // CORRECTION | RECOUNT_GAIN | RECOUNT_LOSS | DAMAGE | EXPIRED_WRITEOFF | FOUND
	SystemQty     int        `json:"system_qty"`
	AdjustedQty   int        `json:"adjusted_qty"`
	DeltaQty      int        `json:"delta_qty"`
	UnitCost      float64    `json:"unit_cost"`
	ValueImpact   float64    `json:"value_impact"`
	Reason        string     `json:"reason"`
	DecisionNote  string     `json:"decision_note"`
	Status        string     `json:"status"`
	RequestedBy   string     `json:"requested_by"`
	RequestedByID string     `json:"requested_by_id"`
	ApprovedBy    string     `json:"approved_by"`
	LedgerEntryID string     `json:"ledger_entry_id"`
	RequestedAt   time.Time  `json:"requested_at"`
	ApprovedAt    *time.Time `json:"approved_at"`
	AppliedAt     *time.Time `json:"applied_at"`
}

type CreateStockAdjustmentInput struct {
	WarehouseID string
	SKU         string
	Type        string
	AdjustedQty int
	Reason      string
	ActorID     string
}

type StockAdjustmentRepository interface {
	ListStockAdjustments(ctx context.Context, merchantID, status string, limit int) ([]StockAdjustment, error)
	CreateStockAdjustment(ctx context.Context, merchantID string, in CreateStockAdjustmentInput) (StockAdjustment, error)
	ApproveStockAdjustment(ctx context.Context, merchantID, adjustmentID, actorID, note string, requireSeparate bool) (StockAdjustment, string, error)
	RejectStockAdjustment(ctx context.Context, merchantID, adjustmentID, actorID, note string) (StockAdjustment, error)
}
