package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const cashFlowCacheTTL = 5 * time.Minute

type CashAccountItem struct {
	ID                  string  `json:"id"`
	AccountName         string  `json:"account_name"`
	AccountNumberMasked string  `json:"account_number_masked"`
	BankName            string  `json:"bank_name"`
	AccountType         string  `json:"account_type"`
	OpeningBalance      float64 `json:"opening_balance"`
	CurrentBalance      float64 `json:"current_balance"`
	AvailableBalance    float64 `json:"available_balance"`
	ReservedBalance     float64 `json:"reserved_balance"`
	Currency            string  `json:"currency"`
	IsActive            bool    `json:"is_active"`
	IsSynced            bool    `json:"is_synced"`
	UpdatedAt           string  `json:"updated_at"`
}

type CashTransactionItem struct {
	ID                     string  `json:"id"`
	TxCode                 string  `json:"tx_code"`
	TxDate                 string  `json:"tx_date"`
	Direction              string  `json:"direction"`
	ActivityType           string  `json:"activity_type"`
	Category               string  `json:"category"`
	Description            string  `json:"description"`
	Counterparty           string  `json:"counterparty"`
	ReferenceNumber        string  `json:"reference_number"`
	PaymentMethod          string  `json:"payment_method"`
	AccountID              string  `json:"account_id"`
	AccountName            string  `json:"account_name"`
	DestinationAccountID   string  `json:"destination_account_id"`
	DestinationAccountName string  `json:"destination_account_name"`
	Amount                 float64 `json:"amount"`
	TransferFee            float64 `json:"transfer_fee"`
	Currency               string  `json:"currency"`
	Status                 string  `json:"status"`
	IsReconciled           bool    `json:"is_reconciled"`
	SourceModule           string  `json:"source_module"`
	Notes                  string  `json:"notes"`
}

type CashBudgetItem struct {
	ID            string  `json:"id"`
	PeriodYM      string  `json:"period_ym"`
	Direction     string  `json:"direction"`
	ActivityType  string  `json:"activity_type"`
	Category      string  `json:"category"`
	Department    string  `json:"department"`
	PlannedAmount float64 `json:"planned_amount"`
	ActualAmount  float64 `json:"actual_amount"`
	Variance      float64 `json:"variance"`
	VariancePct   float64 `json:"variance_pct"`
	Notes         string  `json:"notes"`
}

type CashReconciliationItem struct {
	ID                   string  `json:"id"`
	AccountID            string  `json:"account_id"`
	AccountName          string  `json:"account_name"`
	ReconciliationDate   string  `json:"reconciliation_date"`
	BookBalance          float64 `json:"book_balance"`
	BankStatementBalance float64 `json:"bank_statement_balance"`
	Difference           float64 `json:"difference"`
	MatchedCount         int     `json:"matched_count"`
	UnmatchedCount       int     `json:"unmatched_count"`
	Status               string  `json:"status"`
	Notes                string  `json:"notes"`
	ConfirmedBy          string  `json:"confirmed_by"`
}

type CashFlowKPIs struct {
	TotalCashInflow      float64 `json:"total_cash_inflow"`
	TotalCashOutflow     float64 `json:"total_cash_outflow"`
	NetCashFlow          float64 `json:"net_cash_flow"`
	OpeningCashBalance   float64 `json:"opening_cash_balance"`
	ClosingCashBalance   float64 `json:"closing_cash_balance"`
	AvailableCash        float64 `json:"available_cash"`
	ReservedCash         float64 `json:"reserved_cash"`
	PendingSettlement    float64 `json:"pending_settlement"`
	OperatingCashFlow    float64 `json:"operating_cash_flow"`
	InvestingCashFlow    float64 `json:"investing_cash_flow"`
	FinancingCashFlow    float64 `json:"financing_cash_flow"`
	InflowCount          int     `json:"inflow_count"`
	OutflowCount         int     `json:"outflow_count"`
	AvgDailyInflow       float64 `json:"avg_daily_inflow"`
	AvgDailyOutflow      float64 `json:"avg_daily_outflow"`
	CashBurnRateMonthly  float64 `json:"cash_burn_rate_monthly"`
	CashRunwayMonths     float64 `json:"cash_runway_months"`
	FreeCashFlow         float64 `json:"free_cash_flow"`
	CashFlowMarginPct    float64 `json:"cash_flow_margin_pct"`
	UpcomingPayments30d  float64 `json:"upcoming_payments_30d"`
	ExpectedReceivables  float64 `json:"expected_receivables"`
	MinimumCashReserve   float64 `json:"minimum_cash_reserve"`
}

type CashFlowTrendPoint struct {
	Period   string  `json:"period"`
	Inflow   float64 `json:"inflow"`
	Outflow  float64 `json:"outflow"`
	Net      float64 `json:"net"`
	Position float64 `json:"position"`
}

type CashFlowCategoryPoint struct {
	Category     string  `json:"category"`
	Direction    string  `json:"direction"`
	ActivityType string  `json:"activity_type"`
	Amount       float64 `json:"amount"`
}

type IndirectMethodSummary struct {
	NetProfit           float64 `json:"net_profit"`
	DepreciationAddBack float64 `json:"depreciation_add_back"`
	WorkingCapitalAdj   float64 `json:"working_capital_adj"`
	OperatingCFIndirect float64 `json:"operating_cf_indirect"`
	InvestingCF         float64 `json:"investing_cf"`
	FinancingCF         float64 `json:"financing_cf"`
	NetChangeInCash     float64 `json:"net_change_in_cash"`
}

type CashFlowOverviewResponse struct {
	PeriodFrom      string                   `json:"period_from"`
	PeriodTo        string                   `json:"period_to"`
	KPIs            CashFlowKPIs             `json:"kpis"`
	IndirectSummary IndirectMethodSummary    `json:"indirect_summary"`
	Accounts        []CashAccountItem        `json:"accounts"`
	Transactions    []CashTransactionItem    `json:"transactions"`
	Budgets         []CashBudgetItem         `json:"budgets"`
	Reconciliations []CashReconciliationItem `json:"reconciliations"`
	MonthlyTrend    []CashFlowTrendPoint     `json:"monthly_trend"`
	Composition     []CashFlowCategoryPoint  `json:"composition"`
	CacheHit        bool                     `json:"cache_hit"`
	CachedAt        string                   `json:"cached_at,omitempty"`
}

type CreateCashAccountRequest struct {
	AccountName     string  `json:"account_name"`
	AccountNumber   string  `json:"account_number"`
	BankName        string  `json:"bank_name"`
	AccountType     string  `json:"account_type"`
	OpeningBalance  float64 `json:"opening_balance"`
	ReservedBalance float64 `json:"reserved_balance"`
	Currency        string  `json:"currency"`
}

