package insight

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// The Insight batch fills the analytics warehouse (schema "insight") from the
// operational data of PROVIO (schema "public"):
//
//	dim_products      <- products, product_variants, purchase_order_items
//	fact_order_lines  <- orders, order_items, marketplace_fee_details, channels, stores
//	product_cost      <- dim_products (HPP: variant cost price or latest PO unit cost)
//	data_quality      <- completeness of the source fields per merchant
//
// The PROViO analyses read insight.orders_detail, a view over fact_order_lines.
// A run handles one merchant in one transaction, so the analytics never see a
// half-loaded state, and takes a per-merchant advisory lock so concurrent runs
// (scheduler, manual button, other API instances) never overlap.

// BatchMode selects how fact_order_lines is refreshed.
type BatchMode string

const (
	// BatchIncremental reloads only orders changed since the last run.
	BatchIncremental BatchMode = "INCREMENTAL"
	// BatchFull rebuilds all of the merchant's facts.
	BatchFull BatchMode = "FULL"
)

// FallbackEvery is the interval of the scheduled batch. It is the fallback:
// orders, order lines, payouts, the catalog, cost prices and purchase costs
// all publish events that refresh the merchant at once (migrations 0083,
// 0086, 0088). It was 2 minutes while polling was the main path.
const FallbackEvery = 15 * time.Minute

const (
	factJob = "fact_order_lines"
	// fullRefreshEvery forces a full rebuild so changes that do not touch
	// orders.updated_at (e.g. a renamed product) still reach the analytics.
	fullRefreshEvery = 6 * time.Hour
	// watermarkOverlap re-reads orders written by transactions that were still
	// open when the previous run took its watermark.
	watermarkOverlap  = 2 * time.Minute
	batchRunRetention = 30 * 24 * time.Hour
)

// BatchStats counts what a run did.
type BatchStats struct {
	FullRefresh         bool    `json:"full_refresh"`
	OrdersReloaded      int64   `json:"orders_reloaded"`
	LinesDeleted        int64   `json:"lines_deleted"`
	LinesLoaded         int64   `json:"lines_loaded"`
	ProductsChanged     int64   `json:"products_changed"`
	ProductsRemoved     int64   `json:"products_removed"`
	ProductCostsChanged int64   `json:"product_costs_changed"`
	AdminFeePct         float64 `json:"admin_fee_pct"`
	ServiceFeePct       float64 `json:"service_fee_pct"`
	DurationMs          int64   `json:"duration_ms"`
}

func (s BatchStats) changed() bool {
	return s.FullRefresh || s.LinesDeleted+s.LinesLoaded+s.ProductsChanged+s.ProductsRemoved+s.ProductCostsChanged > 0
}

// BatchResult is the outcome of one merchant run.
type BatchResult struct {
	MerchantID string     `json:"merchant_id"`
	Mode       BatchMode  `json:"mode"`
	Trigger    string     `json:"trigger"`
	Status     string     `json:"status"` // SUCCESS | FAILED | SKIPPED
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt time.Time  `json:"finished_at"`
	Stats      BatchStats `json:"stats"`
	Error      string     `json:"error,omitempty"`
}

// ErrBatchBusy is returned when another run of the same merchant is in progress.
var ErrBatchBusy = errors.New("insight batch already running for this merchant")

// RunBatch refreshes the merchant's analytics. trigger is SCHEDULE or MANUAL.
func (m *Module) RunBatch(ctx context.Context, merchantID string, mode BatchMode, trigger string) (BatchResult, error) {
	res := BatchResult{MerchantID: merchantID, Mode: mode, Trigger: trigger, StartedAt: time.Now()}
	stats, err := m.runBatchTx(ctx, merchantID, mode)
	res.FinishedAt = time.Now()
	stats.DurationMs = res.FinishedAt.Sub(res.StartedAt).Milliseconds()
	res.Stats = stats
	if stats.FullRefresh {
		res.Mode = BatchFull
	}
	switch {
	case errors.Is(err, ErrBatchBusy):
		res.Status = "SKIPPED"
		return res, err
	case err != nil:
		res.Status = "FAILED"
		res.Error = err.Error()
	default:
		res.Status = "SUCCESS"
		if stats.changed() {
			m.Cache.Invalidate(merchantID)
		}
	}
	// Scheduled runs that found nothing to do are not recorded, to keep the log readable.
	if res.Status == "FAILED" || trigger != "SCHEDULE" || stats.changed() {
		m.recordRun(context.WithoutCancel(ctx), res)
	}
	if err != nil {
		return res, err
	}
	return res, nil
}

