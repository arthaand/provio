package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Channel catalog syncs (Shopee, Loopa) report the stock each channel shows.
// SENTRIX is the source of truth for stock, so a channel figure never changes
// SENTRIX balances (audit F-01/F-03). A difference is recorded instead as an
// OPEN sync_conflicts row of type INVENTORY_MISMATCH, which a user reviews in
// Sync Hub: KEEP_SENTRIX (the next push corrects the channel) or MANUAL_REVIEW
// (then correct the physical stock through a stock adjustment or opname).
// USE_SOURCE is refused for inventory conflicts (ErrInventoryAuthority).

const inventoryMismatchType = "INVENTORY_MISMATCH"

// sentrixAvailable is the quantity SENTRIX pushes to channels for a variant,
// computed exactly like the sync engine (see InventoryPushTarget).
func sentrixAvailable(ctx context.Context, tx pgx.Tx, merchantID, variantID string) (int, error) {
	var phys, resv, safe int
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(GREATEST(0, ib.on_hand - ib.quarantined)), 0),
		       COALESCE(SUM(ib.reserved), 0),
		       COALESCE(MAX(GREATEST(ib.safety_stock, pv.safety_stock)), 0)
		FROM product_variants pv
		LEFT JOIN inventory_balances ib ON ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id AND ib.seller_store_id IS NULL
		WHERE pv.id = $1 AND pv.merchant_id = $2`, variantID, merchantID).Scan(&phys, &resv, &safe)
	if err != nil {
		return 0, err
	}
	return max(0, phys-resv-safe), nil
}

// inventoryMismatch describes one channel stock observation.
type inventoryMismatch struct {
	MerchantID       string
	ChannelCode      string // SHOPEE | LOOPA
	ChannelAccountID string
	ProductID        string
	VariantID        string
	InternalSKU      string
	ExternalSKU      string
	ProductName      string
	ChannelAvailable int
}

// recordInventoryMismatch compares the channel's available stock with SENTRIX.
// Equal: any OPEN mismatch for the variant on that channel account is closed.
// Different: the OPEN mismatch is updated with the latest figures, or created.
func recordInventoryMismatch(ctx context.Context, tx pgx.Tx, m inventoryMismatch) error {
	sentrix, err := sentrixAvailable(ctx, tx, m.MerchantID, m.VariantID)
	if err != nil {
		return fmt.Errorf("sentrix available %s: %w", m.InternalSKU, err)
	}
	if sentrix == m.ChannelAvailable {
		_, err := tx.Exec(ctx, `
			UPDATE sync_conflicts
			SET status = 'RESOLVED', resolution_strategy = 'AUTO_MATCHED',
			    resolution_note = 'Stok channel kembali sama dengan SENTRIX',
			    resolved_at = now(), updated_at = now()
			WHERE merchant_id = $1 AND channel_account_id = $2 AND variant_id = $3
			  AND conflict_type = $4 AND status IN ('OPEN', 'MANUAL_REVIEW')`,
			m.MerchantID, m.ChannelAccountID, m.VariantID, inventoryMismatchType)
		return err
	}

	sv, _ := json.Marshal(sentrix)
	src, _ := json.Marshal(m.ChannelAvailable)
	detail, _ := json.Marshal(map[string]any{
		"difference": m.ChannelAvailable - sentrix,
		"note":       "Channel melaporkan stok berbeda dari SENTRIX. Stok SENTRIX tidak diubah.",
	})
	tag, err := tx.Exec(ctx, `
		UPDATE sync_conflicts
		SET sentrix_value = $5, source_value = $6, detail = $7, updated_at = now()
		WHERE merchant_id = $1 AND channel_account_id = $2 AND variant_id = $3
		  AND conflict_type = $4 AND status IN ('OPEN', 'MANUAL_REVIEW')`,
		m.MerchantID, m.ChannelAccountID, m.VariantID, inventoryMismatchType, sv, src, detail)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO sync_conflicts
		    (id, merchant_id, channel_account_id, channel_code, product_id, variant_id,
		     internal_sku, external_sku, product_name, conflict_type, field_name,
		     sentrix_value, source_value, detail, status)
		VALUES (uuid_generate_v7(), $1, $2, $3, NULLIF($4, '')::uuid, $5,
		        $6, NULLIF($7, ''), NULLIF($8, ''), $9, 'available_stock',
		        $10, $11, $12, 'OPEN')`,
		m.MerchantID, m.ChannelAccountID, m.ChannelCode, m.ProductID, m.VariantID,
		m.InternalSKU, m.ExternalSKU, m.ProductName, inventoryMismatchType, sv, src, detail)
	return err
}

// EnsureInventoryAuthoritySchema applies migration 0029 (idempotent). At each
// start it also cancels scheduled jobs left over for more than 30 minutes.
func EnsureInventoryAuthoritySchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		ALTER TABLE sync_conflicts DROP CONSTRAINT IF EXISTS sync_conflicts_resolution_strategy_check;
		ALTER TABLE sync_conflicts ADD CONSTRAINT sync_conflicts_resolution_strategy_check
		    CHECK (resolution_strategy IS NULL OR resolution_strategy IN ('KEEP_SENTRIX', 'USE_SOURCE', 'MANUAL_REVIEW', 'AUTO_MATCHED'));
		CREATE UNIQUE INDEX IF NOT EXISTS sync_conflicts_open_inventory_uq
		    ON sync_conflicts (merchant_id, channel_account_id, variant_id)
		    WHERE conflict_type = 'INVENTORY_MISMATCH' AND status IN ('OPEN', 'MANUAL_REVIEW');
		-- F-02: the scheduler stacked FULL jobs (8,121 items each) faster than they
		-- finished, delaying order-driven (EVENT) pushes for hours. The backlog is
		-- cancelled (the scheduler enqueues a fresh FULL push on its next tick) and at
		-- most one scheduled job per merchant may be active from now on.
		UPDATE sync_job_items i SET status = 'CANCELLED', updated_at = now()
		FROM sync_jobs j
		WHERE i.job_id = j.id AND i.status = 'PENDING'
		  AND j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
		  AND j.created_at < now() - interval '30 minutes';
		UPDATE sync_jobs SET status = 'CANCELLED', finished_at = now(), locked_until = NULL, updated_at = now()
		WHERE trigger_type = 'SCHEDULED' AND status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
		  AND created_at < now() - interval '30 minutes';
		-- Concurrent ticks (several API instances) leave only the newest active job.
		UPDATE sync_job_items i SET status = 'CANCELLED', updated_at = now()
		FROM sync_jobs j
		WHERE i.job_id = j.id AND i.status = 'PENDING'
		  AND j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
		  AND EXISTS (SELECT 1 FROM sync_jobs n WHERE n.merchant_id = j.merchant_id AND n.trigger_type = 'SCHEDULED'
		              AND n.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED') AND (n.created_at, n.id) > (j.created_at, j.id));
		UPDATE sync_jobs j SET status = 'CANCELLED', finished_at = now(), locked_until = NULL, updated_at = now()
		WHERE j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
		  AND EXISTS (SELECT 1 FROM sync_jobs n WHERE n.merchant_id = j.merchant_id AND n.trigger_type = 'SCHEDULED'
		              AND n.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED') AND (n.created_at, n.id) > (j.created_at, j.id));
		CREATE UNIQUE INDEX IF NOT EXISTS sync_jobs_one_active_scheduled_uq
		    ON sync_jobs (merchant_id)
		    WHERE trigger_type = 'SCHEDULED' AND status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED');`)
	return err
}
