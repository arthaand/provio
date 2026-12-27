package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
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
	Kind           string `json:"kind"` // ALERT, INSIGHT
	Priority       string `json:"priority"` // CRITICAL, HIGH, MEDIUM, LOW
	Title          string `json:"title"`
	FinancialImpact string `json:"financial_impact"`
	SupportingData string `json:"supporting_data"`
	Action         string `json:"action"`
	Href           string `json:"href"`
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
	DailyPerformance []DailyFinancePoint   `json:"daily_performance"`
	ExpenseBreakdown []AssetChartPoint     `json:"expense_breakdown"`
	CashMonthlyTrend []CashFlowTrendPoint  `json:"cash_monthly_trend"`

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

func (m *Module) GetFinancialOverviewOpts(ctx context.Context, sc Scope, fromStr, toStr string, opts FinancialOverviewOpts) (*FinancialOverviewResponse, error) {
	if sc.MerchantID == "" {
		return nil, fmt.Errorf("%w: merchant_id diperlukan", ErrInvalidInput)
	}

	fromDate, toDate, fromWIB, toExclWIB, days := parsePeriodWIB(fromStr, toStr)
	from := fromDate.Format("2006-01-02")
	to := toDate.Format("2006-01-02")
	prevTo := fromDate.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(days - 1))
	prevFromStr := prevFrom.Format("2006-01-02")
	prevToStr := prevTo.Format("2006-01-02")

	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	todayWIBStr := nowWIB.Format("2006-01-02")
	yesterdayWIBStr := nowWIB.AddDate(0, 0, -1).Format("2006-01-02")
	from7WIBStr := nowWIB.AddDate(0, 0, -6).Format("2006-01-02")

	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}
	var storeUUIDParam *string
	if storeUUID != "" {
		storeUUIDParam = &storeUUID
	}
	stKey := storeUUID
	if stKey == "" {
		if filterStores {
			if len(storeUUIDs) == 0 {
				stKey = "NONE"
			} else {
				sorted := append([]string(nil), storeUUIDs...)
				sort.Strings(sorted)
				stKey = "SCOPE:" + strings.Join(sorted, ",")
			}
		} else {
			stKey = "ALL"
		}
	}
	cacheSegment := "v4"
	if opts.Lite && opts.IncludeDashExtras {
		cacheSegment = "v4-dash"
	} else if opts.Lite {
		cacheSegment = "v4-lite"
	}
	cacheKey := fmt.Sprintf("provio:finance:exec-overview:%s:%s:%s:%s:%s", cacheSegment, sc.MerchantID, stKey, from, to)
	softTTL := financialOverviewSoftTTL
	if to >= todayWIBStr {
		softTTL = financialOverviewTodaySoftTTL
	}
	if !opts.ForceRefresh && m.cache != nil {
		if raw, ok, err := m.cache.Get(ctx, cacheKey); err == nil && ok && len(raw) > 0 {
			var cached FinancialOverviewResponse
			if err := json.Unmarshal(raw, &cached); err == nil {
				cached.CacheHit = true
				if cachedAt, err := time.Parse(time.RFC3339, cached.CachedAt); err != nil || time.Since(cachedAt) >= softTTL {
					m.revalidateFinancialOverviewAsync(cacheKey, sc, from, to, opts)
				}
				return &cached, nil
			}
		}
	}

	// Execute all independent data queries concurrently (eliminating 4x redundant GetOverview calls!)
	var (
		wg sync.WaitGroup

		currPL  FinanceOverview
		currErr error
		prevPL  FinanceOverview

		extraYesterdayProfit *float64
		extraTrailing7d      []DailyFinancePoint

		// Assets lightweight aggregates
		manualCurAssets, fixedAssets, intangibleAssets, invValue float64

		// Liabilities lightweight aggregates
		curLiab, nonCurLiab, overdueLiab, poCur float64
		overdueCnt                              int

		// Cash Flow lightweight aggregates
		totalCashBank, reservedCash, manualBal, walletBal float64
		cashInflow, cashOutflow, opCF, invCF, finCF       float64
		cashMonthlyTrend                                  []CashFlowTrendPoint
		recentActivities                                  []RecentFinancialActivity

		// Retained earnings
		retainedEarnings float64
		poCashOutflow    float64

		// Excluded orders breakdown for dashboard note
		cancelledOrders     int
		cancelledPaidOrders int
		unpaidOrders        int
	)

	// 1. Current P&L (slim mode: skips unused diagnostics & full-table month span scan)
	wg.Add(1)
	go func() {
		defer wg.Done()
		currPL, currErr = m.getOverviewSlim(ctx, sc, from, to)
	}()

	// 2. Previous P&L (slim mode for growth % & trend)
	wg.Add(1)
	go func() {
		defer wg.Done()
		prevPL, _ = m.getOverviewSlim(ctx, sc, prevFromStr, prevToStr)
	}()

	// 2b. Optional Dashboard extras (trailing 7-day trend on Today view, or Yesterday P&L on non-Today view)
	if opts.IncludeDashExtras {
		if from == todayWIBStr && to == todayWIBStr {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if t7, err := m.getOverviewSlim(ctx, sc, from7WIBStr, todayWIBStr); err == nil {
					extraTrailing7d = t7.DailyTrend
				}
			}()
		} else if !(from == yesterdayWIBStr && to == yesterdayWIBStr) && !(prevFromStr == yesterdayWIBStr && prevToStr == yesterdayWIBStr) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if yPL, err := m.getOverviewSlim(ctx, sc, yesterdayWIBStr, yesterdayWIBStr); err == nil {
					v := yPL.NetOperatingProfit
					extraYesterdayProfit = &v
				}
			}()
		}
	}

	// 3. Assets + Inventory Valuation (pre-aggregated Hash Join, ~128x faster than 10k LATERAL loops)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = m.pool.QueryRow(ctx, `
			SELECT
				COALESCE(SUM(net_book_value) FILTER (WHERE asset_class = 'CURRENT'), 0),
				COALESCE(SUM(net_book_value) FILTER (WHERE asset_class = 'FIXED'), 0),
				COALESCE(SUM(net_book_value) FILTER (WHERE asset_class = 'INTANGIBLE'), 0)
			FROM finance.assets
			WHERE merchant_id = $1::uuid
			  AND status <> 'DISPOSED'
			  AND ($2::uuid IS NULL OR seller_store_id = $2::uuid)
		`, sc.MerchantID, storeUUIDParam).Scan(&manualCurAssets, &fixedAssets, &intangibleAssets)

		_ = m.pool.QueryRow(ctx, `
			WITH stock AS (
				SELECT ib.variant_id, SUM(GREATEST(0, ib.on_hand) + GREATEST(0, ib.incoming))::float8 AS qty
				FROM inventory.inventory_balances ib
				WHERE ib.merchant_id = $1::uuid
				  AND (ib.on_hand > 0 OR ib.incoming > 0)
				  AND ($2::uuid IS NULL OR ib.seller_store_id IS NULL OR ib.seller_store_id = $2::uuid)
				GROUP BY ib.variant_id
				HAVING SUM(GREATEST(0, ib.on_hand) + GREATEST(0, ib.incoming)) > 0
			),
			allowed_variants AS (
				SELECT m.master_variant_id AS vid
				FROM inventory.channel_sku_mappings m
				JOIN inventory.channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
				WHERE $2::uuid IS NOT NULL AND m.merchant_id = $1::uuid AND m.master_variant_id IS NOT NULL AND ca.seller_store_id = $2::uuid
				UNION
				SELECT pv2.id AS vid
				FROM inventory.channel_sku_mappings m
				JOIN inventory.channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
				JOIN inventory.product_variants pv2 ON pv2.merchant_id = m.merchant_id AND pv2.product_id = m.master_product_id
				WHERE $2::uuid IS NOT NULL AND m.merchant_id = $1::uuid AND m.master_variant_id IS NULL AND m.master_product_id IS NOT NULL AND ca.seller_store_id = $2::uuid
			),
			po_latest AS (
				SELECT DISTINCT ON (variant_id) variant_id, unit_cost
				FROM procure.purchase_order_items
				WHERE merchant_id = $1::uuid AND unit_cost > 0
				ORDER BY variant_id, created_at DESC
			),
			pc_by_var AS (
				SELECT DISTINCT ON (variant_id) variant_id, cogs
				FROM insight.product_cost
				WHERE merchant_id = $1::uuid AND variant_id IS NOT NULL AND cogs > 0
				ORDER BY variant_id
			),
			pc_by_sku AS (
				SELECT DISTINCT ON (variation_sku) variation_sku, cogs
				FROM insight.product_cost
				WHERE merchant_id = $1::uuid AND variation_sku <> '' AND cogs > 0
				ORDER BY variation_sku
			)
			SELECT COALESCE(SUM(st.qty * COALESCE(NULLIF(pv.cost_price, 0), po.unit_cost, pcv.cogs, pcs.cogs, 0)), 0)
			FROM stock st
			JOIN inventory.product_variants pv ON pv.id = st.variant_id AND pv.merchant_id = $1::uuid
			LEFT JOIN po_latest po ON COALESCE(pv.cost_price, 0) = 0 AND po.variant_id = pv.id
			LEFT JOIN pc_by_var pcv ON COALESCE(pv.cost_price, 0) = 0 AND po.unit_cost IS NULL AND pcv.variant_id = pv.id
			LEFT JOIN pc_by_sku pcs ON COALESCE(pv.cost_price, 0) = 0 AND po.unit_cost IS NULL AND pcv.cogs IS NULL AND pcs.variation_sku = pv.sku
			WHERE ($2::uuid IS NULL OR pv.id IN (SELECT vid FROM allowed_variants))
		`, sc.MerchantID, storeUUIDParam).Scan(&invValue)
	}()

	// 4. Liabilities Summary + Ongoing Purchase Orders (anti-duplication by po_number)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = m.pool.QueryRow(ctx, `
			SELECT
				COALESCE(SUM(outstanding_amount) FILTER (WHERE liability_class = 'CURRENT'), 0),
				COALESCE(SUM(outstanding_amount) FILTER (WHERE liability_class = 'NON_CURRENT'), 0),
				COALESCE(SUM(outstanding_amount) FILTER (WHERE due_date < CURRENT_DATE), 0),
				COUNT(*) FILTER (WHERE due_date < CURRENT_DATE)
			FROM finance.liabilities
			WHERE merchant_id = $1::uuid
			  AND status NOT IN ('PAID', 'CANCELLED')
			  AND ($2::uuid IS NULL OR seller_store_id = $2::uuid)
		`, sc.MerchantID, storeUUIDParam).Scan(&curLiab, &nonCurLiab, &overdueLiab, &overdueCnt)

		var poOverdue float64
		var poOverdueCnt int
		_ = m.pool.QueryRow(ctx, `
			SELECT
				COALESCE(SUM(po.total_amount), 0),
				COALESCE(SUM(po.total_amount) FILTER (WHERE po.expected_delivery_date < CURRENT_DATE), 0),
				COUNT(*) FILTER (WHERE po.expected_delivery_date < CURRENT_DATE)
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
		`, sc.MerchantID).Scan(&poCur, &poOverdue, &poOverdueCnt)
		curLiab += poCur
		overdueLiab += poOverdue
		overdueCnt += poOverdueCnt
	}()

	// 5. Retained Earnings (single SUM query)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(amount), 0)
			FROM finance.profit_allocation_ledger
			WHERE merchant_id = $1::uuid
			  AND category_code = 'RETAINED_EARNINGS'
			  AND ($2::uuid IS NULL OR seller_store_id = $2::uuid)
		`, sc.MerchantID, storeUUIDParam).Scan(&retainedEarnings)
	}()

	// 6. Cash Position (always needed for Health Score) + 6-Month Cash Trend (skipped in Lite mode)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(current_balance), 0), COALESCE(SUM(reserved_balance), 0)
			FROM finance.cash_accounts
			WHERE merchant_id = $1::uuid AND is_active = true
			  AND ($2::uuid IS NULL OR seller_store_id = $2::uuid)
		`, sc.MerchantID, storeUUIDParam).Scan(&manualBal, &reservedCash)

		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(last.balance_after), 0)
			FROM inventory.channel_accounts ca
			JOIN LATERAL (
				SELECT w.balance_after FROM finance.wallet_transactions w
				WHERE w.channel_account_id = ca.id AND w.effective
				ORDER BY w.occurred_at DESC, w.seq DESC LIMIT 1
			) last ON true
			WHERE ca.merchant_id = $1::uuid AND ca.connection_status = 'CONNECTED'
			  AND ($2::uuid IS NULL OR ca.seller_store_id = $2::uuid)
		`, sc.MerchantID, storeUUIDParam).Scan(&walletBal)
		totalCashBank = math.Round(manualBal + walletBal)

		if opts.Lite {
			cashMonthlyTrend = []CashFlowTrendPoint{}
			return
		}

		// 6-month trend + period cash flow from wallet_transactions & cash_transactions
		sixMoFirst := time.Date(nowWIB.Year(), nowWIB.Month(), 1, 0, 0, 0, 0, wib).AddDate(0, -5, 0)
		sixMoAgo := sixMoFirst.Format("2006-01-02")
		mMap := map[string]*CashFlowTrendPoint{}
		for i := 5; i >= 0; i-- {
			ym := nowWIB.AddDate(0, -i, 0).Format("2006-01")
			mMap[ym] = &CashFlowTrendPoint{Period: ym}
		}

		// Wallet inflows/outflows (excluding withdrawals) — sargable timestamptz & native UUID
		if wRows, err := m.pool.Query(ctx, `
			SELECT
				TO_CHAR((w.occurred_at AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM') AS ym,
				COALESCE(SUM(w.amount) FILTER (WHERE w.amount > 0), 0)::float8 AS inf,
				COALESCE(SUM(ABS(w.amount)) FILTER (WHERE w.amount < 0), 0)::float8 AS outf,
				COALESCE(SUM(w.amount) FILTER (WHERE w.amount > 0 AND w.occurred_at >= $3 AND w.occurred_at < $4), 0)::float8 AS p_inf,
				COALESCE(SUM(ABS(w.amount)) FILTER (WHERE w.amount < 0 AND w.occurred_at >= $3 AND w.occurred_at < $4), 0)::float8 AS p_outf
			FROM finance.wallet_transactions w
			JOIN inventory.channel_accounts ca ON ca.id = w.channel_account_id
			WHERE w.merchant_id = $1::uuid AND w.effective = true AND w.category <> 'WITHDRAWAL'
			  AND w.occurred_at >= $2
			  AND ($5::uuid IS NULL OR ca.seller_store_id = $5::uuid)
			GROUP BY 1
		`, sc.MerchantID, sixMoFirst, fromWIB, toExclWIB, storeUUIDParam); err == nil {
			defer wRows.Close()
			for wRows.Next() {
				var ym string
				var inf, outf, pInf, pOutf float64
				if err := wRows.Scan(&ym, &inf, &outf, &pInf, &pOutf); err == nil {
					if pt, ok := mMap[ym]; ok {
						pt.Inflow += inf
						pt.Outflow += outf
					}
					cashInflow += pInf
					cashOutflow += pOutf
					opCF += pInf - pOutf
				}
			}
		}

		// Manual cash_transactions
		if cRows, err := m.pool.Query(ctx, `
			SELECT
				TO_CHAR(tx_date, 'YYYY-MM') AS ym,
				direction, activity_type,
				COALESCE(SUM(amount), 0)::float8,
				COALESCE(SUM(amount) FILTER (WHERE tx_date BETWEEN $3::date AND $4::date), 0)::float8
			FROM finance.cash_transactions
			WHERE merchant_id = $1::uuid AND status = 'POSTED'
			  AND direction <> 'TRANSFER' AND activity_type <> 'INTERNAL_TRANSFER'
			  AND tx_date >= $2::date
			  AND ($5::uuid IS NULL OR seller_store_id = $5::uuid)
			GROUP BY 1, 2, 3
		`, sc.MerchantID, sixMoAgo, from, to, storeUUIDParam); err == nil {
			defer cRows.Close()
			for cRows.Next() {
				var ym, dir, act string
				var amt, pAmt float64
				if err := cRows.Scan(&ym, &dir, &act, &amt, &pAmt); err == nil {
					if pt, ok := mMap[ym]; ok {
						if dir == "INFLOW" {
							pt.Inflow += amt
						} else {
							pt.Outflow += amt
						}
					}
					if dir == "INFLOW" {
						cashInflow += pAmt
						if act == "INVESTING" { invCF += pAmt } else if act == "FINANCING" { finCF += pAmt } else { opCF += pAmt }
					} else {
						cashOutflow += pAmt
						if act == "INVESTING" { invCF -= pAmt } else if act == "FINANCING" { finCF -= pAmt } else { opCF -= pAmt }
					}
				}
			}
		}

		// Posted expense_entries
		if eRows, err := m.pool.Query(ctx, `
			SELECT
				TO_CHAR(entry_date, 'YYYY-MM') AS ym,
				COALESCE(SUM(amount), 0)::float8,
				COALESCE(SUM(amount) FILTER (WHERE entry_date BETWEEN $3::date AND $4::date), 0)::float8
			FROM finance.expense_entries
			WHERE merchant_id = $1::uuid AND status = 'POSTED'
			  AND entry_date >= $2::date
			  AND ($5::uuid IS NULL OR seller_store_id = $5::uuid)
			GROUP BY 1
		`, sc.MerchantID, sixMoAgo, from, to, storeUUIDParam); err == nil {
			defer eRows.Close()
			for eRows.Next() {
				var ym string
				var amt, pAmt float64
				if err := eRows.Scan(&ym, &amt, &pAmt); err == nil {
					if pt, ok := mMap[ym]; ok {
						pt.Outflow += amt
					}
					cashOutflow += pAmt
					poCashOutflow += pAmt
					opCF -= pAmt
				}
			}
		}

		// Liability payments (principal & interest/penalty)
		if lpRows, err := m.pool.Query(ctx, `
			SELECT
				TO_CHAR(p.payment_date, 'YYYY-MM') AS ym,
				l.liability_type,
				COALESCE(SUM(p.principal_paid), 0)::float8,
				COALESCE(SUM(p.interest_paid + p.penalty_paid), 0)::float8,
				COALESCE(SUM(p.principal_paid) FILTER (WHERE p.payment_date BETWEEN $3::date AND $4::date), 0)::float8,
				COALESCE(SUM(p.interest_paid + p.penalty_paid) FILTER (WHERE p.payment_date BETWEEN $3::date AND $4::date), 0)::float8
			FROM finance.liability_payments p
			JOIN finance.liabilities l ON l.id = p.liability_id
			WHERE p.merchant_id = $1::uuid AND p.status = 'PAID'
			  AND p.payment_date >= $2::date
			  AND ($5::uuid IS NULL OR l.seller_store_id = $5::uuid)
			GROUP BY 1, 2
		`, sc.MerchantID, sixMoAgo, from, to, storeUUIDParam); err == nil {
			defer lpRows.Close()
			for lpRows.Next() {
				var ym, lType string
				var prin, intr, pPrin, pIntr float64
				if err := lpRows.Scan(&ym, &lType, &prin, &intr, &pPrin, &pIntr); err == nil {
					if pt, ok := mMap[ym]; ok {
						pt.Outflow += prin + intr
					}
					cashOutflow += pPrin + pIntr
					if lType == "LOAN" || lType == "LONG_TERM" {
						finCF -= pPrin
					} else {
						opCF -= pPrin
					}
					opCF -= pIntr
				}
			}
		}

		// Fixed/Intangible Asset acquisitions (Investing Outflow) & disposals (Investing Inflow)
		if aRows, err := m.pool.Query(ctx, `
			SELECT TO_CHAR(acquisition_date, 'YYYY-MM'), COALESCE(SUM(acquisition_cost), 0)::float8,
			       COALESCE(SUM(acquisition_cost) FILTER (WHERE acquisition_date BETWEEN $3::date AND $4::date), 0)::float8
			FROM finance.assets
			WHERE merchant_id = $1::uuid AND asset_class IN ('FIXED', 'INTANGIBLE') AND acquisition_cost > 0
			  AND acquisition_date >= $2::date AND ($5::uuid IS NULL OR seller_store_id = $5::uuid)
			GROUP BY 1
		`, sc.MerchantID, sixMoAgo, from, to, storeUUIDParam); err == nil {
			defer aRows.Close()
			for aRows.Next() {
				var ym string
				var amt, pAmt float64
				if err := aRows.Scan(&ym, &amt, &pAmt); err == nil {
					if pt, ok := mMap[ym]; ok {
						pt.Outflow += amt
					}
					cashOutflow += pAmt
					invCF -= pAmt
				}
			}
		}
		if dRows, err := m.pool.Query(ctx, `
			SELECT TO_CHAR(d.disposal_date, 'YYYY-MM'), COALESCE(SUM(d.disposal_value), 0)::float8,
			       COALESCE(SUM(d.disposal_value) FILTER (WHERE d.disposal_date BETWEEN $3::date AND $4::date), 0)::float8
			FROM finance.asset_disposals d
			JOIN finance.assets a ON a.id = d.asset_id
			WHERE d.merchant_id = $1::uuid AND d.disposal_value > 0
			  AND d.disposal_date >= $2::date AND ($5::uuid IS NULL OR a.seller_store_id = $5::uuid)
			GROUP BY 1
		`, sc.MerchantID, sixMoAgo, from, to, storeUUIDParam); err == nil {
			defer dRows.Close()
			for dRows.Next() {
				var ym string
				var amt, pAmt float64
				if err := dRows.Scan(&ym, &amt, &pAmt); err == nil {
					if pt, ok := mMap[ym]; ok {
						pt.Inflow += amt
					}
					cashInflow += pAmt
					invCF += pAmt
				}
			}
		}

		// Paid Owner Dividends (Financing Outflow)
		if dvRows, err := m.pool.Query(ctx, `
			SELECT TO_CHAR(COALESCE(paid_at, updated_at), 'YYYY-MM'), COALESCE(SUM(amount), 0)::float8,
			       COALESCE(SUM(amount) FILTER (WHERE COALESCE(paid_at, updated_at)::date BETWEEN $3::date AND $4::date), 0)::float8
			FROM finance.profit_distributions
			WHERE merchant_id = $1::uuid AND status = 'PAID'
			  AND COALESCE(paid_at, updated_at)::date >= $2::date
			GROUP BY 1
		`, sc.MerchantID, sixMoAgo, from, to); err == nil {
			defer dvRows.Close()
			for dvRows.Next() {
				var ym string
				var amt, pAmt float64
				if err := dvRows.Scan(&ym, &amt, &pAmt); err == nil {
					if pt, ok := mMap[ym]; ok {
						pt.Outflow += amt
					}
					cashOutflow += pAmt
					finCF -= pAmt
				}
			}
		}

		// PO Cash / CBD (paid upfront -> Operating Cash Outflow: Inventory Purchases)
		if pcRows, err := m.pool.Query(ctx, `
			SELECT TO_CHAR(po.order_date, 'YYYY-MM'), COALESCE(SUM(po.total_amount), 0)::float8,
			       COALESCE(SUM(po.total_amount) FILTER (WHERE po.order_date BETWEEN $3::date AND $4::date), 0)::float8
			FROM procure.purchase_orders po
			JOIN procure.suppliers s ON s.id = po.supplier_id
			WHERE po.merchant_id = $1::uuid
			  AND po.status IN ('ORDERED', 'PARTIALLY_RECEIVED', 'COMPLETED')
			  AND s.payment_terms IN ('CASH', 'CBD')
			  AND po.total_amount > 0
			  AND po.order_date >= $2::date
			GROUP BY 1
		`, sc.MerchantID, sixMoAgo, from, to); err == nil {
			defer pcRows.Close()
			for pcRows.Next() {
				var ym string
				var amt, pAmt float64
				if err := pcRows.Scan(&ym, &amt, &pAmt); err == nil {
					if pt, ok := mMap[ym]; ok {
						pt.Outflow += amt
					}
					cashOutflow += pAmt
					poCashOutflow += pAmt
					opCF -= pAmt
				}
			}
		}

		runningPos := totalCashBank
		cashMonthlyTrend = make([]CashFlowTrendPoint, 0, 6)
		for i := 5; i >= 0; i-- {
			ym := nowWIB.AddDate(0, -i, 0).Format("2006-01")
			pt := mMap[ym]
			pt.Inflow = math.Round(pt.Inflow)
			pt.Outflow = math.Round(pt.Outflow)
			pt.Net = math.Round(pt.Inflow - pt.Outflow)
			cashMonthlyTrend = append(cashMonthlyTrend, *pt)
		}
		for i := len(cashMonthlyTrend) - 1; i >= 0; i-- {
			cashMonthlyTrend[i].Position = math.Round(runningPos)
			runningPos -= cashMonthlyTrend[i].Net
		}
	}()

	// 7. Recent 50 activities (parallelized & bounded per source table; skipped in Lite mode)
	if !opts.Lite {
		thirtyDaysAgoWIB := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, -30)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rRows, err := m.pool.Query(ctx, `
			SELECT id, dt, descr, cat, typ, amt, acct, st FROM (
				(SELECT tx_code AS id, TO_CHAR(tx_date, 'YYYY-MM-DD') AS dt,
				        COALESCE(NULLIF(description, ''), NULLIF(counterparty, ''), category) AS descr,
				        category AS cat,
				        CASE WHEN direction = 'INFLOW' THEN 'INCOME' WHEN direction = 'TRANSFER' THEN 'TRANSFER' ELSE 'EXPENSE' END AS typ,
				        amount::float8 AS amt, 'Cash Flow' AS acct, status AS st
				 FROM finance.cash_transactions
				 WHERE merchant_id = $1::uuid AND ($2::uuid IS NULL OR seller_store_id = $2::uuid)
				 ORDER BY tx_date DESC LIMIT 50)
				UNION ALL
				(SELECT e.entry_code AS id, TO_CHAR(e.entry_date, 'YYYY-MM-DD') AS dt,
				        e.title AS descr, COALESCE(cc.name, 'Operational Expense') AS cat,
				        'EXPENSE' AS typ, e.amount::float8 AS amt, 'Expense Ledger' AS acct, e.status AS st
				 FROM finance.expense_entries e
				 LEFT JOIN finance.cost_categories cc ON cc.id = e.category_id
				 WHERE e.merchant_id = $1::uuid AND e.status = 'POSTED' AND ($2::uuid IS NULL OR e.seller_store_id = $2::uuid)
				 ORDER BY e.entry_date DESC LIMIT 50)
				UNION ALL
				(SELECT 'WLT-' || TO_CHAR((w.occurred_at AT TIME ZONE 'Asia/Jakarta')::date, 'YYYYMMDD') AS id,
				        TO_CHAR((w.occurred_at AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS dt,
				        COUNT(*)::text || ' mutasi wallet ' || COALESCE(NULLIF(ca.store_name, ''), 'Shopee') || ' (' || w.category || ')' AS descr,
				        CASE WHEN w.category = 'ORDER' THEN 'Marketplace Settlement' WHEN w.category = 'ADS' THEN 'Advertising' ELSE w.category END AS cat,
				        CASE WHEN w.category = 'WITHDRAWAL' THEN 'TRANSFER' WHEN SUM(w.amount) >= 0 THEN 'INCOME' ELSE 'EXPENSE' END AS typ,
				        ABS(SUM(w.amount))::float8 AS amt, COALESCE(NULLIF(ca.store_name, ''), 'Shopee') || ' Wallet' AS acct, 'POSTED' AS st
				 FROM finance.wallet_transactions w
				 JOIN inventory.channel_accounts ca ON ca.id = w.channel_account_id
				 WHERE w.merchant_id = $1::uuid AND w.effective = true
				   AND w.occurred_at >= $3
				   AND ($2::uuid IS NULL OR ca.seller_store_id = $2::uuid)
				 GROUP BY (w.occurred_at AT TIME ZONE 'Asia/Jakarta')::date, w.category, ca.store_name
				 ORDER BY dt DESC LIMIT 50)
				UNION ALL
				(SELECT l.liability_code AS id, TO_CHAR(p.payment_date, 'YYYY-MM-DD') AS dt,
				        'Pembayaran: ' || l.name AS descr, l.category AS cat, 'LIABILITY' AS typ,
				        p.total_paid::float8 AS amt, COALESCE(NULLIF(p.bank_account, ''), 'Liability') AS acct, p.status AS st
				 FROM finance.liability_payments p
				 JOIN finance.liabilities l ON l.id = p.liability_id
				 WHERE p.merchant_id = $1::uuid AND p.status = 'PAID' AND ($2::uuid IS NULL OR l.seller_store_id = $2::uuid)
				 ORDER BY p.payment_date DESC LIMIT 50)
				UNION ALL
				(SELECT asset_code AS id, TO_CHAR(acquisition_date, 'YYYY-MM-DD') AS dt,
				        'Perolehan Aset: ' || name AS descr, category AS cat, 'ASSET' AS typ,
				        acquisition_cost::float8 AS amt, 'Asset Management' AS acct, status AS st
				 FROM finance.assets
				 WHERE merchant_id = $1::uuid AND asset_class IN ('FIXED', 'INTANGIBLE') AND acquisition_cost > 0 AND ($2::uuid IS NULL OR seller_store_id = $2::uuid)
				 ORDER BY acquisition_date DESC LIMIT 50)
				UNION ALL
				(SELECT 'DIV-' || TO_CHAR(COALESCE(paid_at, updated_at), 'YYYYMMDD') AS id,
				        TO_CHAR(COALESCE(paid_at, updated_at), 'YYYY-MM-DD') AS dt,
				        'Dividen Pemilik: ' || recipient_name AS descr, 'Owner Dividend' AS cat, 'DISTRIBUTION' AS typ,
				        amount::float8 AS amt, 'Profit Distribution' AS acct, status AS st
				 FROM finance.profit_distributions
				 WHERE merchant_id = $1::uuid AND status = 'PAID'
				 ORDER BY COALESCE(paid_at, updated_at) DESC LIMIT 50)
				UNION ALL
				(SELECT po.po_number AS id,
				        TO_CHAR(po.order_date, 'YYYY-MM-DD') AS dt,
				        'PO Cash Lunas: ' || po.po_number || ' (' || COALESCE(s.name, 'Supplier') || ')' AS descr,
				        'Inventory Purchases' AS cat, 'EXPENSE' AS typ,
				        po.total_amount::float8 AS amt, 'Purchase Order (Cash)' AS acct, po.status AS st
				 FROM procure.purchase_orders po
				 JOIN procure.suppliers s ON s.id = po.supplier_id
				 WHERE po.merchant_id = $1::uuid
				   AND po.status IN ('ORDERED', 'PARTIALLY_RECEIVED', 'COMPLETED')
				   AND s.payment_terms IN ('CASH', 'CBD')
				   AND po.total_amount > 0
				 ORDER BY po.order_date DESC LIMIT 50)
			) u
			ORDER BY dt DESC
			LIMIT 50
		`, sc.MerchantID, storeUUIDParam, thirtyDaysAgoWIB); err == nil {
				defer rRows.Close()
				for rRows.Next() {
					var a RecentFinancialActivity
					if err := rRows.Scan(&a.ID, &a.Date, &a.Description, &a.Category, &a.Type, &a.Amount, &a.Account, &a.Status); err == nil {
						a.Amount = math.Round(a.Amount)
						recentActivities = append(recentActivities, a)
					}
				}
			}
		}()
	}

	if !filterStores || len(storeUUIDs) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.pool.QueryRow(ctx, `
				SELECT
					COUNT(*) FILTER (WHERE o.order_status = 'CANCELLED')::int,
					COUNT(*) FILTER (WHERE o.order_status = 'CANCELLED' AND (COALESCE(o.raw_payload->>'cod', '') = 'true' OR COALESCE(NULLIF(o.raw_payload->>'pay_time', ''), '0') <> '0'))::int,
					COUNT(*) FILTER (WHERE o.order_status = 'UNPAID')::int
				FROM inventory.orders o
				WHERE o.merchant_id = $1::uuid
				  AND o.order_status IN ('CANCELLED', 'UNPAID')
				  AND o.order_date >= $2 AND o.order_date < $3
				  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			`, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs).Scan(&cancelledOrders, &cancelledPaidOrders, &unpaidOrders)
		}()
	}

	wg.Wait()
	if currErr != nil {
		return nil, fmt.Errorf("current P&L: %w", currErr)
	}

	currExpenses := currPL.COGS + currPL.TotalMarketplaceFees + currPL.AdSpend + currPL.ConfiguredCostRulesAmt + currPL.PostedExpensesAmt + currPL.AssetDepreciationAmt + currPL.AssetMaintenanceAmt + currPL.LoanInterestPenaltyAmt
	prevExpenses := prevPL.COGS + prevPL.TotalMarketplaceFees + prevPL.AdSpend + prevPL.ConfiguredCostRulesAmt + prevPL.PostedExpensesAmt + prevPL.AssetDepreciationAmt + prevPL.AssetMaintenanceAmt + prevPL.LoanInterestPenaltyAmt

	resp := &FinancialOverviewResponse{
		PeriodFrom:       from,
		PeriodTo:         to,
		PrevPeriodFrom:   prevFromStr,
		PrevPeriodTo:     prevToStr,
		Days:             days,
		Revenue:          makeTrend(currPL.NetSales, prevPL.NetSales, true),
		Expenses:         makeTrend(currExpenses, prevExpenses, false),
		GrossProfit:      makeTrend(currPL.GrossProfit, prevPL.GrossProfit, true),
		OperatingProfit:  makeTrend(currPL.NetOperatingProfit, prevPL.NetOperatingProfit, true),
		NetProfit:        makeTrend(currPL.NetOperatingProfit, prevPL.NetOperatingProfit, true),
		NetMarginPct:     makeTrend(currPL.NetMarginPct, prevPL.NetMarginPct, true),
		DailyPerformance: currPL.DailyTrend,
		ExpenseBreakdown: []AssetChartPoint{},
		CashMonthlyTrend: cashMonthlyTrend,
		HealthRatios:     []FinancialHealthRatio{},
		AlertsInsights:   []FinancialAlertInsight{},
		RecentActivities: recentActivities,
	}
	if resp.RecentActivities == nil {
		resp.RecentActivities = []RecentFinancialActivity{}
	}
	if opts.IncludeDashExtras {
		if from == yesterdayWIBStr && to == yesterdayWIBStr {
			y := currPL.NetOperatingProfit
			resp.YesterdayNetProfit = &y
		} else if prevFromStr == yesterdayWIBStr && prevToStr == yesterdayWIBStr {
			y := prevPL.NetOperatingProfit
			resp.YesterdayNetProfit = &y
		} else if extraYesterdayProfit != nil {
			resp.YesterdayNetProfit = extraYesterdayProfit
		}
		if len(extraTrailing7d) > 0 {
			resp.Trailing7dPerformance = extraTrailing7d
		}
	}

	// Expense Breakdown
	expParts := []AssetChartPoint{
		{Label: "HPP / COGS", Value: math.Round(currPL.COGS)},
		{Label: "Biaya Marketplace", Value: math.Round(currPL.TotalMarketplaceFees)},
		{Label: "Iklan & Promosi", Value: math.Round(currPL.AdSpend)},
		{Label: "Biaya Operasional & Rules", Value: math.Round(currPL.ConfiguredCostRulesAmt + currPL.PostedExpensesAmt)},
		{Label: "Penyusutan, Maintenance & Bunga", Value: math.Round(currPL.AssetDepreciationAmt + currPL.AssetMaintenanceAmt + currPL.LoanInterestPenaltyAmt)},
	}
	for _, ep := range expParts {
		if ep.Value > 0 {
			resp.ExpenseBreakdown = append(resp.ExpenseBreakdown, ep)
		}
	}

	// Populate Assets, Liabilities, Cash Position from parallel aggregates
	pendingSettlement := math.Max(0, math.Round(currPL.EstimatedPendingEscrow))
	resp.InventoryValue = math.Round(invValue)
	resp.ReceivablesValue = pendingSettlement
	resp.FixedAssets = math.Round(fixedAssets)
	resp.IntangibleAssets = math.Round(intangibleAssets)
	resp.TotalCashBank = totalCashBank
	resp.ReservedCash = math.Round(reservedCash)
	resp.AvailableCash = math.Round(math.Max(0, totalCashBank-reservedCash))
	resp.PendingSettlement = pendingSettlement
	resp.CurrentAssets = math.Round(manualCurAssets + invValue + pendingSettlement + totalCashBank)
	resp.TotalAssets = math.Round(resp.CurrentAssets + fixedAssets + intangibleAssets)

	resp.CurrentLiabilities = math.Round(curLiab)
	resp.NonCurrentLiab = math.Round(nonCurLiab)
	resp.TotalLiabilities = math.Round(curLiab + nonCurLiab)
	resp.OverdueLiabilities = math.Round(overdueLiab)

	resp.CashInflow = math.Round(cashInflow)
	resp.CashOutflow = math.Round(cashOutflow)
	resp.POCashOutflow = math.Round(poCashOutflow)
	resp.NetCashFlow = math.Round(cashInflow - cashOutflow)
	resp.OpeningCashBalance = math.Round(totalCashBank - resp.NetCashFlow)
	resp.OperatingCashFlow = math.Round(opCF)
	resp.InvestingCashFlow = math.Round(invCF)
	resp.FinancingCashFlow = math.Round(finCF)
	if days > 0 {
		resp.CashBurnRateMonthly = math.Round((cashOutflow / float64(days)) * 30)
	}
	if resp.CashBurnRateMonthly > 0 {
		resp.CashRunwayMonths = math.Round((resp.AvailableCash/resp.CashBurnRateMonthly)*10) / 10
	}
	resp.MinimumCashReserve = math.Round(resp.CashBurnRateMonthly * 1.5)

	// Accounting Equation: Assets = Liabilities + Equity
	resp.TotalEquity = math.Round(resp.TotalAssets - resp.TotalLiabilities)
	resp.RetainedEarnings = math.Round(retainedEarnings)
	resp.OwnerCapital = math.Round(resp.TotalEquity - resp.RetainedEarnings - currPL.NetOperatingProfit)
	resp.WorkingCapital = math.Round(resp.CurrentAssets - resp.CurrentLiabilities)

	otherMPFees := math.Round(currPL.TotalMarketplaceFees - (currPL.CommissionFees + currPL.ServiceFees + currPL.TransactionFees + currPL.ShippingNetCost + currPL.AffiliateFees))
	resp.SummaryBreakdown = &SummaryBreakdown{
		GrossSales:                 math.Round(currPL.GrossSales),
		SellerDiscounts:            math.Round(currPL.SellerDiscounts),
		RefundAndReturnTotal:       math.Round(currPL.RefundTotal + currPL.ReturningTotal),
		OnlineNetSales:             math.Round(currPL.OnlineNetSales),
		OnlineOrders:               currPL.OnlineOrders,
		OfflineNetSales:            math.Round(currPL.OfflineNetSales),
		OfflineOrders:              currPL.OfflineOrders,
		TotalOrders:                currPL.TotalOrders,
		TotalUnits:                 currPL.TotalUnits,
		CancelledOrders:            cancelledOrders,
		CancelledPaidOrders:        cancelledPaidOrders,
		UnpaidOrders:               unpaidOrders,
		ConfirmedEscrow:            math.Round(currPL.ConfirmedEscrow),
		ConfirmedOrdersCount:       currPL.ConfirmedOrdersCount,
		PendingOrdersCount:         currPL.PendingSettlementOrders,
		COGS:                       math.Round(currPL.COGS),
		MarketplaceFees:            math.Round(currPL.TotalMarketplaceFees),
		CommissionFees:             math.Round(currPL.CommissionFees),
		ServiceFees:                math.Round(currPL.ServiceFees),
		TransactionFees:            math.Round(currPL.TransactionFees),
		ShippingNetCost:            math.Round(currPL.ShippingNetCost),
		AffiliateFees:              math.Round(currPL.AffiliateFees),
		OtherMarketplaceFees:       otherMPFees,
		AdSpend:                    math.Round(currPL.AdSpend),
		AdTax:                      math.Round(currPL.AdTax),
		CostRulesAmt:               math.Round(currPL.ConfiguredCostRulesAmt),
		PostedExpensesAmt:          math.Round(currPL.PostedExpensesAmt),
		AssetDepreciationAmt:       math.Round(currPL.AssetDepreciationAmt),
		AssetMaintenanceAmt:        math.Round(currPL.AssetMaintenanceAmt),
		LoanInterestPenaltyAmt:     math.Round(currPL.LoanInterestPenaltyAmt),
		ManualCashBalance:          math.Round(manualBal),
		WalletCashBalance:          math.Round(walletBal),
		ManualCurrentAssets:        math.Round(manualCurAssets),
		RecordedCurrentLiabilities: math.Round(math.Max(0, curLiab-poCur)),
		OngoingPOLiabilities:       math.Round(poCur),
		OverdueLiabilitiesCount:    overdueCnt,
	}

	// Financial Health Ratios & Score
	score := 70
	var curRatio, quickRatio, cashRatio, debtToEq, debtRatio, grossMargin, roa, roe, invTurnover, assetTurnover float64
	if resp.CurrentLiabilities > 0 {
		curRatio = math.Round((resp.CurrentAssets/resp.CurrentLiabilities)*100) / 100
		quickRatio = math.Round((math.Max(0, resp.CurrentAssets-resp.InventoryValue)/resp.CurrentLiabilities)*100) / 100
		cashRatio = math.Round((resp.AvailableCash/resp.CurrentLiabilities)*100) / 100
	}
	if resp.TotalEquity > 0 {
		debtToEq = math.Round((resp.TotalLiabilities/resp.TotalEquity)*100) / 100
		roe = math.Round((currPL.NetOperatingProfit/resp.TotalEquity)*1000) / 10
	}
	if resp.TotalAssets > 0 {
		debtRatio = math.Round((resp.TotalLiabilities/resp.TotalAssets)*1000) / 10
		roa = math.Round((currPL.NetOperatingProfit/resp.TotalAssets)*1000) / 10
		assetTurnover = math.Round((currPL.NetSales/resp.TotalAssets)*100) / 100
	}
	if currPL.NetSales > 0 {
		grossMargin = math.Round((currPL.GrossProfit/currPL.NetSales)*1000) / 10
	}
	if resp.InventoryValue > 0 {
		invTurnover = math.Round((currPL.COGS/resp.InventoryValue)*100) / 100
	}

	ratioStatus := func(val, good, warn float64, higherBetter bool) string {
		if higherBetter {
			if val >= good {
				score += 4
				return "HEALTHY"
			}
			if val >= warn {
				return "WARNING"
			}
			score -= 6
			return "CRITICAL"
		}
		if val <= good {
			score += 4
			return "HEALTHY"
		}
		if val <= warn {
			return "WARNING"
		}
		score -= 6
		return "CRITICAL"
	}

	resp.HealthRatios = []FinancialHealthRatio{
		{Name: "Current Ratio", Group: "LIQUIDITY", Value: curRatio, Unit: "x", Target: "≥ 1.5x", Status: func() string { if resp.CurrentLiabilities == 0 { return "HEALTHY" }; return ratioStatus(curRatio, 1.5, 1.0, true) }(), Interpretation: "Kemampuan aset lancar menutup kewajiban jangka pendek"},
		{Name: "Quick Ratio", Group: "LIQUIDITY", Value: quickRatio, Unit: "x", Target: "≥ 1.0x", Status: func() string { if resp.CurrentLiabilities == 0 { return "HEALTHY" }; return ratioStatus(quickRatio, 1.0, 0.7, true) }(), Interpretation: "Likuiditas cepat tanpa mengandalkan penjualan stok"},
		{Name: "Cash Ratio", Group: "LIQUIDITY", Value: cashRatio, Unit: "x", Target: "≥ 0.5x", Status: func() string { if resp.CurrentLiabilities == 0 { return "HEALTHY" }; return ratioStatus(cashRatio, 0.5, 0.2, true) }(), Interpretation: "Cakupan kas tunai terhadap utang lancar"},
		{Name: "Debt Ratio", Group: "SOLVENCY", Value: debtRatio, Unit: "%", Target: "≤ 50%", Status: ratioStatus(debtRatio, 50, 70, false), Interpretation: "Proporsi aset yang dibiayai oleh kewajiban"},
		{Name: "Debt-to-Equity (DER)", Group: "SOLVENCY", Value: debtToEq, Unit: "x", Target: "≤ 1.0x", Status: ratioStatus(debtToEq, 1.0, 2.0, false), Interpretation: "Rasio utang terhadap ekuitas perusahaan"},
		{Name: "Gross Profit Margin", Group: "PROFITABILITY", Value: grossMargin, Unit: "%", Target: "≥ 30%", Status: ratioStatus(grossMargin, 30, 15, true), Interpretation: "Margin laba kotor setelah HPP & biaya marketplace"},
		{Name: "Net Profit Margin", Group: "PROFITABILITY", Value: currPL.NetMarginPct, Unit: "%", Target: "≥ 10%", Status: ratioStatus(currPL.NetMarginPct, 10, 3, true), Interpretation: "Persentase laba bersih operasional dari omzet"},
		{Name: "Return on Assets (ROA)", Group: "PROFITABILITY", Value: roa, Unit: "%", Target: "≥ 5%", Status: ratioStatus(roa, 5, 1, true), Interpretation: "Efektivitas aset menghasilkan laba periode ini"},
		{Name: "Return on Equity (ROE)", Group: "PROFITABILITY", Value: roe, Unit: "%", Target: "≥ 8%", Status: ratioStatus(roe, 8, 2, true), Interpretation: "Tingkat imbal hasil atas ekuitas bersih"},
		{Name: "Inventory Turnover", Group: "EFFICIENCY", Value: invTurnover, Unit: "x", Target: "≥ 0.5x", Status: ratioStatus(invTurnover, 0.5, 0.2, true), Interpretation: "Kecepatan perputaran persediaan dalam periode"},
		{Name: "Asset Turnover", Group: "EFFICIENCY", Value: assetTurnover, Unit: "x", Target: "≥ 0.5x", Status: ratioStatus(assetTurnover, 0.5, 0.2, true), Interpretation: "Efisiensi aset menghasilkan pendapatan"},
	}
	if score > 100 {
		score = 100
	}
	if score < 15 {
		score = 15
	}
	resp.HealthScore = score

	// Data-Backed Financial Alerts & Smart Insights
	if resp.OverdueLiabilities > 0 {
		resp.AlertsInsights = append(resp.AlertsInsights, FinancialAlertInsight{
			Kind: "ALERT", Priority: "CRITICAL",
			Title: "Terdapat Kewajiban Jatuh Tempo (Overdue)",
			FinancialImpact: fmt.Sprintf("Total overdue %s berisiko denda keterlambatan", formatIDR(resp.OverdueLiabilities)),
			SupportingData:  fmt.Sprintf("%d kewajiban melewati jatuh tempo di Liability Management", overdueCnt),
			Action:          "Segera jadwalkan pembayaran melalui Liability Payments",
			Href:            "/finance/liabilities?tab=payments",
		})
	}
	if resp.MinimumCashReserve > 0 && resp.AvailableCash < resp.MinimumCashReserve {
		resp.AlertsInsights = append(resp.AlertsInsights, FinancialAlertInsight{
			Kind: "ALERT", Priority: "HIGH",
			Title: "Saldo Kas Tersedia di Bawah Minimum Cash Reserve",
			FinancialImpact: fmt.Sprintf("Available Cash %s vs target reserve %s", formatIDR(resp.AvailableCash), formatIDR(resp.MinimumCashReserve)),
			SupportingData:  fmt.Sprintf("Cash Runway saat ini %.1f bulan (Burn Rate %s/bln)", resp.CashRunwayMonths, formatIDR(resp.CashBurnRateMonthly)),
			Action:          "Tarik saldo marketplace yang sudah cair & tahan pengeluaran non-prioritas",
			Href:            "/finance/cash-flow?tab=position",
		})
	}
	if resp.Revenue.GrowthPct > 0 && resp.NetProfit.GrowthPct < 0 {
		resp.AlertsInsights = append(resp.AlertsInsights, FinancialAlertInsight{
			Kind: "INSIGHT", Priority: "HIGH",
			Title: "Pendapatan Meningkat tetapi Laba Bersih Menurun",
			FinancialImpact: fmt.Sprintf("Revenue +%.1f%% namun Net Profit %.1f%% dibanding periode sebelumnya", resp.Revenue.GrowthPct, resp.NetProfit.GrowthPct),
			SupportingData:  fmt.Sprintf("Net Margin turun dari %.1f%% ke %.1f%%", resp.NetMarginPct.Previous, resp.NetMarginPct.Current),
			Action:          "Audit kenaikan biaya iklan, diskon, atau biaya admin marketplace di Profit & Loss",
			Href:            "/finance/profit-loss",
		})
	}
	if resp.TotalAssets > 0 && (resp.InventoryValue/resp.TotalAssets) > 0.65 {
		resp.AlertsInsights = append(resp.AlertsInsights, FinancialAlertInsight{
			Kind: "INSIGHT", Priority: "MEDIUM",
			Title: "Persediaan Menyerap Sebagian Besar Modal Kerja",
			FinancialImpact: fmt.Sprintf("Nilai stok %s (%.1f%% dari total aset)", formatIDR(resp.InventoryValue), (resp.InventoryValue/resp.TotalAssets)*100),
			SupportingData:  fmt.Sprintf("Inventory Turnover periode ini %.2fx", invTurnover),
			Action:          "Percepat penjualan slow-moving stock melalui promosi bundle di Growth",
			Href:            "/growth/promotions",
		})
	}
	if resp.NetProfit.GrowthPct > 5 {
		resp.AlertsInsights = append(resp.AlertsInsights, FinancialAlertInsight{
			Kind: "INSIGHT", Priority: "LOW",
			Title: "Profitabilitas Membaik Dibanding Periode Sebelumnya",
			FinancialImpact: fmt.Sprintf("Net Profit tumbuh +%.1f%% menjadi %s", resp.NetProfit.GrowthPct, formatIDR(resp.NetProfit.Current)),
			SupportingData:  fmt.Sprintf("Net Margin %.1f%% (sebelumnya %.1f%%)", resp.NetMarginPct.Current, resp.NetMarginPct.Previous),
			Action:          "Alokasikan sebagian laba bersih ke Reserve Fund & Reinvestment di Profit Management",
			Href:            "/finance/profit-management",
		})
	}

	resp.CachedAt = time.Now().UTC().Format(time.RFC3339)
	if m.cache != nil {
		if raw, err := json.Marshal(resp); err == nil {
			_ = m.cache.SetEx(ctx, cacheKey, raw, financialOverviewCacheTTL)
		}
	}
	return resp, nil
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
			FROM inventory.orders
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
