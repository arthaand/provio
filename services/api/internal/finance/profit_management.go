package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type ProfitAllocationCategory struct {
	ID               string  `json:"id"`
	Code             string  `json:"code"`
	Name             string  `json:"name"`
	Description      string  `json:"description"`
	Percentage       float64 `json:"percentage"`
	Priority         int     `json:"priority"`
	IsActive         bool    `json:"is_active"`
	IsSystem         bool    `json:"is_system"`
	CurrentBalance   float64 `json:"current_balance"`
	TotalAccumulated float64 `json:"total_accumulated"`
}

type ProfitAllocationRule struct {
	ID                 string  `json:"id"`
	Version            int     `json:"version"`
	Frequency          string  `json:"frequency"` // DAILY | WEEKLY | MONTHLY
	AutoEnabled        bool    `json:"auto_enabled"`
	MinProfitThreshold float64 `json:"min_profit_threshold"`
	MinCashReserve     float64 `json:"min_cash_reserve"`
	Basis              string  `json:"basis"`
	EffectiveDate      string  `json:"effective_date"`
	CreatedAt          string  `json:"created_at"`
}

type ProfitLedgerItem struct {
	ID            string  `json:"id"`
	AllocationID  string  `json:"allocation_id"`
	AllocationDt  string  `json:"allocation_date"`
	PeriodLabel   string  `json:"period_label"`
	ProfitAmount  float64 `json:"profit_amount"`
	CategoryCode  string  `json:"category_code"`
	CategoryName  string  `json:"category_name"`
	EntryType     string  `json:"entry_type"` // ALLOCATION | REVERSAL | WITHDRAWAL | ADJUSTMENT
	Percentage    float64 `json:"percentage"`
	Amount        float64 `json:"amount"`
	Status        string  `json:"status"` // POSTED | REVERSED
	ApprovedBy    string  `json:"approved_by"`
	Notes         string  `json:"notes"`
	CreatedAt     string  `json:"created_at"`
}

type RetainedEarningsSummary struct {
	OpeningBalance  float64            `json:"opening_balance"`
	CurrentAddition float64            `json:"current_addition"`
	Withdrawals     float64            `json:"withdrawals"`
	Adjustments     float64            `json:"adjustments"`
	ClosingBalance  float64            `json:"closing_balance"`
	History         []ProfitLedgerItem `json:"history"`
}

type ProfitDistributionItem struct {
	ID            string  `json:"id"`
	RecipientName string  `json:"recipient_name"`
	OwnershipPct  float64 `json:"ownership_pct"`
	Amount        float64 `json:"amount"`
	Status        string  `json:"status"` // PENDING_APPROVAL | APPROVED | PAID | CANCELLED
	ApprovedName  string  `json:"approved_by"`
	ApprovedAt    string  `json:"approved_at,omitempty"`
	PaidAt        string  `json:"paid_at,omitempty"`
	Notes         string  `json:"notes"`
	CreatedAt     string  `json:"created_at"`
}

type ForecastCategoryAmount struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Percentage float64 `json:"percentage"`
	Amount     float64 `json:"amount"`
}

type ProfitForecastScenario struct {
	Key                 string                   `json:"key"` // optimistic | normal | pessimistic
	Label               string                   `json:"label"`
	GrowthMultiplier    float64                  `json:"growth_multiplier"`
	NetProfitForecast   float64                  `json:"net_profit_forecast"`
	RetainedEarnings    float64                  `json:"retained_earnings_forecast"`
	Reinvestment        float64                  `json:"reinvestment_forecast"`
	OwnerDividend       float64                  `json:"owner_dividend_forecast"`
	ReserveFund         float64                  `json:"reserve_fund_forecast"`
	MarketingGrowthFund float64                  `json:"marketing_growth_forecast"`
	ByCategory          []ForecastCategoryAmount `json:"by_category"`
}

type MonthlyProfitPoint struct {
	Month     string  `json:"month"`
	NetProfit float64 `json:"net_profit"`
	Allocated float64 `json:"allocated"`
}

type ProfitManagementOverview struct {
	PeriodFrom          string                     `json:"period_from"`
	PeriodTo            string                     `json:"period_to"`
	RealizedNetProfit   float64                    `json:"realized_net_profit"`
	AllocatedProfit     float64                    `json:"allocated_profit"`
	UnallocatedProfit   float64                    `json:"unallocated_profit"`
	RetainedEarningsBal float64                    `json:"retained_earnings"`
	ReinvestmentBal     float64                    `json:"reinvestment_fund"`
	OwnerDividendBal    float64                    `json:"owner_dividend"`
	ReserveFundBal      float64                    `json:"reserve_fund"`
	GrowthFundBal       float64                    `json:"growth_fund"`
	ThisMonthAllocated  float64                    `json:"this_month_allocated"`
	PrevMonthAllocated  float64                    `json:"prev_month_allocated"`
	Categories          []ProfitAllocationCategory `json:"categories"`
	ActiveRule          ProfitAllocationRule       `json:"active_rule"`
	RetainedEarnings    RetainedEarningsSummary    `json:"retained_earnings_detail"`
	Distributions       []ProfitDistributionItem   `json:"distributions"`
	History             []ProfitLedgerItem         `json:"history"`
	MonthlyTrend        []MonthlyProfitPoint       `json:"monthly_trend"`
	Forecasts           []ProfitForecastScenario   `json:"forecasts"`
}

