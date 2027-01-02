package finance

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

const (
	financialOverviewSoftTTL      = 2 * time.Minute
	financialOverviewTodaySoftTTL = 20 * time.Second
	financialOverviewCacheTTL     = 60 * time.Minute
)

type FinancialOverviewOpts struct {
	ForceRefresh      bool
	Lite              bool // Skips 6-month cash trend & 50 recent activities unused by /dashboard
	IncludeDashExtras bool // Attaches YesterdayNetProfit & Trailing7dPerformance in one response
}

var execOverviewRevalidating sync.Map

type MetricWithTrend struct {
	Current   float64 `json:"current"`
	Previous  float64 `json:"previous"`
	GrowthPct float64 `json:"growth_pct"`
	Trend     string  `json:"trend"` // UP, DOWN, FLAT
	Positive  bool    `json:"positive"`
}

type FinancialHealthRatio struct {
	Name           string  `json:"name"`
	Group          string  `json:"group"` // LIQUIDITY, SOLVENCY, PROFITABILITY, EFFICIENCY
	Value          float64 `json:"value"`
	Unit           string  `json:"unit"` // x, %, days
	Target         string  `json:"target"`
	Status         string  `json:"status"` // HEALTHY, WARNING, CRITICAL
	Interpretation string  `json:"interpretation"`
}

type FinancialAlertInsight struct {
	Kind            string `json:"kind"`     // ALERT, INSIGHT
	Priority        string `json:"priority"` // CRITICAL, HIGH, MEDIUM, LOW
	Title           string `json:"title"`
	FinancialImpact string `json:"financial_impact"`
	SupportingData  string `json:"supporting_data"`
	Action          string `json:"action"`
	Href            string `json:"href"`
}

type RecentFinancialActivity struct {
	ID          string  `json:"id"`
	Date        string  `json:"date"`
	Description string  `json:"description"`
	Category    string  `json:"category"`
	Type        string  `json:"type"` // INCOME, EXPENSE, TRANSFER, ASSET, LIABILITY, DISTRIBUTION
	Amount      float64 `json:"amount"`
	Account     string  `json:"account"`
	Status      string  `json:"status"`
}

type SummaryBreakdown struct {
	// Revenue
	GrossSales           float64 `json:"gross_sales"`
	SellerDiscounts      float64 `json:"seller_discounts"`
	RefundAndReturnTotal float64 `json:"refund_and_return_total"`
	OnlineNetSales       float64 `json:"online_net_sales"`
	OnlineOrders         int     `json:"online_orders"`
	OfflineNetSales      float64 `json:"offline_net_sales"`
	OfflineOrders        int     `json:"offline_orders"`
	TotalOrders          int     `json:"total_orders"`
	TotalUnits           int     `json:"total_units"`
	CancelledOrders      int     `json:"cancelled_orders"`
	CancelledPaidOrders  int     `json:"cancelled_paid_orders"`
	UnpaidOrders         int     `json:"unpaid_orders"`
	ConfirmedEscrow      float64 `json:"confirmed_escrow"`
	ConfirmedOrdersCount int     `json:"confirmed_orders_count"`
	PendingOrdersCount   int     `json:"pending_orders_count"`

	// Expenses & P&L
	COGS                   float64 `json:"cogs"`
	MarketplaceFees        float64 `json:"marketplace_fees"`
	CommissionFees         float64 `json:"commission_fees"`
	ServiceFees            float64 `json:"service_fees"`
	TransactionFees        float64 `json:"transaction_fees"`
	ShippingNetCost        float64 `json:"shipping_net_cost"`
	AffiliateFees          float64 `json:"affiliate_fees"`
	OtherMarketplaceFees   float64 `json:"other_marketplace_fees"`
	AdSpend                float64 `json:"ad_spend"`
	AdTax                  float64 `json:"ad_tax"`
	CostRulesAmt           float64 `json:"cost_rules_amt"`
	PostedExpensesAmt      float64 `json:"posted_expenses_amt"`
	AssetDepreciationAmt   float64 `json:"asset_depreciation_amt"`
	AssetMaintenanceAmt    float64 `json:"asset_maintenance_amt"`
	LoanInterestPenaltyAmt float64 `json:"loan_interest_penalty_amt"`

	// Assets & Liabilities sub-components
	ManualCashBalance          float64 `json:"manual_cash_balance"`
	WalletCashBalance          float64 `json:"wallet_cash_balance"`
	ManualCurrentAssets        float64 `json:"manual_current_assets"`
	RecordedCurrentLiabilities float64 `json:"recorded_current_liabilities"`
	OngoingPOLiabilities       float64 `json:"ongoing_po_liabilities"`
	OverdueLiabilitiesCount    int     `json:"overdue_liabilities_count"`
}

