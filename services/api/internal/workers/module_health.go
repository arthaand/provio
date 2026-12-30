package workers

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/domain/catalog"
	"PROVIO/api/internal/domain/costing"
	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/domain/mapping"
	"PROVIO/api/internal/domain/order"
	"PROVIO/api/internal/domain/settlement"
	"PROVIO/api/internal/health"
)

// Backlog ages that need a look. Streams that the marketplace switch holds
// back (stock pushes, webhook processing) are expected to wait while it is off.
const (
	stockEventsLagLimit = 10 * time.Minute
	orderEventsLagLimit = 5 * time.Minute
)

// CoreChecks are the health checks of the omnichannel core: inventory,
// orders (commerce) and channel sync (synchub). They share one snapshot per
// call. integrationEnabled is the marketplace switch (nil = on).
func CoreChecks(pool *pgxpool.Pool, integrationEnabled func() bool) map[string]health.Checker {
	var once sync.Once
	var snap HealthDetails
	var snapErr error
	read := func(ctx context.Context) (HealthDetails, error) {
		once.Do(func() { snap, snapErr = Health(ctx, pool) })
		return snap, snapErr
	}
	on := integrationEnabled == nil || integrationEnabled()
	return map[string]health.Checker{
		"inventory": health.Func(func(ctx context.Context) health.Check {
			d, err := read(ctx)
			if err != nil {
				return health.Fail(err)
			}
			lag := d.Outbox[ledger.EventBalanceChanged]
			mapped := d.Outbox[mapping.EventListingMapped]
			products := d.Outbox[catalog.EventProductChanged]
			c := health.Check{Status: health.OK, Detail: map[string]any{
				"oversold_balances": d.OversoldBalances, "oversold_units": d.OversoldUnits,
				"stock_events_pending": lag.Pending, "stock_events_oldest_seconds": lag.OldestAgeSecond,
				"listing_events_pending": mapped.Pending, "listing_events_oldest_seconds": mapped.OldestAgeSecond,
				"product_events_pending": products.Pending, "product_events_oldest_seconds": products.OldestAgeSecond,
			}}
			switch {
			case d.OversoldBalances > 0:
				c.Status, c.Reason = health.Degraded, fmt.Sprintf("%d balance(s) reserved beyond on hand (oversell)", d.OversoldBalances)
			case !on && (lag.Pending > 0 || mapped.Pending > 0):
				c.Reason = "stock and listing events held: marketplace integration is off"
			case lag.OldestAgeSecond > stockEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "stock events wait longer than 10 minutes"
			case mapped.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "listing mapped events wait longer than 5 minutes (new listings keep channel stock)"
			case products.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "product events wait longer than 5 minutes (Insight is late)"
			}
			return c
		}),
		"commerce": health.Func(func(ctx context.Context) health.Check {
			d, err := read(ctx)
			if err != nil {
				return health.Fail(err)
			}
			orders := d.Outbox[order.EventOrderStatusChanged]
			changed := d.Outbox[order.EventOrderChanged]
			settled := d.Outbox[settlement.EventSettlementReceived]
			c := health.Check{Status: health.OK, Detail: map[string]any{
				"webhooks_pending": d.ChannelOrderEvents.Pending, "webhooks_oldest_seconds": d.ChannelOrderEvents.OldestAgeSecond,
				"order_events_pending": orders.Pending, "order_events_oldest_seconds": orders.OldestAgeSecond,
				"settlement_events_pending": settled.Pending, "settlement_events_oldest_seconds": settled.OldestAgeSecond,
				"order_change_events_pending": changed.Pending, "order_change_events_oldest_seconds": changed.OldestAgeSecond,
				"marketplace_integration": on,
			}}
			switch {
			case orders.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "order status events wait longer than 5 minutes (order stock is late)"
			case settled.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "settlement events wait longer than 5 minutes (Insight and Finance are late)"
			case changed.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "order change events wait longer than 5 minutes (Insight is late)"
			case !on && d.ChannelOrderEvents.Pending > 0:
				c.Reason = "webhooks held: marketplace integration is off"
			case d.ChannelOrderEvents.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "marketplace webhooks wait longer than 5 minutes"
			}
			return c
		}),
		"procure": health.Func(func(ctx context.Context) health.Check {
			d, err := read(ctx)
			if err != nil {
				return health.Fail(err)
			}
			costs := d.Outbox[costing.EventCostChanged]
			purchases := d.Outbox[costing.EventPurchaseCostChanged]
			c := health.Check{Status: health.OK, Detail: map[string]any{
				"cost_events_pending": costs.Pending, "cost_events_oldest_seconds": costs.OldestAgeSecond,
				"purchase_cost_events_pending": purchases.Pending, "purchase_cost_events_oldest_seconds": purchases.OldestAgeSecond,
			}}
			switch {
			case costs.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "cost price events wait longer than 5 minutes (margins in Insight are late)"
			case purchases.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "purchase cost events wait longer than 5 minutes (margins in Insight are late)"
			}
			return c
		}),
		"synchub": health.Func(func(ctx context.Context) health.Check {
			d, err := read(ctx)
			if err != nil {
				return health.Fail(err)
			}
			c := health.Check{Status: health.OK, Detail: map[string]any{"dlq_open": d.SyncDLQOpen, "jobs_active": d.SyncJobsActive}}
			if d.SyncDLQOpen > 0 {
				c.Status, c.Reason = health.Degraded, fmt.Sprintf("%d sync item(s) in the dead letter queue; run provioctl dlq-triage", d.SyncDLQOpen)
			}
			return c
		}),
	}
}
