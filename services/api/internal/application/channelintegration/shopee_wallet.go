package channelintegration

import (
	"context"
	"strings"
	"time"

	"sentrix/api/internal/infrastructure/providers/shopee"
)

// WalletMovement is one movement of a shop's seller balance, ready to store.
type WalletMovement struct {
	shopee.WalletTransaction
	Category  string
	Effective bool // moves the balance
}

const (
	walletHistory = 120 * 24 * time.Hour // how far back balances are loaded
	walletOverlap = 3 * 24 * time.Hour   // read again: a withdrawal can still fail
	walletOlder   = 3                    // older windows per poll
)

// walletMovement sorts a transaction: which kind of money it is, and whether it counts.
func walletMovement(t shopee.WalletTransaction) WalletMovement {
	m := WalletMovement{WalletTransaction: t, Category: "OTHER", Effective: t.Status != "FAILED"}
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(t.Type, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("WITHDRAWAL") || t.Tab == "wallet_withdrawals":
		m.Category = "WITHDRAWAL"
		// The money left the balance when the withdrawal was created.
		m.Effective = m.Effective && !has("WITHDRAWAL_COMPLETED")
	case has("FAST_ESCROW") && (t.Tab == "quick_funds" || t.OrderSN == ""):
		// "Dana Cepat": paid in advance for many orders, then taken back from the payout
		// of each. The payout itself is booked in full.
		m.Category = "ADVANCE"
	case t.Tab == "seller_loan" || t.Tab == "corporate_loan":
		m.Category = "LOAN"
	case t.Tab == "wallet_wallet_payment":
		m.Category = "PAYMENT"
	case has("PAID_ADS"):
		m.Category = "ADS"
	case has("AFFILIATE", "AMS_COMMISSION"):
		m.Category = "AFFILIATE"
	case has("ADJUSTMENT", "FSF_COST") || t.Tab == "wallet_adjustment_filter":
		m.Category = "ADJUSTMENT"
	case has("ESCROW") || t.Tab == "wallet_order_income" || t.Tab == "wallet_refund_from_order":
		m.Category = "ORDER"
	}
	return m
}

// syncWallet stores the latest movements of a shop's balance and some older ones, until
// walletHistory is covered. Its failures do not hold up the orders.
func (s *Service) syncWallet(ctx context.Context, sellerID string, shop shopeeShop, now time.Time) {
	account := shop.acc.ChannelAccountID
	err := func() error {
		from, to, err := s.repo.WalletCoverage(ctx, account)
		if err != nil {
			return err
		}
		load := func(a, b time.Time) error {
			list, err := shop.client.WalletTransactions(ctx, shop.auth, a, b)
			if err != nil {
				return err
			}
			moves := make([]WalletMovement, len(list))
			for i, t := range list {
				moves[i] = walletMovement(t)
			}
			return s.repo.SaveWallet(ctx, sellerID, account, a, b, moves)
		}
		// Newest first. After a long stop the gap is closed window by window.
		start := now.Add(-shopee.WalletWindow + time.Hour)
		if !to.IsZero() {
			start = to.Add(-walletOverlap)
			if start.Before(from) {
				start = from
			}
		}
		for start.Before(now) {
			end := start.Add(shopee.WalletWindow - time.Hour)
			if end.After(now) {
				end = now
			}
			if err := load(start, end); err != nil {
				return err
			}
			if from.IsZero() {
				from = start
			}
			start = end.Add(time.Second)
		}
		for range walletOlder {
			oldest := now.Add(-walletHistory)
			if !from.After(oldest) {
				break
			}
			older := from.Add(-shopee.WalletWindow + time.Hour)
			if older.Before(oldest) {
				older = oldest
			}
			if err := load(older, from.Add(-time.Second)); err != nil {
				return err
			}
			from = older
		}
		return nil
	}()
	var pending *float64
	if err == nil {
		if v, perr := shop.client.PendingIncome(ctx, shop.auth); perr == nil {
			pending = &v
		}
	} else {
		s.logger.Warn("shopee wallet not synced", "account_id", account, "err", err)
	}
	if err := s.repo.FinishWallet(ctx, sellerID, account, pending, err); err != nil {
		s.logger.Warn("shopee wallet state not saved", "account_id", account, "err", err)
	}
}
