package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/domain/reconciliation"
	"sentrix/api/internal/ports/repositories"
)

// ReconciliationStore implements repositories.ReconciliationRepository.
type ReconciliationStore struct {
	pool *pgxpool.Pool
}

func NewReconciliationStore(pool *pgxpool.Pool) *ReconciliationStore {
	return &ReconciliationStore{pool: pool}
}

func (s *ReconciliationStore) ListMappedSKUs(ctx context.Context, merchantID string, limit int) ([]repositories.ReconSKU, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT esm.internal_sku, COALESCE(esm.external_sku, ''), ip.integration_store_id::text
		FROM external_sku_mappings esm
		JOIN external_variant_mappings ev ON ev.id = esm.variant_mapping_id AND ev.merchant_id = esm.merchant_id
		JOIN external_product_mappings ip ON ip.id = ev.product_mapping_id AND ip.merchant_id = esm.merchant_id
		JOIN integration_stores ist ON ist.id = ip.integration_store_id AND ist.merchant_id = esm.merchant_id
		JOIN integration_providers p ON p.id = ist.provider_id AND p.code = 'SHOPEE'
		WHERE esm.merchant_id = $1
		  AND esm.status = 'ACTIVE' AND ev.status = 'ACTIVE' AND ip.status = 'ACTIVE'
		ORDER BY esm.internal_sku
		LIMIT $2`, merchantID, limit)
	if err != nil {
		return nil, fmt.Errorf("query mapped skus: %w", err)
	}
	defer rows.Close()
	var out []repositories.ReconSKU
	for rows.Next() {
		var r repositories.ReconSKU
		if err := rows.Scan(&r.SKU, &r.ExternalSKU, &r.StoreID); err != nil {
			return nil, fmt.Errorf("scan mapped sku: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *ReconciliationStore) LoadObservation(ctx context.Context, merchantID, sku, warehouse, storeID string) (repositories.ReconObservationData, error) {
	var o repositories.ReconObservationData
	var snap allocation.Snapshot
	err := s.pool.QueryRow(ctx, `
		SELECT physical_qty, reserved_qty, safety_stock FROM inventory_snapshots
		WHERE merchant_id = $1 AND internal_sku = $2 AND warehouse_code = $3`,
		merchantID, sku, warehouse).Scan(&snap.Physical, &snap.Reserved, &snap.SafetyStock)
	switch {
	case err == nil:
		o.Snapshot = &snap
	case !errors.Is(err, pgx.ErrNoRows):
		return o, fmt.Errorf("query snapshot: %w", err)
	}

	if o.Rules, err = loadAllocationRules(ctx, s.pool, merchantID, sku, warehouse); err != nil {
		return o, err
	}

	err = s.pool.QueryRow(ctx, `
		SELECT st.last_confirmed_qty, st.status, st.last_synced_at
		FROM inventory_sync_states st
		JOIN inventory_channels c ON c.id = st.channel_id AND c.merchant_id = st.merchant_id
		WHERE st.merchant_id = $1 AND st.internal_sku = $2 AND st.warehouse_code = $3
		  AND c.integration_store_id = $4`,
		merchantID, sku, warehouse, storeID).Scan(&o.ShopeeConfirmed, &o.SyncStatus, &o.LastSyncedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return o, fmt.Errorf("query sync state: %w", err)
	}
	return o, nil
}

func (s *ReconciliationStore) CreateJob(ctx context.Context, merchantID, requestedBy string, items []repositories.ReconItemInput) (string, error) {
	jobID, err := newUUID()
	if err != nil {
		return "", err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO reconciliation_jobs (id, merchant_id, status, requested_by, started_at, finished_at)
			VALUES ($1, $2, 'COMPLETED', $3, now(), now())`, jobID, merchantID, requestedBy); err != nil {
			return fmt.Errorf("insert reconciliation job: %w", err)
		}
		for _, it := range items {
			id, err := newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO reconciliation_items
				    (id, merchant_id, job_id, internal_sku, external_sku, warehouse_code, loopa_qty, shopee_qty,
				     sentrix_allocated_qty, diff_qty, status, reason, last_synced_at)
				VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10, $11, NULLIF($12, ''), $13)`,
				id, merchantID, jobID, it.SKU, it.ExternalSKU, it.Warehouse, it.LoopaQty, it.ShopeeQty,
				it.Allocated, it.Diff, it.Status, truncate(it.Reason, 300), it.LastSyncedAt); err != nil {
				return fmt.Errorf("insert reconciliation item: %w", err)
			}
		}
		return nil
	})
	return jobID, err
}

func (s *ReconciliationStore) ListJobs(ctx context.Context, merchantID string, limit int) ([]repositories.ReconJobView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT j.id::text, j.status, COALESCE(j.requested_by::text, ''), j.created_at, j.finished_at,
		       COALESCE(jsonb_object_agg(c.status, c.n) FILTER (WHERE c.status IS NOT NULL), '{}'::jsonb)
		FROM reconciliation_jobs j
		LEFT JOIN LATERAL (
			SELECT status, count(*) AS n FROM reconciliation_items i
			WHERE i.job_id = j.id AND i.merchant_id = j.merchant_id GROUP BY status) c ON true
		WHERE j.merchant_id = $1
		GROUP BY j.id
		ORDER BY j.created_at DESC, j.id DESC
		LIMIT $2`, merchantID, limit)
	if err != nil {
		return nil, fmt.Errorf("query reconciliation jobs: %w", err)
	}
	defer rows.Close()
	out := []repositories.ReconJobView{}
	for rows.Next() {
		var (
			v   repositories.ReconJobView
			raw []byte
		)
		if err := rows.Scan(&v.ID, &v.Status, &v.RequestedBy, &v.CreatedAt, &v.FinishedAt, &raw); err != nil {
			return nil, fmt.Errorf("scan reconciliation job: %w", err)
		}
		if err := json.Unmarshal(raw, &v.Counts); err != nil {
			return nil, fmt.Errorf("decode counts: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *ReconciliationStore) GetJob(ctx context.Context, merchantID, jobID string) (repositories.ReconJobView, []repositories.ReconItemView, error) {
	jobs, err := s.pool.Query(ctx, `
		SELECT id::text, status, COALESCE(requested_by::text, ''), created_at, finished_at
		FROM reconciliation_jobs WHERE merchant_id = $1 AND id = $2`, merchantID, jobID)
	if err != nil {
		return repositories.ReconJobView{}, nil, fmt.Errorf("query reconciliation job: %w", err)
	}
	var job repositories.ReconJobView
	found := false
	for jobs.Next() {
		found = true
		if err := jobs.Scan(&job.ID, &job.Status, &job.RequestedBy, &job.CreatedAt, &job.FinishedAt); err != nil {
			jobs.Close()
			return job, nil, fmt.Errorf("scan reconciliation job: %w", err)
		}
	}
	jobs.Close()
	if !found {
		return job, nil, repositories.ErrNotFound
	}

	items, err := loadReconItems(ctx, s.pool, merchantID, jobID, "")
	if err != nil {
		return job, nil, err
	}
	job.Counts = map[string]int{}
	for _, it := range items {
		job.Counts[it.Status]++
	}
	return job, items, nil
}

func loadReconItems(ctx context.Context, q querier, merchantID, jobID, itemID string) ([]repositories.ReconItemView, error) {
	rows, err := q.Query(ctx, `
		SELECT id::text, internal_sku, COALESCE(external_sku, ''), warehouse_code, loopa_qty, shopee_qty,
		       sentrix_allocated_qty, diff_qty, status, COALESCE(reason, ''), last_synced_at
		FROM reconciliation_items
		WHERE merchant_id = $1 AND job_id = $2 AND ($3 = '' OR id::text = $3)
		ORDER BY internal_sku`, merchantID, jobID, itemID)
	if err != nil {
		return nil, fmt.Errorf("query reconciliation items: %w", err)
	}
	var items []repositories.ReconItemView
	index := map[string]int{}
	for rows.Next() {
		var it repositories.ReconItemView
		if err := rows.Scan(&it.ID, &it.SKU, &it.ExternalSKU, &it.Warehouse, &it.LoopaQty, &it.ShopeeQty,
			&it.Allocated, &it.Diff, &it.Status, &it.Reason, &it.LastSyncedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan reconciliation item: %w", err)
		}
		index[it.ID] = len(items)
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	arows, err := q.Query(ctx, `
		SELECT a.id::text, a.item_id::text, a.action_type, a.status, COALESCE(a.requested_by::text, ''),
		       COALESCE(a.approved_by::text, ''), a.requested_at, a.executed_at, a.result
		FROM reconciliation_actions a
		JOIN reconciliation_items i ON i.id = a.item_id AND i.merchant_id = a.merchant_id
		WHERE a.merchant_id = $1 AND i.job_id = $2 AND ($3 = '' OR i.id::text = $3)
		ORDER BY a.requested_at`, merchantID, jobID, itemID)
	if err != nil {
		return nil, fmt.Errorf("query reconciliation actions: %w", err)
	}
	defer arows.Close()
	for arows.Next() {
		a, err := scanAction(arows)
		if err != nil {
			return nil, err
		}
		if i, ok := index[a.ItemID]; ok {
			items[i].Actions = append(items[i].Actions, a)
		}
	}
	return items, arows.Err()
}

func scanAction(row pgx.Row) (repositories.ReconActionView, error) {
	var (
		a   repositories.ReconActionView
		raw []byte
	)
	if err := row.Scan(&a.ID, &a.ItemID, &a.ActionType, &a.Status, &a.RequestedBy, &a.ApprovedBy,
		&a.RequestedAt, &a.ExecutedAt, &raw); err != nil {
		return a, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &a.Result)
	}
	return a, nil
}

func (s *ReconciliationStore) AddAction(ctx context.Context, in repositories.ActionInput) (string, error) {
	id, corrID, err := newUUIDPair()
	if err != nil {
		return "", err
	}
	payload, _ := json.Marshal(nonNil(in.Payload))
	result, _ := json.Marshal(nonNil(in.Result))
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var itemStatus string
		err := tx.QueryRow(ctx, `
			SELECT status FROM reconciliation_items
			WHERE id = $1 AND job_id = $2 AND merchant_id = $3 FOR UPDATE`,
			in.ItemID, in.JobID, in.MerchantID).Scan(&itemStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock reconciliation item: %w", err)
		}
		if itemStatus == reconciliation.StatusCompleted {
			return fmt.Errorf("%w: the item is already completed", repositories.ErrPrecondition)
		}
		var pending bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM reconciliation_actions
			               WHERE item_id = $1 AND merchant_id = $2 AND status = 'REQUESTED')`,
			in.ItemID, in.MerchantID).Scan(&pending); err != nil {
			return fmt.Errorf("check pending actions: %w", err)
		}
		if pending {
			return fmt.Errorf("%w: the item already has an action waiting for approval", repositories.ErrPrecondition)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO reconciliation_actions
			    (id, merchant_id, item_id, action_type, status, payload, result, correlation_id, requested_by, executed_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			id, in.MerchantID, in.ItemID, in.ActionType, in.Status, payload, result, corrID,
			in.RequestedBy, in.ExecutedAt); err != nil {
			return fmt.Errorf("insert reconciliation action: %w", err)
		}
		if in.ItemStatus != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE reconciliation_items SET status = $3, updated_at = now() WHERE id = $1 AND merchant_id = $2`,
				in.ItemID, in.MerchantID, in.ItemStatus); err != nil {
				return fmt.Errorf("update reconciliation item: %w", err)
			}
		}
		return nil
	})
	return id, err
}

