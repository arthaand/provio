package repositories

import (
	"context"
	"time"

	"sentrix/api/internal/domain/allocation"
)

// ReconSKU is a SKU mapped to a Shopee variation.
type ReconSKU struct {
	SKU         string
	ExternalSKU string
	StoreID     string
}

// ReconObservationData is the stored state used to reconcile one SKU.
type ReconObservationData struct {
	Snapshot        *allocation.Snapshot
	Rules           []AllocationRule
	ShopeeConfirmed *int
	SyncStatus      string
	LastSyncedAt    *time.Time
}

type ReconItemInput struct {
	SKU          string
	ExternalSKU  string
	Warehouse    string
	LoopaQty     *int
	ShopeeQty    *int
	Allocated    *int
	Diff         *int
	Status       string
	Reason       string
	LastSyncedAt *time.Time
}

type ReconJobView struct {
	ID          string
	Status      string
	RequestedBy string
	CreatedAt   time.Time
	FinishedAt  *time.Time
	Counts      map[string]int
}

type ReconActionView struct {
	ID          string
	ItemID      string
	ActionType  string
	Status      string
	RequestedBy string
	ApprovedBy  string
	RequestedAt time.Time
	ExecutedAt  *time.Time
	Result      map[string]any
}

type ReconItemView struct {
	ID           string
	SKU          string
	ExternalSKU  string
	Warehouse    string
	LoopaQty     *int
	ShopeeQty    *int
	Allocated    *int
	Diff         *int
	Status       string
	Reason       string
	LastSyncedAt *time.Time
	Actions      []ReconActionView
}

// ActionInput records a reconciliation action. When ItemStatus is set, the item
// status is updated in the same transaction.
type ActionInput struct {
	MerchantID  string
	JobID       string
	ItemID      string
	ActionType  string
	Status      string
	RequestedBy string
	Payload     map[string]any
	Result      map[string]any
	ItemStatus  string
	ExecutedAt  *time.Time
}

type ReconciliationRepository interface {
	ListMappedSKUs(ctx context.Context, merchantID string, limit int) ([]ReconSKU, error)
	LoadObservation(ctx context.Context, merchantID, sku, warehouse, storeID string) (ReconObservationData, error)
	CreateJob(ctx context.Context, merchantID, requestedBy string, items []ReconItemInput) (string, error)
	ListJobs(ctx context.Context, merchantID string, limit int) ([]ReconJobView, error)
	GetJob(ctx context.Context, merchantID, jobID string) (ReconJobView, []ReconItemView, error)
	AddAction(ctx context.Context, in ActionInput) (string, error)
	// ApproveAction locks a REQUESTED action, refuses self-approval, runs execute
	// and records the outcome. The item becomes COMPLETED when execute succeeds.
	// allowSelf lets the requester approve (Settings > Approval without dual control).
	ApproveAction(ctx context.Context, merchantID, jobID, actionID, approverID string, allowSelf bool, at time.Time,
		execute func(item ReconItemView, action ReconActionView) (map[string]any, error)) (ReconActionView, error)
}
