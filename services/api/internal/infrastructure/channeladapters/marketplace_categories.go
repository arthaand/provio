package channeladapters

import (
	"context"
	"strconv"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/infrastructure/providers/tiktok"
	"PROVIO/api/internal/ports/repositories"
)

// Marketplace category trees (channelintegration.ShopeeCategoryAPI and
// TikTokCategoryAPI), read in Indonesian.

// shopeeCategories is embedded in shopeeSession so the session type does not grow.
type shopeeCategories struct{ c *shopee.Client }

var (
	_ channelintegration.ShopeeCategoryAPI = (*shopeeSession)(nil)
	_ channelintegration.TikTokCategoryAPI = TikTokGateway{}
)

func (s shopeeCategories) GetMarketplaceCategories(ctx context.Context, a channelintegration.ShopeeShopAuth) ([]repositories.MarketplaceCategory, error) {
	list, err := s.c.GetCategories(ctx, shopee.ShopAuth{ShopID: a.ShopID, AccessToken: a.AccessToken}, "id")
	if err != nil {
		return nil, err
	}
	out := make([]repositories.MarketplaceCategory, 0, len(list))
	for _, c := range list {
		name := c.DisplayCategoryName
		if name == "" {
			name = c.OriginalCategoryName
		}
		parent := ""
		if c.ParentCategoryID > 0 {
			parent = strconv.FormatInt(c.ParentCategoryID, 10)
		}
		out = append(out, repositories.MarketplaceCategory{
			ID: strconv.FormatInt(c.CategoryID, 10), ParentID: parent, Name: name, IsLeaf: !c.HasChildren,
		})
	}
	return out, nil
}

// GetMarketplaceCategories reads the TikTok Shop category tree of the shop.
func (TikTokGateway) GetMarketplaceCategories(ctx context.Context, app channelintegration.TikTokAppConfig, auth channelintegration.TikTokShopAuth) ([]repositories.MarketplaceCategory, error) {
	list, err := tiktokClient(app).GetCategories(ctx, tiktok.ShopAuth{ShopID: auth.ShopID, ShopCipher: auth.ShopCipher, AccessToken: auth.AccessToken}, "id-ID")
	if err != nil {
		return nil, err
	}
	out := make([]repositories.MarketplaceCategory, 0, len(list))
	for _, c := range list {
		parent := c.ParentID
		if parent == "0" {
			parent = ""
		}
		out = append(out, repositories.MarketplaceCategory{ID: c.ID, ParentID: parent, Name: c.Name, IsLeaf: c.IsLeaf})
	}
	return out, nil
}
