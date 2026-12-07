package insight

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ProductCostRow is one variant HPP of insight.product_cost (written by the
// batch from the SENTRIX variant cost price or the latest PO unit cost). Fee
// rates are fractions (0.089 = 8.9%), as the Profit Calculator expects.
type ProductCostRow struct {
	ID                        int64   `json:"id"`
	Code                      string  `json:"code"`
	Name                      string  `json:"name"`
	ParentSKU                 string  `json:"parent_sku"`
	VariationSKU              string  `json:"variation_sku"`
	Cogs                      float64 `json:"cogs"`
	AdminFeePct               float64 `json:"admin_fee_pct"`
	PromoServiceFeePct        float64 `json:"promo_service_fee_pct"`
	FreeShippingServiceFeePct float64 `json:"free_shipping_service_fee_pct"`
	Notes                     string  `json:"notes"`
}

// ProductCosts lists the merchant's variant HPP, read only, filtered by name
// or SKU, in name order.
func (m *Module) ProductCosts(ctx context.Context, merchantID, search string, limit, offset int) ([]ProductCostRow, int, error) {
	const where = `WHERE merchant_id = $1 AND is_active AND source = 'SENTRIX'
		  AND ($2 = '' OR name ILIKE '%' || $2 || '%' OR variation_sku ILIKE '%' || $2 || '%' OR parent_sku ILIKE '%' || $2 || '%')`
	var total int
	if err := m.pool.QueryRow(ctx, `SELECT count(*) FROM insight.product_cost `+where, merchantID, search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count product costs: %w", err)
	}
	rows, err := m.pool.Query(ctx, `
		SELECT id, COALESCE(code, ''), COALESCE(name, ''), COALESCE(parent_sku, ''), COALESCE(variation_sku, ''),
		       COALESCE(cogs, 0)::float8, COALESCE(admin_fee_pct, 0)::float8 / 100,
		       COALESCE(promo_service_fee_pct, 0)::float8 / 100, COALESCE(free_shipping_service_fee_pct, 0)::float8 / 100,
		       COALESCE(notes, '')
		FROM insight.product_cost `+where+`
		ORDER BY name, variation_sku LIMIT $3 OFFSET $4`, merchantID, search, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list product costs: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ProductCostRow, error) {
		var p ProductCostRow
		err := r.Scan(&p.ID, &p.Code, &p.Name, &p.ParentSKU, &p.VariationSKU, &p.Cogs, &p.AdminFeePct,
			&p.PromoServiceFeePct, &p.FreeShippingServiceFeePct, &p.Notes)
		return p, err
	})
	return list, total, err
}
