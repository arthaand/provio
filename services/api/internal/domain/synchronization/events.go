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
}
