package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/synchub"
	chcode "PROVIO/api/internal/domain/channel"
	"PROVIO/api/internal/ports/repositories"
)

// MarketplaceAuthStore resolves external shop identifiers and decrypted OAuth tokens
// for marketplace adapters (TikTok Shop, Tokopedia) from channel_accounts + integration_credentials.
type MarketplaceAuthStore struct {
	pool  *pgxpool.Pool
	creds *CredentialStore
}

func NewMarketplaceAuthStore(pool *pgxpool.Pool, creds *CredentialStore) *MarketplaceAuthStore {
	return &MarketplaceAuthStore{pool: pool, creds: creds}
}

func (s *MarketplaceAuthStore) ResolveMarketplaceAccountAuth(
	ctx context.Context,
	sellerID, channelCode, channelAccountID string,
) (synchub.MarketplaceAccountAuth, error) {
	if s == nil || s.pool == nil {
		return synchub.MarketplaceAccountAuth{}, synchub.ErrChannelNotConnected
	}

	var (
		integrationStoreID string
		externalStoreID    string
		accountIdent       string
	)
	ch := chcode.Normalize(channelCode)
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(ca.integration_store_id::text, ''),
		       COALESCE(ist.external_store_id, ''),
		       COALESCE(ca.account_identifier, '')
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		WHERE ca.id = $1
		  AND ca.merchant_id = $2
		  AND sc.code = $3
		  AND ca.connection_status = 'CONNECTED'`,
		channelAccountID, sellerID, ch,
	).Scan(&integrationStoreID, &externalStoreID, &accountIdent)
	if errors.Is(err, pgx.ErrNoRows) {
		return synchub.MarketplaceAccountAuth{}, synchub.ErrChannelNotConnected
	}
	if err != nil {
		return synchub.MarketplaceAccountAuth{}, fmt.Errorf("resolve marketplace account %s: %w", channelAccountID, err)
	}

	if externalStoreID == "" {
		externalStoreID = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(accountIdent, "shop_id:"), "store_id:"), "shopify:")
	}

	out := synchub.MarketplaceAccountAuth{
		ExternalShopID: strings.TrimSpace(externalStoreID),
	}

	if strings.HasPrefix(accountIdent, "cipher:") {
		out.ShopCipher = strings.TrimSpace(strings.TrimPrefix(accountIdent, "cipher:"))
	}
	if strings.HasPrefix(accountIdent, "shopify:") {
		out.ExternalShopID = strings.TrimSpace(strings.TrimPrefix(accountIdent, "shopify:"))
	}
	if s.creds != nil && integrationStoreID != "" {
		cred, cErr := s.creds.GetShopCredential(ctx, sellerID, integrationStoreID)
		switch {
		case cErr == nil:
			out.AccessToken = strings.TrimSpace(cred.AccessToken)
		case !errors.Is(cErr, repositories.ErrNotFound):
			// A database or decryption failure is not proof the account lost
			// its authorisation: fail this call without expiring the account.
			return synchub.MarketplaceAccountAuth{}, fmt.Errorf("read credential for account %s: %w", channelAccountID, cErr)
		}
	}

	if out.AccessToken == "" && allowEnvChannelTokens() {
		// Local demos only: never active outside PROVIO_ENV=development.
		switch ch {
		case "TIKTOK", "TIKTOK_SHOP":
			out.AccessToken = strings.TrimSpace(os.Getenv("TIKTOK_ACCESS_TOKEN"))
			if out.ShopCipher == "" {
				out.ShopCipher = strings.TrimSpace(os.Getenv("TIKTOK_SHOP_CIPHER"))
			}
		case "SHOPIFY":
			out.AccessToken = strings.TrimSpace(os.Getenv("SHOPIFY_ACCESS_TOKEN"))
		}
		if out.AccessToken != "" {
			slog.Default().Warn("using channel access token from environment (development only)",
				"channel", ch, "channel_account_id", channelAccountID)
		}
	}

	// Tokopedia falls back to the app's client-credentials token in its client,
	// which only reaches shops authorised to this app. TikTok Shop and Shopify
	// need the account's own token: without it the account must be reconnected,
	// never served with another shop's credentials.
	if out.AccessToken == "" && ch != "TOKOPEDIA" {
		s.markAccountExpired(ctx, sellerID, channelAccountID)
		return synchub.MarketplaceAccountAuth{}, synchub.ErrChannelNotConnected
	}

	return out, nil
}

// allowEnvChannelTokens enables the env-token fallback for local demos. It
// needs both PROVIO_ENV=development and PROVIO_ALLOW_ENV_CHANNEL_TOKENS=true.
func allowEnvChannelTokens() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("PROVIO_ENV")), "development") &&
		strings.EqualFold(strings.TrimSpace(os.Getenv("PROVIO_ALLOW_ENV_CHANNEL_TOKENS")), "true")
}

// markAccountExpired flags an account whose credentials are missing or
// unreadable so the UI asks the seller to reconnect it.
func (s *MarketplaceAuthStore) markAccountExpired(ctx context.Context, sellerID, channelAccountID string) {
	if _, err := s.pool.Exec(ctx, `
		UPDATE channel_accounts
		SET connection_status = 'EXPIRED', updated_at = now()
		WHERE id = $1 AND merchant_id = $2 AND connection_status = 'CONNECTED'`,
		channelAccountID, sellerID); err != nil {
		slog.Default().Warn("mark channel account expired failed", "channel_account_id", channelAccountID, "err", err)
	}
}

// EnsureOmnichannelProvidersSchema ensures TIKTOK_SHOP, TOKOPEDIA, and SHOPIFY rows exist in
// integration_providers and sales_channels idempotently.
func EnsureOmnichannelProvidersSchema(ctx context.Context, pool *pgxpool.Pool) error {
	stmts := []string{
		`INSERT INTO integration_providers (id, code, name, status)
		 VALUES (uuid_generate_v7(), 'TIKTOK_SHOP', 'TikTok Shop Partner Center', 'ACTIVE'),
		        (uuid_generate_v7(), 'TOKOPEDIA', 'Tokopedia', 'ACTIVE'),
		        (uuid_generate_v7(), 'SHOPIFY', 'Shopify Admin API', 'ACTIVE')
		 ON CONFLICT (code) DO NOTHING`,
		`INSERT INTO sales_channels (id, code, name, category, rate_limit_per_min)
		 VALUES (uuid_generate_v7(), 'TIKTOK_SHOP', 'TikTok Shop', 'MARKETPLACE', 600),
		        (uuid_generate_v7(), 'TOKOPEDIA', 'Tokopedia', 'MARKETPLACE', 180),
		        (uuid_generate_v7(), 'SHOPIFY', 'Shopify', 'WEBSTORE', 240)
		 ON CONFLICT (code) DO NOTHING`,
	}
	for _, q := range stmts {
		if _, err := pool.Exec(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