func (m *Module) recordRun(ctx context.Context, res BatchResult) {
	statsJSON, _ := json.Marshal(res.Stats)
	var errText *string
	if res.Error != "" {
		errText = &res.Error
	}
	_, _ = m.pool.Exec(ctx, `
		INSERT INTO insight.batch_runs (merchant_id, mode, trigger, status, started_at, finished_at, stats, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		res.MerchantID, string(res.Mode), res.Trigger, res.Status, res.StartedAt, res.FinishedAt, statsJSON, errText)
	_, _ = m.pool.Exec(ctx, `DELETE FROM insight.batch_runs WHERE merchant_id = $1 AND started_at < $2`,
		res.MerchantID, time.Now().Add(-batchRunRetention))
}

func (m *Module) runBatchTx(ctx context.Context, merchantID string, mode BatchMode) (BatchStats, error) {
	var stats BatchStats
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return stats, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtext('insight-batch:' || $1))`, merchantID).Scan(&locked); err != nil {
		return stats, fmt.Errorf("lock: %w", err)
	}
	if !locked {
		return stats, ErrBatchBusy
	}

	if err := loadDimProducts(ctx, tx, merchantID, &stats); err != nil {
		return stats, fmt.Errorf("dim_products: %w", err)
	}
	if err := loadFactOrderLines(ctx, tx, merchantID, mode, &stats); err != nil {
		return stats, fmt.Errorf("fact_order_lines: %w", err)
	}
	if err := loadProductCosts(ctx, tx, merchantID, &stats); err != nil {
		return stats, fmt.Errorf("product_cost: %w", err)
	}
	if err := refreshDataQuality(ctx, tx, merchantID); err != nil {
		return stats, fmt.Errorf("data_quality: %w", err)
	}
	return stats, tx.Commit(ctx)
}

// loadDimProducts upserts one row per variant; rows only change when a value changed.
func loadDimProducts(ctx context.Context, tx pgx.Tx, merchantID string, stats *BatchStats) error {
	tag, err := tx.Exec(ctx, `
		INSERT INTO insight.dim_products AS d (
			variant_id, merchant_id, product_id, parent_sku, sku, product_name, variant_name, category,
			cost_price, last_purchase_cost, selling_price, weight_grams, status, created_at, loaded_at)
		SELECT pv.id, pv.merchant_id, pv.product_id,
		       left(NULLIF(p.internal_sku, ''), 100), left(pv.sku, 100), p.name,
		       left(NULLIF(pv.variant_name, ''), 200), left(NULLIF(p.category, ''), 120),
		       NULLIF(pv.cost_price, 0), lp.unit_cost, NULLIF(pv.selling_price, 0),
		       NULLIF(pv.weight_grams, 0), pv.status, pv.created_at, now()
		FROM product_variants pv
		JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		LEFT JOIN LATERAL (
			SELECT poi.unit_cost
			FROM purchase_order_items poi
			JOIN purchase_orders po ON po.id = poi.po_id AND po.merchant_id = poi.merchant_id
			WHERE poi.merchant_id = pv.merchant_id AND poi.variant_id = pv.id
			  AND po.status <> 'CANCELLED' AND poi.unit_cost > 0
			ORDER BY po.order_date DESC, poi.created_at DESC
			LIMIT 1
		) lp ON true
		WHERE pv.merchant_id = $1
		ON CONFLICT (variant_id) DO UPDATE SET
			product_id = EXCLUDED.product_id, parent_sku = EXCLUDED.parent_sku, sku = EXCLUDED.sku,
			product_name = EXCLUDED.product_name, variant_name = EXCLUDED.variant_name,
			category = EXCLUDED.category, cost_price = EXCLUDED.cost_price,
			last_purchase_cost = EXCLUDED.last_purchase_cost, selling_price = EXCLUDED.selling_price,
			weight_grams = EXCLUDED.weight_grams, status = EXCLUDED.status, loaded_at = now()
		WHERE (d.product_id, d.parent_sku, d.sku, d.product_name, d.variant_name, d.category, d.cost_price,
		       d.last_purchase_cost, d.selling_price, d.weight_grams, d.status)
		      IS DISTINCT FROM
		      (EXCLUDED.product_id, EXCLUDED.parent_sku, EXCLUDED.sku, EXCLUDED.product_name, EXCLUDED.variant_name,
		       EXCLUDED.category, EXCLUDED.cost_price, EXCLUDED.last_purchase_cost, EXCLUDED.selling_price,
		       EXCLUDED.weight_grams, EXCLUDED.status)`, merchantID)
	if err != nil {
		return err
	}
	stats.ProductsChanged = tag.RowsAffected()
	tag, err = tx.Exec(ctx, `
		DELETE FROM insight.dim_products d
		WHERE d.merchant_id = $1
		  AND NOT EXISTS (SELECT 1 FROM product_variants pv WHERE pv.id = d.variant_id AND pv.merchant_id = d.merchant_id)`, merchantID)
	if err != nil {
		return err
	}
	stats.ProductsRemoved = tag.RowsAffected()
	return nil
}

