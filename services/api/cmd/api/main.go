// Command api runs the PROVIO HTTP API.
package main

import (
	"PROVIO/api/internal/affiliate"
	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/infrastructure/providers/midtrans"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"PROVIO/api/internal/application/approval"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	catalogapp "PROVIO/api/internal/application/catalog"
	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/application/hpp"
	appidentity "PROVIO/api/internal/application/identity"
	inventoryapp "PROVIO/api/internal/application/inventory"
	"PROVIO/api/internal/application/orderreturns"
	purchasingapp "PROVIO/api/internal/application/purchasing"
	reconapp "PROVIO/api/internal/application/reconciliation"
	stockapp "PROVIO/api/internal/application/stock"
	"PROVIO/api/internal/application/stockadjustment"
	"PROVIO/api/internal/application/stockopname"
	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/envfile"
	"PROVIO/api/internal/infrastructure/mailer"
	"PROVIO/api/internal/infrastructure/memory"
	"PROVIO/api/internal/infrastructure/persistence/migrate"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
	"PROVIO/api/internal/workers"
	"PROVIO/api/internal/rag"
	"PROVIO/api/internal/infrastructure/providers/google"
	"PROVIO/api/internal/infrastructure/providers/loopa"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/infrastructure/providers/shopify"
	"PROVIO/api/internal/infrastructure/providers/tiktok"
	"PROVIO/api/internal/infrastructure/providers/tokopedia"
	"PROVIO/api/internal/infrastructure/redislimiter"
	"PROVIO/api/internal/infrastructure/runtimeguard"
	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/demand"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/insight"
	httpapi "PROVIO/api/internal/interfaces/http"
	"PROVIO/api/internal/ports/repositories"
	"PROVIO/api/internal/notifications"
	"PROVIO/api/internal/pushnotify"
	"PROVIO/api/internal/reports"
)

