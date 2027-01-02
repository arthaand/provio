package synchub

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	chcode "PROVIO/api/internal/domain/channel"
)

type Service struct {
	store    Store
	adapters map[string]ChannelAdapter
	limiter  *ChannelRateLimiter
	breaker  *circuitBreaker
	wakeCh   chan struct{}
	// enabled reports whether marketplace calls are allowed (injected by the
	// composition root; see WithIntegrationSwitch).
	enabled func() bool
	logger  *slog.Logger

	mu        sync.Mutex
	running   bool
	cancelRun context.CancelFunc
	schedRuns map[string]time.Time
}

func NewService(store Store, adapters []ChannelAdapter, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	adMap := make(map[string]ChannelAdapter, len(adapters))
	for _, a := range adapters {
		if a != nil {
			adMap[chcode.Normalize(a.ChannelCode())] = a
		}
	}
	return &Service{
		store:     store,
		adapters:  adMap,
		limiter:   NewChannelRateLimiter(),
		breaker:   newCircuitBreaker(5, 5*time.Minute),
		wakeCh:    make(chan struct{}, 8),
		logger:    logger,
		schedRuns: make(map[string]time.Time),
	}
}

func (s *Service) RegisterAdapter(a ChannelAdapter) {
	if a == nil {
		return
	}
	s.mu.Lock()
	s.adapters[chcode.Normalize(a.ChannelCode())] = a
	s.mu.Unlock()
}

// SetDistributedLimiter attaches an optional Redis distributed rate limiter for multi-node workers.
func (s *Service) SetDistributedLimiter(d DistributedLimiter) {
	if s == nil || s.limiter == nil {
		return
	}
	s.limiter.WithDistributed(d)
}

// Wake nudges the asynchronous background worker to claim newly enqueued jobs immediately.
func (s *Service) Wake() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

// StartWorker launches the background asynchronous queue consumer loop.
func (s *Service) StartWorker(parentCtx context.Context, workers int) {
	if s.store == nil {
		return
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parentCtx)
	s.running = true
	s.cancelRun = cancel
	s.mu.Unlock()

	if workers <= 0 {
		workers = 2
	}
	for i := 0; i < workers; i++ {
		workerID := i + 1
		go s.workerLoop(ctx, workerID)
	}
}

func (s *Service) StopWorker() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelRun != nil {
		s.cancelRun()
		s.cancelRun = nil
	}
	s.running = false
}

// --- Application Methods (Never invoke external marketplace HTTP directly!) ---

func (s *Service) Dashboard(ctx context.Context, sellerID, storeID string) (SyncDashboardSummary, error) {
	return s.store.GetDashboardSummary(ctx, sellerID, storeID)
}

func (s *Service) ListProducts(ctx context.Context, sellerID, storeID, sourceAccountID, search, category, skuFilter, channelFilter string, limit, offset int) ([]SyncableProductRow, int, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 2000 {
		limit = 2000
	}
	if offset < 0 {
		offset = 0
	}
	if strings.TrimSpace(sourceAccountID) != "" {
		if lister, ok := s.store.(SourceAccountProductLister); ok {
			return lister.ListSyncableProductsForSourceAccount(ctx, sellerID, storeID, strings.TrimSpace(sourceAccountID), search, category, skuFilter, channelFilter, limit, offset)
		}
	}
	return s.store.ListSyncableProducts(ctx, sellerID, storeID, search, category, skuFilter, channelFilter, limit, offset)
}

func (s *Service) PreviewProductSync(ctx context.Context, in StartProductSyncInput) (ProductSyncPreviewResponse, error) {
	if _, err := ParseProductRoute(in.RoutePattern); err != nil {
		return ProductSyncPreviewResponse{}, err
	}
	in.Scope = normalizeScope(in.Scope)
	if in.Scope == "SELECTIVE" && len(in.ProductIDs) == 0 {
		return ProductSyncPreviewResponse{}, fmt.Errorf("%w: pilih minimal 1 produk pada mode Selective Sync", ErrInvalidScope)
	}
	if len(in.SelectedFields) == 0 {
		in.SelectedFields = defaultProductFields()
	}
	return s.store.BuildProductSyncPreview(ctx, in)
}

