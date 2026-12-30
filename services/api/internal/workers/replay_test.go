package workers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	syncapp "PROVIO/api/internal/application/synchronization"
	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/infrastructure/messaging"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
)

// One event, two consumers on the real relay, outbox and inbox:
//   - the second consumer fails: the retry runs only that consumer;
//   - the event later dies and is replayed: nobody runs twice;
//   - a new consumer added before the replay gets the event once.
func TestRelayRetryAndReplayRunEachConsumerOnce(t *testing.T) {
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v: %s", err, sql)
		}
	}
	var merchant, eventID string
	if err := pool.QueryRow(ctx, `SELECT gen_random_uuid()::text, gen_random_uuid()::text`).Scan(&merchant, &eventID); err != nil {
		t.Fatal(err)
	}
	const eventType = "ReplayTestEvent"
	exec(`INSERT INTO identity.merchants (id, name, status) VALUES ($1, 'replay-test', 'SUSPENDED')`, merchant)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM inbox_events WHERE event_id = $1`, eventID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.merchants WHERE id = $1`, merchant)
	})
	exec(`INSERT INTO outbox_events (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
	                                 correlation_id, payload, occurred_at, status, attempts, next_attempt_at)
	      VALUES ($1, $2, 'Test', gen_random_uuid(), $3, 1, gen_random_uuid(), '{}'::jsonb, now(), 'PENDING', 0, now())`,
		eventID, merchant, eventType)

	runs := map[string]int{}
	failB := true
	counter := func(name string, fail *bool) syncapp.EventHandler {
		return func(_ context.Context, e syncdomain.Event) error {
			if e.ID != eventID {
				return nil
			}
			runs[name]++
			if fail != nil && *fail {
				return errors.New(name + " is down")
			}
			return nil
		}
	}
	inbox := postgres.NewInboxStore(pool)
	handlers := []func(context.Context, syncdomain.Event) error{
		syncapp.Once("replay-test-a", inbox, counter("a", nil)),
		syncapp.Once("replay-test-b", inbox, counter("b", &failB)),
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := postgres.NewSyncStore(pool).WithEventTypes(eventType)
	relay := func() *syncapp.Relay {
		return syncapp.NewRelay(store, messaging.Dispatcher{Logger: quiet, Handlers: handlers}, quiet)
	}
	due := func() { exec(`UPDATE outbox_events SET next_attempt_at = now() WHERE id = $1`, eventID) }
	status := func() string {
		var st string
		if err := pool.QueryRow(ctx, `SELECT status FROM outbox_events WHERE id = $1`, eventID).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}

	// 1. b fails: both ran once, the event stays pending.
	if _, err := relay().RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if runs["a"] != 1 || runs["b"] != 1 || status() != "PENDING" {
		t.Fatalf("first delivery: runs=%v status=%s", runs, status())
	}
	// 2. Retry after b recovers: only b runs.
	failB = false
	due()
	if _, err := relay().RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if runs["a"] != 1 || runs["b"] != 2 || status() != "PUBLISHED" {
		t.Fatalf("retry: runs=%v status=%s", runs, status())
	}
	// 3. The event is dead (e.g. after an outage) and replayed, with a new
	//    consumer c added meanwhile: a and b skip it, c gets it once.
	exec(`UPDATE outbox_events SET status = 'DEAD' WHERE id = $1`, eventID)
	handlers = append(handlers, syncapp.Once("replay-test-c", inbox, counter("c", nil)))
	n, err := store.ReplayDead(ctx, eventType, 10)
	if err != nil || n != 1 {
		t.Fatalf("replay: n=%d err=%v", n, err)
	}
	for i := 0; i < 2; i++ { // a second delivery changes nothing
		due()
		if _, err := relay().RunOnce(ctx, 10); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			exec(`UPDATE outbox_events SET status = 'PENDING' WHERE id = $1`, eventID)
		}
	}
	if runs["a"] != 1 || runs["b"] != 2 || runs["c"] != 1 {
		t.Fatalf("replay: runs=%v", runs)
	}
}
