package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/channelintegration"
	"sentrix/api/internal/domain/settlement"
)

//go:embed settlement_0062.sql
var settlementSchemaSQL string

//go:embed wallet_0064.sql
var walletSchemaSQL string

//go:embed wallet_0065.sql
var walletCategoriesSQL string

//go:embed settlement_0063.sql
var shippingProgramSchemaSQL string

// EnsureSettlementSchema applies migrations 0062 to 0065 once. The API and the worker
// start together, so the second waits for the first.
func EnsureSettlementSchema(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('schema:settlement', 0))`); err != nil {
			return err
		}
		for _, m := range []struct{ column, sql string }{{"processing_fee", settlementSchemaSQL}, {"shipping_program_fee", shippingProgramSchemaSQL}} {
			var done bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'inventory' AND table_name = 'marketplace_fee_details' AND column_name = $1)`, m.column).Scan(&done); err != nil {
				return err
			}
			if done {
				continue
			}
			if _, err := tx.Exec(ctx, m.sql); err != nil {
				return err
			}
		}
		var wallet bool
		if err := tx.QueryRow(ctx, `SELECT to_regclass('finance.wallet_sync') IS NOT NULL`).Scan(&wallet); err != nil {
			return err
		}
		if !wallet {
			if _, err := tx.Exec(ctx, walletSchemaSQL); err != nil {
				return err
			}
		}
		var categories bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'finance.wallet_transactions'::regclass
			AND conname = 'wallet_transactions_category_check' AND pg_get_constraintdef(oid) LIKE '%ADVANCE%')`).Scan(&categories); err != nil || categories {
			return err
		}
		_, err := tx.Exec(ctx, walletCategoriesSQL)
		return err
	})
}

// UnitemisedOrders returns Shopee orders of a shop whose deductions were stored before
// PROViO itemised them all, the least known and newest first, and marks them as tried for a day.
func (s *ShopeeIntegrationStore) UnitemisedOrders(ctx context.Context, sellerID, channelAccountID string, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT f.id, o.external_order_sn, o.order_date
			FROM inventory.marketplace_fee_details f
			JOIN inventory.orders o ON o.id = f.order_id AND o.merchant_id = f.merchant_id
			WHERE f.merchant_id = $1 AND o.channel_account_id = $2::uuid AND f.shipping_program_fee IS NULL
			  AND LEFT(f.source_endpoint, 4) = 'get_' AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (f.itemise_tried_at IS NULL OR f.itemise_tried_at < now() - interval '1 day')
			ORDER BY (f.processing_fee IS NULL) DESC, o.order_date DESC LIMIT $3
		)
		UPDATE inventory.marketplace_fee_details f SET itemise_tried_at = now() FROM due WHERE f.id = due.id
		RETURNING due.external_order_sn`, sellerID, channelAccountID, limit)
	if err != nil {
		return nil, fmt.Errorf("unitemised orders: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// SaveSettlements replaces the deductions of orders already stored, and nothing else of them.
func (s *ShopeeIntegrationStore) SaveSettlements(ctx context.Context, sellerID, channelAccountID string, orders []channelintegration.SyncedOrderInput) (int, error) {
	saved := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, o := range orders {
			var id string
			err := tx.QueryRow(ctx, `
				UPDATE inventory.marketplace_fee_details f
				SET source_endpoint = $4, commission_fee = $5, service_fee = $6, seller_transaction_fee = $7,
				    seller_discount = GREATEST(f.seller_discount, $8), shipping_fee = $9, shipping_rebate = $10, refund_amount = $11,
				    escrow_amount = $12, actual_payout_amount = $12, verification_status = 'CONFIRMED',
				    voucher_from_seller = $13, voucher_from_shopee = $14, coins = $15, buyer_paid_shipping_fee = $16, reverse_shipping_fee = $17,
				    processing_fee = $18, tax_withheld = $19, affiliate_fee = $20, ads_topup_fee = $21, shipping_program_fee = $22, synced_at = now()
				FROM inventory.orders o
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
