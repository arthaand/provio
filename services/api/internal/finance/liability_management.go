package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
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
