package finance

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (m *Module) CreateLiability(ctx context.Context, sc Scope, actorID string, req UpsertLiabilityRequest) (*LiabilityItem, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.LiabilityClass = strings.ToUpper(strings.TrimSpace(req.LiabilityClass))
	req.LiabilityType = strings.ToUpper(strings.TrimSpace(req.LiabilityType))
	req.Category = strings.TrimSpace(req.Category)
	if req.Name == "" || req.Category == "" || req.OriginalAmount <= 0 {
		return nil, fmt.Errorf("%w: nama kewajiban, kategori, dan nominal wajib diisi", ErrInvalidInput)
	}
	if req.LiabilityClass != "CURRENT" && req.LiabilityClass != "NON_CURRENT" {
		if req.LiabilityType == "LONG_TERM" || req.LiabilityType == "LOAN" {
			req.LiabilityClass = "NON_CURRENT"
		} else {
			req.LiabilityClass = "CURRENT"
		}
	}
	if req.IssueDate == "" {
		req.IssueDate = time.Now().Format("2006-01-02")
	}
	if req.DueDate == "" {
		req.DueDate = time.Now().AddDate(0, 1, 0).Format("2006-01-02")
	}
	if req.InterestMethod == "" {
		req.InterestMethod = "NONE"
	}
	if req.Priority == "" {
		req.Priority = "MEDIUM"
	}
	if req.Status == "" {
		req.Status = "APPROVED"
	}
	if req.PaymentFrequency == "" {
		req.PaymentFrequency = "MONTHLY"
	}
	if strings.TrimSpace(req.LiabilityCode) == "" {
		req.LiabilityCode = fmt.Sprintf("LIA-%s-%04d", time.Now().Format("200601"), time.Now().UnixNano()%10000)
	}

	// Calculate monthly installment if loan/long-term with tenure
	var monthlyInst float64
	if req.TenureMonths > 0 {
		rMonthly := (req.InterestRate / 100.0) / 12.0
		switch req.InterestMethod {
		case "ANNUITY", "FIXED":
			if rMonthly > 0 {
				factor := math.Pow(1+rMonthly, float64(req.TenureMonths))
				monthlyInst = req.OriginalAmount * (rMonthly * factor) / (factor - 1)
			} else {
				monthlyInst = req.OriginalAmount / float64(req.TenureMonths)
			}
		case "FLAT":
			monthlyInst = (req.OriginalAmount / float64(req.TenureMonths)) + (req.OriginalAmount * rMonthly)
		case "EFFECTIVE":
			monthlyInst = (req.OriginalAmount / float64(req.TenureMonths)) + (req.OriginalAmount * rMonthly)
		default:
			monthlyInst = req.OriginalAmount / float64(req.TenureMonths)
		}
		monthlyInst = math.Round(monthlyInst*100) / 100
	}

	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.liabilities (
			merchant_id, seller_store_id, liability_code, liability_class, liability_type,
			category, name, creditor_name, invoice_number, po_number, grn_number, contract_number,
			issue_date, due_date, maturity_date, tax_period, accrual_period,
			original_amount, paid_amount, outstanding_amount,
			interest_rate, interest_method, tenure_months, monthly_installment,
			payment_frequency, payment_terms, priority, collateral_info, notes, status, created_by
		) VALUES (
			$1::uuid, NULLIF($2, '')::uuid, $3, $4, $5,
			$6, $7, $8, $9, $10, $11, $12,
			$13::date, $14::date, $15::date, $16, $17,
			$18, 0, $18,
			$19, $20, $21, $22,
			$23, $24, $25, $26, $27, $28, NULLIF($29, '')::uuid
		) RETURNING id::text
	`, sc.MerchantID, storeUUID, req.LiabilityCode, req.LiabilityClass, req.LiabilityType,
		req.Category, req.Name, req.CreditorName, req.InvoiceNumber, req.PONumber, req.GRNNumber, req.ContractNumber,
		req.IssueDate, req.DueDate, nullableDate(req.MaturityDate), req.TaxPeriod, req.AccrualPeriod,
		req.OriginalAmount, req.InterestRate, req.InterestMethod, req.TenureMonths, monthlyInst,
		req.PaymentFrequency, req.PaymentTerms, req.Priority, req.CollateralInfo, req.Notes, req.Status, actorID,
	).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "finance_liabilities_dup_invoice_uidx") {
			return nil, fmt.Errorf("%w: nomor invoice supplier sudah tercatat (anti duplikasi)", ErrInvalidInput)
		}
		return nil, fmt.Errorf("insert liability: %w", err)
	}

	// Auto-generate installment schedule if tenure_months > 0
	if req.TenureMonths > 0 {
		startT, err := time.Parse("2006-01-02", req.IssueDate)
		if err != nil {
			startT = time.Now()
		}
		remPrincipal := req.OriginalAmount
		rMonthly := (req.InterestRate / 100.0) / 12.0
		basePrincipal := math.Round((req.OriginalAmount/float64(req.TenureMonths))*100) / 100

		for i := 1; i <= req.TenureMonths; i++ {
			dueDate := startT.AddDate(0, i, 0).Format("2006-01-02")
			var prin, intr float64
			switch req.InterestMethod {
			case "FLAT":
				prin = basePrincipal
				intr = math.Round((req.OriginalAmount*rMonthly)*100) / 100
			case "EFFECTIVE":
				prin = basePrincipal
				intr = math.Round((remPrincipal*rMonthly)*100) / 100
			case "ANNUITY", "FIXED":
				intr = math.Round((remPrincipal*rMonthly)*100) / 100
				prin = math.Round((monthlyInst-intr)*100) / 100
			default:
				prin = basePrincipal
				intr = 0
			}
			if i == req.TenureMonths || prin > remPrincipal {
				prin = math.Round(remPrincipal*100) / 100
			}
			tot := math.Round((prin+intr)*100) / 100
			remPrincipal = math.Max(0, remPrincipal-prin)

			_, err = tx.Exec(ctx, `
				INSERT INTO finance.liability_installments (
					merchant_id, liability_id, installment_no, due_date,
					principal_amount, interest_amount, total_amount, paid_amount, outstanding_amount, status
				) VALUES ($1::uuid, $2::uuid, $3, $4::date, $5, $6, $7, 0, $7, 'UNPAID')
			`, sc.MerchantID, id, i, dueDate, prin, intr, tot)
			if err != nil {
				return nil, fmt.Errorf("insert installment %d: %w", i, err)
			}
		}
	}

	// Double-entry initial recognition journal
	jRef := fmt.Sprintf("LIA-%s", req.LiabilityCode)
	debitAcct := "Inventory / Operating Expense"
	creditAcct := "Liability - " + req.Category
	switch req.LiabilityType {
	case "LOAN", "LONG_TERM":
		debitAcct = "Cash & Bank (Loan Proceeds)"
		creditAcct = "Loans & Borrowings - " + req.Category
	case "TAX":
		debitAcct = "Tax Expense / VAT Clearing"
		creditAcct = "Tax Payable - " + req.Category
	case "ACCRUED":
		debitAcct = "Operating Expense - " + req.Category
		creditAcct = "Accrued Expenses - " + req.Category
	case "AP":
		debitAcct = "Inventory / Purchases"
		creditAcct = "Accounts Payable - " + req.CreditorName
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO finance.liability_journal_entries (
			merchant_id, journal_ref, entry_date, account_debit, account_credit,
			amount, entity_type, entity_id, description, created_by
		) VALUES ($1::uuid, $2, $3::date, $4, $5, $6, 'RECOGNITION', $7::uuid, $8, NULLIF($9, '')::uuid)
	`, sc.MerchantID, jRef, req.IssueDate, debitAcct, creditAcct, req.OriginalAmount, id, "Pencatatan kewajiban: "+req.Name, actorID)
	if err != nil {
		return nil, fmt.Errorf("insert liability journal: %w", err)
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "LIABILITY_CREATED", "liability", id, map[string]any{
		"code": req.LiabilityCode, "type": req.LiabilityType, "amount": req.OriginalAmount,
	})
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	m.invalidateLiabilityCache(ctx, sc.MerchantID)

	return &LiabilityItem{
		ID:                 id,
		LiabilityCode:      req.LiabilityCode,
		LiabilityClass:     req.LiabilityClass,
		LiabilityType:      req.LiabilityType,
		Category:           req.Category,
		Name:               req.Name,
		OriginalAmount:     req.OriginalAmount,
		OutstandingAmount:  req.OriginalAmount,
		MonthlyInstallment: monthlyInst,
		Status:             req.Status,
	}, nil
}

