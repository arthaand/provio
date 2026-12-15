package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const liabilityOverviewCacheTTL = 5 * time.Minute

type LiabilityItem struct {
	ID                 string  `json:"id"`
	LiabilityCode      string  `json:"liability_code"`
	LiabilityClass     string  `json:"liability_class"`
	LiabilityType      string  `json:"liability_type"`
	Category           string  `json:"category"`
	Name               string  `json:"name"`
	CreditorName       string  `json:"creditor_name"`
	InvoiceNumber      string  `json:"invoice_number"`
	PONumber           string  `json:"po_number"`
	GRNNumber          string  `json:"grn_number"`
	ContractNumber     string  `json:"contract_number"`
	IssueDate          string  `json:"issue_date"`
	DueDate            string  `json:"due_date"`
	MaturityDate       string  `json:"maturity_date"`
	TaxPeriod          string  `json:"tax_period"`
	AccrualPeriod      string  `json:"accrual_period"`
	OriginalAmount     float64 `json:"original_amount"`
	PaidAmount         float64 `json:"paid_amount"`
	OutstandingAmount  float64 `json:"outstanding_amount"`
	InterestRate       float64 `json:"interest_rate"`
	InterestMethod     string  `json:"interest_method"`
	TenureMonths       int     `json:"tenure_months"`
	MonthlyInstallment float64 `json:"monthly_installment"`
	PaymentFrequency   string  `json:"payment_frequency"`
	PaymentTerms       string  `json:"payment_terms"`
	Priority           string  `json:"priority"`
	CollateralInfo     string  `json:"collateral_info"`
	Notes              string  `json:"notes"`
	Status             string  `json:"status"`
	DaysOverdue        int     `json:"days_overdue"`
	AgingBucket        string  `json:"aging_bucket"`
	IsSynced           bool    `json:"is_synced"`
	CreatedAt          string  `json:"created_at"`
}

type LiabilityInstallmentItem struct {
	ID                string  `json:"id"`
	LiabilityID       string  `json:"liability_id"`
	LiabilityCode     string  `json:"liability_code"`
	LiabilityName     string  `json:"liability_name"`
	CreditorName      string  `json:"creditor_name"`
	InstallmentNo     int     `json:"installment_no"`
	DueDate           string  `json:"due_date"`
	PrincipalAmount   float64 `json:"principal_amount"`
	InterestAmount    float64 `json:"interest_amount"`
	TotalAmount       float64 `json:"total_amount"`
	PaidAmount        float64 `json:"paid_amount"`
	OutstandingAmount float64 `json:"outstanding_amount"`
	Status            string  `json:"status"`
}

type LiabilityPaymentItem struct {
	ID              string  `json:"id"`
	LiabilityID     string  `json:"liability_id"`
	LiabilityCode   string  `json:"liability_code"`
	LiabilityName   string  `json:"liability_name"`
	CreditorName    string  `json:"creditor_name"`
	InstallmentID   string  `json:"installment_id"`
	PaymentDate     string  `json:"payment_date"`
	PaymentMethod   string  `json:"payment_method"`
	BankAccount     string  `json:"bank_account"`
	PrincipalPaid   float64 `json:"principal_paid"`
	InterestPaid    float64 `json:"interest_paid"`
	PenaltyPaid     float64 `json:"penalty_paid"`
	TotalPaid       float64 `json:"total_paid"`
	ReferenceNumber string  `json:"reference_number"`
	Status          string  `json:"status"`
	Notes           string  `json:"notes"`
}

type LiabilityJournalEntry struct {
	ID            string  `json:"id"`
	JournalRef    string  `json:"journal_ref"`
	EntryDate     string  `json:"entry_date"`
	AccountDebit  string  `json:"account_debit"`
	AccountCredit string  `json:"account_credit"`
	Amount        float64 `json:"amount"`
	EntityType    string  `json:"entity_type"`
	Description   string  `json:"description"`
}

type LiabilityKPIs struct {
	TotalLiabilities      float64 `json:"total_liabilities"`
	CurrentLiabilities    float64 `json:"current_liabilities"`
	NonCurrentLiabilities float64 `json:"non_current_liabilities"`
	TotalOutstandingDebt  float64 `json:"total_outstanding_debt"`
	TotalPaidThisMonth    float64 `json:"total_paid_this_month"`
	OverdueLiabilities    float64 `json:"overdue_liabilities"`
	UpcomingPayments      float64 `json:"upcoming_payments"`
	NextPaymentDue        string  `json:"next_payment_due"`
	ActiveCount           int     `json:"active_count"`
	DueSoonCount          int     `json:"due_soon_count"`
	OverdueCount          int     `json:"overdue_count"`
}

