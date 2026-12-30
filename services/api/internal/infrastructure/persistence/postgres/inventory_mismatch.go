package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Channel catalog syncs (Shopee, Loopa) report the stock each channel shows.
// PROVIO is the source of truth for stock, so a channel figure never changes
// PROVIO balances (audit F-01/F-03). A difference is recorded instead as an
// OPEN sync_conflicts row of type INVENTORY_MISMATCH, which a user reviews in
// Sync Hub: KEEP_PROVIO (the next push corrects the channel) or MANUAL_REVIEW
// (then correct the physical stock through a stock adjustment or opname).
// USE_SOURCE is refused for inventory conflicts (ErrInventoryAuthority).

const inventoryMismatchType = "INVENTORY_MISMATCH"

// PROVIOAvailable is the quantity PROVIO pushes to channels for a variant,
// computed exactly like the sync engine (see InventoryPushTarget).
func PROVIOAvailable(ctx context.Context, tx pgx.Tx, merchantID, variantID string) (int, error) {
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

// recordInventoryMismatch compares the channel's available stock with PROVIO.
// Equal: any OPEN mismatch for the variant on that channel account is closed.
// Different: the OPEN mismatch is updated with the latest figures, or created.
func recordInventoryMismatch(ctx context.Context, tx pgx.Tx, m inventoryMismatch) error {
	PROVIO, err := PROVIOAvailable(ctx, tx, m.MerchantID, m.VariantID)
	if err != nil {
		return fmt.Errorf("PROVIO available %s: %w", m.InternalSKU, err)
	}
	if PROVIO == m.ChannelAvailable {
		_, err := tx.Exec(ctx, `
			UPDATE sync_conflicts
			SET status = 'RESOLVED', resolution_strategy = 'AUTO_MATCHED',
			    resolution_note = 'Stok channel kembali sama dengan PROVIO',
			    resolved_at = now(), updated_at = now()
			WHERE merchant_id = $1 AND channel_account_id = $2 AND variant_id = $3
			  AND conflict_type = $4 AND status IN ('OPEN', 'MANUAL_REVIEW')`,
			m.MerchantID, m.ChannelAccountID, m.VariantID, inventoryMismatchType)
		return err
	}

	sv, _ := json.Marshal(PROVIO)
	src, _ := json.Marshal(m.ChannelAvailable)
	detail, _ := json.Marshal(map[string]any{
		"difference": m.ChannelAvailable - PROVIO,
		"note":       "Channel melaporkan stok berbeda dari PROVIO. Stok PROVIO tidak diubah.",
	})
	tag, err := tx.Exec(ctx, `
		UPDATE sync_conflicts
		SET PROVIO_value = $5, source_value = $6, detail = $7, updated_at = now()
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
		     PROVIO_value, source_value, detail, status)
		VALUES (uuid_generate_v7(), $1, $2, $3, NULLIF($4, '')::uuid, $5,
		        $6, NULLIF($7, ''), NULLIF($8, ''), $9, 'available_stock',
		        $10, $11, $12, 'OPEN')`,
		m.MerchantID, m.ChannelAccountID, m.ChannelCode, m.ProductID, m.VariantID,
		m.InternalSKU, m.ExternalSKU, m.ProductName, inventoryMismatchType, sv, src, detail)
	return err
}

