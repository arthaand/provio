package synchub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"slices"
	"sort"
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

// effectiveChannelSyncRule resolves the active SyncMode, AutoSyncEnabled, and SyncIntervalMinutes
// for a given channel ("SHOPEE" or "LOOPA"), falling back to "GLOBAL" when not explicitly set.
func effectiveChannelSyncRule(settings []SyncSettingRecord, channel string) (mode string, enabled bool, intervalMin int) {
	ch := chcode.Normalize(channel)
	var globalRec *SyncSettingRecord
	for i := range settings {
		code := chcode.Normalize(settings[i].ChannelCode)
		if code == ch {
			m := strings.ToUpper(strings.TrimSpace(settings[i].SyncMode))
			if m == "" {
				m = "MANUAL"
			}
			return m, settings[i].AutoSyncEnabled, settings[i].SyncIntervalMinutes
		}
		if code == "GLOBAL" {
			globalRec = &settings[i]
		}
	}
	if globalRec != nil {
		m := strings.ToUpper(strings.TrimSpace(globalRec.SyncMode))
		if m == "" {
			m = "MANUAL"
		}
		return m, globalRec.AutoSyncEnabled, globalRec.SyncIntervalMinutes
	}
	return "MANUAL", false, 30
}

// effectiveScheduledCron returns the scheduled_cron for a channel, falling back to GLOBAL.
func effectiveScheduledCron(settings []SyncSettingRecord, channel string) string {
	ch := chcode.Normalize(channel)
	global := ""
	for _, st := range settings {
		code := chcode.Normalize(st.ChannelCode)
		if code == ch {
			return st.ScheduledCron
		}
		if code == "GLOBAL" {
			global = st.ScheduledCron
		}
	}
	return global
}

// dailyRunTime parses the minute and hour of a daily cron ("M H * * *", WIB).
// Defaults to 02:00 WIB when the expression is missing or not a fixed daily time.
func dailyRunTime(cron string) (hour, minute int) {
	hour, minute = 2, 0
	f := strings.Fields(cron)
	if len(f) < 2 {
		return
	}
	var m, h int
	if _, err := fmt.Sscanf(f[0], "%d", &m); err != nil || m < 0 || m > 59 {
		return
	}
	if _, err := fmt.Sscanf(f[1], "%d", &h); err != nil || h < 0 || h > 23 {
		return
	}
	return h, m
}

func jakartaLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}

// previousScheduledSlot returns the most recent scheduled slot timestamp at or before nowUTC.
func previousScheduledSlot(nowUTC time.Time, intervalMin int, cron string) time.Time {
	if intervalMin >= 1440 {
		hour, minute := dailyRunTime(cron)
		loc := jakartaLocation()
		local := nowUTC.In(loc)
		slot := time.Date(local.Year(), local.Month(), local.Day(), hour, minute, 0, 0, loc)
		if local.Before(slot) {
			slot = slot.AddDate(0, 0, -1)
		}
		return slot.UTC()
	}
	step := int64(max(1, intervalMin)) * 60
	return time.Unix((nowUTC.Unix()/step)*step, 0).UTC()
}

func effectiveSettingUpdatedAt(settings []SyncSettingRecord, channel string) time.Time {
	ch := chcode.Normalize(channel)
	var global time.Time
	for _, st := range settings {
		code := chcode.Normalize(st.ChannelCode)
		if code == ch {
			return st.UpdatedAt.UTC()
		}
		if code == "GLOBAL" {
			global = st.UpdatedAt.UTC()
		}
	}
	return global
}

func (s *Service) lastScheduledRun(ctx context.Context, sellerID, channel string, settings []SyncSettingRecord) time.Time {
	ch := chcode.Normalize(channel)
	key := sellerID + "|" + ch
	updatedAt := effectiveSettingUpdatedAt(settings, ch)

	s.mu.Lock()
	cached := s.schedRuns[key]
	s.mu.Unlock()
	if !cached.IsZero() {
		if updatedAt.After(cached) {
			return updatedAt
		}
		return cached
	}

	var latest time.Time
	if s.store != nil {
		if jobs, err := s.store.ListSyncJobs(ctx, sellerID, "", "", "INVENTORY_SYNC", 50); err == nil {
			route := outboundRouteFor(ch)
			for _, j := range jobs {
				if !strings.Contains(j.InitiatedByName, "Scheduler") {
					continue
				}
				if j.RoutePattern == RoutePROVIOToAllChannels || j.RoutePattern == route {
					if j.CreatedAt.After(latest) {
						latest = j.CreatedAt.UTC()
					}
				}
			}
		}
	}
	if updatedAt.After(latest) {
		latest = updatedAt
	}
	if latest.IsZero() {
		latest = time.Now().UTC()
	}
	s.markScheduledRun(sellerID, ch, latest)
	return latest
}

