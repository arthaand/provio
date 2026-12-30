package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/domain/allocation"
	"PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/ports/providers"
	"PROVIO/api/internal/ports/repositories"
)

const (
	jobTypeStockPush = "STOCK_PUSH"
	defaultWarehouse = "DEFAULT"
	maxSummaryLen    = 500
)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// SyncStore implements repositories.SyncRepository and repositories.OutboxRepository.
type SyncStore struct {
	pool *pgxpool.Pool
	// eventTypes limits ClaimPending to these outbox event types (nil = all),
	// so each relay stream (stock pushes, order events) owns its events.
	eventTypes []string
}

// WithEventTypes returns a copy whose ClaimPending only claims these types.
func (s *SyncStore) WithEventTypes(types ...string) *SyncStore {
	cp := *s
	cp.eventTypes = append([]string(nil), types...)
	return &cp
}

func (s *SyncStore) eventTypesOrEmpty() []string {
	if s.eventTypes == nil {
		return []string{}
	}
	return s.eventTypes
}

func NewSyncStore(pool *pgxpool.Pool) *SyncStore {
	return &SyncStore{pool: pool}
}

func skuLockKey(merchantID, sku, warehouse string) string {
	return "stock_push|" + merchantID + "|" + sku + "|" + warehouse
}

// ---------------------------------------------------------------------------
// Enqueue
// ---------------------------------------------------------------------------

