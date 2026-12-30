package synchronization

import "time"

// Event types. The version is carried separately so consumers can evolve.
const (
	EventInventorySyncRequested = "InventorySyncRequested"
	EventInventorySyncSucceeded = "InventorySyncSucceeded"
	EventInventorySyncFailed    = "InventorySyncFailed"

	EventVersion1 = 1

	AggregateSyncJob = "sync_job"
)

// Event is the envelope written to the transactional outbox. Payload must not
// contain credentials or personal data.
type Event struct {
	ID            string
	Type          string
	Version       int
	MerchantID    string
	AggregateType string
	AggregateID   string
	CorrelationID string
	OccurredAt    time.Time
	Payload       map[string]any
	// ClaimedAt is set by the relay when it read this delivery from the
	// outbox (zero outside a relay). The event's transaction had committed by
	// then, so work started at or after ClaimedAt sees the change; OccurredAt
	// is the transaction's start and comes before the commit.
	ClaimedAt time.Time
}

// SeenAfter is the time from which work is sure to see the event's change:
// ClaimedAt, or OccurredAt when the event did not come through a relay.
func (e Event) SeenAfter() time.Time {
	if !e.ClaimedAt.IsZero() {
		return e.ClaimedAt
	}
	return e.OccurredAt
}