func (s *Service) markScheduledRun(sellerID, channel string, at time.Time) {
	key := sellerID + "|" + chcode.Normalize(channel)
	s.mu.Lock()
	if len(s.schedRuns) > 4096 {
		cutoff := time.Now().UTC().Add(-7 * 24 * time.Hour)
		for k, t := range s.schedRuns {
			if t.Before(cutoff) {
				delete(s.schedRuns, k)
			}
		}
	}
	if at.After(s.schedRuns[key]) {
		s.schedRuns[key] = at.UTC()
	}
	s.mu.Unlock()
}

// ReasonWarehouseMovement marks a stock change posted in PROVIO itself (Stock In/Out,
// transfer, reversal). Such changes are pushed at once to every channel whose sync is
// enabled, in AUTO or SCHEDULED mode, so the marketplace never waits for the next
// scheduled run to learn about stock that was added or removed in the warehouse.
const ReasonWarehouseMovement = "WAREHOUSE_MOVEMENT"

// ReasonLedgerEvent marks pushes triggered by InventoryBalanceChanged events
// from the transactional outbox (see LedgerEventForwarder).
const ReasonLedgerEvent = "LEDGER_EVENT"

// supportedOutboundChannels are the channels with a stock-push adapter.
var supportedOutboundChannels = chcode.With(chcode.StockPush)

func outboundRouteForChannels(channels []string) string {
	if len(channels) == 0 {
		return ""
	}
	if len(channels) == 1 {
		return outboundRouteFor(channels[0])
	}
	return RoutePROVIOToAllChannels
}

// outboundRouteFor maps a channel code to its PROVIO_TO_* route. Route names
// predate the canonical codes (TikTok's route is PROVIO_TO_TIKTOK while its
// code is TIKTOK_SHOP), so the mapping is explicit.
func outboundRouteFor(code string) string {
	switch chcode.Normalize(code) {
	case chcode.Shopee:
		return RoutePROVIOToShopee
	case chcode.Loopa:
		return RoutePROVIOToLoopa
	case chcode.TikTokShop:
		return RoutePROVIOToTikTok
	case chcode.Tokopedia:
		return RoutePROVIOToTokopedia
	case chcode.Shopify:
		return RoutePROVIOToShopify
	}
	return "PROVIO_TO_" + chcode.Normalize(code)
}

// TriggerAutoInventorySync enqueues a selective Inventory Sync job for the affected variantIDs.
// A channel takes part when its sync is enabled and SyncMode == "AUTO", or, for
// ReasonWarehouseMovement, SyncMode == "SCHEDULED". MANUAL channels never take part.
func (s *Service) TriggerAutoInventorySync(ctx context.Context, sellerID string, variantIDs []string, reason string) {
	if err := s.enqueueAutoInventorySync(ctx, sellerID, variantIDs, reason, ""); err != nil && s != nil && s.logger != nil {
		s.logger.Warn("auto inventory sync skipped", "seller_id", sellerID, "reason", reason, "err", err)
	}
}

// enqueueAutoInventorySync is TriggerAutoInventorySync with an error result and
// an optional idempotency key (used by the outbox forwarder, keyed per event).
// It returns nil when no channel takes part.
func (s *Service) enqueueAutoInventorySync(ctx context.Context, sellerID string, variantIDs []string, reason, idemKey string) error {
	// With the marketplace integration switched off (development) no push job
	// is created at all; stock changes stay local.
	if s == nil || sellerID == "" || len(variantIDs) == 0 || !s.integrationEnabled() {
		return nil
	}
	settings, _, err := s.store.GetSyncSettings(ctx, sellerID)
	if err != nil {
		return fmt.Errorf("read sync settings: %w", err)
	}
	immediate := reason == ReasonWarehouseMovement
	pushes := func(mode string, enabled bool) bool {
		return enabled && (mode == "AUTO" || (immediate && mode == "SCHEDULED"))
	}

	var activeChannels []string
	for _, ch := range supportedOutboundChannels {
		mode, enabled, _ := effectiveChannelSyncRule(settings, ch)
		if pushes(mode, enabled) {
			activeChannels = append(activeChannels, ch)
		}
	}
	route := outboundRouteForChannels(activeChannels)
	if route == "" {
		return nil
	}

	dedup := make([]string, 0, len(variantIDs))
	seen := make(map[string]bool, len(variantIDs))
	for _, id := range variantIDs {
		t := strings.TrimSpace(id)
		if t != "" && !seen[t] {
			seen[t] = true
			dedup = append(dedup, t)
		}
	}
	if len(dedup) == 0 {
		return nil
	}

	switch {
	case idemKey != "":
		idemKey = fmt.Sprintf("auto-inv|%s|%s|%s", sellerID, route, idemKey)
	case immediate:
		// Each warehouse movement is a distinct stock change (HTTP replays are filtered
		// out by the caller), so it gets its own job. A per-minute key would silently
		// drop the push for a second movement made within the same minute.
		idemKey = fmt.Sprintf("auto-inv|%s|%s|%s|%s", sellerID, route, reason, NewUUIDv7())
	default:
		// Collapse repeats of the same variant set within a minute. The key names
		// the variants themselves: keying on their count dropped the push for a
		// different variant set of the same size in the same minute.
		bucket := time.Now().UTC().Format("200601021504")
		idemKey = fmt.Sprintf("auto-inv|%s|%s|%s|%s", sellerID, route, bucket, variantSetKey(dedup))
	}
	job, err := s.StartInventorySync(ctx, StartInventorySyncInput{
		SellerID:       sellerID,
		ActorName:      "System · " + reason,
		RoutePattern:   route,
		Mode:           "SELECTIVE",
		VariantIDs:     dedup,
		IdempotencyKey: idemKey,
		TriggerType:    "EVENT",
	})
	if err != nil {
		return fmt.Errorf("enqueue %s: %w", route, err)
	}
	if s.logger != nil {
		s.logger.Info("auto inventory sync enqueued", "job_id", job.ID, "route", route, "variants", len(dedup), "reason", reason)
	}
	return nil
}

