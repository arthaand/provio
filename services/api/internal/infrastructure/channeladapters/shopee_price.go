package channeladapters

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// PushVariantPrice sets the normal (original) price of one Shopee model, or of the item
// when it has no variations (v2.product.update_price).
func (a *ShopeeChannelAdapter) PushVariantPrice(ctx context.Context, sellerID, channelAccountID, externalProductID, externalVariantID string, price float64) error {
	if a.deps == nil {
		return fmt.Errorf("shopee adapter not configured")
	}
	itemID, err := strconv.ParseInt(strings.TrimSpace(externalProductID), 10, 64)
	if err != nil || itemID <= 0 {
		return fmt.Errorf("listing Shopee tidak punya item_id yang valid")
	}
	modelID, _ := strconv.ParseInt(strings.TrimSpace(externalVariantID), 10, 64)
	client, auth, err := a.deps.BuildLiveShopeeClient(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	return client.UpdatePrice(ctx, auth, shopee.UpdatePriceRequest{
		ItemID:    itemID,
		PriceList: []shopee.UpdatePriceItem{{ModelID: max(int64(0), modelID), OriginalPrice: price}},
	})
}
