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
	TotalCashInflow     float64 `json:"total_cash_inflow"`
	TotalCashOutflow    float64 `json:"total_cash_outflow"`
	NetCashFlow         float64 `json:"net_cash_flow"`
	OpeningCashBalance  float64 `json:"opening_cash_balance"`
	ClosingCashBalance  float64 `json:"closing_cash_balance"`
	AvailableCash       float64 `json:"available_cash"`
	ReservedCash        float64 `json:"reserved_cash"`
	PendingSettlement   float64 `json:"pending_settlement"`
	OperatingCashFlow   float64 `json:"operating_cash_flow"`
	InvestingCashFlow   float64 `json:"investing_cash_flow"`
	FinancingCashFlow   float64 `json:"financing_cash_flow"`
	InflowCount         int     `json:"inflow_count"`
	OutflowCount        int     `json:"outflow_count"`
	AvgDailyInflow      float64 `json:"avg_daily_inflow"`
	AvgDailyOutflow     float64 `json:"avg_daily_outflow"`
	CashBurnRateMonthly float64 `json:"cash_burn_rate_monthly"`
	CashRunwayMonths    float64 `json:"cash_runway_months"`
	FreeCashFlow        float64 `json:"free_cash_flow"`
	CashFlowMarginPct   float64 `json:"cash_flow_margin_pct"`
	UpcomingPayments30d float64 `json:"upcoming_payments_30d"`
	ExpectedReceivables float64 `json:"expected_receivables"`
	MinimumCashReserve  float64 `json:"minimum_cash_reserve"`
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
