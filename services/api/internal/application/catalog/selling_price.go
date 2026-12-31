package catalog

import (
	"context"
	"fmt"
	"math"
	"strings"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/ports/repositories"
)

// Selling price limits, the same as a marketplace listing price.
const (
	MinSellingPrice = 100
	MaxSellingPrice = 1_000_000_000
)

// SellingPriceService changes the selling price PROViO keeps for variants.
// Sending it to the marketplaces is a separate, confirmed step.
type SellingPriceService struct{ repo repositories.VariantSellingPriceRepository }

func NewSellingPriceService(repo repositories.VariantSellingPriceRepository) *SellingPriceService {
	return &SellingPriceService{repo: repo}
}

// Update validates and stores the prices (rounded to whole rupiah).
func (s *SellingPriceService) Update(ctx context.Context, merchantID string, items []repositories.VariantSellingPriceUpdate) (repositories.VariantSellingPriceResult, error) {
	empty := repositories.VariantSellingPriceResult{NotFound: []string{}}
	if len(items) == 0 || len(items) > 500 {
		return empty, fmt.Errorf("%w: send 1-500 prices", apperr.ErrInvalidInput)
	}
	for i := range items {
		it := &items[i]
		it.VariantID, it.SKU, it.ParentSKU = strings.TrimSpace(it.VariantID), strings.TrimSpace(it.SKU), strings.TrimSpace(it.ParentSKU)
		if it.VariantID == "" && it.SKU == "" && it.ParentSKU == "" {
			return empty, fmt.Errorf("%w: each price needs a variant_id, sku or parent_sku", apperr.ErrInvalidInput)
		}
		it.SellingPrice = math.Round(it.SellingPrice)
		if it.SellingPrice < MinSellingPrice || it.SellingPrice > MaxSellingPrice {
			return empty, fmt.Errorf("%w: harga jual harus antara Rp100 dan Rp1.000.000.000", apperr.ErrInvalidInput)
		}
	}
	return s.repo.UpdateVariantSellingPrices(ctx, merchantID, items)
}
