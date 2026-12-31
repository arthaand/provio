// Command provioctl performs operator tasks against provio-db.
//
//	provioctl bootstrap-owner -merchant-name NAME -email EMAIL
//	    password from PROVIO_BOOTSTRAP_PASSWORD
//	provioctl bootstrap-backoffice-admin -email EMAIL [-name NAME]
//	    creates (or resets) a PROViO Backoffice Super Admin; password from
//	    PROVIO_BACKOFFICE_PASSWORD
//	provioctl migrate up [-to N] | status | down [-steps N] | baseline -version N
//	    applies the numbered migrations in services/api/migrations and tracks
//	    them in public.schema_migrations (run baseline once on databases that
//	    were migrated by hand with psql)
//	provioctl dlq-triage [-apply]
//	    classifies OPEN sync DLQ items by error class; -apply discards the
//	    non-retryable ones (dry run by default)
//	provioctl migrate-backoffice
//	    applies the backoffice and subscribe schemas (also done at API startup)
//	provioctl set-user -email EMAIL [-merchant ID] [-role OWNER]
//	    creates the user or changes its password and gives it access to the
//	    merchant; password from PROVIO_USER_PASSWORD or typed at the prompt
//	provioctl add-member -merchant ID -email EMAIL [-role OWNER]
//	    adds an email (e.g. a Google account) to an existing merchant; a new
//	    user gets an unusable random password, so it signs in with Google
//	provioctl connect-store -merchant ID -provider SHOPEE|LOOPA -external-id ID [-name NAME]
//	provioctl store-credential -merchant ID -store ID -expires-in 4h
//	    token from SHOPEE_ACCESS_TOKEN (and optional SHOPEE_REFRESH_TOKEN)
//	provioctl import-provio-insight -list | -provio-user ID -merchant UUID [-dry-run]
//	    copies PROViO analytics data into the PROViO Insight schema (see insight_import.go)
//
// Secrets are read from environment variables only, never from arguments, so
// they do not end up in shell history or process listings.
// connect-store and store-credential exist for sandbox testing until the
// Shopee OAuth flow is implemented.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/domain/skuformat"
	"PROVIO/api/internal/infrastructure/channeladapters"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/envfile"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/loopa"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/ports/providers"
	"PROVIO/api/internal/ports/repositories"
)

