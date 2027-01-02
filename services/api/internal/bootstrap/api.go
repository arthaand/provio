package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/approval"
	catalogapp "PROVIO/api/internal/application/catalog"
	"PROVIO/api/internal/application/hpp"
	appidentity "PROVIO/api/internal/application/identity"
	inventoryapp "PROVIO/api/internal/application/inventory"
	"PROVIO/api/internal/application/orderreturns"
	purchasingapp "PROVIO/api/internal/application/purchasing"
	reconapp "PROVIO/api/internal/application/reconciliation"
	"PROVIO/api/internal/application/stockadjustment"
	"PROVIO/api/internal/application/stockopname"
	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/infrastructure/aiproviders"
	"PROVIO/api/internal/infrastructure/memory"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/google"
	"PROVIO/api/internal/infrastructure/providers/loopa"
	httpapi "PROVIO/api/internal/interfaces/http"
	"PROVIO/api/internal/ports/repositories"
	"PROVIO/api/internal/rag"
)

// APIDeps assembles the HTTP API's dependencies. Without a database (pool
// and mods nil) identity runs on in-memory stores and the business routes are
// off, as the router expects.
func APIDeps(pool *pgxpool.Pool, mods *Modules, cookieSecure bool, logger *slog.Logger) (httpapi.Deps, error) {
	identity, err := identityService(pool, mods, logger)
	if err != nil {
		return httpapi.Deps{}, err
	}
	d := httpapi.Deps{
		Identity:            identity,
		EnableLoginSecurity: true,
		CookieSecure:        cookieSecure,
		Logger:              logger,
		RAG:                 rag.NewService(pool).WithEmbedder(aiproviders.OpenAIEmbedderFromEnv()),
		ChatModel:           aiproviders.GeminiFromEnv(),
	}
	if pool == nil || mods == nil {
		logger.Warn("PROVIO_DATABASE_URL not set; using in-memory stores (no users, login disabled, business routes disabled)")
		return d, nil
	}

	catalogStore := postgres.NewCatalogStore(pool)
	inventoryStore := postgres.NewInventoryStore(pool)
	d.Mappings = catalogapp.NewMappingService(catalogStore)
	d.Inventory = inventoryapp.NewService(inventoryStore)
	src, err := loopaSource(logger)
	if err != nil {
		return httpapi.Deps{}, err
	}
	if src != nil {
		d.Inventory.WithSource(inventoryapp.SourceDeps{Source: src, Refs: catalogStore, Writer: inventoryStore})
	}
	// The API only queues sync jobs; the background jobs push them.
	d.Sync = syncapp.NewService(postgres.NewSyncStore(pool), nil, syncapp.Options{Logger: logger})
	d.Recon = reconapp.NewService(postgres.NewReconciliationStore(pool), d.Inventory, d.Sync)
	d.Audit = postgres.NewAuditStore(pool)
	d.Overview = postgres.NewOverviewStore(pool)
	d.Stock = mods.Stock
	d.Purchasing = purchasingapp.NewService(postgres.NewPurchasingStore(pool))
	d.OrderStock = postgres.NewOrderStockStore(pool)
	d.Returns = orderreturns.NewService(postgres.NewOrderReturnStore(pool))
	d.StockOpname = stockopname.NewService(postgres.NewStockOpnameStore(pool))
	d.StockAdjustment = stockadjustment.NewService(postgres.NewStockAdjustmentStore(pool))
	d.HPP = hpp.NewService(postgres.NewCostStore(pool))
	// Settings > Approval: stock opname, stock adjustment and reconciliation
	// follow it (the purchase order store reads it in its own transaction).
	d.Approvals = approval.NewService(postgres.NewApprovalSettingsStore(pool))
	d.StockOpname.SetApprovals(d.Approvals)
	d.StockAdjustment.SetApprovals(d.Approvals)
	d.Recon.SetApprovals(d.Approvals)

	if d.Google, err = googleLogin(logger, pool, identity); err != nil {
		return httpapi.Deps{}, err
	}
	d.ChannelIntegration = mods.Channels.Service
	d.CategoryMappings = catalogapp.NewCategoryMappingService(postgres.NewCategoryMappingStore(pool), mods.Channels.Service)
	d.SellingPrices = catalogapp.NewSellingPriceService(postgres.NewSellingPriceStore(pool))
	d.SyncHub = mods.SyncHub
	d.Insight, d.Growth, d.Finance, d.Commerce, d.Demand = mods.Insight, mods.Growth, mods.Finance, mods.Commerce, mods.Demand
	d.Notifications, d.Push, d.Reports = mods.Notifications, mods.Push, mods.Reports
	d.Backoffice, d.Affiliate = mods.Backoffice, mods.Affiliate
	if mods.SupportChat != nil {
		// Load the chat moderation dictionary now and refresh it every minute for this process.
		mods.SupportChat.Start(context.Background())
		d.SupportChat = mods.SupportChat
	}
	if mods.Redis != nil {
		d.DistributedLimiter = mods.Redis
	}
	logger.Info("stores: postgresql", "synchub_channels", []string{"SHOPEE", "LOOPA", "TIKTOK", "TOKOPEDIA", "SHOPIFY"})
	return d, nil
}

