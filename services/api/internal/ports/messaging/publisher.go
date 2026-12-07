// Package messaging declares the port to the message broker.
package messaging

import (
	"context"

	"sentrix/api/internal/domain/synchronization"
)

// Publisher delivers an outbox event. Delivery is at-least-once: consumers must
// deduplicate by event ID.
type Publisher interface {
	Publish(ctx context.Context, e synchronization.Event) error
}