// productChangedOrders selects the orders with a line of a variant whose
// dim_products row this run changed (loadDimProducts sets loaded_at = now(),
// the transaction's start, only on a real change). A renamed product or a new
// category reaches the lines of past orders at once (ProductChanged events
// trigger the run) instead of at the next full refresh.
// Lines are matched the way factInsertSQL matches them: by variant, by
// product, or by SKU for lines without a variant.
const productChangedOrders = `
	SELECT oi.order_id FROM insight.dim_products d
	JOIN order_items oi ON oi.merchant_id = d.merchant_id AND oi.variant_id = d.variant_id
	WHERE d.merchant_id = $1 AND d.loaded_at = now()
	UNION
	SELECT oi.order_id FROM insight.dim_products d
	JOIN order_items oi ON oi.merchant_id = d.merchant_id AND oi.product_id = d.product_id
	WHERE d.merchant_id = $1 AND d.loaded_at = now()
	UNION
	SELECT oi.order_id FROM insight.dim_products d
	JOIN order_items oi ON oi.merchant_id = d.merchant_id AND oi.variant_id IS NULL AND oi.internal_sku = d.sku
	WHERE d.merchant_id = $1 AND d.loaded_at = now()`

// loadFactOrderLines rebuilds the order lines of every order changed since the
// watermark, and of the orders of products changed in this run (all orders on
// a full refresh).
func loadFactOrderLines(ctx context.Context, tx pgx.Tx, merchantID string, mode BatchMode, stats *BatchStats) error {
	var (
		watermark *time.Time
		lastFull  *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT high_watermark, last_full_at FROM insight.batch_watermarks
		WHERE merchant_id = $1 AND job = $2`, merchantID, factJob).Scan(&watermark, &lastFull)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	full := mode == BatchFull || watermark == nil || lastFull == nil || time.Since(*lastFull) > fullRefreshEvery
	stats.FullRefresh = full

	// The new watermark is read before loading, so orders written meanwhile are
	// picked up by the next run.
	var newWatermark *time.Time
	if err := tx.QueryRow(ctx, `SELECT max(updated_at) FROM orders WHERE merchant_id = $1`, merchantID).Scan(&newWatermark); err != nil {
		return err
	}

	var since *time.Time
	if !full {
		s := watermark.Add(-watermarkOverlap)
		since = &s
	}

	if full {
		tag, err := tx.Exec(ctx, `DELETE FROM insight.fact_order_lines WHERE merchant_id = $1`, merchantID)
		if err != nil {
			return err
		}
		stats.LinesDeleted = tag.RowsAffected()
	} else {
		tag, err := tx.Exec(ctx, `
			DELETE FROM insight.fact_order_lines f
			WHERE f.merchant_id = $1
			  AND (f.order_id IN (SELECT o.id FROM orders o WHERE o.merchant_id = $1 AND o.updated_at > $2)
			       OR f.order_id IN (`+productChangedOrders+`)
			       OR NOT EXISTS (SELECT 1 FROM orders o WHERE o.id = f.order_id))`, merchantID, since)
		if err != nil {
			return err
		}
		stats.LinesDeleted = tag.RowsAffected()
	}

	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM orders WHERE merchant_id = $1
		  AND ($2::timestamptz IS NULL OR updated_at > $2 OR id IN (`+productChangedOrders+`))`,
		merchantID, since).Scan(&stats.OrdersReloaded); err != nil {
		return err
	}
	if stats.OrdersReloaded > 0 {
		tag, err := tx.Exec(ctx, factInsertSQL, merchantID, since)
		if err != nil {
			return err
		}
		stats.LinesLoaded = tag.RowsAffected()
	}

	fullAt := lastFull
	if full {
		now := time.Now()
		fullAt = &now
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO insight.batch_watermarks (merchant_id, job, high_watermark, last_full_at, updated_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (merchant_id, job) DO UPDATE
		SET high_watermark = COALESCE(EXCLUDED.high_watermark, insight.batch_watermarks.high_watermark),
		    last_full_at = EXCLUDED.last_full_at, updated_at = now()`,
		merchantID, factJob, newWatermark, fullAt)
	return err
}

// factCustomerKeySQL is the buyer of order o (offline transaction ot) as one key
// across orders (migration 0101): the POS customer record, a hash of the POS phone
// number, or the marketplace pseudonym the PII retention job writes into
// buyer_username (so a buyer's plain and scrubbed orders share a key). NULL when
// the order has no buyer identity. The key never holds the raw identity.
const factCustomerKeySQL = `CASE
	WHEN ot.customer_id IS NOT NULL THEN 'cus-' || ot.customer_id::text
	WHEN length(regexp_replace(COALESCE(ot.customer_phone, ''), '\D', '', 'g')) >= 8
		THEN 'tel-' || substr(encode(sha256(convert_to(o.merchant_id::text || '|' || regexp_replace(ot.customer_phone, '\D', '', 'g'), 'UTF8')), 'hex'), 1, 12)
	WHEN btrim(COALESCE(NULLIF(o.buyer_username, ''), o.raw_payload->>'buyer_username', '')) = '' THEN NULL
	WHEN COALESCE(NULLIF(o.buyer_username, ''), o.raw_payload->>'buyer_username') LIKE 'usr-%'
		THEN COALESCE(NULLIF(o.buyer_username, ''), o.raw_payload->>'buyer_username')
	ELSE 'usr-' || substr(encode(sha256(convert_to(o.merchant_id::text || '|' || lower(btrim(COALESCE(NULLIF(o.buyer_username, ''), o.raw_payload->>'buyer_username'))), 'UTF8')), 'hex'), 1, 12)
END`

// factInsertSQL loads the lines of the merchant's orders changed after $2 (all when NULL).
// Status labels are those of the Shopee order export the PROViO queries filter on.
const factInsertSQL = `
INSERT INTO insight.fact_order_lines (
	order_item_id, merchant_id, order_id, line_no, order_sn, channel, seller_store_id, store_name,
	order_status, external_status, status_label, refund_status, return_label, cancel_reason, cancelled_by,
	created_at_wib, paid_at_wib, ship_by_at_wib, shipped_at_wib, completed_at_wib, cancelled_at_wib,
	payment_method, shipping_carrier, buyer_username, city, province,
	product_id, variant_id, parent_sku, sku, product_name, variation_name, category,
	quantity, returned_quantity, order_quantity, item_weight_grams, order_weight_grams,
	original_price, deal_price, seller_discount, line_gross, line_net, line_share,
	order_buyer_paid, order_escrow, order_commission_fee, order_service_fee, order_transaction_fee,
	order_shipping_fee, order_shipping_rebate, order_estimated_shipping, order_buyer_shipping_fee,
	order_reverse_shipping, order_voucher_seller, order_voucher_shopee, order_coins,
	escrow_confirmed, source_updated_at, customer_key, payment_void)
SELECT oi.id, o.merchant_id, o.id,
       row_number() OVER (PARTITION BY o.id ORDER BY oi.created_at, oi.id),
       left(o.external_order_sn, 100), left(sc.name, 60), o.seller_store_id,
       left(COALESCE(ss.store_name, ca.store_name, sc.name), 200),
       o.order_status, o.external_status,
       CASE
           WHEN o.order_status = 'COMPLETED' THEN 'Selesai'
           WHEN o.order_status IN ('CANCELLED', 'IN_CANCEL') THEN 'Batal'
           WHEN o.order_status = 'UNPAID' THEN 'Belum Bayar'
           WHEN o.order_status IN ('READY_TO_SHIP', 'PROCESSED') THEN 'Perlu Dikirim'
           WHEN o.order_status = 'SHIPPED' AND o.external_status = 'TO_CONFIRM_RECEIVE' THEN 'Telah Dikirim'
           WHEN o.order_status = 'SHIPPED' THEN 'Sedang Dikirim'
           WHEN o.order_status = 'TO_RETURN' THEN 'Pengembalian'
           ELSE initcap(lower(o.order_status))
       END,
       o.refund_status,
       CASE
           WHEN o.order_status = 'TO_RETURN' THEN 'Permintaan Pengembalian'
           WHEN o.refund_status = 'FULL_REFUNDED' THEN 'Pengembalian Dana Penuh'
           WHEN o.refund_status = 'PARTIAL_REFUNDED' THEN 'Pengembalian Dana Sebagian'
           WHEN o.refund_status = 'REQUESTED' THEN 'Permintaan Pengembalian Dana'
           WHEN o.order_status IN ('CANCELLED', 'IN_CANCEL') THEN 'Pembatalan'
           ELSE ''
       END,
       o.cancel_reason, o.cancelled_by,
       COALESCE(to_timestamp(NULLIF(NULLIF(o.raw_payload->>'create_time', ''), '0')::bigint), o.order_date) AT TIME ZONE 'Asia/Jakarta',
       to_timestamp(NULLIF(NULLIF(o.raw_payload->>'pay_time', ''), '0')::bigint) AT TIME ZONE 'Asia/Jakarta',
       o.ship_by_at AT TIME ZONE 'Asia/Jakarta',
       o.shipped_at AT TIME ZONE 'Asia/Jakarta',
       o.completed_at AT TIME ZONE 'Asia/Jakarta',
       o.cancelled_at AT TIME ZONE 'Asia/Jakarta',
       left(COALESCE(o.payment_method, NULLIF(o.raw_payload->>'payment_method', '')), 80),
       o.shipping_carrier,
       left(COALESCE(NULLIF(o.buyer_username, ''), NULLIF(o.raw_payload->>'buyer_username', ''), o.customer_masked), 140),
       -- Shopee masks the address of finished orders as "****": keep it unknown.
       left(NULLIF(regexp_replace(COALESCE(o.shipping_city, ''), '^\*+$', ''), ''), 110),
       left(NULLIF(regexp_replace(COALESCE(o.shipping_province, ''), '^\*+$', ''), ''), 110),
       COALESCE(oi.product_id, pv.product_id), COALESCE(oi.variant_id, pv.id),
       left(p.internal_sku, 100),
       left(COALESCE(NULLIF(oi.internal_sku, ''), oi.external_sku, pv.sku), 100),
       oi.product_name,
       left(COALESCE(NULLIF(oi.variation_name, ''), pv.variant_name), 200),
       left(NULLIF(p.category, ''), 120),
       oi.quantity,
       CASE WHEN o.order_status = 'TO_RETURN' OR o.refund_status = 'FULL_REFUNDED' THEN oi.quantity ELSE 0 END,
       sum(oi.quantity) OVER (PARTITION BY o.id),
       COALESCE(oi.weight_grams, NULLIF(pv.weight_grams, 0)),
       o.weight_grams,
       oi.original_price, oi.deal_price, oi.seller_discount,
       oi.original_price * oi.quantity,
       oi.deal_price * oi.quantity,
       CASE WHEN sum(oi.deal_price * oi.quantity) OVER (PARTITION BY o.id) > 0
            THEN (oi.deal_price * oi.quantity) / sum(oi.deal_price * oi.quantity) OVER (PARTITION BY o.id)
            ELSE 1.0 / count(*) OVER (PARTITION BY o.id)
       END,
       o.buyer_paid_amount, mfd.escrow_amount, mfd.commission_fee, mfd.service_fee, mfd.seller_transaction_fee,
       mfd.shipping_fee, mfd.shipping_rebate, o.estimated_shipping_fee, mfd.buyer_paid_shipping_fee,
       mfd.reverse_shipping_fee, mfd.voucher_from_seller, mfd.voucher_from_shopee, mfd.coins,
       COALESCE(mfd.verification_status, '') = 'CONFIRMED',
       o.updated_at,
       ` + factCustomerKeySQL + `,
       COALESCE(ot.payment_status, '') = 'VOID'
FROM orders o
JOIN order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
JOIN sales_channels sc ON sc.id = o.sales_channel_id
LEFT JOIN seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
LEFT JOIN channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
LEFT JOIN marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
LEFT JOIN offline_transactions ot ON ot.order_id = o.id
LEFT JOIN LATERAL (
	SELECT v.id, v.product_id, v.sku, v.variant_name, v.weight_grams
	FROM product_variants v
	WHERE v.merchant_id = o.merchant_id
	  AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
	LIMIT 1
) pv ON true
LEFT JOIN products p ON p.id = COALESCE(oi.product_id, pv.product_id) AND p.merchant_id = o.merchant_id
WHERE o.merchant_id = $1
  AND ($2::timestamptz IS NULL OR o.updated_at > $2 OR o.id IN (` + productChangedOrders + `))`

// loadProductCosts keeps insight.product_cost in line with the variant cost
// price (or the latest purchase order unit cost). Rows of the removed Product
// Upload (source UPLOAD) are dropped. Fee percentages are the merchant's
// effective rates from confirmed escrow details of the last 90 days.
func loadProductCosts(ctx context.Context, tx pgx.Tx, merchantID string, stats *BatchStats) error {
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(round(100 * sum(mfd.commission_fee) / NULLIF(sum(g.gross), 0), 2), 0)::float8,
		       COALESCE(round(100 * sum(mfd.service_fee + mfd.seller_transaction_fee + mfd.other_charges) / NULLIF(sum(g.gross), 0), 2), 0)::float8
		FROM orders o
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		JOIN marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		JOIN LATERAL (
			SELECT sum(oi.deal_price * oi.quantity) AS gross
			FROM order_items oi WHERE oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		) g ON true
		WHERE o.merchant_id = $1 AND o.order_status = 'COMPLETED'
		  AND sc.category = 'MARKETPLACE'
		  AND mfd.verification_status = 'CONFIRMED'
		  AND o.order_date > now() - interval '90 days'`, merchantID).
		Scan(&stats.AdminFeePct, &stats.ServiceFeePct); err != nil {
		return err
	}
	// Percentages are stored as numeric(5,2).
	stats.AdminFeePct = clampPct(stats.AdminFeePct)
	stats.ServiceFeePct = clampPct(stats.ServiceFeePct)

	tag, err := tx.Exec(ctx, `
		DELETE FROM insight.product_cost pc
		WHERE pc.merchant_id = $1
		  AND (pc.source <> 'PROVIO' OR NOT EXISTS (
			SELECT 1 FROM insight.dim_products d
			WHERE d.variant_id = pc.variant_id
			  AND COALESCE(d.cost_price, d.last_purchase_cost) > 0))`, merchantID)
	if err != nil {
		return err
	}
	removed := tag.RowsAffected()

	tag, err = tx.Exec(ctx, `
		INSERT INTO insight.product_cost AS pc (
			merchant_id, code, name, parent_sku, variation_sku, cogs, admin_fee_pct, promo_service_fee_pct,
			free_shipping_service_fee_pct, notes, is_active, source, variant_id, created_at, updated_at)
		SELECT d.merchant_id, d.parent_sku, d.product_name, d.parent_sku, d.sku,
		       COALESCE(d.cost_price, d.last_purchase_cost), $2, $3, 0,
		       CASE WHEN d.cost_price IS NOT NULL THEN 'Harga modal Master SKU' ELSE 'Harga beli PO terakhir' END,
		       true, 'PROVIO', d.variant_id, now(), now()
		FROM insight.dim_products d
		WHERE d.merchant_id = $1
		  AND COALESCE(d.cost_price, d.last_purchase_cost) > 0
		ON CONFLICT (merchant_id, variant_id) WHERE source = 'PROVIO' DO UPDATE SET
			code = EXCLUDED.code, name = EXCLUDED.name, parent_sku = EXCLUDED.parent_sku,
			variation_sku = EXCLUDED.variation_sku, cogs = EXCLUDED.cogs,
			admin_fee_pct = EXCLUDED.admin_fee_pct, promo_service_fee_pct = EXCLUDED.promo_service_fee_pct,
			notes = EXCLUDED.notes, updated_at = now()
		WHERE (pc.code, pc.name, pc.parent_sku, pc.variation_sku, pc.cogs, pc.admin_fee_pct, pc.promo_service_fee_pct, pc.notes)
		      IS DISTINCT FROM
		      (EXCLUDED.code, EXCLUDED.name, EXCLUDED.parent_sku, EXCLUDED.variation_sku, EXCLUDED.cogs,
		       EXCLUDED.admin_fee_pct, EXCLUDED.promo_service_fee_pct, EXCLUDED.notes)`,
		merchantID, stats.AdminFeePct, stats.ServiceFeePct)
	if err != nil {
		return err
	}
	stats.ProductCostsChanged = removed + tag.RowsAffected()
	return nil
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 999 {
		return 999
	}
	return v
}

// refreshDataQuality records how complete the source data of the merchant is.
// The field metrics cover completed orders only, the orders the analyses use;
// orders and orders_cancelled give the overall context.
func refreshDataQuality(ctx context.Context, tx pgx.Tx, merchantID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO insight.data_quality AS q (
			merchant_id, computed_at, orders, orders_completed, orders_cancelled,
			orders_with_ship_by, orders_need_ship_by, orders_with_shipped_at, orders_need_shipped_at,
			orders_with_carrier, orders_with_completed_at, orders_with_escrow, orders_with_city,
			lines, lines_with_variant, lines_with_cost, variants, variants_with_cost, ads_rows,
			first_order_at, last_order_at)
		SELECT $1, now(),
		       count(*),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED'),
		       count(*) FILTER (WHERE o.order_status IN ('CANCELLED', 'IN_CANCEL')),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED' AND o.ship_by_at IS NOT NULL),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED'),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED' AND o.shipped_at IS NOT NULL),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED'),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED' AND o.shipping_carrier IS NOT NULL),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED' AND o.completed_at IS NOT NULL),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED' AND mfd.verification_status = 'CONFIRMED'),
		       count(*) FILTER (WHERE o.order_status = 'COMPLETED' AND COALESCE(o.shipping_city, '') !~ '^\**$'),
		       (SELECT count(*) FROM insight.fact_order_lines f WHERE f.merchant_id = $1 AND f.order_status = 'COMPLETED'),
		       (SELECT count(*) FROM insight.fact_order_lines f WHERE f.merchant_id = $1 AND f.order_status = 'COMPLETED' AND f.variant_id IS NOT NULL),
		       (SELECT count(*) FROM insight.fact_order_lines f WHERE f.merchant_id = $1 AND f.order_status = 'COMPLETED'
		          AND EXISTS (SELECT 1 FROM insight.product_cost pc WHERE pc.merchant_id = $1 AND pc.variation_sku = f.sku AND pc.cogs > 0)),
		       (SELECT count(*) FROM insight.dim_products d WHERE d.merchant_id = $1),
		       (SELECT count(*) FROM insight.dim_products d WHERE d.merchant_id = $1
		          AND EXISTS (SELECT 1 FROM insight.product_cost pc WHERE pc.merchant_id = $1 AND pc.variation_sku = d.sku AND pc.cogs > 0)),
		       (SELECT count(*) FROM insight.ads_performance a WHERE a.merchant_id = $1),
		       min(o.order_date), max(o.order_date)
		FROM orders o
		LEFT JOIN marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1
		ON CONFLICT (merchant_id) DO UPDATE SET
			computed_at = EXCLUDED.computed_at, orders = EXCLUDED.orders,
			orders_completed = EXCLUDED.orders_completed, orders_cancelled = EXCLUDED.orders_cancelled,
			orders_with_ship_by = EXCLUDED.orders_with_ship_by, orders_need_ship_by = EXCLUDED.orders_need_ship_by,
			orders_with_shipped_at = EXCLUDED.orders_with_shipped_at, orders_need_shipped_at = EXCLUDED.orders_need_shipped_at,
			orders_with_carrier = EXCLUDED.orders_with_carrier, orders_with_completed_at = EXCLUDED.orders_with_completed_at,
			orders_with_escrow = EXCLUDED.orders_with_escrow, orders_with_city = EXCLUDED.orders_with_city,
			lines = EXCLUDED.lines, lines_with_variant = EXCLUDED.lines_with_variant,
			lines_with_cost = EXCLUDED.lines_with_cost, variants = EXCLUDED.variants,
			variants_with_cost = EXCLUDED.variants_with_cost, ads_rows = EXCLUDED.ads_rows,
			first_order_at = EXCLUDED.first_order_at, last_order_at = EXCLUDED.last_order_at`, merchantID)
	return err
}

// RunBatchAll runs the batch for every merchant with orders or products.
// RefreshSoon re-runs the incremental batch of one merchant in the background
// after its HPP or products changed, so the analytics (ProfitOS) show the change
// within seconds instead of at the next scheduled run. A run already in progress
// is waited for; the scheduled batch still catches anything missed.
func (m *Module) RefreshSoon(merchantID, trigger string, logger *slog.Logger) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		for attempt := 0; attempt < 10; attempt++ {
			res, err := m.RunBatch(ctx, merchantID, BatchIncremental, trigger)
			if errors.Is(err, ErrBatchBusy) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
					continue
				}
			}
			if err != nil {
				logger.Warn("insight refresh failed", "merchant_id", merchantID, "trigger", trigger, "err", err)
				return
			}
			// Make sure the next read recomputes even when the batch saw no change
			// (e.g. the scheduled run already copied it but the cache was warm).
			m.Cache.Invalidate(merchantID)
			logger.Info("insight refreshed", "merchant_id", merchantID, "trigger", trigger,
				"product_costs_changed", res.Stats.ProductCostsChanged, "ms", res.Stats.DurationMs)
			return
		}
	}()
}

func (m *Module) RunBatchAll(ctx context.Context, mode BatchMode, logger *slog.Logger) {
	rows, err := m.pool.Query(ctx, `
		SELECT id::text FROM merchants m
		WHERE m.status = 'ACTIVE'
		  AND (EXISTS (SELECT 1 FROM orders o WHERE o.merchant_id = m.id)
		       OR EXISTS (SELECT 1 FROM product_variants pv WHERE pv.merchant_id = m.id))`)
	if err != nil {
		logger.Warn("insight batch: list merchants", "err", err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		logger.Warn("insight batch: list merchants", "err", err)
		return
	}
	for _, id := range ids {
		res, err := m.RunBatch(ctx, id, mode, "SCHEDULE")
		switch {
		case errors.Is(err, ErrBatchBusy):
		case err != nil:
			logger.Warn("insight batch failed", "merchant_id", id, "err", err)
		case res.Stats.changed():
			logger.Info("insight batch", "merchant_id", id, "mode", res.Mode,
				"lines_loaded", res.Stats.LinesLoaded, "lines_deleted", res.Stats.LinesDeleted,
				"product_costs_changed", res.Stats.ProductCostsChanged, "ms", res.Stats.DurationMs)
		}
	}
}

// DataQuality is the completeness of a merchant's source data.
type DataQuality struct {
	ComputedAt            *time.Time `json:"computed_at"`
	Orders                int        `json:"orders"`
	OrdersCompleted       int        `json:"orders_completed"`
	OrdersCancelled       int        `json:"orders_cancelled"`
	OrdersWithShipBy      int        `json:"orders_with_ship_by"`
	OrdersNeedShipBy      int        `json:"orders_need_ship_by"`
	OrdersWithShippedAt   int        `json:"orders_with_shipped_at"`
	OrdersNeedShippedAt   int        `json:"orders_need_shipped_at"`
	OrdersWithCarrier     int        `json:"orders_with_carrier"`
	OrdersWithCompletedAt int        `json:"orders_with_completed_at"`
	OrdersWithEscrow      int        `json:"orders_with_escrow"`
	OrdersWithCity        int        `json:"orders_with_city"`
	Lines                 int        `json:"lines"`
	LinesWithVariant      int        `json:"lines_with_variant"`
	LinesWithCost         int        `json:"lines_with_cost"`
	Variants              int        `json:"variants"`
	VariantsWithCost      int        `json:"variants_with_cost"`
	AdsRows               int        `json:"ads_rows"`
	FirstOrderAt          *time.Time `json:"first_order_at"`
	LastOrderAt           *time.Time `json:"last_order_at"`
}

// BatchStatus is what the Penjualan page shows about the batch.
type BatchStatus struct {
	LastRuns       []BatchResult `json:"last_runs"`
	LastSuccessAt  *time.Time    `json:"last_success_at"`
	LastFullAt     *time.Time    `json:"last_full_at"`
	PendingOrders  int           `json:"pending_orders"`
	DataQuality    *DataQuality  `json:"data_quality"`
	ScheduleMinute int           `json:"schedule_minutes"`
	FullEveryHours int           `json:"full_every_hours"`
}

// Status reports recent runs, orders waiting for the next run and data completeness.
func (m *Module) Status(ctx context.Context, merchantID string) (BatchStatus, error) {
	st := BatchStatus{LastRuns: []BatchResult{}, ScheduleMinute: int(FallbackEvery / time.Minute), FullEveryHours: int(fullRefreshEvery / time.Hour)}
	rows, err := m.pool.Query(ctx, `
		SELECT mode, trigger, status, started_at, finished_at, stats, COALESCE(error, '')
		FROM insight.batch_runs WHERE merchant_id = $1
		ORDER BY started_at DESC LIMIT 10`, merchantID)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var (
			r         BatchResult
			mode      string
			statsJSON []byte
		)
		if err := rows.Scan(&mode, &r.Trigger, &r.Status, &r.StartedAt, &r.FinishedAt, &statsJSON, &r.Error); err != nil {
			rows.Close()
			return st, err
		}
		r.MerchantID, r.Mode = merchantID, BatchMode(mode)
		_ = json.Unmarshal(statsJSON, &r.Stats)
		st.LastRuns = append(st.LastRuns, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}

	var watermark *time.Time
	err = m.pool.QueryRow(ctx, `
		SELECT high_watermark, last_full_at, updated_at FROM insight.batch_watermarks
		WHERE merchant_id = $1 AND job = $2`, merchantID, factJob).Scan(&watermark, &st.LastFullAt, &st.LastSuccessAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	if err := m.pool.QueryRow(ctx, `
		SELECT count(*) FROM orders WHERE merchant_id = $1 AND ($2::timestamptz IS NULL OR updated_at > $2)`,
		merchantID, watermark).Scan(&st.PendingOrders); err != nil {
		return st, err
	}

	var q DataQuality
	err = m.pool.QueryRow(ctx, `
		SELECT computed_at, orders, orders_completed, orders_cancelled, orders_with_ship_by, orders_need_ship_by,
		       orders_with_shipped_at, orders_need_shipped_at, orders_with_carrier, orders_with_completed_at,
		       orders_with_escrow, orders_with_city, lines, lines_with_variant, lines_with_cost,
		       variants, variants_with_cost, ads_rows, first_order_at, last_order_at
		FROM insight.data_quality WHERE merchant_id = $1`, merchantID).Scan(
		&q.ComputedAt, &q.Orders, &q.OrdersCompleted, &q.OrdersCancelled, &q.OrdersWithShipBy, &q.OrdersNeedShipBy,
		&q.OrdersWithShippedAt, &q.OrdersNeedShippedAt, &q.OrdersWithCarrier, &q.OrdersWithCompletedAt,
		&q.OrdersWithEscrow, &q.OrdersWithCity, &q.Lines, &q.LinesWithVariant, &q.LinesWithCost,
		&q.Variants, &q.VariantsWithCost, &q.AdsRows, &q.FirstOrderAt, &q.LastOrderAt)
	switch {
	case err == nil:
		st.DataQuality = &q
	case !errors.Is(err, pgx.ErrNoRows):
		return st, err
	}
	return st, nil
}