type RecordCashTransactionRequest struct {
	IdempotencyKey       string  `json:"idempotency_key"`
	TxDate               string  `json:"tx_date"`
	Direction            string  `json:"direction"`
	ActivityType         string  `json:"activity_type"`
	Category             string  `json:"category"`
	Description          string  `json:"description"`
	Counterparty         string  `json:"counterparty"`
	ReferenceNumber      string  `json:"reference_number"`
	PaymentMethod        string  `json:"payment_method"`
	AccountID            string  `json:"account_id"`
	DestinationAccountID string  `json:"destination_account_id"`
	Amount               float64 `json:"amount"`
	TransferFee          float64 `json:"transfer_fee"`
	Status               string  `json:"status"`
	Notes                string  `json:"notes"`
}

type SaveCashBudgetRequest struct {
	PeriodYM      string  `json:"period_ym"`
	Direction     string  `json:"direction"`
	ActivityType  string  `json:"activity_type"`
	Category      string  `json:"category"`
	Department    string  `json:"department"`
	PlannedAmount float64 `json:"planned_amount"`
	Notes         string  `json:"notes"`
}

type ConfirmReconciliationRequest struct {
	AccountID            string  `json:"account_id"`
	ReconciliationDate   string  `json:"reconciliation_date"`
	BankStatementBalance float64 `json:"bank_statement_balance"`
	Notes                string  `json:"notes"`
}

func maskAccountNumber(num string) string {
	num = strings.TrimSpace(num)
	if len(num) <= 4 {
		return num
	}
	return strings.Repeat("*", len(num)-4) + num[len(num)-4:]
}

func cashFlowCacheKey(merchantID, storeUUID, from, to string) string {
	st := storeUUID
	if st == "" {
		st = "ALL"
	}
	return fmt.Sprintf("provio:finance:cashflow:%s:%s:%s:%s", merchantID, st, strings.TrimSpace(from), strings.TrimSpace(to))
}

func (m *Module) invalidateCashFlowCache(ctx context.Context, merchantID string) {
	if m == nil || m.cache == nil || merchantID == "" {
		return
	}
	_ = m.cache.DelPattern(ctx, fmt.Sprintf("provio:finance:cashflow:%s:*", merchantID))
	_ = m.cache.DelPattern(ctx, fmt.Sprintf("provio:finance:assets:%s:*", merchantID))
	m.invalidateFinancialOverviewCache(ctx, merchantID)
}

