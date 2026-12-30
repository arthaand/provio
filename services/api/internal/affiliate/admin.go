package affiliate

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type AdminSummaryStats struct {
	TotalPartners     int64 `json:"total_partners"`
	ActivePartners    int64 `json:"active_partners"`
	TotalClicks       int64 `json:"total_clicks"`
	TotalReferrals    int64 `json:"total_referrals"`
	PendingCommission int64 `json:"pending_commission"`
	PendingPayouts    int64 `json:"pending_payouts"`
	PendingPayoutAmt  int64 `json:"pending_payout_amount"`
	TotalPaidOut      int64 `json:"total_paid_out"`
}

type AdminPartnerRow struct {
	ID                string     `json:"id"`
	Email             string     `json:"email"`
	FullName          string     `json:"full_name"`
	Phone             string     `json:"phone"`
	ReferralCode      string     `json:"referral_code"`
	CommissionPct     float64    `json:"commission_pct"`
	BankName          string     `json:"bank_name"`
	BankAccountNo     string     `json:"bank_account_no"`
	BankAccountHolder string     `json:"bank_account_holder"`
	Status            string     `json:"status"`
	TotalClicks       int64      `json:"total_clicks"`
	TotalReferrals    int64      `json:"total_referrals"`
	TotalCommission   int64      `json:"total_commission"`
	TotalPaidOut      int64      `json:"total_paid_out"`
	LastLoginAt       *time.Time `json:"last_login_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

type AdminRevealedBank struct {
	BankName          string `json:"bank_name"`
	BankAccountNo     string `json:"bank_account_no"`
	BankAccountHolder string `json:"bank_account_holder"`
}

type AdminCommissionRow struct {
	ID               string    `json:"id"`
	PartnerID        string    `json:"partner_id"`
	PartnerName      string    `json:"partner_name"`
	PartnerEmail     string    `json:"partner_email"`
	ReferralCode     string    `json:"referral_code"`
	InvoiceNo        string    `json:"invoice_no"`
	GrossAmount      int64     `json:"gross_amount"`
	CommissionPct    float64   `json:"commission_pct"`
	CommissionAmount int64     `json:"commission_amount"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
}

type AdminPayoutRow struct {
	ID                string     `json:"id"`
	PartnerID         string     `json:"partner_id"`
	PartnerName       string     `json:"partner_name"`
	PartnerEmail      string     `json:"partner_email"`
	Amount            int64      `json:"amount"`
	BankName          string     `json:"bank_name"`
	BankAccountNo     string     `json:"bank_account_no"`
	BankAccountHolder string     `json:"bank_account_holder"`
	Status            string     `json:"status"`
	Notes             string     `json:"notes"`
	RequestedAt       time.Time  `json:"requested_at"`
	PaidAt            *time.Time `json:"paid_at"`
}

func (m *Module) AdminSummary(ctx context.Context) (AdminSummaryStats, error) {
	_, _ = m.AutoApproveMaturedCommissions(ctx)
	var s AdminSummaryStats
	err := m.pool.QueryRow(ctx, `
		SELECT
			COALESCE((SELECT count(*) FROM affiliate.partners), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.partners WHERE status = 'ACTIVE'), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.clicks), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.referrals), 0)::bigint,
			COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE status = 'PENDING'), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.payouts WHERE status IN ('REQUESTED', 'PROCESSING')), 0)::bigint,
			COALESCE((SELECT sum(amount) FROM affiliate.payouts WHERE status IN ('REQUESTED', 'PROCESSING')), 0)::bigint,
			COALESCE((SELECT sum(amount) FROM affiliate.payouts WHERE status = 'PAID'), 0)::bigint`).
		Scan(&s.TotalPartners, &s.ActivePartners, &s.TotalClicks, &s.TotalReferrals,
			&s.PendingCommission, &s.PendingPayouts, &s.PendingPayoutAmt, &s.TotalPaidOut)
	return s, err
}

