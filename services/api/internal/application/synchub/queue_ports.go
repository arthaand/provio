package synchub

import (
	"context"
	"math"
	"math/rand/v2"
	"sync"
	"time"
)

// BackoffDelay computes exponential backoff with bounded jitter:
//
//	delay = min(maxDelay, base * 2^(attempt-1)) + [0..250ms]
func BackoffDelay(base time.Duration, attempt int, maxDelay time.Duration) time.Duration {
	if base <= 0 {
		base = 5 * time.Second
	}
	if maxDelay <= 0 {
		maxDelay = 5 * time.Minute
	}
	if attempt <= 1 {
		return base
	}
	exp := min(attempt-1, 10)
	mult := math.Pow(2, float64(exp))
	d := time.Duration(float64(base) * mult)
	if d > maxDelay {
		d = maxDelay
	}
	jitter := time.Duration(rand.IntN(250)) * time.Millisecond
	return d + jitter
}

// DistributedLimiter abstracts an optional multi-node (Redis) token bucket.
type DistributedLimiter interface {
	Allow(ctx context.Context, key string, rps float64, burst int) (allowed bool, retryAfter time.Duration, err error)
}

// ChannelRateLimiter enforces per-channel token-bucket rate limits inside the background worker.
// When a DistributedLimiter (Redis) is attached, rate limits are coordinated across all worker nodes,
// falling back automatically to the local in-memory bucket if Redis is offline or unconfigured.
type ChannelRateLimiter struct {
	mu          sync.Mutex
	buckets     map[string]*rateBucket
	distributed DistributedLimiter
}

type rateBucket struct {
	tokens     float64
	maxBurst   float64
	refillRate float64 // tokens per second
	lastRefill time.Time
}

func NewChannelRateLimiter() *ChannelRateLimiter {
	return &ChannelRateLimiter{
		buckets: make(map[string]*rateBucket),
	}
}

func (l *ChannelRateLimiter) WithDistributed(d DistributedLimiter) *ChannelRateLimiter {
	l.mu.Lock()
	l.distributed = d
	l.mu.Unlock()
	return l
}

func (l *ChannelRateLimiter) Wait(ctx context.Context, channelCode string, perMinute int) error {
	if perMinute <= 0 {
		perMinute = 120
	}
	ratePerSec := float64(perMinute) / 60.0
	burst := max(5.0, ratePerSec*2)

	l.mu.Lock()
	dist := l.distributed
	l.mu.Unlock()

	if dist != nil {
		for {
			allowed, retryAfter, err := dist.Allow(ctx, "synchub:rl:"+channelCode, ratePerSec, int(burst))
			if err != nil {
				// Seamless fallback to local memory token bucket when Redis is unreachable.
				break
			}
			if allowed {
				return nil
			}
			if retryAfter < 10*time.Millisecond {
				retryAfter = 10 * time.Millisecond
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryAfter):
			}
		}
	}

	for {
		l.mu.Lock()
		now := time.Now()
		b, ok := l.buckets[channelCode]
		if !ok {
			b = &rateBucket{
				tokens:     burst,
				maxBurst:   burst,
				refillRate: ratePerSec,
				lastRefill: now,
			}
			l.buckets[channelCode] = b
		}
		b.refillRate = ratePerSec
		b.maxBurst = burst
		elapsed := now.Sub(b.lastRefill).Seconds()
		if elapsed > 0 {
			b.tokens = min(b.maxBurst, b.tokens+elapsed*b.refillRate)
			b.lastRefill = now
		}
		if b.tokens >= 1.0 {
			b.tokens -= 1.0
			l.mu.Unlock()
			return nil
		}
		waitDur := time.Duration(((1.0 - b.tokens) / b.refillRate) * float64(time.Second))
		l.mu.Unlock()

		if waitDur < 10*time.Millisecond {
			waitDur = 10 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(waitDur):
		}
	}
}

// ChannelExecutionPort abstracts outbound & inbound channel operations executed by the async Worker.
// Implementations wrap Shopee Open Platform v2 and Loopa PROVIO-providers (:8078).
type OutboundProductPayload struct {
	ProductID               string
	MasterSKU               string
	Name                    string
	Description             string
	Brand                   string
	Category                string
	Subcategory             string
	CategoryID              string
	SubcategoryID           string
	Status                  string
	SellingPrice            float64
	WeightGrams             int
	ImageURL                string
	Images                  []string
	SelectedFields          []string
	ExternalProductID       string
	SourceChannelAccountID  string
	SourceExternalProductID string
	Variants                []OutboundVariantPayload
}

type OutboundVariantPayload struct {
	VariantID         string
	MasterSKU         string
	ExternalVariantID string
	ExternalSKU       string
	VariantName       string
	SellingPrice      float64
	AvailableStock    int
	WeightGrams       int
	ImageURL          string
}