func (m *Module) GetCashFlowOverview(ctx context.Context, sc Scope, fromStr, toStr string, forceRefresh bool) (*CashFlowOverviewResponse, error) {
	if sc.MerchantID == "" {
		return nil, fmt.Errorf("%w: merchant_id diperlukan", ErrInvalidInput)
	}

	fromDate, toDate, _, _, days := parsePeriodWIB(fromStr, toStr)
	from := fromDate.Format("2006-01-02")
	to := toDate.Format("2006-01-02")

	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	cacheKey := cashFlowCacheKey(sc.MerchantID, storeUUID, from, to)
	if !forceRefresh && m.cache != nil {
		if raw, ok, err := m.cache.Get(ctx, cacheKey); err == nil && ok && len(raw) > 0 {
			var cached CashFlowOverviewResponse
			if err := json.Unmarshal(raw, &cached); err == nil {
				cached.CacheHit = true
				return &cached, nil
			}
		}
	}

	resp := &CashFlowOverviewResponse{
		PeriodFrom:      from,
		PeriodTo:        to,
		Accounts:        []CashAccountItem{},
		Transactions:    []CashTransactionItem{},
		Budgets:         []CashBudgetItem{},
		Reconciliations: []CashReconciliationItem{},
		MonthlyTrend:    []CashFlowTrendPoint{},
		Composition:     []CashFlowCategoryPoint{},
	}

	// 1. Load Cash & Bank Accounts
	var totalBookBal, totalReserved float64
	aRows, err := m.pool.Query(ctx, `
		SELECT id::text, account_name, account_number, bank_name, account_type,
		       opening_balance, current_balance, reserved_balance, currency, is_active, updated_at
		FROM finance.cash_accounts
		WHERE merchant_id = $1::uuid
		  AND ($2 = '' OR seller_store_id::text = $2)
		ORDER BY is_active DESC, current_balance DESC, created_at ASC
	`, sc.MerchantID, storeUUID)
	if err != nil {
		return nil, fmt.Errorf("load cash accounts: %w", err)
	}
	defer aRows.Close()
	for aRows.Next() {
		var a CashAccountItem
		var rawNum string
		var upd time.Time
		if err := aRows.Scan(&a.ID, &a.AccountName, &rawNum, &a.BankName, &a.AccountType,
			&a.OpeningBalance, &a.CurrentBalance, &a.ReservedBalance, &a.Currency, &a.IsActive, &upd); err == nil {
			a.AccountNumberMasked = maskAccountNumber(rawNum)
			a.AvailableBalance = math.Max(0, a.CurrentBalance-a.ReservedBalance)
			a.UpdatedAt = upd.UTC().Format(time.RFC3339)
			if a.IsActive {
				totalBookBal += a.CurrentBalance
				totalReserved += a.ReservedBalance
			}
			resp.Accounts = append(resp.Accounts, a)
		}
	}

	// 1b. Auto-sync connected Marketplace Wallet Accounts (e.g. Shopee Seller Balance)
	wAccRows, err := m.pool.Query(ctx, `
		SELECT ca.id::text, COALESCE(NULLIF(ca.store_name, ''), ss.store_name, 'Marketplace Wallet'),
		       COALESCE(sc.name, 'Marketplace'), COALESCE(last.balance_after, 0)::float8,
		       COALESCE(last.occurred_at, now())
		FROM inventory.channel_accounts ca
		JOIN inventory.sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN inventory.seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = ca.merchant_id
		LEFT JOIN LATERAL (
			SELECT w.balance_after, w.occurred_at
			FROM finance.wallet_transactions w
			WHERE w.channel_account_id = ca.id AND w.effective
			ORDER BY w.occurred_at DESC, w.seq DESC LIMIT 1
		) last ON true
		WHERE ca.merchant_id = $1::uuid
		  AND ca.connection_status = 'CONNECTED'
		  AND ($2 = '' OR ca.seller_store_id::text = $2)
		  AND last.balance_after IS NOT NULL
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer wAccRows.Close()
		for wAccRows.Next() {
			var wa CashAccountItem
			var upd time.Time
			if err := wAccRows.Scan(&wa.ID, &wa.AccountName, &wa.BankName, &wa.CurrentBalance, &upd); err == nil {
				wa.AccountType = "MARKETPLACE_SETTLEMENT"
				wa.AccountNumberMasked = "Wallet Sync"
				wa.OpeningBalance = wa.CurrentBalance
				wa.AvailableBalance = math.Max(0, wa.CurrentBalance)
				wa.Currency = "IDR"
				wa.IsActive = true
				wa.IsSynced = true
				wa.UpdatedAt = upd.UTC().Format(time.RFC3339)
				totalBookBal += wa.CurrentBalance
				resp.Accounts = append(resp.Accounts, wa)
			}
		}
	}

	// 2. Load Cash Transactions
	tRows, err := m.pool.Query(ctx, `
		SELECT
			t.id::text, t.tx_code, TO_CHAR(t.tx_date, 'YYYY-MM-DD'),
			t.direction, t.activity_type, t.category, t.description, t.counterparty,
			t.reference_number, t.payment_method,
			COALESCE(t.account_id::text, ''), COALESCE(sa.account_name, ''),
			COALESCE(t.destination_account_id::text, ''), COALESCE(da.account_name, ''),
			t.amount, t.transfer_fee, t.currency, t.status, t.is_reconciled, t.notes
		FROM finance.cash_transactions t
		LEFT JOIN finance.cash_accounts sa ON sa.id = t.account_id
		LEFT JOIN finance.cash_accounts da ON da.id = t.destination_account_id
		WHERE t.merchant_id = $1::uuid
		  AND ($2 = '' OR t.seller_store_id::text = $2)
		ORDER BY t.tx_date DESC, t.created_at DESC
		LIMIT 400
	`, sc.MerchantID, storeUUID)
	if err != nil {
		return nil, fmt.Errorf("load cash transactions: %w", err)
	}
	defer tRows.Close()

	var kpis CashFlowKPIs
	var investingOutflow float64
	compMap := map[string]*CashFlowCategoryPoint{}
	monthMap := map[string]*CashFlowTrendPoint{}
	actualByBudgetKey := map[string]float64{}

	now := time.Now()
	for i := 5; i >= 0; i-- {
		ym := now.AddDate(0, -i, 0).Format("2006-01")
		monthMap[ym] = &CashFlowTrendPoint{Period: ym}
	}

	for tRows.Next() {
		var tx CashTransactionItem
		if err := tRows.Scan(
			&tx.ID, &tx.TxCode, &tx.TxDate, &tx.Direction, &tx.ActivityType, &tx.Category,
			&tx.Description, &tx.Counterparty, &tx.ReferenceNumber, &tx.PaymentMethod,
			&tx.AccountID, &tx.AccountName, &tx.DestinationAccountID, &tx.DestinationAccountName,
			&tx.Amount, &tx.TransferFee, &tx.Currency, &tx.Status, &tx.IsReconciled, &tx.Notes,
		); err != nil {
			continue
		}
		tx.SourceModule = "MANUAL"
		resp.Transactions = append(resp.Transactions, tx)
	}

	// 2b. Auto-integrate real cash movements from existing PROViO modules (last 6 months)
	sixMonthsAgo := now.AddDate(0, -6, 0).Format("2006-01-02")

	// (i) Marketplace Wallet Transactions (daily aggregated per shop & category)
	wtRows, err := m.pool.Query(ctx, `
		SELECT
			TO_CHAR((w.occurred_at AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS tx_date,
			w.category,
			COALESCE(NULLIF(ca.store_name, ''), ss.store_name, 'Shopee') AS shop_name,
			SUM(w.amount)::float8 AS total_amt,
			COUNT(*)::int AS cnt
		FROM finance.wallet_transactions w
		JOIN inventory.channel_accounts ca ON ca.id = w.channel_account_id
		LEFT JOIN inventory.seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = ca.merchant_id
		WHERE w.merchant_id = $1::uuid
		  AND w.effective = true
		  AND (w.occurred_at AT TIME ZONE 'Asia/Jakarta')::date >= $2::date
		  AND ($3 = '' OR ca.seller_store_id::text = $3)
		GROUP BY 1, 2, 3
		HAVING ABS(SUM(w.amount)) > 0.5
		ORDER BY 1 DESC
		LIMIT 500
	`, sc.MerchantID, sixMonthsAgo, storeUUID)
	if err == nil {
		defer wtRows.Close()
		for wtRows.Next() {
			var dt, cat, shop string
			var amt float64
			var cnt int
			if err := wtRows.Scan(&dt, &cat, &shop, &amt, &cnt); err != nil {
				continue
			}
			dir := "INFLOW"
			act := "OPERATING"
			label := "Marketplace Settlement"
			if cat == "WITHDRAWAL" {
				dir = "TRANSFER"
				act = "INTERNAL_TRANSFER"
				label = "Marketplace Withdrawal to Bank"
			} else if cat == "ADS" {
				dir = "OUTFLOW"
				label = "Advertising & Marketing"
			} else if amt < 0 {
				dir = "OUTFLOW"
				label = "Marketplace Fees & Adjustments"
			} else if cat != "ORDER" {
				label = "Marketplace Adjustment (" + cat + ")"
			}
			resp.Transactions = append(resp.Transactions, CashTransactionItem{
				ID:           fmt.Sprintf("wt-%s-%s-%s", dt, cat, shop),
				TxCode:       fmt.Sprintf("WLT-%s", strings.ReplaceAll(dt, "-", "")),
				TxDate:       dt,
				Direction:    dir,
				ActivityType: act,
				Category:     label,
				Description:  fmt.Sprintf("%d mutasi wallet %s (%s)", cnt, shop, cat),
				Counterparty: shop,
				AccountName:  shop + " Wallet",
				Amount:       math.Round(math.Abs(amt)),
				Currency:     "IDR",
				Status:       "POSTED",
				IsReconciled: true,
				SourceModule: "MARKETPLACE_WALLET",
			})
		}
	}

	// (ii) Posted Operational Expenses (finance.expense_entries)
	expRows, err := m.pool.Query(ctx, `
		SELECT e.id::text, e.entry_code, TO_CHAR(e.entry_date, 'YYYY-MM-DD'),
		       COALESCE(cc.name, 'Operational Expenses'), e.title, e.vendor,
		       e.payment_method, e.amount::float8, e.reference_no
		FROM finance.expense_entries e
		LEFT JOIN finance.cost_categories cc ON cc.id = e.category_id
		WHERE e.merchant_id = $1::uuid
		  AND e.status = 'POSTED'
		  AND e.entry_date >= $2::date
		  AND ($3 = '' OR e.seller_store_id::text = $3)
		ORDER BY e.entry_date DESC
		LIMIT 300
	`, sc.MerchantID, sixMonthsAgo, storeUUID)
	if err == nil {
		defer expRows.Close()
		for expRows.Next() {
			var id, code, dt, cat, title, vendor, pm, ref string
			var amt float64
			if err := expRows.Scan(&id, &code, &dt, &cat, &title, &vendor, &pm, &amt, &ref); err == nil && amt > 0 {
				resp.Transactions = append(resp.Transactions, CashTransactionItem{
					ID:              "exp-" + id,
					TxCode:          code,
					TxDate:          dt,
					Direction:       "OUTFLOW",
					ActivityType:    "OPERATING",
					Category:        cat,
					Description:     title,
					Counterparty:    vendor,
					ReferenceNumber: ref,
					PaymentMethod:   pm,
					AccountName:     "Expense Ledger",
					Amount:          math.Round(amt),
					Currency:        "IDR",
					Status:          "POSTED",
					IsReconciled:    true,
					SourceModule:    "EXPENSE_LEDGER",
				})
			}
		}
	}

	// (iii) Liability Payments (Supplier AP, Loans, Tax, Interest)
	lpRows, err := m.pool.Query(ctx, `
		SELECT p.id::text, l.liability_code, l.liability_type, l.name, l.creditor_name,
		       TO_CHAR(p.payment_date, 'YYYY-MM-DD'), p.payment_method, p.bank_account,
		       p.principal_paid::float8, (p.interest_paid + p.penalty_paid)::float8, p.reference_number
		FROM finance.liability_payments p
		JOIN finance.liabilities l ON l.id = p.liability_id
		WHERE p.merchant_id = $1::uuid
		  AND p.status = 'PAID'
		  AND p.payment_date >= $2::date
		  AND ($3 = '' OR l.seller_store_id::text = $3)
		ORDER BY p.payment_date DESC
		LIMIT 200
	`, sc.MerchantID, sixMonthsAgo, storeUUID)
	if err == nil {
		defer lpRows.Close()
		for lpRows.Next() {
			var id, code, lType, name, cred, dt, pm, bank, ref string
			var prin, intr float64
			if err := lpRows.Scan(&id, &code, &lType, &name, &cred, &dt, &pm, &bank, &prin, &intr, &ref); err != nil {
				continue
			}
			if prin > 0 {
				act := "OPERATING"
				cat := "Supplier Payments"
				if lType == "LOAN" || lType == "LONG_TERM" {
					act = "FINANCING"
					cat = "Loan Principal Repayment"
				} else if lType == "TAX" {
					cat = "Tax Payments"
				}
				resp.Transactions = append(resp.Transactions, CashTransactionItem{
					ID: "lp-p-" + id, TxCode: code, TxDate: dt, Direction: "OUTFLOW", ActivityType: act,
					Category: cat, Description: "Pembayaran pokok: " + name, Counterparty: cred,
					ReferenceNumber: ref, PaymentMethod: pm, AccountName: bank, Amount: math.Round(prin),
					Currency: "IDR", Status: "POSTED", IsReconciled: true, SourceModule: "LIABILITY",
				})
			}
			if intr > 0 {
				resp.Transactions = append(resp.Transactions, CashTransactionItem{
					ID: "lp-i-" + id, TxCode: code, TxDate: dt, Direction: "OUTFLOW", ActivityType: "OPERATING",
					Category: "Interest Payments", Description: "Bunga/denda: " + name, Counterparty: cred,
					ReferenceNumber: ref, PaymentMethod: pm, AccountName: bank, Amount: math.Round(intr),
					Currency: "IDR", Status: "POSTED", IsReconciled: true, SourceModule: "LIABILITY",
				})
			}
		}
	}

	// (iv) Fixed & Intangible Asset Acquisitions (Investing Outflow) & Disposals (Investing Inflow)
	asRows, err := m.pool.Query(ctx, `
		SELECT id::text, asset_code, name, category, TO_CHAR(acquisition_date, 'YYYY-MM-DD'), acquisition_cost::float8
		FROM finance.assets
		WHERE merchant_id = $1::uuid
		  AND asset_class IN ('FIXED', 'INTANGIBLE')
		  AND acquisition_cost > 0
		  AND acquisition_date >= $2::date
		  AND ($3 = '' OR seller_store_id::text = $3)
	`, sc.MerchantID, sixMonthsAgo, storeUUID)
	if err == nil {
		defer asRows.Close()
		for asRows.Next() {
			var id, code, name, cat, dt string
			var amt float64
			if err := asRows.Scan(&id, &code, &name, &cat, &dt, &amt); err == nil {
				resp.Transactions = append(resp.Transactions, CashTransactionItem{
					ID: "ast-" + id, TxCode: code, TxDate: dt, Direction: "OUTFLOW", ActivityType: "INVESTING",
					Category: "Fixed Asset Purchases", Description: "Pembelian aset: " + name + " (" + cat + ")",
					AccountName: "Asset Management", Amount: math.Round(amt), Currency: "IDR",
					Status: "POSTED", IsReconciled: true, SourceModule: "ASSET",
				})
			}
		}
	}

	adRows, err := m.pool.Query(ctx, `
		SELECT d.id::text, a.asset_code, a.name, TO_CHAR(d.disposal_date, 'YYYY-MM-DD'), d.disposal_value::float8
		FROM finance.asset_disposals d
		JOIN finance.assets a ON a.id = d.asset_id
		WHERE d.merchant_id = $1::uuid
		  AND d.disposal_value > 0
		  AND d.disposal_date >= $2::date
		  AND ($3 = '' OR a.seller_store_id::text = $3)
	`, sc.MerchantID, sixMonthsAgo, storeUUID)
	if err == nil {
		defer adRows.Close()
		for adRows.Next() {
			var id, code, name, dt string
			var amt float64
			if err := adRows.Scan(&id, &code, &name, &dt, &amt); err == nil {
				resp.Transactions = append(resp.Transactions, CashTransactionItem{
					ID: "dsp-" + id, TxCode: code, TxDate: dt, Direction: "INFLOW", ActivityType: "INVESTING",
					Category: "Sale of Fixed Assets", Description: "Penjualan aset: " + name,
					AccountName: "Asset Management", Amount: math.Round(amt), Currency: "IDR",
					Status: "POSTED", IsReconciled: true, SourceModule: "ASSET",
				})
			}
		}
	}

	// (v) Paid Owner Dividends (Financing Outflow)
	divRows, err := m.pool.Query(ctx, `
		SELECT id::text, recipient_name, TO_CHAR(COALESCE(paid_at, updated_at), 'YYYY-MM-DD'), amount::float8
		FROM finance.profit_distributions
		WHERE merchant_id = $1::uuid
		  AND status = 'PAID'
		  AND COALESCE(paid_at, updated_at)::date >= $2::date
	`, sc.MerchantID, sixMonthsAgo)
	if err == nil {
		defer divRows.Close()
		for divRows.Next() {
			var id, recip, dt string
			var amt float64
			if err := divRows.Scan(&id, &recip, &dt, &amt); err == nil && amt > 0 {
				resp.Transactions = append(resp.Transactions, CashTransactionItem{
					ID: "div-" + id, TxCode: "DIV-" + strings.ReplaceAll(dt, "-", ""), TxDate: dt,
					Direction: "OUTFLOW", ActivityType: "FINANCING", Category: "Owner Dividend",
					Description: "Pembayaran dividen pemilik: " + recip, Counterparty: recip,
					AccountName: "Profit Distribution", Amount: math.Round(amt), Currency: "IDR",
					Status: "POSTED", IsReconciled: true, SourceModule: "PROFIT_DISTRIBUTION",
				})
			}
		}
	}

	// (vi) Cash / CBD Purchase Orders (paid upfront -> Operating Cash Outflow: Inventory Purchases)
	poCashRows, err := m.pool.Query(ctx, `
		SELECT po.id::text, po.po_number, COALESCE(s.name, 'Supplier'),
		       TO_CHAR(po.order_date, 'YYYY-MM-DD'), po.total_amount::float8
		FROM procure.purchase_orders po
		JOIN procure.suppliers s ON s.id = po.supplier_id
		WHERE po.merchant_id = $1::uuid
		  AND po.status IN ('ORDERED', 'PARTIALLY_RECEIVED', 'COMPLETED')
		  AND s.payment_terms IN ('CASH', 'CBD')
		  AND po.total_amount > 0
		  AND po.order_date >= $2::date
		ORDER BY po.order_date DESC
		LIMIT 200
	`, sc.MerchantID, sixMonthsAgo)
	if err == nil {
		defer poCashRows.Close()
		for poCashRows.Next() {
			var id, poNum, sup, dt string
			var amt float64
			if err := poCashRows.Scan(&id, &poNum, &sup, &dt, &amt); err == nil {
				resp.Transactions = append(resp.Transactions, CashTransactionItem{
					ID: "pocash-" + id, TxCode: poNum, TxDate: dt,
					Direction: "OUTFLOW", ActivityType: "OPERATING", Category: "Inventory Purchases",
					Description: "PO Cash Lunas: " + poNum + " (" + sup + ")", Counterparty: sup,
					AccountName: "Purchase Order (Cash)", Amount: math.Round(amt), Currency: "IDR",
					Status: "POSTED", IsReconciled: true, SourceModule: "PURCHASE_ORDER",
				})
			}
		}
	}

	// Sort all combined transactions newest first
	sort.Slice(resp.Transactions, func(i, j int) bool {
		return resp.Transactions[i].TxDate > resp.Transactions[j].TxDate
	})

	// Aggregate KPIs, monthly trend, composition & budget actuals from combined transactions
	for _, tx := range resp.Transactions {
		if tx.Status != "POSTED" || tx.Direction == "TRANSFER" || tx.ActivityType == "INTERNAL_TRANSFER" {
			continue
		}

		// Monthly trend aggregation
		if len(tx.TxDate) >= 7 {
			ym := tx.TxDate[:7]
			if pt, ok := monthMap[ym]; ok {
				if tx.Direction == "INFLOW" {
					pt.Inflow += tx.Amount
				} else if tx.Direction == "OUTFLOW" {
					pt.Outflow += tx.Amount
				}
			}
			bKey := ym + "|" + tx.Direction + "|" + strings.ToLower(tx.Category)
			actualByBudgetKey[bKey] += tx.Amount
		}

		// Selected period KPIs
		if tx.TxDate >= from && tx.TxDate <= to {
			if tx.Direction == "INFLOW" {
				kpis.TotalCashInflow += tx.Amount
				kpis.InflowCount++
				switch tx.ActivityType {
				case "OPERATING":
					kpis.OperatingCashFlow += tx.Amount
				case "INVESTING":
					kpis.InvestingCashFlow += tx.Amount
				case "FINANCING":
					kpis.FinancingCashFlow += tx.Amount
				}
			} else if tx.Direction == "OUTFLOW" {
				kpis.TotalCashOutflow += tx.Amount
				kpis.OutflowCount++
				switch tx.ActivityType {
				case "OPERATING":
					kpis.OperatingCashFlow -= tx.Amount
				case "INVESTING":
					kpis.InvestingCashFlow -= tx.Amount
					investingOutflow += tx.Amount
				case "FINANCING":
					kpis.FinancingCashFlow -= tx.Amount
				}
			}

			cKey := tx.Direction + "|" + tx.ActivityType + "|" + tx.Category
			if _, ok := compMap[cKey]; !ok {
				compMap[cKey] = &CashFlowCategoryPoint{
					Category:     tx.Category,
					Direction:    tx.Direction,
					ActivityType: tx.ActivityType,
				}
			}
			compMap[cKey].Amount += tx.Amount
		}
	}

	// 3. Integrate Marketplace Pending Settlement & Net Profit from Finance Overview (no double counting!)
	var netProfit float64
	if finOv, err := m.GetOverview(ctx, sc, from, to); err == nil {
		kpis.PendingSettlement = math.Max(0, finOv.EstimatedPendingEscrow)
		kpis.ExpectedReceivables = kpis.PendingSettlement
		netProfit = finOv.NetOperatingProfit
	}

	// 4. Integrate Upcoming Payments (next 30 days) from Liability Management + Ongoing Purchase Orders
	var upcomingLiab, upcomingPO float64
	_ = m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(outstanding_amount), 0)
		FROM finance.liabilities
		WHERE merchant_id = $1::uuid
		  AND ($2 = '' OR seller_store_id::text = $2)
		  AND status NOT IN ('PAID', 'CANCELLED')
		  AND due_date <= CURRENT_DATE + 30
	`, sc.MerchantID, storeUUID).Scan(&upcomingLiab)
	_ = m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(po.total_amount), 0)
		FROM procure.purchase_orders po
		LEFT JOIN procure.suppliers s ON s.id = po.supplier_id
		WHERE po.merchant_id = $1::uuid
		  AND po.status IN ('APPROVED', 'ORDERED', 'PARTIALLY_RECEIVED')
		  AND COALESCE(s.payment_terms, 'NET_30') NOT IN ('CASH', 'CBD')
		  AND po.total_amount > 0
		  AND COALESCE(po.expected_delivery_date, po.order_date + 14) <= CURRENT_DATE + 30
		  AND NOT EXISTS (
			SELECT 1 FROM finance.liabilities fl
			WHERE fl.merchant_id = po.merchant_id
			  AND fl.status <> 'CANCELLED'
			  AND fl.po_number <> ''
			  AND LOWER(fl.po_number) = LOWER(po.po_number)
		  )
	`, sc.MerchantID).Scan(&upcomingPO)
	kpis.UpcomingPayments30d = math.Round(upcomingLiab + upcomingPO)

	// 5. Integrate Depreciation (non-cash) for Indirect Method
	var deprAddBack float64
	_ = m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(d.depreciation_amount), 0)
		FROM finance.asset_depreciation_logs d
		JOIN finance.assets a ON a.id = d.asset_id
		WHERE d.merchant_id = $1::uuid
		  AND ($2 = '' OR a.seller_store_id::text = $2)
		  AND d.period_ym >= $3 AND d.period_ym <= $4
	`, sc.MerchantID, storeUUID, from[:7], to[:7]).Scan(&deprAddBack)

	// Compute KPIs
	kpis.TotalCashInflow = math.Round(kpis.TotalCashInflow)
	kpis.TotalCashOutflow = math.Round(kpis.TotalCashOutflow)
	kpis.NetCashFlow = math.Round(kpis.TotalCashInflow - kpis.TotalCashOutflow)
	kpis.ClosingCashBalance = math.Round(totalBookBal)
	kpis.OpeningCashBalance = math.Round(totalBookBal - kpis.NetCashFlow)
	kpis.ReservedCash = math.Round(totalReserved)
	kpis.AvailableCash = math.Round(math.Max(0, totalBookBal-totalReserved))
	kpis.OperatingCashFlow = math.Round(kpis.OperatingCashFlow)
	kpis.InvestingCashFlow = math.Round(kpis.InvestingCashFlow)
	kpis.FinancingCashFlow = math.Round(kpis.FinancingCashFlow)
	kpis.FreeCashFlow = math.Round(kpis.OperatingCashFlow - investingOutflow)
	if days > 0 {
		kpis.AvgDailyInflow = math.Round(kpis.TotalCashInflow / float64(days))
		kpis.AvgDailyOutflow = math.Round(kpis.TotalCashOutflow / float64(days))
		kpis.CashBurnRateMonthly = math.Round(kpis.AvgDailyOutflow * 30)
	}
	if kpis.CashBurnRateMonthly > 0 {
		kpis.CashRunwayMonths = math.Round((kpis.AvailableCash/kpis.CashBurnRateMonthly)*10) / 10
	}
	if kpis.TotalCashInflow > 0 {
		kpis.CashFlowMarginPct = math.Round((kpis.OperatingCashFlow/kpis.TotalCashInflow)*1000) / 10
	}
	kpis.MinimumCashReserve = math.Round(kpis.CashBurnRateMonthly * 1.5) // 1.5 months safety reserve
	resp.KPIs = kpis

	// Indirect method summary
	opIndirect := math.Round(netProfit + deprAddBack)
	resp.IndirectSummary = IndirectMethodSummary{
		NetProfit:           math.Round(netProfit),
		DepreciationAddBack: math.Round(deprAddBack),
		WorkingCapitalAdj:   math.Round(kpis.OperatingCashFlow - opIndirect),
		OperatingCFIndirect: kpis.OperatingCashFlow,
		InvestingCF:         kpis.InvestingCashFlow,
		FinancingCF:         kpis.FinancingCashFlow,
		NetChangeInCash:     kpis.NetCashFlow,
	}

	// Build sorted monthly trend & running cash position
	runningPos := kpis.ClosingCashBalance
	trendSlice := make([]CashFlowTrendPoint, 0, 6)
	for i := 5; i >= 0; i-- {
		ym := now.AddDate(0, -i, 0).Format("2006-01")
		pt := monthMap[ym]
		pt.Inflow = math.Round(pt.Inflow)
		pt.Outflow = math.Round(pt.Outflow)
		pt.Net = math.Round(pt.Inflow - pt.Outflow)
		trendSlice = append(trendSlice, *pt)
	}
	for i := len(trendSlice) - 1; i >= 0; i-- {
		trendSlice[i].Position = math.Round(runningPos)
		runningPos -= trendSlice[i].Net
	}
	resp.MonthlyTrend = trendSlice

	for _, c := range compMap {
		c.Amount = math.Round(c.Amount)
		resp.Composition = append(resp.Composition, *c)
	}
	sort.Slice(resp.Composition, func(i, j int) bool {
		return resp.Composition[i].Amount > resp.Composition[j].Amount
	})

	// 6. Load Budgets with Actual vs Planned
	bRows, err := m.pool.Query(ctx, `
		SELECT id::text, period_ym, direction, activity_type, category, department, planned_amount, notes
		FROM finance.cash_budgets
		WHERE merchant_id = $1::uuid
		  AND ($2 = '' OR seller_store_id::text = $2)
		ORDER BY period_ym DESC, direction, category
		LIMIT 200
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer bRows.Close()
		for bRows.Next() {
			var b CashBudgetItem
			if err := bRows.Scan(&b.ID, &b.PeriodYM, &b.Direction, &b.ActivityType, &b.Category, &b.Department, &b.PlannedAmount, &b.Notes); err == nil {
				bKey := b.PeriodYM + "|" + b.Direction + "|" + strings.ToLower(b.Category)
				b.ActualAmount = math.Round(actualByBudgetKey[bKey])
				b.Variance = math.Round(b.ActualAmount - b.PlannedAmount)
				if b.PlannedAmount > 0 {
					b.VariancePct = math.Round((b.Variance/b.PlannedAmount)*1000) / 10
				}
				resp.Budgets = append(resp.Budgets, b)
			}
		}
	}

	// 7. Load Reconciliations
	rRows, err := m.pool.Query(ctx, `
		SELECT r.id::text, r.account_id::text, a.account_name, TO_CHAR(r.reconciliation_date, 'YYYY-MM-DD'),
		       r.book_balance, r.bank_statement_balance, r.difference, r.matched_count, r.unmatched_count,
		       r.status, r.notes, r.confirmed_by
		FROM finance.cash_reconciliations r
		JOIN finance.cash_accounts a ON a.id = r.account_id
		WHERE r.merchant_id = $1::uuid
		  AND ($2 = '' OR a.seller_store_id::text = $2)
		ORDER BY r.reconciliation_date DESC, r.created_at DESC
		LIMIT 100
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer rRows.Close()
		for rRows.Next() {
			var r CashReconciliationItem
			if err := rRows.Scan(&r.ID, &r.AccountID, &r.AccountName, &r.ReconciliationDate,
				&r.BookBalance, &r.BankStatementBalance, &r.Difference, &r.MatchedCount,
				&r.UnmatchedCount, &r.Status, &r.Notes, &r.ConfirmedBy); err == nil {
				resp.Reconciliations = append(resp.Reconciliations, r)
			}
		}
	}

	resp.CachedAt = time.Now().UTC().Format(time.RFC3339)
	if m.cache != nil {
		if raw, err := json.Marshal(resp); err == nil {
			_ = m.cache.SetEx(ctx, cacheKey, raw, cashFlowCacheTTL)
		}
	}
	return resp, nil
}