// variantSetKey is a short, order-independent digest of variant IDs.
func variantSetKey(ids []string) string {
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	sum := sha256.Sum256([]byte(strings.Join(sorted, ",")))
	return hex.EncodeToString(sum[:8])
}

// RunScheduledSyncTick checks Sync Settings for each channel ("SHOPEE", "LOOPA") and enqueues
// a FULL Inventory Sync when SyncMode == "SCHEDULED" and AutoSyncEnabled == true at the configured interval.
func (s *Service) RunScheduledSyncTick(ctx context.Context, sellerID string) {
	if s == nil || sellerID == "" || !s.integrationEnabled() {
		return
	}
	settings, _, err := s.store.GetSyncSettings(ctx, sellerID)
	if err != nil {
		return
	}
	nowUTC := time.Now().UTC()
	// Catch-up scheduling: a channel is due when its most recent scheduled slot has not run yet,
	// so a slot missed while the API was down or restarting runs as soon as it is back up
	// (instead of waiting for the next slot, or a whole day for Harian).
	var latestSlot time.Time
	due := func(ch string) bool {
		mode, _, interval := effectiveChannelSyncRule(settings, ch)
		// SCHEDULED mode is itself the opt-in; auto_sync_enabled only gates AUTO pushes.
		if mode != "SCHEDULED" || interval <= 0 {
			return false
		}
		slot := previousScheduledSlot(nowUTC, interval, effectiveScheduledCron(settings, ch))
		last := s.lastScheduledRun(ctx, sellerID, ch, settings)
		if !last.Before(slot) {
			return false
		}
		if slot.After(latestSlot) {
			latestSlot = slot
		}
		return true
	}
	var dueChannels []string
	for _, ch := range supportedOutboundChannels {
		if due(ch) {
			dueChannels = append(dueChannels, ch)
		}
	}
	route := outboundRouteForChannels(dueChannels)
	if route == "" {
		return
	}

	// One scheduled job at a time: while the previous FULL push is still
	// queued or running, this tick is skipped instead of stacking (F-02).
	if active, err := s.store.HasActiveScheduledJob(ctx, sellerID); err != nil || active {
		if active && s.logger != nil {
			s.logger.Info("scheduled inventory sync skipped: previous scheduled job still active", "seller_id", sellerID, "route", route)
		}
		return
	}

	markDone := func() {
		for _, ch := range dueChannels {
			s.markScheduledRun(sellerID, ch, nowUTC)
		}
	}

	// Delta push (F-02): only SKUs whose available stock differs from what the
	// channel last received or reports, plus a rolling batch of SKUs not
	// refreshed for 24 hours (the safety net a FULL push used to be, spread
	// over the day so no job blocks the queue for hours).
	channels := dueChannels
	variants, err := s.store.ListDeltaInventoryVariants(ctx, sellerID, channels)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("scheduled delta sync skipped", "seller_id", sellerID, "err", err)
		}
		return
	}
	if len(variants) == 0 {
		markDone()
		return // every channel already shows PROVIO stock
	}
	slotBucket := latestSlot.UTC().Format("200601021504")
	in := StartInventorySyncInput{
		SellerID:       sellerID,
		ActorName:      "System · Scheduler",
		RoutePattern:   route,
		Mode:           "SELECTIVE",
		VariantIDs:     variants,
		TriggerType:    "SCHEDULED",
		IdempotencyKey: fmt.Sprintf("sched-delta|%s|%s|%s", sellerID, route, slotBucket),
	}
	job, err := s.StartInventorySync(ctx, in)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("scheduled inventory sync skipped", "seller_id", sellerID, "route", route, "err", err)
		}
		return
	}
	markDone()
	if s.logger != nil {
		s.logger.Info("scheduled inventory sync enqueued", "job_id", job.ID, "route", route, "mode", in.Mode, "items", job.TotalItems)
	}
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

// --- Asynchronous Background Worker Implementation ---