type OutboundProductResult struct {
	ExternalProductID string
	VariantIDs        map[string]string // MasterVariantID -> ExternalVariantID
	ExternalSKUs      map[string]string // MasterVariantID -> ExternalSKU
	Action            string
	// ParentSKU is the parent SKU the channel now holds, set only when it was pushed.
	ParentSKU string
	// PushedVariantSKUs holds MasterVariantID -> SKU for variation SKUs that were
	// pushed and confirmed by reading the listing back from the channel.
	PushedVariantSKUs map[string]string
}

type ChannelAdapter interface {
	ChannelCode() string
	PullCatalogToStaging(ctx context.Context, sellerID, channelAccountID string) (productsPulled, variantsPulled int, err error)
	PushProduct(ctx context.Context, sellerID, channelAccountID string, payload OutboundProductPayload) (OutboundProductResult, error)
	PushStock(ctx context.Context, sellerID, channelAccountID string, externalProductID, externalVariantID, internalSKU string, availableQty int) error
}

// Role interfaces of the SyncHub persistence port (interface segregation,
// architecture review R2). Store composes them; components that need one
// concern depend on its role.

// DashboardReader reads the SyncHub dashboard.
type DashboardReader interface {
	GetDashboardSummary(ctx context.Context, sellerID, storeID string) (SyncDashboardSummary, error)
}

// ProductSyncStore lists master products and enqueues product sync jobs.
type ProductSyncStore interface {
	// ListSyncableProducts lists master products. A non-empty storeID keeps the
	// products listed in that store's channel accounts plus master products not
	// listed in any channel yet.
	ListSyncableProducts(ctx context.Context, sellerID, storeID, search, category, skuFilter, channelFilter string, limit, offset int) ([]SyncableProductRow, int, error)
	BuildProductSyncPreview(ctx context.Context, in StartProductSyncInput) (ProductSyncPreviewResponse, error)
	EnqueueProductSyncJob(ctx context.Context, in StartProductSyncInput) (SyncJobSummary, error)
	LoadOutboundProductPayload(ctx context.Context, sellerID, productID, destChannelCode string, scope AccountScope, selectedFields []string) (OutboundProductPayload, string, error)
	ApplyInboundToPROVIOMaster(ctx context.Context, sellerID, sourceChannel, productID string, scope AccountScope, selectedFields []string, conflictRule string) (beforeSnap, afterSnap map[string]any, conflictCreated bool, err error)
	RecordOutboundProductSuccess(ctx context.Context, sellerID, channelAccountID, channelCode string, payload OutboundProductPayload, res OutboundProductResult) error
}

// InventorySyncStore lists stock rows, enqueues inventory sync jobs and records pushes.
type InventorySyncStore interface {
	// ListInventorySyncRows lists stock rows; a non-empty storeID keeps only
	// variants mapped to that store's channel accounts and reports channel stock
	// from those accounts only.
	ListInventorySyncRows(ctx context.Context, sellerID, storeID, search, warehouseID, channelFilter string, mismatchesOnly bool, limit, offset int) ([]InventorySyncRow, int, error)
	EnqueueInventorySyncJob(ctx context.Context, in StartInventorySyncInput) (SyncJobSummary, error)
	// Scheduled delta push (F-02): mapped variants of the channels whose
	// current available stock differs from the last pushed or reported
	// quantity, plus a rolling batch of SKUs not refreshed for 24 hours.
	ListDeltaInventoryVariants(ctx context.Context, sellerID string, channels []string) ([]string, error)
	// LoadInventoryPushTargets returns one target per connected account of the
	// channel the variant is mapped to (narrowed by scope). Stock is seller-level,
	// so every listing of the variant receives the same available quantity.
	LoadInventoryPushTargets(ctx context.Context, sellerID, variantID, warehouseCode, channelCode string, scope AccountScope) ([]InventoryPushTarget, error)
	RecordInventoryPushSuccess(ctx context.Context, sellerID, channelAccountID, variantID, internalSKU, warehouseCode string, pushedQty int) error
}

// MappingStore manages master ↔ channel SKU mappings.
type MappingStore interface {
	ListSKUMappings(ctx context.Context, sellerID, storeID, search, channelFilter, validationFilter string, limit, offset int) ([]SKUMappingRow, int, error)
	ListUnmappedChannelSKUs(ctx context.Context, sellerID, storeID, accountID, channelFilter, search string) ([]UnmappedChannelSKURow, error)
	ListDuplicateChannelSKUs(ctx context.Context, sellerID, storeID string) ([]DuplicateSKURow, error)
	AutoMatchSKUs(ctx context.Context, sellerID, actorUserID string) (matchedCount, conflictCount int, err error)
	UpsertSKUMapping(ctx context.Context, in UpsertSKUMappingInput) (SKUMappingRow, error)
	BulkUpsertSKUMappings(ctx context.Context, items []UpsertSKUMappingInput) (int, error)
	DeleteSKUMapping(ctx context.Context, sellerID, actorUserID, mappingID string, allowedStores []string) error
}

// ConflictStore lists and resolves sync conflicts.
type ConflictStore interface {
	ListConflicts(ctx context.Context, sellerID, storeID, statusFilter, typeFilter string) ([]SyncConflictRow, error)
	ResolveConflict(ctx context.Context, in ResolveConflictInput) (SyncConflictRow, error)
}

