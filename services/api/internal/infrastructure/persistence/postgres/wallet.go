package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/channelintegration"
)

// WalletCoverage returns the period whose balance movements are stored; zero when none.
func (s *ChannelIntegrationStore) WalletCoverage(ctx context.Context, channelAccountID string) (from, to time.Time, err error) {
	var a, b *time.Time
	err = s.pool.QueryRow(ctx, `SELECT synced_from, synced_to FROM finance.wallet_sync WHERE channel_account_id = $1::uuid`, channelAccountID).Scan(&a, &b)
	if errors.Is(err, pgx.ErrNoRows) {
		return from, to, nil
	}
	if a != nil && b != nil {
		from, to = *a, *b
	}
	return from, to, err
}

// SaveWallet replaces the movements between from and to with moves: Shopee gives them no
// id, so a period is always stored as a whole.
func (s *ChannelIntegrationStore) SaveWallet(ctx context.Context, sellerID, channelAccountID string, from, to time.Time, moves []channelintegration.WalletMovement) error {
	from, to = from.Truncate(time.Second), to.Truncate(time.Second) // as Shopee was asked
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One writer per shop: the API and the worker can both poll.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('wallet:' || $1, 0))`, channelAccountID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM finance.wallet_transactions WHERE channel_account_id = $1::uuid AND occurred_at BETWEEN $2 AND $3`, channelAccountID, from, to); err != nil {
			return fmt.Errorf("replace wallet: %w", err)
		}
		rows := make([][]any, 0, len(moves))
		for i, m := range moves {
			if m.At.Before(from) || m.At.After(to) {
				continue // outside what is being replaced: stored with its own period
			}
			var withdrawal *int64
			if m.WithdrawalID != 0 {
				withdrawal = &m.WithdrawalID
			}
			rows = append(rows, []any{sellerID, channelAccountID, m.At, i, m.Category, truncateStr(m.Type, 60), truncateStr(m.Tab, 60), truncateStr(m.Status, 20), m.Amount, m.Effective,
				m.Balance, truncateStr(m.OrderSN, 120), truncateStr(m.RefundSN, 120), withdrawal, truncateStr(m.Title, 300), truncateStr(m.Reason, 500)})
		}
		b := &pgx.Batch{}
		for _, r := range rows {
			b.Queue(`INSERT INTO finance.wallet_transactions (merchant_id, channel_account_id, occurred_at, seq, category, type, tab, status, amount, effective,
				balance_after, order_sn, refund_sn, withdrawal_id, title, reason) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`, r...)
		}
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return fmt.Errorf("store wallet: %w", err)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO finance.wallet_sync (channel_account_id, merchant_id, synced_from, synced_to) VALUES ($1::uuid, $2::uuid, $3, $4)
			ON CONFLICT (channel_account_id) DO UPDATE SET synced_from = LEAST(wallet_sync.synced_from, EXCLUDED.synced_from),
			       synced_to = GREATEST(wallet_sync.synced_to, EXCLUDED.synced_to), updated_at = now()`, channelAccountID, sellerID, from, to)
		return err
	})
}

// FinishWallet notes how a sync ended, and asks Shopee again (at most daily) for the
// deductions of orders that were paid another amount than stored.
func (s *ChannelIntegrationStore) FinishWallet(ctx context.Context, sellerID, channelAccountID string, pending *float64, syncErr error) error {
	msg := ""
	if syncErr != nil {
		msg = truncateStr(syncErr.Error(), 500)
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO finance.wallet_sync (channel_account_id, merchant_id, pending_income, last_error) VALUES ($1::uuid, $2::uuid, $3, $4)
		ON CONFLICT (channel_account_id) DO UPDATE SET pending_income = COALESCE(EXCLUDED.pending_income, wallet_sync.pending_income),
		       last_error = EXCLUDED.last_error, updated_at = now()`, channelAccountID, sellerID, pending, msg); err != nil || syncErr != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE commerce.marketplace_fee_details f SET shipping_program_fee = NULL
		FROM (
			SELECT o.id, SUM(w.amount) AS received
			FROM finance.wallet_transactions w JOIN commerce.orders o ON o.merchant_id = w.merchant_id AND o.channel_account_id = w.channel_account_id AND o.external_order_sn = w.order_sn
			WHERE w.channel_account_id = $1::uuid AND w.category = 'ORDER' AND w.effective AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			GROUP BY o.id
		) paid
		WHERE f.order_id = paid.id AND f.shipping_program_fee IS NOT NULL AND ABS(paid.received - COALESCE(f.escrow_amount, 0)) > 1
		  AND (f.itemise_tried_at IS NULL OR f.itemise_tried_at < now() - interval '1 day')`, channelAccountID)
	return err
}