func (m *Module) CreateCashAccount(ctx context.Context, sc Scope, actorID string, req CreateCashAccountRequest) (string, error) {
	req.AccountName = strings.TrimSpace(req.AccountName)
	if req.AccountName == "" {
		return "", fmt.Errorf("%w: nama rekening/kas wajib diisi", ErrInvalidInput)
	}
	if req.AccountType == "" {
		req.AccountType = "OPERATIONAL_BANK"
	}
	if req.Currency == "" {
		req.Currency = "IDR"
	}
	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.cash_accounts (
			merchant_id, seller_store_id, account_name, account_number, bank_name, account_type,
			opening_balance, current_balance, reserved_balance, currency, created_by
		) VALUES (
			$1::uuid, NULLIF($2, '')::uuid, $3, $4, $5, $6,
			$7, $7, $8, $9, NULLIF($10, '')::uuid
		) RETURNING id::text
	`, sc.MerchantID, storeUUID, req.AccountName, req.AccountNumber, req.BankName, req.AccountType,
		req.OpeningBalance, req.ReservedBalance, req.Currency, actorID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create cash account: %w", err)
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "CASH_ACCOUNT_CREATED", "cash_account", id, map[string]any{
		"name": req.AccountName, "opening_balance": req.OpeningBalance,
	})
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return id, nil
}

func (m *Module) UpdateCashAccount(ctx context.Context, sc Scope, actorID, accountID string, req CreateCashAccountRequest) error {
	req.AccountName = strings.TrimSpace(req.AccountName)
	if req.AccountName == "" {
		return fmt.Errorf("%w: nama rekening/kas wajib diisi", ErrInvalidInput)
	}
	if req.AccountType == "" {
		req.AccountType = "OPERATIONAL_BANK"
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var oldOpening, oldCurrent float64
	err = tx.QueryRow(ctx, `
		SELECT opening_balance, current_balance
		FROM finance.cash_accounts
		WHERE id = $1::uuid AND merchant_id = $2::uuid
		FOR UPDATE
	`, accountID, sc.MerchantID).Scan(&oldOpening, &oldCurrent)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	newCurrent := oldCurrent + (req.OpeningBalance - oldOpening)
	_, err = tx.Exec(ctx, `
		UPDATE finance.cash_accounts SET
			account_name = $3,
			account_number = CASE WHEN $4 <> '' THEN $4 ELSE account_number END,
			bank_name = $5,
			account_type = $6,
			opening_balance = $7,
			current_balance = $8,
			reserved_balance = $9,
			updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, accountID, sc.MerchantID, req.AccountName, strings.TrimSpace(req.AccountNumber),
		strings.TrimSpace(req.BankName), req.AccountType, req.OpeningBalance, newCurrent, req.ReservedBalance)
	if err != nil {
		return fmt.Errorf("update cash account: %w", err)
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "CASH_ACCOUNT_UPDATED", "cash_account", accountID, map[string]any{
		"name": req.AccountName, "opening_balance": req.OpeningBalance, "current_balance": newCurrent,
	})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return nil
}

