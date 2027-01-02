package synchub

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUUIDv7AndAvailableStockFormula(t *testing.T) {
	id1 := NewUUIDv7()
	time.Sleep(2 * time.Millisecond)
	id2 := NewUUIDv7()

	if len(id1) != 36 || id1[14] != '7' {
		t.Fatalf("expected RFC 9562 UUIDv7, got %q", id1)
	}
	if id1 >= id2 {
		t.Fatalf("expected time-ordered UUIDv7 (%s < %s)", id1, id2)
	}

	// Formula: Available Stock = Physical Stock - Reserved Stock - Safety Stock (clamped >= 0)
	if got := ComputeAvailableStock(100, 15, 10); got != 75 {
		t.Fatalf("ComputeAvailableStock(100,15,10) = %d, want 75", got)
	}
	if got := ComputeAvailableStock(10, 8, 5); got != 0 {
		t.Fatalf("ComputeAvailableStock(10,8,5) = %d, want 0", got)
	}
}

func TestCentralHubRouteValidation(t *testing.T) {
	validProductRoutes := []string{
		RouteShopeeToPROVIOToLoopa,
		RouteLoopaToPROVIOToShopee,
		RouteShopeeToPROVIO,
		RouteLoopaToPROVIO,
		RoutePROVIOToShopee,
		RoutePROVIOToLoopa,
	}
	for _, r := range validProductRoutes {
		spec, err := ParseProductRoute(r)
		if err != nil {
			t.Fatalf("ParseProductRoute(%q) unexpected error: %v", r, err)
		}
		if spec.RoutePattern == RouteShopeeToPROVIOToLoopa {
			if spec.InboundChannel != "SHOPEE" || len(spec.OutboundChannels) != 1 || spec.OutboundChannels[0] != "LOOPA" {
				t.Fatalf("bridge route must pass through PROVIO hub: %+v", spec)
			}
		}
	}

	// Direct channel-to-channel bypassing PROVIO must be rejected!
	if _, err := ParseProductRoute("SHOPEE_DIRECT_LOOPA"); !errors.Is(err, ErrInvalidRoute) {
		t.Fatalf("expected ErrInvalidRoute for direct channel bypass, got %v", err)
	}
}

type fakeSyncStore struct {
	mu          sync.Mutex
	jobs        map[string]SyncJobSummary
	items       map[string][]WorkerClaimedItem
	updates     []JobItemUpdate
	conflicts   map[string]SyncConflictRow
	pushedStock map[string]int
	settings    []SyncSettingRecord
	enqueuedInv []StartInventorySyncInput
	quarantined map[string]bool // variant|channel
	triggers    map[string]string
}

func newFakeSyncStore() *fakeSyncStore {
	return &fakeSyncStore{
		jobs:        make(map[string]SyncJobSummary),
		items:       make(map[string][]WorkerClaimedItem),
		conflicts:   make(map[string]SyncConflictRow),
		pushedStock: make(map[string]int),
		quarantined: make(map[string]bool),
		triggers:    make(map[string]string),
	}
}

