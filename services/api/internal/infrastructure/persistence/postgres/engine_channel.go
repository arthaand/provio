package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/ledger"
	"sentrix/api/internal/ports/repositories"
)

// openChannelBalance gives a variant first seen in a channel catalog its
// opening stock through the Inventory Engine (audit F-06). It creates the
// balance row and, when qty > 0 and the balance has no movement yet, posts one
// OPENING_BALANCE entry. An existing balance is never changed: later channel
// differences are INVENTORY_MISMATCH conflicts (see recordInventoryMismatch).
func openChannelBalance(ctx context.Context, tx pgx.Tx, merchantID, warehouseID, variantID string, qty int,
	referenceType, referenceID, idempotencyKey, reason string) error {
	lb, err := lockBalance(ctx, tx, merchantID, balanceKey{warehouseID, variantID})
	if err != nil {
		return err
	}
	if qty <= 0 || lb.bal.Version > 0 {
		return nil
	}
	_, err = postInTx(ctx, tx, merchantID, []repositories.MovementInput{{
		WarehouseID: warehouseID, VariantID: variantID, Type: ledger.OpeningBalance, Quantity: qty,
		Deltas:        ledger.Deltas{OnHand: qty},
		ReferenceType: referenceType, ReferenceID: truncateStr(referenceID, 95), IdempotencyKey: idempotencyKey,
		ActorType: "CHANNEL", Reason: reason,
	}}, nil)
	return err
}