func (m *Module) DeleteCashAccount(ctx context.Context, sc Scope, actorID, accountID string) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var txCount int
	_ = tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM finance.cash_transactions
		WHERE merchant_id = $1::uuid AND (account_id = $2::uuid OR destination_account_id = $2::uuid)
	`, sc.MerchantID, accountID).Scan(&txCount)

	if txCount > 0 {
		_, err = tx.Exec(ctx, `UPDATE finance.cash_accounts SET is_active = false, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`, accountID, sc.MerchantID)
	} else {
		_, err = tx.Exec(ctx, `DELETE FROM finance.cash_accounts WHERE id = $1::uuid AND merchant_id = $2::uuid`, accountID, sc.MerchantID)
	}
	if err != nil {
		return err
	}
	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "CASH_ACCOUNT_DELETED", "cash_account", accountID, map[string]any{"soft_archive": txCount > 0})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return nil
}

func (m *Module) RecordCashTransaction(ctx context.Context, sc Scope, actorID string, req RecordCashTransactionRequest) (string, error) {
	req.Direction = strings.ToUpper(strings.TrimSpace(req.Direction))
	req.ActivityType = strings.ToUpper(strings.TrimSpace(req.ActivityType))
	req.Category = strings.TrimSpace(req.Category)
	if req.Amount <= 0 || req.Category == "" {
		return "", fmt.Errorf("%w: nominal dan kategori wajib diisi", ErrInvalidInput)
	}
	if req.Direction == "TRANSFER" {
		req.ActivityType = "INTERNAL_TRANSFER"
		if req.AccountID == "" || req.DestinationAccountID == "" || req.AccountID == req.DestinationAccountID {
			return "", fmt.Errorf("%w: rekening sumber dan tujuan transfer harus dipilih dan berbeda", ErrInvalidInput)
		}
	}
	if req.TxDate == "" {
		req.TxDate = time.Now().Format("2006-01-02")
	}
	if req.Status == "" {
		req.Status = "POSTED"
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "BANK_TRANSFER"
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		req.IdempotencyKey = fmt.Sprintf("cf-%s-%d", req.Direction, time.Now().UnixNano())
	}
	txCode := fmt.Sprintf("CF-%s-%04d", time.Now().Format("200601"), time.Now().UnixNano()%10000)

	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.cash_transactions (
			merchant_id, seller_store_id, tx_code, idempotency_key, tx_date,
			direction, activity_type, category, description, counterparty,
			reference_number, payment_method, account_id, destination_account_id,
			amount, transfer_fee, status, notes, created_by
		) VALUES (
			$1::uuid, NULLIF($2, '')::uuid, $3, $4, $5::date,
			$6, $7, $8, $9, $10,
			$11, $12, NULLIF($13, '')::uuid, NULLIF($14, '')::uuid,
			$15, $16, $17, $18, NULLIF($19, '')::uuid
		) ON CONFLICT (merchant_id, idempotency_key) DO NOTHING
		RETURNING id::text
	`, sc.MerchantID, storeUUID, txCode, req.IdempotencyKey, req.TxDate,
		req.Direction, req.ActivityType, req.Category, req.Description, req.Counterparty,
		req.ReferenceNumber, req.PaymentMethod, req.AccountID, req.DestinationAccountID,
		req.Amount, req.TransferFee, req.Status, req.Notes, actorID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil // idempotent duplicate
	}
	if err != nil {
		return "", fmt.Errorf("insert cash transaction: %w", err)
	}

	// Update account balances for POSTED transactions
	if req.Status == "POSTED" {
		switch req.Direction {
		case "INFLOW":
			if req.AccountID != "" {
				_, err = tx.Exec(ctx, `UPDATE finance.cash_accounts SET current_balance = current_balance + $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`,
					req.AccountID, sc.MerchantID, req.Amount)
			}
		case "OUTFLOW":
			if req.AccountID != "" {
				_, err = tx.Exec(ctx, `UPDATE finance.cash_accounts SET current_balance = current_balance - $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`,
					req.AccountID, sc.MerchantID, req.Amount)
			}
		case "TRANSFER":
			_, err = tx.Exec(ctx, `UPDATE finance.cash_accounts SET current_balance = current_balance - $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`,
				req.AccountID, sc.MerchantID, req.Amount+req.TransferFee)
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE finance.cash_accounts SET current_balance = current_balance + $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`,
					req.DestinationAccountID, sc.MerchantID, req.Amount)
			}
		}
		if err != nil {
			return "", fmt.Errorf("update account balance: %w", err)
		}
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "CASH_TX_POSTED", "cash_transaction", id, map[string]any{
		"code": txCode, "direction": req.Direction, "amount": req.Amount,
	})
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return id, nil
}

func (m *Module) ReverseCashTransaction(ctx context.Context, sc Scope, actorID, txID string) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var dir, status, acctID, destID string
	var amt, fee float64
	err = tx.QueryRow(ctx, `
		SELECT direction, status, COALESCE(account_id::text, ''), COALESCE(destination_account_id::text, ''), amount, transfer_fee
		FROM finance.cash_transactions WHERE id = $1::uuid AND merchant_id = $2::uuid FOR UPDATE
	`, txID, sc.MerchantID).Scan(&dir, &status, &acctID, &destID, &amt, &fee)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == "REVERSED" {
		return fmt.Errorf("%w: transaksi sudah di-reverse", ErrInvalidInput)
	}

	_, err = tx.Exec(ctx, `UPDATE finance.cash_transactions SET status = 'REVERSED' WHERE id = $1::uuid AND merchant_id = $2::uuid`, txID, sc.MerchantID)
	if err != nil {
		return err
	}

	if status == "POSTED" {
		switch dir {
		case "INFLOW":
			if acctID != "" {
				_, _ = tx.Exec(ctx, `UPDATE finance.cash_accounts SET current_balance = current_balance - $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`, acctID, sc.MerchantID, amt)
			}
		case "OUTFLOW":
			if acctID != "" {
				_, _ = tx.Exec(ctx, `UPDATE finance.cash_accounts SET current_balance = current_balance + $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`, acctID, sc.MerchantID, amt)
			}
		case "TRANSFER":
			if acctID != "" {
				_, _ = tx.Exec(ctx, `UPDATE finance.cash_accounts SET current_balance = current_balance + $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`, acctID, sc.MerchantID, amt+fee)
			}
			if destID != "" {
				_, _ = tx.Exec(ctx, `UPDATE finance.cash_accounts SET current_balance = current_balance - $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`, destID, sc.MerchantID, amt)
			}
		}
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "CASH_TX_REVERSED", "cash_transaction", txID, map[string]any{"amount": amt})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return nil
}

func (m *Module) SaveCashBudget(ctx context.Context, sc Scope, actorID string, req SaveCashBudgetRequest) error {
	if req.PeriodYM == "" || strings.TrimSpace(req.Category) == "" {
		return fmt.Errorf("%w: periode dan kategori anggaran wajib diisi", ErrInvalidInput)
	}
	if req.Department == "" {
		req.Department = "General"
	}
	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO finance.cash_budgets (
			merchant_id, seller_store_id, period_ym, direction, activity_type, category, department, planned_amount, notes, created_by
		) VALUES ($1::uuid, NULLIF($2, '')::uuid, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, '')::uuid)
	`, sc.MerchantID, storeUUID, req.PeriodYM, strings.ToUpper(req.Direction), strings.ToUpper(req.ActivityType),
		strings.TrimSpace(req.Category), strings.TrimSpace(req.Department), req.PlannedAmount, req.Notes, actorID)
	if err != nil {
		return err
	}
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return nil
}

