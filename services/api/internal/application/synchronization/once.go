package synchronization

import (
	"context"
	"fmt"

	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/ports/repositories"
)

// Inbox consumer names (inbox_events.consumer). A name must never change:
// it is what tells a redelivered or replayed event apart from a new one.
const (
	ConsumerLedgerForwarder = "synchub-ledger-forwarder"
	ConsumerOrderStock      = "order-stock-reactor"
	ConsumerInsightRefresh  = "insight-refresh-reactor"
	ConsumerFinanceCache    = "finance-cache-reactor"
)

// EventHandler handles one outbox event; an error makes the relay retry it.
type EventHandler func(context.Context, syncdomain.Event) error

// Once makes a consumer handle each event once (architecture review, async
// consistency). The relay delivers at least once, retries an event when any
// of its consumers failed, and operators may replay dead events; Once skips
// the consumers that already succeeded for that event.
//
// The check and the mark are not one transaction with the handler: a crash
// between the two runs the handler again on the next delivery, so handlers
// must stay idempotent. The inbox removes repeated work; idempotency keeps
// the result right.
func Once(consumer string, inbox repositories.InboxRepository, h EventHandler) EventHandler {
	if inbox == nil {
		return h
	}
	return func(ctx context.Context, e syncdomain.Event) error {
		seen, err := inbox.Seen(ctx, consumer, e.ID)
		if err != nil {
			return fmt.Errorf("%s inbox: %w", consumer, err)
		}
		if seen {
			return nil
		}
		if err := h(ctx, e); err != nil {
			return fmt.Errorf("%s: %w", consumer, err)
		}
		return inbox.MarkProcessed(ctx, consumer, e)
	}
}
