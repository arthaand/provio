package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	catalogapp "PROVIO/api/internal/application/catalog"
	"PROVIO/api/internal/infrastructure/channeladapters"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
)

// syncMarketplaceCategoriesCLI reads the Shopee and TikTok Shop category trees
// through one connected store per marketplace and caches them for the product
// form. It only reads categories; nothing is sent to the marketplaces.
//
//	provioctl sync-marketplace-categories [-channel SHOPEE|TIKTOK_SHOP]
func syncMarketplaceCategoriesCLI(args []string) error {
	fs := flag.NewFlagSet("sync-marketplace-categories", flag.ExitOnError)
	only := fs.String("channel", "", "SHOPEE or TIKTOK_SHOP (default: both)")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, err := postgres.Connect(ctx, os.Getenv("PROVIO_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	keys, err := crypto.ParseKeys(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if err != nil {
		return err
	}
	vault, err := crypto.NewVault(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"), keys)
	if err != nil {
		return err
	}
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), postgres.NewCredentialStore(pool, vault))
	channels := newChannelService(channeladapters.ShopeeEnvConfig(), repo, nil, nil).
		WithTikTokSupport(repo, channeladapters.NewTikTokGateway())
	svc := catalogapp.NewCategoryMappingService(postgres.NewCategoryMappingStore(pool), channels)

	// One connected store per marketplace is enough: the tree is the marketplace's.
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT ON (sc.code) sc.code, ca.merchant_id::text, ca.id::text, ca.store_name
		FROM commerce.channel_accounts ca
		JOIN commerce.sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE sc.code IN ('SHOPEE', 'TIKTOK_SHOP') AND ca.connection_status = 'CONNECTED'
		  AND ($1 = '' OR sc.code = $1)
		ORDER BY sc.code, ca.last_synced_at DESC NULLS LAST`, *only)
	if err != nil {
		return err
	}
	type target struct{ channel, merchant, account, name string }
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.channel, &t.merchant, &t.account, &t.name); err != nil {
			rows.Close()
			return err
		}
		targets = append(targets, t)
	}
	rows.Close()
	if len(targets) == 0 {
		return fmt.Errorf("no connected Shopee or TikTok Shop store")
	}
	failed := 0
	for _, t := range targets {
		channel, n, err := svc.SyncCategories(ctx, t.merchant, t.account)
		if err != nil {
			failed++
			fmt.Printf("%s via %s: %v\n", t.channel, t.name, err)
			continue
		}
		fmt.Printf("%s via %s: %d categories\n", channel, t.name, n)
	}
	if failed == len(targets) {
		return fmt.Errorf("no category tree synced")
	}
	return nil
}