func (m *Module) ToggleReconcileTransaction(ctx context.Context, sc Scope, txID string, reconciled bool) error {
	_, err := m.pool.Exec(ctx, `
		UPDATE finance.cash_transactions
		SET is_reconciled = $3, reconciled_at = CASE WHEN $3 THEN now() ELSE NULL END
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, txID, sc.MerchantID, reconciled)
	if err != nil {
		return err
	}
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return nil
}

func (m *Module) ConfirmCashReconciliation(ctx context.Context, sc Scope, actorID, actorName string, req ConfirmReconciliationRequest) error {
	if req.AccountID == "" {
		return fmt.Errorf("%w: pilih rekening untuk rekonsiliasi", ErrInvalidInput)
	}
	if req.ReconciliationDate == "" {
		req.ReconciliationDate = time.Now().Format("2006-01-02")
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var bookBal float64
	err = tx.QueryRow(ctx, `SELECT current_balance FROM finance.cash_accounts WHERE id = $1::uuid AND merchant_id = $2::uuid`,
		req.AccountID, sc.MerchantID).Scan(&bookBal)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	var matchedCnt, unmatchedCnt int
	_ = tx.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE is_reconciled = true),
			COUNT(*) FILTER (WHERE is_reconciled = false)
		FROM finance.cash_transactions
		WHERE merchant_id = $1::uuid AND account_id = $2::uuid AND status = 'POSTED'
	`, sc.MerchantID, req.AccountID).Scan(&matchedCnt, &unmatchedCnt)

	diff := math.Round((req.BankStatementBalance-bookBal)*100) / 100
	status := "CONFIRMED"
	if math.Abs(diff) > 1 {
		status = "DISCREPANCY"
	}

	var reconID string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.cash_reconciliations (
			merchant_id, account_id, reconciliation_date, book_balance, bank_statement_balance,
			difference, matched_count, unmatched_count, status, notes, confirmed_by
		) VALUES ($1::uuid, $2::uuid, $3::date, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id::text
	`, sc.MerchantID, req.AccountID, req.ReconciliationDate, bookBal, req.BankStatementBalance,
		diff, matchedCnt, unmatchedCnt, status, req.Notes, actorName).Scan(&reconID)
	if err != nil {
		return err
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "CASH_RECONCILIATION_CONFIRMED", "cash_reconciliation", reconID, map[string]any{
		"account_id": req.AccountID, "book": bookBal, "bank": req.BankStatementBalance, "diff": diff,
	})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateCashFlowCache(ctx, sc.MerchantID)
	return nil
}