func (m *Module) RecordLiabilityPayment(ctx context.Context, sc Scope, actorID, liabilityID string, req RecordLiabilityPaymentRequest) error {
	totalPaid := math.Round((req.PrincipalPaid+req.InterestPaid+req.PenaltyPaid)*100) / 100
	if totalPaid <= 0 {
		return fmt.Errorf("%w: total pembayaran harus lebih dari 0", ErrInvalidInput)
	}
	if req.PaymentDate == "" {
		req.PaymentDate = time.Now().Format("2006-01-02")
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "BANK_TRANSFER"
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		req.IdempotencyKey = fmt.Sprintf("pay-%s-%d", liabilityID, time.Now().UnixNano())
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var code, name, category, status string
	var origAmt, paidAmt, outAmt float64
	err = tx.QueryRow(ctx, `
		SELECT liability_code, name, category, status, original_amount, paid_amount, outstanding_amount
		FROM finance.liabilities WHERE id = $1::uuid AND merchant_id = $2::uuid FOR UPDATE
	`, liabilityID, sc.MerchantID).Scan(&code, &name, &category, &status, &origAmt, &paidAmt, &outAmt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == "CANCELLED" || status == "PAID" {
		return fmt.Errorf("%w: kewajiban sudah lunas atau dibatalkan", ErrInvalidInput)
	}
	if req.PrincipalPaid > outAmt+0.01 {
		return fmt.Errorf("%w: pembayaran pokok melebihi sisa kewajiban (%.0f)", ErrInvalidInput, outAmt)
	}

	// If a Cash Flow bank/cash account is selected, auto-resolve its name and deduct balance
	if strings.TrimSpace(req.CashAccountID) != "" {
		var acctName string
		if err := tx.QueryRow(ctx, `
			UPDATE finance.cash_accounts
			SET current_balance = current_balance - $3, updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2::uuid
			RETURNING account_name
		`, req.CashAccountID, sc.MerchantID, totalPaid).Scan(&acctName); err == nil && strings.TrimSpace(req.BankAccount) == "" {
			req.BankAccount = acctName
		}
	}

	var payID string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.liability_payments (
			merchant_id, liability_id, installment_id, cash_account_id, idempotency_key, payment_date,
			payment_method, bank_account, principal_paid, interest_paid, penalty_paid,
			total_paid, reference_number, status, notes, created_by
		) VALUES (
			$1::uuid, $2::uuid, NULLIF($3, '')::uuid, NULLIF($15, '')::uuid, $4, $5::date,
			$6, $7, $8, $9, $10,
			$11, $12, 'PAID', $13, NULLIF($14, '')::uuid
		) ON CONFLICT (merchant_id, idempotency_key) DO NOTHING
		RETURNING id::text
	`, sc.MerchantID, liabilityID, req.InstallmentID, req.IdempotencyKey, req.PaymentDate,
		req.PaymentMethod, req.BankAccount, req.PrincipalPaid, req.InterestPaid, req.PenaltyPaid,
		totalPaid, req.ReferenceNumber, req.Notes, actorID, req.CashAccountID).Scan(&payID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // idempotent duplicate request
	}
	if err != nil {
		return fmt.Errorf("insert payment: %w", err)
	}

	newPaid := math.Round((paidAmt+req.PrincipalPaid)*100) / 100
	newOut := math.Max(0, math.Round((outAmt-req.PrincipalPaid)*100)/100)
	newStatus := "PARTIALLY_PAID"
	if newOut <= 0.01 {
		newOut = 0
		newStatus = "PAID"
	}

	_, err = tx.Exec(ctx, `
		UPDATE finance.liabilities SET paid_amount = $3, outstanding_amount = $4, status = $5, updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, liabilityID, sc.MerchantID, newPaid, newOut, newStatus)
	if err != nil {
		return err
	}

	// Update linked installment if specified
	if strings.TrimSpace(req.InstallmentID) != "" {
		_, _ = tx.Exec(ctx, `
			UPDATE finance.liability_installments SET
				paid_amount = LEAST(total_amount, paid_amount + $3),
				outstanding_amount = GREATEST(0, total_amount - (paid_amount + $3)),
				status = CASE WHEN total_amount - (paid_amount + $3) <= 0.01 THEN 'PAID' ELSE 'PARTIALLY_PAID' END,
				paid_at = now()
			WHERE id = $1::uuid AND merchant_id = $2::uuid
		`, req.InstallmentID, sc.MerchantID, totalPaid)
	}

	// Double-entry payment journals (principal reduces liability — NOT P&L expense; interest & penalty go to P&L Finance Costs)
	jRef := fmt.Sprintf("PAY-%s-%s", code, strings.ReplaceAll(req.PaymentDate, "-", ""))
	cashAcct := "Cash & Bank"
	if strings.TrimSpace(req.BankAccount) != "" {
		cashAcct = "Bank - " + strings.TrimSpace(req.BankAccount)
	}
	if req.PrincipalPaid > 0 {
		_, _ = tx.Exec(ctx, `
			INSERT INTO finance.liability_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, $4, $5, $6, 'PAYMENT', $7::uuid, $8, NULLIF($9, '')::uuid)
		`, sc.MerchantID, jRef, req.PaymentDate, "Liability - "+category, cashAcct, req.PrincipalPaid, liabilityID, "Pembayaran pokok kewajiban: "+name, actorID)
	}
	if req.InterestPaid > 0 {
		_, _ = tx.Exec(ctx, `
			INSERT INTO finance.liability_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, 'Interest Expense (Finance Costs)', $4, $5, 'INTEREST', $6::uuid, $7, NULLIF($8, '')::uuid)
		`, sc.MerchantID, jRef, req.PaymentDate, cashAcct, req.InterestPaid, liabilityID, "Pembayaran bunga: "+name, actorID)
	}
	if req.PenaltyPaid > 0 {
		_, _ = tx.Exec(ctx, `
			INSERT INTO finance.liability_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, 'Late Payment Penalty Expense', $4, $5, 'PENALTY', $6::uuid, $7, NULLIF($8, '')::uuid)
		`, sc.MerchantID, jRef, req.PaymentDate, cashAcct, req.PenaltyPaid, liabilityID, "Pembayaran denda keterlambatan: "+name, actorID)
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "LIABILITY_PAYMENT_POSTED", "liability_payment", payID, map[string]any{
		"liability_id": liabilityID, "principal": req.PrincipalPaid, "interest": req.InterestPaid, "total": totalPaid,
	})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateLiabilityCache(ctx, sc.MerchantID)
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return nil
}

func (m *Module) CancelLiability(ctx context.Context, sc Scope, actorID, liabilityID, reason string) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var code, name, category string
	var paidAmt, outAmt float64
	err = tx.QueryRow(ctx, `
		SELECT liability_code, name, category, paid_amount, outstanding_amount
		FROM finance.liabilities WHERE id = $1::uuid AND merchant_id = $2::uuid FOR UPDATE
	`, liabilityID, sc.MerchantID).Scan(&code, &name, &category, &paidAmt, &outAmt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if paidAmt > 0 {
		return fmt.Errorf("%w: kewajiban yang sudah memiliki pembayaran tidak bisa dibatalkan langsung", ErrInvalidInput)
	}

	_, err = tx.Exec(ctx, `
		UPDATE finance.liabilities SET status = 'CANCELLED', outstanding_amount = 0, updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, liabilityID, sc.MerchantID)
	if err != nil {
		return err
	}

	if outAmt > 0 {
		jRef := fmt.Sprintf("REV-%s", code)
		_, _ = tx.Exec(ctx, `
			INSERT INTO finance.liability_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, CURRENT_DATE, $3, 'Reversal / Adjustment Clearing', $4, 'REVERSAL', $5::uuid, $6, NULLIF($7, '')::uuid)
		`, sc.MerchantID, jRef, "Liability - "+category, outAmt, liabilityID, "Reversal kewajiban: "+name+" ("+reason+")", actorID)
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "LIABILITY_REVERSED", "liability", liabilityID, map[string]any{"reason": reason})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateLiabilityCache(ctx, sc.MerchantID)
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return nil
}