func (m *Module) ensureProfitManagementDefaults(ctx context.Context, merchantID string) error {
	defaults := []struct {
		code, name, desc string
		pct              float64
		prio             int
	}{
		{"REINVESTMENT", "Reinvestment", "Modal pembelian stok, aset dan ekspansi bisnis", 40, 1},
		{"RETAINED_EARNINGS", "Retained Earnings", "Laba ditahan untuk memperkuat modal perusahaan", 25, 2},
		{"OWNER_DIVIDEND", "Owner Dividend", "Pembagian keuntungan kepada pemilik", 15, 3},
		{"RESERVE_FUND", "Reserve Fund", "Dana cadangan dan kebutuhan darurat", 10, 4},
		{"MARKETING_GROWTH", "Marketing & Growth", "Anggaran pemasaran dan pengembangan bisnis", 10, 5},
	}
	for _, d := range defaults {
		_, err := m.pool.Exec(ctx, `
			INSERT INTO finance.profit_allocation_categories (merchant_id, code, name, description, percentage, priority, is_active, is_system)
			VALUES ($1, $2, $3, $4, $5, $6, true, true)
			ON CONFLICT (merchant_id, code) DO NOTHING`,
			merchantID, d.code, d.name, d.desc, d.pct, d.prio)
		if err != nil {
			return err
		}
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO finance.profit_allocation_rules (merchant_id, version, frequency, auto_enabled, min_profit_threshold, min_cash_reserve, basis, effective_date)
		VALUES ($1, 1, 'MONTHLY', false, 0, 0, 'REALIZED_NET_PROFIT', CURRENT_DATE)
		ON CONFLICT (merchant_id, version) DO NOTHING`,
		merchantID)
	return err
}

func (m *Module) GetProfitManagementOverview(ctx context.Context, sc Scope, fromStr, toStr string) (ProfitManagementOverview, error) {
	if err := m.ensureProfitManagementDefaults(ctx, sc.MerchantID); err != nil {
		return ProfitManagementOverview{}, err
	}

	now := time.Now()
	if strings.TrimSpace(fromStr) == "" || strings.TrimSpace(toStr) == "" {
		fromStr = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
		toStr = now.Format("2006-01-02")
	}

	ov, err := m.GetOverview(ctx, sc, fromStr, toStr)
	if err != nil {
		return ProfitManagementOverview{}, err
	}
	storeUUID := ""
	if strings.TrimSpace(sc.StoreID) != "" && !strings.EqualFold(strings.TrimSpace(sc.StoreID), "ALL") {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	out := ProfitManagementOverview{
		PeriodFrom:        ov.From,
		PeriodTo:          ov.To,
		RealizedNetProfit: math.Round(ov.NetOperatingProfit),
		Categories:        []ProfitAllocationCategory{},
		Distributions:     []ProfitDistributionItem{},
		History:           []ProfitLedgerItem{},
		MonthlyTrend:      []MonthlyProfitPoint{},
		Forecasts:         []ProfitForecastScenario{},
	}

	// 1. Load categories + ledger balances (scoped to store when a specific store is selected)
	catRows, err := m.pool.Query(ctx, `
		SELECT
			c.id::text, c.code, c.name, c.description, c.percentage::float8, c.priority, c.is_active, c.is_system,
			COALESCE(SUM(l.amount), 0)::float8 AS current_bal,
			COALESCE(SUM(CASE WHEN l.entry_type = 'ALLOCATION' AND COALESCE(a.status, 'POSTED') = 'POSTED' THEN l.amount ELSE 0 END), 0)::float8 AS total_acc
		FROM finance.profit_allocation_categories c
		LEFT JOIN finance.profit_allocation_ledger l
		       ON l.merchant_id = c.merchant_id
		      AND l.category_code = c.code
		      AND ($2 = '' OR l.seller_store_id::text = $2)
		LEFT JOIN finance.profit_allocations a ON a.id = l.allocation_id
		WHERE c.merchant_id = $1
		GROUP BY c.id, c.code, c.name, c.description, c.percentage, c.priority, c.is_active, c.is_system
		ORDER BY c.priority ASC, c.created_at ASC`, sc.MerchantID, storeUUID)
	if err != nil {
		return out, err
	}
	catPct := map[string]float64{}
	for catRows.Next() {
		var c ProfitAllocationCategory
		if catRows.Scan(&c.ID, &c.Code, &c.Name, &c.Description, &c.Percentage, &c.Priority, &c.IsActive, &c.IsSystem, &c.CurrentBalance, &c.TotalAccumulated) == nil {
			c.CurrentBalance = math.Round(c.CurrentBalance)
			c.TotalAccumulated = math.Round(c.TotalAccumulated)
			out.Categories = append(out.Categories, c)
			if c.IsActive {
				catPct[c.Code] = c.Percentage
			}
			switch c.Code {
			case "RETAINED_EARNINGS":
				out.RetainedEarningsBal = c.CurrentBalance
			case "REINVESTMENT":
				out.ReinvestmentBal = c.CurrentBalance
			case "OWNER_DIVIDEND":
				out.OwnerDividendBal = c.CurrentBalance
			case "RESERVE_FUND":
				out.ReserveFundBal = c.CurrentBalance
			case "MARKETING_GROWTH":
				out.GrowthFundBal = c.CurrentBalance
			}
		}
	}
	catRows.Close()

	// 2. Allocated profit matched by period_from/period_to (not click date) + this month vs prev month
	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(net_profit_amount) FILTER (WHERE status = 'POSTED' AND period_from <= $3::date AND period_to >= $2::date), 0)::float8,
			COALESCE(SUM(net_profit_amount) FILTER (WHERE status = 'POSTED' AND date_trunc('month', period_to) = date_trunc('month', CURRENT_DATE)), 0)::float8,
			COALESCE(SUM(net_profit_amount) FILTER (WHERE status = 'POSTED' AND date_trunc('month', period_to) = date_trunc('month', CURRENT_DATE - interval '1 month')), 0)::float8
		FROM finance.profit_allocations
		WHERE merchant_id = $1
		  AND ($4 = '' OR seller_store_id::text = $4)`, sc.MerchantID, out.PeriodFrom, out.PeriodTo, storeUUID).
		Scan(&out.AllocatedProfit, &out.ThisMonthAllocated, &out.PrevMonthAllocated)
	out.AllocatedProfit = math.Round(out.AllocatedProfit)
	out.UnallocatedProfit = math.Round(math.Max(0, out.RealizedNetProfit-out.AllocatedProfit))

	// 3. Active allocation rule (latest version)
	_ = m.pool.QueryRow(ctx, `
		SELECT id::text, version, frequency, auto_enabled, min_profit_threshold::float8, min_cash_reserve::float8,
		       basis, to_char(effective_date, 'YYYY-MM-DD'), to_char(created_at, 'YYYY-MM-DD HH24:MI')
		FROM finance.profit_allocation_rules
		WHERE merchant_id = $1
		ORDER BY version DESC
		LIMIT 1`, sc.MerchantID).
		Scan(&out.ActiveRule.ID, &out.ActiveRule.Version, &out.ActiveRule.Frequency, &out.ActiveRule.AutoEnabled,
			&out.ActiveRule.MinProfitThreshold, &out.ActiveRule.MinCashReserve, &out.ActiveRule.Basis,
			&out.ActiveRule.EffectiveDate, &out.ActiveRule.CreatedAt)

	// 4. Allocation ledger history (latest 100 entries)
	histRows, err := m.pool.Query(ctx, `
		SELECT
			l.id::text,
			COALESCE(l.allocation_id::text, ''),
			to_char(COALESCE(a.allocation_date, l.created_at::date), 'YYYY-MM-DD'),
			COALESCE(a.period_label, to_char(l.created_at, 'YYYY-MM')),
			COALESCE(a.net_profit_amount, ABS(l.amount))::float8,
			l.category_code,
			l.category_name,
			l.entry_type,
			l.percentage::float8,
			l.amount::float8,
			COALESCE(a.status, 'POSTED'),
			COALESCE(a.approved_by_name, ''),
			l.notes,
			to_char(l.created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI')
		FROM finance.profit_allocation_ledger l
		LEFT JOIN finance.profit_allocations a ON a.id = l.allocation_id
		WHERE l.merchant_id = $1
		  AND ($2 = '' OR l.seller_store_id::text = $2)
		ORDER BY l.created_at DESC
		LIMIT 120`, sc.MerchantID, storeUUID)
	if err == nil {
		reHist := []ProfitLedgerItem{}
		for histRows.Next() {
			var h ProfitLedgerItem
			if histRows.Scan(&h.ID, &h.AllocationID, &h.AllocationDt, &h.PeriodLabel, &h.ProfitAmount,
				&h.CategoryCode, &h.CategoryName, &h.EntryType, &h.Percentage, &h.Amount,
				&h.Status, &h.ApprovedBy, &h.Notes, &h.CreatedAt) == nil {
				out.History = append(out.History, h)
				if h.CategoryCode == "RETAINED_EARNINGS" {
					reHist = append(reHist, h)
				}
			}
		}
		histRows.Close()
		// Compute Retained Earnings totals via full SQL aggregation (not truncated by LIMIT 120)
		_ = m.pool.QueryRow(ctx, `
			SELECT
				COALESCE(SUM(amount) FILTER (WHERE entry_type IN ('ALLOCATION', 'REVERSAL')), 0)::float8,
				COALESCE(SUM(ABS(amount)) FILTER (WHERE entry_type = 'WITHDRAWAL'), 0)::float8,
				COALESCE(SUM(amount) FILTER (WHERE entry_type = 'ADJUSTMENT'), 0)::float8
			FROM finance.profit_allocation_ledger
			WHERE merchant_id = $1
			  AND category_code = 'RETAINED_EARNINGS'
			  AND ($2 = '' OR seller_store_id::text = $2)`, sc.MerchantID, storeUUID).
			Scan(&out.RetainedEarnings.CurrentAddition, &out.RetainedEarnings.Withdrawals, &out.RetainedEarnings.Adjustments)
		out.RetainedEarnings.CurrentAddition = math.Round(out.RetainedEarnings.CurrentAddition)
		out.RetainedEarnings.Withdrawals = math.Round(out.RetainedEarnings.Withdrawals)
		out.RetainedEarnings.Adjustments = math.Round(out.RetainedEarnings.Adjustments)
		out.RetainedEarnings.ClosingBalance = out.RetainedEarningsBal
		out.RetainedEarnings.OpeningBalance = math.Round(out.RetainedEarningsBal - out.RetainedEarnings.CurrentAddition + out.RetainedEarnings.Withdrawals - out.RetainedEarnings.Adjustments)
		out.RetainedEarnings.History = reHist
	}

	// 5. Owner distributions
	distRows, err := m.pool.Query(ctx, `
		SELECT
			id::text, recipient_name, ownership_pct::float8, amount::float8, status,
			approved_name,
			COALESCE(to_char(approved_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), ''),
			COALESCE(to_char(paid_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), ''),
			notes,
			to_char(created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI')
		FROM finance.profit_distributions
		WHERE merchant_id = $1
		ORDER BY created_at DESC
		LIMIT 60`, sc.MerchantID)
	if err == nil {
		for distRows.Next() {
			var d ProfitDistributionItem
			if distRows.Scan(&d.ID, &d.RecipientName, &d.OwnershipPct, &d.Amount, &d.Status,
				&d.ApprovedName, &d.ApprovedAt, &d.PaidAt, &d.Notes, &d.CreatedAt) == nil {
				out.Distributions = append(out.Distributions, d)
			}
		}
		distRows.Close()
	}

	// 6. Monthly trend (last 6 months of allocations + current period net profit)
	mRows, err := m.pool.Query(ctx, `
		SELECT to_char(date_trunc('month', allocation_date), 'YYYY-MM') AS ym,
		       COALESCE(SUM(net_profit_amount) FILTER (WHERE status = 'POSTED'), 0)::float8 AS allocated
		FROM finance.profit_allocations
		WHERE merchant_id = $1 AND allocation_date >= CURRENT_DATE - interval '6 months'
		GROUP BY 1
		ORDER BY 1 ASC`, sc.MerchantID)
	if err == nil {
		for mRows.Next() {
			var pt MonthlyProfitPoint
			if mRows.Scan(&pt.Month, &pt.Allocated) == nil {
				pt.NetProfit = pt.Allocated
				out.MonthlyTrend = append(out.MonthlyTrend, pt)
			}
		}
		mRows.Close()
	}
	curYM := now.Format("2006-01")
	foundCur := false
	for i := range out.MonthlyTrend {
		if out.MonthlyTrend[i].Month == curYM {
			out.MonthlyTrend[i].NetProfit = out.RealizedNetProfit
			foundCur = true
		}
	}
	if !foundCur {
		out.MonthlyTrend = append(out.MonthlyTrend, MonthlyProfitPoint{
			Month:     curYM,
			NetProfit: out.RealizedNetProfit,
			Allocated: out.ThisMonthAllocated,
		})
	}

	// 7. 3-Scenario Profit Forecast (Normal = annualized monthly run rate from current period)
	baseMonthlyProfit := out.RealizedNetProfit
	if ov.Days > 0 && ov.Days < 28 {
		baseMonthlyProfit = math.Round((out.RealizedNetProfit / float64(ov.Days)) * 30.0)
	}
	if baseMonthlyProfit < 0 {
		baseMonthlyProfit = 0
	}
	forecastDefs := []struct {
		key, label string
		mult       float64
	}{
		{"pessimistic", "Pesimistis (-20%)", 0.8},
		{"normal", "Normal (Baseline)", 1.0},
		{"optimistic", "Optimistis (+25%)", 1.25},
	}
	for _, fd := range forecastDefs {
		np := math.Round(baseMonthlyProfit * fd.mult)
		byCat := make([]ForecastCategoryAmount, 0, len(out.Categories))
		for _, c := range out.Categories {
			if !c.IsActive {
				continue
			}
			byCat = append(byCat, ForecastCategoryAmount{
				Code:       c.Code,
				Name:       c.Name,
				Percentage: c.Percentage,
				Amount:     math.Round(np * (c.Percentage / 100.0)),
			})
		}
		out.Forecasts = append(out.Forecasts, ProfitForecastScenario{
			Key:                 fd.key,
			Label:               fd.label,
			GrowthMultiplier:    fd.mult,
			NetProfitForecast:   np,
			RetainedEarnings:    math.Round(np * (catPct["RETAINED_EARNINGS"] / 100.0)),
			Reinvestment:        math.Round(np * (catPct["REINVESTMENT"] / 100.0)),
			OwnerDividend:       math.Round(np * (catPct["OWNER_DIVIDEND"] / 100.0)),
			ReserveFund:         math.Round(np * (catPct["RESERVE_FUND"] / 100.0)),
			MarketingGrowthFund: math.Round(np * (catPct["MARKETING_GROWTH"] / 100.0)),
			ByCategory:          byCat,
		})
	}

	return out, nil
}

