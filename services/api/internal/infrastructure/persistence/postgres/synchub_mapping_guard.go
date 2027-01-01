package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"PROVIO/api/internal/application/synchub"
)

// Checks shared by manual / bulk SKU mapping and mapping removal. They keep the two mapping tables
// consistent: channel_sku_mappings is what the SKU Mapping page shows, channel_product_mappings is what
// stock pushes follow. A listing must only receive stock while a mapping points at it.

// checkAccountStoreAccess refuses a channel account whose Seller Store is outside the caller's stores.
// An empty allowed list means the caller may use every store of the merchant.
func checkAccountStoreAccess(ctx context.Context, tx pgx.Tx, sellerID, accountID string, allowed []string) error {
	if len(allowed) == 0 {
		return nil
	}
	var storeID string
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(seller_store_id::text, '') FROM channel_accounts WHERE id = $1 AND merchant_id = $2`,
		accountID, sellerID).Scan(&storeID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return synchub.ErrChannelNotConnected
		}
		return err
	}
	if storeID == "" || !slices.Contains(allowed, storeID) {
		return synchub.ErrStoreAccessDenied
	}
	return nil
}

// resolveListing finds the imported marketplace listing (channel_product_variants) a mapping points at.
// With no variant ID it only succeeds when the product has exactly one variant row, so a variant product
// cannot be mapped at item level by mistake. It returns the listing's variant ID and SKU.
func resolveListing(ctx context.Context, tx pgx.Tx, sellerID, accountID, extProductID, extVariantID string) (string, string, error) {
	rows, err := tx.Query(ctx, `
		SELECT external_variant_id, COALESCE(external_sku, '')
		FROM channel_product_variants
		WHERE merchant_id = $1 AND channel_account_id = $2 AND external_product_id = $3
		  AND ($4 = '' OR external_variant_id = $4)
		ORDER BY external_variant_id
		LIMIT 50`, sellerID, accountID, extProductID, extVariantID)
	if err != nil {
		return "", "", err
	}
	type listing struct{ variantID, sku string }
	found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (listing, error) {
		var l listing
		err := r.Scan(&l.variantID, &l.sku)
		return l, err
	})
	if err != nil {
		return "", "", err
	}
	switch {
	case len(found) == 0:
		return "", "", fmt.Errorf("%w: produk %s varian %q belum ada di data listing akun ini (tarik ulang katalog marketplace)", synchub.ErrListingNotFound, extProductID, extVariantID)
	case extVariantID == "" && len(found) > 1:
		return "", "", fmt.Errorf("%w: produk %s punya %d varian", synchub.ErrListingVariantRequired, extProductID, len(found))
	}
	return found[0].variantID, found[0].sku, nil
}

// unlinkProductMapping stops stock pushes from a variant to one listing (the stock-side mirror of a
// removed or moved SKU mapping). Only the row that still follows that variant is touched.
func unlinkProductMapping(ctx context.Context, tx pgx.Tx, sellerID, accountID, extProductID, extVariantID, variantID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE channel_product_mappings
		SET mapping_status = 'UNLINKED', updated_at = now()
		WHERE merchant_id = $1 AND channel_account_id = $2
		  AND external_product_id = $3 AND external_variant_id = $4
		  AND variant_id = $5 AND mapping_status <> 'UNLINKED'`,
		sellerID, accountID, extProductID, extVariantID, variantID)
	return err
}

// writeMappingAudit records a mapping change; a failure aborts the change instead of being ignored.
func writeMappingAudit(ctx context.Context, tx pgx.Tx, sellerID, actorUserID, action, mappingID string, state []byte) error {
	var actor any
	if a := strings.TrimSpace(actorUserID); a != "" {
		actor = a
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
		VALUES ($1, $2, $3, 'USER', $4, 'channel_sku_mapping', $5, $6)`,
		synchub.NewUUIDv7(), sellerID, actor, action, mappingID, state)
	return err
}

// isUniqueViolation reports a unique-constraint error (a concurrent duplicate mapping).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation
}