func main() {
	envfile.LoadOptional(".env", "../.env", "../../.env", "../../../.env")

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	addr := envOr("PROVIO_API_ADDR", ":5001")
	cookieSecure := envOr("PROVIO_COOKIE_SECURE", "true") == "true"
	if err := runtimeguard.ValidateAPIRuntime(cookieSecure, os.Getenv("PROVIO_DATABASE_URL")); err != nil {
		logger.Error("production security startup guard failed", "err", err)
		os.Exit(1)
	}

	pool := connectDatabase(logger)
	redisLim := redislimiter.NewFromEnv()
	if redisLim != nil {
		defer redisLim.Close()
		if err := redisLim.Ping(context.Background()); err != nil {
			logger.Warn("redis distributed rate limiter unreachable; falling back to local memory buckets", "addr", redisLim.Addr(), "err", err)
		} else {
			logger.Info("redis distributed rate limiter connected", "addr", redisLim.Addr())
		}
	}

	if pool != nil {
		// Numbered migrations first (tracked in public.schema_migrations); a
		// failure stops startup so a deploy rolls back instead of running new
		// code on an old schema.
		if err := migrate.ApplyOnStartup(context.Background(), os.Getenv("PROVIO_DATABASE_URL"), logger); err != nil {
			logger.Error("database migrations failed", "err", err)
			os.Exit(1)
		}
		if !marketplaceguard.Enabled() {
			logger.Warn("marketplace integration DISABLED: no stock/price pushes, product edits, order pulls or OAuth calls to Shopee, TikTok Shop, Tokopedia, Shopify or Loopa", "state", marketplaceguard.Describe())
		}
		if err := postgres.EnsureDomainSchemas(context.Background(), pool); err != nil {
			logger.Error("domain schema separation (0047/0073/0074) failed", "err", err)
		} else {
			logger.Info("domain schemas ready", "schemas", []string{"identity", "inventory", "commerce", "procure", "insight"})
		}
		if parts, err := postgres.EnsureInventoryLedgerPartitions(context.Background(), pool); err != nil {
			logger.Error("inventory_ledger monthly partitioning (0038) failed", "err", err)
		} else {
			logger.Info("inventory_ledger monthly partitions ready", "partitions", parts)
		}
		if err := backoffice.EnsureSchema(context.Background(), pool); err != nil {
			logger.Error("backoffice schema not applied", "err", err)
		} else {
			logger.Info("backoffice schema ready")
		}
		if err := postgres.EnsureOmnichannelProvidersSchema(context.Background(), pool); err != nil {
			logger.Error("omnichannel providers schema not applied", "err", err)
		}
		if err := postgres.EnsureUserPasswordSetSchema(context.Background(), pool); err != nil {
			logger.Error("user password_set schema (0039) not applied", "err", err)
		}
		if err := postgres.EnsureTenantOwnershipIsolation(context.Background(), pool); err != nil {
			logger.Error("tenant ownership isolation (0040) not applied", "err", err)
		}
		if err := postgres.EnsureAccessGovernanceSchema(context.Background(), pool); err != nil {
			logger.Error("access governance schema (0042) not applied", "err", err)
		}
		if err := postgres.EnsureAuditLogImmutability(context.Background(), pool); err != nil {
			logger.Error("audit_logs append-only trigger (0043) not applied", "err", err)
		}
		if err := postgres.EnsureLoginDeviceOTPSchema(context.Background(), pool); err != nil {
			logger.Error("login device OTP & username schema (0044) not applied", "err", err)
		}
		if err := postgres.EnsurePasswordResetSchema(context.Background(), pool); err != nil {
			logger.Error("password reset tokens schema (0053) not applied", "err", err)
		}
		ensureInventorySyncHardening(context.Background(), pool, logger)
		ensureOrderFulfillmentFields(context.Background(), pool, logger)
		if err := postgres.EnsureSettlementSchema(context.Background(), pool); err != nil {
			logger.Error("settlement breakdown schema (0062) not applied", "err", err)
		}
		if err := postgres.EnsureOrderStockSchema(context.Background(), pool); err != nil {
			logger.Error("order stock schema not applied", "err", err)
		}
		if err := postgres.EnsureInventoryAuthoritySchema(context.Background(), pool); err != nil {
			logger.Error("inventory authority schema (0029) not applied", "err", err)
		}
		if err := postgres.EnsureStockLifecycleSchema(context.Background(), pool); err != nil {
			logger.Error("stock lifecycle schema (0030) not applied", "err", err)
		}
		if err := postgres.EnsureStockOpnameSchema(context.Background(), pool); err != nil {
			logger.Error("stock opname schema (0031) not applied", "err", err)
		}
		if err := postgres.EnsureStockAdjustmentSchema(context.Background(), pool); err != nil {
			logger.Error("stock adjustment schema not applied", "err", err)
		}
		if err := postgres.EnsureCostManagementSchema(context.Background(), pool); err != nil {
			logger.Error("cost management schema (0032) not applied", "err", err)
		}
		if err := postgres.EnsureSupplierProfileSchema(context.Background(), pool); err != nil {
			logger.Error("supplier profile schema (0033) not applied", "err", err)
		}
		if err := postgres.EnsureApprovalSettingsSchema(context.Background(), pool); err != nil {
			logger.Error("approval settings schema not applied", "err", err)
		}
		if err := postgres.EnsureSyncJobStoreSchema(context.Background(), pool); err != nil {
			logger.Error("sync job store schema (0035) not applied", "err", err)
		}
		if err := postgres.EnsureChannelAccountNameSchema(context.Background(), pool); err != nil {
			logger.Error("channel account name schema (0034) not applied", "err", err)
		}
		if err := postgres.EnsurePurchaseCostsSchema(context.Background(), pool); err != nil {
			logger.Error("purchase order costs schema not applied", "err", err)
		}
		if err := postgres.EnsurePurchaseOrderStoreSchema(context.Background(), pool); err != nil {
			logger.Error("purchase order store scope schema (0045) not applied", "err", err)
		}
		if err := finance.EnsureSchema(context.Background(), pool); err != nil {
			logger.Error("PROViO Finance schema (0054) not applied", "err", err)
		}
		if err := commerce.EnsureSchema(context.Background(), pool); err != nil {
			logger.Error("PROViO Commerce schema (0055) not applied", "err", err)
		}
		if err := insight.EnsureSchema(context.Background(), pool); err != nil {
			logger.Error("PROViO Insight schema not applied", "err", err)
		}
		if err := growth.EnsureSchema(context.Background(), pool); err != nil {
			logger.Error("PROViO Growth schema (0048) not applied", "err", err)
		}
		if err := demand.EnsureSchema(context.Background(), pool); err != nil {
			logger.Error("PROViO PROVIO Demand Engine schema (0050) not applied", "err", err)
		}
		if err := reports.EnsureSchema(context.Background(), pool); err != nil {
			logger.Error("business reports schema (0057) not applied", "err", err)
		}
		if err := pushnotify.New(pool, nil, logger).EnsureSchema(context.Background()); err != nil {
			logger.Error("push notification schema not applied", "err", err)
		}
		if err := postgres.EnsurePIIRetentionSchema(context.Background(), pool); err != nil {
			logger.Error("orders PII retention schema (0041) not applied", "err", err)
		} else {
			retDays := postgres.ConfiguredPIIRetentionDays()
			if _, err := postgres.ScrubExpiredOrderPII(context.Background(), pool, retDays); err != nil {
				logger.Warn("initial orders PII retention scrub skipped", "err", err)
			} else {
				logger.Info("orders PII retention policy active", "retention_days", retDays)
			}
		}
	}

	var (
		identityRepos = memoryRepos()
		mappings      *catalogapp.MappingService
		inventory     *inventoryapp.Service
		syncSvc       *syncapp.Service
		reconSvc      *reconapp.Service
		audit         repositories.AuditRepository
		overview      repositories.OverviewRepository
		stockSvc      *stockapp.Service
		purchasingSvc *purchasingapp.Service
		insightMod    *insight.Module
		growthMod     *growth.Module
		financeMod    *finance.Module
		commerceMod   *commerce.Module
		demandMod     *demand.Module
		channelSvc    *channelintegration.Service
		syncHubSvc    *synchub.Service
	)
	if pool == nil {
		logger.Warn("PROVIO_DATABASE_URL not set; using in-memory stores (no users, login disabled, business routes disabled)")
	} else {
		pg := postgres.NewIdentityStore(pool)
		identityRepos = identityRepositories{pg, pg, pg}
		catalogStore := postgres.NewCatalogStore(pool)
		inventoryStore := postgres.NewInventoryStore(pool)
		mappings = catalogapp.NewMappingService(catalogStore)
		inventory = inventoryapp.NewService(inventoryStore)
		if src := loopaSource(logger); src != nil {
			inventory.WithSource(inventoryapp.SourceDeps{Source: src, Refs: catalogStore, Writer: inventoryStore})
		}
		// The API only queues sync jobs; cmd/worker pushes them to Shopee.
		syncSvc = syncapp.NewService(postgres.NewSyncStore(pool), nil, syncapp.Options{Logger: logger})
		reconSvc = reconapp.NewService(postgres.NewReconciliationStore(pool), inventory, syncSvc)
		audit = postgres.NewAuditStore(pool)
		overview = postgres.NewOverviewStore(pool)
		stockStore := postgres.NewStockStore(pool)
		stockSvc = stockapp.NewService(stockStore, stockStore)
		purchasingSvc = purchasingapp.NewService(postgres.NewPurchasingStore(pool))
		insightMod = insight.New(pool)
		var credStore *postgres.CredentialStore
		channelSvc, credStore = buildChannelIntegration(logger, pool)
		if channelSvc != nil {
			insightMod.SetAdsFetcher(channelSvc)
		}
		if err := insight.EnsureAdsCostSchema(context.Background(), insightMod); err != nil {
			logger.Error("ad cost schema not applied", "err", err)
		}
		growthMod = growth.New(pool, channelSvc, func(merchantID, reason string) {
			if insightMod != nil {
				insightMod.RefreshSoon(merchantID, reason, logger)
			}
		})
		demandMod = demand.New(pool)
		financeMod = finance.New(pool)
		if redisLim != nil {
			financeMod.SetCache(redisLim)
		}
		financeMod.WarmFinancialOverviewAsync()
		commerceMod = commerce.New(pool)
		mpAuth := postgres.NewMarketplaceAuthStore(pool, credStore)
		syncHubSvc = synchub.NewService(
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
		logger.Info("stores: postgresql", "synchub_channels", []string{"SHOPEE", "LOOPA", "TIKTOK", "TOKOPEDIA", "SHOPIFY"})
	}

	identitySvc, err := appidentity.NewService(identityRepos.users, identityRepos.memberships, identityRepos.sessions,
		appidentity.Config{SessionTTL: 12 * time.Hour})
	if err != nil {
		logger.Error("identity service", "err", err)
		os.Exit(1)
	}
	allowedOwnerEmails := envOr("PROVIO_ALLOWED_OWNER_EMAILS", postgres.PrimaryOwnerEmail)
	if invRepo, ok := identityRepos.memberships.(repositories.InviteAccessRepository); ok {
		identitySvc.WithInviteOnlyAccess(invRepo, allowedOwnerEmails)
		logger.Info("invite-only login guard active", "allowed_owners", allowedOwnerEmails)
	}
	publicWebURL := envOr("PROVIO_PUBLIC_WEB_URL", "http://localhost:5000")
	var affiliateMod *affiliate.Module
	if pool != nil {
		affiliateMod = affiliate.New(pool)
		if activeKey, rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY")), strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS")); activeKey != "" && rawKeys != "" {
			if keys, err := crypto.ParseKeys(rawKeys); err == nil {
				if v, err := crypto.NewVault(activeKey, keys); err == nil {
					affiliateMod.WithVault(v)
					logger.Info("affiliate bank field encryption enabled (AES-256-GCM)")
				} else {
					logger.Warn("affiliate bank encryption vault init failed", "err", err)
				}
			} else {
				logger.Warn("affiliate bank encryption keys parse failed", "err", err)
			}
		} else {
			logger.Warn("PROVIO_CREDENTIAL_ACTIVE_KEY or PROVIO_CREDENTIAL_KEYS not set; affiliate bank encryption disabled")
		}
		schemaCtx, schemaCancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := affiliateMod.EnsureSchema(schemaCtx); err != nil {
			logger.Warn("affiliate schema init skipped", "err", err)
		} else {
			logger.Info("affiliate schema ready")
		}
		schemaCancel()
	}
	var backofficeMod *backoffice.Module
	if pool != nil {
		backofficeMod = backoffice.New(pool)
		identitySvc.WithPlanEntitlements(backofficeMod)
		// Ensure backoffice.settings schema exists & load invite-only login toggle.
		initCtx, initCancel := context.WithTimeout(context.Background(), 10*time.Second)
		if enabled, err := backofficeMod.InviteOnlyLoginEnabled(initCtx); err == nil {
			identitySvc.SetInviteOnlyEnabled(enabled)
			logger.Info("invite-only login policy loaded from backoffice settings", "enabled", enabled)
		}
		initCancel()
		if cfg, ok := midtrans.ConfigFromEnv(); ok {
			backofficeMod.WithMidtrans(midtrans.New(cfg), strings.TrimRight(envOr("PROVIO_PUBLIC_WEB_URL", "http://localhost:5000"), "/")+"/billing")
			logger.Info("midtrans checkout enabled", "production", cfg.IsProduction)
			if msg := cfg.ModeMismatch(); msg != "" {
				logger.Warn("midtrans key/mode mismatch: "+msg)
			}
		} else {
			logger.Warn("MIDTRANS_SERVER_KEY / MIDTRANS_CLIENT_KEY not set; online plan checkout disabled")
		}
		if affiliateMod != nil {
			affiliateMod.WithPaymentVerifier(func(ctx context.Context, invoiceNo string) (string, error) {
				return backofficeMod.RefreshPayment(ctx, "", invoiceNo)
			})
		}
	}
	var reportsMod *reports.Module
	var notificationsMod *notifications.Module
	var pushMod *pushnotify.Module
	if pool != nil {
		notificationsMod = notifications.New(pool)
		pushMod = pushnotify.New(pool, financeMod, logger)
		reportsMod = reports.New(pool, insightMod, commerceMod, financeMod, postgres.NewCostStore(pool), publicWebURL, logger)
	}
	if smtpMailer := mailer.NewFromEnv(); smtpMailer != nil {
		if reportsMod != nil {
			reportsMod.SetMailer(smtpMailer)
		}
		if backofficeMod != nil {
			backofficeMod.SetPasswordResetMailer(smtpMailer, publicWebURL)
		}
		if affiliateMod != nil {
			affiliateMod.SetPasswordResetMailer(smtpMailer, publicWebURL)
		}
		identitySvc.WithInvitations(smtpMailer, publicWebURL)
		if resetRepo, ok := identityRepos.users.(repositories.PasswordResetRepository); ok {
			identitySvc.WithPasswordReset(resetRepo, smtpMailer, publicWebURL)
		}
		if devRepo, ok := identityRepos.sessions.(repositories.DeviceOTPRepository); ok {
			identitySvc.WithDeviceOTP(devRepo, smtpMailer)
			logger.Info("new-device login Email OTP, password reset & member invitations enabled", "smtp_from", smtpMailer.FromAddress(), "web_url", publicWebURL)
		} else {
			logger.Info("member email invitations & password reset enabled", "smtp_from", smtpMailer.FromAddress(), "web_url", publicWebURL)
		}
	} else {
		logger.Warn("SMTP_USERNAME/SMTP_PASSWORD not set; new-device Email OTP, password reset and member invitations disabled")
	}

	var (
		orderStockMonitor repositories.OrderStockMonitor
		returnsSvc        *orderreturns.Service
		opnameSvc         *stockopname.Service
		adjustmentSvc     *stockadjustment.Service
		hppSvc            *hpp.Service
		approvalSvc       *approval.Service
	)
	if pool != nil {
		orderStockMonitor = postgres.NewOrderStockStore(pool)
		returnsSvc = orderreturns.NewService(postgres.NewOrderReturnStore(pool))
		opnameSvc = stockopname.NewService(postgres.NewStockOpnameStore(pool))
		adjustmentSvc = stockadjustment.NewService(postgres.NewStockAdjustmentStore(pool))
		hppSvc = hpp.NewService(postgres.NewCostStore(pool))
		// Settings > Approval: stock opname, stock adjustment and reconciliation follow it (the
		// purchase order store reads it in its own transaction).
		approvalSvc = approval.NewService(postgres.NewApprovalSettingsStore(pool))
		opnameSvc.SetApprovals(approvalSvc)
		adjustmentSvc.SetApprovals(approvalSvc)
		if reconSvc != nil {
			reconSvc.SetApprovals(approvalSvc)
		}
	}

	var google *appidentity.GoogleLogin
	if pool != nil {
		google = googleLogin(logger, pool, identitySvc)
	}

	srv := &http.Server{
		Addr: addr,
		Handler: httpapi.NewRouter(httpapi.Deps{
			Identity:            identitySvc,
			Google:              google,
			EnableLoginSecurity: true,
			ChannelIntegration: channelSvc,
			SyncHub:            syncHubSvc,
			Mappings:           mappings,
			Inventory:          inventory,
			Sync:               syncSvc,
			Recon:              reconSvc,
			Audit:              audit,
			Overview:           overview,
			Stock:              stockSvc,
			OrderStock:         orderStockMonitor,
			Returns:            returnsSvc,
			StockOpname:        opnameSvc,
			StockAdjustment:    adjustmentSvc,
			HPP:                hppSvc,
			Purchasing:         purchasingSvc,
			Insight:            insightMod,
			Growth:             growthMod,
			Finance:            financeMod,
			Commerce:           commerceMod,
			Demand:             demandMod,
			Approvals:          approvalSvc,
			Notifications:      notificationsMod,
			Push:               pushMod,
			Reports:            reportsMod,
			RAG:                rag.NewService(pool),
			Backoffice:         backofficeMod,
			Affiliate:          affiliateMod,
			DistributedLimiter: redisLim,
			CookieSecure:       cookieSecure,
			Logger:             logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if affiliateMod != nil {
		affiliateMod.StartAutoApprovalLoop(ctx, logger)
	}

	embeddedWorkers := !strings.EqualFold(strings.TrimSpace(envOr("PROVIO_EMBEDDED_WORKERS", "true")), "false")
	if embeddedWorkers && backofficeMod != nil {
		backofficeMod.StartRetentionScheduler(ctx, logger)
	}
	if !embeddedWorkers {
		logger.Info("embedded workers disabled (PROVIO_EMBEDDED_WORKERS=false); background jobs delegated to cmd/worker")
	}

	if embeddedWorkers && syncHubSvc != nil {
		syncHubSvc.StartWorker(ctx, 2)
		defer syncHubSvc.StopWorker()
		// Outbox relay -> SyncHub (same loop as cmd/worker; leader lock 884205).
		workers.StartOutboxRelay(ctx, pool, syncHubSvc, logger)
	}

	if embeddedWorkers && pool != nil && channelSvc != nil {
		orderStock := postgres.NewOrderStockStore(pool)
		go func() {
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			lastDeductionCheck := map[string]time.Time{}
			lastOrderPull := map[string]time.Time{}
			// orderPullInterval reads "Jadwal Tarik Pesanan" from Sync Settings (GLOBAL scope).
			// 0 means paused; defaults to 45s when settings are unavailable.
			orderPullInterval := func(c context.Context, mid string) time.Duration {
				if syncHubSvc == nil {
					return 45 * time.Second
				}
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
				// Channel order polling may take minutes; the stock step below gets its own deadline so a slow
				// channel never leaves orders without their stock state.
				syncCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
				defer cancel()
				// Distributed leader lock: prevent duplicate execution across multiple API replicas (RISK-02)
				withAdvisoryLock(syncCtx, pool, 884201, func() {
					rows, err := pool.Query(syncCtx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE'`)
					if err != nil {
						return
					}
					var merchantIDs []string
					for rows.Next() {
						var id string
						if rows.Scan(&id) == nil {
							merchantIDs = append(merchantIDs, id)
						}
					}
					rows.Close()
					for _, mid := range merchantIDs {
						interval := orderPullInterval(syncCtx, mid)
						if interval <= 0 || time.Since(lastOrderPull[mid]) < interval-2*time.Second {
							continue
						}
						lastOrderPull[mid] = time.Now()
						channelSvc.SyncConnectedOrdersRealtime(syncCtx, mid)
						// 1. Move every order line to the stock state its status needs:
						//    hold, commit on shipping, release on cancel, await returns
						//    (idempotent, see postgres.OrderStockStore).
						stockCtx, stockCancel := context.WithTimeout(ctx, time.Minute)
						res, err := orderStock.Apply(stockCtx, mid)
						stockCancel()
						if err != nil {
							logger.Warn("order stock update failed", "merchant_id", mid, "err", err)
							continue
						}
						logOrderStock(logger, mid, res)
						// 2. Push the updated PROVIO stock to channels per Sync Settings.
						if len(res.VariantIDs) > 0 && syncHubSvc != nil {
							syncHubSvc.TriggerAutoInventorySync(syncCtx, mid, res.VariantIDs, "ORDER_REALTIME")
						}
						// 3. F-12: warn when order lines stay without their stock state
						//    (checked every ~15 minutes).
						if time.Since(lastDeductionCheck[mid]) >= 15*time.Minute {
							lastDeductionCheck[mid] = time.Now()
							if rep, err := orderStock.DailyReport(syncCtx, mid, 2); err != nil {
								logger.Warn("order stock check failed", "merchant_id", mid, "err", err)
							} else if rep.StaleMissing > 0 {
								logger.Warn("order stock check: order lines not reflected in stock",
									"merchant_id", mid, "lines", rep.StaleMissing)
							}
						}
					}
				})
			}
			// Initial sync shortly after startup so new orders appear immediately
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
		}()
		logger.Info("realtime order syncer enabled", "interval", "per Sync Settings (default 45s)")
	}

	// Order status webhooks (F-07): queued by the Shopee push endpoint and
	// applied within seconds; polling above stays the fallback.
	if embeddedWorkers && pool != nil && channelSvc != nil {
		orderStock := postgres.NewOrderStockStore(pool)
		go func() {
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
					if res.Processed+res.Stale+res.Retried > 0 {
						logger.Info("order webhooks processed", "applied", res.Processed, "stale", res.Stale, "retry", res.Retried)
					}
					for _, mid := range res.Merchants {
						sres, err := orderStock.Apply(evCtx, mid)
						if err != nil {
							logger.Warn("order stock update failed", "merchant_id", mid, "err", err)
							continue
						}
						logOrderStock(logger, mid, sres)
						if len(sres.VariantIDs) > 0 && syncHubSvc != nil {
							syncHubSvc.TriggerAutoInventorySync(evCtx, mid, sres.VariantIDs, "ORDER_WEBHOOK")
						}
					}
				})
				cancel()
			}
		}()
		logger.Info("order webhook consumer enabled", "interval", "5s")
	}

	// PROViO Insight batch: refreshes the analytics warehouse (schema insight) from
	// Unified Order Management and the product master. Incremental every 2 minutes;
	// each merchant gets a full rebuild every 6 hours (see insight/batch.go).
	if embeddedWorkers && insightMod != nil {
		go func() {
			run := func() {
				batchCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
				defer cancel()
				insightMod.RunBatchAll(batchCtx, insight.BatchIncremental, logger)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
				run()
			}
			ticker := time.NewTicker(2 * time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					run()
				}
			}
		}()
		logger.Info("insight batch enabled", "interval", "2m", "full_every", "6h")
	}

	// Settings > Laporan Email: send the reports that are due, each minute.
	if embeddedWorkers && reportsMod != nil {
		go reportsMod.RunScheduler(ctx, func(lctx context.Context, fn func()) { withAdvisoryLock(lctx, pool, 884210, fn) })
		logger.Info("business report scheduler enabled", "interval", "1m")
	}

	// Ad Cost: Shopee Ads spend and performance from the Shopee Open API, every
	// hour (the last 14 days, as Shopee keeps attributing orders to past clicks;
	// a merchant's first sync backfills 90 days).
	if embeddedWorkers && pool != nil && insightMod != nil && channelSvc != nil {
		go func() {
			run := func() {
				adsCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
				defer cancel()
				withAdvisoryLock(adsCtx, pool, 884204, func() { insightMod.RunAdsSyncAll(adsCtx, logger) })
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(20 * time.Second):
				run()
			}
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					run()
				}
			}
		}()
		logger.Info("shopee ads sync enabled", "interval", "1h")
	}

	if embeddedWorkers && pool != nil && syncHubSvc != nil {
		go func() {
			ticker := time.NewTicker(1 * time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					schedCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
					withAdvisoryLock(schedCtx, pool, 884202, func() {
						// 1. Release expired ACTIVE reservations to prevent underselling (RISK-06, F-04)
						releaseExpiredReservations(schedCtx, stockSvc, syncHubSvc, logger)
						// 2. Run scheduled inventory sync per Sync Settings
						rows, err := pool.Query(schedCtx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE'`)
						if err == nil {
							var mids []string
							for rows.Next() {
								var id string
								if rows.Scan(&id) == nil {
									mids = append(mids, id)
								}
							}
							rows.Close()
							for _, mid := range mids {
								syncHubSvc.RunScheduledSyncTick(schedCtx, mid)
							}
						}
					})
					cancel()
				}
			}
		}()
		logger.Info("scheduled inventory syncer enabled", "tick", "1m")
	}

	go func() {
		logger.Info("api listening", "addr", addr, "cookie_secure", cookieSecure)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "err", err)
		os.Exit(1)
	}
	if pool != nil {
		pool.Close()
	}
}