type SaveAllocationCategoriesInput struct {
	Categories []struct {
		ID          string  `json:"id"`
		Code        string  `json:"code"`
		Name        string  `json:"name"`
		Description string  `json:"description"`
		Percentage  float64 `json:"percentage"`
		Priority    int     `json:"priority"`
		IsActive    bool    `json:"is_active"`
	} `json:"categories"`
}

func (m *Module) SaveProfitAllocationCategories(ctx context.Context, merchantID, actorID string, in SaveAllocationCategoriesInput) error {
	totalPct := 0.0
	for _, c := range in.Categories {
		if c.IsActive {
			totalPct += c.Percentage
		}
	}
	if math.Abs(totalPct-100.0) > 0.01 {
		return fmt.Errorf("%w: total persentase kategori aktif harus tepat 100%% (saat ini %.2f%%)", ErrInvalidInput, totalPct)
	}
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		for idx, c := range in.Categories {
			name := strings.TrimSpace(c.Name)
			if name == "" {
				continue
			}
			code := strings.ToUpper(strings.TrimSpace(c.Code))
			if code == "" {
				code = "CUSTOM_" + strings.ToUpper(strings.ReplaceAll(name, " ", "_"))
				if len(code) > 38 {
					code = code[:38]
				}
			}
			prio := c.Priority
			if prio <= 0 {
				prio = idx + 1
			}
			if c.ID != "" {
				_, err := tx.Exec(ctx, `
					UPDATE finance.profit_allocation_categories
					SET name = $1, description = $2, percentage = $3, priority = $4, is_active = $5, updated_at = now()
					WHERE id = $6::uuid AND merchant_id = $7`,
					name, strings.TrimSpace(c.Description), c.Percentage, prio, c.IsActive, c.ID, merchantID)
				if err != nil {
					return err
				}
			} else {
				_, err := tx.Exec(ctx, `
					INSERT INTO finance.profit_allocation_categories (merchant_id, code, name, description, percentage, priority, is_active, is_system)
					VALUES ($1, $2, $3, $4, $5, $6, $7, false)
					ON CONFLICT (merchant_id, code) DO UPDATE
					SET name = EXCLUDED.name, description = EXCLUDED.description, percentage = EXCLUDED.percentage,
					    priority = EXCLUDED.priority, is_active = EXCLUDED.is_active, updated_at = now()`,
					merchantID, code, name, strings.TrimSpace(c.Description), c.Percentage, prio, c.IsActive)
				if err != nil {
					return err
				}
			}
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "PROFIT_ALLOCATION_CATEGORIES_UPDATED", "profit_allocation_categories", merchantID, in)
	})
}

