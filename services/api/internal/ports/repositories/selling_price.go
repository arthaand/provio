package repositories

import "context"

// VariantSellingPriceUpdate sets the selling price PROViO keeps for a variant
// (by id or SKU), or for every variant of a parent SKU.
type VariantSellingPriceUpdate struct {
	VariantID    string  `json:"variant_id,omitempty"`
	SKU          string  `json:"sku,omitempty"`
	ParentSKU    string  `json:"parent_sku,omitempty"`
	SellingPrice float64 `json:"selling_price"`
}

type VariantSellingPriceResult struct {
	Updated  int      `json:"updated"`
	NotFound []string `json:"not_found"`
}

// VariantSellingPriceRepository stores variant selling prices.
type VariantSellingPriceRepository interface {
	UpdateVariantSellingPrices(ctx context.Context, merchantID string, items []VariantSellingPriceUpdate) (VariantSellingPriceResult, error)
}