func (s *SyncStore) EnqueueStockPush(ctx context.Context, merchantID, sku, warehouse, trigger string,
	plan func(repositories.PushPlanInput) (int64, error)) (repositories.EnqueueResult, error) {
	var out repositories.EnqueueResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One enqueue at a time per SKU and warehouse.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
			skuLockKey(merchantID, sku, warehouse)); err != nil {
			return fmt.Errorf("lock sku: %w", err)
		}

		var storeID, providerCode, externalSKU string
		err := tx.QueryRow(ctx, `
			SELECT ip.integration_store_id::text, p.code, COALESCE(esm.external_sku, '')
			FROM external_sku_mappings esm
			JOIN external_variant_mappings ev ON ev.id = esm.variant_mapping_id AND ev.merchant_id = esm.merchant_id
			JOIN external_product_mappings ip ON ip.id = ev.product_mapping_id AND ip.merchant_id = esm.merchant_id
			JOIN integration_stores ist ON ist.id = ip.integration_store_id AND ist.merchant_id = esm.merchant_id
			JOIN integration_providers p ON p.id = ist.provider_id
			WHERE esm.merchant_id = $1 AND esm.internal_sku = $2
			  AND esm.status = 'ACTIVE' AND ev.status = 'ACTIVE' AND ip.status = 'ACTIVE'`,
			merchantID, sku,
		).Scan(&storeID, &providerCode, &externalSKU)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: sku is not mapped to a Shopee variation", repositories.ErrPrecondition)
		}
		if err != nil {
			return fmt.Errorf("query mapping: %w", err)
		}
		if providerCode != "SHOPEE" {
			return fmt.Errorf("%w: only Shopee stock push is supported", repositories.ErrPrecondition)
		}

		var channelID string
		err = tx.QueryRow(ctx, `
			SELECT id::text FROM inventory_channels
			WHERE merchant_id = $1 AND integration_store_id = $2 AND status = 'ACTIVE'`,
			merchantID, storeID,
		).Scan(&channelID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: no allocation is configured for the Shopee store", repositories.ErrPrecondition)
		}
		if err != nil {
			return fmt.Errorf("query channel: %w", err)
		}

		in := repositories.PushPlanInput{StoreID: storeID}
		err = tx.QueryRow(ctx, `
			SELECT physical_qty, reserved_qty, safety_stock, version
			FROM inventory_snapshots
			WHERE merchant_id = $1 AND internal_sku = $2 AND warehouse_code = $3
			FOR SHARE`,
			merchantID, sku, warehouse,
		).Scan(&in.Snapshot.Physical, &in.Snapshot.Reserved, &in.Snapshot.SafetyStock, &in.SnapshotVersion)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: no stock snapshot for this sku", repositories.ErrPrecondition)
		}
		if err != nil {
			return fmt.Errorf("query snapshot: %w", err)
		}
		if in.Rules, err = loadAllocationRules(ctx, tx, merchantID, sku, warehouse); err != nil {
			return err
		}

		qty, err := plan(in)
		if err != nil {
			return err
		}

		key := synchronization.StockPushIdempotencyKey(storeID, sku, warehouse, qty, in.SnapshotVersion)
		var existingID string
		err = tx.QueryRow(ctx, `SELECT id::text FROM sync_jobs WHERE merchant_id = $1 AND idempotency_key = $2`,
			merchantID, key).Scan(&existingID)
		if err == nil {
			out = repositories.EnqueueResult{JobID: existingID, StoreID: storeID, RequestedQty: qty, Created: false}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("query idempotency key: %w", err)
		}

		// A newer intended state replaces older pending pushes of the same SKU.
		if _, err := tx.Exec(ctx, `
			WITH cancelled AS (
				UPDATE sync_jobs j
				SET status = 'CANCELLED', finished_at = now(), updated_at = now()
				FROM sync_job_items i
				WHERE i.job_id = j.id AND i.merchant_id = j.merchant_id
				  AND j.merchant_id = $1 AND j.channel_id = $2 AND j.job_type = 'STOCK_PUSH'
				  AND j.status = 'PENDING'
				  AND i.internal_sku = $3 AND i.warehouse_code = $4
				RETURNING j.id)
			UPDATE sync_job_items SET status = 'SKIPPED', updated_at = now()
			WHERE job_id IN (SELECT id FROM cancelled)`,
			merchantID, channelID, sku, warehouse); err != nil {
			return fmt.Errorf("cancel superseded jobs: %w", err)
		}

		var previous *int
		err = tx.QueryRow(ctx, `
			SELECT last_confirmed_qty FROM inventory_sync_states
			WHERE channel_id = $1 AND internal_sku = $2 AND warehouse_code = $3`,
			channelID, sku, warehouse).Scan(&previous)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("query sync state: %w", err)
		}

		jobID, corrID, itemID, stateID, eventID, err := newUUIDs5()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO sync_jobs
			    (id, merchant_id, channel_id, provider_code, job_type, direction, trigger_type, status,
			     idempotency_key, correlation_id, next_attempt_at)
			VALUES ($1, $2, $3, 'SHOPEE', 'STOCK_PUSH', 'OUTBOUND', $4, 'PENDING', $5, $6, now())`,
			jobID, merchantID, channelID, trigger, key, corrID); err != nil {
			return fmt.Errorf("insert job: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO sync_job_items
			    (id, merchant_id, job_id, internal_sku, external_sku, warehouse_code, previous_qty, requested_qty)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8)`,
			itemID, merchantID, jobID, sku, externalSKU, warehouse, previous, qty); err != nil {
			return fmt.Errorf("insert job item: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_sync_states
			    (id, merchant_id, channel_id, internal_sku, warehouse_code, last_requested_qty, status)
			VALUES ($1, $2, $3, $4, $5, $6, 'PENDING')
			ON CONFLICT (channel_id, internal_sku, warehouse_code) DO UPDATE SET
			    last_requested_qty = EXCLUDED.last_requested_qty,
			    status             = 'PENDING',
			    version            = inventory_sync_states.version + 1,
			    updated_at         = now()`,
			stateID, merchantID, channelID, sku, warehouse, qty); err != nil {
			return fmt.Errorf("upsert sync state: %w", err)
		}
		if err := insertOutbox(ctx, tx, synchronization.Event{
			ID: eventID, Type: synchronization.EventInventorySyncRequested, Version: synchronization.EventVersion1,
			MerchantID: merchantID, AggregateType: synchronization.AggregateSyncJob, AggregateID: jobID,
			CorrelationID: corrID, OccurredAt: time.Now().UTC(),
			Payload: map[string]any{
				"job_id": jobID, "sku": sku, "warehouse": warehouse, "store_id": storeID,
				"requested_qty": qty, "trigger": trigger,
			},
		}); err != nil {
			return err
		}

		out = repositories.EnqueueResult{JobID: jobID, StoreID: storeID, RequestedQty: qty, Created: true}
		return nil
	})
	if err != nil {
		return repositories.EnqueueResult{}, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Claim
// ---------------------------------------------------------------------------

func (s *SyncStore) ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]repositories.ClaimedJob, error) {
	var claimed []repositories.ClaimedJob
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// 1. Older jobs superseded by a newer job for the same channel, SKU and
		//    warehouse are cancelled; pushing them would write stale stock.
		if _, err := tx.Exec(ctx, `
			WITH superseded AS (
				UPDATE sync_jobs j
				SET status = 'CANCELLED', finished_at = $1, locked_until = NULL, updated_at = now()
				FROM sync_job_items i
				WHERE i.job_id = j.id AND i.merchant_id = j.merchant_id AND j.job_type = 'STOCK_PUSH'
				  AND (j.status = 'PENDING' OR (j.status = 'RUNNING' AND j.locked_until < $1))
				  AND EXISTS (
				      SELECT 1 FROM sync_jobs r
				      JOIN sync_job_items ri ON ri.job_id = r.id AND ri.merchant_id = r.merchant_id
				      WHERE r.merchant_id = j.merchant_id AND r.channel_id = j.channel_id
				        AND r.job_type = 'STOCK_PUSH' AND r.status <> 'CANCELLED'
				        AND ri.internal_sku = i.internal_sku AND ri.warehouse_code = i.warehouse_code
				        AND (r.created_at, r.id) > (j.created_at, j.id))
				RETURNING j.id)
			UPDATE sync_job_items SET status = 'SKIPPED', updated_at = now()
			WHERE job_id IN (SELECT id FROM superseded)`, now); err != nil {
			return fmt.Errorf("cancel superseded jobs: %w", err)
		}

		// 2. Jobs whose worker died after the last allowed attempt end as FAILED.
		if _, err := tx.Exec(ctx, `
			UPDATE sync_jobs SET status = 'FAILED', finished_at = $1, locked_until = NULL, updated_at = now()
			WHERE job_type = 'STOCK_PUSH' AND status = 'RUNNING' AND locked_until < $1
			  AND attempt_count >= max_attempts`, now); err != nil {
			return fmt.Errorf("fail exhausted jobs: %w", err)
		}

		// 3. Lease due jobs. A job waits while another job for the same channel,
		//    SKU and warehouse holds a valid lease, so pushes never overlap.
		rows, err := tx.Query(ctx, `
			WITH due AS (
				SELECT j.id
				FROM sync_jobs j
				JOIN sync_job_items i ON i.job_id = j.id AND i.merchant_id = j.merchant_id
				WHERE j.job_type = 'STOCK_PUSH' AND j.attempt_count < j.max_attempts
				  AND ((j.status = 'PENDING' AND (j.next_attempt_at IS NULL OR j.next_attempt_at <= $1))
				       OR (j.status = 'RUNNING' AND j.locked_until < $1))
				  AND NOT EXISTS (
				      SELECT 1 FROM sync_jobs r
				      JOIN sync_job_items ri ON ri.job_id = r.id AND ri.merchant_id = r.merchant_id
				      WHERE r.merchant_id = j.merchant_id AND r.channel_id = j.channel_id AND r.id <> j.id
				        AND ri.internal_sku = i.internal_sku AND ri.warehouse_code = i.warehouse_code
				        AND r.status = 'RUNNING' AND r.locked_until >= $1)
				ORDER BY j.next_attempt_at NULLS FIRST, j.created_at
				LIMIT $3
				FOR UPDATE OF j SKIP LOCKED)
			UPDATE sync_jobs j
			SET status = 'RUNNING', locked_until = $2, attempt_count = j.attempt_count + 1, updated_at = now()
			FROM due
			WHERE j.id = due.id
			RETURNING j.id::text, j.merchant_id::text, j.correlation_id::text,
			          COALESCE(j.channel_id::text, ''), j.attempt_count, j.max_attempts`,
			now, now.Add(lease), limit)
		if err != nil {
			return fmt.Errorf("claim jobs: %w", err)
		}
		for rows.Next() {
			var j repositories.ClaimedJob
			if err := rows.Scan(&j.JobID, &j.MerchantID, &j.CorrelationID, &j.ChannelID, &j.AttemptNo, &j.MaxAttempts); err != nil {
				rows.Close()
				return fmt.Errorf("scan claimed job: %w", err)
			}
			claimed = append(claimed, j)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("iterate claimed jobs: %w", err)
		}

		for i := range claimed {
			if err := loadPushTarget(ctx, tx, &claimed[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

// loadPushTarget reads the job item and resolves the current Shopee mapping.
// If the mapping or channel changed since enqueue, TargetErr is set instead of
// pushing to a variation the merchant no longer intends.
func loadPushTarget(ctx context.Context, q querier, j *repositories.ClaimedJob) error {
	err := q.QueryRow(ctx, `
		SELECT id::text, internal_sku, COALESCE(external_sku, ''), warehouse_code, previous_qty, requested_qty
		FROM sync_job_items WHERE job_id = $1 AND merchant_id = $2`,
		j.JobID, j.MerchantID,
	).Scan(&j.ItemID, &j.SKU, &j.ExternalSKU, &j.Warehouse, &j.PreviousQty, &j.RequestedQty)
	if err != nil {
		return fmt.Errorf("load job item: %w", err)
	}

	t := providers.StockPushTarget{Quantity: j.RequestedQty}
	err = q.QueryRow(ctx, `
		SELECT ip.integration_store_id::text, ist.external_store_id, ip.external_item_id, ev.external_model_id
		FROM external_sku_mappings esm
		JOIN external_variant_mappings ev ON ev.id = esm.variant_mapping_id AND ev.merchant_id = esm.merchant_id
		JOIN external_product_mappings ip ON ip.id = ev.product_mapping_id AND ip.merchant_id = esm.merchant_id
		JOIN integration_stores ist ON ist.id = ip.integration_store_id AND ist.merchant_id = esm.merchant_id
		JOIN inventory_channels c ON c.integration_store_id = ip.integration_store_id AND c.merchant_id = esm.merchant_id
		WHERE esm.merchant_id = $1 AND esm.internal_sku = $2 AND c.id = $3
		  AND esm.status = 'ACTIVE' AND ev.status = 'ACTIVE' AND ip.status = 'ACTIVE'`,
		j.MerchantID, j.SKU, j.ChannelID,
	).Scan(&t.StoreID, &t.ExternalStoreID, &t.ItemID, &t.ModelID)
	if errors.Is(err, pgx.ErrNoRows) {
		j.TargetErr = errors.New("the sku mapping or channel changed after the job was created")
		return nil
	}
	if err != nil {
		return fmt.Errorf("resolve push target: %w", err)
	}
	if j.Warehouse != defaultWarehouse {
		t.LocationID = j.Warehouse
	}
	j.Target = t
	return nil
}

// ---------------------------------------------------------------------------
// Complete
// ---------------------------------------------------------------------------

func (s *SyncStore) CompleteAttempt(ctx context.Context, rec repositories.AttemptRecord) error {
	j, d := rec.Job, rec.Decision
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var finished any
		if d.Final {
			finished = rec.FinishedAt
		}
		// Only the worker that holds this attempt may record it.
		tag, err := tx.Exec(ctx, `
			UPDATE sync_jobs
			SET status = $3, next_attempt_at = $4, locked_until = NULL, finished_at = $5, updated_at = now()
			WHERE id = $1 AND merchant_id = $2 AND status = 'RUNNING' AND attempt_count = $6`,
			j.JobID, j.MerchantID, d.JobStatus, d.NextAttemptAt, finished, j.AttemptNo)
		if err != nil {
			return fmt.Errorf("update job: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return repositories.ErrLeaseLost
		}

		var code, summary *string
		if d.Failure != nil {
			c, m := truncate(d.Failure.Code, 100), truncate(d.Failure.Message, maxSummaryLen)
			code, summary = &c, &m
		}
		ids, err := newUUIDList(4)
		if err != nil {
			return err
		}
		attemptID, logID, stateID, conflictID := ids[0], ids[1], ids[2], ids[3]

		if _, err := tx.Exec(ctx, `
			INSERT INTO sync_attempts
			    (id, merchant_id, job_id, item_id, attempt_no, started_at, finished_at, outcome, error_code, error_summary)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			attemptID, j.MerchantID, j.JobID, j.ItemID, j.AttemptNo, rec.StartedAt, rec.FinishedAt,
			d.AttemptResult, code, summary); err != nil {
			return fmt.Errorf("insert attempt: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE sync_job_items SET status = $3, applied_qty = $4, error_code = $5, updated_at = now()
			WHERE id = $1 AND merchant_id = $2`,
			j.ItemID, j.MerchantID, d.ItemStatus, rec.ConfirmedQty, code); err != nil {
			return fmt.Errorf("update job item: %w", err)
		}

		var storeID any
		if j.Target.StoreID != "" {
			storeID = j.Target.StoreID
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO sync_logs
			    (id, merchant_id, operation_id, correlation_id, provider_code, integration_store_id,
			     internal_sku, external_sku, operation_type, direction, previous_qty, requested_qty,
			     result, error_code, retry_status, occurred_at)
			VALUES ($1, $2, $3, $4, 'SHOPEE', $5, $6, NULLIF($7, ''), 'STOCK_PUSH', 'OUTBOUND', $8, $9, $10, $11, $12, $13)`,
			logID, j.MerchantID, j.JobID, j.CorrelationID, storeID, j.SKU, j.ExternalSKU,
			j.PreviousQty, j.RequestedQty, d.LogResult, code, d.RetryStatus, rec.FinishedAt); err != nil {
			return fmt.Errorf("insert sync log: %w", err)
		}

		var syncedAt any
		if d.JobStatus == synchronization.JobSucceeded {
			syncedAt = rec.FinishedAt
		}
		if j.ChannelID != "" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO inventory_sync_states
				    (id, merchant_id, channel_id, internal_sku, warehouse_code,
				     last_requested_qty, last_confirmed_qty, status, last_synced_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (channel_id, internal_sku, warehouse_code) DO UPDATE SET
				    last_requested_qty = EXCLUDED.last_requested_qty,
				    last_confirmed_qty = COALESCE(EXCLUDED.last_confirmed_qty, inventory_sync_states.last_confirmed_qty),
				    status             = EXCLUDED.status,
				    last_synced_at     = COALESCE(EXCLUDED.last_synced_at, inventory_sync_states.last_synced_at),
				    version            = inventory_sync_states.version + 1,
				    updated_at         = now()`,
				stateID, j.MerchantID, j.ChannelID, j.SKU, j.Warehouse,
				j.RequestedQty, rec.ConfirmedQty, d.StateStatus, syncedAt); err != nil {
				return fmt.Errorf("upsert sync state: %w", err)
			}
		}

		if syncedAt != nil && j.Target.StoreID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE integration_stores SET last_synced_at = $3, updated_at = now()
				WHERE id = $1 AND merchant_id = $2`,
				j.Target.StoreID, j.MerchantID, syncedAt); err != nil {
				return fmt.Errorf("update store sync time: %w", err)
			}
		}

		if d.Conflict && d.Failure != nil {
			detail, _ := json.Marshal(map[string]any{
				"sku": j.SKU, "warehouse": j.Warehouse, "requested_qty": j.RequestedQty,
				"error_code": d.Failure.Code, "message": truncate(d.Failure.Message, maxSummaryLen),
				"request_id": d.Failure.RequestID,
			})
			if _, err := tx.Exec(ctx, `
				INSERT INTO sync_conflicts (id, merchant_id, job_id, item_id, conflict_type, detail)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				conflictID, j.MerchantID, j.JobID, j.ItemID, truncate(d.Failure.Code, 50), detail); err != nil {
				return fmt.Errorf("insert conflict: %w", err)
			}
		}

		if rec.Event.Type != "" {
			if err := insertOutbox(ctx, tx, rec.Event); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Queries and manual retry
// ---------------------------------------------------------------------------

const jobViewSelect = `
	SELECT j.id::text, j.status, j.provider_code, j.job_type, j.direction, j.trigger_type,
	       j.correlation_id::text, j.attempt_count, j.max_attempts, j.next_attempt_at,
	       j.created_at, j.updated_at, j.finished_at,
	       i.internal_sku, i.warehouse_code, COALESCE(c.integration_store_id::text, ''),
	       i.previous_qty, i.requested_qty, i.applied_qty, i.status, COALESCE(i.error_code, '')
	FROM sync_jobs j
	JOIN sync_job_items i ON i.job_id = j.id AND i.merchant_id = j.merchant_id
	LEFT JOIN inventory_channels c ON c.id = j.channel_id AND c.merchant_id = j.merchant_id`

func scanJobView(row pgx.Row) (repositories.SyncJobView, error) {
	var v repositories.SyncJobView
	err := row.Scan(&v.ID, &v.Status, &v.ProviderCode, &v.JobType, &v.Direction, &v.Trigger,
		&v.CorrelationID, &v.AttemptCount, &v.MaxAttempts, &v.NextAttemptAt,
		&v.CreatedAt, &v.UpdatedAt, &v.FinishedAt,
		&v.SKU, &v.Warehouse, &v.StoreID, &v.PreviousQty, &v.RequestedQty, &v.AppliedQty, &v.ItemStatus, &v.ErrorCode)
	return v, err
}

func (s *SyncStore) ListJobs(ctx context.Context, merchantID string, f repositories.JobFilter) ([]repositories.SyncJobView, error) {
	rows, err := s.pool.Query(ctx, jobViewSelect+`
		WHERE j.merchant_id = $1 AND ($2 = '' OR j.status = $2) AND ($3 = '' OR i.internal_sku = $3)
		ORDER BY j.created_at DESC, j.id DESC
		LIMIT $4`,
		merchantID, f.Status, f.SKU, f.Limit)
	if err != nil {
		return nil, fmt.Errorf("query jobs: %w", err)
	}
	defer rows.Close()
	out := []repositories.SyncJobView{}
	for rows.Next() {
		v, err := scanJobView(rows)
		if err != nil {
			return nil, fmt.Errorf("scan job: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *SyncStore) GetJob(ctx context.Context, merchantID, jobID string) (repositories.SyncJobView, []repositories.SyncAttemptView, error) {
	v, err := scanJobView(s.pool.QueryRow(ctx, jobViewSelect+` WHERE j.merchant_id = $1 AND j.id = $2`, merchantID, jobID))
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.SyncJobView{}, nil, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.SyncJobView{}, nil, fmt.Errorf("query job: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT attempt_no, outcome, COALESCE(error_code, ''), COALESCE(error_summary, ''), started_at, finished_at
		FROM sync_attempts WHERE merchant_id = $1 AND job_id = $2
		ORDER BY attempt_no`, merchantID, jobID)
	if err != nil {
		return repositories.SyncJobView{}, nil, fmt.Errorf("query attempts: %w", err)
	}
	defer rows.Close()
	attempts := []repositories.SyncAttemptView{}
	for rows.Next() {
		var a repositories.SyncAttemptView
		if err := rows.Scan(&a.AttemptNo, &a.Outcome, &a.ErrorCode, &a.ErrorSummary, &a.StartedAt, &a.FinishedAt); err != nil {
			return repositories.SyncJobView{}, nil, fmt.Errorf("scan attempt: %w", err)
		}
		attempts = append(attempts, a)
	}
	return v, attempts, rows.Err()
}

// RetryJob re-queues a FAILED job after review. It refuses when a newer job for
// the same SKU exists, because retrying the old one would push stale stock.
func (s *SyncStore) RetryJob(ctx context.Context, merchantID, jobID string, now time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			status, channelID, sku, warehouse string
			createdAt                         time.Time
		)
		err := tx.QueryRow(ctx, `
			SELECT j.status, COALESCE(j.channel_id::text, ''), i.internal_sku, i.warehouse_code, j.created_at
			FROM sync_jobs j JOIN sync_job_items i ON i.job_id = j.id AND i.merchant_id = j.merchant_id
			WHERE j.id = $1 AND j.merchant_id = $2
			FOR UPDATE OF j`, jobID, merchantID,
		).Scan(&status, &channelID, &sku, &warehouse, &createdAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load job: %w", err)
		}
		if status != synchronization.JobFailed {
			return fmt.Errorf("%w: only failed jobs can be retried (status %s)", repositories.ErrPrecondition, status)
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
			skuLockKey(merchantID, sku, warehouse)); err != nil {
			return fmt.Errorf("lock sku: %w", err)
		}
		var newer bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM sync_jobs r JOIN sync_job_items ri ON ri.job_id = r.id AND ri.merchant_id = r.merchant_id
				WHERE r.merchant_id = $1 AND r.channel_id = $2 AND ri.internal_sku = $3 AND ri.warehouse_code = $4
				  AND r.status <> 'CANCELLED' AND (r.created_at, r.id) > ($5, $6::uuid))`,
			merchantID, channelID, sku, warehouse, createdAt, jobID).Scan(&newer); err != nil {
			return fmt.Errorf("check newer jobs: %w", err)
		}
		if newer {
			return fmt.Errorf("%w: a newer sync job exists for this sku; request a new push instead", repositories.ErrPrecondition)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE sync_jobs
			SET status = 'PENDING', trigger_type = 'RETRY', next_attempt_at = $3, finished_at = NULL,
			    max_attempts = attempt_count + 3, updated_at = now()
			WHERE id = $1 AND merchant_id = $2`, jobID, merchantID, now); err != nil {
			return fmt.Errorf("requeue job: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE sync_job_items SET status = 'PENDING', error_code = NULL, updated_at = now()
			WHERE job_id = $1 AND merchant_id = $2`, jobID, merchantID); err != nil {
			return fmt.Errorf("requeue job item: %w", err)
		}
		if channelID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE inventory_sync_states SET status = 'PENDING', version = version + 1, updated_at = now()
				WHERE channel_id = $1 AND internal_sku = $2 AND warehouse_code = $3`,
				channelID, sku, warehouse); err != nil {
				return fmt.Errorf("update sync state: %w", err)
			}
		}
		return nil
	})
}