func (s *Service) workerLoop(ctx context.Context, workerID int) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Jobs stay queued while the marketplace integration is switched off,
		// instead of failing into the DLQ one item at a time.
		worked := s.integrationEnabled() && s.processOneJob(ctx, workerID)
		if worked {
			continue
		}

		select {
		case <-ctx.Done():
			return
		case <-s.wakeCh:
		case <-ticker.C:
		}
	}
}

func (s *Service) getAdapter(code string) (ChannelAdapter, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.adapters[chcode.Normalize(code)]
	return a, ok
}

func (s *Service) processOneJob(ctx context.Context, workerID int) bool {
	claim, err := s.store.ClaimNextRunnableJob(ctx, 5*time.Minute)
	if err != nil {
		s.logger.Warn("synchub claim job failed", "worker", workerID, "err", err)
		return false
	}
	if claim == nil {
		return false
	}
	if len(claim.Items) == 0 {
		_ = s.store.FinalizeJob(ctx, claim.SellerID, claim.JobID)
		return true
	}

	s.logger.Info("synchub processing job",
		"worker", workerID,
		"job_id", claim.JobID,
		"type", claim.JobType,
		"route", claim.RoutePattern,
		"scope", claim.SyncScope,
		"items", len(claim.Items))

	// Pre-flight check: if route requires an outbound channel (e.g. SHOPEE_TO_PROVIO_TO_LOOPA),
	// verify destination channel is connected BEFORE running any heavy source pull!
	if claim.JobType == "PRODUCT_SYNC" {
		if routeSpec, rErr := ParseProductRoute(claim.RoutePattern); rErr == nil {
			for _, destCh := range routeSpec.OutboundChannels {
				destAccs, _ := s.store.ListConnectedChannelAccountIDs(ctx, claim.SellerID, destCh, claim.destScope(routeSpec))
				if len(destAccs) == 0 {
					msg := fmt.Sprintf("Akun toko %s belum terhubung. Buka menu Marketplace Integration (/integrations) dan klik Connect %s terlebih dahulu.", destCh, destCh)
					if claim.StoreID != "" {
						msg = fmt.Sprintf("Store yang dipilih belum punya akun %s yang terhubung. Hubungkan atau pindahkan akun %s ke store ini di /integrations.", destCh, destCh)
					}
					for _, item := range claim.Items {
						s.failOrRetryItem(ctx, claim, item, destCh, "CHANNEL_NOT_CONNECTED", msg, item.BeforeData)
					}
					if fErr := s.store.FinalizeJob(ctx, claim.SellerID, claim.JobID); fErr != nil {
						s.logger.Error("synchub finalize job failed", "job_id", claim.JobID, "err", fErr)
					}
					return true
				}
			}

			// Only pull full staging catalog on initial FULL-scope inbound sync (never on SELECTIVE or item retries,
			// since SELECTIVE products are already loaded in PROVIO database!).
			if routeSpec.InboundChannel != "" && strings.EqualFold(claim.SyncScope, "FULL") && claim.Items[0].AttemptCount == 0 {
				if adapter, ok := s.getAdapter(routeSpec.InboundChannel); ok {
					accIDs, _ := s.store.ListConnectedChannelAccountIDs(ctx, claim.SellerID, routeSpec.InboundChannel, claim.sourceScope())
					setting, _ := s.store.GetChannelSetting(ctx, claim.SellerID, routeSpec.InboundChannel)
					for _, accID := range accIDs {
						_ = s.limiter.Wait(ctx, routeSpec.InboundChannel, setting.RateLimitPerMinute)
						if _, _, pullErr := adapter.PullCatalogToStaging(ctx, claim.SellerID, accID); pullErr != nil {
							s.logger.Warn("synchub inbound staging pull warning",
								"channel", routeSpec.InboundChannel, "account_id", accID, "err", pullErr)
						}
					}
				}
			}
		}
	} else if claim.JobType == "INVENTORY_SYNC" {
		if routeSpec, rErr := ParseInventoryRoute(claim.RoutePattern); rErr == nil && routeSpec.InboundChannel != "" && claim.Items[0].AttemptCount == 0 {
			if adapter, ok := s.getAdapter(routeSpec.InboundChannel); ok {
				accIDs, _ := s.store.ListConnectedChannelAccountIDs(ctx, claim.SellerID, routeSpec.InboundChannel, claim.sourceScope())
				setting, _ := s.store.GetChannelSetting(ctx, claim.SellerID, routeSpec.InboundChannel)
				for _, accID := range accIDs {
					_ = s.limiter.Wait(ctx, routeSpec.InboundChannel, setting.RateLimitPerMinute)
					if _, _, pullErr := adapter.PullCatalogToStaging(ctx, claim.SellerID, accID); pullErr != nil {
						s.logger.Warn("synchub inventory inbound pull warning",
							"channel", routeSpec.InboundChannel, "account_id", accID, "err", pullErr)
					}
				}
			}
		}
	}

	for _, item := range claim.Items {
		// Cooperative check for PAUSE or CANCEL before each item.
		curStatus, stErr := s.store.GetJobRuntimeStatus(ctx, claim.JobID)
		if stErr == nil && (curStatus == "PAUSED" || curStatus == "CANCELLED") {
			return true
		}

		if claim.JobType == "INVENTORY_SYNC" {
			s.executeInventoryItem(ctx, claim, item)
		} else {
			s.executeProductItem(ctx, claim, item)
		}
	}

	if fErr := s.store.FinalizeJob(ctx, claim.SellerID, claim.JobID); fErr != nil {
		s.logger.Error("synchub finalize job failed", "job_id", claim.JobID, "err", fErr)
	}
	return true
}

