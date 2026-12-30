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
	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/demand"
	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/envfile"
	"PROVIO/api/internal/infrastructure/mailer"
	"PROVIO/api/internal/infrastructure/messaging"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/loopa"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/infrastructure/providers/shopify"
	"PROVIO/api/internal/infrastructure/providers/tiktok"
	"PROVIO/api/internal/infrastructure/providers/tokopedia"
	"PROVIO/api/internal/infrastructure/redislimiter"
	"PROVIO/api/internal/infrastructure/runtimeguard"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/pushnotify"
	"PROVIO/api/internal/reports"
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

	channelSvc, credStore, shopeeClient := buildWorkerIntegrations(logger, pool)
	mpAuth := postgres.NewMarketplaceAuthStore(pool, credStore)

	syncHubSvc := synchub.NewService(
		postgres.NewSyncHubStore(pool),
		[]synchub.ChannelAdapter{
			synchub.NewShopeeChannelAdapter(channelSvc),
			synchub.NewLoopaChannelAdapter(channelSvc),
			synchub.NewTikTokShopChannelAdapter(tiktok.NewClient(tiktok.LoadConfigFromEnv()), mpAuth),
			synchub.NewTokopediaChannelAdapter(tokopedia.NewClient(tokopedia.LoadConfigFromEnv()), mpAuth),
			synchub.NewShopifyChannelAdapter(shopify.NewClient(shopify.LoadConfigFromEnv()), mpAuth),
		},
		logger,
	)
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
			withAdvisoryLock(jobCtx, pool, 884209, func() {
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

	// 2. Legacy transactional outbox relay (when Shopee direct pusher credentials exist)
	if shopeeClient != nil && credStore != nil {
		syncStore := postgres.NewSyncStore(pool)
		pusher := shopee.NewPusher(shopeeClient, credStore)
		legacySyncSvc := syncapp.NewService(syncStore, pusher, syncapp.Options{Logger: logger})
		updater := syncapp.NewChannelStockUpdater(legacySyncSvc, postgres.NewInboxStore(pool), logger)
		relay := syncapp.NewRelay(syncStore, messaging.Dispatcher{
			Logger:   logger,
			Handlers: []func(context.Context, syncdomain.Event) error{updater.Handle},
		}, logger)
		go func() {
			t := time.NewTicker(5 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					_, _ = legacySyncSvc.RunOnce(ctx, 20)
					_, _ = relay.RunOnce(ctx, 100)
				}
			}
		}()
	}

	// 3. Realtime order puller + stock deduction + auto-sync trigger (leader lock 884201)
	if channelSvc != nil {
		orderStock := postgres.NewOrderStockStore(pool)
		go runOrderSyncLoop(ctx, pool, channelSvc, orderStock, syncHubSvc, logger)
		go runWebhookConsumerLoop(ctx, pool, channelSvc, orderStock, syncHubSvc, logger)
	}

	// 4. Scheduled delta inventory sync + reservation expiry + monthly partition maintenance (leader lock 884202)
	go runScheduledMaintenanceLoop(ctx, pool, stockSvc, syncHubSvc, logger)

	// 5. PROViO Insight incremental warehouse & Shopee Ads sync
	go runInsightLoops(ctx, pool, insightMod, channelSvc != nil, logger)
	// Plan-based data retention (dry run unless PROVIO_RETENTION_DELETE=true).
	backoffice.New(pool).StartRetentionScheduler(ctx, logger)

	// 6. Business Performance Summary e-mails (Settings > Laporan Email), each minute
	webURL := strings.TrimSpace(os.Getenv("PROVIO_PUBLIC_WEB_URL"))
	if webURL == "" {
		webURL = "http://localhost:5000"
	}
	reportsMod := reports.New(pool, insightMod, commerce.New(pool), finance.New(pool), postgres.NewCostStore(pool), webURL, logger)
	if smtp := mailer.NewFromEnv(); smtp != nil {
		reportsMod.SetMailer(smtp)
	} else {
		logger.Warn("SMTP_USERNAME/SMTP_PASSWORD not set; business reports are not sent")
	}
	go reportsMod.RunScheduler(ctx, func(lctx context.Context, fn func()) { withAdvisoryLock(lctx, pool, 884210, fn) })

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
					withAdvisoryLock(pctx, pool, 884220, func() { pushMod.RunProfitTick(pctx) })
					cancel()
				}
			}
		}()
	}

	// 7. Product Boost (Naikkan Produk) of the Shopee shops that switched it on, each minute
	if channelSvc != nil {
		growthMod := growth.New(pool, channelSvc, nil)
		go growthMod.RunBoostScheduler(ctx, logger, func(lctx context.Context, fn func()) { withAdvisoryLock(lctx, pool, 884211, fn) })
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
	repo := postgres.NewShopeeIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	svc := channelintegration.NewService(shopeeCfg, repo, provider, logger).WithLoopaSupport(loopaCfg, repo, nil).WithTikTokSupport(repo).WithShopifySupport(repo)
	return svc, credStore, shopeeClient
}

