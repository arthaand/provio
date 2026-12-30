package workers

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/domain/catalog"
	"PROVIO/api/internal/domain/costing"
	"PROVIO/api/internal/domain/order"
	"PROVIO/api/internal/domain/settlement"
	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/infrastructure/messaging"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/insight"
)

const lockDomainEventRelay int64 = 884207

// domainEventTypes are the facts the read models follow (migrations 0086, 0088).
var domainEventTypes = []string{
	settlement.EventSettlementReceived, costing.EventCostChanged,
	order.EventOrderChanged, catalog.EventProductChanged, costing.EventPurchaseCostChanged,
}

// dropsFinanceCaches are the events that change money already shown by
// Finance: payouts and cost bases. Order and catalog edits are not among
// them; the overview's 5-minute cache would otherwise never hold for a
// merchant with steady order traffic.
var dropsFinanceCaches = map[string]bool{
	settlement.EventSettlementReceived: true,
	costing.EventCostChanged:           true,
	costing.EventPurchaseCostChanged:   true,
}

// FinanceCacheReactor drops a merchant's cached finance overviews when a
// payout or a cost basis changes, so Finance shows it at once instead of
// after the cache expires.
type FinanceCacheReactor struct{ finance *finance.Module }

func NewFinanceCacheReactor(m *finance.Module) *FinanceCacheReactor {
	return &FinanceCacheReactor{finance: m}
}

func (r *FinanceCacheReactor) Handle(ctx context.Context, e syncdomain.Event) error {
	if r == nil || r.finance == nil || e.MerchantID == "" || !dropsFinanceCaches[e.Type] {
		return nil
	}
	finance.InvalidateCaches(ctx, r.finance, e.MerchantID)
	return nil
}

// StartDomainEventRelay delivers the read-model events (SettlementReceived,
// CostChanged, OrderChanged, ProductChanged, PurchaseCostChanged) to the
// Insight and Finance consumers, each once per event (inbox). Like the order
// stream it always runs: it touches only PROViO's own read models.
func StartDomainEventRelay(ctx context.Context, pool *pgxpool.Pool, insightMod *insight.Module, financeMod *finance.Module, logger *slog.Logger) {
	if pool == nil || (insightMod == nil && financeMod == nil) {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	inbox := postgres.NewInboxStore(pool)
	var handlers []func(context.Context, syncdomain.Event) error
	if insightMod != nil {
		handlers = append(handlers, syncapp.Once(syncapp.ConsumerInsightRefresh, inbox, NewInsightRefreshReactor(insightMod, logger).Handle))
	}
	if financeMod != nil {
		handlers = append(handlers, syncapp.Once(syncapp.ConsumerFinanceCache, inbox, NewFinanceCacheReactor(financeMod).Handle))
	}
	store := postgres.NewSyncStore(pool).WithEventTypes(domainEventTypes...)
	relay := syncapp.NewRelay(store, messaging.Dispatcher{Logger: logger, Handlers: handlers}, logger)
	go every(ctx, 3*time.Second, 5*time.Second, func() {
		rctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		WithAdvisoryLock(rctx, pool, lockDomainEventRelay, func() {
			for i := 0; i < 10; i++ { // drain bursts quickly
				n, err := relay.RunOnce(rctx, 200)
				if err != nil {
					logger.Warn("domain event relay failed", "err", err)
					return
				}
				if n < 200 {
					return
				}
			}
		})
	})
	logger.Info("domain event relay started (SettlementReceived, CostChanged, OrderChanged, ProductChanged, PurchaseCostChanged -> insight, finance)")
}
