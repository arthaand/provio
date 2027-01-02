package backoffice

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Data retention: each plan keeps a merchant's history for retention_months
// (FREE 2, STARTER 6, GROWTH 12, ENTERPRISE 24; 0 = forever). A daily job removes what is
// older than that. Merchants without a plan are never touched, and a plan
// change waits retentionGraceDays before its retention applies.
//
// What is removed (per merchant, older than the cutoff):
//   - completed/cancelled orders with their items, payments, status history,
//     returns, marketplace fees, fulfilment rows (FK cascade) and the
//     PROViO Insight order lines; orders still in progress are kept;
//   - stock movements (inventory_ledger), compacted per variant+warehouse into
//     one OPENING_BALANCE row carrying the balance at the cutoff, so stock
//     balances and ledger sums still match;
//   - finished sync jobs (+ items), resolved dead letters, published outbox
//     events, finished stock reservations and Insight batch runs.
//
// Never removed: master data, current balances, settlements, and audit logs
// (append-only for ISO 27001; account audit logs are purged after 365 days by
// the separate "audit log retention" job, postgres.PurgeExpiredAuditLogs).
//
// The job counts only (dry run) unless RETENTION_DELETE=true.

// RetentionDeleteEnabled reports whether the job really deletes data.
func RetentionDeleteEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("RETENTION_DELETE")), "true")
}

// retentionGraceDays: after a plan change (started_at moves), the new plan's
// retention waits this long, so a downgrade never deletes history right away
// and the seller has time to export it or upgrade back.
const retentionGraceDays = 30

// retentionBatch bounds how many orders are removed per merchant per run, so
// a long backlog is worked off over several days without long transactions.
const retentionBatch = 5000

// syncJobItemRetentionDays keeps detailed per-SKU sync job item logs for 7 days
// for finished jobs to prevent inventory.sync_job_items from bloating the DB.
const syncJobItemRetentionDays = 7

// orderRawPayloadRetentionDays keeps the bulky raw marketplace JSON payload on
// completed/cancelled orders for 15 days, then resets it to '{}' while keeping
// all structured order, item, fee, and Insight rows intact.
const orderRawPayloadRetentionDays = 15

// outboxPublishedRetentionDays keeps published outbox events for 7 days for
// debugging/replay, instead of waiting for the full plan retention period.
const outboxPublishedRetentionDays = 7

// techRetentionBatch bounds technical cleanup UPDATE/DELETE statements per run
// to avoid long row locks and WAL spikes.
const techRetentionBatch = 10000

type RetentionRun struct {
	ID           int64            `json:"id"`
	MerchantID   *string          `json:"merchant_id"`
	MerchantName string           `json:"merchant_name"`
	PlanCode     string           `json:"plan_code"`
	Cutoff       time.Time        `json:"cutoff"`
	DryRun       bool             `json:"dry_run"`
	Counts       map[string]int64 `json:"counts"`
	Error        string           `json:"error"`
	RanAt        time.Time        `json:"ran_at"`
}

type retentionTarget struct {
	merchantID, merchantName, planCode string
	months                             int
}

// RunRetention processes every merchant whose plan has a retention period.
// apply=false only counts. It returns one entry per merchant.
// onlyMerchants optionally restricts the run to these merchant IDs.
func (m *Module) RunRetention(ctx context.Context, apply bool, logger *slog.Logger, onlyMerchants ...string) ([]RetentionRun, error) {
	if logger == nil {
		logger = slog.Default()
	}
	rows, err := m.pool.Query(ctx, `
		SELECT mm.id::text, mm.name, p.code, p.retention_months
		FROM subscribe.subscriptions s
		JOIN subscribe.plans p ON p.id = s.plan_id
		JOIN merchants mm ON mm.id = s.merchant_id
		WHERE p.retention_months > 0 AND (COALESCE(cardinality($1::text[]), 0) = 0 OR mm.id::text = ANY($1::text[]))
		  -- Grace after a plan change: a shorter retention (e.g. a downgrade to Free)
		  -- applies only once the new plan has run for retentionGraceDays.
		  AND s.started_at <= now() - make_interval(days => $2)
		ORDER BY mm.created_at`, onlyMerchants, retentionGraceDays)
	if err != nil {
		return nil, err
	}
	targets, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (retentionTarget, error) {
		var t retentionTarget
		return t, r.Scan(&t.merchantID, &t.merchantName, &t.planCode, &t.months)
	})
	if err != nil {
		return nil, err
	}
	out := make([]RetentionRun, 0, len(targets))
	for _, t := range targets {
		if ctx.Err() != nil {
			break
		}
		run := m.retainMerchant(ctx, t, apply)
		if run.Error != "" {
			logger.Warn("data retention failed", "merchant_id", t.merchantID, "err", run.Error)
		} else if total(run.Counts) > 0 {
			logger.Info("data retention", "merchant_id", t.merchantID, "plan", t.planCode, "dry_run", !apply, "counts", run.Counts)
		}
		out = append(out, run)
	}
	return out, nil
}

