// Package messaging contains message broker adapters.
package messaging

import (
	"context"
	"log/slog"

	syncdomain "sentrix/api/internal/domain/synchronization"
)

// LogPublisher writes events to the structured log. It is the development
// stand-in until a message broker is chosen; it logs identifiers only, not the
// payload.
type LogPublisher struct {
	Logger *slog.Logger
}

func (p LogPublisher) Publish(_ context.Context, e syncdomain.Event) error {
	logger := p.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Info("event published",
		"event_id", e.ID, "event_type", e.Type, "event_version", e.Version,
		"merchant_id", e.MerchantID, "aggregate_id", e.AggregateID, "correlation_id", e.CorrelationID)
	return nil
}
