// Package bootstrap builds the services cmd/api and cmd/worker share, so both
// binaries assemble them the same way (architecture review R7, composition
// root). It is the only place besides cmd that wires concrete adapters to the
// application layer.
package bootstrap

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/infrastructure/channeladapters"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/netguard"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// Channels is the channel integration wiring.
type Channels struct {
	Service      *channelintegration.Service
	Credentials  *postgres.CredentialStore // nil when the vault keys are not set
	ShopeeClient *shopee.Client            // nil unless env partner credentials are set
}

// ChannelIntegration builds the credential vault, the Shopee client (when env
// partner credentials exist) and the channel integration service with its
// policies (SSRF URL policy, marketplace integration switch).
func ChannelIntegration(pool *pgxpool.Pool, logger *slog.Logger) (Channels, error) {
	var out Channels
	activeKey := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"))
	rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if activeKey != "" && rawKeys != "" {
		keys, err := crypto.ParseKeys(rawKeys)
		if err != nil {
			return out, fmt.Errorf("credential vault keys: %w", err)
		}
		vault, err := crypto.NewVault(activeKey, keys)
		if err != nil {
			return out, fmt.Errorf("credential vault: %w", err)
		}
		out.Credentials = postgres.NewCredentialStore(pool, vault)
	} else {
		logger.Warn("PROVIO_CREDENTIAL_ACTIVE_KEY or PROVIO_CREDENTIAL_KEYS not set; encrypted token storage disabled")
	}

	shopeeCfg := shopee.LoadConfigFromEnv()
	var provider channelintegration.ShopeeProvider
	switch {
	case shopeeCfg.Configured():
		signer, err := shopee.NewSigner(shopeeCfg.PartnerID, shopeeCfg.PartnerKey())
		if err != nil {
			return out, fmt.Errorf("shopee signer: %w", err)
		}
		client, err := shopee.NewClient(shopeeCfg.ActiveBaseURL(), nil, signer)
		if err != nil {
			return out, fmt.Errorf("shopee client: %w", err)
		}
		out.ShopeeClient = client
		provider = channelintegration.LiveShopeeProvider{Client: client, Signer: signer}
		logger.Info("Shopee Open Platform integration configured",
			"partner_id", shopeeCfg.PartnerID, "env", shopeeCfg.Environment,
			"base_url", shopeeCfg.ActiveBaseURL(), "callback_url", shopeeCfg.CallbackURL)
	case shopeeCfg.Disabled:
		logger.Info("Shopee Open Platform integration disabled by environment (SHOPEE_ENABLED=false)")
	default:
		logger.Info("Shopee Open Platform partner credentials not yet set; configuration inspectable, OAuth awaits SHOPEE_PARTNER_ID & SHOPEE_PARTNER_KEY")
	}

	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), out.Credentials)
	out.Service = channelintegration.NewService(shopeeCfg, repo, provider, logger).
		WithLoopaSupport(channeladapters.NewLoopaGateway(), repo, nil).
		WithTikTokSupport(repo, channeladapters.NewTikTokGateway()).
		WithShopifySupport(repo, channeladapters.NewShopifyGateway()).
		WithIntegrationSwitch(marketplaceguard.Enabled).
		WithURLPolicy(netguard.ChannelURLPolicy{})
	return out, nil
}

// SyncHub builds the Synchronization Hub with every channel adapter and the
// marketplace integration switch.
func SyncHub(pool *pgxpool.Pool, ch Channels, logger *slog.Logger) *synchub.Service {
	auth := postgres.NewMarketplaceAuthStore(pool, ch.Credentials)
	return synchub.NewService(
		postgres.NewSyncHubStore(pool),
		channeladapters.Default(ch.Service, auth),
		logger,
	).WithIntegrationSwitch(marketplaceguard.Enabled)
}
