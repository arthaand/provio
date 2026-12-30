package postgres

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"
)

// C4: a backlog of balance events is merged into one push per merchant and
// marked PUBLISHED; a failed push leaves the events pending.
func TestDrainStaleBalanceEvents(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := NewSyncStore(pool)

	merchantID := newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'outbox drain test')`, merchantID)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchantID) })

	insert := func(variant string, age time.Duration) {
		mustExec(t, pool, `
			INSERT INTO outbox_events (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
			                           correlation_id, payload, occurred_at, status, attempts, next_attempt_at)
			VALUES ($1, $2, 'InventoryBalance', $3, 'InventoryBalanceChanged', 1, $4,
			        jsonb_build_object('variant_id', $5::text), now() - $6::interval, 'PENDING', 0, now())`,
			newID(t), merchantID, newID(t), newID(t), variant, age.String())
	}
	insert("v-a", 2*time.Hour)
	insert("v-a", 90*time.Minute) // same variant twice: one push entry
	insert("v-b", time.Hour)
	insert("v-new", time.Minute) // not stale yet

	cutoff := time.Now().Add(-10 * time.Minute)

	// A failing push keeps everything pending.
	if _, err := store.DrainStaleBalanceEvents(ctx, cutoff, 100, func(context.Context, string, []string) error {
		return errors.New("boom")
	}); err == nil {
		t.Fatal("expected push error")
	}

	var pushes [][]string
	n, err := store.DrainStaleBalanceEvents(ctx, cutoff, 100, func(_ context.Context, m string, v []string) error {
		if m == merchantID {
			pushes = append(pushes, append([]string(nil), v...))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 3 {
		t.Fatalf("expected at least 3 drained events, got %d", n)
	}
	if len(pushes) != 1 {
		t.Fatalf("expected one push for the merchant, got %v", pushes)
	}
	sort.Strings(pushes[0])
	if len(pushes[0]) != 2 || pushes[0][0] != "v-a" || pushes[0][1] != "v-b" {
		t.Fatalf("unexpected variants %v", pushes[0])
	}
	var pending int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE merchant_id = $1 AND status = 'PENDING'`, merchantID).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatalf("only the fresh event should stay pending, got %d", pending)
	}
}
