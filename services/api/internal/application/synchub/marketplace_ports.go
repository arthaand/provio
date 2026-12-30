package synchub

import "context"

// MarketplaceAccountAuth carries the decrypted credentials of one connected
// marketplace account, resolved by the persistence layer for channel adapters.
type MarketplaceAccountAuth struct {
	ExternalShopID string
	ShopCipher     string
	AccessToken    string
}

// MarketplaceAuthResolver is the port adapters use to resolve those credentials.
type MarketplaceAuthResolver interface {
	ResolveMarketplaceAccountAuth(ctx context.Context, sellerID, channelCode, channelAccountID string) (MarketplaceAccountAuth, error)
}