func (m *Module) DeleteProfitAllocationCategory(ctx context.Context, merchantID, actorID, catID string) error {
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var isSystem bool
		var name string
		err := tx.QueryRow(ctx, `
			SELECT is_system, name
			FROM finance.profit_allocation_categories
			WHERE id = $1::uuid AND merchant_id = $2`, catID, merchantID).Scan(&isSystem, &name)
		if err != nil {
			return fmt.Errorf("%w: kategori alokasi tidak ditemukan", ErrNotFound)
		}
		if isSystem {
			return fmt.Errorf("%w: kategori default (%s) tidak dapat dihapus", ErrInvalidInput, name)
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM finance.profit_allocation_categories
			WHERE id = $1::uuid AND merchant_id = $2 AND is_system = false`, catID, merchantID); err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "PROFIT_ALLOCATION_CATEGORY_DELETED", "profit_allocation_category", catID, map[string]string{"name": name})
	})
}

type SaveAllocationRuleInput struct {
	Frequency          string  `json:"frequency"`
	AutoEnabled        bool    `json:"auto_enabled"`
	MinProfitThreshold float64 `json:"min_profit_threshold"`
	MinCashReserve     float64 `json:"min_cash_reserve"`
	EffectiveDate      string  `json:"effective_date"`
}

func (m *Module) SaveProfitAllocationRule(ctx context.Context, merchantID, actorID string, in SaveAllocationRuleInput) (ProfitAllocationRule, error) {
	freq := strings.ToUpper(strings.TrimSpace(in.Frequency))
	if freq != "DAILY" && freq != "WEEKLY" && freq != "MONTHLY" {
		freq = "MONTHLY"
	}
	eff := strings.TrimSpace(in.EffectiveDate)
	if eff == "" {
		eff = time.Now().Format("2006-01-02")
	}
	var out ProfitAllocationRule
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var nextVer int
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM finance.profit_allocation_rules WHERE merchant_id = $1`, merchantID).Scan(&nextVer)
		err := tx.QueryRow(ctx, `
			INSERT INTO finance.profit_allocation_rules (merchant_id, version, frequency, auto_enabled, min_profit_threshold, min_cash_reserve, basis, effective_date, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, 'REALIZED_NET_PROFIT', $7::date, NULLIF($8, '')::uuid)
			RETURNING id::text, version, frequency, auto_enabled, min_profit_threshold::float8, min_cash_reserve::float8, basis, to_char(effective_date, 'YYYY-MM-DD'), to_char(created_at, 'YYYY-MM-DD HH24:MI')`,
			merchantID, nextVer, freq, in.AutoEnabled, math.Max(0, in.MinProfitThreshold), math.Max(0, in.MinCashReserve), eff, actorID).
			Scan(&out.ID, &out.Version, &out.Frequency, &out.AutoEnabled, &out.MinProfitThreshold, &out.MinCashReserve, &out.Basis, &out.EffectiveDate, &out.CreatedAt)
		if err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "PROFIT_ALLOCATION_RULE_VERSIONED", "profit_allocation_rule", out.ID, out)
	})
	return out, err
}