func total(c map[string]int64) int64 {
	var n int64
	for _, v := range c {
		n += v
	}
	return n
}

// retainMerchant handles one merchant in one transaction and records the run.
func (m *Module) retainMerchant(ctx context.Context, t retentionTarget, apply bool) RetentionRun {
	run := RetentionRun{MerchantID: &t.merchantID, MerchantName: t.merchantName, PlanCode: t.planCode, DryRun: !apply, Counts: map[string]int64{}}
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT now() - make_interval(months => $1)`, t.months).Scan(&run.Cutoff); err != nil {
			return err
		}
		mid, cutoff := t.merchantID, run.Cutoff
		count := func(key, q string, args ...any) error {
			var n int64
			if err := tx.QueryRow(ctx, q, args...).Scan(&n); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			run.Counts[key] = n
			return nil
		}
		exec := func(key, q string, args ...any) error {
			tag, err := tx.Exec(ctx, q, args...)
			if err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			run.Counts[key] = tag.RowsAffected()
			return nil
		}

		// 1. Orders (completed/cancelled only). Child tables cascade.
		const orderIDs = `SELECT id FROM orders WHERE merchant_id = $1 AND order_status IN ('COMPLETED', 'CANCELLED')
			AND order_date < $2 ORDER BY order_date LIMIT $3`
		if !apply {
			if err := count("orders", `SELECT count(*) FROM (`+orderIDs+`) x`, mid, cutoff, retentionBatch); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `CREATE TEMP TABLE retention_orders ON COMMIT DROP AS `+orderIDs, mid, cutoff, retentionBatch); err != nil {
				return fmt.Errorf("orders: %w", err)
			}
			if err := exec("insight_order_lines", `DELETE FROM insight.fact_order_lines f USING retention_orders r WHERE f.merchant_id = $1 AND f.order_id = r.id`, mid); err != nil {
				return err
			}
			if err := exec("orders", `DELETE FROM orders o USING retention_orders r WHERE o.merchant_id = $1 AND o.id = r.id`, mid); err != nil {
				return err
			}
		}

		// 1b. Strip bulky raw_payload from completed/cancelled orders older than 15 days (batched).
		rawPayloadCutoff := time.Now().AddDate(0, 0, -orderRawPayloadRetentionDays)
		if apply {
			if err := exec("order_raw_payloads_15d",
				`UPDATE commerce.orders SET raw_payload = '{}'::jsonb
				 WHERE id IN (
				   SELECT id FROM commerce.orders
				   WHERE merchant_id = $1 AND order_status IN ('COMPLETED', 'CANCELLED')
				     AND order_date < $2 AND raw_payload <> '{}'::jsonb
				   LIMIT $3
				 )`,
				mid, rawPayloadCutoff, techRetentionBatch); err != nil {
				return err
			}
		} else {
			if err := count("order_raw_payloads_15d",
				`SELECT count(*) FROM (
				   SELECT 1 FROM commerce.orders
				   WHERE merchant_id = $1 AND order_status IN ('COMPLETED', 'CANCELLED')
				     AND order_date < $2 AND raw_payload <> '{}'::jsonb
				   LIMIT $3
				 ) x`,
				mid, rawPayloadCutoff, techRetentionBatch); err != nil {
				return err
			}
		}

		// 2. Stock movements: compact into one opening balance per variant+warehouse.
		if err := m.compactLedger(ctx, tx, mid, cutoff, apply, run.Counts); err != nil {
			return err
		}

		// 3. Technical history (short retention + batched for high-churn tables).
		syncItemCutoff := time.Now().AddDate(0, 0, -syncJobItemRetentionDays)
		if apply {
			if err := exec("sync_job_items_7d",
				`DELETE FROM inventory.sync_job_items
				 WHERE id IN (
				   SELECT i.id FROM inventory.sync_job_items i
				   JOIN inventory.sync_jobs j ON i.job_id = j.id
				   WHERE j.merchant_id = $1
				     AND j.status NOT IN ('PENDING','PROCESSING','RUNNING','PAUSED')
				     AND COALESCE(j.finished_at, j.updated_at) < $2
				   LIMIT $3
				 )`, mid, syncItemCutoff, techRetentionBatch); err != nil {
				return err
			}
		} else {
			if err := count("sync_job_items_7d",
				`SELECT count(*) FROM (
				   SELECT 1 FROM inventory.sync_job_items i
				   JOIN inventory.sync_jobs j ON i.job_id = j.id
				   WHERE j.merchant_id = $1
				     AND j.status NOT IN ('PENDING','PROCESSING','RUNNING','PAUSED')
				     AND COALESCE(j.finished_at, j.updated_at) < $2
				   LIMIT $3
				 ) x`, mid, syncItemCutoff, techRetentionBatch); err != nil {
				return err
			}
		}

		outboxCutoff := time.Now().AddDate(0, 0, -outboxPublishedRetentionDays)
		if apply {
			if err := exec("outbox_events_7d",
				`DELETE FROM inventory.outbox_events
				 WHERE id IN (
				   SELECT id FROM inventory.outbox_events
				   WHERE merchant_id = $1 AND status = 'PUBLISHED' AND occurred_at < $2
				   LIMIT $3
				 )`, mid, outboxCutoff, techRetentionBatch); err != nil {
				return err
			}
		} else {
			if err := count("outbox_events_7d",
				`SELECT count(*) FROM (
				   SELECT 1 FROM inventory.outbox_events
				   WHERE merchant_id = $1 AND status = 'PUBLISHED' AND occurred_at < $2
				   LIMIT $3
				 ) x`, mid, outboxCutoff, techRetentionBatch); err != nil {
				return err
			}
		}

		type cleanup struct{ key, where string }
		cleanups := []cleanup{
			{"sync_jobs", `inventory.sync_jobs WHERE merchant_id = $1 AND status NOT IN ('PENDING','PROCESSING','RUNNING','PAUSED') AND COALESCE(finished_at, updated_at) < $2`},
			{"sync_dead_letters", `inventory.sync_dead_letter_queue WHERE merchant_id = $1 AND status <> 'OPEN' AND updated_at < $2`},
			{"stock_reservations", `inventory.stock_reservations WHERE merchant_id = $1 AND status <> 'PENDING' AND COALESCE(finished_at, updated_at) < $2`},
			{"insight_batch_runs", `insight.batch_runs WHERE merchant_id = $1 AND finished_at IS NOT NULL AND finished_at < $2`},
		}
		for _, c := range cleanups {
			var err error
			if apply {
				err = exec(c.key, `DELETE FROM `+c.where, mid, cutoff)
			} else {
				err = count(c.key, `SELECT count(*) FROM `+c.where, mid, cutoff)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		run.Error = err.Error()
	}
	counts, _ := json.Marshal(run.Counts)
	_ = m.pool.QueryRow(ctx, `
		INSERT INTO subscribe.retention_runs (merchant_id, merchant_name, plan_code, cutoff, dry_run, counts, error)
		VALUES ($1, $2, $3, COALESCE($4, now()), $5, $6, $7) RETURNING id, ran_at`,
		t.merchantID, t.merchantName, t.planCode, nullTime(run.Cutoff), run.DryRun, counts, run.Error).Scan(&run.ID, &run.RanAt)
	return run
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// compactLedger replaces a merchant's stock movements older than cutoff with
// one OPENING_BALANCE row per variant+warehouse holding the balance right
// before the cutoff. Deltas of the opening row equal that balance, so the sum
// of all remaining deltas still equals the current balance. Groups whose only
// old row is already a retention opening balance are skipped.
func (m *Module) compactLedger(ctx context.Context, tx pgx.Tx, mid string, cutoff time.Time, apply bool, counts map[string]int64) error {
	tag := "retention:" + cutoff.UTC().Format("2006-01-02")
	if _, err := tx.Exec(ctx, `
		CREATE TEMP TABLE retention_ledger_groups ON COMMIT DROP AS
		SELECT DISTINCT ON (variant_id, warehouse_id)
		       variant_id, warehouse_id, seller_store_id, on_hand_after, reserved_after, damaged_after, created_at AS last_at
		FROM inventory_ledger l
		WHERE l.merchant_id = $1 AND l.created_at < $2
		  AND EXISTS (SELECT 1 FROM inventory_ledger x
		              WHERE x.merchant_id = $1 AND x.variant_id = l.variant_id AND x.warehouse_id = l.warehouse_id
		                AND x.created_at < $2 AND NOT (x.movement_type = 'OPENING_BALANCE' AND x.reference_type = 'RETENTION'))
		ORDER BY variant_id, warehouse_id, created_at DESC, id DESC`, mid, cutoff); err != nil {
		return fmt.Errorf("ledger groups: %w", err)
	}
	var rowsOld int64
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM inventory_ledger l JOIN retention_ledger_groups g
		  ON g.variant_id = l.variant_id AND g.warehouse_id = l.warehouse_id
		WHERE l.merchant_id = $1 AND l.created_at < $2`, mid, cutoff).Scan(&rowsOld); err != nil {
		return fmt.Errorf("ledger count: %w", err)
	}
	if !apply {
		counts["stock_movements"] = rowsOld
		return nil
	}
	if rowsOld == 0 {
		counts["stock_movements"] = 0
		return nil
	}
	// The opening rows sit at the timestamp of the last compacted movement, so
	// they land in an existing partition and keep chronological order.
	ins, err := tx.Exec(ctx, `
		INSERT INTO inventory_ledger (id, merchant_id, warehouse_id, variant_id, movement_type, quantity,
		       on_hand_delta, reserved_delta, damaged_delta, incoming_delta, on_hand_after, reserved_after, damaged_after,
		       reference_type, reference_id, idempotency_key, actor_type, reason, created_at, seller_store_id)
		SELECT gen_random_uuid(), $1, g.warehouse_id, g.variant_id, 'OPENING_BALANCE',
		       GREATEST(abs(g.on_hand_after), abs(g.reserved_after), abs(g.damaged_after), 1),
		       g.on_hand_after, g.reserved_after, g.damaged_after, 0, g.on_hand_after, g.reserved_after, g.damaged_after,
		       'RETENTION', $2::text, $2::text || ':' || g.variant_id || ':' || g.warehouse_id, 'SYSTEM',
		       'Saldo awal hasil ringkasan riwayat stok (retensi data paket)', g.last_at, g.seller_store_id
		FROM retention_ledger_groups g
		WHERE g.on_hand_after <> 0 OR g.reserved_after <> 0 OR g.damaged_after <> 0`, mid, tag)
	if err != nil {
		return fmt.Errorf("ledger opening balances: %w", err)
	}
	// The ledger is append-only; retention is its one sanctioned exception,
	// enabled for this transaction only.
	if _, err := tx.Exec(ctx, `SET LOCAL PROVIO.allow_ledger_purge = 'on'`); err != nil {
		return err
	}
	del, err := tx.Exec(ctx, `
		DELETE FROM inventory_ledger l USING retention_ledger_groups g
		WHERE l.merchant_id = $1 AND l.variant_id = g.variant_id AND l.warehouse_id = g.warehouse_id
		  AND l.created_at < $2
		  AND NOT (l.movement_type = 'OPENING_BALANCE' AND l.reference_type = 'RETENTION' AND l.reference_id = $3::text)`, mid, cutoff, tag)
	if err != nil {
		return fmt.Errorf("ledger delete: %w", err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL PROVIO.allow_ledger_purge = 'off'`); err != nil {
		return err
	}
	counts["stock_movements"] = del.RowsAffected()
	counts["opening_balances"] = ins.RowsAffected()
	return nil
}

// ListRetentionRuns returns the latest retention runs for the backoffice.
func (m *Module) ListRetentionRuns(ctx context.Context, limit int) ([]RetentionRun, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := m.pool.Query(ctx, `SELECT id, merchant_id::text, merchant_name, plan_code, cutoff, dry_run, counts, error, ran_at
		FROM subscribe.retention_runs ORDER BY ran_at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (RetentionRun, error) {
		var x RetentionRun
		var raw []byte
		if err := r.Scan(&x.ID, &x.MerchantID, &x.MerchantName, &x.PlanCode, &x.Cutoff, &x.DryRun, &raw, &x.Error, &x.RanAt); err != nil {
			return x, err
		}
		x.Counts = map[string]int64{}
		_ = json.Unmarshal(raw, &x.Counts)
		return x, nil
	})
}

