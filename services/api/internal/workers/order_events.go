package workers

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/domain/order"
	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/infrastructure/messaging"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
)

const lockOrderEventRelay int64 = 884206

// orderStockApplier is the part of the order stock lifecycle the reactor uses.
type orderStockApplier interface {
	Apply(ctx context.Context, merchantID string) (postgres.OrderStockResult, error)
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

	mu        sync.Mutex
	lastStart map[string]time.Time
	now       func() time.Time
}

func NewOrderStockReactor(stock orderStockApplier, hub *synchub.Service, logger *slog.Logger) *OrderStockReactor {
	if logger == nil {
		logger = slog.Default()
	}
	return &OrderStockReactor{stock: stock, hub: hub, logger: logger, lastStart: map[string]time.Time{}, now: time.Now}
}

// Handle is a messaging.Dispatcher handler; an error makes the relay retry.
func (r *OrderStockReactor) Handle(ctx context.Context, e syncdomain.Event) error {
	if e.Type != order.EventOrderStatusChanged || e.MerchantID == "" {
		return nil
	}
	r.mu.Lock()
	last, seen := r.lastStart[e.MerchantID]
	r.mu.Unlock()
	if seen && !last.Before(e.OccurredAt) {
		return nil // already covered by a pass that started after the event
	}
	start := r.now()
	res, err := r.stock.Apply(ctx, e.MerchantID)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.lastStart[e.MerchantID] = start
	r.mu.Unlock()
	if res.Changed() || res.ReturnsOpened > 0 {
		r.logger.Info("order stock updated from order event", "merchant_id", e.MerchantID,
			"reserved", res.Reserved, "committed", res.Committed, "released", res.Released,
			"restocked", res.Restocked, "returns_opened", res.ReturnsOpened)
	}
	if len(res.VariantIDs) > 0 && r.hub != nil {
		r.hub.TriggerAutoInventorySync(ctx, e.MerchantID, res.VariantIDs, "ORDER_EVENT")
	}
	return nil
}

// StartOrderEventRelay delivers OrderStatusChanged events to the order stock
// reactor every few seconds. It always runs: stock is local and must follow
// orders even while marketplace calls are switched off (pushes stay gated by
// SyncHub's integration switch).
func StartOrderEventRelay(ctx context.Context, pool *pgxpool.Pool, hub *synchub.Service, logger *slog.Logger) {
	if pool == nil {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	store := postgres.NewSyncStore(pool).WithEventTypes(order.EventOrderStatusChanged)
	reactor := NewOrderStockReactor(postgres.NewOrderStockStore(pool), hub, logger)
	relay := syncapp.NewRelay(store, messaging.Dispatcher{
		Logger:   logger,
		Handlers: []func(context.Context, syncdomain.Event) error{reactor.Handle},
	}, logger)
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
	logger.Info("order event relay started (OrderStatusChanged -> order stock)")
}