func (f *fakeSyncStore) GetDashboardSummary(context.Context, string, string) (SyncDashboardSummary, error) {
	return SyncDashboardSummary{}, nil
}
func (f *fakeSyncStore) ListSyncableProducts(context.Context, string, string, string, string, string, string, int, int) ([]SyncableProductRow, int, error) {
	return nil, 0, nil
}
func (f *fakeSyncStore) BuildProductSyncPreview(_ context.Context, in StartProductSyncInput) (ProductSyncPreviewResponse, error) {
	return ProductSyncPreviewResponse{RoutePattern: in.RoutePattern, TotalCandidates: 1, WillModifyCount: 1}, nil
}
func (f *fakeSyncStore) EnqueueProductSyncJob(_ context.Context, in StartProductSyncInput) (SyncJobSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := NewUUIDv7()
	j := SyncJobSummary{
		ID:                 id,
		JobType:            "PRODUCT_SYNC",
		RoutePattern:       in.RoutePattern,
		SourceChannel:      "SHOPEE",
		DestinationChannel: "LOOPA",
		TotalItems:         1,
		Status:             "PENDING",
		CreatedAt:          time.Now(),
	}
	f.jobs[id] = j
	f.items[id] = []WorkerClaimedItem{{
		ItemID:      NewUUIDv7(),
		ProductID:   "prod-1",
		InternalSKU: "TIE-BLACK-001",
		ExternalSKU: "LP-TIE-BLK-001",
		ProductName: "Silk Tie Black",
	}}
	return j, nil
}
func (f *fakeSyncStore) ListInventorySyncRows(context.Context, string, string, string, string, string, bool, int, int) ([]InventorySyncRow, int, error) {
	return nil, 0, nil
}
func (f *fakeSyncStore) EnqueueInventorySyncJob(_ context.Context, in StartInventorySyncInput) (SyncJobSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enqueuedInv = append(f.enqueuedInv, in)
	id := NewUUIDv7()
	f.triggers[id] = in.TriggerType
	j := SyncJobSummary{
		ID:                 id,
		JobType:            "INVENTORY_SYNC",
		RoutePattern:       in.RoutePattern,
		SourceChannel:      "PROVIO",
		DestinationChannel: "LOOPA",
		TotalItems:         1,
		Status:             "PENDING",
		CreatedAt:          time.Now(),
	}
	f.jobs[id] = j
	f.items[id] = []WorkerClaimedItem{{
		ItemID:       NewUUIDv7(),
		VariantID:    "var-1",
		InternalSKU:  "TIE-BLACK-001",
		Warehouse:    "WH-UTAMA",
		RequestedQty: 42,
	}}
	return j, nil
}
func (f *fakeSyncStore) ListSKUMappings(context.Context, string, string, string, string, string, int, int) ([]SKUMappingRow, int, error) {
	return nil, 0, nil
}
func (f *fakeSyncStore) ListUnmappedChannelSKUs(context.Context, string, string, string, string, string) ([]UnmappedChannelSKURow, error) {
	return nil, nil
}
func (f *fakeSyncStore) ListDuplicateChannelSKUs(context.Context, string, string) ([]DuplicateSKURow, error) {
	return nil, nil
}
func (f *fakeSyncStore) AutoMatchSKUs(context.Context, string, string) (int, int, error) {
	return 1, 0, nil
}
func (f *fakeSyncStore) UpsertSKUMapping(context.Context, UpsertSKUMappingInput) (SKUMappingRow, error) {
	return SKUMappingRow{}, nil
}
func (f *fakeSyncStore) BulkUpsertSKUMappings(_ context.Context, items []UpsertSKUMappingInput) (int, error) {
	return len(items), nil
}
func (f *fakeSyncStore) DeleteSKUMapping(context.Context, string, string, string, []string) error {
	return nil
}
func (f *fakeSyncStore) ListConflicts(context.Context, string, string, string, string) ([]SyncConflictRow, error) {
	return nil, nil
}
func (f *fakeSyncStore) ResolveConflict(_ context.Context, in ResolveConflictInput) (SyncConflictRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.conflicts[in.ConflictID]
	if !ok {
		return SyncConflictRow{}, ErrConflictNotFound
	}
	if in.Strategy == "USE_SOURCE" && strings.Contains(c.ConflictType, "INVENTORY") {
		return SyncConflictRow{}, ErrInventoryAuthority
	}
	c.Status = "RESOLVED"
	c.ResolutionStrategy = in.Strategy
	f.conflicts[in.ConflictID] = c
	return c, nil
}
func (f *fakeSyncStore) ListSyncJobs(context.Context, string, string, string, string, int) ([]SyncJobSummary, error) {
	return nil, nil
}
func (f *fakeSyncStore) GetSyncJobDetail(_ context.Context, _, jobID string) (SyncJobDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return SyncJobDetail{Job: f.jobs[jobID]}, nil
}
func (f *fakeSyncStore) TransitionJobControl(_ context.Context, _, jobID, action, _ string) (SyncJobSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j := f.jobs[jobID]
	switch action {
	case "PAUSE":
		j.Status = "PAUSED"
	case "RESUME":
		j.Status = "PENDING"
	case "CANCEL":
		j.Status = "CANCELLED"
	}
	f.jobs[jobID] = j
	return j, nil
}
func (f *fakeSyncStore) RetryFailedJobItems(_ context.Context, _, jobID, _ string) (SyncJobSummary, error) {
	return f.jobs[jobID], nil
}
func (f *fakeSyncStore) GetSyncSettings(context.Context, string) ([]SyncSettingRecord, []SyncFieldMappingRecord, error) {
	return f.settings, nil, nil
}
func (f *fakeSyncStore) SaveSyncSettings(_ context.Context, _, _ string, s []SyncSettingRecord, m []SyncFieldMappingRecord) ([]SyncSettingRecord, []SyncFieldMappingRecord, error) {
	return s, m, nil
}
func (f *fakeSyncStore) ListDeltaInventoryVariants(context.Context, string, []string) ([]string, error) {
	return nil, nil
}
func (f *fakeSyncStore) IsQuarantined(_ context.Context, _, variantID, channel string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.quarantined[variantID+"|"+channel], nil
}
func (f *fakeSyncStore) QuarantineSKU(_ context.Context, in QuarantineInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.quarantined[in.VariantID+"|"+in.ChannelCode] = true
	return nil
}
func (f *fakeSyncStore) ReleaseQuarantineOnSuccess(_ context.Context, _, variantID, channel string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.quarantined, variantID+"|"+channel)
	return nil
}
func (f *fakeSyncStore) ListQuarantine(context.Context, string, string, int) ([]QuarantineRow, error) {
	return nil, nil
}
func (f *fakeSyncStore) ReleaseQuarantine(context.Context, string, string, string) (QuarantineRow, error) {
	return QuarantineRow{}, nil
}
func (f *fakeSyncStore) HasActiveScheduledJob(context.Context, string) (bool, error) {
	return false, nil
}