type identityRepositories struct {
	users       repositories.UserRepository
	memberships repositories.MembershipRepository
	sessions    repositories.SessionRepository
}

func memoryRepos() identityRepositories {
	m := memory.NewStore()
	return identityRepositories{m, m, m}
}

// connectDatabase returns a pool when PROVIO_DATABASE_URL is set, otherwise nil.
func connectDatabase(logger *slog.Logger) *pgxpool.Pool {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		logger.Error("database connection failed", "err", err)
		os.Exit(1)
	}
	return pool
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loopaSource returns the Loopa inventory reader when LOOPA_BASE_URL and
// LOOPA_INTERNAL_KEY are set. Without it, snapshot refresh is unavailable.
func loopaSource(logger *slog.Logger) *loopa.Client {
	base, key := os.Getenv("LOOPA_BASE_URL"), os.Getenv("LOOPA_INTERNAL_KEY")
	if base == "" || key == "" {
		logger.Warn("LOOPA_BASE_URL or LOOPA_INTERNAL_KEY not set; Loopa snapshot refresh disabled")
		return nil
	}
	c, err := loopa.NewClient(base, key, nil)
	if err != nil {
		logger.Error("loopa client", "err", err)
		os.Exit(1)
	}
	return c
}

// googleLogin enables "Sign in with Google" when GOOGLE_CLIENT_ID,
// GOOGLE_CLIENT_SECRET and GOOGLE_REDIRECT_URL are set. GOOGLE_ALLOWED_DOMAINS
// (comma-separated) optionally restricts sign-in to Google Workspace domains.
func googleLogin(logger *slog.Logger, pool *pgxpool.Pool, sessions *appidentity.Service) *appidentity.GoogleLogin {
	id, secret, redirect := os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"), os.Getenv("GOOGLE_REDIRECT_URL")
	if id == "" || secret == "" || redirect == "" {
		logger.Info("Google sign-in disabled (GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET, GOOGLE_REDIRECT_URL not set)")
		return nil
	}
	var domains []string
	for _, d := range strings.Split(os.Getenv("GOOGLE_ALLOWED_DOMAINS"), ",") {
		if d = strings.TrimSpace(d); d != "" {
			domains = append(domains, d)
		}
	}
	client, err := google.New(google.Config{ClientID: id, ClientSecret: secret, RedirectURL: redirect, AllowedDomains: domains})
	if err != nil {
		logger.Error("google client", "err", err)
		os.Exit(1)
	}
	store := postgres.NewOAuthStore(pool)
	logger.Info("Google sign-in enabled", "redirect_url", redirect, "allowed_domains", domains)
	return appidentity.NewGoogleLogin(google.Provider{Client: client}, store, store, postgres.NewIdentityStore(pool), sessions)
}

