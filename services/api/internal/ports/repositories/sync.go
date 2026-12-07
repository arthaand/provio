package repositories

import (
	"context"
	"errors"
	"time"

	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/domain/synchronization"
	"sentrix/api/internal/ports/providers"
)

var (
	// ErrPrecondition means the request is valid but the current state does not
	// allow it (SKU not mapped, no allocation, a newer job exists, ...).
	ErrPrecondition = errors.New("precondition failed")
	// ErrLeaseLost means another worker took over the job; the result is discarded.
	ErrLeaseLost = errors.New("sync job lease lost")
)

// PushPlanInput is the locked state from which the quantity to push is computed.
type PushPlanInput struct {
	StoreID         string
	Snapshot        allocation.Snapshot
	SnapshotVersion int64
	Rules           []AllocationRule
}

type EnqueueResult struct {
	JobID        string
	StoreID      string
	RequestedQty int64
	Created      bool // false when an identical job already existed (idempotent)
}

// ClaimedJob is a job leased to this worker together with its push target.
type ClaimedJob struct {
	JobID         string
	MerchantID    string
	CorrelationID string
	ChannelID     string
	ItemID        string
	AttemptNo     int
	MaxAttempts   int
	SKU           string
	ExternalSKU   string
	Warehouse     string
	PreviousQty   *int
	RequestedQty  int64
	Target        providers.StockPushTarget
	TargetErr     error // the mapping or channel changed since the job was created
}

// AttemptRecord is written atomically after one attempt.
type AttemptRecord struct {
	Job          ClaimedJob
	StartedAt    time.Time
	FinishedAt   time.Time
	Decision     synchronization.Decision
	ConfirmedQty *int64
	Event        synchronization.Event // zero Type means no event
}

type SyncJobView struct {
	ID            string
	Status        string
	ProviderCode  string
	JobType       string
	Direction     string
	Trigger       string
	CorrelationID string
	AttemptCount  int
	MaxAttempts   int
	NextAttemptAt *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	FinishedAt    *time.Time
	SKU           string
	Warehouse     string
	StoreID       string
	PreviousQty   *int
	RequestedQty  int
	AppliedQty    *int
	ItemStatus    string
	ErrorCode     string
}

type SyncAttemptView struct {
	AttemptNo    int
	Outcome      string
	ErrorCode    string
	ErrorSummary string
	StartedAt    time.Time
	FinishedAt   *time.Time
}

type SyncLogView struct {
	ID            string
	OperationID   string
	CorrelationID string
	ProviderCode  string
	StoreID       string
	SKU           string
	ExternalSKU   string
	OperationType string
	Direction     string
	PreviousQty   *int
	RequestedQty  *int
	Result        string
	ErrorCode     string
	RetryStatus   string
	OccurredAt    time.Time
}

type JobFilter struct {
	Status string
	SKU    string
	Limit  int
}

type LogFilter struct {
	SKU    string
	Result string
	Before *time.Time
	Limit  int
}

type SyncRepository interface {
	// EnqueueStockPush locks the SKU, loads mapping, snapshot and rules, asks plan
	// for the quantity, and creates the job, its outbox event and sync state in one
	// transaction. Older pending jobs for the same SKU and channel are cancelled.
	EnqueueStockPush(ctx context.Context, merchantID, sku, warehouse, trigger string,
		plan func(PushPlanInput) (int64, error)) (EnqueueResult, error)
	ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]ClaimedJob, error)
	CompleteAttempt(ctx context.Context, rec AttemptRecord) error
	ListJobs(ctx context.Context, merchantID string, f JobFilter) ([]SyncJobView, error)
	GetJob(ctx context.Context, merchantID, jobID string) (SyncJobView, []SyncAttemptView, error)
	RetryJob(ctx context.Context, merchantID, jobID string, now time.Time) error
	ListLogs(ctx context.Context, merchantID string, f LogFilter) ([]SyncLogView, error)
}

// OutboxMessage is an event leased for publishing.
type OutboxMessage struct {
	Event    synchronization.Event
	Attempts int
}

type OutboxRepository interface {
	ClaimPending(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]OutboxMessage, error)
	MarkPublished(ctx context.Context, id string, at time.Time) error
	MarkFailed(ctx context.Context, id string, nextAttempt time.Time, dead bool) error
}