func main() {
	envfile.LoadOptional(".env", "../.env", "../../.env")
	if len(os.Args) < 2 {
		usage()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var err error
	switch os.Args[1] {
	case "bootstrap-owner":
		err = bootstrapOwner(ctx, os.Args[2:])
	case "bootstrap-backoffice-admin":
		err = bootstrapBackofficeAdmin(ctx, os.Args[2:])
	case "migrate-backoffice":
		err = migrateBackoffice(ctx)
	case "migrate":
		err = migrateCLI(os.Args[2:])
	case "dlq-triage":
		err = dlqTriageCLI(os.Args[2:])
	case "outbox-replay":
		err = outboxReplayCLI(os.Args[2:])
	case "set-user":
		err = setUser(ctx, os.Args[2:])
	case "add-member":
		err = addMember(ctx, os.Args[2:])
	case "connect-store":
		err = connectStore(ctx, os.Args[2:])
	case "store-credential":
		err = storeCredential(ctx, os.Args[2:])
	case "migrate-enterprise":
		err = migrateEnterprise(ctx, os.Args[2:])
	case "purge-data":
		err = purgeOperationalData(ctx)
	case "verify-shopee":
		err = verifyShopee(ctx)
	case "save-shopee-partner":
		err = saveShopeePartnerToDB(ctx)
	case "list-connected":
		err = listConnectedAccounts(ctx)
	case "exchange-shopee":
		err = exchangeShopeeCLI(ctx, os.Args[2:])
	case "shopee-ads":
		err = shopeeAdsCLI(os.Args[2:])
	case "sync-shopee":
		err = syncShopeeCLI(os.Args[2:])
	case "audit-inventory":
		err = auditInventoryCLI()
	case "save-loopa-partner":
		err = saveLoopaPartnerToDB(ctx, os.Args[2:])
	case "verify-loopa":
		err = verifyLoopaCLI(ctx)
	case "normalize-loopa-skus":
		err = normalizeLoopaSKUsCLI(ctx)
	case "inspect-sync-jobs":
		err = inspectSyncJobsCLI(ctx)
	case "sync-loopa-categories-and-skus":
		err = syncLoopaCategoriesAndSKUsCLI(ctx)
	case "inspect-users":
		err = inspectUsersCLI(ctx)
	case "import-provio-insight":
		err = importProvioInsight(os.Args[2:])
	case "separate-seller-tenants":
		err = separateSellerTenantsCLI(ctx)
	case "optimize-db":
		err = optimizeDBCLI(os.Args[2:])
	case "add-shopee-variants":
		err = addShopeeVariantsCLI(os.Args[2:])
	case "shopee-bookings":
		err = shopeeBookingsCLI(os.Args[2:])
	case "map-shopee-categories":
		err = mapShopeeCategoriesCLI(os.Args[2:])
	case "sync-marketplace-categories":
		err = syncMarketplaceCategoriesCLI(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: provioctl migrate|outbox-replay|dlq-triage|bootstrap-owner|set-user|add-member|connect-store|store-credential|migrate-enterprise [flags]")
	os.Exit(2)
}

func admin(ctx context.Context) (*postgres.AdminStore, func(), error) {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return nil, nil, errors.New("PROVIO_DATABASE_URL is required")
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return nil, nil, err
	}
	return postgres.NewAdminStore(pool), pool.Close, nil
}

func bootstrapOwner(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("bootstrap-owner", flag.ExitOnError)
	name := fs.String("merchant-name", "", "merchant name")
	email := fs.String("email", "", "owner email")
	_ = fs.Parse(args)
	password := os.Getenv("PROVIO_BOOTSTRAP_PASSWORD")
	if strings.TrimSpace(*name) == "" || strings.TrimSpace(*email) == "" || password == "" {
		return errors.New("-merchant-name, -email and PROVIO_BOOTSTRAP_PASSWORD are required")
	}
	hash, err := dom.HashPassword(password)
	if err != nil {
		return err
	}
	perms := make([]string, 0)
	for _, p := range dom.AllPermissions() {
		perms = append(perms, string(p))
	}

	store, closeFn, err := admin(ctx)
	if err != nil {
		return err
	}
	defer closeFn()
	res, err := store.BootstrapOwner(ctx, *name, *email, hash, perms)
	if err != nil {
		return err
	}
	fmt.Printf("merchant_id=%s\nuser_id=%s\n", res.MerchantID, res.UserID)
	return nil
}

func connectStore(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("connect-store", flag.ExitOnError)
	merchant := fs.String("merchant", "", "merchant id")
	provider := fs.String("provider", "", "SHOPEE or LOOPA")
	external := fs.String("external-id", "", "external store id (Shopee shop_id or Loopa store_id)")
	name := fs.String("name", "", "store name")
	_ = fs.Parse(args)
	if *merchant == "" || *provider == "" || *external == "" {
		return errors.New("-merchant, -provider and -external-id are required")
	}

	store, closeFn, err := admin(ctx)
	if err != nil {
		return err
	}
	defer closeFn()
	id, err := store.ConnectStore(ctx, *merchant, strings.ToUpper(*provider), *external, *name)
	if err != nil {
		return err
	}
	fmt.Printf("store_id=%s\n", id)
	return nil
}

func storeCredential(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("store-credential", flag.ExitOnError)
	merchant := fs.String("merchant", "", "merchant id")
	storeID := fs.String("store", "", "integration store id")
	expiresIn := fs.Duration("expires-in", 4*time.Hour, "access token lifetime")
	_ = fs.Parse(args)
	token := os.Getenv("SHOPEE_ACCESS_TOKEN")
	if *merchant == "" || *storeID == "" || token == "" {
		return errors.New("-merchant, -store and SHOPEE_ACCESS_TOKEN are required")
	}
	keys, err := crypto.ParseKeys(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if err != nil {
		return err
	}
	vault, err := crypto.NewVault(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"), keys)
	if err != nil {
		return err
	}

	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	cred := providers.ShopCredential{
		AccessToken:     token,
		RefreshToken:    os.Getenv("SHOPEE_REFRESH_TOKEN"),
		AccessExpiresAt: time.Now().Add(*expiresIn),
	}
	if err := postgres.NewCredentialStore(pool, vault).SaveShopCredential(ctx, *merchant, *storeID, cred); err != nil {
		return err
	}
	if err := postgres.NewAdminStore(pool).MarkStoreAuthorized(ctx, *merchant, *storeID); err != nil {
		return err
	}
	fmt.Println("credential stored (encrypted)")
	return nil
}

func addMember(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("add-member", flag.ExitOnError)
	merchant := fs.String("merchant", "", "merchant id")
	email := fs.String("email", "", "member email (e.g. the Google account)")
	role := fs.String("role", "OWNER", "role code in the merchant")
	_ = fs.Parse(args)
	if *merchant == "" || strings.TrimSpace(*email) == "" {
		return errors.New("-merchant and -email are required")
	}
	// Unusable password: 32 random bytes nobody knows. Sign-in is through Google.
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	hash, err := dom.HashPassword(base64.RawURLEncoding.EncodeToString(b))
	if err != nil {
		return err
	}
	store, closeFn, err := admin(ctx)
	if err != nil {
		return err
	}
	defer closeFn()
	userID, err := store.AddMember(ctx, *merchant, strings.TrimSpace(*email), hash, strings.ToUpper(*role))
	if err != nil {
		return err
	}
	fmt.Printf("user_id=%s\nadded to merchant %s with role %s\n", userID, *merchant, strings.ToUpper(*role))
	return nil
}

func setUser(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("set-user", flag.ExitOnError)
	email := fs.String("email", "", "login email")
	merchant := fs.String("merchant", "", "merchant id (optional when only one merchant exists)")
	role := fs.String("role", "OWNER", "role code in the merchant")
	_ = fs.Parse(args)
	if strings.TrimSpace(*email) == "" {
		return errors.New("-email is required")
	}
	password := os.Getenv("PROVIO_USER_PASSWORD")
	if password == "" {
		var err error
		if password, err = promptPassword(); err != nil {
			return err
		}
	}
	hash, err := dom.HashPassword(password)
	if err != nil {
		return err // too short
	}

	store, closeFn, err := admin(ctx)
	if err != nil {
		return err
	}
	defer closeFn()
	if *merchant == "" {
		if *merchant, err = store.SoleMerchant(ctx); err != nil {
			return err
		}
	}
	userID, created, err := store.SetUser(ctx, *merchant, strings.TrimSpace(*email), hash, strings.ToUpper(*role))
	if err != nil {
		return err
	}
	action := "password changed (existing sessions revoked)"
	if created {
		action = "user created"
	}
	fmt.Printf("user_id=%s\n%s; member of merchant %s as %s\n", userID, action, *merchant, strings.ToUpper(*role))
	return nil
}

// promptPassword reads the password twice from the terminal without echo.
func promptPassword() (string, error) {
	if fi, err := os.Stdin.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return "", errors.New("no terminal: set PROVIO_USER_PASSWORD")
	}
	stty := func(arg string) {
		cmd := exec.Command("stty", arg)
		cmd.Stdin = os.Stdin
		_ = cmd.Run()
	}
	stty("-echo")
	defer stty("echo")
	reader := bufio.NewReader(os.Stdin)
	read := func(label string) (string, error) {
		fmt.Fprint(os.Stderr, label)
		line, err := reader.ReadString('\n')
		fmt.Fprintln(os.Stderr)
		return strings.TrimRight(line, "\r\n"), err
	}
	first, err := read("Password (min. 12 karakter): ")
	if err != nil {
		return "", err
	}
	second, err := read("Ulangi password: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("passwords do not match")
	}
	return first, nil
}

func migrateEnterprise(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("migrate-enterprise", flag.ExitOnError)
	file := fs.String("file", filepath.Join("migrations", "0011_enterprise_inventory_schema.up.sql"), "SQL migration file")
	_ = fs.Parse(args)

	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	sqlBytes, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("migration applied: %s\n", *file)
	return nil
}

func optimizeDBCLI(args []string) error {
	fs := flag.NewFlagSet("optimize-db", flag.ExitOnError)
	vacuumSyncItems := fs.Bool("vacuum-sync-items", true, "run VACUUM (FULL, ANALYZE) on inventory.sync_job_items")
	_ = fs.Parse(args)

	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	var beforeSize string
	_ = pool.QueryRow(ctx, `SELECT pg_size_pretty(pg_total_relation_size('inventory.sync_job_items'))`).Scan(&beforeSize)

	if *vacuumSyncItems {
		if _, err := pool.Exec(ctx, `VACUUM (FULL, ANALYZE) inventory.sync_job_items`); err != nil {
			return fmt.Errorf("vacuum inventory.sync_job_items: %w", err)
		}
	}
	if _, err := pool.Exec(ctx, `ANALYZE`); err != nil {
		return fmt.Errorf("analyze database: %w", err)
	}

	var afterSize string
	_ = pool.QueryRow(ctx, `SELECT pg_size_pretty(pg_total_relation_size('inventory.sync_job_items'))`).Scan(&afterSize)
	fmt.Printf("inventory.sync_job_items size: %s -> %s\n", beforeSize, afterSize)

	rows, err := pool.Query(ctx, `
		SELECT schemaname || '.' || relname AS tbl,
		       pg_size_pretty(pg_total_relation_size(relid)) AS disk_size,
		       n_live_tup,
		       n_dead_tup
		FROM pg_stat_user_tables
		WHERE (schemaname, relname) IN (
			('inventory', 'sync_job_items'),
			('inventory', 'product_variants'),
			('inventory', 'channel_product_mappings'),
			('inventory', 'channel_product_variants'),
			('inventory', 'inventory_balances'),
			('commerce', 'orders'),
			('procure', 'purchase_order_items'),
			('insight', 'fact_order_lines'),
			('growth', 'ads_approval_history')
		)
		ORDER BY 1`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var tbl, sz string
			var live, dead int64
			if err := rows.Scan(&tbl, &sz, &live, &dead); err == nil {
				fmt.Printf("  %-36s size=%-10s live=%-7d dead=%d\n", tbl, sz, live, dead)
			}
		}
	}
	return nil
}

func purgeOperationalData(ctx context.Context) error {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SET LOCAL PROVIO.allow_ledger_purge = 'on'"); err != nil {
		return err
	}

	// Purge all operational, transactional, catalog, warehouse, store, channel, purchase,
	// order, fulfillment, sync, and audit data while keeping user authentication
	// and platform provider registries intact.
	tables := []string{
		"shipment_items", "shipments", "fulfillment_orders",
		"marketplace_fee_details",
		"order_status_histories", "order_payments", "order_items", "orders",
		"goods_receiving_items", "goods_receivings", "purchase_order_items", "purchase_orders", "suppliers",
		"stock_reconciliations", "reconciliation_actions", "reconciliation_items", "reconciliation_jobs",
		"stock_opname_items", "stock_opnames", "inventory_transfer_items", "inventory_transfers",
		"stock_adjustments", "stock_movements", "stock_allocations", "stock_reservations",
		"inventory_forecasts", "inventory_items", "inventory_balances", "inventory_ledger",
		"channel_inventory_snapshots", "channel_product_mappings", "channel_account_permissions", "channel_accounts",
		"external_variant_mappings", "external_product_mappings", "inventory_snapshots", "allocation_rules",
		"integration_credentials", "integration_stores", "integrations",
		"product_bundles", "product_variants", "products",
		"store_warehouses", "warehouse_locations", "warehouses",
		"store_settings", "seller_user_store_access", "seller_stores",
		"sync_conflicts", "sync_logs", "sync_attempts", "sync_job_items", "sync_jobs",
		"report_snapshots", "report_jobs", "dead_letter_events", "outbox_events", "inbox_events",
		"inventory_audit_logs", "audit_logs",
	}
	for _, tbl := range tables {
		var reg *string
		if err := tx.QueryRow(ctx, "SELECT to_regclass($1)::text", tbl).Scan(&reg); err != nil {
			return err
		}
		if reg == nil {
			continue
		}
		if _, err := tx.Exec(ctx, "DELETE FROM "+tbl); err != nil {
			return fmt.Errorf("purge %s: %w", tbl, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Println("all operational dummy data purged from provio-db")
	return nil
}

func verifyShopee(ctx context.Context) error {
	cfg := channeladapters.ShopeeEnvConfig()
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	activeKey := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"))
	rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS"))

	if dsn != "" && activeKey != "" && rawKeys != "" {
		if pool, err := postgres.Connect(ctx, dsn); err == nil {
			defer pool.Close()
			if keys, err := crypto.ParseKeys(rawKeys); err == nil {
				if vault, err := crypto.NewVault(activeKey, keys); err == nil {
					credStore := postgres.NewCredentialStore(pool, vault)
					repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
					svc := newChannelService(cfg, repo, nil, nil)
					var sellerID string
					_ = pool.QueryRow(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE' ORDER BY created_at ASC LIMIT 1`).Scan(&sellerID)
					if sellerID != "" {
						results, err := svc.VerifySellerEnvironments(ctx, sellerID)
						if err != nil {
							return err
						}
						enc := json.NewEncoder(os.Stdout)
						enc.SetIndent("", "  ")
						return enc.Encode(results)
					}
				}
			}
		}
	}

	svc := newChannelService(cfg, nil, nil, nil)
	results := svc.VerifyEnvironments(ctx)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}

func saveShopeePartnerToDB(ctx context.Context) error {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	activeKey := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"))
	rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if activeKey == "" || rawKeys == "" {
		return errors.New("PROVIO_CREDENTIAL_ACTIVE_KEY and PROVIO_CREDENTIAL_KEYS are required")
	}
	keys, err := crypto.ParseKeys(rawKeys)
	if err != nil {
		return err
	}
	vault, err := crypto.NewVault(activeKey, keys)
	if err != nil {
		return err
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	cfg := channeladapters.ShopeeEnvConfig()
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), postgres.NewCredentialStore(pool, vault))
	svc := newChannelService(cfg, repo, nil, nil)

	rows, err := pool.Query(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE' ORDER BY created_at ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var sellerIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		sellerIDs = append(sellerIDs, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, sid := range sellerIDs {
		existing, found, err := repo.GetPartnerConfig(ctx, sid)
		if err != nil {
			return err
		}
		prodID := cfg.ProductionPartnerID
		if prodID == 0 && found {
			prodID = existing.ProductionPartnerID
		}
		stgID := cfg.StagingPartnerID
		if stgID == 0 && found {
			stgID = existing.StagingPartnerID
		}
		activeEnv := "PRODUCTION"
		if found && existing.ActiveEnvironment != "" {
			activeEnv = existing.ActiveEnvironment
		}
		st, err := svc.SavePartnerConfig(ctx, channelintegration.SavePartnerConfigInput{
			SellerID:             sid,
			ActiveEnvironment:    activeEnv,
			ProductionPartnerID:  prodID,
			ProductionPartnerKey: cfg.ProductionPartnerKey,
			StagingPartnerID:     stgID,
			StagingPartnerKey:    cfg.StagingPartnerKey,
			OAuthCallbackURL:     cfg.CallbackURL,
		})
		if err != nil {
			return err
		}
		fmt.Printf("saved encrypted shopee partner config in PostgreSQL for seller=%s source=%s live_partner_id=%d (v%d) test_partner_id=%d (v%d)\n",
			sid, st.ConfigSource, st.ProductionPartnerID, st.ProductionKeyVersion, st.StagingPartnerID, st.StagingKeyVersion)
	}
	return nil
}

func listConnectedAccounts(ctx context.Context) error {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	pool, err := postgres.Connect(ctx, dsn)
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
	rows, err := pool.Query(ctx, `SELECT id::text, name FROM merchants WHERE status = 'ACTIVE'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sid, name string
		_ = rows.Scan(&sid, &name)
		stores, _ := repo.ListSellerStores(ctx, sid)
		accounts, _ := repo.ListChannelAccounts(ctx, sid, "")
		out := map[string]any{"seller_id": sid, "seller_name": name, "stores": stores, "channel_accounts": accounts}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
	}
	return nil
}

func exchangeShopeeCLI(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("exchange-shopee", flag.ExitOnError)
	sellerID := fs.String("seller", "", "seller UUID")
	storeID := fs.String("store", "", "seller_store UUID")
	code := fs.String("code", "", "Shopee OAuth code")
	shopID := fs.Int64("shop-id", 0, "Shopee shop_id")
	_ = fs.Parse(args)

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
	cfg := channeladapters.ShopeeEnvConfig()
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), postgres.NewCredentialStore(pool, vault))
	svc := newChannelService(cfg, repo, nil, nil)
	acc, err := svc.ExchangeAuthorizedShop(ctx, *sellerID, *storeID, *code, *shopID)
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(acc, "", "  ")
	fmt.Println(string(b))
	return nil
}

func syncShopeeCLI(args []string) error {
	fs := flag.NewFlagSet("sync-shopee", flag.ExitOnError)
	days := fs.Int("days", 90, "days back to sync orders")
	fromStr := fs.String("from", "", "start date YYYY-MM-DD (WIB) for order range sync")
	toStr := fs.String("to", "", "end date YYYY-MM-DD (WIB) for order range sync")
	onlyOrders := fs.Bool("only-orders", false, "sync orders and escrows only")
	onlyCatalog := fs.Bool("only-catalog", false, "sync catalog and stock balances only")
	resetCatalog := fs.Bool("reset-catalog", false, "clean catalog tables before re-syncing catalog")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	pool, err := postgres.Connect(ctx, os.Getenv("PROVIO_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	if *resetCatalog {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, "SET LOCAL PROVIO.allow_ledger_purge = 'on'")
		_, _ = tx.Exec(ctx, "UPDATE order_items SET product_id = NULL, variant_id = NULL")
		for _, tbl := range []string{
			"channel_inventory_snapshots",
			"channel_product_mappings",
			"inventory_sync_states",
			"inventory_snapshots",
			"inventory_balances",
			"inventory_ledger",
			"product_variants",
			"products",
		} {
			if _, err := tx.Exec(ctx, "DELETE FROM "+tbl); err != nil {
				_ = tx.Rollback(ctx)
				return err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}

	keys, err := crypto.ParseKeys(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if err != nil {
		return err
	}
	vault, err := crypto.NewVault(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"), keys)
	if err != nil {
		return err
	}
	cfg := channeladapters.ShopeeEnvConfig()
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), postgres.NewCredentialStore(pool, vault))
	svc := newChannelService(cfg, repo, nil, nil)

	rows, err := pool.Query(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var sellerIDs []string
	for rows.Next() {
		var sid string
		_ = rows.Scan(&sid)
		sellerIDs = append(sellerIDs, sid)
	}
	var rangeFrom, rangeTo time.Time
	hasRange := strings.TrimSpace(*fromStr) != "" || strings.TrimSpace(*toStr) != ""
	if hasRange {
		wib := time.FixedZone("WIB", 7*60*60)
		f, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(*fromStr), wib)
		if err != nil {
			return fmt.Errorf("invalid -from date: %w", err)
		}
		t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(*toStr), wib)
		if err != nil {
			return fmt.Errorf("invalid -to date: %w", err)
		}
		rangeFrom = f
		rangeTo = t.Add(24*time.Hour - time.Second)
	}
	for _, sid := range sellerIDs {
		var summaries []channelintegration.SyncSummary
		switch {
		case *onlyCatalog:
			summaries, err = svc.SyncShopeeCatalogOnly(ctx, sid)
		case hasRange:
			summaries, err = svc.SyncShopeeOrdersRange(ctx, sid, rangeFrom, rangeTo)
		case *onlyOrders:
			summaries, err = svc.SyncShopeeOrdersOnly(ctx, sid, *days)
		default:
			summaries, err = svc.SyncAllShopeeAccounts(ctx, sid, *days)
		}
		if err != nil {
			return err
		}
		b, _ := json.MarshalIndent(summaries, "", "  ")
		fmt.Println(string(b))
	}
	return nil
}

func auditInventoryCLI() error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, os.Getenv("PROVIO_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	keys, _ := crypto.ParseKeys(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	vault, _ := crypto.NewVault(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"), keys)
	cfg := channeladapters.ShopeeEnvConfig()
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), postgres.NewCredentialStore(pool, vault))
	svc := newChannelService(cfg, repo, nil, nil)

	var sellerID string
	_ = pool.QueryRow(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE' LIMIT 1`).Scan(&sellerID)

	var prodCnt, varCnt, mapCnt, balCnt, sumOnHand, sumReserved, multiMappedVars int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM products WHERE merchant_id = $1`, sellerID).Scan(&prodCnt)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM product_variants WHERE merchant_id = $1`, sellerID).Scan(&varCnt)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM channel_product_mappings WHERE merchant_id = $1`, sellerID).Scan(&mapCnt)
	_ = pool.QueryRow(ctx, `SELECT count(*), COALESCE(sum(on_hand),0), COALESCE(sum(reserved),0) FROM inventory_balances WHERE merchant_id = $1`, sellerID).
		Scan(&balCnt, &sumOnHand, &sumReserved)
	_ = pool.QueryRow(ctx, `
		SELECT count(*) FROM (
			SELECT variant_id FROM channel_product_mappings WHERE merchant_id = $1 GROUP BY variant_id HAVING count(*) > 1
		) x`, sellerID).Scan(&multiMappedVars)

	var sumChannelReported int
	_ = pool.QueryRow(ctx, `SELECT COALESCE(sum(channel_reported_qty),0) FROM channel_inventory_snapshots WHERE merchant_id = $1`, sellerID).Scan(&sumChannelReported)

	// Also check live Shopee total_count for NORMAL & UNLIST
	accounts, _ := svc.ListChannelAccounts(ctx, sellerID, "")
	shopeeTotals := map[string]int{}
	if len(accounts) > 0 {
		dbPartner, _, _ := repo.GetPartnerConfig(ctx, sellerID)
		acc, _ := repo.GetShopeeAccount(ctx, sellerID, accounts[0].ID)
		cred, _ := repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
		signer, _ := shopee.NewSigner(dbPartner.ProductionPartnerID, dbPartner.ProductionPartnerKey)
		client, _ := shopee.NewClient(shopee.DefaultProductionBaseURL, nil, signer)
		auth := shopee.ShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}
		for _, st := range []string{"NORMAL", "UNLIST", "BANNED"} {
			if page, err := client.GetItemList(ctx, auth, 0, 10, []string{st}); err == nil {
				shopeeTotals[st] = page.TotalCount
			}
		}
	}

	// Sample 5 variants with highest stock
	sRows, _ := pool.Query(ctx, `
		SELECT pv.sku, p.name, pv.attributes, ib.on_hand, ib.reserved, COALESCE(cis.channel_reported_qty, -1)
		FROM inventory_balances ib
		JOIN product_variants pv ON pv.id = ib.variant_id
		JOIN products p ON p.id = pv.product_id
		LEFT JOIN channel_product_mappings cpm ON cpm.variant_id = pv.id
		LEFT JOIN channel_inventory_snapshots cis ON cis.mapping_id = cpm.id
		WHERE ib.merchant_id = $1
		ORDER BY ib.on_hand DESC
		LIMIT 5`, sellerID)
	defer sRows.Close()
	var samples []map[string]any
	for sRows.Next() {
		var sku, name string
		var attrs []byte
		var oh, res, chQty int
		_ = sRows.Scan(&sku, &name, &attrs, &oh, &res, &chQty)
		var attrMap map[string]any
		_ = json.Unmarshal(attrs, &attrMap)
		samples = append(samples, map[string]any{
			"sku": sku, "name": name, "on_hand": oh, "reserved": res, "channel_reported": chQty, "attrs": attrMap,
		})
	}

	report := map[string]any{
		"shopee_api_item_totals":         shopeeTotals,
		"db_products_count":              prodCnt,
		"db_variants_count":              varCnt,
		"db_channel_mappings_count":      mapCnt,
		"db_balances_count":              balCnt,
		"db_sum_on_hand":                 sumOnHand,
		"db_sum_reserved":                sumReserved,
		"db_sum_available":               sumOnHand - sumReserved,
		"db_sum_channel_reported_qty":    sumChannelReported,
		"db_variants_shared_by_listings": multiMappedVars,
		"top_5_stock_samples":            samples,
	}
	b, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(b))
	return nil
}

func saveLoopaPartnerToDB(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("save-loopa-partner", flag.ExitOnError)
	cfgPath := fs.String("loopa-config", "../../../loopa/services/config-service/configs/PROVIO-providers.json", "path to PROVIO-providers.json")
	baseURL := fs.String("base-url", "http://localhost:8078", "PROVIO-providers base URL")
	_ = fs.Parse(args)

	dsn := os.Getenv("PROVIO_DATABASE_URL")
	activeKey := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"))
	rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if dsn == "" || activeKey == "" || rawKeys == "" {
		return errors.New("PROVIO_DATABASE_URL, PROVIO_CREDENTIAL_ACTIVE_KEY, and PROVIO_CREDENTIAL_KEYS are required")
	}

	partnerID := strings.TrimSpace(os.Getenv("LOOPA_PARTNER_ID"))
	partnerKey := strings.TrimSpace(os.Getenv("LOOPA_PARTNER_KEY"))
	if partnerID == "" || partnerKey == "" {
		rawJSON, err := os.ReadFile(*cfgPath)
		if err != nil {
			return fmt.Errorf("read loopa config: %w", err)
		}
		var parsed struct {
			PartnerID  string            `json:"PROVIO_PARTNER_ID"`
			PartnerKey string            `json:"PROVIO_PARTNER_KEY"`
			Env        map[string]string `json:"env"`
		}
		if err := json.Unmarshal(rawJSON, &parsed); err != nil {
			return err
		}
		if partnerID == "" {
			partnerID = strings.TrimSpace(parsed.PartnerID)
			if partnerID == "" {
				partnerID = strings.TrimSpace(parsed.Env["PROVIO_PARTNER_ID"])
			}
		}
		if partnerKey == "" {
			partnerKey = strings.TrimSpace(parsed.PartnerKey)
			if partnerKey == "" {
				partnerKey = strings.TrimSpace(parsed.Env["PROVIO_PARTNER_KEY"])
			}
		}
	}
	if partnerID == "" || len(partnerKey) < 16 {
		return errors.New("valid partner ID and partner key (>=16 chars) are required")
	}

	keys, err := crypto.ParseKeys(rawKeys)
	if err != nil {
		return err
	}
	vault, err := crypto.NewVault(activeKey, keys)
	if err != nil {
		return err
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	credStore := postgres.NewCredentialStore(pool, vault)
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	svc := newChannelService(channeladapters.ShopeeEnvConfig(), repo, nil, nil).
		WithLoopaSupport(channeladapters.NewLoopaGateway(), repo, nil)

	rows, err := pool.Query(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE' ORDER BY created_at ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var sellerIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		sellerIDs = append(sellerIDs, id)
	}
	for _, sid := range sellerIDs {
		st, err := svc.SaveLoopaConfig(ctx, channelintegration.SaveLoopaConfigInput{
			SellerID:        sid,
			ProviderBaseURL: *baseURL,
			PartnerID:       partnerID,
			PartnerKey:      partnerKey,
		})
		if err != nil {
			return err
		}
		fmt.Printf("saved encrypted loopa partner config in PostgreSQL for seller=%s base_url=%s partner_id=%s key_version=v%d\n",
			sid, st.ProviderBaseURL, st.PartnerID, st.KeyVersion)
	}
	return nil
}

func verifyLoopaCLI(ctx context.Context) error {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	activeKey := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"))
	rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if dsn == "" || activeKey == "" || rawKeys == "" {
		return errors.New("PROVIO_DATABASE_URL, PROVIO_CREDENTIAL_ACTIVE_KEY, and PROVIO_CREDENTIAL_KEYS are required")
	}
	keys, err := crypto.ParseKeys(rawKeys)
	if err != nil {
		return err
	}
	vault, err := crypto.NewVault(activeKey, keys)
	if err != nil {
		return err
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	credStore := postgres.NewCredentialStore(pool, vault)
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	svc := newChannelService(channeladapters.ShopeeEnvConfig(), repo, nil, nil).
		WithLoopaSupport(channeladapters.NewLoopaGateway(), repo, nil)

	var sellerID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE' ORDER BY created_at ASC LIMIT 1`).Scan(&sellerID); err != nil {
		return err
	}
	res, err := svc.VerifyLoopaConnection(ctx, sellerID)
	if err != nil {
		return err
	}
	out, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(out))
	return nil
}

func normalizeLoopaSKUsCLI(ctx context.Context) error {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	mRows, err := tx.Query(ctx, `SELECT id::text FROM merchants ORDER BY created_at ASC`)
	if err != nil {
		return err
	}
	var merchantIDs []string
	for mRows.Next() {
		var id string
		if err := mRows.Scan(&id); err != nil {
			mRows.Close()
			return err
		}
		merchantIDs = append(merchantIDs, id)
	}
	mRows.Close()

	totalParentsUpdated := 0
	totalVariantsUpdated := 0

	for _, merchantID := range merchantIDs {
		type prodRec struct {
			id       string
			oldSKU   string
			name     string
			category string
			extSeed  string
		}
		pRows, err := tx.Query(ctx, `
			SELECT p.id::text, p.internal_sku, p.name, COALESCE(p.category, ''),
			       COALESCE((
			           SELECT sc.code || ':' || cpm.external_product_id
			           FROM product_variants pv
			           JOIN channel_product_mappings cpm ON cpm.variant_id = pv.id AND cpm.merchant_id = pv.merchant_id
			           JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
			           JOIN sales_channels sc ON sc.id = ca.sales_channel_id
			           WHERE pv.product_id = p.id AND pv.merchant_id = p.merchant_id
			           ORDER BY cpm.created_at ASC
			           LIMIT 1
			       ), 'PROVIO:' || p.id::text)
			FROM products p
			WHERE p.merchant_id = $1
			ORDER BY p.created_at ASC, p.id ASC`, merchantID)
		if err != nil {
			return err
		}
		var prods []prodRec
		usedParents := map[string]bool{}
		for pRows.Next() {
			var r prodRec
			if err := pRows.Scan(&r.id, &r.oldSKU, &r.name, &r.category, &r.extSeed); err != nil {
				pRows.Close()
				return err
			}
			norm := strings.ToUpper(strings.TrimSpace(r.oldSKU))
			if skuformat.IsValidParentSKU(norm) {
				usedParents[norm] = true
			}
			prods = append(prods, r)
		}
		pRows.Close()

		var updProdIDs, updProdSKUs []string
		parentByProdID := make(map[string]string, len(prods))
		for _, pr := range prods {
			norm := strings.ToUpper(strings.TrimSpace(pr.oldSKU))
			if skuformat.IsValidParentSKU(norm) {
				parentByProdID[pr.id] = norm
				continue
			}
			newParent := skuformat.NormalizeOrBuildParentSKU(
				pr.oldSKU,
				pr.category,
				pr.name,
				pr.extSeed,
				func(cand string) bool { return usedParents[cand] },
			)
			usedParents[newParent] = true
			parentByProdID[pr.id] = newParent
			updProdIDs = append(updProdIDs, pr.id)
			updProdSKUs = append(updProdSKUs, newParent)
			totalParentsUpdated++
		}
		if len(updProdIDs) > 0 {
			if _, err := tx.Exec(ctx, `
				UPDATE products p
				SET internal_sku = u.new_sku,
				    updated_at   = now()
				FROM unnest($2::uuid[], $3::text[]) AS u(prod_id, new_sku)
				WHERE p.merchant_id = $1 AND p.id = u.prod_id`,
				merchantID, updProdIDs, updProdSKUs); err != nil {
				return fmt.Errorf("batch update products internal_sku: %w", err)
			}
		}

		type varRec struct {
			id        string
			productID string
			oldSKU    string
			varLabel  string
		}
		vRows, err := tx.Query(ctx, `
			SELECT id::text, product_id::text, sku,
			       COALESCE(NULLIF(trim(variant_name), ''), NULLIF(trim(attributes->>'variation'), ''), 'Default')
			FROM product_variants
			WHERE merchant_id = $1
			ORDER BY product_id ASC, created_at ASC, id ASC`, merchantID)
		if err != nil {
			return err
		}
		varsByProd := map[string][]varRec{}
		usedVars := map[string]bool{}
		for vRows.Next() {
			var vr varRec
			if err := vRows.Scan(&vr.id, &vr.productID, &vr.oldSKU, &vr.varLabel); err != nil {
				vRows.Close()
				return err
			}
			pSKU := parentByProdID[vr.productID]
			normV := strings.ToUpper(strings.TrimSpace(vr.oldSKU))
			if skuformat.IsValidVariantSKU(normV, pSKU) {
				usedVars[normV] = true
			}
			varsByProd[vr.productID] = append(varsByProd[vr.productID], vr)
		}
		vRows.Close()

		var updVarIDs, updOldSKUs, updNewSKUs []string
		for _, pr := range prods {
			pSKU := parentByProdID[pr.id]
			vlist := varsByProd[pr.id]
			hasMultiple := len(vlist) > 1
			for _, vr := range vlist {
				normV := strings.ToUpper(strings.TrimSpace(vr.oldSKU))
				if skuformat.IsValidVariantSKU(normV, pSKU) && (!hasMultiple || normV != pSKU) {
					continue
				}
				delete(usedVars, normV)
				newVar := skuformat.BuildVariantSKU(
					pSKU,
					vr.varLabel,
					hasMultiple,
					func(cand string) bool { return usedVars[cand] },
				)
				usedVars[newVar] = true
				if newVar == vr.oldSKU {
					continue
				}
				updVarIDs = append(updVarIDs, vr.id)
				updOldSKUs = append(updOldSKUs, vr.oldSKU)
				updNewSKUs = append(updNewSKUs, newVar)
				totalVariantsUpdated++
			}
		}
		if len(updVarIDs) > 0 {
			if _, err := tx.Exec(ctx, `
				UPDATE product_variants pv
				SET sku        = u.new_sku,
				    updated_at = now()
				FROM unnest($2::uuid[], $3::text[]) AS u(var_id, new_sku)
				WHERE pv.merchant_id = $1 AND pv.id = u.var_id`,
				merchantID, updVarIDs, updNewSKUs); err != nil {
				return fmt.Errorf("batch update product_variants sku: %w", err)
			}
		}

		// Propagate updated Master Variant SKUs to mapping, order, and snapshot tables (preserving external_sku!)
		if _, err := tx.Exec(ctx, `
			UPDATE channel_product_mappings cpm
			SET internal_sku = pv.sku,
			    external_sku = COALESCE(NULLIF(cpm.external_sku, ''), cpm.internal_sku),
			    updated_at   = now()
			FROM product_variants pv
			WHERE cpm.merchant_id = $1
			  AND pv.id = cpm.variant_id
			  AND pv.merchant_id = cpm.merchant_id
			  AND cpm.internal_sku <> pv.sku`, merchantID); err != nil {
			return fmt.Errorf("sync channel_product_mappings internal_sku: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE channel_sku_mappings m
			SET master_sku = pv.sku,
			    updated_at = now()
			FROM product_variants pv
			WHERE m.merchant_id = $1
			  AND pv.id = m.master_variant_id
			  AND pv.merchant_id = m.merchant_id
			  AND m.master_sku <> pv.sku`, merchantID); err != nil {
			return fmt.Errorf("sync channel_sku_mappings master_sku: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE channel_products cp
			SET external_parent_sku = COALESCE(NULLIF(cp.external_parent_sku, ''), p.internal_sku),
			    updated_at          = now()
			FROM products p
			WHERE cp.merchant_id = $1
			  AND p.id = cp.master_product_id
			  AND p.merchant_id = cp.merchant_id`, merchantID); err != nil {
			return fmt.Errorf("sync channel_products parent sku: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE order_items oi
			SET internal_sku = pv.sku
			FROM product_variants pv
			WHERE oi.merchant_id = $1
			  AND oi.variant_id = pv.id
			  AND pv.merchant_id = oi.merchant_id
			  AND oi.internal_sku <> pv.sku`, merchantID); err != nil {
			return fmt.Errorf("sync order_items internal_sku: %w", err)
		}

		if len(updOldSKUs) > 0 {
			_, _ = tx.Exec(ctx, `
				DELETE FROM inventory_snapshots s
				USING unnest($2::text[], $3::text[]) AS u(old_sku, new_sku)
				WHERE s.merchant_id = $1 AND s.internal_sku = u.old_sku
				  AND EXISTS (
				      SELECT 1 FROM inventory_snapshots s2
				      WHERE s2.merchant_id = $1 AND s2.internal_sku = u.new_sku AND s2.warehouse_code = s.warehouse_code
				  )`, merchantID, updOldSKUs, updNewSKUs)
			_, _ = tx.Exec(ctx, `
				UPDATE inventory_snapshots s
				SET internal_sku = u.new_sku
				FROM unnest($2::text[], $3::text[]) AS u(old_sku, new_sku)
				WHERE s.merchant_id = $1 AND s.internal_sku = u.old_sku`, merchantID, updOldSKUs, updNewSKUs)

			_, _ = tx.Exec(ctx, `
				DELETE FROM inventory_sync_states s
				USING unnest($2::text[], $3::text[]) AS u(old_sku, new_sku)
				WHERE s.merchant_id = $1 AND s.internal_sku = u.old_sku
				  AND EXISTS (
				      SELECT 1 FROM inventory_sync_states s2
				      WHERE s2.channel_id = s.channel_id AND s2.internal_sku = u.new_sku AND s2.warehouse_code = s.warehouse_code
				  )`, merchantID, updOldSKUs, updNewSKUs)
			_, _ = tx.Exec(ctx, `
				UPDATE inventory_sync_states s
				SET internal_sku = u.new_sku
				FROM unnest($2::text[], $3::text[]) AS u(old_sku, new_sku)
				WHERE s.merchant_id = $1 AND s.internal_sku = u.old_sku`, merchantID, updOldSKUs, updNewSKUs)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Print 6 sample converted products + variants for verification
	sRows, _ := pool.Query(ctx, `
		SELECT p.internal_sku, pv.sku, p.name, COALESCE(pv.variant_name, pv.attributes->>'variation', 'Default'),
		       COALESCE((SELECT cpm.external_sku FROM channel_product_mappings cpm WHERE cpm.variant_id = pv.id LIMIT 1), '')
		FROM products p
		JOIN product_variants pv ON pv.product_id = p.id AND pv.merchant_id = p.merchant_id
		ORDER BY p.updated_at DESC, pv.sku ASC
		LIMIT 8`)
	defer sRows.Close()
	var samples []map[string]string
	for sRows.Next() {
		var pSKU, vSKU, pName, vName, extSKU string
		_ = sRows.Scan(&pSKU, &vSKU, &pName, &vName, &extSKU)
		samples = append(samples, map[string]string{
			"sku_induk":    pSKU,
			"sku_variasi":  vSKU,
			"product_name": pName,
			"variant":      vName,
			"external_sku": extSKU,
		})
	}
	report := map[string]any{
		"parents_converted_to_loopa_format":  totalParentsUpdated,
		"variants_converted_to_loopa_format": totalVariantsUpdated,
		"samples":                            samples,
	}
	b, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(b))
	return nil
}

func inspectSyncJobsCLI(ctx context.Context) error {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Release stale leases on any in-flight jobs so the updated worker picks them up immediately
	_, _ = pool.Exec(ctx, `
		UPDATE sync_jobs
		SET locked_until = NULL,
		    next_attempt_at = now()
		WHERE status IN ('PENDING', 'PROCESSING')`)
	_, _ = pool.Exec(ctx, `
		UPDATE sync_job_items
		SET next_retry_at = NULL
		WHERE status = 'PENDING'`)

	caRows, _ := pool.Query(ctx, `
		SELECT sc.code, ca.store_name, ca.connection_status
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		ORDER BY ca.created_at ASC`)
	defer caRows.Close()
	var accounts []map[string]string
	for caRows.Next() {
		var code, name, st string
		_ = caRows.Scan(&code, &name, &st)
		accounts = append(accounts, map[string]string{"channel": code, "store": name, "status": st})
	}

	jRows, _ := pool.Query(ctx, `
		SELECT id::text, job_type, route_pattern, COALESCE(sync_scope, ''), status,
		       total_items, processed_items, success_items, failed_items,
		       COALESCE(error_summary, ''),
		       COALESCE((SELECT string_agg(COALESCE(error_code,'') || ':' || COALESCE(error_message,''), ' | ') FROM sync_job_items WHERE job_id = sync_jobs.id), '')
		FROM sync_jobs
		ORDER BY created_at DESC
		LIMIT 10`)
	defer jRows.Close()
	var jobs []map[string]any
	for jRows.Next() {
		var id, jt, rp, sc, st, errSum, itemErrs string
		var tot, proc, succ, fail int
		_ = jRows.Scan(&id, &jt, &rp, &sc, &st, &tot, &proc, &succ, &fail, &errSum, &itemErrs)
		jobs = append(jobs, map[string]any{
			"id": id, "type": jt, "route": rp, "scope": sc, "status": st,
			"total": tot, "processed": proc, "success": succ, "failed": fail,
			"error_summary": errSum, "item_errors": itemErrs,
		})
	}

	out, _ := json.MarshalIndent(map[string]any{"connected_accounts": accounts, "jobs": jobs}, "", "  ")
	fmt.Println(string(out))
	return nil
}

func syncLoopaCategoriesAndSKUsCLI(ctx context.Context) error {
	pool, err := postgres.Connect(ctx, os.Getenv("PROVIO_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	keys, _ := crypto.ParseKeys(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	vault, _ := crypto.NewVault(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"), keys)
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), postgres.NewCredentialStore(pool, vault))
	stockStore := postgres.NewStockStore(pool)

	var sellerID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE' LIMIT 1`).Scan(&sellerID); err != nil {
		return fmt.Errorf("find active merchant: %w", err)
	}

	lCfg, _, err := repo.GetLoopaPartnerConfig(ctx, sellerID)
	if err != nil {
		return fmt.Errorf("load loopa partner config: %w", err)
	}
	client, err := loopa.NewPROVIOProviderClient(lCfg.ProviderBaseURL, lCfg.PartnerID, lCfg.PartnerKey, nil)
	if err != nil {
		return fmt.Errorf("init loopa client: %w", err)
	}
	rawTree, err := client.ListCategories(ctx)
	if err != nil {
		return fmt.Errorf("fetch loopa categories: %w", err)
	}
	var convertNode func(n loopa.CategoryNode) repositories.CategoryNode
	convertNode = func(n loopa.CategoryNode) repositories.CategoryNode {
		var pID, icon, color string
		if n.ParentID != nil {
			pID = *n.ParentID
		}
		if n.Icon != nil {
			icon = *n.Icon
		}
		if n.Color != nil {
			color = *n.Color
		}
		subs := make([]repositories.CategoryNode, 0, len(n.Subcategories))
		for _, s := range n.Subcategories {
			subs = append(subs, convertNode(s))
		}
		return repositories.CategoryNode{
			ID: n.ID, ParentID: pID, Code: n.Code, Name: n.Name, Slug: n.Slug,
			Icon: icon, Color: color, Level: n.Level, SortOrder: n.SortOrder,
			IsLeaf: n.IsLeaf, IsActive: n.IsActive, Subcategories: subs,
		}
	}
	tree := make([]repositories.CategoryNode, 0, len(rawTree))
	for _, r := range rawTree {
		tree = append(tree, convertNode(r))
	}
	catCount, err := stockStore.UpsertCategories(ctx, tree)
	if err != nil {
		return fmt.Errorf("upsert product_categories: %w", err)
	}
	res, err := stockStore.ReclassifyAndRegenerateSKUs(ctx, sellerID)
	if err != nil {
		return fmt.Errorf("reclassify & regenerate skus: %w", err)
	}

	// Category distribution summary
	distRows, _ := pool.Query(ctx, `
		SELECT COALESCE(category, ''), COALESCE(subcategory, ''), COALESCE(category_code, ''), count(*)
		FROM products
		WHERE merchant_id = $1
		GROUP BY 1, 2, 3
		ORDER BY count(*) DESC
		LIMIT 20`, sellerID)
	defer distRows.Close()
	var dist []map[string]any
	for distRows.Next() {
		var c, s, code string
		var cnt int
		_ = distRows.Scan(&c, &s, &code, &cnt)
		dist = append(dist, map[string]any{"category": c, "subcategory": s, "code": code, "count": cnt})
	}

	// Diverse samples (1 per distinct category_code)
	sRows, _ := pool.Query(ctx, `
		SELECT DISTINCT ON (p.category_code)
		       p.name, COALESCE(p.category, ''), COALESCE(p.subcategory, ''), COALESCE(p.category_code, ''),
		       p.internal_sku, pv.sku,
		       COALESCE(NULLIF(trim(pv.variant_name), ''), NULLIF(trim(pv.attributes->>'variation'), ''), 'Default')
		FROM products p
		JOIN product_variants pv ON pv.product_id = p.id AND pv.merchant_id = p.merchant_id
		WHERE p.merchant_id = $1
		ORDER BY p.category_code, pv.sku ASC
		LIMIT 15`, sellerID)
	defer sRows.Close()
	var samples []map[string]string
	for sRows.Next() {
		var name, cat, sub, code, pSKU, vSKU, vName string
		_ = sRows.Scan(&name, &cat, &sub, &code, &pSKU, &vSKU, &vName)
		samples = append(samples, map[string]string{
			"product_name": name,
			"loopa_cat":    cat + " > " + sub + " [" + code + "]",
			"sku_induk":    pSKU,
			"sku_variasi":  vSKU,
			"variant":      vName,
		})
	}

	b, _ := json.MarshalIndent(map[string]any{
		"categories_synced":      catCount,
		"products_classified":    res.ProductsClassified,
		"parent_skus_updated":    res.ParentSKUsUpdated,
		"variant_skus_updated":   res.VariantSKUsUpdated,
		"top_categories":         dist,
		"diverse_product_sample": samples,
	}, "", "  ")
	fmt.Println(string(b))
	return nil
}

func inspectUsersCLI(ctx context.Context) error {
	pool, err := postgres.Connect(ctx, os.Getenv("PROVIO_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT u.id::text, u.email, COALESCE(m.id::text, ''), COALESCE(m.name, ''), COALESCE(r.code, ''),
		       COALESCE((SELECT count(*) FROM products p WHERE p.merchant_id = m.id), 0) AS prod_cnt
		FROM users u
		LEFT JOIN merchant_users mu ON mu.user_id = u.id
		LEFT JOIN merchants m ON m.id = mu.merchant_id
		LEFT JOIN roles r ON r.id = mu.role_id
		ORDER BY u.email ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var uid, email, mid, mname, role string
		var cnt int
		_ = rows.Scan(&uid, &email, &mid, &mname, &role, &cnt)
		fmt.Printf("user=%s (%s) | merchant=%s (%s) | role=%s | products=%d\n", email, uid, mname, mid, role, cnt)
	}
	return nil
}

// shopeeAdsCLI checks Shopee Ads API access and optionally persists to DB:
// provioctl shopee-ads [-days 7] [-raw] [-save]
func shopeeAdsCLI(args []string) error {
	fs := flag.NewFlagSet("shopee-ads", flag.ExitOnError)
	days := fs.Int("days", 7, "days back")
	raw := fs.Bool("raw", false, "include a raw response sample")
	save := fs.Bool("save", false, "persist pulled ads data into insight.ads_daily & campaigns")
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
	svc := newChannelService(channeladapters.ShopeeEnvConfig(), repo, nil, nil)

	rows, err := pool.Query(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE'`)
	if err != nil {
		return err
	}
	var sellerIDs []string
	for rows.Next() {
		var sid string
		_ = rows.Scan(&sid)
		sellerIDs = append(sellerIDs, sid)
	}
	rows.Close()
	to := time.Now().AddDate(0, 0, -1)
	from := to.AddDate(0, 0, -(*days - 1))
	var insightMod *insight.Module
	if *save {
		insightMod = insight.New(pool)
		insightMod.SetAdsFetcher(svc)
	}
	for _, sid := range sellerIDs {
		if *save {
			sres, err := insightMod.SyncShopeeAds(ctx, sid, *days)
			if err != nil {
				fmt.Printf("seller %s save err: %v\n", sid, err)
				continue
			}
			b, _ := json.MarshalIndent(sres, "", "  ")
			fmt.Printf("seller %s saved ads:\n%s\n", sid, b)
			continue
		}
		res, err := svc.FetchShopeeAds(ctx, sid, from, to, *raw)
		if err != nil {
			fmt.Printf("seller %s: %v\n", sid, err)
			continue
		}
		for _, r := range res {
			var spend float64
			for _, d := range r.Daily {
				spend += d.Expense
			}
			b, _ := json.MarshalIndent(r, "", "  ")
			fmt.Printf("seller %s · spend %.0f over %d days\n%s\n", sid, spend, len(r.Daily), b)
		}
	}
	return nil
}