func (f *fakeSyncStore) ClaimNextRunnableJob(context.Context, time.Duration) (*WorkerJobClaim, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, j := range f.jobs {
		if j.Status == "PENDING" {
			j.Status = "PROCESSING"
			f.jobs[id] = j
			return &WorkerJobClaim{
				JobID:              id,
				SellerID:           "seller-1",
				JobType:            j.JobType,
				RoutePattern:       j.RoutePattern,
				SourceChannel:      j.SourceChannel,
				DestinationChannel: j.DestinationChannel,
				TriggerType:        f.triggers[id],
				MaxAttempts:        3,
				Items:              f.items[id],
			}, nil
		}
	}
	return nil, nil
}
func (f *fakeSyncStore) GetJobRuntimeStatus(_ context.Context, jobID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.jobs[jobID].Status, nil
}
func (f *fakeSyncStore) LoadOutboundProductPayload(_ context.Context, _, productID, _ string, _ AccountScope, fields []string) (OutboundProductPayload, string, error) {
	return OutboundProductPayload{
		ProductID:      productID,
		MasterSKU:      "TIE-BLACK-001",
		Name:           "Silk Tie Black",
		SellingPrice:   150000,
		SelectedFields: fields,
		Variants: []OutboundVariantPayload{{
			VariantID:      "var-1",
			MasterSKU:      "TIE-BLACK-001",
			ExternalSKU:    "LP-TIE-BLK-001",
			VariantName:    "Black",
			SellingPrice:   150000,
			AvailableStock: 42,
		}},
	}, "loopa-acc-1", nil
}
func (f *fakeSyncStore) ApplyInboundToPROVIOMaster(context.Context, string, string, string, AccountScope, []string, string) (map[string]any, map[string]any, bool, error) {
	return map[string]any{"name": "Silk Tie Black"}, map[string]any{"name": "Silk Tie Black"}, false, nil
}
func (f *fakeSyncStore) RecordOutboundProductSuccess(context.Context, string, string, string, OutboundProductPayload, OutboundProductResult) error {
	return nil
}
func (f *fakeSyncStore) LoadInventoryPushTargets(context.Context, string, string, string, string, AccountScope) ([]InventoryPushTarget, error) {
	return []InventoryPushTarget{{
		ChannelAccountID:  "loopa-acc-1",
		ChannelCode:       "LOOPA",
		ExternalProductID: "lp-prod-1",
		ExternalVariantID: "lp-sku-1",
		ExternalSKU:       "LP-TIE-BLK-001",
		InternalSKU:       "TIE-BLACK-001",
		AvailableQty:      42,
	}}, nil
}
func (f *fakeSyncStore) RecordInventoryPushSuccess(_ context.Context, _, _, _, sku, _ string, qty int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pushedStock[sku] = qty
	return nil
}
func (f *fakeSyncStore) MarkJobItemResult(_ context.Context, in JobItemUpdate) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, in)
	return nil
}
func (f *fakeSyncStore) FinalizeJob(_ context.Context, _, jobID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	j := f.jobs[jobID]
	j.Status = "COMPLETED"
	j.ProcessedItems = j.TotalItems
	j.SuccessItems = j.TotalItems
	f.jobs[jobID] = j
	return nil
}
func (f *fakeSyncStore) GetChannelSetting(context.Context, string, string) (SyncSettingRecord, error) {
	return SyncSettingRecord{MaxRetries: 3, BackoffBaseSeconds: 1, RateLimitPerMinute: 600, ConflictResolutionRule: "KEEP_PROVIO"}, nil
}
func (f *fakeSyncStore) ListConnectedChannelAccountIDs(context.Context, string, string, AccountScope) ([]string, error) {
	return []string{"acc-1"}, nil
}