func (s *SyncStore) ListLogs(ctx context.Context, merchantID string, f repositories.LogFilter) ([]repositories.SyncLogView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, operation_id::text, correlation_id::text, provider_code,
		       COALESCE(integration_store_id::text, ''), COALESCE(internal_sku, ''), COALESCE(external_sku, ''),
		       operation_type, direction, previous_qty, requested_qty, result, COALESCE(error_code, ''),
		       retry_status, occurred_at
		FROM sync_logs
		WHERE merchant_id = $1
		  AND ($2 = '' OR internal_sku = $2)
		  AND ($3 = '' OR result = $3)
		  AND ($4::timestamptz IS NULL OR occurred_at < $4)
		ORDER BY occurred_at DESC, id DESC
		LIMIT $5`,
		merchantID, f.SKU, f.Result, f.Before, f.Limit)
	if err != nil {
		return nil, fmt.Errorf("query sync logs: %w", err)
	}
	defer rows.Close()
	out := []repositories.SyncLogView{}
	for rows.Next() {
		var l repositories.SyncLogView
		if err := rows.Scan(&l.ID, &l.OperationID, &l.CorrelationID, &l.ProviderCode, &l.StoreID, &l.SKU,
			&l.ExternalSKU, &l.OperationType, &l.Direction, &l.PreviousQty, &l.RequestedQty, &l.Result,
			&l.ErrorCode, &l.RetryStatus, &l.OccurredAt); err != nil {
			return nil, fmt.Errorf("scan sync log: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Outbox
// ---------------------------------------------------------------------------

func insertOutbox(ctx context.Context, q querier, e synchronization.Event) error {
	payload, err := json.Marshal(e.Payload)
	if err != nil {
		return fmt.Errorf("encode event payload: %w", err)
	}
	var merchant any
	if e.MerchantID != "" {
		merchant = e.MerchantID
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO outbox_events
		    (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
		     correlation_id, payload, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.ID, merchant, e.AggregateType, e.AggregateID, e.Type, e.Version,
		e.CorrelationID, payload, e.OccurredAt); err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

// ClaimPending leases due events by moving next_attempt_at forward, so other
// relays skip them until the lease ends.
func (s *SyncStore) ClaimPending(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]repositories.OutboxMessage, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE outbox_events o
		SET attempts = o.attempts + 1, next_attempt_at = $2
		FROM (SELECT id FROM outbox_events
		      WHERE status = 'PENDING' AND next_attempt_at <= $1
		        AND (cardinality($4::text[]) = 0 OR event_type = ANY($4::text[]))
		      ORDER BY occurred_at, id
		      LIMIT $3
		      FOR UPDATE SKIP LOCKED) due
		WHERE o.id = due.id
		RETURNING o.id::text, COALESCE(o.merchant_id::text, ''), o.aggregate_type, o.aggregate_id::text,
		          o.event_type, o.event_version, o.correlation_id::text, o.payload, o.occurred_at, o.attempts`,
		now, now.Add(lease), limit, s.eventTypesOrEmpty())
	if err != nil {
		return nil, fmt.Errorf("claim outbox: %w", err)
	}
	defer rows.Close()
	var out []repositories.OutboxMessage
	for rows.Next() {
		var (
			m   repositories.OutboxMessage
			raw []byte
		)
		e := &m.Event
		if err := rows.Scan(&e.ID, &e.MerchantID, &e.AggregateType, &e.AggregateID, &e.Type, &e.Version,
			&e.CorrelationID, &raw, &e.OccurredAt, &m.Attempts); err != nil {
			return nil, fmt.Errorf("scan outbox: %w", err)
		}
		if err := json.Unmarshal(raw, &e.Payload); err != nil {
			return nil, fmt.Errorf("decode outbox payload: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *SyncStore) MarkPublished(ctx context.Context, id string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE outbox_events SET status = 'PUBLISHED', published_at = $2 WHERE id = $1`, id, at)
	if err != nil {
		return fmt.Errorf("mark published: %w", err)
	}
	return nil
}

func (s *SyncStore) MarkFailed(ctx context.Context, id string, nextAttempt time.Time, dead bool) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE outbox_events
		SET status = CASE WHEN $3 THEN 'DEAD' ELSE 'PENDING' END, next_attempt_at = $2
		WHERE id = $1`, id, nextAttempt, dead)
	if err != nil {
		return fmt.Errorf("mark failed: %w", err)
	}
	return nil
}

// DrainStaleBalanceEvents collapses InventoryBalanceChanged events still
// pending after `before` into one push per merchant (the push reads current
// stock, so the individual events add nothing) and marks them PUBLISHED. It
// runs in one transaction: if push fails, the events stay pending.
func (s *SyncStore) DrainStaleBalanceEvents(ctx context.Context, before time.Time, limit int,
	push func(ctx context.Context, merchantID string, variantIDs []string) error) (int, error) {
	return s.DrainCoalesced(ctx, "InventoryBalanceChanged", before, limit, push)
}

// DrainCoalesced takes the pending events of one type that occurred before
// `before`, merges their variant_id payloads per merchant into pushes of at
// most 500 variants, and marks the events published in the same transaction.
// It is for streams whose consumer acts on "these variants changed", where a
// burst (a catalog import maps thousands of listings at once) must become a
// few jobs per merchant instead of one job per event.
func (s *SyncStore) DrainCoalesced(ctx context.Context, eventType string, before time.Time, limit int,
	push func(ctx context.Context, merchantID string, variantIDs []string) error) (int, error) {
	drained := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, COALESCE(merchant_id::text, ''), COALESCE(payload ->> 'variant_id', '')
			FROM outbox_events
			WHERE status = 'PENDING' AND event_type = $3 AND occurred_at < $1
			ORDER BY occurred_at
			LIMIT $2
			FOR UPDATE SKIP LOCKED`, before, limit, eventType)
		if err != nil {
			return fmt.Errorf("select stale outbox events: %w", err)
		}
		var ids []string
		byMerchant := map[string]map[string]bool{}
		for rows.Next() {
			var id, merchantID, variantID string
			if err := rows.Scan(&id, &merchantID, &variantID); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
			if merchantID == "" || variantID == "" {
				continue
			}
			if byMerchant[merchantID] == nil {
				byMerchant[merchantID] = map[string]bool{}
			}
			byMerchant[merchantID][variantID] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		for merchantID, set := range byMerchant {
			variants := make([]string, 0, len(set))
			for v := range set {
				variants = append(variants, v)
			}
			sort.Strings(variants)
			for start := 0; start < len(variants); start += 500 {
				end := min(start+500, len(variants))
				if err := push(ctx, merchantID, variants[start:end]); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE outbox_events SET status = 'PUBLISHED', published_at = now()
			WHERE id = ANY($1::uuid[])`, ids); err != nil {
			return fmt.Errorf("mark drained events published: %w", err)
		}
		drained = len(ids)
		return nil
	})
	return drained, err
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func loadAllocationRules(ctx context.Context, q querier, merchantID, sku, warehouse string) ([]repositories.AllocationRule, error) {
	rows, err := q.Query(ctx, `
		SELECT c.integration_store_id::text, a.mode, a.value, a.min_qty, a.max_qty
		FROM inventory_allocations a
		JOIN inventory_channels c ON c.id = a.channel_id AND c.merchant_id = a.merchant_id
		WHERE a.merchant_id = $1 AND a.internal_sku = $2 AND a.warehouse_code = $3
		  AND c.integration_store_id IS NOT NULL
		ORDER BY c.integration_store_id`,
		merchantID, sku, warehouse)
	if err != nil {
		return nil, fmt.Errorf("query allocations: %w", err)
	}
	defer rows.Close()
	var rules []repositories.AllocationRule
	for rows.Next() {
		var (
			r    repositories.AllocationRule
			mode string
		)
		if err := rows.Scan(&r.StoreID, &mode, &r.Value, &r.Min, &r.Max); err != nil {
			return nil, fmt.Errorf("scan allocation: %w", err)
		}
		r.Mode = allocation.Mode(mode)
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

func newUUIDList(n int) ([]string, error) {
	out := make([]string, n)
	for i := range out {
		id, err := newUUID()
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}

func newUUIDs5() (a, b, c, d, e string, err error) {
	ids, err := newUUIDList(5)
	if err != nil {
		return
	}
	return ids[0], ids[1], ids[2], ids[3], ids[4], nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
