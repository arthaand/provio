package workers

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// QueueLag is one queue's backlog for the worker health endpoint.
type QueueLag struct {
	Pending         int     `json:"pending"`
	OldestAgeSecond float64 `json:"oldest_age_seconds"`
}

// HealthDetails is the operational snapshot exposed on the worker's internal
// health port (architecture review: operability). Alert on growing ages.
type HealthDetails struct {
	Outbox             map[string]QueueLag `json:"outbox"`               // pending events per event type
	ChannelOrderEvents QueueLag            `json:"channel_order_events"` // queued marketplace webhooks
	SyncDLQOpen        int                 `json:"sync_dlq_open"`
	OversoldVariants   int                 `json:"oversold_variants"` // variants with reserved > on_hand
	OversoldUnits      int                 `json:"oversold_units"`
	SyncJobsActive     int                 `json:"sync_jobs_active"`
	// OversoldBalances counts warehouse balances holding more than they have
	// (reserved > on_hand): orders sold on two channels before the push landed.
	OversoldBalances int       `json:"oversold_balances"`
	CheckedAt        time.Time `json:"checked_at"`
}

// Health reads the backlog of every asynchronous stream.
func Health(ctx context.Context, pool *pgxpool.Pool) (HealthDetails, error) {
	out := HealthDetails{Outbox: map[string]QueueLag{}, CheckedAt: time.Now().UTC()}
	rows, err := pool.Query(ctx, `
		SELECT event_type, count(*), COALESCE(EXTRACT(EPOCH FROM now() - min(occurred_at)), 0)
		FROM inventory.outbox_events WHERE status = 'PENDING' GROUP BY event_type`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var typ string
		var lag QueueLag
		if err := rows.Scan(&typ, &lag.Pending, &lag.OldestAgeSecond); err != nil {
			rows.Close()
			return out, err
		}
		out.Outbox[typ] = lag
	}
	rows.Close()
	if err := pool.QueryRow(ctx, `
		SELECT count(*), COALESCE(EXTRACT(EPOCH FROM now() - min(received_at)), 0)
		FROM commerce.channel_order_events WHERE status = 'PENDING'`).
		Scan(&out.ChannelOrderEvents.Pending, &out.ChannelOrderEvents.OldestAgeSecond); err != nil {
		return out, err
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inventory.sync_dead_letter_queue WHERE status = 'OPEN'`).Scan(&out.SyncDLQOpen); err != nil {
		return out, err
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(DISTINCT variant_id), COALESCE(SUM(reserved - on_hand), 0)::int
		FROM inventory.inventory_balances WHERE reserved > on_hand`).Scan(&out.OversoldVariants, &out.OversoldUnits); err != nil {
		return out, err
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM inventory.sync_jobs WHERE status IN ('PENDING', 'PROCESSING', 'RUNNING')`).Scan(&out.SyncJobsActive); err != nil {
		return out, err
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM inventory.inventory_balances WHERE reserved > on_hand`).Scan(&out.OversoldBalances); err != nil {
		return out, err
	}
	return out, nil
}

// OversoldByMerchant returns merchants with oversold balances and how many.
func OversoldByMerchant(ctx context.Context, pool *pgxpool.Pool) (map[string]int, error) {
	rows, err := pool.Query(ctx, `
		SELECT merchant_id::text, count(*) FROM inventory.inventory_balances
		WHERE reserved > on_hand GROUP BY merchant_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var m string
		var n int
		if err := rows.Scan(&m, &n); err != nil {
			return nil, err
		}
		out[m] = n
	}
	return out, rows.Err()
}
