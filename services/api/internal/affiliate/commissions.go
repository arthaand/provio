package affiliate

import (
	"context"
	_ "embed"
	"log/slog"
	"strings"
	"time"
)

func (m *Module) RecordClick(ctx context.Context, code, ipHash, userAgent, landingPath string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return invalid("Kode referral wajib diisi.")
	}
	landingPath = strings.TrimSpace(landingPath)
	if landingPath == "" {
		landingPath = "/"
	}
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	if len(landingPath) > 300 {
		landingPath = landingPath[:300]
	}
	// Server-side click deduplication: max 1 counted click per partner + IP hash per hour.
	_, err := m.pool.Exec(ctx, `
		INSERT INTO affiliate.clicks (partner_id, referral_code, ip_hash, user_agent, landing_path)
		SELECT p.id, p.referral_code, $2, $3, $4
		FROM affiliate.partners p
		WHERE p.referral_code = $1 AND p.status = 'ACTIVE'
		  AND NOT EXISTS (
			SELECT 1 FROM affiliate.clicks c
			WHERE c.partner_id = p.id
			  AND c.ip_hash = $2
			  AND c.created_at > now() - interval '1 hour'
		  )`,
		code, ipHash, userAgent, landingPath)
	return err
}

// RecordReferralByCode attributes a newly registered merchant to an active
// affiliate partner. It is idempotent (merchant_id is UNIQUE), ignores
// self-referrals, and only attributes merchants created within the last 15
// minutes so existing returning accounts cannot be retroactively attributed.
func (m *Module) RecordReferralByCode(ctx context.Context, code, merchantID, merchantName, referredEmail string) (bool, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	merchantID = strings.TrimSpace(merchantID)
	merchantName = strings.TrimSpace(merchantName)
	referredEmail = strings.ToLower(strings.TrimSpace(referredEmail))
	if code == "" || merchantID == "" {
		return false, nil
	}
	tag, err := m.pool.Exec(ctx, `
		INSERT INTO affiliate.referrals (partner_id, merchant_id, merchant_name, referred_email, status)
		SELECT
			p.id,
			$2::uuid,
			COALESCE(NULLIF($3, ''), m.name, ''),
			$4,
			'REGISTERED'
		FROM affiliate.partners p
		JOIN identity.merchants m ON m.id = $2::uuid
		WHERE p.referral_code = $1
		  AND p.status = 'ACTIVE'
		  AND m.created_at > now() - interval '15 minutes'
		  AND ($4 = '' OR lower(p.email) <> $4)
		ON CONFLICT (merchant_id) DO NOTHING`,
		code, merchantID, merchantName, referredEmail)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// AutoApproveMaturedCommissions promotes PENDING commissions older than 24
// hours (PROViO's refund window) from ACTIVE partners to APPROVED.
//
// Before approving:
//   - For payment_provider = 'MIDTRANS': calls m.paymentVerifier (live Midtrans
//     GET /v2/{invoice_no}/status via RefreshPayment). If Midtrans confirms PAID,
//     the commission becomes APPROVED. If Midtrans reports refund/chargeback/
//     cancel/expire/deny, RefreshPayment rolls back the transaction and the
//     commission is marked CANCELLED. If Midtrans is unreachable/timeout/auth
//     error, the commission stays PENDING (fail-safe) and retries later.
//   - For manual Backoffice transactions (TRANSFER, etc.): verifies status in
//     subscribe.transactions (PAID -> APPROVED; REFUNDED/CANCELLED/FAILED -> CANCELLED).
func (m *Module) AutoApproveMaturedCommissions(ctx context.Context) (int64, error) {
	if m == nil || m.pool == nil {
		return 0, nil
	}
	m.autoApproveMu.Lock()
	defer m.autoApproveMu.Unlock()

	type candidate struct {
		id         string
		invoiceNo  string
		txExists   bool
		txProvider string
		txStatus   string
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			c.id::text,
			c.invoice_no,
			(t.id IS NOT NULL),
			UPPER(COALESCE(t.payment_provider, '')),
			UPPER(COALESCE(t.status, ''))
		FROM affiliate.commissions c
		JOIN affiliate.partners p ON p.id = c.partner_id
		LEFT JOIN subscribe.transactions t ON c.invoice_no <> '' AND t.invoice_no = c.invoice_no
		WHERE c.status = 'PENDING'
		  AND c.created_at <= now() - interval '24 hours'
		  AND p.status = 'ACTIVE'
		ORDER BY c.created_at ASC
		LIMIT 50`)
	if err != nil {
		return 0, err
	}
	var items []candidate
	for rows.Next() {
		var it candidate
		if scanErr := rows.Scan(&it.id, &it.invoiceNo, &it.txExists, &it.txProvider, &it.txStatus); scanErr != nil {
			rows.Close()
			return 0, scanErr
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}

	now := time.Now()
	var approved int64

	for _, it := range items {
		if ctx.Err() != nil {
			break
		}

		if it.txExists && it.txProvider == "MIDTRANS" {
			if m.paymentVerifier == nil {
				// Fail-safe: never blindly approve a Midtrans invoice without gateway verification.
				continue
			}
			if nextTry, ok := m.verifyRetryAt[it.invoiceNo]; ok && now.Before(nextTry) {
				continue
			}

			vctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			liveStatus, vErr := m.paymentVerifier(vctx, it.invoiceNo)
			cancel()
			if vErr != nil {
				// Fail-safe on timeout / network / 401 auth error: hold as PENDING and retry later.
				m.verifyRetryAt[it.invoiceNo] = now.Add(5 * time.Minute)
				slog.Default().Warn("affiliate midtrans pre-approval check failed; keeping PENDING",
					"commission_id", it.id, "invoice_no", it.invoiceNo, "err", vErr)
				continue
			}
			delete(m.verifyRetryAt, it.invoiceNo)

			switch strings.ToUpper(strings.TrimSpace(liveStatus)) {
			case "PAID":
				tag, uErr := m.pool.Exec(ctx, `
					UPDATE affiliate.commissions
					SET status = 'APPROVED'
					WHERE id = $1 AND status = 'PENDING'`, it.id)
				if uErr == nil && tag.RowsAffected() > 0 {
					approved++
				}
			case "REFUNDED", "CANCELLED", "FAILED":
				// RefreshPayment already cancels commissions on PAID->REFUNDED; ensure any
				// cancel/expire/deny status also marks the commission CANCELLED.
				_, _ = m.pool.Exec(ctx, `
					UPDATE affiliate.commissions
					SET status = 'CANCELLED'
					WHERE id = $1 AND status = 'PENDING'`, it.id)
			default:
				// Still PENDING at Midtrans: hold as PENDING.
			}
			continue
		}

		// Manual Backoffice transaction (TRANSFER, etc.) or standalone legacy commission.
		if it.txExists {
			switch it.txStatus {
			case "PAID":
				tag, uErr := m.pool.Exec(ctx, `
					UPDATE affiliate.commissions
					SET status = 'APPROVED'
					WHERE id = $1 AND status = 'PENDING'`, it.id)
				if uErr == nil && tag.RowsAffected() > 0 {
					approved++
				}
			case "REFUNDED", "CANCELLED", "FAILED":
				_, _ = m.pool.Exec(ctx, `
					UPDATE affiliate.commissions
					SET status = 'CANCELLED'
					WHERE id = $1 AND status = 'PENDING'`, it.id)
			default:
				// Still PENDING: leave as PENDING.
			}
			continue
		}

		// Commission without a subscribe.transactions row: approve once 24h hold passes.
		tag, uErr := m.pool.Exec(ctx, `
			UPDATE affiliate.commissions
			SET status = 'APPROVED'
			WHERE id = $1 AND status = 'PENDING'`, it.id)
		if uErr == nil && tag.RowsAffected() > 0 {
			approved++
		}
	}

	return approved, nil
}

// StartAutoApprovalLoop runs AutoApproveMaturedCommissions at startup and every
// 15 minutes until ctx is cancelled.
func (m *Module) StartAutoApprovalLoop(ctx context.Context, logger *slog.Logger) {
	if m == nil || m.pool == nil {
		return
	}
	run := func() {
		cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		n, err := m.AutoApproveMaturedCommissions(cctx)
		if err != nil {
			if logger != nil && ctx.Err() == nil {
				logger.Warn("affiliate commission auto-approval failed", "err", err)
			}
			return
		}
		if n > 0 && logger != nil {
			logger.Info("affiliate commissions auto-approved after 24h hold", "count", n)
		}
	}
	go func() {
		run()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}