// JobQueue is the sync job queue used by the workers and the job monitor.
type JobQueue interface {
	ListSyncJobs(ctx context.Context, sellerID, storeID, statusFilter, typeFilter string, limit int) ([]SyncJobSummary, error)
	GetSyncJobDetail(ctx context.Context, sellerID, jobID string) (SyncJobDetail, error)
	TransitionJobControl(ctx context.Context, sellerID, jobID, action, actorUserID string) (SyncJobSummary, error)
	RetryFailedJobItems(ctx context.Context, sellerID, jobID, actorUserID string) (SyncJobSummary, error)
	// Worker queue persistence methods
	ClaimNextRunnableJob(ctx context.Context, leaseDuration time.Duration) (*WorkerJobClaim, error)
	HasActiveScheduledJob(ctx context.Context, sellerID string) (bool, error)
	GetJobRuntimeStatus(ctx context.Context, jobID string) (string, error)
	MarkJobItemResult(ctx context.Context, in JobItemUpdate) error
	FinalizeJob(ctx context.Context, sellerID, jobID string) error
}

// SettingsStore stores per-channel sync settings.
type SettingsStore interface {
	GetSyncSettings(ctx context.Context, sellerID string) ([]SyncSettingRecord, []SyncFieldMappingRecord, error)
	SaveSyncSettings(ctx context.Context, sellerID, actorUserID string, settings []SyncSettingRecord, fields []SyncFieldMappingRecord) ([]SyncSettingRecord, []SyncFieldMappingRecord, error)
	GetChannelSetting(ctx context.Context, sellerID, channelCode string) (SyncSettingRecord, error)
	// ListConnectedChannelAccountIDs returns connected accounts of a channel,
	// narrowed by scope (store and/or one explicit account) when set.
	ListConnectedChannelAccountIDs(ctx context.Context, sellerID, channelCode string, scope AccountScope) ([]string, error)
}

// QuarantineStore quarantines SKUs a channel keeps rejecting.
type QuarantineStore interface {
	// Quarantine (F-10).
	IsQuarantined(ctx context.Context, sellerID, variantID, channelCode string) (bool, error)
	QuarantineSKU(ctx context.Context, in QuarantineInput) error
	ReleaseQuarantineOnSuccess(ctx context.Context, sellerID, variantID, channelCode string) error
	ListQuarantine(ctx context.Context, sellerID, status string, limit int) ([]QuarantineRow, error)
	ReleaseQuarantine(ctx context.Context, sellerID, id, actor string) (QuarantineRow, error)
}

// Store defines all PostgreSQL persistence operations required by the Synchronization Hub.
type Store interface {
	DashboardReader
	ProductSyncStore
	InventorySyncStore
	MappingStore
	ConflictStore
	JobQueue
	SettingsStore
	QuarantineStore
}

// SourceAccountProductLister is an optional extension on Store that narrows the
// product catalog list to items belonging to one explicit channel account.
type SourceAccountProductLister interface {
	ListSyncableProductsForSourceAccount(ctx context.Context, sellerID, storeID, sourceAccountID, search, category, skuFilter, channelFilter string, limit, offset int) ([]SyncableProductRow, int, error)
}

// AccountScope narrows channel account selection to one Seller Store and,
// optionally, one explicit channel account. The zero value means "any".
type AccountScope struct {
	StoreID         string
	AccountID       string
	SourceAccountID string
}

type WorkerJobClaim struct {
	JobID              string
	SellerID           string
	JobType            string
	TriggerType        string // EVENT, SCHEDULED, MANUAL or RETRY
	RoutePattern       string
	SyncScope          string
	StoreID            string // Seller Store the job is limited to ("" = all)
	SourceAccountID    string
	DestAccountID      string
	SourceChannel      string
	DestinationChannel string
	SelectedFields     []string
	MaxAttempts        int
	Items              []WorkerClaimedItem
}

type WorkerClaimedItem struct {
	ItemID       string
	ProductID    string
	VariantID    string
	InternalSKU  string
	ExternalSKU  string
	Warehouse    string
	ProductName  string
	ActionType   string
	RequestedQty int
	AttemptCount int
	BeforeData   map[string]any
}

type InventoryPushTarget struct {
	ChannelAccountID  string
	ChannelCode       string
	ExternalProductID string
	ExternalVariantID string
	ExternalSKU       string
	InternalSKU       string
	AvailableQty      int
	PreviousSyncedQty *int
}

type JobItemUpdate struct {
	SellerID     string
	JobID        string
	ItemID       string
	ChannelCode  string
	InternalSKU  string
	ExternalSKU  string
	Status       string // SUCCEEDED | FAILED | CONFLICT | PENDING (retry scheduled)
	AppliedQty   *int
	ErrorCode    string
	ErrorMessage string
	AttemptCount int
	NextRetryAt  *time.Time
	SendToDLQ    bool
	BeforeData   map[string]any
	AfterData    map[string]any
}