// sourceScope narrows the inbound (pull) side of a job to its explicit source
// account (if specified, allowing cross-store transfers) or its store.
func (c *WorkerJobClaim) sourceScope() AccountScope {
	if strings.TrimSpace(c.SourceAccountID) != "" {
		return AccountScope{AccountID: c.SourceAccountID}
	}
	return AccountScope{StoreID: c.StoreID}
}

// destScope narrows the outbound (push) side. An explicit destination account
// applies independently of StoreID so cross-store transfers (e.g. Minio -> Diamonic Mall)
// resolve the chosen destination account cleanly.
func (c *WorkerJobClaim) destScope(route RouteSpec) AccountScope {
	if len(route.OutboundChannels) == 1 && strings.TrimSpace(c.DestAccountID) != "" {
		return AccountScope{
			AccountID:       c.DestAccountID,
			SourceAccountID: c.SourceAccountID,
		}
	}
	return AccountScope{
		StoreID:         c.StoreID,
		SourceAccountID: c.SourceAccountID,
	}
}

func (s *Service) executeProductItem(ctx context.Context, claim *WorkerJobClaim, item WorkerClaimedItem) {
	route, err := ParseProductRoute(claim.RoutePattern)
	if err != nil {
		s.failOrRetryItem(ctx, claim, item, claim.DestinationChannel, "INVALID_ROUTE", err.Error(), nil)
		return
	}

	beforeSnap := item.BeforeData
	if beforeSnap == nil {
		beforeSnap = map[string]any{}
	}
	afterSnap := map[string]any{}

	// Phase 1: Inbound into PROVIO Central Product Master (respecting authority & conflict rules)
	if route.InboundChannel != "" {
		setting, _ := s.store.GetChannelSetting(ctx, claim.SellerID, route.InboundChannel)
		bSnap, aSnap, conflictCreated, inErr := s.store.ApplyInboundToPROVIOMaster(
			ctx, claim.SellerID, route.InboundChannel, item.ProductID, claim.sourceScope(), claim.SelectedFields, setting.ConflictResolutionRule,
		)
		if len(bSnap) > 0 {
			beforeSnap = bSnap
		}
		if len(aSnap) > 0 {
			afterSnap = aSnap
		}
		if inErr != nil {
			s.failOrRetryItem(ctx, claim, item, route.InboundChannel, "INBOUND_APPLY_ERROR", inErr.Error(), beforeSnap)
			return
		}
		if conflictCreated && setting.ConflictResolutionRule == "MANUAL_REVIEW" && len(route.OutboundChannels) == 0 {
			_ = s.store.MarkJobItemResult(ctx, JobItemUpdate{
				SellerID:     claim.SellerID,
				JobID:        claim.JobID,
				ItemID:       item.ItemID,
				ChannelCode:  route.InboundChannel,
				InternalSKU:  item.InternalSKU,
				ExternalSKU:  item.ExternalSKU,
				Status:       "CONFLICT",
				ErrorCode:    "MANUAL_REVIEW_REQUIRED",
				ErrorMessage: "Perbedaan data ditandai untuk Manual Review pada Conflict Resolution",
				AttemptCount: item.AttemptCount + 1,
				BeforeData:   beforeSnap,
				AfterData:    afterSnap,
			})
			return
		}
	}

	// Phase 2: Outbound from PROVIO Central Master to Destination Channel(s)
	for _, destCh := range route.OutboundChannels {
		setting, _ := s.store.GetChannelSetting(ctx, claim.SellerID, destCh)
		if err := s.limiter.Wait(ctx, destCh, setting.RateLimitPerMinute); err != nil {
			return
		}
		adapter, ok := s.getAdapter(destCh)
		if !ok {
			s.failOrRetryItem(ctx, claim, item, destCh, "ADAPTER_NOT_AVAILABLE",
				fmt.Sprintf("Adapter kanal %s belum diaktifkan", destCh), beforeSnap)
			return
		}
		fields := s.allowedProductFields(ctx, claim.SellerID, destCh, claim.SelectedFields)
		payload, channelAccID, loadErr := s.store.LoadOutboundProductPayload(
			ctx, claim.SellerID, item.ProductID, destCh, claim.destScope(route), fields,
		)
		if loadErr != nil {
			s.failOrRetryItem(ctx, claim, item, destCh, "CHANNEL_NOT_CONNECTED", loadErr.Error(), beforeSnap)
			return
		}

		res, pushErr := adapter.PushProduct(ctx, claim.SellerID, channelAccID, payload)
		if pushErr != nil {
			s.failOrRetryItem(ctx, claim, item, destCh, "OUTBOUND_PUSH_FAILED", pushErr.Error(), beforeSnap)
			return
		}
		if recErr := s.store.RecordOutboundProductSuccess(ctx, claim.SellerID, channelAccID, destCh, payload, res); recErr != nil {
			s.failOrRetryItem(ctx, claim, item, destCh, "PERSIST_MAPPING_FAILED", recErr.Error(), beforeSnap)
			return
		}
		afterSnap["destination_channel"] = destCh
		afterSnap["external_product_id"] = res.ExternalProductID
		afterSnap["action"] = res.Action
		afterSnap["name"] = payload.Name
		afterSnap["master_sku"] = payload.MasterSKU
		afterSnap["selling_price"] = payload.SellingPrice
		afterSnap["selected_fields"] = fields
		if res.ParentSKU != "" {
			afterSnap["parent_sku_pushed"] = res.ParentSKU
		}
		if len(res.PushedVariantSKUs) > 0 {
			// MasterVariantID -> SKU, each confirmed by reading the listing back.
			afterSnap["variant_skus_confirmed"] = res.PushedVariantSKUs
		}
	}

	if len(afterSnap) == 0 {
		afterSnap["status"] = "SYNCED_TO_PROVIO_MASTER"
		afterSnap["master_sku"] = item.InternalSKU
	}

	if mErr := s.store.MarkJobItemResult(ctx, JobItemUpdate{
		SellerID:     claim.SellerID,
		JobID:        claim.JobID,
		ItemID:       item.ItemID,
		ChannelCode:  claim.DestinationChannel,
		InternalSKU:  item.InternalSKU,
		ExternalSKU:  item.ExternalSKU,
		Status:       "SUCCEEDED",
		AttemptCount: item.AttemptCount + 1,
		BeforeData:   beforeSnap,
		AfterData:    afterSnap,
	}); mErr != nil {
		s.logger.Error("synchub mark product item succeeded failed", "job_id", claim.JobID, "item_id", item.ItemID, "err", mErr)
	}
}