type mockAdapter struct {
	code        string
	pushedProds int
	pushedStock int
	pushCalls   int
	failNext    bool
	failWith    string // PushStock returns this error message when set
}

func (m *mockAdapter) ChannelCode() string { return m.code }
func (m *mockAdapter) PullCatalogToStaging(context.Context, string, string) (int, int, error) {
	return 1, 1, nil
}
func (m *mockAdapter) PushProduct(_ context.Context, _, _ string, p OutboundProductPayload) (OutboundProductResult, error) {
	if m.failNext {
		return OutboundProductResult{}, errors.New("simulated upstream timeout")
	}
	m.pushedProds++
	return OutboundProductResult{
		ExternalProductID: "lp-prod-99",
		VariantIDs:        map[string]string{"var-1": "lp-sku-99"},
		ExternalSKUs:      map[string]string{"var-1": "LP-TIE-BLK-001"},
		Action:            "CREATED",
	}, nil
}
func (m *mockAdapter) PushStock(_ context.Context, _, _, _, _, _ string, qty int) error {
	m.pushCalls++
	if m.failWith != "" {
		return errors.New(m.failWith)
	}
	if m.failNext {
		return errors.New("simulated rate limit")
	}
	m.pushedStock = qty
	return nil
}

func TestAsyncWorkerBridgeSyncAndRetryDLQ(t *testing.T) {
	store := newFakeSyncStore()
	shopeeAd := &mockAdapter{code: "SHOPEE"}
	loopaAd := &mockAdapter{code: "LOOPA"}
	svc := NewService(store, []ChannelAdapter{shopeeAd, loopaAd}, nil)

	// 1. Enqueue Shopee -> PROVIO -> Loopa bridge job (must NOT call adapter synchronously!)
	job, err := svc.StartProductSync(context.Background(), StartProductSyncInput{
		SellerID:     "seller-1",
		RoutePattern: RouteShopeeToPROVIOToLoopa,
		Scope:        "FULL",
	})
	if err != nil {
		t.Fatalf("StartProductSync: %v", err)
	}
	if loopaAd.pushedProds != 0 {
		t.Fatalf("StartProductSync must enqueue asynchronously without calling marketplace adapter in HTTP turn")
	}

	// 2. Run background worker step -> executes Shopee staging -> PROVIO Master -> Loopa outbound
	if !svc.processOneJob(context.Background(), 1) {
		t.Fatalf("expected worker to claim and process bridge job")
	}
	if loopaAd.pushedProds != 1 {
		t.Fatalf("expected Loopa adapter PushProduct=1, got %d", loopaAd.pushedProds)
	}
	det, _ := NewOperations(svc).GetJobDetail(context.Background(), "seller-1", job.ID)
	if det.Job.Status != "COMPLETED" {
		t.Fatalf("expected COMPLETED status, got %s", det.Job.Status)
	}

	// 3. Verify Inventory Authority invariant: USE_SOURCE on INVENTORY_MISMATCH must be rejected!
	store.conflicts["conf-inv"] = SyncConflictRow{
		ID:           "conf-inv",
		ConflictType: "INVENTORY_MISMATCH",
		Status:       "OPEN",
	}
	if _, err := NewOperations(svc).ResolveConflict(context.Background(), ResolveConflictInput{
		SellerID:   "seller-1",
		ConflictID: "conf-inv",
		Strategy:   "USE_SOURCE",
	}); !errors.Is(err, ErrInventoryAuthority) {
		t.Fatalf("expected ErrInventoryAuthority when attempting to overwrite PROVIO master stock from channel, got %v", err)
	}

	// 4. Verify Exponential Backoff scheduling on transient failure
	loopaAd.failNext = true
	invJob, err := svc.StartInventorySync(context.Background(), StartInventorySyncInput{
		SellerID:     "seller-1",
		RoutePattern: RoutePROVIOToLoopa,
		Mode:         "SINGLE",
		SKUs:         []string{"TIE-BLACK-001"},
	})
	if err != nil {
		t.Fatalf("StartInventorySync: %v", err)
	}
	_ = invJob
	svc.processOneJob(context.Background(), 1)
	lastUpd := store.updates[len(store.updates)-1]
	if lastUpd.Status != "PENDING" || lastUpd.NextRetryAt == nil {
		t.Fatalf("expected exponential backoff retry scheduled (PENDING + NextRetryAt), got %+v", lastUpd)
	}
}
