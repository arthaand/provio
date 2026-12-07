package repositories

import (
	"context"

	"sentrix/api/internal/domain/synchronization"
)

// InboxRepository deduplicates events per consumer (at-least-once delivery).
type InboxRepository interface {
	Seen(ctx context.Context, consumer, eventID string) (bool, error)
	MarkProcessed(ctx context.Context, consumer string, e synchronization.Event) error
}
