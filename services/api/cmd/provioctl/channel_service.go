package main

import (
	"log/slog"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/channeladapters"
	"PROVIO/api/internal/infrastructure/netguard"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

// newChannelService builds the channel integration service with the same
// policies as the API (SSRF URL policy, marketplace integration switch).
func newChannelService(cfg channelintegration.ShopeeAppConfig, repo channelintegration.Repository, provider channelintegration.ShopeeProvider, logger *slog.Logger) *channelintegration.Service {
	return channelintegration.NewService(cfg, repo, provider, logger).
		WithShopeeGateway(channeladapters.NewShopeeGateway()).
		WithURLPolicy(netguard.ChannelURLPolicy{}).
		WithIntegrationSwitch(marketplaceguard.Enabled)
}
