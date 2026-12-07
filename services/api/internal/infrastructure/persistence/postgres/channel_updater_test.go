package postgres

import (
	"context"
	"testing"

	syncapp "sentrix/api/internal/application/synchronization"
	"sentrix/api/internal/domain/ledger"
	syncdomain "sentrix/api/internal/domain/synchronization"
	"sentrix/api/internal/infrastructure/messaging"
	"sentrix/api/internal/ports/repositories"
)

// A ledger movement publishes InventoryBalanceChanged; the relay hands it to the
// channel updater, which queues a Shopee push of the effective allocation.
func TestLedgerEventQueuesChannelPushOnce(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()
	e.move(t, ledger.OpeningBalance, 50, 0, "open")

	updater := syncapp.NewChannelStockUpdater(e.svc, NewInboxStore(e.pool), nil)
	relay := syncapp.NewRelay(NewSyncStore(e.pool),
		messaging.Dispatcher{Handlers: []func(context.Context, syncdomain.Event) error{updater.Handle}}, nil)
	if _, err := relay.RunOnce(ctx, 100); err != nil {
		t.Fatalf("relay: %v", err)
	}

	jobs, err := e.svc.ListJobs(ctx, e.merchantID, syncRepoFilter())
	if err != nil || len(jobs) != 1 || jobs[0].RequestedQty != 20 || jobs[0].Trigger != "EVENT" {
		t.Fatalf("jobs = %+v, %v (want one EVENT job for floor(35*50/85)=20)", jobs, err)
	}

	// Redelivery of the same event (at-least-once) must not queue a second job.
	var ev syncdomain.Event
	if err := e.pool.QueryRow(ctx, `SELECT id::text, event_type FROM outbox_events
		WHERE merchant_id = $1 AND event_type = 'InventoryBalanceChanged'`, e.merchantID).Scan(&ev.ID, &ev.Type); err != nil {
		t.Fatal(err)
	}
	ev.MerchantID, ev.Payload = e.merchantID, map[string]any{"sku": e.sku, "warehouse": "DEFAULT"}
	if err := updater.Handle(ctx, ev); err != nil {
		t.Fatalf("redelivery: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM sync_jobs WHERE merchant_id = $1`, e.merchantID); n != 1 {
		t.Fatalf("jobs after redelivery = %d, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM inbox_events WHERE event_id = $1`, ev.ID); n != 1 {
		t.Fatalf("inbox rows = %d, want 1", n)
	}
	_, _ = e.pool.Exec(ctx, `DELETE FROM inbox_events WHERE event_id = $1`, ev.ID)
}

func syncRepoFilter() repositories.JobFilter { return repositories.JobFilter{} }