func (s *Service) StartProductSync(ctx context.Context, in StartProductSyncInput) (SyncJobSummary, error) {
	if !s.integrationEnabled() {
		return SyncJobSummary{}, ErrIntegrationDisabled
	}
	if _, err := ParseProductRoute(in.RoutePattern); err != nil {
		return SyncJobSummary{}, err
	}
	in.Scope = normalizeScope(in.Scope)
	if in.Scope == "SELECTIVE" && len(in.ProductIDs) == 0 {
		return SyncJobSummary{}, fmt.Errorf("%w: pilih minimal 1 produk pada mode Selective Sync", ErrInvalidScope)
	}
	if len(in.SelectedFields) == 0 {
		in.SelectedFields = defaultProductFields()
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		in.IdempotencyKey = "prod-sync|" + NewUUIDv7()
	}
	job, err := s.store.EnqueueProductSyncJob(ctx, in)
	if err != nil {
		return SyncJobSummary{}, err
	}
	s.Wake()
	return job, nil
}

func (s *Service) ListInventory(ctx context.Context, sellerID, storeID, search, warehouseID, channelFilter string, mismatchesOnly bool, limit, offset int) ([]InventorySyncRow, int, error) {
	if limit <= 0 {
		limit = 500
	}
	if limit > 10000 {
		limit = 10000
	}
	if offset < 0 {
		offset = 0
	}
	return s.store.ListInventorySyncRows(ctx, sellerID, storeID, search, warehouseID, channelFilter, mismatchesOnly, limit, offset)
}

func (s *Service) StartInventorySync(ctx context.Context, in StartInventorySyncInput) (SyncJobSummary, error) {
	if !s.integrationEnabled() {
		return SyncJobSummary{}, ErrIntegrationDisabled
	}
	if _, err := ParseInventoryRoute(in.RoutePattern); err != nil {
		return SyncJobSummary{}, err
	}
	mode := strings.ToUpper(strings.TrimSpace(in.Mode))
	switch mode {
	case "", "FULL":
		in.Mode = "FULL"
	case "SELECTIVE", "SINGLE", "BULK":
		in.Mode = mode
		if len(in.VariantIDs) == 0 && len(in.SKUs) == 0 {
			return SyncJobSummary{}, fmt.Errorf("%w: pilih minimal 1 SKU untuk mode %s", ErrInvalidScope, mode)
		}
	default:
		return SyncJobSummary{}, fmt.Errorf("%w: mode %s tidak dikenali", ErrInvalidScope, mode)
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		in.IdempotencyKey = "inv-sync|" + NewUUIDv7()
	}
	job, err := s.store.EnqueueInventorySyncJob(ctx, in)
	if err != nil {
		return SyncJobSummary{}, err
	}
	s.Wake()
	return job, nil
}

// storeID ("" = all stores) limits the lists to the marketplace accounts of one Seller Store.
func (s *Service) ListSKUMappings(ctx context.Context, sellerID, storeID, search, channelFilter, validationFilter string, limit, offset int) ([]SKUMappingRow, int, error) {
	if limit <= 0 || limit > 250 {
		limit = 50
	}
	return s.store.ListSKUMappings(ctx, sellerID, storeID, search, channelFilter, validationFilter, limit, offset)
}

// ListUnmappedSKUs lists listings not mapped yet; accountID and search narrow it (used by the manual
// mapping picker).
func (s *Service) ListUnmappedSKUs(ctx context.Context, sellerID, storeID, accountID, channelFilter, search string) ([]UnmappedChannelSKURow, error) {
	return s.store.ListUnmappedChannelSKUs(ctx, sellerID, storeID, accountID, channelFilter, search)
}

func (s *Service) ListDuplicateSKUs(ctx context.Context, sellerID, storeID string) ([]DuplicateSKURow, error) {
	return s.store.ListDuplicateChannelSKUs(ctx, sellerID, storeID)
}

func (s *Service) AutoMatchSKUs(ctx context.Context, sellerID, actorUserID string) (int, int, error) {
	return s.store.AutoMatchSKUs(ctx, sellerID, actorUserID)
}

func (s *Service) UpsertSKUMapping(ctx context.Context, in UpsertSKUMappingInput) (SKUMappingRow, error) {
	if strings.TrimSpace(in.MasterVariantID) == "" || strings.TrimSpace(in.ChannelAccountID) == "" || strings.TrimSpace(in.ExternalProductID) == "" {
		return SKUMappingRow{}, fmt.Errorf("%w: master_variant_id, channel_account_id, dan external_product_id wajib diisi", ErrInvalidScope)
	}
	return s.store.UpsertSKUMapping(ctx, in)
}

