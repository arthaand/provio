package postgres

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/ports/repositories"
)

// SellingPriceStore writes the selling price kept on each variant
// (attribute "selling_price", which the product pages and reports read).
type SellingPriceStore struct{ pool *pgxpool.Pool }

func NewSellingPriceStore(pool *pgxpool.Pool) *SellingPriceStore { return &SellingPriceStore{pool: pool} }

var _ repositories.VariantSellingPriceRepository = (*SellingPriceStore)(nil)

func (s *SellingPriceStore) UpdateVariantSellingPrices(ctx context.Context, merchantID string, items []repositories.VariantSellingPriceUpdate) (repositories.VariantSellingPriceResult, error) {
	out := repositories.VariantSellingPriceResult{NotFound: []string{}}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, it := range items {
			price := strconv.FormatFloat(it.SellingPrice, 'f', 0, 64)
			tag, err := tx.Exec(ctx, `
				UPDATE inventory.product_variants pv
				SET attributes = COALESCE(pv.attributes, '{}'::jsonb) || jsonb_build_object('selling_price', $5::text),
				    updated_at = now()
				FROM inventory.products p
				WHERE p.id = pv.product_id AND p.merchant_id = pv.merchant_id
				  AND pv.merchant_id = $1::uuid AND pv.status <> 'ARCHIVED'
				  AND (($2 <> '' AND pv.id::text = $2) OR ($3 <> '' AND upper(pv.sku) = upper($3))
				       OR ($4 <> '' AND upper(p.internal_sku) = upper($4)))`,
				merchantID, it.VariantID, it.SKU, it.ParentSKU, price)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				ref := it.VariantID
				if it.SKU != "" {
					ref = it.SKU
				} else if it.ParentSKU != "" {
					ref = it.ParentSKU
				}
				out.NotFound = append(out.NotFound, ref)
			}
			out.Updated += int(tag.RowsAffected())
		}
		return nil
	})
	return out, err
}