func (s *Service) executeInventoryItem(ctx context.Context, claim *WorkerJobClaim, item WorkerClaimedItem) {
	route, err := ParseInventoryRoute(claim.RoutePattern)
	if err != nil {
		s.failOrRetryItem(ctx, claim, item, claim.DestinationChannel, "INVALID_ROUTE", err.Error(), item.BeforeData)
		return
	}

	beforeSnap := item.BeforeData
	if beforeSnap == nil {
		beforeSnap = map[string]any{}
	}
	afterSnap := map[string]any{}
	var lastApplied int
	pushedAny := false

	var (
		rejected      struct{ channel, msg string }
		quarantined   []string
		reconcileHeld []string
	)
	for _, destCh := range route.OutboundChannels {
		lower := strings.ToLower(destCh)
		// Automatic jobs skip a SKU quarantined for this channel (F-10).
		if claim.TriggerType != "MANUAL" {
			if q, _ := s.store.IsQuarantined(ctx, claim.SellerID, item.VariantID, destCh); q {
				afterSnap[lower+"_skipped"] = "QUARANTINED"
				quarantined = append(quarantined, destCh)
				continue
			}
		}
		targets, loadErr := s.store.LoadInventoryPushTargets(ctx, claim.SellerID, item.VariantID, item.Warehouse, destCh,
			AccountScope{StoreID: claim.StoreID})
		if loadErr == nil && len(targets) == 0 {
			loadErr = fmt.Errorf("SKU %s belum terpetakan ke akun %s yang aktif", item.InternalSKU, destCh)
		}
		if loadErr != nil {
			if len(route.OutboundChannels) > 1 {
				// In ALL_CHANNELS mode, skip unmapped channel if mapped on the other channel.
				continue
			}
			s.quarantine(ctx, claim, item, destCh, "UNMAPPED_CHANNEL_SKU", loadErr.Error())
			s.failOrRetryItem(ctx, claim, item, destCh, "UNMAPPED_CHANNEL_SKU", loadErr.Error(), beforeSnap)
			return
		}

		setting, _ := s.store.GetChannelSetting(ctx, claim.SellerID, destCh)

		// RECONCILE_BEFORE_PUSH ("Cek selisih dulu sebelum kirim"):
		// Automatic/scheduled jobs hold the push when the channel's reported stock differs
		// from PROVIO's available stock, requiring manual approval via Stock Reconciliation
		// (Approve Fix) or a manual selective sync (TriggerType == "MANUAL").
		if claim.TriggerType != "MANUAL" && strings.EqualFold(setting.InventorySyncRule, "RECONCILE_BEFORE_PUSH") {
			hasDiscrepancy := false
			var repQty int
			for _, t := range targets {
				if t.PreviousSyncedQty != nil && *t.PreviousSyncedQty != t.AvailableQty {
					hasDiscrepancy = true
					repQty = *t.PreviousSyncedQty
					break
				}
			}
			if hasDiscrepancy {
				afterSnap[lower+"_held"] = "RECONCILE_BEFORE_PUSH"
				afterSnap[lower+"_reported_qty"] = repQty
				afterSnap[lower+"_PROVIO_available_qty"] = targets[0].AvailableQty
				reconcileHeld = append(reconcileHeld, fmt.Sprintf("%s (PROViO %d vs Toko %d)", destCh, targets[0].AvailableQty, repQty))
				continue
			}
		}
		if err := s.limiter.Wait(ctx, destCh, setting.RateLimitPerMinute); err != nil {
			return
		}
		adapter, ok := s.getAdapter(destCh)
		if !ok {
			s.failOrRetryItem(ctx, claim, item, destCh, "ADAPTER_NOT_AVAILABLE",
				fmt.Sprintf("Adapter inventori %s belum tersedia", destCh), beforeSnap)
			return
		}

		channelPushed := 0
		for i, target := range targets {
			if i > 0 {
				if err := s.limiter.Wait(ctx, destCh, setting.RateLimitPerMinute); err != nil {
					return
				}
			}
			breakerKey := claim.SellerID + "|" + destCh + "|" + target.ChannelAccountID
			if ok, _ := s.breaker.Allow(breakerKey); !ok {
				// The account keeps failing (e.g. its gateway is down): wait for
				// the breaker to half-open instead of calling it again.
				s.failOrRetryItem(ctx, claim, item, destCh, "CIRCUIT_OPEN", ErrCircuitOpen.Error(), beforeSnap)
				return
			}
			if pushErr := adapter.PushStock(
				ctx, claim.SellerID, target.ChannelAccountID,
				target.ExternalProductID, target.ExternalVariantID, target.InternalSKU, target.AvailableQty,
			); pushErr != nil {
				class := ClassifyPushError(pushErr)
				if class == ErrorRetryable {
					s.breaker.Failure(breakerKey)
				}
				if class == ErrorPermanent || class == ErrorUnmapped {
					// The channel rejects this SKU: quarantine it there and go on
					// with the other channels instead of failing them too.
					s.quarantine(ctx, claim, item, destCh, "STOCK_PUSH_REJECTED", pushErr.Error())
					afterSnap[lower+"_error"] = pushErr.Error()
					rejected.channel, rejected.msg = destCh, pushErr.Error()
					continue
				}
				s.failOrRetryItem(ctx, claim, item, destCh, errorCodeForClass(class), pushErr.Error(), beforeSnap)
				return
			}
			s.breaker.Success(breakerKey)
			_ = s.store.RecordInventoryPushSuccess(
				ctx, claim.SellerID, target.ChannelAccountID, item.VariantID, target.InternalSKU, item.Warehouse, target.AvailableQty,
			)
			lastApplied = target.AvailableQty
			afterSnap[lower+"_pushed_qty"] = target.AvailableQty
			channelPushed++
			pushedAny = true
		}
		if channelPushed > 0 {
			_ = s.store.ReleaseQuarantineOnSuccess(ctx, claim.SellerID, item.VariantID, destCh)
			if len(targets) > 1 {
				afterSnap[lower+"_accounts_pushed"] = channelPushed
			}
		}
	}

	if !pushedAny {
		switch {
		case rejected.channel != "":
			s.failOrRetryItem(ctx, claim, item, rejected.channel, "STOCK_PUSH_REJECTED", rejected.msg, beforeSnap)
		case len(reconcileHeld) > 0:
			_ = s.store.MarkJobItemResult(ctx, JobItemUpdate{
				SellerID: claim.SellerID, JobID: claim.JobID, ItemID: item.ItemID, ChannelCode: claim.DestinationChannel,
				InternalSKU: item.InternalSKU, ExternalSKU: item.ExternalSKU, Status: "CONFLICT",
				ErrorCode:    "RECONCILE_BEFORE_PUSH",
				ErrorMessage: "Ditahan sesuai aturan Cek Selisih Dulu Sebelum Kirim: " + strings.Join(reconcileHeld, ", ") + " — setujui lewat Approve Fix di /reconciliation",
				AttemptCount: item.AttemptCount + 1, BeforeData: beforeSnap, AfterData: afterSnap,
			})
		case len(quarantined) > 0:
			_ = s.store.MarkJobItemResult(ctx, JobItemUpdate{
				SellerID: claim.SellerID, JobID: claim.JobID, ItemID: item.ItemID, ChannelCode: claim.DestinationChannel,
				InternalSKU: item.InternalSKU, ExternalSKU: item.ExternalSKU, Status: "SKIPPED",
				ErrorCode:    "QUARANTINED",
				ErrorMessage: "SKU dikarantina untuk " + strings.Join(quarantined, ", ") + " (lihat Sync Monitor)",
				AttemptCount: item.AttemptCount + 1, BeforeData: beforeSnap, AfterData: afterSnap,
			})
		default:
			s.failOrRetryItem(ctx, claim, item, claim.DestinationChannel, "NO_MAPPED_CHANNEL",
				"SKU ini belum memiliki pemetaan external SKU pada kanal tujuan", beforeSnap)
		}
		return
	}

	afterSnap["available_stock_pushed"] = lastApplied
	_ = s.store.MarkJobItemResult(ctx, JobItemUpdate{
		SellerID:     claim.SellerID,
		JobID:        claim.JobID,
		ItemID:       item.ItemID,
		ChannelCode:  claim.DestinationChannel,
		InternalSKU:  item.InternalSKU,
		ExternalSKU:  item.ExternalSKU,
		Status:       "SUCCEEDED",
		AppliedQty:   &lastApplied,
		AttemptCount: item.AttemptCount + 1,
		BeforeData:   beforeSnap,
		AfterData:    afterSnap,
	})
}

