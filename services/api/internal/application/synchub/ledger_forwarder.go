package synchub

import (
	"context"
	"fmt"
	"strings"

	"PROVIO/api/internal/domain/ledger"
	syncdomain "PROVIO/api/internal/domain/synchronization"
)

// LedgerEventForwarder turns InventoryBalanceChanged outbox events into SyncHub
// inventory pushes. It is the outbox relay's consumer, so every committed
// ledger change reaches the channels even when the code path that wrote it did
// not call TriggerAutoInventorySync itself.
//
// Each event gets its own idempotency key, so a redelivered event (the relay is
// at-least-once) maps to the same job instead of a second push.
type LedgerEventForwarder struct {
	hub *Service
}

func NewLedgerEventForwarder(hub *Service) *LedgerEventForwarder {
	return &LedgerEventForwarder{hub: hub}
}

// Handle matches messaging.Dispatcher handlers. A returned error makes the
// relay retry the event with backoff.
func (f *LedgerEventForwarder) Handle(ctx context.Context, e syncdomain.Event) error {
	if f == nil || f.hub == nil || e.Type != ledger.EventBalanceChanged {
		return nil
	}
	merchantID := strings.TrimSpace(e.MerchantID)
	variantID, _ := e.Payload["variant_id"].(string)
	variantID = strings.TrimSpace(variantID)
	if merchantID == "" || variantID == "" {
		return nil // nothing to push; acknowledging keeps the outbox moving
	}
	if err := f.hub.enqueueAutoInventorySync(ctx, merchantID, []string{variantID}, ReasonLedgerEvent, "ledger|"+e.ID); err != nil {
		return fmt.Errorf("forward ledger event %s: %w", e.ID, err)
	}
	return nil
}

// PushVariants enqueues one push for many variants on behalf of the outbox
// backlog drain. key makes the job idempotent for that drain batch.
func (f *LedgerEventForwarder) PushVariants(ctx context.Context, merchantID string, variantIDs []string, key string) error {
	if f == nil || f.hub == nil {
		return nil
	}
	return f.hub.enqueueAutoInventorySync(ctx, merchantID, variantIDs, ReasonLedgerEvent, key)
}
