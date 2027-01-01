package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/commerce"
)

func (s *SyncHubStore) EnqueueInventorySyncJob(ctx context.Context, in synchub.StartInventorySyncInput) (synchub.SyncJobSummary, error) {
	route, err := synchub.ParseInventoryRoute(in.RoutePattern)
	if err != nil {
		return synchub.SyncJobSummary{}, err
	}
	if err := s.validateInventoryStore(ctx, in, route); err != nil {
		return synchub.SyncJobSummary{}, err
	}
	allRows, _, err := s.ListInventorySyncRows(ctx, in.SellerID, in.StoreID, "", in.WarehouseID, "", false, 50000, 0)
	if err != nil {
		return synchub.SyncJobSummary{}, err
	}

	var selected []synchub.InventorySyncRow
	if in.Mode == "FULL" {
		selected = allRows
	} else {
		wantVar := make(map[string]bool, len(in.VariantIDs))
		for _, v := range in.VariantIDs {
			wantVar[strings.TrimSpace(v)] = true
		}
		wantSKU := make(map[string]bool, len(in.SKUs))
		for _, k := range in.SKUs {
			wantSKU[synchub.NormalizeSKU(k)] = true
		}
		for _, r := range allRows {
			if wantVar[r.VariantID] || wantSKU[synchub.NormalizeSKU(r.MasterSKU)] {
				selected = append(selected, r)
			}
		}
	}

	var jobID string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT id::text FROM sync_jobs WHERE merchant_id = $1 AND idempotency_key = $2`,
			in.SellerID, in.IdempotencyKey).Scan(&jobID); err == nil && jobID != "" {
			return nil
		}

		jobID = synchub.NewUUIDv7()
		corrID := synchub.NewUUIDv7()
		var initBy any
		if strings.TrimSpace(in.ActorUserID) != "" {
			initBy = strings.TrimSpace(in.ActorUserID)
		}
		actorName := strings.TrimSpace(in.ActorName)
		if actorName == "" {
			actorName = "Business Owner"
		}
		triggerType := strings.ToUpper(strings.TrimSpace(in.TriggerType))
		switch triggerType {
		case "EVENT", "SCHEDULED", "RETRY":
		default:
			triggerType = "MANUAL"
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO sync_jobs
			    (id, merchant_id, provider_code, job_type, direction, trigger_type, status,
			     idempotency_key, correlation_id, max_attempts, next_attempt_at,
			     source_channel, destination_channel, route_pattern, sync_scope,
			     total_items, processed_items, success_items, failed_items, initiated_by, initiated_by_name,
			     seller_store_id)
			VALUES ($1, $2, $3, 'INVENTORY_SYNC', 'OUTBOUND', $12, 'PENDING',
			        $4, $5, 5, now(),
			        'PROVIO', $6, $7, $8,
			        $9, 0, 0, 0, $10, $11,
			        NULLIF($13, '')::uuid)`,
			jobID, in.SellerID, route.DestinationChannel,
			in.IdempotencyKey, corrID,
			route.DestinationChannel, route.RoutePattern, in.Mode,
			len(selected), initBy, actorName, triggerType,
			strings.TrimSpace(in.StoreID),
		); err != nil {
			return fmt.Errorf("insert inventory sync_job: %w", err)
		}

		activeRules := loadActiveChannelRules(ctx, s.pool, in.SellerID)

		for _, r := range selected {
			itemID := synchub.NewUUIDv7()
			var prevQty *int
			if v, ok := r.ChannelReported[route.DestinationChannel]; ok {
				vv := v
				prevQty = &vv
			}
			reqQty := max(0, r.AvailableStock)
			if v, ok := r.ChannelAllocation[route.DestinationChannel]; ok {
				reqQty = max(0, v)
			} else if len(activeRules) > 0 {
				q, _, _ := commerce.EvaluateChannelAllocation(r.AvailableStock, commerce.AllocationEvalContext{
					SellerStoreID: strings.TrimSpace(in.StoreID),
					ChannelCode:   route.DestinationChannel,
					VariantSKU:    r.MasterSKU,
					ParentSKU:     r.ParentSKU,
					Category:      r.Category,
					WarehouseID:   r.WarehouseID,
					WarehouseCode: r.WarehouseCode,
				}, activeRules)
				reqQty = max(0, q)
			}
			beforeJSON, _ := json.Marshal(map[string]any{
				"master_sku":       r.MasterSKU,
				"warehouse":        r.WarehouseCode,
				"physical_stock":   r.PhysicalStock,
				"reserved_stock":   r.ReservedStock,
				"safety_stock":     r.SafetyStock,
				"available_stock":  r.AvailableStock,
				"allocated_stock":  reqQty,
				"channel_reported": r.ChannelReported,
			})
			if _, err := tx.Exec(ctx, `
				INSERT INTO sync_job_items
				    (id, merchant_id, job_id, product_id, variant_id, internal_sku, external_sku,
				     warehouse_code, product_name, action_type, previous_qty, requested_qty, status, before_data)
				VALUES ($1, $2, $3, $4, $5, $6, $6,
				        $7, $8, 'STOCK_PUSH', $9, $10, 'PENDING', $11)
				ON CONFLICT (job_id, internal_sku, warehouse_code) DO NOTHING`,
				itemID, in.SellerID, jobID, r.ProductID, r.VariantID, truncateStr(r.MasterSKU, 95),
				r.WarehouseCode, truncateStr(r.ProductName, 290), prevQty, reqQty, beforeJSON,
			); err != nil {
				return fmt.Errorf("insert inventory sync_job_item %s: %w", r.MasterSKU, err)
			}
		}

		auditID := synchub.NewUUIDv7()
		afterAudit, _ := json.Marshal(map[string]any{
			"route_pattern":   route.RoutePattern,
			"mode":            in.Mode,
			"total_skus":      len(selected),
			"seller_store_id": in.StoreID,
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, $3, 'USER', 'INVENTORY_SYNC_JOB_QUEUED', 'sync_job', $4, $5)`,
			auditID, in.SellerID, initBy, jobID, afterAudit)
		return nil
	})
	if err != nil {
		return synchub.SyncJobSummary{}, err
	}
	det, err := s.GetSyncJobDetail(ctx, in.SellerID, jobID)
	return det.Job, err
}

// --- Sync History, Control, Retry, Settings & Worker Claim Methods ---

func canonicalJobStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "RUNNING":
		return "PROCESSING"
	case "SUCCEEDED":
		return "COMPLETED"
	case "PARTIALLY_FAILED":
		return "COMPLETED_WITH_ERRORS"
	default:
		return strings.ToUpper(strings.TrimSpace(raw))
	}
}

func (s *SyncHubStore) ListSyncJobs(ctx context.Context, sellerID, storeID, statusFilter, typeFilter string, limit int) ([]synchub.SyncJobSummary, error) {
	storeID = strings.TrimSpace(storeID)
	stF := strings.ToUpper(strings.TrimSpace(statusFilter))
	tpF := strings.ToUpper(strings.TrimSpace(typeFilter))
	rows, err := s.pool.Query(ctx, `
		SELECT sj.id::text, sj.source_channel, sj.destination_channel, sj.route_pattern, sj.job_type, sj.sync_scope,
		       sj.selected_fields, sj.total_items, sj.processed_items, sj.success_items, sj.failed_items,
		       sj.status, COALESCE(sj.initiated_by_name, 'System'), COALESCE(sj.error_summary, ''),
		       sj.created_at, sj.started_at, sj.finished_at
		FROM sync_jobs sj
		WHERE sj.merchant_id = $1
		  AND EXISTS (SELECT 1 FROM seller_stores ss WHERE ss.seller_id = sj.merchant_id AND ss.status = 'ACTIVE')
		  AND ($2 = '' OR sj.status = $2)
		  AND ($3 = '' OR sj.job_type = $3)
		  AND ($5 = '' OR sj.seller_store_id::text = $5)
		ORDER BY sj.created_at DESC
		LIMIT $4`, sellerID, stF, tpF, limit, storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []synchub.SyncJobSummary{}
	for rows.Next() {
		var j synchub.SyncJobSummary
		var fieldsRaw []byte
		if err := rows.Scan(
			&j.ID, &j.SourceChannel, &j.DestinationChannel, &j.RoutePattern, &j.JobType, &j.SyncScope,
			&fieldsRaw, &j.TotalItems, &j.ProcessedItems, &j.SuccessItems, &j.FailedItems,
			&j.Status, &j.InitiatedByName, &j.ErrorSummary,
			&j.CreatedAt, &j.StartedAt, &j.FinishedAt,
		); err != nil {
			return nil, err
		}
		j.Status = canonicalJobStatus(j.Status)
		_ = json.Unmarshal(fieldsRaw, &j.SelectedFields)
		if j.SelectedFields == nil {
			j.SelectedFields = []string{}
		}
		j.PendingItems = max(0, j.TotalItems-j.ProcessedItems)
		if j.StartedAt != nil {
			end := time.Now()
			if j.FinishedAt != nil {
				end = *j.FinishedAt
			}
			j.DurationMs = max(0, end.Sub(*j.StartedAt).Milliseconds())
		}
		out = append(out, j)
	}
	return out, nil
}

func (s *SyncHubStore) GetSyncJobDetail(ctx context.Context, sellerID, jobID string) (synchub.SyncJobDetail, error) {
	var det synchub.SyncJobDetail
	var fieldsRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, source_channel, destination_channel, route_pattern, job_type, sync_scope,
		       selected_fields, total_items, processed_items, success_items, failed_items,
		       status, COALESCE(initiated_by_name, 'System'), COALESCE(error_summary, ''),
		       created_at, started_at, finished_at
		FROM sync_jobs
		WHERE id = $1 AND merchant_id = $2`, jobID, sellerID,
	).Scan(
		&det.Job.ID, &det.Job.SourceChannel, &det.Job.DestinationChannel, &det.Job.RoutePattern,
		&det.Job.JobType, &det.Job.SyncScope, &fieldsRaw,
		&det.Job.TotalItems, &det.Job.ProcessedItems, &det.Job.SuccessItems, &det.Job.FailedItems,
		&det.Job.Status, &det.Job.InitiatedByName, &det.Job.ErrorSummary,
		&det.Job.CreatedAt, &det.Job.StartedAt, &det.Job.FinishedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return det, synchub.ErrJobNotFound
	}
	if err != nil {
		return det, err
	}
	det.Job.Status = canonicalJobStatus(det.Job.Status)
	_ = json.Unmarshal(fieldsRaw, &det.Job.SelectedFields)
	if det.Job.SelectedFields == nil {
		det.Job.SelectedFields = []string{}
	}
	det.Job.PendingItems = max(0, det.Job.TotalItems-det.Job.ProcessedItems)
	if det.Job.StartedAt != nil {
		end := time.Now()
		if det.Job.FinishedAt != nil {
			end = *det.Job.FinishedAt
		}
		det.Job.DurationMs = max(0, end.Sub(*det.Job.StartedAt).Milliseconds())
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id::text, COALESCE(product_id::text, ''), COALESCE(variant_id::text, ''),
		       internal_sku, COALESCE(external_sku, ''), COALESCE(product_name, internal_sku),
		       action_type, previous_qty, requested_qty, applied_qty,
		       status, COALESCE(error_code, ''), COALESCE(error_message, ''),
		       attempt_count, before_data, after_data, updated_at
		FROM sync_job_items
		WHERE job_id = $1 AND merchant_id = $2
		ORDER BY status = 'FAILED' DESC, internal_sku ASC
		LIMIT 500`, jobID, sellerID)
	if err != nil {
		return det, err
	}
	defer rows.Close()

	det.Items = []synchub.SyncJobItemDetail{}
	for rows.Next() {
		var it synchub.SyncJobItemDetail
		var bRaw, aRaw []byte
		if err := rows.Scan(
			&it.ID, &it.ProductID, &it.VariantID, &it.InternalSKU, &it.ExternalSKU, &it.ProductName,
			&it.ActionType, &it.PreviousQty, &it.RequestedQty, &it.AppliedQty,
			&it.Status, &it.ErrorCode, &it.ErrorMessage, &it.AttemptCount,
			&bRaw, &aRaw, &it.UpdatedAt,
		); err != nil {
			return det, err
		}
		it.BeforeData = map[string]any{}
		it.AfterData = map[string]any{}
		_ = json.Unmarshal(bRaw, &it.BeforeData)
		_ = json.Unmarshal(aRaw, &it.AfterData)
		det.Items = append(det.Items, it)
	}
	return det, nil
}

func (s *SyncHubStore) TransitionJobControl(ctx context.Context, sellerID, jobID, action, actorUserID string) (synchub.SyncJobSummary, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var curStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM sync_jobs WHERE id = $1 AND merchant_id = $2 FOR UPDATE`,
			jobID, sellerID).Scan(&curStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return synchub.ErrJobNotFound
			}
			return err
		}
		switch action {
		case "PAUSE":
			if curStatus != "PENDING" && curStatus != "PROCESSING" && curStatus != "RUNNING" {
				return synchub.ErrInvalidJobState
			}
			_, err := tx.Exec(ctx, `UPDATE sync_jobs SET status = 'PAUSED', paused_at = now(), locked_until = NULL, updated_at = now() WHERE id = $1`, jobID)
			return err
		case "RESUME":
			if curStatus != "PAUSED" {
				return synchub.ErrInvalidJobState
			}
			_, err := tx.Exec(ctx, `UPDATE sync_jobs SET status = 'PENDING', paused_at = NULL, next_attempt_at = now(), updated_at = now() WHERE id = $1`, jobID)
			return err
		case "CANCEL":
			if curStatus == "COMPLETED" || curStatus == "SUCCEEDED" || curStatus == "CANCELLED" {
				return synchub.ErrInvalidJobState
			}
			_, _ = tx.Exec(ctx, `UPDATE sync_job_items SET status = 'CANCELLED', updated_at = now() WHERE job_id = $1 AND status = 'PENDING'`, jobID)
			_, err := tx.Exec(ctx, `UPDATE sync_jobs SET status = 'CANCELLED', finished_at = now(), locked_until = NULL, updated_at = now() WHERE id = $1`, jobID)
			return err
		}
		return synchub.ErrInvalidJobState
	})
	if err != nil {
		return synchub.SyncJobSummary{}, err
	}
	det, err := s.GetSyncJobDetail(ctx, sellerID, jobID)
	return det.Job, err
}

