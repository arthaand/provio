package workers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/domain/catalog"
	"PROVIO/api/internal/domain/costing"
	"PROVIO/api/internal/domain/order"
	"PROVIO/api/internal/domain/settlement"
	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/infrastructure/messaging"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/insight"
)

const lockOrderEventRelay int64 = 884206

// orderStockApplier is the part of the order stock lifecycle the reactor uses.
type orderStockApplier interface {
	Apply(ctx context.Context, merchantID string) (postgres.OrderStockResult, error)
}

// oversellChecker reports oversold variants (optional on the applier).
type oversellChecker interface {
	OversoldVariants(ctx context.Context, merchantID string, variantIDs []string) ([]postgres.OversoldVariant, error)
}

// OrderStockReactor consumes OrderStatusChanged events (omnichannel backbone):
// an order from any source (marketplace poll or webhook, POS, manual import)
// moves its lines to the stock state its status needs, and the changed
// variants are pushed to every other channel.
//
// One Apply covers every change committed before it started, so events that
// occurred before the merchant's last Apply started are acknowledged without
// running it again (a burst of events costs one pass).
type OrderStockReactor struct {
	stock  orderStockApplier
	hub    *synchub.Service
	logger *slog.Logger
	passes *coalescer
	now    func() time.Time
}

func NewOrderStockReactor(stock orderStockApplier, hub *synchub.Service, logger *slog.Logger) *OrderStockReactor {
	if logger == nil {
		logger = slog.Default()
	}
	return &OrderStockReactor{stock: stock, hub: hub, logger: logger, passes: newCoalescer(), now: time.Now}
}

// coalescer remembers when each merchant's last pass started. A pass covers
// every change committed before it started, so older events need no new pass.
// Events are compared by SeenAfter (when the relay claimed them, after their
// commit), not by OccurredAt: a transaction's start comes before its commit,
// and a pass started in between does not see the change.
type coalescer struct {
	mu        sync.Mutex
	lastStart map[string]time.Time
}

func newCoalescer() *coalescer { return &coalescer{lastStart: map[string]time.Time{}} }

func (c *coalescer) covered(merchantID string, occurredAt time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	last, ok := c.lastStart[merchantID]
	return ok && !last.Before(occurredAt)
}

func (c *coalescer) done(merchantID string, start time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastStart[merchantID] = start
}

// Handle is a messaging.Dispatcher handler; an error makes the relay retry.
func (r *OrderStockReactor) Handle(ctx context.Context, e syncdomain.Event) error {
	if e.Type != order.EventOrderStatusChanged || e.MerchantID == "" {
		return nil
	}
	if r.passes.covered(e.MerchantID, e.SeenAfter()) {
		return nil // already covered by a pass that started after the event
	}
	start := r.now()
	res, err := r.stock.Apply(ctx, e.MerchantID)
	if err != nil {
		return err
	}
	r.passes.done(e.MerchantID, start)
	if res.Changed() || res.ReturnsOpened > 0 {
		r.logger.Info("order stock updated from order event", "merchant_id", e.MerchantID,
			"reserved", res.Reserved, "committed", res.Committed, "released", res.Released,
			"restocked", res.Restocked, "returns_opened", res.ReturnsOpened)
	}
	if len(res.VariantIDs) > 0 && r.hub != nil {
		r.hub.TriggerAutoInventorySync(ctx, e.MerchantID, res.VariantIDs, "ORDER_EVENT")
	}
	r.alertOversell(ctx, e.MerchantID, res.VariantIDs)
	return nil
}

// alertOversell warns when the orders just held took more units than are on
// hand: the same item sold on two channels before the push reached the second
// one. Operators see it in logs and in /healthz/details.
func (r *OrderStockReactor) alertOversell(ctx context.Context, merchantID string, variantIDs []string) {
	checker, ok := r.stock.(oversellChecker)
	if !ok || len(variantIDs) == 0 {
		return
	}
	over, err := checker.OversoldVariants(ctx, merchantID, variantIDs)
	if err != nil {
		r.logger.Warn("oversell check failed", "merchant_id", merchantID, "err", err)
		return
	}
	for _, o := range over {
		r.logger.Warn("oversell detected: orders hold more units than on hand",
			"event", "oversell_detected", "merchant_id", merchantID,
			"variant_id", o.VariantID, "sku", o.SKU, "shortfall", o.Shortfall)
	}
}

