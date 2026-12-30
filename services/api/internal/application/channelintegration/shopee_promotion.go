package channelintegration

import (
	"context"
	"time"
)

// Seller promotions of one connected Shopee shop.

func (s *shopeeMarketing) promoShop(ctx context.Context, sellerID, channelAccountID string) (shopeeShop, error) {
	if channelAccountID == "" {
		return shopeeShop{}, ErrAccountNotFound
	}
	return s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
}

// CreateShopeePromo creates a promotion; see ShopeeMarketingAPI.CreatePromo.
func (s *shopeeMarketing) CreateShopeePromo(ctx context.Context, sellerID, channelAccountID string, p ShopeePromo) (int64, []ShopeePromoFailure, error) {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return 0, nil, err
	}
	return shop.api.CreatePromo(ctx, shop.auth, p)
}

// UpdateShopeePromo changes a promotion; see ShopeeMarketingAPI.UpdatePromo.
func (s *shopeeMarketing) UpdateShopeePromo(ctx context.Context, sellerID, channelAccountID string, p ShopeePromo) error {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	return shop.api.UpdatePromo(ctx, shop.auth, p)
}

// EndShopeePromo stops a promotion, or deletes one that has not started.
func (s *shopeeMarketing) EndShopeePromo(ctx context.Context, sellerID, channelAccountID string, kind ShopeePromoKind, id int64, upcoming bool) error {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	return shop.api.EndPromo(ctx, shop.auth, kind, id, upcoming)
}

// ListShopeePromos returns the upcoming and running promotions of a kind.
func (s *shopeeMarketing) ListShopeePromos(ctx context.Context, sellerID, channelAccountID string, kind ShopeePromoKind) ([]ShopeePromo, error) {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, err
	}
	return shop.api.ListPromos(ctx, shop.auth, kind, s.now())
}

// ShopeeFlashSlots returns the flash sale sessions between from and to.
func (s *shopeeMarketing) ShopeeFlashSlots(ctx context.Context, sellerID, channelAccountID string, from, to time.Time) ([]ShopeeFlashSlot, error) {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, err
	}
	return shop.api.FlashSlots(ctx, shop.auth, from, to)
}