func (s *Service) failOrRetryItem(
	ctx context.Context,
	claim *WorkerJobClaim,
	item WorkerClaimedItem,
	channelCode, errCode, errMsg string,
	beforeSnap map[string]any,
) {
	setting, _ := s.store.GetChannelSetting(ctx, claim.SellerID, channelCode)
	maxAttempts := claim.MaxAttempts
	if setting.MaxRetries > 0 {
		maxAttempts = setting.MaxRetries
	}
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	nextAttempt := item.AttemptCount + 1
	class := classForItemError(errCode, errMsg)
	permanent := class != ErrorRetryable

	if !permanent && nextAttempt < maxAttempts {
		delay := BackoffDelay(time.Duration(max(1, setting.BackoffBaseSeconds))*time.Second, nextAttempt, 5*time.Minute)
		retryAt := time.Now().UTC().Add(delay)
		if mErr := s.store.MarkJobItemResult(ctx, JobItemUpdate{
			SellerID:     claim.SellerID,
			JobID:        claim.JobID,
			ItemID:       item.ItemID,
			ChannelCode:  channelCode,
			InternalSKU:  item.InternalSKU,
			ExternalSKU:  item.ExternalSKU,
			Status:       "PENDING",
			ErrorCode:    errCode,
			ErrorMessage: errMsg,
			AttemptCount: nextAttempt,
			NextRetryAt:  &retryAt,
			BeforeData:   beforeSnap,
			AfterData:    map[string]any{"retry_scheduled_at": retryAt},
		}); mErr != nil {
			s.logger.Error("synchub schedule item retry failed", "job_id", claim.JobID, "item_id", item.ItemID, "err", mErr)
		}
		return
	}

	if mErr := s.store.MarkJobItemResult(ctx, JobItemUpdate{
		SellerID:     claim.SellerID,
		JobID:        claim.JobID,
		ItemID:       item.ItemID,
		ChannelCode:  channelCode,
		InternalSKU:  item.InternalSKU,
		ExternalSKU:  item.ExternalSKU,
		Status:       "FAILED",
		ErrorCode:    errCode,
		ErrorMessage: errMsg,
		AttemptCount: nextAttempt,
		// Only transient failures whose retries ran out need an operator; the
		// other classes have a known fix (mapping, reconnect, configuration)
		// shown on the item, and permanent rejections are quarantined.
		SendToDLQ:  class == ErrorRetryable,
		BeforeData: beforeSnap,
		AfterData:  map[string]any{"dead_lettered": class == ErrorRetryable, "error": errMsg, "error_class": string(class)},
	}); mErr != nil {
		s.logger.Error("synchub mark item failed error", "job_id", claim.JobID, "item_id", item.ItemID, "err", mErr)
	}
}

