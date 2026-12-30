package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/domain/settlement"
)






// UnitemisedOrders returns Shopee orders of a shop whose deductions were stored before
// PROViO itemised them all, the least known and newest first, and marks them as tried for a day.
func (s *ChannelIntegrationStore) UnitemisedOrders(ctx context.Context, sellerID, channelAccountID string, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT f.id, o.external_order_sn, o.order_date
			FROM commerce.marketplace_fee_details f
			JOIN commerce.orders o ON o.id = f.order_id AND o.merchant_id = f.merchant_id
			WHERE f.merchant_id = $1 AND o.channel_account_id = $2::uuid AND f.shipping_program_fee IS NULL
			  AND LEFT(f.source_endpoint, 4) = 'get_' AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (f.itemise_tried_at IS NULL OR f.itemise_tried_at < now() - interval '1 day')
			ORDER BY (f.processing_fee IS NULL) DESC, o.order_date DESC LIMIT $3
		)
		UPDATE commerce.marketplace_fee_details f SET itemise_tried_at = now() FROM due WHERE f.id = due.id
		RETURNING due.external_order_sn`, sellerID, channelAccountID, limit)
	if err != nil {
		return nil, fmt.Errorf("unitemised orders: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// SaveSettlements replaces the deductions of orders already stored, and nothing else of them.
func (s *ChannelIntegrationStore) SaveSettlements(ctx context.Context, sellerID, channelAccountID string, orders []channelintegration.SyncedOrderInput) (int, error) {
	saved := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, o := range orders {
			var id string
			err := tx.QueryRow(ctx, `
				UPDATE commerce.marketplace_fee_details f
				SET source_endpoint = $4, commission_fee = $5, service_fee = $6, seller_transaction_fee = $7,
				    seller_discount = GREATEST(f.seller_discount, $8), shipping_fee = $9, shipping_rebate = $10, refund_amount = $11,
				    escrow_amount = $12, actual_payout_amount = $12, verification_status = 'CONFIRMED',
				    voucher_from_seller = $13, voucher_from_shopee = $14, coins = $15, buyer_paid_shipping_fee = $16, reverse_shipping_fee = $17,
				    processing_fee = $18, tax_withheld = $19, affiliate_fee = $20, ads_topup_fee = $21, shipping_program_fee = $22, synced_at = now()
				FROM commerce.orders o
				WHERE o.id = f.order_id AND o.merchant_id = $1 AND o.channel_account_id = $2::uuid AND o.external_order_sn = $3
				RETURNING f.order_id::text`,
				sellerID, channelAccountID, o.ExternalOrderSN, o.SourceEndpoint,
				maxFloat(0, o.CommissionFee), maxFloat(0, o.ServiceFee), maxFloat(0, o.SellerTransactionFee),
				maxFloat(0, o.SellerDiscount), maxFloat(0, o.ShippingFee), maxFloat(0, o.ShippingRebate), maxFloat(0, o.RefundAmount), o.EscrowAmount,
				o.VoucherFromSeller, o.VoucherFromShopee, o.Coins, o.BuyerPaidShippingFee, o.ReverseShippingFee,
				o.ProcessingFee, o.TaxWithheld, o.AffiliateFee, o.AdsTopUpFee, o.ShippingProgramFee).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("save settlement %s: %w", o.ExternalOrderSN, err)
			}
			if _, err := tx.Exec(ctx, settlement.BalanceSQL, sellerID, []string{id}); err != nil {
				return fmt.Errorf("balance settlement %s: %w", o.ExternalOrderSN, err)
			}
			saved++
		}
		return nil
	})
	return saved, err
}
