// Package insight is PROViO Insight: the PROViO analytics suite (SalesPro,
// OpsCore, AdEngine, ProfitOS, RiskGuard) moved into PROVIO. Its data lives
// in the "insight" database schema and is always scoped to one merchant.
package insight

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/insight/config"
	"PROVIO/api/internal/insight/repository"
	"PROVIO/api/internal/insight/service"
)

//go:embed schema.sql
var schemaSQL string

// Module bundles the PROViO Insight services.
type Module struct {
	Dashboard  *service.DashboardService
	SalesPro   *service.SalesProService
	OpsCore    *service.OpsCoreService
	RiskGuard  *service.RiskGuardService
	ProfitOS   *service.ProfitOSService
	ProfitRepo *repository.ProfitOSRepository
	Costs      *service.CostsService
	Cache      *Cache

	pool       *pgxpool.Pool
	adsFetcher ShopeeAdsFetcher
	// enabled is the marketplace integration switch (injected; nil = enabled).
	enabled func() bool
}

// WithIntegrationSwitch injects the marketplace integration switch: while it
// reports false, the ads sync does not call the marketplace.
func (m *Module) WithIntegrationSwitch(enabled func() bool) *Module {
	m.enabled = enabled
	return m
}

func (m *Module) integrationEnabled() bool { return m.enabled == nil || m.enabled() }

// New wires the PROViO Insight services on the PROVIO database pool.
func New(pool *pgxpool.Pool) *Module {
	cfg := config.Default()
	tenantDB := repository.NewTenantDB(pool)
	profitRepo := repository.NewProfitOSRepository(tenantDB, cfg)
	return &Module{
		Dashboard:  service.NewDashboardService(repository.NewDashboardRepository(tenantDB, cfg)),
		SalesPro:   service.NewSalesProService(repository.NewSalesProRepository(tenantDB, cfg)),
		OpsCore:    service.NewOpsCoreService(repository.NewOpsCoreRepository(tenantDB, cfg)),
		RiskGuard:  service.NewRiskGuardService(repository.NewRiskGuardRepository(tenantDB)),
		ProfitOS:   service.NewProfitOSService(profitRepo),
		ProfitRepo: profitRepo,
		Costs:      service.NewCostsService(repository.NewCostsRepository(pool)),
		Cache:      NewCache(cfg.CacheTTL),
		pool:       pool,
	}
}

// EnsureSchema creates the "insight" schema and its tables when missing
// (migration 0023). Every statement is idempotent.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		return fmt.Errorf("insight schema: %w", err)
	}
	return nil
}

// WithMerchant scopes the analytics queries run with ctx to one merchant.
func WithMerchant(ctx context.Context, merchantID string) context.Context {
	return repository.WithMerchant(ctx, merchantID)
}

// WithDateRange limits the analytics queries run with ctx to orders created
// between from and to (YYYY-MM-DD, inclusive; either may be empty).
func WithDateRange(ctx context.Context, from, to string) (context.Context, bool) {
	return repository.WithDateRange(ctx, from, to)
}

// WithActiveOrders makes the analytics read every paid order that is not
// cancelled or returned instead of only completed ones.
func WithActiveOrders(ctx context.Context) context.Context {
	return repository.WithActiveOrders(ctx)
}

// WithStore limits the analytics queries run with ctx to one Seller Store
// ("" = all stores). It returns false for an invalid store ID.
func WithStore(ctx context.Context, storeID string) (context.Context, bool) {
	return repository.WithStore(ctx, storeID)
}

// WithAllowedStores restricts consolidated analytics queries to an allowlist of
// Seller Store UUIDs for SELECTED_STORES members.
func WithAllowedStores(ctx context.Context, storeIDs []string) (context.Context, bool) {
	return repository.WithAllowedStores(ctx, storeIDs)
}

// StoreFrom returns the store set by WithStore.
func StoreFrom(ctx context.Context) string {
	return repository.StoreFrom(ctx)
}

// StoreScopeCacheKey returns the cache key discriminator for the store scope in ctx.
func StoreScopeCacheKey(ctx context.Context) string {
	return repository.StoreScopeCacheKey(ctx)
}

// ResolveStoreID resolves either a Seller Store UUID or store_code into its UUID.
func (m *Module) ResolveStoreID(ctx context.Context, merchantID, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || m == nil || m.pool == nil {
		return trimmed
	}
	if _, ok := repository.WithStore(ctx, trimmed); ok {
		return trimmed
	}
	var resolved string
	_ = m.pool.QueryRow(ctx, `
		SELECT id::text FROM commerce.seller_stores
		WHERE seller_id = $1 AND UPPER(store_code) = UPPER($2)
		LIMIT 1`, merchantID, trimmed).Scan(&resolved)
	if resolved != "" {
		return resolved
	}
	return trimmed
}

// MerchantFrom returns the merchant set by WithMerchant.
func MerchantFrom(ctx context.Context) string {
	return repository.MerchantFrom(ctx)
}