// identityService builds sign-in, sessions and member management.
func identityService(pool *pgxpool.Pool, mods *Modules, logger *slog.Logger) (*appidentity.Service, error) {
	var users repositories.UserRepository
	var memberships repositories.MembershipRepository
	var sessions repositories.SessionRepository
	var deviceOTP repositories.DeviceOTPRepository
	if pool == nil {
		mem := memory.NewStore()
		users, memberships, sessions, deviceOTP = mem, mem, mem, memory.NewDeviceOTPStore()
	} else {
		pg := postgres.NewIdentityStore(pool)
		users, memberships, sessions = pg, pg, pg
		deviceOTP = postgres.NewDeviceOTPStore(pool)
	}
	svc, err := appidentity.NewService(users, memberships, sessions, appidentity.Config{SessionTTL: 12 * time.Hour})
	if err != nil {
		return nil, err
	}
	allowedOwners := envOr("PROVIO_ALLOWED_OWNER_EMAILS", postgres.PrimaryOwnerEmail)
	if invRepo, ok := memberships.(repositories.InviteAccessRepository); ok {
		svc.WithInviteOnlyAccess(invRepo, allowedOwners)
		logger.Info("invite-only login guard active", "allowed_owners", allowedOwners)
	}
	if mods == nil {
		return svc, nil
	}
	svc.WithPlanEntitlements(mods.Backoffice)
	initCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if enabled, err := mods.Backoffice.InviteOnlyLoginEnabled(initCtx); err == nil {
		svc.SetInviteOnlyEnabled(enabled)
		logger.Info("invite-only login policy loaded from backoffice settings", "enabled", enabled)
	}
	cancel()
	if m := mods.Mailer; m != nil {
		svc.WithInvitations(m, mods.PublicWebURL)
		if resetRepo, ok := users.(repositories.PasswordResetRepository); ok {
			svc.WithPasswordReset(resetRepo, m, mods.PublicWebURL)
		}
		svc.WithDeviceOTP(deviceOTP, m)
		logger.Info("member e-mail (device OTP, password reset, invitations) enabled", "smtp_from", m.FromAddress(), "web_url", mods.PublicWebURL)
	}
	return svc, nil
}

// loopaSource returns the Loopa inventory reader when LOOPA_BASE_URL and
// LOOPA_INTERNAL_KEY are set. Without it, snapshot refresh is unavailable.
// A misconfigured client is an error: startup stops.
func loopaSource(logger *slog.Logger) (*loopa.Client, error) {
	base, key := os.Getenv("LOOPA_BASE_URL"), os.Getenv("LOOPA_INTERNAL_KEY")
	if base == "" || key == "" {
		logger.Warn("LOOPA_BASE_URL or LOOPA_INTERNAL_KEY not set; Loopa snapshot refresh disabled")
		return nil, nil
	}
	c, err := loopa.NewClient(base, key, nil)
	if err != nil {
		return nil, fmt.Errorf("loopa client: %w", err)
	}
	return c, nil
}

// googleLogin enables "Sign in with Google" when GOOGLE_CLIENT_ID,
// GOOGLE_CLIENT_SECRET and GOOGLE_REDIRECT_URL are set. GOOGLE_ALLOWED_DOMAINS
// (comma-separated) optionally restricts sign-in to Google Workspace domains.
// A misconfigured client is an error: startup stops.
func googleLogin(logger *slog.Logger, pool *pgxpool.Pool, sessions *appidentity.Service) (*appidentity.GoogleLogin, error) {
	id, secret, redirect := os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"), os.Getenv("GOOGLE_REDIRECT_URL")
	if id == "" || secret == "" || redirect == "" {
		logger.Info("Google sign-in disabled (GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET, GOOGLE_REDIRECT_URL not set)")
		return nil, nil
	}
	var domains []string
	for _, d := range strings.Split(os.Getenv("GOOGLE_ALLOWED_DOMAINS"), ",") {
		if d = strings.TrimSpace(d); d != "" {
			domains = append(domains, d)
		}
	}
	client, err := google.New(google.Config{ClientID: id, ClientSecret: secret, RedirectURL: redirect, AllowedDomains: domains})
	if err != nil {
		return nil, fmt.Errorf("google client: %w", err)
	}
	store := postgres.NewOAuthStore(pool)
	logger.Info("Google sign-in enabled", "redirect_url", redirect, "allowed_domains", domains)
	return appidentity.NewGoogleLogin(google.Provider{Client: client}, store, store, postgres.NewIdentityStore(pool), sessions), nil
}
