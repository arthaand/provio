package workers

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
	stockapp "PROVIO/api/internal/application/stock"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/insight"
)

// Leader lock keys (pg_try_advisory_lock). One process runs each loop at a time,
// whether it is the API in embedded mode or cmd/worker.
const (
	lockOrderSync   int64 = 884201
	lockMaintenance int64 = 884202
	lockOrderEvents int64 = 884203
	lockAdsSync     int64 = 884204
	lockBookingSync int64 = 884231
)

// Deps are the services the shared background loops use. Nil members switch
// the loops that need them off.
type Deps struct {
	Pool     *pgxpool.Pool
	Channels *channelintegration.Service
	SyncHub  *synchub.Service
	Stock    *stockapp.Service
	Insight  *insight.Module
	Finance  *finance.Module
	Logger   *slog.Logger
}

// StartCore starts the loops both binaries run (architecture review R7):
// outbox relay, order polling + order stock, order webhooks, maintenance
// (reservation expiry, scheduled sync, partitions, PII retention), the Insight
// batch and the ads sync. cmd/api calls it in embedded mode and cmd/worker
// always, so the two never drift apart again.
func StartCore(ctx context.Context, d Deps) {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Pool == nil {
		return
	}
	if d.SyncHub != nil {
		StartOutboxRelay(ctx, d.Pool, d.SyncHub, d.Logger)
	}
	StartOrderEventRelay(ctx, d.Pool, d.SyncHub, d.Insight, d.Logger)
	StartDomainEventRelay(ctx, d.Pool, d.Insight, d.Finance, d.Logger)
	if d.Channels != nil {
		orderStock := postgres.NewOrderStockStore(d.Pool)
		go runOrderSync(ctx, d, orderStock)
		go runOrderEvents(ctx, d, orderStock)
		// Shopee bookings ("Pesanan Kilat") have their own endpoints: polled apart from orders.
		go every(ctx, 20*time.Second, 2*time.Minute, func() {
			bctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
			defer cancel()
			WithAdvisoryLock(bctx, d.Pool, lockBookingSync, func() {
				for _, mid := range ActiveMerchantIDs(bctx, d.Pool) {
					if err := d.Channels.SyncShopeeBookings(bctx, mid); err != nil && !errors.Is(err, channelintegration.ErrIntegrationDisabled) {
						d.Logger.Warn("shopee booking sync failed", "merchant_id", mid, "err", err)
					}
				}
			})
		})
		d.Logger.Info("order polling and webhook consumer enabled", "poll", "per Sync Settings (default 45s)", "webhooks", "5s")
	}
	if d.SyncHub != nil && d.Stock != nil {
		go runMaintenance(ctx, d)
	}
	if d.Insight != nil {
		// Fallback only: every input of the batch publishes an event that
		// refreshes the merchant within seconds (domain and order relays).
		go every(ctx, 15*time.Second, insight.FallbackEvery, func() {
			bctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
			defer cancel()
			d.Insight.RunBatchAll(bctx, insight.BatchIncremental, d.Logger)
		})
		if d.Channels != nil {
			go every(ctx, 2*time.Minute, time.Hour, func() {
				actx, cancel := context.WithTimeout(ctx, 10*time.Minute)
				defer cancel()
				WithAdvisoryLock(actx, d.Pool, lockAdsSync, func() { d.Insight.RunAdsSyncAll(actx, d.Logger) })
			})
		}
	}
}

// every runs fn after first, then at each interval, until ctx ends.
func every(ctx context.Context, first, interval time.Duration, fn func()) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(first):
		fn()
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}

