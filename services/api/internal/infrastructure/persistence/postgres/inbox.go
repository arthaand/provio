package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/domain/synchronization"
)

// InboxStore implements repositories.InboxRepository on inbox_events.
type InboxStore struct {
	pool *pgxpool.Pool
}

func NewInboxStore(pool *pgxpool.Pool) *InboxStore {
	return &InboxStore{pool: pool}
}

func (s *InboxStore) Seen(ctx context.Context, consumer, eventID string) (bool, error) {
	var seen bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM inbox_events WHERE consumer = $1 AND event_id = $2)`,
		consumer, eventID).Scan(&seen); err != nil {
		return false, fmt.Errorf("query inbox: %w", err)
	}
	return seen, nil
}

func (s *InboxStore) MarkProcessed(ctx context.Context, consumer string, e synchronization.Event) error {
	id, err := newUUID()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO inbox_events (id, consumer, event_id, event_type, event_version)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (consumer, event_id) DO NOTHING`, id, consumer, e.ID, e.Type, e.Version)
	if err != nil {
		return fmt.Errorf("insert inbox: %w", err)
	}
	return nil
}
