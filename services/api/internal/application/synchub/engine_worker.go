package synchub

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	chcode "PROVIO/api/internal/domain/channel"
)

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
