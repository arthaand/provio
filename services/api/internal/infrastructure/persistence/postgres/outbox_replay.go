package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DeadEventCounts counts DEAD outbox events per event type.
func (s *SyncStore) DeadEventCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `SELECT event_type, count(*) FROM outbox_events WHERE status = 'DEAD' GROUP BY event_type`)
	if err != nil {
		return nil, fmt.Errorf("count dead events: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, rows.Err()
}

// ReplayDead puts DEAD outbox events of eventType ("" = every type) back to
// PENDING with a fresh attempt budget, oldest first. Consumers wrapped in
// synchronization.Once skip the events they already handled, so a replay only
// redoes the consumers that failed.
func (s *SyncStore) ReplayDead(ctx context.Context, eventType string, limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE outbox_events SET status = 'PENDING', attempts = 0, next_attempt_at = now()
		WHERE id IN (
		  SELECT id FROM outbox_events
		  WHERE status = 'DEAD' AND ($1 = '' OR event_type = $1)
		  ORDER BY occurred_at
		  LIMIT $2)`, eventType, limit)
	if err != nil {
		return 0, fmt.Errorf("replay dead events: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// inboxRetention keeps inbox rows longer than published outbox events (7 days),
// so an event can never be redelivered after its inbox row is gone.
const inboxRetention = 14 * 24 * time.Hour

// PurgeInbox deletes inbox rows older than the retention, in batches.
func PurgeInbox(ctx context.Context, pool *pgxpool.Pool, now time.Time, batch int) (int, error) {
	if batch <= 0 {
		batch = 5000
	}
	total := 0
	for {
		tag, err := pool.Exec(ctx, `
			DELETE FROM inbox_events WHERE id IN (
			  SELECT id FROM inbox_events WHERE processed_at < $1 LIMIT $2)`, now.Add(-inboxRetention), batch)
		if err != nil {
			return total, fmt.Errorf("purge inbox: %w", err)
		}
		n := int(tag.RowsAffected())
		total += n
		if n < batch || ctx.Err() != nil {
			return total, nil
		}
	}
}