type FinancialHealthIndicators struct {
	CurrentRatio    float64 `json:"current_ratio"`
	QuickRatio      float64 `json:"quick_ratio"`
	DebtToEquity    float64 `json:"debt_to_equity"`
	DebtRatio       float64 `json:"debt_ratio"`
	WorkingCapital  float64 `json:"working_capital"`
	TotalDebt       float64 `json:"total_debt"`
	TotalAssetsRef  float64 `json:"total_assets_ref"`
	EstimatedEquity float64 `json:"estimated_equity"`
}

type LiabilityChartPoint struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Count int     `json:"count"`
}

type LiabilityTrendPoint struct {
	Period string  `json:"period"`
	Value  float64 `json:"value"`
}

type LiabilityOverviewResponse struct {
	KPIs            LiabilityKPIs              `json:"kpis"`
	Health          FinancialHealthIndicators  `json:"health"`
	Liabilities     []LiabilityItem            `json:"liabilities"`
	Installments    []LiabilityInstallmentItem `json:"installments"`
	Payments        []LiabilityPaymentItem     `json:"payments"`
	Journals        []LiabilityJournalEntry    `json:"journals"`
	Composition     []LiabilityChartPoint      `json:"composition"`
	APAgingSummary  []LiabilityChartPoint      `json:"ap_aging_summary"`
	MaturityProfile []LiabilityChartPoint      `json:"maturity_profile"`
	PaymentTrend    []LiabilityTrendPoint      `json:"payment_trend"`
	LiabilityTrend  []LiabilityTrendPoint      `json:"liability_trend"`
	CashAccounts    []CashAccountItem          `json:"cash_accounts"`
	CacheHit        bool                       `json:"cache_hit"`
	CachedAt        string                     `json:"cached_at,omitempty"`
}

type UpsertLiabilityRequest struct {
	LiabilityCode    string  `json:"liability_code"`
	LiabilityClass   string  `json:"liability_class"`
	LiabilityType    string  `json:"liability_type"`
	Category         string  `json:"category"`
	Name             string  `json:"name"`
	CreditorName     string  `json:"creditor_name"`
	InvoiceNumber    string  `json:"invoice_number"`
	PONumber         string  `json:"po_number"`
	GRNNumber        string  `json:"grn_number"`
	ContractNumber   string  `json:"contract_number"`
	IssueDate        string  `json:"issue_date"`
	DueDate          string  `json:"due_date"`
	MaturityDate     string  `json:"maturity_date"`
	TaxPeriod        string  `json:"tax_period"`
	AccrualPeriod    string  `json:"accrual_period"`
	OriginalAmount   float64 `json:"original_amount"`
	InterestRate     float64 `json:"interest_rate"`
	InterestMethod   string  `json:"interest_method"`
	TenureMonths     int     `json:"tenure_months"`
	PaymentFrequency string  `json:"payment_frequency"`
	PaymentTerms     string  `json:"payment_terms"`
	Priority         string  `json:"priority"`
	CollateralInfo   string  `json:"collateral_info"`
	Notes            string  `json:"notes"`
	Status           string  `json:"status"`
}

type RecordLiabilityPaymentRequest struct {
	InstallmentID   string  `json:"installment_id"`
	CashAccountID   string  `json:"cash_account_id"`
	IdempotencyKey  string  `json:"idempotency_key"`
	PaymentDate     string  `json:"payment_date"`
	PaymentMethod   string  `json:"payment_method"`
	BankAccount     string  `json:"bank_account"`
	PrincipalPaid   float64 `json:"principal_paid"`
	InterestPaid    float64 `json:"interest_paid"`
	PenaltyPaid     float64 `json:"penalty_paid"`
	ReferenceNumber string  `json:"reference_number"`
	Notes           string  `json:"notes"`
}