func (m *Module) AdminListPartners(ctx context.Context) ([]AdminPartnerRow, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT
			p.id::text, p.email, p.full_name, p.phone, p.referral_code, p.commission_pct::float8,
			p.bank_name, p.bank_account_no, p.bank_account_holder, p.status,
			COALESCE((SELECT count(*) FROM affiliate.clicks c WHERE c.partner_id = p.id), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.referrals r WHERE r.partner_id = p.id), 0)::bigint,
			COALESCE((SELECT sum(cm.commission_amount) FROM affiliate.commissions cm WHERE cm.partner_id = p.id AND cm.status <> 'CANCELLED'), 0)::bigint,
			COALESCE((SELECT sum(py.amount) FROM affiliate.payouts py WHERE py.partner_id = p.id AND py.status = 'PAID'), 0)::bigint,
			p.last_login_at, p.created_at
		FROM affiliate.partners p
		ORDER BY p.created_at DESC
		LIMIT 200`)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AdminPartnerRow])
	if items == nil {
		items = []AdminPartnerRow{}
	}
	for i := range items {
		items[i].BankAccountNo = MaskAccountNo(m.openBankField(items[i].ID, items[i].BankAccountNo))
		items[i].BankAccountHolder = m.openBankField(items[i].ID, items[i].BankAccountHolder)
	}
	return items, err
}

func (m *Module) AdminRevealPartnerBank(ctx context.Context, partnerID string) (AdminRevealedBank, error) {
	var pid, bankName, bankNoStored, bankHolderStored string
	err := m.pool.QueryRow(ctx, `
		SELECT id::text, bank_name, bank_account_no, bank_account_holder
		FROM affiliate.partners
		WHERE id = $1`, partnerID).
		Scan(&pid, &bankName, &bankNoStored, &bankHolderStored)
	if err != nil {
		if err == pgx.ErrNoRows {
			return AdminRevealedBank{}, invalid("Partner affiliate tidak ditemukan.")
		}
		return AdminRevealedBank{}, err
	}
	return AdminRevealedBank{
		BankName:          bankName,
		BankAccountNo:     m.openBankField(pid, bankNoStored),
		BankAccountHolder: m.openBankField(pid, bankHolderStored),
	}, nil
}

func (m *Module) AdminRevealPayoutBank(ctx context.Context, payoutID string) (AdminRevealedBank, error) {
	var pid, bankName, bankNoStored, bankHolderStored string
	err := m.pool.QueryRow(ctx, `
		SELECT partner_id::text, bank_name, bank_account_no, bank_account_holder
		FROM affiliate.payouts
		WHERE id = $1`, payoutID).
		Scan(&pid, &bankName, &bankNoStored, &bankHolderStored)
	if err != nil {
		if err == pgx.ErrNoRows {
			return AdminRevealedBank{}, invalid("Permintaan pencairan tidak ditemukan.")
		}
		return AdminRevealedBank{}, err
	}
	return AdminRevealedBank{
		BankName:          bankName,
		BankAccountNo:     m.openBankField(pid, bankNoStored),
		BankAccountHolder: m.openBankField(pid, bankHolderStored),
	}, nil
}

func (m *Module) AdminUpdatePartner(ctx context.Context, partnerID, status string, commissionPct float64) error {
	if status != "ACTIVE" && status != "SUSPENDED" {
		return invalid("Status partner harus ACTIVE atau SUSPENDED.")
	}
	if commissionPct < 0 || commissionPct > 100 {
		return invalid("Persentase komisi harus antara 0 sampai 100%.")
	}
	tag, err := m.pool.Exec(ctx, `
		UPDATE affiliate.partners
		SET status = $2, commission_pct = $3, updated_at = now()
		WHERE id = $1`, partnerID, status, commissionPct)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return invalid("Partner affiliate tidak ditemukan.")
	}
	if status == "SUSPENDED" {
		_, _ = m.pool.Exec(ctx, `DELETE FROM affiliate.sessions WHERE partner_id = $1`, partnerID)
	}
	return nil
}

func (m *Module) AdminListCommissions(ctx context.Context) ([]AdminCommissionRow, error) {
	_, _ = m.AutoApproveMaturedCommissions(ctx)
	rows, err := m.pool.Query(ctx, `
		SELECT
			cm.id::text, cm.partner_id::text, p.full_name, p.email, p.referral_code,
			cm.invoice_no, cm.gross_amount, cm.commission_pct::float8, cm.commission_amount,
			CASE WHEN cm.status = 'PAID' THEN 'APPROVED' ELSE cm.status END,
			cm.created_at
		FROM affiliate.commissions cm
		JOIN affiliate.partners p ON p.id = cm.partner_id
		ORDER BY cm.created_at DESC
		LIMIT 200`)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AdminCommissionRow])
	if items == nil {
		items = []AdminCommissionRow{}
	}
	return items, err
}

func (m *Module) AdminUpdateCommissionStatus(ctx context.Context, commissionID, status string) error {
	if status != "PENDING" && status != "APPROVED" && status != "CANCELLED" {
		return invalid("Status komisi harus PENDING, APPROVED, atau CANCELLED.")
	}
	tag, err := m.pool.Exec(ctx, `UPDATE affiliate.commissions SET status = $2 WHERE id = $1`, commissionID, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return invalid("Komisi tidak ditemukan.")
	}
	return nil
}

func (m *Module) AdminListPayouts(ctx context.Context) ([]AdminPayoutRow, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT
			py.id::text, py.partner_id::text, p.full_name, p.email,
			py.amount, py.bank_name, py.bank_account_no, py.bank_account_holder,
			py.status, py.notes, py.requested_at, py.paid_at
		FROM affiliate.payouts py
		JOIN affiliate.partners p ON p.id = py.partner_id
		ORDER BY py.requested_at DESC
		LIMIT 200`)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AdminPayoutRow])
	if items == nil {
		items = []AdminPayoutRow{}
	}
	for i := range items {
		items[i].BankAccountNo = MaskAccountNo(m.openBankField(items[i].PartnerID, items[i].BankAccountNo))
		items[i].BankAccountHolder = m.openBankField(items[i].PartnerID, items[i].BankAccountHolder)
	}
	return items, err
}

func (m *Module) AdminUpdatePayoutStatus(ctx context.Context, payoutID, status, notes string) error {
	if status != "REQUESTED" && status != "PROCESSING" && status != "PAID" && status != "REJECTED" {
		return invalid("Status pencairan tidak valid.")
	}
	var paidAtExpr string
	if status == "PAID" {
		paidAtExpr = "now()"
	} else {
		paidAtExpr = "paid_at"
	}
	query := fmt.Sprintf(`UPDATE affiliate.payouts SET status = $2, notes = $3, paid_at = %s WHERE id = $1`, paidAtExpr)
	tag, err := m.pool.Exec(ctx, query, payoutID, status, notes)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return invalid("Permintaan pencairan tidak ditemukan.")
	}
	return nil
}