type PostAllocationInput struct {
	IdempotencyKey  string  `json:"idempotency_key"`
	PeriodFrom      string  `json:"period_from"`
	PeriodTo        string  `json:"period_to"`
	PeriodLabel     string  `json:"period_label"`
	NetProfitAmount float64 `json:"net_profit_amount"`
	Notes           string  `json:"notes"`
}

func (m *Module) PostProfitAllocation(ctx context.Context, sc Scope, actorID, actorName string, in PostAllocationInput) (string, error) {
	amt := math.Round(in.NetProfitAmount)
	if amt <= 0 {
		return "", fmt.Errorf("%w: nominal profit yang dialokasikan harus lebih dari 0", ErrInvalidInput)
	}
	idem := strings.TrimSpace(in.IdempotencyKey)
	if idem == "" {
		idem = fmt.Sprintf("alloc-%s-%s-%d", in.PeriodFrom, in.PeriodTo, time.Now().Unix())
	}
	if err := m.ensureProfitManagementDefaults(ctx, sc.MerchantID); err != nil {
		return "", err
	}

	// Verify against realized net profit so user cannot allocate unrealized or excessive profit
	ov, err := m.GetOverview(ctx, sc, in.PeriodFrom, in.PeriodTo)
	if err != nil {
		return "", err
	}
	storeUUID := ""
	if strings.TrimSpace(sc.StoreID) != "" && !strings.EqualFold(strings.TrimSpace(sc.StoreID), "ALL") {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}
	var alreadyAllocated float64
	_ = m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(net_profit_amount), 0)::float8
		FROM finance.profit_allocations
		WHERE merchant_id = $1 AND status = 'POSTED'
		  AND period_from <= $3::date AND period_to >= $2::date
		  AND ($4 = '' OR seller_store_id::text = $4)`,
		sc.MerchantID, ov.From, ov.To, storeUUID).Scan(&alreadyAllocated)
	available := math.Round(ov.NetOperatingProfit - alreadyAllocated)
	if amt > available+1 {
		return "", fmt.Errorf("%w: alokasi (Rp%.0f) melebihi profit terealisasi yang tersedia (Rp%.0f)", ErrInvalidInput, amt, math.Max(0, available))
	}

	var allocID string
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		// Idempotency check
		var existingID string
		if tx.QueryRow(ctx, `SELECT id::text FROM finance.profit_allocations WHERE merchant_id = $1 AND idempotency_key = $2`, sc.MerchantID, idem).Scan(&existingID) == nil && existingID != "" {
			allocID = existingID
			return nil
		}

		// Load active categories
		rows, err := tx.Query(ctx, `
			SELECT id::text, code, name, percentage::float8
			FROM finance.profit_allocation_categories
			WHERE merchant_id = $1 AND is_active = true
			ORDER BY priority ASC, created_at ASC`, sc.MerchantID)
		if err != nil {
			return err
		}
		type catRow struct {
			id, code, name string
			pct            float64
		}
		var cats []catRow
		totalPct := 0.0
		for rows.Next() {
			var r catRow
			if rows.Scan(&r.id, &r.code, &r.name, &r.pct) == nil {
				cats = append(cats, r)
				totalPct += r.pct
			}
		}
		rows.Close()
		if len(cats) == 0 || math.Abs(totalPct-100.0) > 0.01 {
			return fmt.Errorf("%w: total persentase kategori alokasi aktif harus 100%%", ErrInvalidInput)
		}

		var ruleVer int
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 1) FROM finance.profit_allocation_rules WHERE merchant_id = $1`, sc.MerchantID).Scan(&ruleVer)
		snap, _ := json.Marshal(cats)

		periodLabel := strings.TrimSpace(in.PeriodLabel)
		if periodLabel == "" {
			periodLabel = ov.From + " s/d " + ov.To
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO finance.profit_allocations (merchant_id, seller_store_id, idempotency_key, allocation_date, period_from, period_to, period_label, net_profit_amount, status, rule_version, rule_snapshot, approved_by, approved_by_name, notes)
			VALUES ($1, NULLIF($2, '')::uuid, $3, CURRENT_DATE, $4::date, $5::date, $6, $7, 'POSTED', $8, $9, NULLIF($10, '')::uuid, $11, $12)
			RETURNING id::text`,
			sc.MerchantID, storeUUID, idem, ov.From, ov.To, periodLabel, amt, ruleVer, snap, actorID, actorName, strings.TrimSpace(in.Notes)).
			Scan(&allocID); err != nil {
			return err
		}

		// Exact rounding: ensure sum of category amounts equals exact amt
		allocatedSum := 0.0
		for i, c := range cats {
			var catAmt float64
			if i == len(cats)-1 {
				catAmt = amt - allocatedSum
			} else {
				catAmt = math.Floor(amt * (c.pct / 100.0))
				allocatedSum += catAmt
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO finance.profit_allocation_ledger (merchant_id, seller_store_id, allocation_id, category_id, category_code, category_name, entry_type, percentage, amount, notes, created_by)
				VALUES ($1, NULLIF($2, '')::uuid, $3::uuid, $4::uuid, $5, $6, 'ALLOCATION', $7, $8, $9, NULLIF($10, '')::uuid)`,
				sc.MerchantID, storeUUID, allocID, c.id, c.code, c.name, c.pct, catAmt, strings.TrimSpace(in.Notes), actorID)
			if err != nil {
				return err
			}
		}

		return m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "PROFIT_ALLOCATION_POSTED", "profit_allocation", allocID, map[string]any{
			"amount": amt, "period": periodLabel, "rule_version": ruleVer,
		})
	})
	return allocID, err
}

