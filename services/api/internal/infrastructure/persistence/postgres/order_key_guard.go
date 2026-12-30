package postgres

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"
)

// orderTenantGuardSQL restricts every orders upsert so ON CONFLICT never
// rewrites a row owned by another merchant. Append it after the DO UPDATE SET
// list. When it blocks the update, RETURNING yields no row (pgx.ErrNoRows).
const orderTenantGuardSQL = `
				WHERE orders.merchant_id = EXCLUDED.merchant_id`

// orderFreshTenantGuardSQL is orderTenantGuardSQL plus the event-order guard:
// a snapshot older than the stored one (external_update_time) never
// overwrites it. RETURNING then yields no row; callers skip the order.
const orderFreshTenantGuardSQL = `
				WHERE orders.merchant_id = EXCLUDED.merchant_id
				  AND (EXCLUDED.external_update_time IS NULL OR orders.external_update_time IS NULL
				       OR EXCLUDED.external_update_time >= orders.external_update_time)`

// isOrderKeyCollision reports whether an upsert ... RETURNING returned no row
// because orderTenantGuardSQL blocked it: the (sales_channel_id,
// external_order_sn) key already belongs to another merchant.
func isOrderKeyCollision(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// logOrderKeyCollision records a skipped order. The batch continues; failing
// it would block every other order of the merchant.
func logOrderKeyCollision(channel, externalOrderSN, merchantID string) {
	slog.Default().Warn("order key owned by another merchant; order skipped",
		"event", "order_key_collision", "channel", channel,
		"external_order_sn", externalOrderSN, "merchant_id", merchantID)
}

// warnIfOrderOwnedElsewhere is for upserts whose WHERE clause also skips stale
// snapshots: it logs a collision only when the key belongs to another merchant.
func warnIfOrderOwnedElsewhere(ctx context.Context, tx pgx.Tx, salesChannelID, externalOrderSN, merchantID, channel string) {
	var owner string
	if err := tx.QueryRow(ctx, `
		SELECT merchant_id::text FROM orders
		WHERE sales_channel_id = $1 AND external_order_sn = $2`,
		salesChannelID, externalOrderSN).Scan(&owner); err == nil && owner != merchantID {
		logOrderKeyCollision(channel, externalOrderSN, merchantID)
	}
}