func buildChannelIntegration(logger *slog.Logger, pool *pgxpool.Pool) (*channelintegration.Service, *postgres.CredentialStore) {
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
	} else {
		logger.Warn("PROVIO_CREDENTIAL_ACTIVE_KEY or PROVIO_CREDENTIAL_KEYS not set; encrypted token storage disabled")
	}

	shopeeCfg := shopee.LoadConfigFromEnv()
	var provider channelintegration.ShopeeProvider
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
		provider = channelintegration.LiveShopeeProvider{Client: client, Signer: signer}
		logger.Info("Shopee Open Platform integration configured",
			"partner_id", shopeeCfg.PartnerID,
			"env", shopeeCfg.Environment,
			"base_url", shopeeCfg.ActiveBaseURL(),
			"callback_url", shopeeCfg.CallbackURL)
	} else if shopeeCfg.Disabled {
		logger.Info("Shopee Open Platform integration disabled by environment (SHOPEE_ENABLED=false)")
	} else {
		logger.Info("Shopee Open Platform partner credentials not yet set; configuration inspectable, OAuth awaits SHOPEE_PARTNER_ID & SHOPEE_PARTNER_KEY")
	}

	loopaCfg := loopa.LoadPartnerConfigFromEnv()
	repo := postgres.NewShopeeIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	return channelintegration.NewService(shopeeCfg, repo, provider, logger).WithLoopaSupport(loopaCfg, repo, nil).WithTikTokSupport(repo).WithShopifySupport(repo), credStore
}