func (m *Module) ReverseProfitAllocation(ctx context.Context, merchantID, actorID, allocID, reason string) error {
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE finance.profit_allocations
			SET status = 'REVERSED', reversed_at = now()
			WHERE id = $1::uuid AND merchant_id = $2 AND status = 'POSTED'`, allocID, merchantID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: alokasi tidak ditemukan atau sudah dibatalkan", ErrNotFound)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO finance.profit_allocation_ledger (merchant_id, seller_store_id, allocation_id, category_id, category_code, category_name, entry_type, percentage, amount, notes, created_by)
			SELECT merchant_id, seller_store_id, allocation_id, category_id, category_code, category_name, 'REVERSAL', percentage, -amount, $3, NULLIF($4, '')::uuid
			FROM finance.profit_allocation_ledger
			WHERE merchant_id = $1 AND allocation_id = $2::uuid AND entry_type = 'ALLOCATION'`,
			merchantID, allocID, "Reversal: "+strings.TrimSpace(reason), actorID)
		if err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "PROFIT_ALLOCATION_REVERSED", "profit_allocation", allocID, map[string]string{"reason": reason})
	})
}

func (m *Module) RecordRetainedEarningsMutation(ctx context.Context, merchantID, actorID, entryType string, amount float64, notes string) error {
	et := strings.ToUpper(strings.TrimSpace(entryType))
	if et != "WITHDRAWAL" && et != "ADJUSTMENT" {
		return fmt.Errorf("%w: jenis mutasi harus WITHDRAWAL atau ADJUSTMENT", ErrInvalidInput)
	}
	if amount == 0 {
		return fmt.Errorf("%w: nominal tidak boleh 0", ErrInvalidInput)
	}
	signedAmt := math.Round(amount)
	if et == "WITHDRAWAL" && signedAmt > 0 {
		signedAmt = -signedAmt
	}
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var catID string
		_ = tx.QueryRow(ctx, `SELECT id::text FROM finance.profit_allocation_categories WHERE merchant_id = $1 AND code = 'RETAINED_EARNINGS' LIMIT 1`, merchantID).Scan(&catID)
		_, err := tx.Exec(ctx, `
			INSERT INTO finance.profit_allocation_ledger (merchant_id, category_id, category_code, category_name, entry_type, percentage, amount, notes, created_by)
			VALUES ($1, NULLIF($2, '')::uuid, 'RETAINED_EARNINGS', 'Retained Earnings', $3, 0, $4, $5, NULLIF($6, '')::uuid)`,
			merchantID, catID, et, signedAmt, strings.TrimSpace(notes), actorID)
		if err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "RETAINED_EARNINGS_"+et, "retained_earnings", merchantID, map[string]any{"amount": signedAmt, "notes": notes})
	})
}