func liabilityOverviewCacheKey(merchantID, storeUUID, from, to string) string {
	st := storeUUID
	if st == "" {
		st = "ALL"
	}
	return fmt.Sprintf("provio:finance:liabilities:%s:%s:%s:%s", merchantID, st, strings.TrimSpace(from), strings.TrimSpace(to))
}

func (m *Module) invalidateLiabilityCache(ctx context.Context, merchantID string) {
	if m == nil || m.cache == nil || merchantID == "" {
		return
	}
	_ = m.cache.DelPattern(ctx, fmt.Sprintf("provio:finance:liabilities:%s:*", merchantID))
	m.invalidateFinancialOverviewCache(ctx, merchantID)
}

func agingBucketForDays(daysOverdue int) string {
	switch {
	case daysOverdue <= 0:
		return "Current"
	case daysOverdue <= 30:
		return "1-30 Days"
	case daysOverdue <= 60:
		return "31-60 Days"
	case daysOverdue <= 90:
		return "61-90 Days"
	default:
		return ">90 Days"
	}
}

func (m *Module) GetLiabilityOverview(ctx context.Context, sc Scope, from, to string, forceRefresh bool) (*LiabilityOverviewResponse, error) {
	if sc.MerchantID == "" {
		return nil, fmt.Errorf("%w: merchant_id diperlukan", ErrInvalidInput)
	}

	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	cacheKey := liabilityOverviewCacheKey(sc.MerchantID, storeUUID, from, to)
	if !forceRefresh && m.cache != nil {
		if raw, ok, err := m.cache.Get(ctx, cacheKey); err == nil && ok && len(raw) > 0 {
			var cached LiabilityOverviewResponse
			if err := json.Unmarshal(raw, &cached); err == nil {
				cached.CacheHit = true
				return &cached, nil
			}
		}
	}

	resp := &LiabilityOverviewResponse{
		Liabilities:     []LiabilityItem{},
		Installments:    []LiabilityInstallmentItem{},
		Payments:        []LiabilityPaymentItem{},
		Journals:        []LiabilityJournalEntry{},
		Composition:     []LiabilityChartPoint{},
		APAgingSummary:  []LiabilityChartPoint{},
		MaturityProfile: []LiabilityChartPoint{},
		PaymentTrend:    []LiabilityTrendPoint{},
		LiabilityTrend:  []LiabilityTrendPoint{},
		CashAccounts:    []CashAccountItem{},
	}

	// Load active manual Cash & Bank accounts for Payment Bank Selector
	if caRows, err := m.pool.Query(ctx, `
		SELECT id::text, account_name, bank_name, current_balance::float8, currency
		FROM finance.cash_accounts
		WHERE merchant_id = $1::uuid AND is_active = true
		  AND ($2 = '' OR seller_store_id::text = $2)
		ORDER BY current_balance DESC, account_name ASC
	`, sc.MerchantID, storeUUID); err == nil {
		defer caRows.Close()
		for caRows.Next() {
			var ca CashAccountItem
			if err := caRows.Scan(&ca.ID, &ca.AccountName, &ca.BankName, &ca.CurrentBalance, &ca.Currency); err == nil {
				resp.CashAccounts = append(resp.CashAccounts, ca)
			}
		}
	}

	// 1. Load Liabilities
	rows, err := m.pool.Query(ctx, `
		SELECT
			id::text, liability_code, liability_class, liability_type, category, name,
			creditor_name, invoice_number, po_number, grn_number, contract_number,
			TO_CHAR(issue_date, 'YYYY-MM-DD'), TO_CHAR(due_date, 'YYYY-MM-DD'),
			COALESCE(TO_CHAR(maturity_date, 'YYYY-MM-DD'), ''),
			tax_period, accrual_period,
			original_amount, paid_amount, outstanding_amount,
			interest_rate, interest_method, tenure_months, monthly_installment,
			payment_frequency, payment_terms, priority, collateral_info, notes, status, created_at
		FROM finance.liabilities
		WHERE merchant_id = $1::uuid
		  AND ($2 = '' OR seller_store_id::text = $2)
		ORDER BY due_date ASC, created_at DESC
	`, sc.MerchantID, storeUUID)
	if err != nil {
		return nil, fmt.Errorf("load liabilities: %w", err)
	}
	defer rows.Close()

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	upcomingCutoff := today.AddDate(0, 0, 30)
	thisMonthPrefix := now.Format("2006-01")

	compMap := map[string]*LiabilityChartPoint{}
	agingOrder := []string{"Current", "1-30 Days", "31-60 Days", "61-90 Days", ">90 Days"}
	agingMap := map[string]*LiabilityChartPoint{}
	for _, b := range agingOrder {
		agingMap[b] = &LiabilityChartPoint{Label: b}
	}
	maturityOrder := []string{"Overdue", "0-30 Hari", "31-90 Hari", "3-12 Bulan", ">12 Bulan"}
	maturityMap := map[string]*LiabilityChartPoint{}
	for _, b := range maturityOrder {
		maturityMap[b] = &LiabilityChartPoint{Label: b}
	}

	var nextDue string
	var kpis LiabilityKPIs

	for rows.Next() {
		var l LiabilityItem
		var createdAt time.Time
		if err := rows.Scan(
			&l.ID, &l.LiabilityCode, &l.LiabilityClass, &l.LiabilityType, &l.Category, &l.Name,
			&l.CreditorName, &l.InvoiceNumber, &l.PONumber, &l.GRNNumber, &l.ContractNumber,
			&l.IssueDate, &l.DueDate, &l.MaturityDate,
			&l.TaxPeriod, &l.AccrualPeriod,
			&l.OriginalAmount, &l.PaidAmount, &l.OutstandingAmount,
			&l.InterestRate, &l.InterestMethod, &l.TenureMonths, &l.MonthlyInstallment,
			&l.PaymentFrequency, &l.PaymentTerms, &l.Priority, &l.CollateralInfo, &l.Notes, &l.Status, &createdAt,
		); err != nil {
			continue
		}
		l.CreatedAt = createdAt.UTC().Format(time.RFC3339)

		if dueT, err := time.Parse("2006-01-02", l.DueDate); err == nil && l.Status != "PAID" && l.Status != "CANCELLED" {
			daysDiff := int(today.Sub(dueT).Hours() / 24)
			if daysDiff > 0 {
				l.DaysOverdue = daysDiff
				if l.Status != "OVERDUE" {
					l.Status = "OVERDUE"
				}
			}
			l.AgingBucket = agingBucketForDays(l.DaysOverdue)

			kpis.ActiveCount++
			kpis.TotalLiabilities += l.OriginalAmount
			kpis.TotalOutstandingDebt += l.OutstandingAmount
			if l.LiabilityClass == "CURRENT" {
				kpis.CurrentLiabilities += l.OutstandingAmount
			} else {
				kpis.NonCurrentLiabilities += l.OutstandingAmount
			}
			if l.DaysOverdue > 0 {
				kpis.OverdueLiabilities += l.OutstandingAmount
				kpis.OverdueCount++
			}
			if !dueT.After(upcomingCutoff) && l.DaysOverdue <= 0 {
				kpis.UpcomingPayments += l.OutstandingAmount
				kpis.DueSoonCount++
			}
			if nextDue == "" || (!dueT.Before(today) && (nextDue == "" || l.DueDate < nextDue)) {
				nextDue = l.DueDate
			}

			// Composition by type
			if _, ok := compMap[l.LiabilityType]; !ok {
				compMap[l.LiabilityType] = &LiabilityChartPoint{Label: l.LiabilityType}
			}
			compMap[l.LiabilityType].Value += l.OutstandingAmount
			compMap[l.LiabilityType].Count++

			// AP Aging
			if l.LiabilityType == "AP" {
				agingMap[l.AgingBucket].Value += l.OutstandingAmount
				agingMap[l.AgingBucket].Count++
			}

			// Maturity profile
			daysUntil := int(dueT.Sub(today).Hours() / 24)
			mBucket := ">12 Bulan"
			switch {
			case daysUntil < 0:
				mBucket = "Overdue"
			case daysUntil <= 30:
				mBucket = "0-30 Hari"
			case daysUntil <= 90:
				mBucket = "31-90 Hari"
			case daysUntil <= 365:
				mBucket = "3-12 Bulan"
			}
			maturityMap[mBucket].Value += l.OutstandingAmount
			maturityMap[mBucket].Count++
		} else {
			l.AgingBucket = "Paid"
		}

		resp.Liabilities = append(resp.Liabilities, l)
	}

	// 1b. Auto-sync ongoing Purchase Orders (APPROVED, ORDERED, PARTIALLY_RECEIVED) not yet recorded in finance.liabilities
	if poRows, err := m.pool.Query(ctx, `
		SELECT
			po.id::text, po.po_number, COALESCE(s.name, 'Supplier'),
			TO_CHAR(po.order_date, 'YYYY-MM-DD'),
			TO_CHAR(COALESCE(po.expected_delivery_date, po.order_date + 14), 'YYYY-MM-DD'),
			po.total_amount::float8, po.status, po.created_at
		FROM procure.purchase_orders po
		LEFT JOIN procure.suppliers s ON s.id = po.supplier_id
		WHERE po.merchant_id = $1::uuid
		  AND po.status IN ('APPROVED', 'ORDERED', 'PARTIALLY_RECEIVED')
		  AND COALESCE(s.payment_terms, 'NET_30') NOT IN ('CASH', 'CBD')
		  AND po.total_amount > 0
		  AND NOT EXISTS (
			SELECT 1 FROM finance.liabilities fl
			WHERE fl.merchant_id = po.merchant_id
			  AND fl.status <> 'CANCELLED'
			  AND fl.po_number <> ''
			  AND LOWER(fl.po_number) = LOWER(po.po_number)
		  )
		ORDER BY po.expected_delivery_date ASC, po.created_at DESC
		LIMIT 200
	`, sc.MerchantID); err == nil {
		defer poRows.Close()
		for poRows.Next() {
			var poID, poNum, supName, ordDate, expDate, poStatus string
			var totAmt float64
			var createdAt time.Time
			if err := poRows.Scan(&poID, &poNum, &supName, &ordDate, &expDate, &totAmt, &poStatus, &createdAt); err != nil {
				continue
			}
			l := LiabilityItem{
				ID:                "po-" + poID,
				LiabilityCode:     poNum,
				LiabilityClass:    "CURRENT",
				LiabilityType:     "AP",
				Category:          "Purchase Order (" + poStatus + ")",
				Name:              "PO " + poNum + " — " + supName,
				CreditorName:      supName,
				PONumber:          poNum,
				IssueDate:         ordDate,
				DueDate:           expDate,
				OriginalAmount:    math.Round(totAmt),
				PaidAmount:        0,
				OutstandingAmount: math.Round(totAmt),
				InterestMethod:    "NONE",
				Priority:          "HIGH",
				Status:            "APPROVED",
				IsSynced:          true,
				CreatedAt:         createdAt.UTC().Format(time.RFC3339),
			}
			if dueT, err := time.Parse("2006-01-02", l.DueDate); err == nil {
				daysDiff := int(today.Sub(dueT).Hours() / 24)
				if daysDiff > 0 {
					l.DaysOverdue = daysDiff
					l.Status = "OVERDUE"
				}
				l.AgingBucket = agingBucketForDays(l.DaysOverdue)

				kpis.ActiveCount++
				kpis.TotalLiabilities += l.OriginalAmount
				kpis.TotalOutstandingDebt += l.OutstandingAmount
				kpis.CurrentLiabilities += l.OutstandingAmount
				if l.DaysOverdue > 0 {
					kpis.OverdueLiabilities += l.OutstandingAmount
					kpis.OverdueCount++
				}
				if !dueT.After(upcomingCutoff) && l.DaysOverdue <= 0 {
					kpis.UpcomingPayments += l.OutstandingAmount
					kpis.DueSoonCount++
				}
				if nextDue == "" || (!dueT.Before(today) && (nextDue == "" || l.DueDate < nextDue)) {
					nextDue = l.DueDate
				}
				if _, ok := compMap["AP"]; !ok {
					compMap["AP"] = &LiabilityChartPoint{Label: "AP"}
				}
				compMap["AP"].Value += l.OutstandingAmount
				compMap["AP"].Count++

				agingMap[l.AgingBucket].Value += l.OutstandingAmount
				agingMap[l.AgingBucket].Count++

				daysUntil := int(dueT.Sub(today).Hours() / 24)
				mBucket := ">12 Bulan"
				switch {
				case daysUntil < 0:
					mBucket = "Overdue"
				case daysUntil <= 30:
					mBucket = "0-30 Hari"
				case daysUntil <= 90:
					mBucket = "31-90 Hari"
				case daysUntil <= 365:
					mBucket = "3-12 Bulan"
				}
				maturityMap[mBucket].Value += l.OutstandingAmount
				maturityMap[mBucket].Count++
			}
			resp.Liabilities = append(resp.Liabilities, l)
		}
	}
	kpis.NextPaymentDue = nextDue

	// 2. Installments
	iRows, err := m.pool.Query(ctx, `
		SELECT i.id::text, i.liability_id::text, l.liability_code, l.name, l.creditor_name,
		       i.installment_no, TO_CHAR(i.due_date, 'YYYY-MM-DD'),
		       i.principal_amount, i.interest_amount, i.total_amount, i.paid_amount, i.outstanding_amount, i.status
		FROM finance.liability_installments i
		JOIN finance.liabilities l ON l.id = i.liability_id
		WHERE i.merchant_id = $1::uuid
		  AND ($2 = '' OR l.seller_store_id::text = $2)
		ORDER BY i.due_date ASC, i.installment_no ASC
		LIMIT 300
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer iRows.Close()
		for iRows.Next() {
			var it LiabilityInstallmentItem
			if err := iRows.Scan(&it.ID, &it.LiabilityID, &it.LiabilityCode, &it.LiabilityName, &it.CreditorName,
				&it.InstallmentNo, &it.DueDate, &it.PrincipalAmount, &it.InterestAmount, &it.TotalAmount,
				&it.PaidAmount, &it.OutstandingAmount, &it.Status); err == nil {
				if it.Status != "PAID" {
					if dt, err := time.Parse("2006-01-02", it.DueDate); err == nil && dt.Before(today) {
						it.Status = "OVERDUE"
					}
				}
				resp.Installments = append(resp.Installments, it)
			}
		}
	}

	// 3. Payments & Payment Trend
	payByMonth := map[string]float64{}
	pRows, err := m.pool.Query(ctx, `
		SELECT p.id::text, p.liability_id::text, l.liability_code, l.name, l.creditor_name,
		       COALESCE(p.installment_id::text, ''), TO_CHAR(p.payment_date, 'YYYY-MM-DD'),
		       p.payment_method, p.bank_account, p.principal_paid, p.interest_paid, p.penalty_paid,
		       p.total_paid, p.reference_number, p.status, p.notes
		FROM finance.liability_payments p
		JOIN finance.liabilities l ON l.id = p.liability_id
		WHERE p.merchant_id = $1::uuid
		  AND ($2 = '' OR l.seller_store_id::text = $2)
		ORDER BY p.payment_date DESC, p.created_at DESC
		LIMIT 200
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer pRows.Close()
		for pRows.Next() {
			var pm LiabilityPaymentItem
			if err := pRows.Scan(&pm.ID, &pm.LiabilityID, &pm.LiabilityCode, &pm.LiabilityName, &pm.CreditorName,
				&pm.InstallmentID, &pm.PaymentDate, &pm.PaymentMethod, &pm.BankAccount, &pm.PrincipalPaid,
				&pm.InterestPaid, &pm.PenaltyPaid, &pm.TotalPaid, &pm.ReferenceNumber, &pm.Status, &pm.Notes); err == nil {
				resp.Payments = append(resp.Payments, pm)
				if pm.Status == "PAID" {
					if strings.HasPrefix(pm.PaymentDate, thisMonthPrefix) {
						kpis.TotalPaidThisMonth += pm.TotalPaid
					}
					if len(pm.PaymentDate) >= 7 {
						payByMonth[pm.PaymentDate[:7]] += pm.TotalPaid
					}
				}
			}
		}
	}

	// 4. Journals
	jRows, err := m.pool.Query(ctx, `
		SELECT j.id::text, j.journal_ref, TO_CHAR(j.entry_date, 'YYYY-MM-DD'),
		       j.account_debit, j.account_credit, j.amount, j.entity_type, j.description
		FROM finance.liability_journal_entries j
		LEFT JOIN finance.liabilities l ON l.id = j.entity_id
		WHERE j.merchant_id = $1::uuid
		  AND ($2 = '' OR l.seller_store_id::text = $2)
		ORDER BY j.entry_date DESC, j.created_at DESC
		LIMIT 200
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer jRows.Close()
		for jRows.Next() {
			var j LiabilityJournalEntry
			if err := jRows.Scan(&j.ID, &j.JournalRef, &j.EntryDate, &j.AccountDebit, &j.AccountCredit,
				&j.Amount, &j.EntityType, &j.Description); err == nil {
				resp.Journals = append(resp.Journals, j)
			}
		}
	}

	// Build charts
	for _, pt := range compMap {
		pt.Value = math.Round(pt.Value)
		resp.Composition = append(resp.Composition, *pt)
	}
	for _, b := range agingOrder {
		pt := agingMap[b]
		pt.Value = math.Round(pt.Value)
		resp.APAgingSummary = append(resp.APAgingSummary, *pt)
	}
	for _, b := range maturityOrder {
		pt := maturityMap[b]
		pt.Value = math.Round(pt.Value)
		resp.MaturityProfile = append(resp.MaturityProfile, *pt)
	}
	for i := 5; i >= 0; i-- {
		ym := now.AddDate(0, -i, 0).Format("2006-01")
		resp.PaymentTrend = append(resp.PaymentTrend, LiabilityTrendPoint{
			Period: ym,
			Value:  math.Round(payByMonth[ym]),
		})
		cutoff := time.Date(now.Year(), now.Month()-time.Month(i)+1, 0, 23, 59, 59, 0, time.UTC)
		var cumOut float64
		for _, l := range resp.Liabilities {
			if l.Status == "CANCELLED" {
				continue
			}
			if t, err := time.Parse("2006-01-02", l.IssueDate); err == nil && !t.After(cutoff) {
				cumOut += l.OutstandingAmount
			}
		}
		resp.LiabilityTrend = append(resp.LiabilityTrend, LiabilityTrendPoint{
			Period: ym,
			Value:  math.Round(cumOut),
		})
	}

	kpis.TotalLiabilities = math.Round(kpis.TotalLiabilities)
	kpis.CurrentLiabilities = math.Round(kpis.CurrentLiabilities)
	kpis.NonCurrentLiabilities = math.Round(kpis.NonCurrentLiabilities)
	kpis.TotalOutstandingDebt = math.Round(kpis.TotalOutstandingDebt)
	kpis.TotalPaidThisMonth = math.Round(kpis.TotalPaidThisMonth)
	kpis.OverdueLiabilities = math.Round(kpis.OverdueLiabilities)
	kpis.UpcomingPayments = math.Round(kpis.UpcomingPayments)
	resp.KPIs = kpis

	// 5. Financial Health Indicators (integrated with Asset Management)
	var totalAssets, currentAssets, invValue float64
	if assetOv, err := m.GetAssetOverview(ctx, sc, from, to, false); err == nil && assetOv != nil {
		totalAssets = assetOv.KPIs.NetBookValue
		currentAssets = assetOv.KPIs.TotalCurrentAssets
		invValue = assetOv.SyncedCurrentAssets.InventoryOnHandValue + assetOv.SyncedCurrentAssets.InventoryInTransitValue
	}
	estEquity := math.Max(0, totalAssets-kpis.TotalOutstandingDebt)
	var curRatio, quickRatio, debtToEq, debtRatio float64
	if kpis.CurrentLiabilities > 0 {
		curRatio = math.Round((currentAssets/kpis.CurrentLiabilities)*100) / 100
		quickRatio = math.Round((math.Max(0, currentAssets-invValue)/kpis.CurrentLiabilities)*100) / 100
	}
	if estEquity > 0 {
		debtToEq = math.Round((kpis.TotalOutstandingDebt/estEquity)*100) / 100
	}
	if totalAssets > 0 {
		debtRatio = math.Round((kpis.TotalOutstandingDebt/totalAssets)*1000) / 10 // percentage
	}
	resp.Health = FinancialHealthIndicators{
		CurrentRatio:    curRatio,
		QuickRatio:      quickRatio,
		DebtToEquity:    debtToEq,
		DebtRatio:       debtRatio,
		WorkingCapital:  math.Round(currentAssets - kpis.CurrentLiabilities),
		TotalDebt:       kpis.TotalOutstandingDebt,
		TotalAssetsRef:  math.Round(totalAssets),
		EstimatedEquity: math.Round(estEquity),
	}

	resp.CachedAt = time.Now().UTC().Format(time.RFC3339)
	if m.cache != nil {
		if raw, err := json.Marshal(resp); err == nil {
			_ = m.cache.SetEx(ctx, cacheKey, raw, liabilityOverviewCacheTTL)
		}
	}
	return resp, nil
}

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
