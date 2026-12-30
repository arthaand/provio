package workers

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/domain/order"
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
			c := health.Check{Status: health.OK, Detail: map[string]any{
				"oversold_balances": d.OversoldBalances, "oversold_units": d.OversoldUnits,
				"stock_events_pending": lag.Pending, "stock_events_oldest_seconds": lag.OldestAgeSecond,
			}}
			switch {
			case d.OversoldBalances > 0:
				c.Status, c.Reason = health.Degraded, fmt.Sprintf("%d balance(s) reserved beyond on hand (oversell)", d.OversoldBalances)
			case !on && lag.Pending > 0:
				c.Reason = "stock events held: marketplace integration is off"
			case lag.OldestAgeSecond > stockEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "stock events wait longer than 10 minutes"
			}
			return c
		}),
		"commerce": health.Func(func(ctx context.Context) health.Check {
			d, err := read(ctx)
			if err != nil {
				return health.Fail(err)
			}
			orders := d.Outbox[order.EventOrderStatusChanged]
			c := health.Check{Status: health.OK, Detail: map[string]any{
				"webhooks_pending": d.ChannelOrderEvents.Pending, "webhooks_oldest_seconds": d.ChannelOrderEvents.OldestAgeSecond,
				"order_events_pending": orders.Pending, "order_events_oldest_seconds": orders.OldestAgeSecond,
				"marketplace_integration": on,
			}}
			switch {
			case orders.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "order status events wait longer than 5 minutes (order stock is late)"
			case !on && d.ChannelOrderEvents.Pending > 0:
				c.Reason = "webhooks held: marketplace integration is off"
			case d.ChannelOrderEvents.OldestAgeSecond > orderEventsLagLimit.Seconds():
				c.Status, c.Reason = health.Degraded, "marketplace webhooks wait longer than 5 minutes"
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
