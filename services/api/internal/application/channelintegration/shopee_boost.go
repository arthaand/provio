package channelintegration

import (
	"context"

	"sentrix/api/internal/infrastructure/providers/shopee"
)

// BoostedShopeeItems returns the items of one connected shop that are boosted now.
func (s *Service) BoostedShopeeItems(ctx context.Context, sellerID, channelAccountID string) ([]shopee.BoostedItem, error) {
	if channelAccountID == "" {
		return nil, ErrAccountNotFound
	}
	shop, err := s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, err
	}
	return shop.client.GetBoostedList(ctx, shop.auth)
}

// BoostShopeeItems boosts items of one connected shop.
func (s *Service) BoostShopeeItems(ctx context.Context, sellerID, channelAccountID string, itemIDs []int64) (shopee.BoostResult, error) {
	if channelAccountID == "" {
		return shopee.BoostResult{}, ErrAccountNotFound
	}
	shop, err := s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return shopee.BoostResult{}, err
	}
	return shop.client.BoostItems(ctx, shop.auth, itemIDs)
}
