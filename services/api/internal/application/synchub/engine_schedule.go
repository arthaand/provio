package synchub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	chcode "PROVIO/api/internal/domain/channel"
)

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
