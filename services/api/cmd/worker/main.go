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

	stockapp "PROVIO/api/internal/application/stock"
	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/bootstrap"
	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/demand"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/health"
	"PROVIO/api/internal/infrastructure/envfile"
	"PROVIO/api/internal/infrastructure/mailer"
	"PROVIO/api/internal/infrastructure/persistence/migrate"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
	"PROVIO/api/internal/infrastructure/redislimiter"
	"PROVIO/api/internal/infrastructure/runtimeguard"
	"PROVIO/api/internal/infrastructure/webpush"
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
	if parts, err := postgres.EnsureInventoryLedgerPartitions(ctx, pool); err != nil {
		logger.Error("inventory_ledger monthly partitioning failed", "err", err)
	} else {
		logger.Info("inventory_ledger monthly partitions ready", "partitions", parts)
	}
	_ = postgres.EnsureOmnichannelProvidersSchema(ctx, pool)
	// The schema comes from the migrations; only data repairs run here.
	if err := postgres.RepairData(ctx, pool); err != nil {
		logger.Error("startup data repairs failed", "err", err)
	}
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

	channels, err := bootstrap.ChannelIntegration(pool, logger)
	if err != nil {
		logger.Error("channel integration", "err", err)
		os.Exit(1)
	}
	channelSvc := channels.Service
	syncHubSvc := bootstrap.SyncHub(pool, channels, logger)
	if redisLim != nil {
		syncHubSvc.SetDistributedLimiter(redisLim)
	}

	stockStore := postgres.NewStockStore(pool)
	stockSvc := stockapp.NewService(stockStore, stockStore)
	insightMod := insight.New(pool).WithIntegrationSwitch(marketplaceguard.Enabled)
	if channelSvc != nil {
		insightMod.SetAdsFetcher(channelSvc)
	}
	demandMod := demand.New(pool).WithInventory(postgres.NewInventoryDirectory(pool))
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
	backofficeMod := backoffice.New(pool)
	backofficeMod.StartRetentionScheduler(ctx, logger)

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
	pushMod := pushnotify.New(pool, finance.New(pool), logger).WithSender(webpush.New(nil))
	{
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
	// Per-module health (served on /healthz/modules below).
	moduleChecks := func() map[string]health.Checker {
		checks := workers.CoreChecks(pool, marketplaceguard.Enabled)
		checks["insight"], checks["pushnotify"], checks["backoffice"] = insight.Health(insightMod), pushnotify.Health(pushMod), backoffice.Health(backofficeMod)
		return checks
	}
	if channelSvc != nil {
		growthMod := growth.New(pool, channelSvc, nil).WithIntegrationSwitch(marketplaceguard.Enabled)
		core := moduleChecks
		moduleChecks = func() map[string]health.Checker {
			checks := core()
			checks["growth"] = growth.Health(growthMod)
			return checks
		}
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
		// Backlog of every asynchronous stream (outbox per event type, webhooks,
		// DLQ, active sync jobs). Internal port only; alert on growing ages.
		mux.HandleFunc("GET /healthz/details", func(w http.ResponseWriter, r *http.Request) {
			hctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			details, err := workers.Health(hctx, pool)
			w.Header().Set("Content-Type", "application/json")
			if err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "error", "error": err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "details": details})
		})
		// Health of each module; 503 when one is down.
		mux.HandleFunc("GET /healthz/modules", func(w http.ResponseWriter, r *http.Request) {
			rep := health.Run(r.Context(), 4*time.Second, moduleChecks())
			w.Header().Set("Content-Type", "application/json")
			if rep.Status == health.Down {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
			_ = json.NewEncoder(w).Encode(rep)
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
