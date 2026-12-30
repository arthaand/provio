package messaging

import (
	"context"
	"errors"
	"log/slog"

	syncdomain "PROVIO/api/internal/domain/synchronization"
)

// Dispatcher logs each event and hands it to in-process consumers. It stands in
// for a message broker: the relay retries the event when a consumer fails.
// Every consumer gets the event even when an earlier one fails, so one slow or
// broken consumer does not hold up the others; wrapped in
// synchronization.Once, the retry runs only the consumers that failed.
type Dispatcher struct {
	Logger   *slog.Logger
	Handlers []func(context.Context, syncdomain.Event) error
}

func (d Dispatcher) Publish(ctx context.Context, e syncdomain.Event) error {
	if err := (LogPublisher{Logger: d.Logger}).Publish(ctx, e); err != nil {
		return err
	}
	var errs []error
	for _, h := range d.Handlers {
		if err := h(ctx, e); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