// ensureInventorySyncHardening applies idempotent P0/P1 database hardening indexes (migration 0021).
func ensureInventorySyncHardening(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	stmts := []string{
		`ALTER TABLE sync_jobs ADD COLUMN IF NOT EXISTS locked_by text, ADD COLUMN IF NOT EXISTS locked_until timestamptz`,
		`ALTER TABLE sync_settings ADD COLUMN IF NOT EXISTS order_pull_interval_seconds integer NOT NULL DEFAULT 45`,
		`CREATE INDEX IF NOT EXISTS sync_jobs_stale_processing_idx ON sync_jobs (status, locked_until) WHERE status = 'PROCESSING'`,
		`CREATE INDEX IF NOT EXISTS inventory_reservations_active_exp_idx ON inventory_reservations (status, expires_at) WHERE status = 'ACTIVE' AND expires_at IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS orders_merchant_order_date_idx ON orders (merchant_id, order_date DESC)`,
		`CREATE INDEX IF NOT EXISTS order_items_order_id_created_idx ON order_items (order_id, created_at ASC)`,
		`CREATE INDEX IF NOT EXISTS marketplace_fee_details_order_id_idx ON marketplace_fee_details (order_id)`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			logger.Warn("inventory sync hardening DDL skipped", "err", err)
		}
	}
}