// refreshesInsight lists the events after which the Insight read model of the
// merchant is out of date: every input of its batch (orders and their lines,
// payouts, the catalog, cost prices and purchase costs). With all of them
// evented, the scheduled batch is only the fallback.
var refreshesInsight = map[string]bool{
	order.EventOrderStatusChanged:      true,
	order.EventOrderChanged:            true,
	settlement.EventSettlementReceived: true,
	catalog.EventProductChanged:        true,
	costing.EventCostChanged:           true,
	costing.EventPurchaseCostChanged:   true,
}

// insightRefresher is the part of the Insight module the reactor uses.
type insightRefresher interface {
	RunBatch(ctx context.Context, merchantID string, mode insight.BatchMode, trigger string) (insight.BatchResult, error)
}

// InsightRefreshReactor refreshes the Insight read model of a merchant when its
// orders, payouts, catalog or costs change, instead of waiting for the
// scheduled batch (the fallback). Bursts coalesce like OrderStockReactor.
//
// A busy merchant (a batch already running, possibly started before the
// change committed) and a failed run return an error, so the relay retries the
// event with backoff: the event is the main path now, and dropping it would
// leave the analytics stale until the fallback. Retries never hold up stock:
// the inbox keeps the other consumers of the event from running again.
type InsightRefreshReactor struct {
	insight insightRefresher
	logger  *slog.Logger
	passes  *coalescer
	now     func() time.Time
}

func NewInsightRefreshReactor(m insightRefresher, logger *slog.Logger) *InsightRefreshReactor {
	if logger == nil {
		logger = slog.Default()
	}
	return &InsightRefreshReactor{insight: m, logger: logger, passes: newCoalescer(), now: time.Now}
}

func (r *InsightRefreshReactor) Handle(ctx context.Context, e syncdomain.Event) error {
	if r == nil || r.insight == nil || !refreshesInsight[e.Type] || e.MerchantID == "" {
		return nil
	}
	if r.passes.covered(e.MerchantID, e.SeenAfter()) {
		return nil
	}
	start := r.now()
	_, err := r.insight.RunBatch(ctx, e.MerchantID, insight.BatchIncremental, "EVENT")
	switch {
	case errors.Is(err, insight.ErrBatchBusy):
		return fmt.Errorf("insight refresh of %s: %w (retried)", e.MerchantID, err)
	case err != nil:
		r.logger.Warn("insight refresh from event failed", "merchant_id", e.MerchantID, "event_type", e.Type, "err", err)
		return fmt.Errorf("insight refresh of %s: %w", e.MerchantID, err)
	}
	r.passes.done(e.MerchantID, start)
	return nil
}

// StartOrderEventRelay delivers OrderStatusChanged events to the order stock
// reactor every few seconds. It always runs: stock is local and must follow
// orders even while marketplace calls are switched off (pushes stay gated by
// SyncHub's integration switch).
func StartOrderEventRelay(ctx context.Context, pool *pgxpool.Pool, hub *synchub.Service, insightMod *insight.Module, logger *slog.Logger) {
	if pool == nil {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	store := postgres.NewSyncStore(pool).WithEventTypes(order.EventOrderStatusChanged)
	inbox := postgres.NewInboxStore(pool)
	handlers := []func(context.Context, syncdomain.Event) error{
		syncapp.Once(syncapp.ConsumerOrderStock, inbox, NewOrderStockReactor(postgres.NewOrderStockStore(pool), hub, logger).Handle),
	}
	if insightMod != nil {
		handlers = append(handlers, syncapp.Once(syncapp.ConsumerInsightRefresh, inbox, NewInsightRefreshReactor(insightMod, logger).Handle))
	}
	relay := syncapp.NewRelay(store, messaging.Dispatcher{Logger: logger, Handlers: handlers}, logger)
	go every(ctx, 2*time.Second, 3*time.Second, func() {
		rctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		WithAdvisoryLock(rctx, pool, lockOrderEventRelay, func() {
			for i := 0; i < 10; i++ { // drain bursts quickly
				n, err := relay.RunOnce(rctx, 200)
				if err != nil {
					logger.Warn("order event relay failed", "err", err)
					return
				}
				if n < 200 {
					return
				}
			}
		})
	})
	logger.Info("order event relay started (OrderStatusChanged -> order stock, insight)")
}
