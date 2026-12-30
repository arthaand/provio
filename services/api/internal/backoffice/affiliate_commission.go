package backoffice

import (
	"context"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
)

const maxAffiliateRecurringCommissions = 50

// commissionSubtotal returns the pre-tax subtotal used as the affiliate
// commission base. When a checkout invoice includes PPN 11%, it strips the VAT
// component so commissions are calculated from the subtotal rather than total.
func commissionSubtotal(amount int64, description string) int64 {
	if amount <= 0 {
		return 0
	}
	if strings.Contains(strings.ToLower(description), "ppn 11%") {
		return int64(math.Round(float64(amount) / (1.0 + PPNRate)))
	}
	return amount
}

// recordAffiliateCommission records a PENDING affiliate commission for a paid
// merchant invoice when the merchant was referred by an active affiliate
// partner. It is idempotent per invoice_no, capped at 50 recurring commissions
// per referral/merchant, and upgrades referral status to SUBSCRIBED.
func recordAffiliateCommission(ctx context.Context, tx pgx.Tx, merchantID, invoiceNo string, grossAmount int64) error {
	merchantID = strings.TrimSpace(merchantID)
	invoiceNo = strings.TrimSpace(invoiceNo)
	if merchantID == "" || invoiceNo == "" || grossAmount <= 0 {
		return nil
	}

	// Serialize concurrent commission inserts for the same referred merchant so
	// the 50x per-merchant recurring cap can never be exceeded under race conditions.
	var referralID string
	err := tx.QueryRow(ctx, `
		SELECT id::text
		FROM affiliate.referrals
		WHERE merchant_id = $1::uuid
		FOR UPDATE`, merchantID).Scan(&referralID)
	if err != nil {
		// Merchant was not referred by an affiliate: nothing to record.
		return nil
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO affiliate.commissions (
			partner_id,
			referral_id,
			invoice_no,
			gross_amount,
			commission_pct,
			commission_amount,
			status
		)
		SELECT
			r.partner_id,
			r.id,
			$2,
			$3::bigint,
			p.commission_pct,
			ROUND(($3::numeric * p.commission_pct) / 100.0)::bigint,
			'PENDING'
		FROM affiliate.referrals r
		JOIN affiliate.partners p ON p.id = r.partner_id
		WHERE r.id = $1::uuid
		  AND p.status = 'ACTIVE'
		  AND p.commission_pct > 0
		  AND NOT EXISTS (
			SELECT 1 FROM affiliate.commissions c
			WHERE c.invoice_no = $2
		  )
		  AND (
			SELECT count(*) FROM affiliate.commissions c
			WHERE c.referral_id = r.id
			  AND c.status <> 'CANCELLED'
		  ) < $4`,
		referralID, invoiceNo, grossAmount, maxAffiliateRecurringCommissions)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		_, _ = tx.Exec(ctx, `
			UPDATE affiliate.referrals
			SET status = 'SUBSCRIBED', updated_at = now()
			WHERE merchant_id = $1::uuid AND status = 'REGISTERED'`, merchantID)
	}
	return nil
}

// cancelAffiliateCommissionOnRefund cancels any unpaid affiliate commission
// tied to a refunded or charged-back invoice so refunded orders cannot be paid out.
func cancelAffiliateCommissionOnRefund(ctx context.Context, tx pgx.Tx, invoiceNo string) error {
	invoiceNo = strings.TrimSpace(invoiceNo)
	if invoiceNo == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE affiliate.commissions
		SET status = 'CANCELLED'
		WHERE invoice_no = $1 AND status IN ('PENDING', 'APPROVED')`, invoiceNo)
	return err
}

// clawbackRefundedTokens deducts up to `tokens` from the merchant's wallet when
// a previously applied top-up or combo invoice is refunded/charged back. It is
// idempotent per (merchant_id, reference=invoiceNo) and never makes balance < 0.
func clawbackRefundedTokens(ctx context.Context, tx pgx.Tx, merchantID string, tokens int64, invoiceNo, notes, by string) (int64, error) {
	merchantID = strings.TrimSpace(merchantID)
	invoiceNo = strings.TrimSpace(invoiceNo)
	if merchantID == "" || invoiceNo == "" || tokens <= 0 {
		return 0, nil
	}
	var alreadyClawedBack bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM subscribe.token_ledger
			WHERE merchant_id = $1 AND activity = 'REFUND' AND reference = $2
		)`, merchantID, invoiceNo).Scan(&alreadyClawedBack); err != nil {
		return 0, err
	}
	if alreadyClawedBack {
		return 0, nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO subscribe.token_wallets (merchant_id) VALUES ($1) ON CONFLICT DO NOTHING`, merchantID); err != nil {
		return 0, err
	}
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT balance FROM subscribe.token_wallets WHERE merchant_id = $1 FOR UPDATE`, merchantID).Scan(&balance); err != nil {
		return 0, err
	}
	deduct := tokens
	if balance < deduct {
		deduct = balance
	}
	if deduct <= 0 {
		return 0, nil
	}
	if _, err := changeTokens(ctx, tx, merchantID, -deduct, "REFUND", invoiceNo, notes, by); err != nil {
		return 0, err
	}
	return deduct, nil
}