// releaseExpiredReservations expires PENDING reservations past expires_at
// through the reservation engine (RESERVATION_RELEASE, F-04) and pushes the
// freed stock to the channels.
func releaseExpiredReservations(ctx context.Context, stockSvc *stockapp.Service, syncHubSvc *synchub.Service, logger *slog.Logger) {
	expired, err := stockSvc.ExpireDueReservations(ctx, 200)
	if err != nil {
		logger.Warn("release expired reservations failed", "err", err)
	}
	if len(expired) == 0 {
		return
	}
	logger.Info("released expired inventory reservations", "reservations", len(expired))
	byMerchant := map[string][]string{}
	for _, r := range expired {
		byMerchant[r.MerchantID] = append(byMerchant[r.MerchantID], r.VariantID)
	}
	for mid, variants := range byMerchant {
		syncHubSvc.TriggerAutoInventorySync(ctx, mid, variants, "RESERVATION_EXPIRED")
	}
}

// logOrderStock logs a pass of the order stock lifecycle when it did something.
func logOrderStock(logger *slog.Logger, merchantID string, res postgres.OrderStockResult) {
	if !res.Changed() && res.ReturnsOpened == 0 {
		return
	}
	logger.Info("order stock updated", "merchant_id", merchantID,
		"reserved", res.Reserved, "committed", res.Committed, "released", res.Released,
		"restocked", res.Restocked, "returns_opened", res.ReturnsOpened, "no_balance", res.NoBalance)
}