// ActiveMerchantIDs lists merchants the order and sync loops serve.
func ActiveMerchantIDs(ctx context.Context, pool *pgxpool.Pool) []string {
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.merchants WHERE status = 'ACTIVE'`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

func runOrderSync(ctx context.Context, d Deps, orderStock *postgres.OrderStockStore) {
	lastPull := map[string]time.Time{}
	lastCheck := map[string]time.Time{}
	pullInterval := func(c context.Context, mid string) time.Duration {
		if d.SyncHub == nil {
			return 45 * time.Second
		}
		settings, _, err := d.SyncHub.GetSettings(c, mid)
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
	every(ctx, 3*time.Second, 15*time.Second, func() {
		// Channel polling may take minutes; the stock step gets its own deadline
		// so a slow channel never leaves orders without their stock state.
		syncCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		defer cancel()
		WithAdvisoryLock(syncCtx, d.Pool, lockOrderSync, func() {
			for _, mid := range ActiveMerchantIDs(syncCtx, d.Pool) {
				interval := pullInterval(syncCtx, mid)
				if interval <= 0 || time.Since(lastPull[mid]) < interval-2*time.Second {
					continue
				}
				lastPull[mid] = time.Now()
				d.Channels.SyncConnectedOrdersRealtime(syncCtx, mid)
				applyOrderStock(ctx, syncCtx, d, orderStock, mid, "ORDER_REALTIME")
				// F-12: warn when order lines stay without their stock state.
				if time.Since(lastCheck[mid]) >= 15*time.Minute {
					lastCheck[mid] = time.Now()
					if rep, err := orderStock.DailyReport(syncCtx, mid, 2); err != nil {
						d.Logger.Warn("order stock check failed", "merchant_id", mid, "err", err)
					} else if rep.StaleMissing > 0 {
						d.Logger.Warn("order stock check: order lines not reflected in stock", "merchant_id", mid, "lines", rep.StaleMissing)
					}
				}
			}
		})
	})
}

func runOrderEvents(ctx context.Context, d Deps, orderStock *postgres.OrderStockStore) {
	every(ctx, 5*time.Second, 5*time.Second, func() {
		evCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		WithAdvisoryLock(evCtx, d.Pool, lockOrderEvents, func() {
			res, err := d.Channels.ProcessOrderEvents(evCtx, 200)
			if err != nil {
				d.Logger.Warn("order webhook processing failed", "err", err)
				return
			}
			if res.Processed+res.Stale+res.Retried > 0 {
				d.Logger.Info("order webhooks processed", "applied", res.Processed, "stale", res.Stale, "retry", res.Retried)
			}
			for _, mid := range res.Merchants {
				applyOrderStock(ctx, evCtx, d, orderStock, mid, "ORDER_WEBHOOK")
			}
		})
	})
}

// applyOrderStock moves every order line of the merchant to the stock state its
// status needs, then pushes changed variants to the channels.
func applyOrderStock(root, ctx context.Context, d Deps, orderStock *postgres.OrderStockStore, mid, reason string) {
	stockCtx, cancel := context.WithTimeout(root, time.Minute)
	res, err := orderStock.Apply(stockCtx, mid)
	cancel()
	if err != nil {
		d.Logger.Warn("order stock update failed", "merchant_id", mid, "err", err)
		return
	}
	if res.Changed() || res.ReturnsOpened > 0 {
		d.Logger.Info("order stock updated", "merchant_id", mid,
			"reserved", res.Reserved, "committed", res.Committed, "released", res.Released,
			"restocked", res.Restocked, "returns_opened", res.ReturnsOpened, "no_balance", res.NoBalance)
	}
	if len(res.VariantIDs) > 0 && d.SyncHub != nil {
		d.SyncHub.TriggerAutoInventorySync(ctx, mid, res.VariantIDs, reason)
	}
}

func runMaintenance(ctx context.Context, d Deps) {
	lastHousekeeping := time.Time{}
	lastOversellCheck := time.Time{}
	every(ctx, time.Minute, time.Minute, func() {
		mctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		WithAdvisoryLock(mctx, d.Pool, lockMaintenance, func() {
			// 1. Release expired reservations and push the freed stock.
			if expired, err := d.Stock.ExpireDueReservations(mctx, 200); err != nil {
				d.Logger.Warn("release expired reservations failed", "err", err)
			} else if len(expired) > 0 {
				d.Logger.Info("released expired inventory reservations", "reservations", len(expired))
				byMerchant := map[string][]string{}
				for _, r := range expired {
					byMerchant[r.MerchantID] = append(byMerchant[r.MerchantID], r.VariantID)
				}
				for mid, variants := range byMerchant {
					d.SyncHub.TriggerAutoInventorySync(mctx, mid, variants, "RESERVATION_EXPIRED")
				}
			}
			// 2. Scheduled inventory sync per Sync Settings.
			for _, mid := range ActiveMerchantIDs(mctx, d.Pool) {
				d.SyncHub.RunScheduledSyncTick(mctx, mid)
			}
			// 3. Oversell alert every 15 minutes: a unit sold on two channels
			//    before the stock push landed shows as reserved > on_hand.
			if time.Since(lastOversellCheck) >= 15*time.Minute {
				lastOversellCheck = time.Now()
				if over, err := OversoldByMerchant(mctx, d.Pool); err == nil {
					for mid, n := range over {
						d.Logger.Warn("oversell detected: stock reserved beyond on hand",
							"event", "oversell_alert", "merchant_id", mid, "balances", n)
					}
				}
			}
			// 4. Housekeeping every 6 hours.
			if time.Since(lastHousekeeping) >= 6*time.Hour {
				lastHousekeeping = time.Now()
				if _, err := postgres.EnsureInventoryLedgerPartitions(mctx, d.Pool); err != nil {
					d.Logger.Warn("periodic ledger partition check failed", "err", err)
				}
				if _, err := postgres.ScrubExpiredOrderPII(mctx, d.Pool, postgres.ConfiguredPIIRetentionDays()); err != nil {
					d.Logger.Warn("periodic orders PII retention scrub failed", "err", err)
				}
				if _, err := postgres.PurgeInbox(mctx, d.Pool, time.Now(), 5000); err != nil {
					d.Logger.Warn("periodic inbox retention failed", "err", err)
				}
			}
		})
	})
}
