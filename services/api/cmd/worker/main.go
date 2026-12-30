// Command worker runs PROVIO's standalone, horizontally scalable background worker node.
//
// In multi-node / 100K+ SKU deployments, run cmd/api with PROVIO_EMBEDDED_WORKERS=false
// and scale cmd/worker replicas independently. Queue claims use PostgreSQL FOR UPDATE SKIP LOCKED
// leases, periodic schedulers coordinate via PostgreSQL session advisory locks, and per-channel
// marketplace API quotas coordinate across nodes via Redis (PROVIO_REDIS_ADDR) with seamless
// local token-bucket fallback.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
	stockapp "PROVIO/api/internal/application/stock"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/demand"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/infrastructure/channeladapters"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/envfile"
	"PROVIO/api/internal/infrastructure/mailer"
	"PROVIO/api/internal/infrastructure/netguard"
	"PROVIO/api/internal/infrastructure/persistence/migrate"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/loopa"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/infrastructure/redislimiter"
	"PROVIO/api/internal/infrastructure/runtimeguard"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/pushnotify"
	"PROVIO/api/internal/reports"
	"PROVIO/api/internal/workers"
)

func main() {
	envfile.LoadOptional(".env", "../.env", "../../.env", "../../../.env")
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	dsn := strings.TrimSpace(os.Getenv("PROVIO_DATABASE_URL"))
	if dsn == "" {
		logger.Error("PROVIO_DATABASE_URL is required for cmd/worker")
		os.Exit(1)
	}
	if err := runtimeguard.ValidateWorkerRuntime(dsn); err != nil {
		logger.Error("production security startup guard failed", "err", err)
		os.Exit(1)
	}

	concurrency, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("PROVIO_WORKER_CONCURRENCY")))
	if concurrency <= 0 {
		concurrency = 4
	}
	healthAddr := strings.TrimSpace(os.Getenv("PROVIO_WORKER_HEALTH_ADDR"))
	if healthAddr == "" {
		healthAddr = ":5002"
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	connCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	pool, err := postgres.Connect(connCtx, dsn)
	cancel()
	if err != nil {
		logger.Error("database connection failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := migrate.ApplyOnStartup(ctx, dsn, logger); err != nil {
		logger.Error("database migrations failed", "err", err)
		os.Exit(1)
	}
	if !marketplaceguard.Enabled() {
		logger.Warn("marketplace integration DISABLED: no stock/price pushes, product edits, order pulls or OAuth calls to Shopee, TikTok Shop, Tokopedia, Shopify or Loopa", "state", marketplaceguard.Describe())
	}
	if err := postgres.EnsureDomainSchemas(ctx, pool); err != nil {
		logger.Error("domain schema separation (0047/0073/0074) failed", "err", err)
	} else {
		logger.Info("domain schemas ready", "schemas", []string{"identity", "inventory", "commerce", "procure", "insight"})
	}
	if parts, err := postgres.EnsureInventoryLedgerPartitions(ctx, pool); err != nil {
		logger.Error("inventory_ledger monthly partitioning failed", "err", err)
	} else {
		logger.Info("inventory_ledger monthly partitions ready", "partitions", parts)
	}
	_ = postgres.EnsureOmnichannelProvidersSchema(ctx, pool)
	if err := postgres.EnsureSettlementSchema(ctx, pool); err != nil {
		logger.Error("settlement breakdown schema (0062) not applied", "err", err)
	}
	_ = postgres.EnsureOrderStockSchema(ctx, pool)
	_ = postgres.EnsureInventoryAuthoritySchema(ctx, pool)
	_ = postgres.EnsureStockLifecycleSchema(ctx, pool)
	_ = postgres.EnsureSyncJobStoreSchema(ctx, pool)
	_ = insight.EnsureSchema(ctx, pool)
	_ = growth.EnsureSchema(ctx, pool)
	_ = demand.EnsureSchema(ctx, pool)
	_ = reports.EnsureSchema(ctx, pool)
	_ = postgres.EnsurePIIRetentionSchema(ctx, pool)
	_ = postgres.EnsureAuditLogImmutability(ctx, pool)
	_, _ = postgres.ScrubExpiredOrderPII(ctx, pool, postgres.ConfiguredPIIRetentionDays())

	redisLim := redislimiter.NewFromEnv()
	if redisLim != nil {
		defer redisLim.Close()
		if err := redisLim.Ping(ctx); err != nil {
			logger.Warn("redis distributed rate limiter unreachable; worker using per-node memory buckets", "addr", redisLim.Addr(), "err", err)
		} else {
			logger.Info("redis distributed rate limiter connected", "addr", redisLim.Addr())
		}
	}

	channelSvc, credStore, _ := buildWorkerIntegrations(logger, pool)
	mpAuth := postgres.NewMarketplaceAuthStore(pool, credStore)

	syncHubSvc := synchub.NewService(
		postgres.NewSyncHubStore(pool),
		channeladapters.Default(channelSvc, mpAuth),
		logger,
	)
	syncHubSvc.WithIntegrationSwitch(marketplaceguard.Enabled)
	if redisLim != nil {
		syncHubSvc.SetDistributedLimiter(redisLim)
	}

	stockStore := postgres.NewStockStore(pool)
	stockSvc := stockapp.NewService(stockStore, stockStore)
	insightMod := insight.New(pool)
	if channelSvc != nil {
		insightMod.SetAdsFetcher(channelSvc)
	}
	_ = insight.EnsureAdsCostSchema(ctx, insightMod)
	demandMod := demand.New(pool)
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		runSnapshots := func() {
			jobCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			workers.WithAdvisoryLock(jobCtx, pool, 884209, func() {
				for _, mid := range activeMerchantIDs(jobCtx, pool) {
					_, _ = demandMod.RunForecastSnapshotJob(jobCtx, mid, "", 30)
				}
			})
		}
		runSnapshots()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runSnapshots()
			}
		}
	}()

	// 1. SyncHub multi-worker async queue consumers (FOR UPDATE SKIP LOCKED)
	syncHubSvc.StartWorker(ctx, concurrency)
	defer syncHubSvc.StopWorker()
	logger.Info("synchub async workers started",
		"concurrency", concurrency,
		"channels", []string{"SHOPEE", "LOOPA", "TIKTOK", "TOKOPEDIA", "SHOPIFY"},
	)

	// 2–5. Shared core loops (internal/workers, also run by cmd/api in embedded
	//      mode): outbox relay → SyncHub, order polling + order stock, order
	//      webhooks, maintenance (reservation expiry, scheduled sync,
	//      partitions, PII retention), Insight batch and ads sync.
	workers.StartCore(ctx, workers.Deps{
		Pool: pool, Channels: channelSvc, SyncHub: syncHubSvc, Stock: stockSvc, Insight: insightMod, Logger: logger,
	})
	// Plan-based data retention (dry run unless PROVIO_RETENTION_DELETE=true).
	backoffice.New(pool).StartRetentionScheduler(ctx, logger)

	// 6. Business Performance Summary e-mails (Settings > Laporan Email), each minute
	webURL := strings.TrimSpace(os.Getenv("PROVIO_PUBLIC_WEB_URL"))
	if webURL == "" {
		webURL = "http://localhost:5000"
	}
	reportsMod := reports.New(pool, insightMod, commerce.New(pool).WithInventory(postgres.NewInventoryDirectory(pool)), finance.New(pool), postgres.NewCostStore(pool), webURL, logger)
	if smtp := mailer.NewFromEnv(); smtp != nil {
		reportsMod.SetMailer(smtp)
	} else {
		logger.Warn("SMTP_USERNAME/SMTP_PASSWORD not set; business reports are not sent")
	}
	go reportsMod.RunScheduler(ctx, func(lctx context.Context, fn func()) { workers.WithAdvisoryLock(lctx, pool, 884210, fn) })

	// 7. Push notifications of today's operating profit, every 2 minutes
	pushMod := pushnotify.New(pool, finance.New(pool), logger)
	if err := pushMod.EnsureSchema(ctx); err != nil {
		logger.Error("push notification schema failed", "err", err)
	} else {
		go func() {
			t := time.NewTicker(2 * time.Minute)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					pctx, cancel := context.WithTimeout(ctx, 90*time.Second)
					workers.WithAdvisoryLock(pctx, pool, 884220, func() { pushMod.RunProfitTick(pctx) })
					cancel()
				}
			}
		}()
	}

	// 7. Product Boost (Naikkan Produk) of the Shopee shops that switched it on, each minute
	if channelSvc != nil {
		growthMod := growth.New(pool, channelSvc, nil)
		go growthMod.RunBoostScheduler(ctx, logger, func(lctx context.Context, fn func()) { workers.WithAdvisoryLock(lctx, pool, 884211, fn) })
	}

	// 8. Optional Kubernetes / supervisor health endpoint
	var healthSrv *http.Server
	if !strings.EqualFold(healthAddr, "off") {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":      "ok",
				"service":     "PROVIO-worker",
				"concurrency": concurrency,
				"redis":       redisLim != nil,
			})
		})
		healthSrv = &http.Server{
			Addr:              healthAddr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		go func() {
			logger.Info("worker health server listening", "addr", healthAddr)
			if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Warn("worker health server stopped", "err", err)
			}
		}()
	}

	<-ctx.Done()
	logger.Info("worker shutting down")
	if healthSrv != nil {
		shCtx, shCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = healthSrv.Shutdown(shCtx)
		shCancel()
	}
}