type CreateDistributionInput struct {
	RecipientName string  `json:"recipient_name"`
	OwnershipPct  float64 `json:"ownership_pct"`
	Amount        float64 `json:"amount"`
	Notes         string  `json:"notes"`
}

func (m *Module) CreateProfitDistribution(ctx context.Context, merchantID, actorID string, in CreateDistributionInput) (string, error) {
	name := strings.TrimSpace(in.RecipientName)
	if name == "" || in.Amount <= 0 {
		return "", fmt.Errorf("%w: nama penerima dan nominal distribusi wajib diisi", ErrInvalidInput)
	}
	pct := in.OwnershipPct
	if pct <= 0 || pct > 100 {
		pct = 100
	}
	var id string
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var divBal, reservedAmt float64
		_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::float8 FROM finance.profit_allocation_ledger WHERE merchant_id = $1 AND category_code = 'OWNER_DIVIDEND'`, merchantID).Scan(&divBal)
		_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::float8 FROM finance.profit_distributions WHERE merchant_id = $1 AND status IN ('PENDING_APPROVAL', 'APPROVED')`, merchantID).Scan(&reservedAmt)
		avail := math.Max(0, math.Round(divBal-reservedAmt))
		if math.Round(in.Amount) > avail+1 {
			return fmt.Errorf("%w: nominal dividen (Rp%.0f) melebihi saldo Owner Dividend tersedia (Rp%.0f)", ErrInvalidInput, math.Round(in.Amount), avail)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO finance.profit_distributions (merchant_id, recipient_name, ownership_pct, amount, status, notes, created_by)
			VALUES ($1, $2, $3, $4, 'PENDING_APPROVAL', $5, NULLIF($6, '')::uuid)
			RETURNING id::text`,
			merchantID, name, pct, math.Round(in.Amount), strings.TrimSpace(in.Notes), actorID).Scan(&id); err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "OWNER_DIVIDEND_CREATED", "profit_distribution", id, in)
	})
	return id, err
}

func (m *Module) ApproveProfitDistribution(ctx context.Context, merchantID, actorID, actorName, id string) error {
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE finance.profit_distributions
			SET status = 'APPROVED', approved_by = NULLIF($3, '')::uuid, approved_name = $4, approved_at = now(), updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2 AND status = 'PENDING_APPROVAL'`,
			id, merchantID, actorID, actorName)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: distribusi tidak ditemukan atau sudah diproses", ErrNotFound)
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "OWNER_DIVIDEND_APPROVED", "profit_distribution", id, nil)
	})
}

