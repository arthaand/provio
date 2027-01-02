package affiliate

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5"

	dom "PROVIO/api/internal/domain/identity"
)

func (m *Module) Dashboard(ctx context.Context, partnerID string, days ...int) (DashboardStats, error) {
	_, _ = m.AutoApproveMaturedCommissions(ctx)
	trendDays := 14
	if len(days) > 0 && (days[0] == 7 || days[0] == 14 || days[0] == 30) {
		trendDays = days[0]
	}
	out := DashboardStats{
		DailyTrend:        []TrendPoint{},
		RecentReferrals:   []Referral{},
		RecentCommissions: []Commission{},
	}
	err := m.pool.QueryRow(ctx, `
		SELECT
			COALESCE((SELECT count(*) FROM affiliate.clicks WHERE partner_id = $1), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.referrals WHERE partner_id = $1), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.referrals WHERE partner_id = $1 AND status = 'SUBSCRIBED'), 0)::bigint,
			COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE partner_id = $1 AND status <> 'CANCELLED'), 0)::bigint,
			COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE partner_id = $1 AND status = 'PENDING'), 0)::bigint,
			COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE partner_id = $1 AND status IN ('APPROVED', 'PAID')), 0)::bigint,
			COALESCE((SELECT sum(amount) FROM affiliate.payouts WHERE partner_id = $1 AND status = 'PAID'), 0)::bigint,
			COALESCE((SELECT sum(amount) FROM affiliate.payouts WHERE partner_id = $1 AND status IN ('REQUESTED', 'PROCESSING', 'PAID')), 0)::bigint`,
		partnerID).Scan(
		&out.TotalClicks, &out.TotalReferrals, &out.ActiveSubscribers, &out.TotalCommission,
		&out.PendingCommission, &out.ApprovedBalance, &out.TotalPaidOut, &out.AvailableBalance,
	)
	if err != nil {
		return out, err
	}
	reserved := out.AvailableBalance
	out.AvailableBalance = out.ApprovedBalance - reserved
	if out.AvailableBalance < 0 {
		out.AvailableBalance = 0
	}

	refs, err := m.ListReferrals(ctx, partnerID, 5)
	if err == nil {
		out.RecentReferrals = refs
	}
	comms, err := m.ListCommissions(ctx, partnerID, 5)
	if err == nil {
		out.RecentCommissions = comms
	}
	trendRows, err := m.pool.Query(ctx, `
		WITH days AS (
			SELECT generate_series(
				CURRENT_DATE - ($2::int - 1),
				CURRENT_DATE,
				'1 day'::interval
			)::date AS d
		),
		c AS (
			SELECT (created_at AT TIME ZONE 'Asia/Jakarta')::date AS d, count(*)::bigint AS n
			FROM affiliate.clicks
			WHERE partner_id = $1 AND created_at >= (CURRENT_DATE - ($2::int - 1))::timestamptz
			GROUP BY 1
		),
		r AS (
			SELECT (created_at AT TIME ZONE 'Asia/Jakarta')::date AS d, count(*)::bigint AS n
			FROM affiliate.referrals
			WHERE partner_id = $1 AND created_at >= (CURRENT_DATE - ($2::int - 1))::timestamptz
			GROUP BY 1
		),
		m AS (
			SELECT (created_at AT TIME ZONE 'Asia/Jakarta')::date AS d, COALESCE(sum(commission_amount), 0)::bigint AS s
			FROM affiliate.commissions
			WHERE partner_id = $1 AND status <> 'CANCELLED' AND created_at >= (CURRENT_DATE - ($2::int - 1))::timestamptz
			GROUP BY 1
		)
		SELECT to_char(days.d, 'YYYY-MM-DD'),
		       COALESCE(c.n, 0)::bigint,
		       COALESCE(r.n, 0)::bigint,
		       COALESCE(m.s, 0)::bigint
		FROM days
		LEFT JOIN c ON c.d = days.d
		LEFT JOIN r ON r.d = days.d
		LEFT JOIN m ON m.d = days.d
		ORDER BY days.d ASC`, partnerID, trendDays)
	if err == nil {
		if pts, cerr := pgx.CollectRows(trendRows, pgx.RowToStructByPos[TrendPoint]); cerr == nil && pts != nil {
			out.DailyTrend = pts
		}
	}
	return out, nil
}