func (s *ReconciliationStore) ApproveAction(ctx context.Context, merchantID, jobID, actionID, approverID string, allowSelf bool, at time.Time,
	execute func(repositories.ReconItemView, repositories.ReconActionView) (map[string]any, error)) (repositories.ReconActionView, error) {
	var out repositories.ReconActionView
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		action, err := scanAction(tx.QueryRow(ctx, `
			SELECT a.id::text, a.item_id::text, a.action_type, a.status, COALESCE(a.requested_by::text, ''),
			       COALESCE(a.approved_by::text, ''), a.requested_at, a.executed_at, a.result
			FROM reconciliation_actions a
			JOIN reconciliation_items i ON i.id = a.item_id AND i.merchant_id = a.merchant_id
			WHERE a.id = $1 AND a.merchant_id = $2 AND i.job_id = $3
			FOR UPDATE OF a`, actionID, merchantID, jobID))
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock reconciliation action: %w", err)
		}
		if action.Status != "REQUESTED" {
			return fmt.Errorf("%w: the action is %s, not waiting for approval", repositories.ErrPrecondition, action.Status)
		}
		if !allowSelf && action.RequestedBy == approverID {
			return fmt.Errorf("%w: an action must be approved by a different user than the requester",
				repositories.ErrPrecondition)
		}
		items, err := loadReconItems(ctx, tx, merchantID, jobID, action.ItemID)
		if err != nil {
			return err
		}
		if len(items) != 1 {
			return repositories.ErrNotFound
		}

		result, execErr := execute(items[0], action)
		status, itemStatus := "EXECUTED", reconciliation.StatusCompleted
		if execErr != nil {
			status, itemStatus = "FAILED", items[0].Status
			result = map[string]any{"error": execErr.Error()}
		}
		raw, _ := json.Marshal(nonNil(result))
		if _, err := tx.Exec(ctx, `
			UPDATE reconciliation_actions SET status = $3, approved_by = $4, executed_at = $5, result = $6
			WHERE id = $1 AND merchant_id = $2`, actionID, merchantID, status, approverID, at, raw); err != nil {
			return fmt.Errorf("update reconciliation action: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE reconciliation_items SET status = $3, updated_at = now() WHERE id = $1 AND merchant_id = $2`,
			action.ItemID, merchantID, itemStatus); err != nil {
			return fmt.Errorf("update reconciliation item: %w", err)
		}
		action.Status, action.ApprovedBy, action.ExecutedAt, action.Result = status, approverID, &at, result
		out = action
		return nil
	})
	return out, err
}

func newUUIDPair() (string, string, error) {
	ids, err := newUUIDList(2)
	if err != nil {
		return "", "", err
	}
	return ids[0], ids[1], nil
}

func nonNil(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}