type FinancialOverviewResponse struct {
	PeriodFrom     string `json:"period_from"`
	PeriodTo       string `json:"period_to"`
	PrevPeriodFrom string `json:"prev_period_from"`
	PrevPeriodTo   string `json:"prev_period_to"`
	Days           int    `json:"days"`

	// 1. Summary KPIs
	Revenue         MetricWithTrend `json:"revenue"`
	Expenses        MetricWithTrend `json:"expenses"`
	GrossProfit     MetricWithTrend `json:"gross_profit"`
	OperatingProfit MetricWithTrend `json:"operating_profit"`
	NetProfit       MetricWithTrend `json:"net_profit"`
	NetMarginPct    MetricWithTrend `json:"net_margin_pct"`

	TotalAssets        float64 `json:"total_assets"`
	CurrentAssets      float64 `json:"current_assets"`
	FixedAssets        float64 `json:"fixed_assets"`
	IntangibleAssets   float64 `json:"intangible_assets"`
	InventoryValue     float64 `json:"inventory_value"`
	ReceivablesValue   float64 `json:"receivables_value"`
	TotalLiabilities   float64 `json:"total_liabilities"`
	CurrentLiabilities float64 `json:"current_liabilities"`
	NonCurrentLiab     float64 `json:"non_current_liabilities"`
	OverdueLiabilities float64 `json:"overdue_liabilities"`
	TotalEquity        float64 `json:"total_equity"`
	RetainedEarnings   float64 `json:"retained_earnings"`
	OwnerCapital       float64 `json:"owner_capital"`
	WorkingCapital     float64 `json:"working_capital"`

	// Cash Position
	TotalCashBank       float64 `json:"total_cash_bank"`
	AvailableCash       float64 `json:"available_cash"`
	ReservedCash        float64 `json:"reserved_cash"`
	PendingSettlement   float64 `json:"pending_settlement"`
	OpeningCashBalance  float64 `json:"opening_cash_balance"`
	CashInflow          float64 `json:"cash_inflow"`
	CashOutflow         float64 `json:"cash_outflow"`
	POCashOutflow       float64 `json:"po_cash_outflow"`
	NetCashFlow         float64 `json:"net_cash_flow"`
	OperatingCashFlow   float64 `json:"operating_cash_flow"`
	InvestingCashFlow   float64 `json:"investing_cash_flow"`
	FinancingCashFlow   float64 `json:"financing_cash_flow"`
	CashBurnRateMonthly float64 `json:"cash_burn_rate_monthly"`
	CashRunwayMonths    float64 `json:"cash_runway_months"`
	MinimumCashReserve  float64 `json:"minimum_cash_reserve"`

	// Charts
	DailyPerformance []DailyFinancePoint  `json:"daily_performance"`
	ExpenseBreakdown []AssetChartPoint    `json:"expense_breakdown"`
	CashMonthlyTrend []CashFlowTrendPoint `json:"cash_monthly_trend"`

	// Health, Alerts, Recent
	HealthScore      int                       `json:"health_score"`
	HealthRatios     []FinancialHealthRatio    `json:"health_ratios"`
	AlertsInsights   []FinancialAlertInsight   `json:"alerts_insights"`
	RecentActivities []RecentFinancialActivity `json:"recent_activities"`
	SummaryBreakdown *SummaryBreakdown         `json:"summary_breakdown,omitempty"`

	// Optional combined fields for Executive Dashboard (/dashboard) to eliminate 2 extra round-trips
	YesterdayNetProfit    *float64            `json:"yesterday_net_profit,omitempty"`
	Trailing7dPerformance []DailyFinancePoint `json:"trailing_7d_performance,omitempty"`

	CacheHit bool   `json:"cache_hit"`
	CachedAt string `json:"cached_at,omitempty"`
}

