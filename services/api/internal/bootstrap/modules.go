package bootstrap

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/affiliate"
	stockapp "PROVIO/api/internal/application/stock"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/demand"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/mailer"
	"PROVIO/api/internal/infrastructure/paymentadapters"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
	"PROVIO/api/internal/infrastructure/providers/midtrans"
	"PROVIO/api/internal/infrastructure/redislimiter"
	"PROVIO/api/internal/infrastructure/webpush"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/notifications"
	"PROVIO/api/internal/pushnotify"
	"PROVIO/api/internal/reports"
)

// Modules are the long-lived business modules and services both binaries
// build. Building them in one place keeps cmd/api and cmd/worker from
// configuring the same module differently (architecture review R7).
type Modules struct {
	Pool         *pgxpool.Pool
	Logger       *slog.Logger
	Redis        *redislimiter.Limiter // nil: per-process limits
	Mailer       *mailer.Mailer        // nil: no e-mail
	PublicWebURL string

	Channels      Channels
	SyncHub       *synchub.Service
	Stock         *stockapp.Service
	Insight       *insight.Module
	Growth        *growth.Module
	Demand        *demand.Module
	Finance       *finance.Module
	Commerce      *commerce.Module
	Reports       *reports.Module
	Push          *pushnotify.Module
	Notifications *notifications.Module
	Backoffice    *backoffice.Module
	SupportChat   *backoffice.SupportChat
	Affiliate     *affiliate.Module
}

// BuildModules builds every module on pool. redis may be nil.
func BuildModules(pool *pgxpool.Pool, redis *redislimiter.Limiter, logger *slog.Logger) (*Modules, error) {
	m := &Modules{Pool: pool, Logger: logger, Redis: redis, Mailer: mailer.NewFromEnv()}
	m.PublicWebURL = strings.TrimRight(envOr("PROVIO_PUBLIC_WEB_URL", "http://localhost:5000"), "/")
	if m.Mailer == nil {
		logger.Warn("SMTP_USERNAME/SMTP_PASSWORD not set; e-mail (reports, OTP, password reset, invitations) disabled")
	}

	channels, err := ChannelIntegration(pool, logger)
	if err != nil {
		return nil, err
	}
	m.Channels = channels
	m.SyncHub = SyncHub(pool, channels, logger)
	if redis != nil {
		m.SyncHub.SetDistributedLimiter(redis)
	}
	stockStore := postgres.NewStockStore(pool)
	m.Stock = stockapp.NewService(stockStore, stockStore)

	m.Insight = insight.New(pool).WithIntegrationSwitch(marketplaceguard.Enabled)
	if channels.Service != nil {
		m.Insight.SetAdsFetcher(channels.Service)
	}
	m.Growth = growth.New(pool, channels.Service, func(merchantID, reason string) {
		m.Insight.RefreshSoon(merchantID, reason, logger)
	}).WithIntegrationSwitch(marketplaceguard.Enabled)
	m.Demand = demand.New(pool).WithInventory(postgres.NewInventoryDirectory(pool))
	m.Finance = finance.New(pool)
	if redis != nil {
		m.Finance.SetCache(redis)
	}
	m.Commerce = commerce.New(pool).WithInventory(postgres.NewInventoryDirectory(pool))
	m.Reports = reports.New(pool, m.Insight, m.Commerce, m.Finance, postgres.NewCostStore(pool), m.PublicWebURL, logger)
	m.Push = pushnotify.New(pool, m.Finance, logger).WithSender(webpush.New(nil))
	m.Notifications = notifications.New(pool)

	m.Backoffice = backoffice.New(pool)
	// Reports carry only the content of modules in the merchant's plan.
	m.Reports.SetPlanModules(m.Backoffice.PlanModules)
	// Business Performance Summary e-mails are an Enterprise feature.
	m.Reports.SetPlanGate(func(ctx context.Context, merchantID string) bool {
		return backoffice.NewPlanGuard(m.Backoffice).OnPlan(ctx, merchantID, backoffice.BusinessReportPlans...)
	})
	// Scheduled Growth work (product boost) runs only for plans with Growth.
	m.Growth.PlanAllows = backoffice.NewPlanGuard(m.Backoffice).HasModule
	if pool != nil {
		m.SupportChat = backoffice.NewSupportChat(pool)
	}
	if cfg, ok := midtrans.ConfigFromEnv(); ok {
		m.Backoffice.WithPaymentGateway(paymentadapters.NewMidtrans(midtrans.New(cfg)), m.PublicWebURL+"/billing")
		logger.Info("midtrans checkout enabled", "production", cfg.IsProduction)
		if msg := cfg.ModeMismatch(); msg != "" {
			logger.Warn("midtrans key/mode mismatch: " + msg)
		}
	} else {
		logger.Warn("MIDTRANS_SERVER_KEY / MIDTRANS_CLIENT_KEY not set; online plan checkout disabled")
	}

	m.Affiliate = affiliate.New(pool)
	if v := fieldVault(logger); v != nil {
		m.Affiliate.WithVault(v)
	}
	m.Affiliate.WithPaymentVerifier(func(ctx context.Context, invoiceNo string) (string, error) {
		return m.Backoffice.RefreshPayment(ctx, "", invoiceNo)
	})

	if m.Mailer != nil {
		m.Reports.SetMailer(m.Mailer)
		m.Backoffice.SetPasswordResetMailer(m.Mailer, m.PublicWebURL)
		m.Affiliate.SetPasswordResetMailer(m.Mailer, m.PublicWebURL)
	}
	return m, nil
}

// fieldVault is the AES-256-GCM vault for affiliate bank fields, or nil.
func fieldVault(logger *slog.Logger) *crypto.Vault {
	activeKey, rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY")), strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if activeKey == "" || rawKeys == "" {
		logger.Warn("PROVIO_CREDENTIAL_ACTIVE_KEY or PROVIO_CREDENTIAL_KEYS not set; affiliate bank encryption disabled")
		return nil
	}
	keys, err := crypto.ParseKeys(rawKeys)
	if err != nil {
		logger.Warn("affiliate bank encryption keys parse failed", "err", err)
		return nil
	}
	v, err := crypto.NewVault(activeKey, keys)
	if err != nil {
		logger.Warn("affiliate bank encryption vault init failed", "err", err)
		return nil
	}
	logger.Info("affiliate bank field encryption enabled (AES-256-GCM)")
	return v
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