func (s *Service) BulkUpsertSKUMappings(ctx context.Context, items []UpsertSKUMappingInput) (int, error) {
	if len(items) == 0 {
		return 0, fmt.Errorf("%w: daftar bulk mapping kosong", ErrInvalidScope)
	}
	return s.store.BulkUpsertSKUMappings(ctx, items)
}

// DeleteSKUMapping removes a mapping and unlinks the listing from stock pushes. allowedStores (the
// caller's store access; empty = all) must include the mapping's account store.
func (s *Service) DeleteSKUMapping(ctx context.Context, sellerID, actorUserID, mappingID string, allowedStores []string) error {
	return s.store.DeleteSKUMapping(ctx, sellerID, actorUserID, mappingID, allowedStores)
}

// ListConflicts lists data conflicts; storeID ("" = all) keeps those of one Seller Store's accounts or jobs.
func (s *Service) ListConflicts(ctx context.Context, sellerID, storeID, statusFilter, typeFilter string) ([]SyncConflictRow, error) {
	return s.store.ListConflicts(ctx, sellerID, storeID, statusFilter, typeFilter)
}

func (s *Service) ResolveConflict(ctx context.Context, in ResolveConflictInput) (SyncConflictRow, error) {
	strat := strings.ToUpper(strings.TrimSpace(in.Strategy))
	switch strat {
	case "KEEP_PROVIO", "USE_SOURCE", "MANUAL_REVIEW":
		in.Strategy = strat
	default:
		return SyncConflictRow{}, fmt.Errorf("%w: strategi resolusi harus KEEP_PROVIO, USE_SOURCE, atau MANUAL_REVIEW", ErrInvalidScope)
	}
	row, err := s.store.ResolveConflict(ctx, in)
	// Keeping PROVIO stock on a channel stock mismatch means correcting the
	// channel: push the variant's PROVIO stock now (F-01/F-03).
	if err == nil && strat == "KEEP_PROVIO" && row.ConflictType == "INVENTORY_MISMATCH" && row.VariantID != "" {
		s.TriggerAutoInventorySync(ctx, in.SellerID, []string{row.VariantID}, "CONFLICT_KEEP_PROVIO")
	}
	return row, err
}

// ListJobs lists sync jobs; storeID ("" = all) keeps the jobs run for one Seller Store.
func (s *Service) ListJobs(ctx context.Context, sellerID, storeID, statusFilter, typeFilter string, limit int) ([]SyncJobSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.store.ListSyncJobs(ctx, sellerID, storeID, statusFilter, typeFilter, limit)
}

func (s *Service) GetJobDetail(ctx context.Context, sellerID, jobID string) (SyncJobDetail, error) {
	return s.store.GetSyncJobDetail(ctx, sellerID, jobID)
}

func (s *Service) ControlJob(ctx context.Context, sellerID, jobID, action, actorUserID string) (SyncJobSummary, error) {
	act := strings.ToUpper(strings.TrimSpace(action))
	switch act {
	case "PAUSE", "RESUME", "CANCEL":
	default:
		return SyncJobSummary{}, fmt.Errorf("%w: aksi job harus PAUSE, RESUME, atau CANCEL", ErrInvalidJobState)
	}
	job, err := s.store.TransitionJobControl(ctx, sellerID, jobID, act, actorUserID)
	if err == nil && act == "RESUME" {
		s.Wake()
	}
	return job, err
}

func (s *Service) RetryFailedItems(ctx context.Context, sellerID, jobID, actorUserID string) (SyncJobSummary, error) {
	if !s.integrationEnabled() {
		return SyncJobSummary{}, ErrIntegrationDisabled
	}
	job, err := s.store.RetryFailedJobItems(ctx, sellerID, jobID, actorUserID)
	if err == nil {
		s.Wake()
	}
	return job, err
}

func (s *Service) GetSettings(ctx context.Context, sellerID string) ([]SyncSettingRecord, []SyncFieldMappingRecord, error) {
	return s.store.GetSyncSettings(ctx, sellerID)
}

func (s *Service) SaveSettings(ctx context.Context, sellerID, actorUserID string, settings []SyncSettingRecord, fields []SyncFieldMappingRecord) ([]SyncSettingRecord, []SyncFieldMappingRecord, error) {
	return s.store.SaveSyncSettings(ctx, sellerID, actorUserID, settings, fields)
}