func formatIDR(amount float64) string {
	rounded := int64(math.Round(amount))
	neg := rounded < 0
	if neg {
		rounded = -rounded
	}
	s := fmt.Sprintf("%d", rounded)
	n := len(s)
	if n > 3 {
		var b strings.Builder
		rem := n % 3
		if rem > 0 {
			b.WriteString(s[:rem])
			if n > rem {
				b.WriteByte('.')
			}
		}
		for i := rem; i < n; i += 3 {
			if i > rem {
				b.WriteByte('.')
			}
			b.WriteString(s[i : i+3])
		}
		s = b.String()
	}
	if neg {
		return "-Rp " + s
	}
	return "Rp " + s
}

func makeTrend(curr, prev float64, higherIsBetter bool) MetricWithTrend {
	curr = math.Round(curr*100) / 100
	prev = math.Round(prev*100) / 100
	var pct float64
	if math.Abs(prev) > 0.01 {
		pct = math.Round(((curr-prev)/math.Abs(prev))*1000) / 10
	} else if curr != 0 {
		pct = 100
	}
	trend := "FLAT"
	if curr > prev+0.01 {
		trend = "UP"
	} else if curr < prev-0.01 {
		trend = "DOWN"
	}
	positive := true
	if trend == "UP" {
		positive = higherIsBetter
	} else if trend == "DOWN" {
		positive = !higherIsBetter
	}
	return MetricWithTrend{
		Current:   curr,
		Previous:  prev,
		GrowthPct: pct,
		Trend:     trend,
		Positive:  positive,
	}
}

func (m *Module) GetFinancialOverview(ctx context.Context, sc Scope, fromStr, toStr string, forceRefresh bool) (*FinancialOverviewResponse, error) {
	return m.GetFinancialOverviewOpts(ctx, sc, fromStr, toStr, FinancialOverviewOpts{ForceRefresh: forceRefresh})
}

// revalidateFinancialOverviewAsync refreshes a soft-stale cache entry in the background
// without blocking the caller, deduplicating concurrent refreshes for the same cacheKey.
func (m *Module) revalidateFinancialOverviewAsync(cacheKey string, sc Scope, from, to string, opts FinancialOverviewOpts) {
	if _, loaded := execOverviewRevalidating.LoadOrStore(cacheKey, struct{}{}); loaded {
		return
	}
	go func() {
		defer execOverviewRevalidating.Delete(cacheKey)
		bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		refreshOpts := opts
		refreshOpts.ForceRefresh = true
		_, _ = m.GetFinancialOverviewOpts(bgCtx, sc, from, to, refreshOpts)
	}()
}

// WarmFinancialOverviewAsync pre-populates Redis/memory cache in the background for
// active merchants on default date presets (TODAY, LAST_30_DAYS & LAST_7_DAYS) so initial
// /dashboard and /finance page loads hit warm cache immediately (<1ms).
func (m *Module) WarmFinancialOverviewAsync() {
	if m == nil || m.pool == nil {
		return
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		rows, err := m.pool.Query(bgCtx, `
			SELECT DISTINCT merchant_id::text
			FROM commerce.orders
			LIMIT 10
		`)
		if err != nil {
			return
		}
		var merchants []string
		for rows.Next() {
			var mid string
			if rows.Scan(&mid) == nil && mid != "" {
				merchants = append(merchants, mid)
			}
		}
		rows.Close()

		wib := time.FixedZone("WIB", 7*3600)
		nowWIB := time.Now().In(wib)
		today := nowWIB.Format("2006-01-02")
		from30 := nowWIB.AddDate(0, 0, -29).Format("2006-01-02")
		from7 := nowWIB.AddDate(0, 0, -6).Format("2006-01-02")

		dashOpts := FinancialOverviewOpts{Lite: true, IncludeDashExtras: true}
		for _, mid := range merchants {
			sc := Scope{MerchantID: mid}
			_, _ = m.GetFinancialOverviewOpts(bgCtx, sc, today, today, dashOpts)
			_, _ = m.GetFinancialOverviewOpts(bgCtx, sc, from7, today, dashOpts)
			_, _ = m.GetFinancialOverviewOpts(bgCtx, sc, from30, today, dashOpts)
			_, _ = m.GetFinancialOverview(bgCtx, sc, from30, today, false)
		}
	}()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
