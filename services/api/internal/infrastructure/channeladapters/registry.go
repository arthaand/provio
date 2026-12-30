// Package channeladapters holds the concrete marketplace adapters behind the
// synchub.ChannelAdapter port (Shopee, Loopa, TikTok Shop, Tokopedia, Shopify).
// The application layer only knows the port; the composition root builds the
// adapter set with Default.
package channeladapters

import (
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/infrastructure/providers/shopify"
	"PROVIO/api/internal/infrastructure/providers/tiktok"
	"PROVIO/api/internal/infrastructure/providers/tokopedia"
)

// ChannelServiceDeps is what the Shopee and Loopa adapters need from the
// channel integration service (credentials, live clients, catalog sync).
type ChannelServiceDeps interface {
	ShopeeAdapterDeps
	LoopaAdapterDeps
}

// Default builds the adapters for every supported channel.
func Default(channelSvc ChannelServiceDeps, auth synchub.MarketplaceAuthResolver) []synchub.ChannelAdapter {
	return []synchub.ChannelAdapter{
		NewShopeeChannelAdapter(channelSvc),
		NewLoopaChannelAdapter(channelSvc),
		NewTikTokShopChannelAdapter(tiktok.NewClient(tiktok.LoadConfigFromEnv()), auth),
		NewTokopediaChannelAdapter(tokopedia.NewClient(tokopedia.LoadConfigFromEnv()), auth),
		NewShopifyChannelAdapter(shopify.NewClient(shopify.LoadConfigFromEnv()), auth),
	}
}