// withAdvisoryLock runs fn only when this process gets the session advisory
// lock key, holding one dedicated connection so the unlock reaches the session
// that took the lock (a pooled unlock may land on another connection and leave
// the lock held, silently stopping the loop on other instances).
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

// ensureOrderFulfillmentFields applies migration 0026 (idempotent): fulfilment and
// settlement columns the Shopee order sync fills for PROViO Insight.
func ensureOrderFulfillmentFields(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	stmts := []string{
		`ALTER TABLE orders
		    ADD COLUMN IF NOT EXISTS ship_by_at timestamptz,
		    ADD COLUMN IF NOT EXISTS shipped_at timestamptz,
		    ADD COLUMN IF NOT EXISTS cancelled_at timestamptz,
		    ADD COLUMN IF NOT EXISTS status_updated_at timestamptz,
		    ADD COLUMN IF NOT EXISTS shipping_carrier varchar(120),
		    ADD COLUMN IF NOT EXISTS cancel_reason varchar(300),
		    ADD COLUMN IF NOT EXISTS cancelled_by varchar(40),
		    ADD COLUMN IF NOT EXISTS days_to_ship integer,
		    ADD COLUMN IF NOT EXISTS estimated_shipping_fee numeric(18,2),
		    ADD COLUMN IF NOT EXISTS actual_shipping_fee numeric(18,2),
		    ADD COLUMN IF NOT EXISTS weight_grams integer,
		    ADD COLUMN IF NOT EXISTS payment_method varchar(80),
		    ADD COLUMN IF NOT EXISTS buyer_username varchar(140)`,
		`ALTER TABLE order_items ADD COLUMN IF NOT EXISTS weight_grams integer`,
		`ALTER TABLE marketplace_fee_details
		    ADD COLUMN IF NOT EXISTS voucher_from_seller numeric(18,2),
		    ADD COLUMN IF NOT EXISTS voucher_from_shopee numeric(18,2),
		    ADD COLUMN IF NOT EXISTS coins numeric(18,2),
		    ADD COLUMN IF NOT EXISTS buyer_paid_shipping_fee numeric(18,2),
		    ADD COLUMN IF NOT EXISTS reverse_shipping_fee numeric(18,2)`,
		`CREATE INDEX IF NOT EXISTS orders_merchant_updated_idx ON orders (merchant_id, updated_at)`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			logger.Error("order fulfilment DDL failed", "err", err)
		}
	}
}
