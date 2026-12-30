package channelintegration

import "context"

// BoostedShopeeItems returns the items of one connected shop that are boosted now.
func (s *shopeeMarketing) BoostedShopeeItems(ctx context.Context, sellerID, channelAccountID string) ([]ShopeeBoostedItem, error) {
	if channelAccountID == "" {
		return nil, ErrAccountNotFound
	}
	shop, err := s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, err
	}
	return shop.api.BoostedList(ctx, shop.auth)
}

// BoostShopeeItems boosts items of one connected shop.
func (s *shopeeMarketing) BoostShopeeItems(ctx context.Context, sellerID, channelAccountID string, itemIDs []int64) (ShopeeBoostResult, error) {
	if channelAccountID == "" {
		return ShopeeBoostResult{}, ErrAccountNotFound
	}
	shop, err := s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return ShopeeBoostResult{}, err
	}
	return shop.api.BoostItems(ctx, shop.auth, itemIDs)
}
