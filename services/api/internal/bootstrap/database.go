package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/infrastructure/persistence/migrate"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

// PrepareDatabase runs what every process does before it serves: the
// numbered migrations (they own the whole schema; a failure must stop
// startup so a deploy rolls back instead of running new code on an old
// schema), the monthly ledger partitions, marketplace reference data, the
// data repairs and the PII retention scrub. Only partitions change the schema
// at runtime (ADR-0002 rule 5).
func PrepareDatabase(ctx context.Context, pool *pgxpool.Pool, dsn string, logger *slog.Logger) error {
	if err := migrate.ApplyOnStartup(ctx, dsn, logger); err != nil {
		return fmt.Errorf("database migrations: %w", err)
	}
	if !marketplaceguard.Enabled() {
		logger.Warn("marketplace integration DISABLED: no stock/price pushes, product edits, order pulls or OAuth calls to Shopee, TikTok Shop, Tokopedia, Shopify or Loopa", "state", marketplaceguard.Describe())
	}
	if parts, err := postgres.EnsureInventoryLedgerPartitions(ctx, pool); err != nil {
		logger.Error("inventory_ledger monthly partitioning failed", "err", err)
	} else {
		logger.Info("inventory_ledger monthly partitions ready", "partitions", parts)
	}
	if err := postgres.EnsureOmnichannelProvidersSchema(ctx, pool); err != nil {
		logger.Error("marketplace reference data not applied", "err", err)
	}
	if err := postgres.RepairData(ctx, pool); err != nil {
		logger.Error("startup data repairs failed", "err", err)
	}
	retDays := postgres.ConfiguredPIIRetentionDays()
	if _, err := postgres.ScrubExpiredOrderPII(ctx, pool, retDays); err != nil {
		logger.Warn("initial orders PII retention scrub skipped", "err", err)
	} else {
		logger.Info("orders PII retention policy active", "retention_days", retDays)
	}
	return nil
}
