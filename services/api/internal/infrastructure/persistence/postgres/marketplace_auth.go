package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/synchub"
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
	ch := strings.ToUpper(strings.TrimSpace(channelCode))
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(ca.integration_store_id::text, ''),
		       COALESCE(ist.external_store_id, ''),
		       COALESCE(ca.account_identifier, '')
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		WHERE ca.id = $1
		  AND ca.merchant_id = $2
		  AND (sc.code = $3 OR ($3 = 'TIKTOK' AND sc.code = 'TIKTOK_SHOP'))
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

	if s.creds != nil && integrationStoreID != "" {
		if cred, cErr := s.creds.GetShopCredential(ctx, sellerID, integrationStoreID); cErr == nil {
			out.AccessToken = strings.TrimSpace(cred.AccessToken)
			// Allow storing TikTok shop_cipher inside account_identifier ("cipher:...") or fallback env
			if strings.HasPrefix(accountIdent, "cipher:") {
				out.ShopCipher = strings.TrimSpace(strings.TrimPrefix(accountIdent, "cipher:"))
			}
		}
	}

	ch = strings.ToUpper(strings.TrimSpace(channelCode))
	if ch == "TIKTOK" {
		if out.AccessToken == "" {
			out.AccessToken = strings.TrimSpace(os.Getenv("TIKTOK_ACCESS_TOKEN"))
		}
		if out.ShopCipher == "" {
			out.ShopCipher = strings.TrimSpace(os.Getenv("TIKTOK_SHOP_CIPHER"))
		}
	} else if ch == "TOKOPEDIA" {
		if out.AccessToken == "" {
			out.AccessToken = strings.TrimSpace(os.Getenv("TOKOPEDIA_ACCESS_TOKEN"))
		}
	} else if ch == "SHOPIFY" {
		if strings.HasPrefix(accountIdent, "shopify:") {
			out.ExternalShopID = strings.TrimSpace(strings.TrimPrefix(accountIdent, "shopify:"))
		}
		if out.AccessToken == "" {
			out.AccessToken = strings.TrimSpace(os.Getenv("SHOPIFY_ACCESS_TOKEN"))
		}
	}

	return out, nil
}

// EnsureOmnichannelProvidersSchema ensures TIKTOK, TOKOPEDIA, and SHOPIFY rows exist in
// integration_providers and sales_channels idempotently.
func EnsureOmnichannelProvidersSchema(ctx context.Context, pool *pgxpool.Pool) error {
	stmts := []string{
		`INSERT INTO integration_providers (id, code, name, status)
		 VALUES (uuid_generate_v7(), 'TIKTOK', 'TikTok Shop', 'ACTIVE'),
		        (uuid_generate_v7(), 'TOKOPEDIA', 'Tokopedia', 'ACTIVE'),
		        (uuid_generate_v7(), 'SHOPIFY', 'Shopify Admin API', 'ACTIVE')
		 ON CONFLICT (code) DO NOTHING`,
		`INSERT INTO sales_channels (id, code, name, category, rate_limit_per_min)
		 VALUES (uuid_generate_v7(), 'TIKTOK', 'TikTok Shop', 'MARKETPLACE', 240),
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
