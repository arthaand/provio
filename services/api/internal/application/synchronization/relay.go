package synchronization

import (
	"context"
	"log/slog"
	"time"

	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/ports/messaging"
	"PROVIO/api/internal/ports/repositories"
)

// Relay publishes transactional-outbox events with at-least-once delivery.
// A failed publish is retried with backoff; after MaxAttempts the event is
// marked DEAD (the dead-letter state) for operators to inspect.
type Relay struct {
	repo        repositories.OutboxRepository
	pub         messaging.Publisher
	now         func() time.Time
	lease       time.Duration
	maxAttempts int
	delay       func(int) time.Duration
	logger      *slog.Logger
}

func NewRelay(repo repositories.OutboxRepository, pub messaging.Publisher, logger *slog.Logger) *Relay {
	if logger == nil {
		logger = slog.Default()
	}
	return &Relay{
		repo: repo, pub: pub, now: time.Now, lease: time.Minute, maxAttempts: 10,
		delay: syncdomain.Backoff(5*time.Second, 10*time.Minute), logger: logger,
	}
}

func (r *Relay) RunOnce(ctx context.Context, limit int) (int, error) {
	msgs, err := r.repo.ClaimPending(ctx, r.now(), r.lease, limit)
	if err != nil {
		return 0, err
	}
	// Taken after the claim: every claimed event had committed by now.
	claimedAt := r.now()
	for i := range msgs {
		msgs[i].Event.ClaimedAt = claimedAt
	}
	published := 0
	for _, m := range msgs {
		if err := r.pub.Publish(ctx, m.Event); err != nil {
			dead := m.Attempts >= r.maxAttempts
			if markErr := r.repo.MarkFailed(ctx, m.Event.ID, r.now().Add(r.delay(m.Attempts)), dead); markErr != nil {
				return published, markErr
			}
			r.logger.Warn("outbox publish failed", "event_id", m.Event.ID, "event_type", m.Event.Type,
				"attempts", m.Attempts, "dead", dead)
			continue
		}
		if err := r.repo.MarkPublished(ctx, m.Event.ID, r.now()); err != nil {
			return published, err
		}
		published++
	}
	return published, nil
}