func (m *Module) MarkProfitDistributionPaid(ctx context.Context, merchantID, actorID, id string) error {
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var amt float64
		var recipient string
		err := tx.QueryRow(ctx, `
			SELECT amount::float8, recipient_name
			FROM finance.profit_distributions
			WHERE id = $1::uuid AND merchant_id = $2 AND status = 'APPROVED'`,
			id, merchantID).Scan(&amt, &recipient)
		if err != nil {
			return fmt.Errorf("%w: distribusi harus disetujui (APPROVED) sebelum dibayar", ErrInvalidInput)
		}
		var divBal float64
		_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::float8 FROM finance.profit_allocation_ledger WHERE merchant_id = $1 AND category_code = 'OWNER_DIVIDEND'`, merchantID).Scan(&divBal)
		if amt > math.Round(divBal)+1 {
			return fmt.Errorf("%w: saldo Owner Dividend (Rp%.0f) tidak mencukupi untuk pembayaran Rp%.0f", ErrInvalidInput, math.Max(0, divBal), amt)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE finance.profit_distributions
			SET status = 'PAID', paid_at = now(), updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2 AND status = 'APPROVED'`,
			id, merchantID); err != nil {
			return err
		}
		// Deduct from OWNER_DIVIDEND ledger balance
		var catID string
		_ = tx.QueryRow(ctx, `SELECT id::text FROM finance.profit_allocation_categories WHERE merchant_id = $1 AND code = 'OWNER_DIVIDEND' LIMIT 1`, merchantID).Scan(&catID)
		_, err = tx.Exec(ctx, `
			INSERT INTO finance.profit_allocation_ledger (merchant_id, category_id, category_code, category_name, entry_type, percentage, amount, notes, created_by)
			VALUES ($1, NULLIF($2, '')::uuid, 'OWNER_DIVIDEND', 'Owner Dividend', 'WITHDRAWAL', 0, $3, $4, NULLIF($5, '')::uuid)`,
			merchantID, catID, -amt, "Pembayaran dividen ke "+recipient, actorID)
		if err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "OWNER_DIVIDEND_PAID", "profit_distribution", id, map[string]any{"amount": amt, "recipient": recipient})
	})
}