func (s *SyncHubStore) RetryFailedJobItems(ctx context.Context, sellerID, jobID, _ string) (synchub.SyncJobSummary, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE sync_job_items
			SET status = 'PENDING', attempt_count = 0, error_code = NULL, error_message = NULL, next_retry_at = now(), updated_at = now()
			WHERE job_id = $1 AND merchant_id = $2 AND status IN ('FAILED', 'CONFLICT', 'CANCELLED')`,
			jobID, sellerID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return synchub.ErrInvalidJobState
		}
		_, _ = tx.Exec(ctx, `UPDATE sync_dead_letter_queue SET status = 'REQUEUED', updated_at = now() WHERE job_id = $1 AND merchant_id = $2 AND status = 'OPEN'`,
			jobID, sellerID)
		_, err = tx.Exec(ctx, `
			UPDATE sync_jobs
			SET status = 'PENDING',
			    processed_items = success_items,
			    failed_items = 0,
			    finished_at = NULL,
			    next_attempt_at = now(),
			    locked_until = NULL,
			    updated_at = now()
			WHERE id = $1 AND merchant_id = $2`, jobID, sellerID)
		return err
	})
	if err != nil {
		return synchub.SyncJobSummary{}, err
	}
	det, err := s.GetSyncJobDetail(ctx, sellerID, jobID)
	return det.Job, err
}

// HasActiveScheduledJob reports whether a scheduled job of the seller is still
// queued or running; the scheduler then skips its tick instead of stacking a
// new FULL job behind it (F-02).
func (s *SyncHubStore) HasActiveScheduledJob(ctx context.Context, sellerID string) (bool, error) {
	var active bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM sync_jobs
		    WHERE merchant_id = $1 AND trigger_type = 'SCHEDULED'
		      AND status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED'))`, sellerID).Scan(&active)
	return active, err
}

