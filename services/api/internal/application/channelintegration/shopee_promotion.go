package channelintegration

import (
	"context"
	"time"

	"sentrix/api/internal/infrastructure/providers/shopee"
)

// Seller promotions of one connected Shopee shop.

func (s *Service) promoShop(ctx context.Context, sellerID, channelAccountID string) (shopeeShop, error) {
	if channelAccountID == "" {
		return shopeeShop{}, ErrAccountNotFound
	}
	return s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
}

// CreateShopeePromo creates a promotion; see shopee.Client.CreatePromo.
func (s *Service) CreateShopeePromo(ctx context.Context, sellerID, channelAccountID string, p shopee.Promo) (int64, []shopee.PromoFailure, error) {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return 0, nil, err
	}
	return shop.client.CreatePromo(ctx, shop.auth, p)
}

// UpdateShopeePromo changes a promotion; see shopee.Client.UpdatePromo.
func (s *Service) UpdateShopeePromo(ctx context.Context, sellerID, channelAccountID string, p shopee.Promo) error {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	return shop.client.UpdatePromo(ctx, shop.auth, p)
}

// EndShopeePromo stops a promotion, or deletes one that has not started.
func (s *Service) EndShopeePromo(ctx context.Context, sellerID, channelAccountID string, kind shopee.PromoKind, id int64, upcoming bool) error {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	return shop.client.EndPromo(ctx, shop.auth, kind, id, upcoming)
}

// ListShopeePromos returns the upcoming and running promotions of a kind.
func (s *Service) ListShopeePromos(ctx context.Context, sellerID, channelAccountID string, kind shopee.PromoKind) ([]shopee.Promo, error) {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, err
	}
	return shop.client.ListPromos(ctx, shop.auth, kind, s.now())
}

// ShopeeFlashSlots returns the flash sale sessions between from and to.
func (s *Service) ShopeeFlashSlots(ctx context.Context, sellerID, channelAccountID string, from, to time.Time) ([]shopee.FlashSlot, error) {
	shop, err := s.promoShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, err
	}
	return shop.client.FlashSlots(ctx, shop.auth, from, to)
}