func normalizeScope(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "SELECTIVE") {
		return "SELECTIVE"
	}
	return "FULL"
}

func defaultProductFields() []string {
	return []string{"name", "description", "images", "category", "attributes", "variants", "sku", "status"}
}

// allowedProductFields applies Sync Settings → Sinkronisasi Produk for one destination store:
// name / description / selling_price are pushed only when enabled for that store, and are kept
// unchanged on the store otherwise. SKU is always pushed (it links PROVIO to the listing).
func (s *Service) allowedProductFields(ctx context.Context, sellerID, destCh string, requested []string) []string {
	if len(requested) == 0 {
		requested = defaultProductFields()
	}
	_, maps, err := s.store.GetSyncSettings(ctx, sellerID)
	if err != nil {
		return requested
	}
	enabled := map[string]bool{}
	found := map[string]bool{}
	for _, m := range maps {
		if strings.EqualFold(m.ChannelCode, destCh) {
			found[m.PROVIOField] = true
			enabled[m.PROVIOField] = m.Enabled
		}
	}
	out := make([]string, 0, len(requested)+1)
	for _, f := range requested {
		if slices.Contains(ControlledProductFields, f) && found[f] && !enabled[f] {
			continue
		}
		out = append(out, f)
	}
	if found["selling_price"] && enabled["selling_price"] && !slices.Contains(out, "selling_price") {
		out = append(out, "selling_price")
	}
	if !slices.Contains(out, "sku") {
		out = append(out, "sku")
	}
	return out
}