func (s *SyncHubStore) ClaimNextRunnableJob(ctx context.Context, leaseDuration time.Duration) (*synchub.WorkerJobClaim, error) {
	var claim *synchub.WorkerJobClaim
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var c synchub.WorkerJobClaim
		var fieldsRaw []byte
		err := tx.QueryRow(ctx, `
			SELECT id::text, merchant_id::text, job_type, route_pattern, COALESCE(sync_scope, 'FULL'),
			       source_channel, destination_channel, selected_fields, max_attempts, trigger_type,
			       COALESCE(seller_store_id::text, ''), COALESCE(source_account_id::text, ''),
			       COALESCE(dest_account_id::text, '')
			FROM sync_jobs sj
			WHERE sj.status IN ('PENDING', 'PROCESSING')
			  AND sj.job_type IN ('PRODUCT_SYNC', 'INVENTORY_SYNC')
			  AND (sj.next_attempt_at IS NULL OR sj.next_attempt_at <= now())
			  AND (sj.locked_until IS NULL OR sj.locked_until <= now())
			  AND (
			      EXISTS (
			          SELECT 1 FROM sync_job_items sji
			          WHERE sji.job_id = sj.id AND sji.status = 'PENDING'
			            AND (sji.next_retry_at IS NULL OR sji.next_retry_at <= now())
			      )
			      OR NOT EXISTS (
			          SELECT 1 FROM sync_job_items sji
			          WHERE sji.job_id = sj.id AND sji.status = 'PENDING'
			      )
			  )
			-- Order-driven (EVENT) and user (MANUAL/RETRY) jobs go before the
			-- periodic FULL push, so a stock change reaches the channels
			-- within one claim (max 200 items) of a long scheduled job (F-02).
			ORDER BY CASE sj.trigger_type WHEN 'EVENT' THEN 0 WHEN 'MANUAL' THEN 1 WHEN 'RETRY' THEN 1 ELSE 2 END,
			         sj.created_at ASC
			LIMIT 1
			FOR UPDATE SKIP LOCKED`,
		).Scan(
			&c.JobID, &c.SellerID, &c.JobType, &c.RoutePattern, &c.SyncScope,
			&c.SourceChannel, &c.DestinationChannel, &fieldsRaw, &c.MaxAttempts, &c.TriggerType,
			&c.StoreID, &c.SourceAccountID, &c.DestAccountID,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_ = json.Unmarshal(fieldsRaw, &c.SelectedFields)

		leaseUntil := time.Now().UTC().Add(leaseDuration)
		if _, err := tx.Exec(ctx, `
			UPDATE sync_jobs
			SET status = 'PROCESSING',
			    started_at = COALESCE(started_at, now()),
			    locked_until = $2,
			    updated_at = now()
			WHERE id = $1`, c.JobID, leaseUntil); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT id::text, COALESCE(product_id::text, ''), COALESCE(variant_id::text, ''),
			       internal_sku, COALESCE(external_sku, ''), warehouse_code, COALESCE(product_name, internal_sku),
			       action_type, requested_qty, attempt_count, before_data
			FROM sync_job_items
			WHERE job_id = $1
			  AND status = 'PENDING'
			  AND (next_retry_at IS NULL OR next_retry_at <= now())
			ORDER BY created_at ASC
			LIMIT 200`, c.JobID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var it synchub.WorkerClaimedItem
			var bRaw []byte
			if err := rows.Scan(
				&it.ItemID, &it.ProductID, &it.VariantID, &it.InternalSKU, &it.ExternalSKU,
				&it.Warehouse, &it.ProductName, &it.ActionType, &it.RequestedQty, &it.AttemptCount, &bRaw,
			); err != nil {
				return err
			}
			it.BeforeData = map[string]any{}
			_ = json.Unmarshal(bRaw, &it.BeforeData)
			c.Items = append(c.Items, it)
		}
		claim = &c
		return nil
	})
	return claim, err
}

func (s *SyncHubStore) GetJobRuntimeStatus(ctx context.Context, jobID string) (string, error) {
	var st string
	err := s.pool.QueryRow(ctx, `SELECT status FROM sync_jobs WHERE id = $1`, jobID).Scan(&st)
	return st, err
}

func (s *SyncHubStore) MarkJobItemResult(ctx context.Context, in synchub.JobItemUpdate) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		bJSON, _ := json.Marshal(in.BeforeData)
		aJSON, _ := json.Marshal(in.AfterData)

		var appliedQtyVal any
		if in.AppliedQty != nil {
			appliedQtyVal = *in.AppliedQty
		}

		if _, err := tx.Exec(ctx, `
			UPDATE sync_job_items
			SET status        = $3,
			    applied_qty   = COALESCE($4::integer, applied_qty),
			    error_code    = NULLIF($5, ''),
			    error_message = NULLIF($6, ''),
			    attempt_count = $7,
			    next_retry_at = $8,
			    before_data   = $9,
			    after_data    = $10,
			    updated_at    = now()
			WHERE id = $1 AND merchant_id = $2`,
			in.ItemID, in.SellerID, in.Status, appliedQtyVal,
			in.ErrorCode, in.ErrorMessage, in.AttemptCount, in.NextRetryAt, bJSON, aJSON,
		); err != nil {
			return err
		}

		if in.SendToDLQ {
			if _, err := tx.Exec(ctx, `
				INSERT INTO sync_dead_letter_queue
				    (id, merchant_id, job_id, item_id, channel_code, internal_sku, external_sku, payload, last_error, attempts, status)
				VALUES (uuid_generate_v7(), $1, $2, $3, $4, LEFT($5, 95), LEFT($6, 115), $7, $8, $9, 'OPEN')`,
				in.SellerID, in.JobID, in.ItemID, in.ChannelCode, in.InternalSKU, in.ExternalSKU,
				bJSON, COALESCEEmpty(in.ErrorMessage, "Failed item"), in.AttemptCount,
			); err != nil {
				return err
			}
		}

		if in.NextRetryAt != nil {
			if _, err := tx.Exec(ctx, `
				UPDATE sync_jobs
				SET next_attempt_at = $2,
				    error_summary   = COALESCE(NULLIF($3, ''), error_summary),
				    updated_at      = now()
				WHERE id = $1`, in.JobID, *in.NextRetryAt, in.ErrorMessage); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE sync_jobs
				SET processed_items = (SELECT count(*) FROM sync_job_items WHERE job_id = $1 AND status IN ('SUCCEEDED', 'FAILED', 'CONFLICT', 'SKIPPED')),
				    success_items   = (SELECT count(*) FROM sync_job_items WHERE job_id = $1 AND status = 'SUCCEEDED'),
				    failed_items    = (SELECT count(*) FROM sync_job_items WHERE job_id = $1 AND status IN ('FAILED', 'CONFLICT')),
				    error_summary   = CASE WHEN $2 <> '' THEN $2 ELSE error_summary END,
				    updated_at      = now()
				WHERE id = $1`, in.JobID, in.ErrorMessage); err != nil {
				return err
			}
		}

		retrySt := "NONE"
		if in.NextRetryAt != nil {
			retrySt = "SCHEDULED"
		} else if in.SendToDLQ {
			retrySt = "EXHAUSTED"
		} else if in.Status == "SUCCEEDED" && in.AttemptCount > 1 {
			retrySt = "SUCCEEDED"
		}
		resLabel := "SUCCEEDED"
		if in.Status != "SUCCEEDED" {
			resLabel = "FAILED"
		}
		_, _ = tx.Exec(ctx, `SAVEPOINT sp_sync_log`)
		if _, logErr := tx.Exec(ctx, `
			INSERT INTO sync_logs
			    (id, merchant_id, job_id, operation_id, correlation_id, provider_code, internal_sku, external_sku,
			     operation_type, direction, requested_qty, result, error_code, retry_status, level, message,
			     before_snapshot, after_snapshot, occurred_at)
			SELECT uuid_generate_v7(), $1, $2, $2, correlation_id, LEFT($3, 45), LEFT($4, 95), LEFT($5, 95),
			       job_type, direction, $12::integer, $6, NULLIF(LEFT($7, 95), ''), $8,
			       CASE WHEN $6 = 'SUCCEEDED' THEN 'INFO' ELSE 'ERROR' END,
			       COALESCE(NULLIF($9, ''), 'Synchronized via PROVIO Central Hub'),
			       $10, $11, now()
			FROM sync_jobs WHERE id = $2`,
			in.SellerID, in.JobID, in.ChannelCode, in.InternalSKU, in.ExternalSKU,
			resLabel, in.ErrorCode, retrySt, in.ErrorMessage, bJSON, aJSON, appliedQtyVal,
		); logErr != nil {
			_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_sync_log`)
		}
		return nil
	})
}

func COALESCEEmpty(val, fallback string) string {
	if strings.TrimSpace(val) == "" {
		return fallback
	}
	return val
}

func (s *SyncHubStore) FinalizeJob(ctx context.Context, sellerID, jobID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var curStatus string
		var pendingCnt, succCnt, failCnt int
		if err := tx.QueryRow(ctx, `
			SELECT status,
			       (SELECT count(*) FROM sync_job_items WHERE job_id = $1 AND status = 'PENDING'),
			       (SELECT count(*) FROM sync_job_items WHERE job_id = $1 AND status = 'SUCCEEDED'),
			       (SELECT count(*) FROM sync_job_items WHERE job_id = $1 AND status IN ('FAILED', 'CONFLICT'))
			FROM sync_jobs WHERE id = $1 AND merchant_id = $2 FOR UPDATE`,
			jobID, sellerID).Scan(&curStatus, &pendingCnt, &succCnt, &failCnt); err != nil {
			return err
		}
		if curStatus == "PAUSED" || curStatus == "CANCELLED" {
			return nil
		}
		if pendingCnt > 0 {
			_, err := tx.Exec(ctx, `
				UPDATE sync_jobs
				SET status          = 'PENDING',
				    processed_items = $2,
				    success_items   = $3,
				    failed_items    = $4,
				    next_attempt_at = GREATEST(
				        now() + interval '2 seconds',
				        COALESCE((SELECT MIN(next_retry_at) FROM sync_job_items WHERE job_id = $1 AND status = 'PENDING'), now() + interval '2 seconds')
				    ),
				    locked_until    = NULL,
				    updated_at      = now()
				WHERE id = $1`, jobID, succCnt+failCnt, succCnt, failCnt)
			return err
		}

		finalStatus := "COMPLETED"
		if failCnt > 0 && succCnt > 0 {
			finalStatus = "COMPLETED_WITH_ERRORS"
		} else if failCnt > 0 && succCnt == 0 {
			finalStatus = "FAILED"
		}
		_, err := tx.Exec(ctx, `
			UPDATE sync_jobs
			SET status          = $2::text,
			    processed_items = $3,
			    success_items   = $4,
			    failed_items    = $5,
			    error_summary   = CASE WHEN $2::text = 'COMPLETED' THEN NULL ELSE error_summary END,
			    locked_until    = NULL,
			    finished_at     = now(),
			    updated_at      = now()
			WHERE id = $1`, jobID, finalStatus, succCnt+failCnt, succCnt, failCnt)
		if err != nil {
			return err
		}
		// Bounded retention compaction: strip heavy JSONB snapshots from terminal queue items >7 days old (audit history lives in sync_logs).
		_, _ = tx.Exec(ctx, `
			UPDATE sync_job_items
			SET before_data = '{}'::jsonb,
			    after_data  = '{}'::jsonb
			WHERE id IN (
				SELECT id FROM sync_job_items
				WHERE merchant_id = $1
				  AND status IN ('SUCCEEDED', 'SKIPPED', 'CANCELLED')
				  AND updated_at < now() - interval '7 days'
				  AND (before_data <> '{}'::jsonb OR after_data <> '{}'::jsonb)
				LIMIT 500
			)`, sellerID)
		return nil
	})
}
