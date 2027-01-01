package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/ports/repositories"
)

// UpdateProduct edits a master product and its variants in one transaction. Rows are matched on the
// merchant too, so a product or variant of another tenant is never touched (not found instead).
func (s *StockStore) UpdateProduct(ctx context.Context, merchantID, productID string, in repositories.ProductUpdate) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE products
			SET name = $3, brand = $4, barcode = $5, category = $6, subcategory = $7,
			    category_id = $8::uuid, subcategory_id = $9::uuid, category_code = $10,
			    uom = $11, image_url = $12, status = $13, updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			productID, merchantID, in.Name, nullStr(in.Brand), nullStr(in.Barcode), nullStr(in.Category),
			nullStr(in.Subcategory), nullStr(in.CategoryID), nullStr(in.SubcategoryID), nullStr(in.CategoryCode),
			in.UOM, nullStr(in.ImageURL), in.Status)
		if err != nil {
			return mapError("product", err)
		}
		if tag.RowsAffected() == 0 {
			return repositories.ErrNotFound
		}
		for _, v := range in.Variants {
			attrs := []byte("{}")
			if v.Attributes != nil {
				attrs, _ = json.Marshal(v.Attributes)
			}
			tag, err := tx.Exec(ctx, `
				UPDATE product_variants
				SET barcode = $4, image_url = $5, attributes = $6, unit = $7,
				    weight_grams = $8, length_mm = $9, width_mm = $10, height_mm = $11, updated_at = now()
				WHERE id = $1::uuid AND product_id = $2::uuid AND merchant_id = $3`,
				v.ID, productID, merchantID, nullStr(v.Barcode), nullStr(v.ImageURL), attrs, v.Unit,
				v.WeightGrams, v.LengthMM, v.WidthMM, v.HeightMM)
			if err != nil {
				return mapError("variant", err)
			}
			if tag.RowsAffected() == 0 {
				return repositories.ErrNotFound
			}
		}
		return nil
	})
}
