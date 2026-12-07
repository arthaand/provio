package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/application/synchub"
	"sentrix/api/internal/ports/repositories"
)

// availableByVariantSQL is the stock SENTRIX publishes per variant, the same
// formula as LoadInventoryPushTarget: on_hand − quarantined − reserved − safety.
const availableByVariantSQL = `
	SELECT pv.id AS variant_id,
	       GREATEST(0, COALESCE(SUM(GREATEST(0, ib.on_hand - ib.quarantined)), 0) - COALESCE(SUM(ib.reserved), 0)
	                   - COALESCE(MAX(GREATEST(ib.safety_stock, pv.safety_stock)), 0)) AS qty
	FROM product_variants pv
	LEFT JOIN inventory_balances ib ON ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id AND ib.seller_store_id IS NULL
	WHERE pv.merchant_id = $1
	GROUP BY pv.id`

// deltaRefreshBatch is how many unchanged SKUs, last pushed over 24 hours
// ago, each scheduled run re-sends: the whole catalog is refreshed within a
// day without one huge FULL job.
const deltaRefreshBatch = 300

// ListDeltaInventoryVariants returns the mapped variants of the channels whose
// available stock differs from the quantity last pushed to, or reported by,
// the channel, plus a rolling batch of the longest-unrefreshed SKUs, leaving
// out SKUs quarantined for that channel (F-02, F-10).
func (s *SyncHubStore) ListDeltaInventoryVariants(ctx context.Context, sellerID string, channels []string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		WITH avail AS (`+availableByVariantSQL+`),
		cand AS (
		    SELECT m.master_variant_id AS variant_id,
		           (cis.id IS NULL OR cis.sentrix_pushed_qty IS DISTINCT FROM a.qty
		            OR cis.channel_reported_qty IS DISTINCT FROM a.qty) AS changed,
		           cis.captured_at
		    FROM channel_sku_mappings m
		    JOIN channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
		                            AND ca.connection_status = 'CONNECTED'
		    JOIN avail a ON a.variant_id = m.master_variant_id
		    LEFT JOIN channel_product_mappings cpm
		           ON cpm.merchant_id = m.merchant_id AND cpm.channel_account_id = m.channel_account_id
		          AND cpm.variant_id = m.master_variant_id
		    LEFT JOIN channel_inventory_snapshots cis ON cis.mapping_id = cpm.id
		    WHERE m.merchant_id = $1 AND m.channel_code = ANY($2::text[]) AND m.sync_enabled
		      AND NOT EXISTS (
		          SELECT 1 FROM sync_quarantine q
		          WHERE q.merchant_id = m.merchant_id AND q.variant_id = m.master_variant_id
		            AND q.channel_code = m.channel_code AND q.status = 'ACTIVE' AND q.retry_after > now())
		)
		SELECT variant_id::text FROM cand WHERE changed
		UNION
		SELECT variant_id::text FROM (
		    SELECT variant_id FROM cand
		    WHERE NOT changed AND captured_at < now() - interval '24 hours'
		    ORDER BY captured_at
		    LIMIT $3) stale`,
		sellerID, channels, deltaRefreshBatch)
	if err != nil {
		return nil, fmt.Errorf("query delta variants: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *SyncHubStore) IsQuarantined(ctx context.Context, sellerID, variantID, channelCode string) (bool, error) {
	var q bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM sync_quarantine
		               WHERE merchant_id = $1 AND variant_id = $2::uuid AND channel_code = $3
		                 AND status = 'ACTIVE' AND retry_after > now())`, sellerID, variantID, channelCode).Scan(&q)
	return q, err
}

func (s *SyncHubStore) QuarantineSKU(ctx context.Context, in synchub.QuarantineInput) error {
	id, err := newUUID()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO sync_quarantine
		    (id, merchant_id, variant_id, channel_code, internal_sku, error_code, error_message, retry_after)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (merchant_id, variant_id, channel_code) WHERE status = 'ACTIVE' DO UPDATE SET
		    error_code     = EXCLUDED.error_code,
		    error_message  = EXCLUDED.error_message,
		    failure_count  = sync_quarantine.failure_count + 1,
		    last_failed_at = now(),
		    retry_after    = EXCLUDED.retry_after,
		    updated_at     = now()`,
		id, in.SellerID, in.VariantID, in.ChannelCode, truncateStr(in.InternalSKU, 120),
		truncateStr(in.ErrorCode, 60), truncateStr(in.ErrorMessage, 2000), in.RetryAfter)
	return err
}

func (s *SyncHubStore) ReleaseQuarantineOnSuccess(ctx context.Context, sellerID, variantID, channelCode string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sync_quarantine
		SET status = 'RELEASED', released_at = now(), release_reason = 'Push berhasil', updated_at = now()
		WHERE merchant_id = $1 AND variant_id = $2::uuid AND channel_code = $3 AND status = 'ACTIVE'`,
		sellerID, variantID, channelCode)
	return err
}

const quarantineSelect = `
	SELECT q.id::text, q.variant_id::text, q.channel_code, q.internal_sku, COALESCE(p.name, ''),
	       q.error_code, q.error_message, q.failure_count, q.first_failed_at, q.last_failed_at, q.retry_after,
	       q.status, q.released_at, COALESCE(q.release_reason, '')
	FROM sync_quarantine q
	LEFT JOIN product_variants v ON v.id = q.variant_id AND v.merchant_id = q.merchant_id
	LEFT JOIN products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id`

func scanQuarantine(row pgx.Row) (synchub.QuarantineRow, error) {
	var r synchub.QuarantineRow
	err := row.Scan(&r.ID, &r.VariantID, &r.ChannelCode, &r.InternalSKU, &r.ProductName,
		&r.ErrorCode, &r.ErrorMessage, &r.FailureCount, &r.FirstFailedAt, &r.LastFailedAt, &r.RetryAfter,
		&r.Status, &r.ReleasedAt, &r.ReleaseReason)
	return r, err
}

func (s *SyncHubStore) ListQuarantine(ctx context.Context, sellerID, status string, limit int) ([]synchub.QuarantineRow, error) {
	rows, err := s.pool.Query(ctx, quarantineSelect+`
		WHERE q.merchant_id = $1 AND ($2 = '' OR q.status = $2)
		ORDER BY q.status = 'ACTIVE' DESC, q.last_failed_at DESC
		LIMIT $3`, sellerID, status, limit)
	if err != nil {
		return nil, fmt.Errorf("query quarantine: %w", err)
	}
	defer rows.Close()
	out := []synchub.QuarantineRow{}
	for rows.Next() {
		r, err := scanQuarantine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SyncHubStore) ReleaseQuarantine(ctx context.Context, sellerID, id, actor string) (synchub.QuarantineRow, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE sync_quarantine
		SET status = 'RELEASED', released_at = now(), released_by = NULLIF($3, ''),
		    release_reason = 'Dilepas manual', updated_at = now()
		WHERE merchant_id = $1 AND id = $2::uuid AND status = 'ACTIVE'`, sellerID, id, truncateStr(actor, 100))
	if err != nil {
		return synchub.QuarantineRow{}, err
	}
	row, err := scanQuarantine(s.pool.QueryRow(ctx, quarantineSelect+` WHERE q.merchant_id = $1 AND q.id = $2::uuid`, sellerID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return row, repositories.ErrNotFound
	}
	if err == nil && tag.RowsAffected() == 0 && row.Status != "RELEASED" {
		return row, repositories.ErrConflict
	}
	return row, err
}