func buildWorkerIntegrations(logger *slog.Logger, pool *pgxpool.Pool) (*channelintegration.Service, *postgres.CredentialStore, *shopee.Client) {
	var credStore *postgres.CredentialStore
	activeKey := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"))
	rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if activeKey != "" && rawKeys != "" {
		keys, err := crypto.ParseKeys(rawKeys)
		if err != nil {
			logger.Error("credential vault keys", "err", err)
			os.Exit(1)
		}
		vault, err := crypto.NewVault(activeKey, keys)
		if err != nil {
			logger.Error("credential vault", "err", err)
			os.Exit(1)
		}
		credStore = postgres.NewCredentialStore(pool, vault)
	}

	shopeeCfg := shopee.LoadConfigFromEnv()
	var (
		provider     channelintegration.ShopeeProvider
		shopeeClient *shopee.Client
	)
	if shopeeCfg.Configured() {
		signer, err := shopee.NewSigner(shopeeCfg.PartnerID, shopeeCfg.PartnerKey())
		if err != nil {
			logger.Error("shopee signer", "err", err)
			os.Exit(1)
		}
		client, err := shopee.NewClient(shopeeCfg.ActiveBaseURL(), nil, signer)
		if err != nil {
			logger.Error("shopee client", "err", err)
			os.Exit(1)
		}
		shopeeClient = client
		provider = channelintegration.LiveShopeeProvider{Client: client, Signer: signer}
	} else if shopeeCfg.Disabled {
		logger.Info("Shopee Open Platform integration disabled by environment (SHOPEE_ENABLED=false)")
	}

	loopaCfg := loopa.LoadPartnerConfigFromEnv()
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	svc := channelintegration.NewService(shopeeCfg, repo, provider, logger).WithLoopaSupport(loopaCfg, repo, nil).WithTikTokSupport(repo).WithShopifySupport(repo).WithIntegrationSwitch(marketplaceguard.Enabled).WithURLPolicy(netguard.ChannelURLPolicy{})
	return svc, credStore, shopeeClient
}

func activeMerchantIDs(ctx context.Context, pool *pgxpool.Pool) []string {
	rows, err := pool.Query(ctx, `
		SELECT m.id::text
		FROM merchants m
		WHERE m.status = 'ACTIVE'
		  AND EXISTS (SELECT 1 FROM seller_stores ss WHERE ss.seller_id = m.id AND ss.status = 'ACTIVE')
		  AND EXISTS (SELECT 1 FROM channel_accounts ca WHERE ca.merchant_id = m.id AND ca.connection_status = 'CONNECTED')`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