func (m *Module) ListReferrals(ctx context.Context, partnerID string, limit int) ([]Referral, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := m.pool.Query(ctx, `
		SELECT id::text, merchant_name, referred_email, status, created_at
		FROM affiliate.referrals WHERE partner_id = $1
		ORDER BY created_at DESC LIMIT $2`, partnerID, limit)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Referral])
	if items == nil {
		items = []Referral{}
	}
	return items, err
}

func (m *Module) ListCommissions(ctx context.Context, partnerID string, limit int) ([]Commission, error) {
	_, _ = m.AutoApproveMaturedCommissions(ctx)
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := m.pool.Query(ctx, `
		SELECT
			c.id::text,
			c.invoice_no,
			COALESCE(NULLIF(BTRIM(m.name), ''), NULLIF(BTRIM(r.merchant_name), ''), '-'),
			CASE
				WHEN c.status = 'CANCELLED' THEN 0
				WHEN c.referral_id IS NOT NULL THEN (
					SELECT count(*)::int
					FROM affiliate.commissions prev
					WHERE prev.referral_id = c.referral_id
					  AND prev.status <> 'CANCELLED'
					  AND (prev.created_at < c.created_at OR (prev.created_at = c.created_at AND prev.id <= c.id))
				)
				WHEN t.merchant_id IS NOT NULL THEN (
					SELECT count(*)::int
					FROM affiliate.commissions prev
					LEFT JOIN subscribe.transactions pt ON prev.invoice_no <> '' AND pt.invoice_no = prev.invoice_no
					WHERE prev.partner_id = c.partner_id
					  AND pt.merchant_id = t.merchant_id
					  AND prev.status <> 'CANCELLED'
					  AND (prev.created_at < c.created_at OR (prev.created_at = c.created_at AND prev.id <= c.id))
				)
				ELSE 1
			END::int,
			$3::int,
			c.gross_amount,
			c.commission_pct::float8,
			c.commission_amount,
			c.status,
			COALESCE(t.paid_at, t.created_at, c.created_at),
			c.created_at
		FROM affiliate.commissions c
		LEFT JOIN affiliate.referrals r ON r.id = c.referral_id
		LEFT JOIN subscribe.transactions t ON c.invoice_no <> '' AND t.invoice_no = c.invoice_no
		LEFT JOIN identity.merchants m ON m.id = COALESCE(r.merchant_id, t.merchant_id)
		WHERE c.partner_id = $1
		ORDER BY c.created_at DESC
		LIMIT $2`, partnerID, limit, MaxCommissionsPerMerchant)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Commission])
	if items == nil {
		items = []Commission{}
	}
	return items, err
}

func (m *Module) ListPayouts(ctx context.Context, partnerID string, limit int) ([]Payout, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := m.pool.Query(ctx, `
		SELECT id::text, amount, bank_name, bank_account_no, bank_account_holder, status, notes, requested_at, paid_at
		FROM affiliate.payouts WHERE partner_id = $1
		ORDER BY requested_at DESC LIMIT $2`, partnerID, limit)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Payout])
	if items == nil {
		items = []Payout{}
	}
	for i := range items {
		items[i].BankAccountNo = MaskAccountNo(m.openBankField(partnerID, items[i].BankAccountNo))
		items[i].BankAccountHolder = m.openBankField(partnerID, items[i].BankAccountHolder)
	}
	return items, err
}