func runOrderSyncLoop(
	ctx context.Context,
	pool *pgxpool.Pool,
	channelSvc *channelintegration.Service,
	orderStock *postgres.OrderStockStore,
	syncHubSvc *synchub.Service,
	logger *slog.Logger,
) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	lastOrderPull := map[string]time.Time{}

	orderPullInterval := func(c context.Context, mid string) time.Duration {
		settings, _, err := syncHubSvc.GetSettings(c, mid)
		if err != nil {
			return 45 * time.Second
		}
		for _, st := range settings {
			if strings.EqualFold(st.ChannelCode, "GLOBAL") {
				return time.Duration(st.OrderPullIntervalSeconds) * time.Second
			}
		}
		return 45 * time.Second
	}

	runOnce := func() {
		syncCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		defer cancel()
		withAdvisoryLock(syncCtx, pool, 884201, func() {
			mids := activeMerchantIDs(syncCtx, pool)
			for _, mid := range mids {
				interval := orderPullInterval(syncCtx, mid)
				if interval <= 0 || time.Since(lastOrderPull[mid]) < interval-2*time.Second {
					continue
				}
				lastOrderPull[mid] = time.Now()
				channelSvc.SyncConnectedOrdersRealtime(syncCtx, mid)

				stockCtx, stockCancel := context.WithTimeout(ctx, time.Minute)
				res, err := orderStock.Apply(stockCtx, mid)
				stockCancel()
				if err != nil {
					logger.Warn("order stock update failed", "merchant_id", mid, "err", err)
					continue
				}
				if len(res.VariantIDs) > 0 {
					syncHubSvc.TriggerAutoInventorySync(syncCtx, mid, res.VariantIDs, "ORDER_REALTIME")
				}
			}
		})
	}

	select {
	case <-ctx.Done():
		return
	case <-time.After(3 * time.Second):
		runOnce()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runOnce()
		}
	}
}

func runWebhookConsumerLoop(
	ctx context.Context,
	pool *pgxpool.Pool,
	channelSvc *channelintegration.Service,
	orderStock *postgres.OrderStockStore,
	syncHubSvc *synchub.Service,
	logger *slog.Logger,
) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		evCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		withAdvisoryLock(evCtx, pool, 884203, func() {
			res, err := channelSvc.ProcessOrderEvents(evCtx, 200)
			if err != nil {
				logger.Warn("order webhook processing failed", "err", err)
				return
			}
			for _, mid := range res.Merchants {
				sres, err := orderStock.Apply(evCtx, mid)
				if err == nil && len(sres.VariantIDs) > 0 {
					syncHubSvc.TriggerAutoInventorySync(evCtx, mid, sres.VariantIDs, "ORDER_WEBHOOK")
				}
			}
		})
		cancel()
	}
}

func runScheduledMaintenanceLoop(
	ctx context.Context,
	pool *pgxpool.Pool,
	stockSvc *stockapp.Service,
	syncHubSvc *synchub.Service,
	logger *slog.Logger,
) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	lastPartitionCheck := time.Time{}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			schedCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			withAdvisoryLock(schedCtx, pool, 884202, func() {
				if expired, err := stockSvc.ExpireDueReservations(schedCtx, 200); err == nil && len(expired) > 0 {
					byMerchant := map[string][]string{}
					for _, r := range expired {
						byMerchant[r.MerchantID] = append(byMerchant[r.MerchantID], r.VariantID)
					}
					for mid, variants := range byMerchant {
						syncHubSvc.TriggerAutoInventorySync(schedCtx, mid, variants, "RESERVATION_EXPIRED")
					}
				}

				for _, mid := range activeMerchantIDs(schedCtx, pool) {
					syncHubSvc.RunScheduledSyncTick(schedCtx, mid)
				}

				if time.Since(lastPartitionCheck) >= 6*time.Hour {
					lastPartitionCheck = time.Now()
					if _, err := postgres.EnsureInventoryLedgerPartitions(schedCtx, pool); err != nil {
						logger.Warn("periodic ledger partition check failed", "err", err)
					}
					if _, err := postgres.ScrubExpiredOrderPII(schedCtx, pool, postgres.ConfiguredPIIRetentionDays()); err != nil {
						logger.Warn("periodic orders PII retention scrub failed", "err", err)
					}
				}
			})
			cancel()
		}
	}
}

func runInsightLoops(ctx context.Context, pool *pgxpool.Pool, insightMod *insight.Module, hasChannels bool, logger *slog.Logger) {
	go func() {
		t := time.NewTicker(2 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				bCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
				insightMod.RunBatchAll(bCtx, insight.BatchIncremental, logger)
				cancel()
			}
		}
	}()
	if hasChannels {
		go func() {
			// Soon after a start, then hourly: restarts must not keep putting it off.
			t := time.NewTimer(2 * time.Minute)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					t.Reset(time.Hour)
					aCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
					withAdvisoryLock(aCtx, pool, 884204, func() { insightMod.RunAdsSyncAll(aCtx, logger) })
					cancel()
				}
			}
		}()
	}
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

func withAdvisoryLock(ctx context.Context, pool *pgxpool.Pool, key int64, fn func()) bool {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return false
	}
	defer conn.Release()
	var acquired bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&acquired); err != nil || !acquired {
		return false
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, key) }()
	fn()
	return true
}
