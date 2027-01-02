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

func (s *Service) GetSettings(ctx context.Context, sellerID string) ([]SyncSettingRecord, []SyncFieldMappingRecord, error) {
	return s.store.GetSyncSettings(ctx, sellerID)
}

func (s *Service) SaveSettings(ctx context.Context, sellerID, actorUserID string, settings []SyncSettingRecord, fields []SyncFieldMappingRecord) ([]SyncSettingRecord, []SyncFieldMappingRecord, error) {
	return s.store.SaveSyncSettings(ctx, sellerID, actorUserID, settings, fields)
}
