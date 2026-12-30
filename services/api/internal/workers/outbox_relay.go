// Package workers holds background loops shared by cmd/api (embedded mode) and
// cmd/worker, so both run the same jobs.
package workers

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	syncapp "PROVIO/api/internal/application/synchronization"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/domain/mapping"
	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/infrastructure/messaging"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

// Advisory lock keys; one leader per loop across all processes.
const lockOutboxRelay int64 = 884205

// outboxStaleAfter is the age after which pending balance events are merged
// into one push per merchant instead of one push per event.
const outboxStaleAfter = 10 * time.Minute

// StartOutboxRelay runs the transactional-outbox relay every few seconds. Every
// InventoryBalanceChanged event becomes a SyncHub inventory push, so stock
// changes reach the channels even when the writing code path did not trigger
// SyncHub itself. Events older than outboxStaleAfter (a stopped relay, a
// backlog) are merged per merchant first. ListingMapped events (a listing now
// follows a PROViO variant) are always merged per merchant: an import maps
// thousands of listings in one go.
func StartOutboxRelay(ctx context.Context, pool *pgxpool.Pool, hub *synchub.Service, logger *slog.Logger) {
	if pool == nil || hub == nil {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	// This stream owns only stock events; order events have their own relay.
	store := postgres.NewSyncStore(pool).WithEventTypes(ledger.EventBalanceChanged)
	forwarder := synchub.NewLedgerEventForwarder(hub)
	listings := synchub.NewListingForwarder(hub)
	relay := syncapp.NewRelay(store, messaging.Dispatcher{
		Logger: logger,
		Handlers: []func(context.Context, syncdomain.Event) error{
			syncapp.Once(syncapp.ConsumerLedgerForwarder, postgres.NewInboxStore(pool), forwarder.Handle),
		},
	}, logger)

	tick := func() {
		// Switched off (development): leave events pending. If the integration
		// is enabled later, the backlog drain merges them into one push of
		// current stock instead of dropping them.
		if !marketplaceguard.Enabled() {
			return
		}
		runCtx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		WithAdvisoryLock(runCtx, pool, lockOutboxRelay, func() {
			cutoff := time.Now().Add(-outboxStaleAfter)
			batchKey := fmt.Sprintf("ledger-backlog|%d", cutoff.Unix())
			drained, err := store.DrainStaleBalanceEvents(runCtx, cutoff, 5000,
				func(c context.Context, merchantID string, variantIDs []string) error {
					return forwarder.PushVariants(c, merchantID, variantIDs, batchKey+"|"+variantIDs[0])
				})
			if err != nil {
				logger.Warn("outbox backlog drain failed", "err", err)
			} else if drained > 0 {
				logger.Info("outbox backlog merged into inventory pushes", "events", drained)
			}
			// ListingMapped: every pending event, merged per merchant at once.
			mapped, err := store.DrainCoalesced(runCtx, mapping.EventListingMapped, time.Now(), 5000, listings.PushVariants)
			if err != nil {
				logger.Warn("listing mapped drain failed", "err", err)
			} else if mapped > 0 {
				logger.Info("mapped listings merged into inventory pushes", "events", mapped)
			}
			if _, err := relay.RunOnce(runCtx, 200); err != nil {
				logger.Warn("outbox relay failed", "err", err)
			}
		})
	}

	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		tick()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				tick()
			}
		}
	}()
	logger.Info("outbox relay started (InventoryBalanceChanged, ListingMapped -> SyncHub)", "marketplace_integration", marketplaceguard.Describe())
}

// WithAdvisoryLock runs fn only if this process wins pg_try_advisory_lock(key).
func WithAdvisoryLock(ctx context.Context, pool *pgxpool.Pool, key int64, fn func()) bool {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return false
	}
	defer conn.Release()
	var acquired bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&acquired); err != nil || !acquired {
		return false
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, key) }()
	fn()
	return true
}
