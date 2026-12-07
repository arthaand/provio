// Package catalog implements product mapping use cases (Shopee variation -> Loopa variant).
package catalog

import (
	"context"
	"fmt"
	"strconv"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/domain/mapping"
	"sentrix/api/internal/ports/repositories"
)

const (
	MaxBatchSize     = 500
	shopeeProvider   = "SHOPEE"
	defaultListLimit = 50
	maxListLimit     = 200
)

type MappingService struct {
	repo repositories.MappingRepository
}

func NewMappingService(repo repositories.MappingRepository) *MappingService {
	return &MappingService{repo: repo}
}

// CreateVariantMappings validates and stores a batch of variant mappings for one
// Shopee store. The Shopee shop ID is taken from the store, never from the client.
func (s *MappingService) CreateVariantMappings(ctx context.Context, merchantID, storeID string, batch []mapping.VariantMapping) error {
	if len(batch) == 0 {
		return fmt.Errorf("%w: batch is empty", apperr.ErrInvalidInput)
	}
	if len(batch) > MaxBatchSize {
		return fmt.Errorf("%w: batch exceeds %d items", apperr.ErrInvalidInput, MaxBatchSize)
	}

	store, err := s.repo.GetStore(ctx, merchantID, storeID)
	if err != nil {
		return err
	}
	if store.ProviderCode != shopeeProvider {
		return fmt.Errorf("%w: store is not a Shopee store", apperr.ErrInvalidInput)
	}
	shopID, err := strconv.ParseInt(store.ExternalStoreID, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: store external id is not numeric", apperr.ErrInvalidInput)
	}

	items := make([]mapping.VariantMapping, len(batch))
	copy(items, batch)
	for i := range items {
		items[i].Shopee.ShopID = shopID
	}

	if issues := mapping.ValidateBatch(items); len(issues) > 0 {
		return &apperr.ValidationError{Issues: issues}
	}
	return s.repo.CreateVariantMappings(ctx, merchantID, storeID, items)
}

func (s *MappingService) ListVariantMappings(ctx context.Context, merchantID string, limit int) ([]repositories.VariantMappingRow, error) {
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	return s.repo.ListVariantMappings(ctx, merchantID, limit)
}
