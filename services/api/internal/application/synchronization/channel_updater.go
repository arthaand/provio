package synchronization

import (
	"context"
	"errors"
	"log/slog"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/domain/ledger"
	syncdomain "sentrix/api/internal/domain/synchronization"
	"sentrix/api/internal/ports/repositories"
)

// ChannelUpdaterConsumer is the inbox consumer name of ChannelStockUpdater.
const ChannelUpdaterConsumer = "channel-stock-updater"

// ChannelStockUpdater reacts to ledger balance changes by queuing a stock push
// to the mapped channel ("Update Channel Stock" in the order flow). Events are
// deduplicated through the inbox; the push itself is idempotent as well.
type ChannelStockUpdater struct {
	sync   *Service
	inbox  repositories.InboxRepository
	logger *slog.Logger
}

func NewChannelStockUpdater(sync *Service, inbox repositories.InboxRepository, logger *slog.Logger) *ChannelStockUpdater {
	if logger == nil {
		logger = slog.Default()
	}
	return &ChannelStockUpdater{sync: sync, inbox: inbox, logger: logger}
}

func (u *ChannelStockUpdater) Handle(ctx context.Context, e syncdomain.Event) error {
	if e.Type != ledger.EventBalanceChanged {
		return nil
	}
	seen, err := u.inbox.Seen(ctx, ChannelUpdaterConsumer, e.ID)
	if err != nil {
		return err
	}
	if seen {
		return nil
	}
	sku, _ := e.Payload["sku"].(string)
	warehouse, _ := e.Payload["warehouse"].(string)

	res, err := u.sync.RequestStockPush(ctx, e.MerchantID, sku, warehouse, TriggerEvent)
	switch {
	case err == nil:
		u.logger.Info("channel push queued from ledger change", "event_id", e.ID, "sku", sku,
			"job_id", res.JobID, "requested_qty", res.RequestedQty, "created", res.Created)
	case errors.Is(err, repositories.ErrPrecondition), errors.Is(err, apperr.ErrInvalidInput):
		// Not mapped to a channel or no allocation: nothing to publish.
		u.logger.Info("ledger change not published to a channel", "event_id", e.ID, "sku", sku, "reason", err.Error())
	default:
		return err // the relay retries the event
	}
	return u.inbox.MarkProcessed(ctx, ChannelUpdaterConsumer, e)
}