// retentionLockKey serialises the job across API and worker instances.
const retentionLockKey = 884210

// StartRetentionScheduler runs the retention job once a day: first ~10 minutes
// after start, then every 6 hours it checks whether 20 hours have passed since
// the last run. Only one instance runs it at a time (advisory lock).
func (m *Module) StartRetentionScheduler(ctx context.Context, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}
	go func() {
		timer := time.NewTimer(10 * time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			m.runRetentionIfDue(ctx, logger)
			timer.Reset(6 * time.Hour)
		}
	}()
}

func (m *Module) runRetentionIfDue(ctx context.Context, logger *slog.Logger) {
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	conn, err := m.pool.Acquire(runCtx)
	if err != nil {
		return
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(runCtx, `SELECT pg_try_advisory_lock($1)`, retentionLockKey).Scan(&locked); err != nil || !locked {
		return
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, retentionLockKey) }()
	var recent bool
	_ = conn.QueryRow(runCtx, `SELECT EXISTS (SELECT 1 FROM subscribe.retention_runs WHERE ran_at > now() - interval '20 hours')`).Scan(&recent)
	if recent {
		return
	}
	apply := RetentionDeleteEnabled()
	runs, err := m.RunRetention(runCtx, apply, logger)
	if err != nil {
		logger.Warn("data retention job failed", "err", err)
		return
	}
	logger.Info("data retention job finished", "merchants", len(runs), "dry_run", !apply)
}