func (m *Module) RevealPayoutBank(ctx context.Context, partnerID, payoutID string) (AdminRevealedBank, error) {
	var bankName, bankNoStored, bankHolderStored string
	err := m.pool.QueryRow(ctx, `
		SELECT bank_name, bank_account_no, bank_account_holder
		FROM affiliate.payouts
		WHERE id = $1 AND partner_id = $2`, payoutID, partnerID).
		Scan(&bankName, &bankNoStored, &bankHolderStored)
	if err != nil {
		if err == pgx.ErrNoRows {
			return AdminRevealedBank{}, invalid("Data penarikan tidak ditemukan.")
		}
		return AdminRevealedBank{}, err
	}
	m.logAudit(ctx, partnerID, "REVEAL_PAYOUT_BANK", map[string]any{
		"payout_id": payoutID,
	})
	return AdminRevealedBank{
		BankName:          bankName,
		BankAccountNo:     m.openBankField(partnerID, bankNoStored),
		BankAccountHolder: m.openBankField(partnerID, bankHolderStored),
	}, nil
}

func (m *Module) RequestPayout(ctx context.Context, partnerID string, amount int64, currentPassword string) (Payout, error) {
	if amount < MinPayoutAmount {
		return Payout{}, invalid(fmt.Sprintf("Minimal penarikan dana Rp %d.", MinPayoutAmount))
	}
	_, _ = m.AutoApproveMaturedCommissions(ctx)
	if currentPassword == "" {
		return Payout{}, invalid("Masukkan password saat ini untuk mengajukan pencairan dana.")
	}
	var out Payout
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var pwHash, bankName, bankNoStored, bankHolderStored string
		if err := tx.QueryRow(ctx, `
			SELECT password_hash, bank_name, bank_account_no, bank_account_holder
			FROM affiliate.partners WHERE id = $1 FOR UPDATE`, partnerID).
			Scan(&pwHash, &bankName, &bankNoStored, &bankHolderStored); err != nil {
			return err
		}
		ok, err := dom.VerifyPassword(currentPassword, pwHash)
		if err != nil || !ok {
			return invalid("Password saat ini tidak sesuai.")
		}
		bankNoPlain := m.openBankField(partnerID, bankNoStored)
		bankHolderPlain := m.openBankField(partnerID, bankHolderStored)
		if bankName == "" || bankNoPlain == "" || bankHolderPlain == "" {
			return invalid("Lengkapi data rekening bank di halaman Profil terlebih dahulu.")
		}
		bankNoEnc, err := m.sealBankField(partnerID, bankNoPlain)
		if err != nil {
			return err
		}
		bankHolderEnc, err := m.sealBankField(partnerID, bankHolderPlain)
		if err != nil {
			return err
		}
		var approved, reserved int64
		if err := tx.QueryRow(ctx, `
			SELECT
				COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE partner_id = $1 AND status IN ('APPROVED', 'PAID')), 0)::bigint,
				COALESCE((SELECT sum(amount) FROM affiliate.payouts WHERE partner_id = $1 AND status IN ('REQUESTED', 'PROCESSING', 'PAID')), 0)::bigint`,
			partnerID).Scan(&approved, &reserved); err != nil {
			return err
		}
		if approved-reserved < amount {
			return invalid("Saldo komisi tersedia tidak mencukupi untuk jumlah penarikan ini.")
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO affiliate.payouts (partner_id, amount, bank_name, bank_account_no, bank_account_holder)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id::text, amount, bank_name, bank_account_no, bank_account_holder, status, notes, requested_at, paid_at`,
			partnerID, amount, bankName, bankNoEnc, bankHolderEnc).
			Scan(&out.ID, &out.Amount, &out.BankName, &out.BankAccountNo, &out.BankAccountHolder,
				&out.Status, &out.Notes, &out.RequestedAt, &out.PaidAt); err != nil {
			return err
		}
		out.BankAccountNo = MaskAccountNo(bankNoPlain)
		out.BankAccountHolder = bankHolderPlain
		return nil
	})
	if err == nil {
		m.logAudit(ctx, partnerID, "REQUEST_PAYOUT", map[string]any{
			"payout_id": out.ID,
			"amount":    out.Amount,
			"bank_name": out.BankName,
		})
	}
	return out, err
}
