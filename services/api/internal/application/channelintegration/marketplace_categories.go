package channelintegration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"PROVIO/api/internal/ports/repositories"
)

// ShopeeCategoryAPI reads Shopee's category tree. Sessions that support it
// implement it next to ShopeeSession.
type ShopeeCategoryAPI interface {
	GetMarketplaceCategories(ctx context.Context, auth ShopeeShopAuth) ([]repositories.MarketplaceCategory, error)
}

// TikTokCategoryAPI reads a TikTok Shop category tree. Gateways that support
// it implement it next to TikTokGateway.
type TikTokCategoryAPI interface {
	GetMarketplaceCategories(ctx context.Context, app TikTokAppConfig, auth TikTokShopAuth) ([]repositories.MarketplaceCategory, error)
}

// FetchMarketplaceCategories reads the category tree of a marketplace through
// one connected store of the seller. It returns the channel code and the
// categories without paths (catalog.WithCategoryPaths fills them).
func (s *Service) FetchMarketplaceCategories(ctx context.Context, sellerID, channelAccountID string) (string, []repositories.MarketplaceCategory, error) {
	if !s.integrationEnabled() {
		return "", nil, ErrIntegrationDisabled
	}
	account, err := s.connectedAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return "", nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	switch account.ChannelCode {
	case "SHOPEE":
		shops, err := s.connectedShopeeShops(ctx, sellerID)
		if err != nil {
			return "", nil, err
		}
		for _, shop := range shops {
			if shop.acc.ChannelAccountID != account.ID {
				continue
			}
			api, ok := shop.api.(ShopeeCategoryAPI)
			if !ok {
				return "", nil, fmt.Errorf("%w: Shopee", ErrMediaUnsupported)
			}
			items, err := api.GetMarketplaceCategories(ctx, shop.auth)
			return "SHOPEE", items, err
		}
		return "", nil, fmt.Errorf("%w: token toko Shopee %s tidak tersedia, sambungkan ulang", ErrInvalidInput, account.ShopName)
	case "TIKTOK_SHOP":
		items, err := s.fetchTikTokCategories(ctx, sellerID, account.ID)
		return "TIKTOK_SHOP", items, err
	}
	return "", nil, fmt.Errorf("%w: %s", ErrMediaUnsupported, account.ChannelName)
}

// connectedAccount finds a CONNECTED channel account of the seller.
func (s *Service) connectedAccount(ctx context.Context, sellerID, channelAccountID string) (ChannelAccountView, error) {
	id := strings.TrimSpace(channelAccountID)
	if id == "" {
		return ChannelAccountView{}, fmt.Errorf("%w: pilih toko marketplace", ErrInvalidInput)
	}
	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return ChannelAccountView{}, err
	}
	for _, a := range accounts {
		if a.ID != id {
			continue
		}
		if a.ConnectionStatus != "CONNECTED" {
			return ChannelAccountView{}, fmt.Errorf("%w: toko %s belum terkoneksi", ErrInvalidInput, a.ShopName)
		}
		return a, nil
	}
	return ChannelAccountView{}, fmt.Errorf("%w: toko marketplace tidak ditemukan", ErrInvalidInput)
}

func (s *tiktokChannel) fetchTikTokCategories(ctx context.Context, sellerID, accountID string) ([]repositories.MarketplaceCategory, error) {
	s.mu.RLock()
	tRepo := s.tiktokRepo
	s.mu.RUnlock()
	if tRepo == nil {
		return nil, ErrCredentialStoreDisabled
	}
	api, ok := s.tiktokGW.(TikTokCategoryAPI)
	if !ok {
		return nil, fmt.Errorf("%w: TikTok Shop", ErrMediaUnsupported)
	}
	cfg, _, _, err := s.resolveTikTokConfig(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	if !cfg.Configured() {
		return nil, ErrTikTokNotConfigured
	}
	intStoreID, _, shopID, shopCipher, err := tRepo.GetTikTokRefreshToken(ctx, sellerID, accountID)
	if err != nil {
		return nil, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, intStoreID)
	if err != nil {
		return nil, err
	}
	return api.GetMarketplaceCategories(ctx, cfg, TikTokShopAuth{ShopID: shopID, ShopCipher: shopCipher, AccessToken: cred.AccessToken})
}
