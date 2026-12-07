package messaging

import (
	"context"
	"log/slog"

	syncdomain "sentrix/api/internal/domain/synchronization"
)

// Dispatcher logs each event and hands it to in-process consumers. It stands in
// for a message broker: the relay retries the event when a consumer fails.
type Dispatcher struct {
	Logger   *slog.Logger
	Handlers []func(context.Context, syncdomain.Event) error
}

func (d Dispatcher) Publish(ctx context.Context, e syncdomain.Event) error {
	if err := (LogPublisher{Logger: d.Logger}).Publish(ctx, e); err != nil {
		return err
	}
	for _, h := range d.Handlers {
		if err := h(ctx, e); err != nil {
			return err
		}
	}
	return nil
}
