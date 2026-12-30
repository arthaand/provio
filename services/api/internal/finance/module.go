// Package finance implements PROViO Finance (schema `finance`):
// Cost Management (`finance.costs`, `finance.cost_categories`, `finance.calculation_types`,
// `finance.cost_source_types`), Operational Expense Ledger (`finance.expense_entries`),
// Marketplace Escrow & Settlement Reconciliation, and Seller/Store P&L Overview.
package finance

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"PROVIO/api/internal/domain/settlement"
	"PROVIO/api/internal/insight"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)


var (
	ErrNotFound     = errors.New("data keuangan tidak ditemukan")
	ErrInvalidInput = errors.New("input keuangan tidak valid")
)

const nilSentinelUUID = "00000000-0000-0000-0000-000000000000"

type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	SetEx(ctx context.Context, key string, val []byte, ttl time.Duration) error
	DelPattern(ctx context.Context, pattern string) error
}

type slimFlightCall struct {
	done chan struct{}
	res  FinanceOverview
	err  error
}

type Module struct {
	pool          *pgxpool.Pool
	cache         Cache
	slimFlightsMu sync.Mutex
	slimFlights   map[string]*slimFlightCall
}

func New(pool *pgxpool.Pool) *Module {
	return &Module{
		pool:        pool,
		cache:       newTieredCache(nil),
		slimFlights: make(map[string]*slimFlightCall),
	}
}

func (m *Module) SetCache(c Cache) {
	if m != nil {
		m.cache = newTieredCache(c)
	}
}


// Scope carries tenant & store access boundaries for every PROViO Finance query.
type Scope struct {
	MerchantID      string
	StoreID         string   // Single active store UUID (or code resolved via ResolveScope)
	AllowedStoreIDs []string // Populated when Restricted == true and StoreID == ""
	Restricted      bool     // true when Principal has SELECTED_STORES
	ProductIDs      []string // GetOverview only: master products, empty = all
}

func (m *Module) ResolveStoreUUID(ctx context.Context, merchantID, raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "ALL") || strings.EqualFold(s, "ALL_STORES") {
		return ""
	}
	if s == nilSentinelUUID {
		return s
	}
	var id string
	err := m.pool.QueryRow(ctx, `
		SELECT id::text FROM commerce.seller_stores
		WHERE seller_id = $1 AND (id::text = $2 OR UPPER(store_code) = UPPER($2))
		LIMIT 1`, merchantID, s).Scan(&id)
	if err != nil || id == "" {
		return nilSentinelUUID
	}
	return id
}

func effectiveStoreUUIDs(ctx context.Context, m *Module, sc Scope) (filterByList bool, uuids []string) {
	if sc.StoreID != "" {
		resolved := m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
		if resolved == nilSentinelUUID {
			return true, []string{}
		}
		return true, []string{resolved}
	}
	if sc.Restricted {
		clean := make([]string, 0, len(sc.AllowedStoreIDs))
		for _, raw := range sc.AllowedStoreIDs {
			r := m.ResolveStoreUUID(ctx, sc.MerchantID, raw)
			if r != "" && r != nilSentinelUUID {
				clean = append(clean, r)
			}
		}
		return true, clean
	}
	return false, nil
}

// ============================================================================
// Models
// ============================================================================

type DailyFinancePoint struct {
	Date            string  `json:"date"`
	Orders          int     `json:"orders"`
	NetSales        float64 `json:"net_sales"`
	SettledEscrow   float64 `json:"settled_escrow"`
	MarketplaceFees float64 `json:"marketplace_fees"`
	COGS            float64 `json:"cogs"`
	AdSpend         float64 `json:"ad_spend"`
	OperatingCosts  float64 `json:"operating_costs"`
	NetProfit       float64 `json:"net_profit"`
}

type CategorySpend struct {
	CategoryID   int64   `json:"category_id"`
	CategoryName string  `json:"category_name"`
	RuleImpact   float64 `json:"rule_impact"`
	ExpenseTotal float64 `json:"expense_total"`
	TotalAmount  float64 `json:"total_amount"`
}

type MissingHPPItem struct {
	VariantID       string  `json:"variant_id"`
	ProductID       string  `json:"product_id"`
	SKU             string  `json:"sku"`
	ExternalSKU     string  `json:"external_sku"`
	ProductName     string  `json:"product_name"`
	VariationName   string  `json:"variation_name"`
	MappingStatus   string  `json:"mapping_status"`
	OrdersCount     int     `json:"orders_count"`
	UnitsSold       int     `json:"units_sold"`
	AvgSellingPrice float64 `json:"avg_selling_price"`
	RevenueAmount   float64 `json:"revenue_amount"`
	LastPOUnitCost  float64 `json:"last_po_unit_cost"`
	CanEdit         bool    `json:"can_edit"`
}

type FinanceOverview struct {
	From                    string   `json:"from"`
	To                      string   `json:"to"`
	Days                    int      `json:"days"`
	AvailableMonths         []string `json:"available_months"`
	TotalOrders             int      `json:"total_orders"`
	TotalUnits              int      `json:"total_units"`
	GrossSales              float64  `json:"gross_sales"`
	SellerDiscounts         float64  `json:"seller_discounts"`
	NetSales                float64  `json:"net_sales"`
	OnlineOrders            int      `json:"online_orders"`
	OnlineNetSales          float64  `json:"online_net_sales"`
	OfflineOrders           int      `json:"offline_orders"`
	OfflineNetSales         float64  `json:"offline_net_sales"`
	BuyerPaidTotal          float64  `json:"buyer_paid_total"`
	ConfirmedEscrow         float64  `json:"confirmed_escrow"`
	EstimatedPendingEscrow  float64  `json:"estimated_pending_escrow"`
	ConfirmedOrdersCount    int      `json:"confirmed_orders_count"`
	PendingSettlementOrders int      `json:"pending_settlement_orders"`
	CommissionFees          float64  `json:"commission_fees"`
	ServiceFees             float64  `json:"service_fees"`
	TransactionFees         float64  `json:"transaction_fees"`
	ShippingNetCost         float64  `json:"shipping_net_cost"` // outbound only, after rebate
	ReturnShippingCost      float64  `json:"return_shipping_cost"`
	// Deductions Shopee names besides the above. OtherCharges is what is left of them;
	// below zero when Shopee compensated more than it took.
	ProcessingFees      float64 `json:"processing_fees"`
	TaxWithheld         float64 `json:"tax_withheld"`
	AffiliateFees       float64 `json:"affiliate_fees"`
	ShippingProgramFees float64 `json:"shipping_program_fees"`
	SellerVouchers      float64 `json:"seller_vouchers"`
	OtherCharges        float64 `json:"other_charges"`
	AdsTopUp            float64 `json:"ads_topup"`         // kept from payouts for the ads balance; not a cost here, AdSpend is
	UnitemisedOrders    int     `json:"unitemised_orders"` // deductions still incomplete
	RefundTotal         float64 `json:"refund_total"`
	// Orders in return (TO_RETURN) whose refund Shopee has not posted yet: their net
	// sales, taken off until the refund replaces them.
	ReturningTotal         float64             `json:"returning_total"`
	ReturningOrders        int                 `json:"returning_orders"`
	TotalMarketplaceFees   float64             `json:"total_marketplace_fees"`
	PlatformTakeRatePct    float64             `json:"platform_take_rate_pct"`
	COGS                   float64             `json:"cogs"`
	GrossProfit            float64             `json:"gross_profit"`
	AdSpend                float64             `json:"ad_spend"` // including AdTax
	AdTax                  float64             `json:"ad_tax"`
	ConfiguredCostRulesAmt float64             `json:"configured_cost_rules_amt"`
	ActiveCostRulesCount   int                 `json:"active_cost_rules_count"`
	PostedExpensesAmt      float64             `json:"posted_expenses_amt"`
	PostedExpensesCount    int                 `json:"posted_expenses_count"`
	AssetDepreciationAmt   float64             `json:"asset_depreciation_amt"`
	AssetMaintenanceAmt    float64             `json:"asset_maintenance_amt"`
	LoanInterestPenaltyAmt float64             `json:"loan_interest_penalty_amt"`
	NetOperatingProfit     float64             `json:"net_operating_profit"`
	NetMarginPct           float64             `json:"net_margin_pct"`
	Upcoming               *UpcomingFees       `json:"upcoming,omitempty"`     // not in the figures above
	ShopeeSales            *ShopeeSales        `json:"shopee_sales,omitempty"` // Seller Center's figure against NetSales
	MissingHPPSKUsCount    int                 `json:"missing_hpp_skus_count"`
	MissingHPPUnitsCount   int                 `json:"missing_hpp_units_count"`
	MissingHPPOrdersCount  int                 `json:"missing_hpp_orders_count"`
	MissingHPPRevenue      float64             `json:"missing_hpp_revenue"`
	MissingHPPItems        []MissingHPPItem    `json:"missing_hpp_items"`
	DailyTrend             []DailyFinancePoint `json:"daily_trend"`
	CategoryBreakdown      []CategorySpend     `json:"category_breakdown"`

	costs *costBase
}

type SettlementRow struct {
	OrderID            string   `json:"order_id"`
	ExternalOrderSN    string   `json:"external_order_sn"`
	OrderDate          string   `json:"order_date"`
	SellerStoreID      string   `json:"seller_store_id"`
	StoreCode          string   `json:"store_code"`
	StoreName          string   `json:"store_name"`
	Channel            string   `json:"channel"`
	ShopName           string   `json:"shop_name"`
	ProductNames       []string `json:"product_names"`
	TotalQty           int      `json:"total_qty"`
	ProfitContribution float64  `json:"profit_contribution"`
	NetSales           float64  `json:"net_sales"`
	COGS               float64  `json:"cogs"`
	MissingHPP         bool     `json:"missing_hpp"` // an item has no known cost: COGS is too low
	MarketplaceFees    float64  `json:"marketplace_fees"`
	AllocatedAdSpend   float64  `json:"allocated_ad_spend"`
	AdProductSpend     float64  `json:"ad_product_spend"`  // that day, on the products of the order …
	AdProductOrders    int      `json:"ad_product_orders"` // … shared by this many orders
	AllocatedOpex      float64  `json:"allocated_operating_costs"`
	PerOrderCosts      float64  `json:"per_order_costs"` // the part of them charged per order, such as packing
	OrderStatus        string   `json:"order_status"`
	VerificationStatus string   `json:"verification_status"`
	BuyerPaidAmount    float64  `json:"buyer_paid_amount"`
	CommissionFee      float64  `json:"commission_fee"`
	ServiceFee         float64  `json:"service_fee"`
	TransactionFee     float64  `json:"transaction_fee"`
	ShippingFee        float64  `json:"shipping_fee"`
	ShippingRebate     float64  `json:"shipping_rebate"`
	ReturnShippingFee  float64  `json:"return_shipping_fee"`
	OtherCharges       float64  `json:"other_charges"` // includes the five below
	ProcessingFee      float64  `json:"processing_fee"`
	TaxWithheld        float64  `json:"tax_withheld"`
	AffiliateFee       float64  `json:"affiliate_fee"`
	ShippingProgramFee float64  `json:"shipping_program_fee"`
	SellerVoucher      float64  `json:"seller_voucher"`
	SellerDiscount     float64  `json:"seller_discount"`
	RefundAmount       float64  `json:"refund_amount"`
	TotalDeductions    float64  `json:"total_deductions"`
	EscrowAmount       *float64 `json:"escrow_amount"`
	ExpectedNetPayout  float64  `json:"expected_net_payout"`
	grossSales         float64
	itemDiscount       float64
	cogs               float64
	netSales           float64
}

type SettlementPage struct {
	Items                    []SettlementRow `json:"items"`
	Total                    int             `json:"total"`
	TotalQty                 int             `json:"total_qty"`
	AvailableMonths          []string        `json:"available_months"`
	ConfirmedCount           int             `json:"confirmed_count"`
	EstimatedCount           int             `json:"estimated_count"`
	TotalBuyerPaid           float64         `json:"total_buyer_paid"`
	TotalMarketplaceFees     float64         `json:"total_marketplace_fees"`
	TotalConfirmedEscrow     float64         `json:"total_confirmed_escrow"`
	TotalEstimatedReceivable float64         `json:"total_estimated_receivable"`
	// With profit: the ad spend of the period, and what of it went to products nobody ordered that day.
	AdSpend          float64 `json:"ad_spend"`
	AdsWithoutOrders float64 `json:"ads_without_orders"`
}

type ExpenseEntry struct {
	ID            string    `json:"id"`
	EntryCode     string    `json:"entry_code"`
	MerchantID    string    `json:"merchant_id"`
	SellerStoreID string    `json:"seller_store_id"`
	StoreCode     string    `json:"store_code"`
	StoreName     string    `json:"store_name"`
	CategoryID    int64     `json:"category_id"`
	CategoryName  string    `json:"category_name"`
	EntryDate     string    `json:"entry_date"`
	Title         string    `json:"title"`
	Vendor        string    `json:"vendor"`
	PaymentMethod string    `json:"payment_method"`
	Amount        float64   `json:"amount"`
	Status        string    `json:"status"`
	ReferenceNo   string    `json:"reference_no"`
	Notes         string    `json:"notes"`
	CreatedByMail string    `json:"created_by_email"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type ExpenseInput struct {
	SellerStoreID string  `json:"seller_store_id"`
	CategoryID    int64   `json:"category_id"`
	EntryDate     string  `json:"entry_date"`
	Title         string  `json:"title"`
	Vendor        string  `json:"vendor"`
	PaymentMethod string  `json:"payment_method"`
	Amount        float64 `json:"amount"`
	Status        string  `json:"status"`
	ReferenceNo   string  `json:"reference_no"`
	Notes         string  `json:"notes"`
}

func parsePeriodWIB(fromStr, toStr string) (fromDate, toDate time.Time, fromWIB, toExclWIB time.Time, days int) {
	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	today := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, time.UTC)
	toDate = today
	fromDate = today.AddDate(0, 0, -29)

	if t, err := time.Parse("2006-01-02", strings.TrimSpace(fromStr)); err == nil {
		fromDate = t
	}
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(toStr)); err == nil {
		toDate = t
	}
	if fromDate.After(toDate) {
		fromDate = toDate.AddDate(0, 0, -29)
	}
	days = int(toDate.Sub(fromDate)/(24*time.Hour)) + 1
	if days < 1 {
		days = 1
	}
	if days > 366 {
		fromDate = toDate.AddDate(0, 0, -365)
		days = 366
	}
	fromWIB = time.Date(fromDate.Year(), fromDate.Month(), fromDate.Day(), 0, 0, 0, 0, wib)
	toExclWIB = time.Date(toDate.Year(), toDate.Month(), toDate.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, 1)
	return fromDate, toDate, fromWIB, toExclWIB, days
}

func (m *Module) loadOrderSpanAndMonths(
	ctx context.Context,
	merchantID string,
	filterStores bool,
	storeUUIDs []string,
) (minDate, maxDate *time.Time, months []string) {
	months = []string{}
	_ = m.pool.QueryRow(ctx, `
		SELECT
			MIN((o.order_date AT TIME ZONE 'Asia/Jakarta')::date),
			MAX((o.order_date AT TIME ZONE 'Asia/Jakarta')::date),
			COALESCE(
				ARRAY_AGG(DISTINCT to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM')
				          ORDER BY to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM') DESC),
				'{}'
			)
		FROM commerce.orders o
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND (NOT $2::bool OR o.seller_store_id = ANY($3::uuid[]))`,
		merchantID, filterStores, storeUUIDs,
	).Scan(&minDate, &maxDate, &months)
	if months == nil {
		months = []string{}
	}
	return minDate, maxDate, months
}

// ============================================================================
// 1. Finance Overview & P&L
// ============================================================================

// The cost definitions below must stay identical to insight's queryOnePeriod,
// which feeds Revenue & Profit Analytics and the e-mailed performance report;
// TestFinanceMatchesInsight guards that the two report the same profit.

// shippingCostSQL is the order's net shipping cost, return shipping included.
const shippingCostSQL = `(` + settlement.SellerShippingSQL + ` + COALESCE(mfd.reverse_shipping_fee, 0))`

// unitCostJoinsSQL resolves the HPP of order line oi ($1 = merchant) as
// unit_hpp.cost: the product master's cost price, else the latest purchase
// order price, else the cost recorded in Insight. 0 means none is known.
const unitCostJoinsSQL = `
			LEFT JOIN inventory.product_variants pv_by_id
			  ON oi.variant_id IS NOT NULL AND pv_by_id.id = oi.variant_id AND pv_by_id.merchant_id = $1
			LEFT JOIN inventory.product_variants pv_by_sku
			  ON oi.variant_id IS NULL AND oi.internal_sku IS NOT NULL AND oi.internal_sku <> ''
			 AND pv_by_sku.merchant_id = $1 AND pv_by_sku.sku = oi.internal_sku
			CROSS JOIN LATERAL (
				SELECT
					COALESCE(pv_by_id.id, pv_by_sku.id) AS id,
					COALESCE(pv_by_id.product_id, pv_by_sku.product_id) AS product_id,
					COALESCE(pv_by_id.sku, pv_by_sku.sku) AS sku,
					COALESCE(pv_by_id.variant_name, pv_by_sku.variant_name) AS variant_name,
					COALESCE(pv_by_id.attributes, pv_by_sku.attributes) AS attributes,
					COALESCE(pv_by_id.cost_price, pv_by_sku.cost_price) AS cost_price
			) pv
			LEFT JOIN LATERAL (
				SELECT poi.unit_cost
				FROM procure.purchase_order_items poi
				WHERE COALESCE(pv.cost_price, 0) = 0
				  AND pv.id IS NOT NULL
				  AND poi.merchant_id = $1 AND poi.variant_id = pv.id AND poi.unit_cost > 0
				ORDER BY poi.created_at DESC
				LIMIT 1
			) po_cost ON true
			LEFT JOIN LATERAL (
				SELECT COALESCE(
					(SELECT pc_row.cogs FROM insight.product_cost pc_row
					 WHERE pv.id IS NOT NULL AND pc_row.merchant_id = $1 AND pc_row.variant_id = pv.id AND pc_row.cogs > 0
					 LIMIT 1),
					(SELECT pc_row.cogs FROM insight.product_cost pc_row
					 WHERE oi.internal_sku IS NOT NULL AND oi.internal_sku <> '' AND pc_row.merchant_id = $1 AND pc_row.variation_sku = oi.internal_sku AND pc_row.cogs > 0
					 LIMIT 1)
				) AS cogs
				WHERE COALESCE(pv.cost_price, 0) = 0 AND po_cost.unit_cost IS NULL
			) pc ON true
			CROSS JOIN LATERAL (
				SELECT COALESCE(NULLIF(pv.cost_price, 0), po_cost.unit_cost, pc.cogs, 0)::float8 AS cost
			) unit_hpp`

func (m *Module) GetOverview(ctx context.Context, sc Scope, fromStr, toStr string) (FinanceOverview, error) {
	return m.getOverview(ctx, sc, fromStr, toStr, false)
}

func (m *Module) GetOverviewSlim(ctx context.Context, sc Scope, fromStr, toStr string) (FinanceOverview, error) {
	return m.getOverviewSlim(ctx, sc, fromStr, toStr)
}

// getOverviewSlim coalesces concurrent identical P&L requests arriving simultaneously
// (e.g. /dashboard firing financial-overview + settlements + product-costs in parallel)
// so PostgreSQL executes the period P&L scan once instead of 3+ times concurrently.
func (m *Module) getOverviewSlim(ctx context.Context, sc Scope, fromStr, toStr string) (FinanceOverview, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return m.getOverview(ctx, sc, fromStr, toStr, true)
	}
	sortedStores := append([]string(nil), storeUUIDs...)
	sort.Strings(sortedStores)
	sortedProds := append([]string(nil), sc.ProductIDs...)
	sort.Strings(sortedProds)
	flightKey := fmt.Sprintf("%s|%t|%s|%s|%s|%s",
		sc.MerchantID,
		filterStores,
		strings.Join(sortedStores, ","),
		strings.Join(sortedProds, ","),
		strings.TrimSpace(fromStr),
		strings.TrimSpace(toStr),
	)

	m.slimFlightsMu.Lock()
	if m.slimFlights == nil {
		m.slimFlights = make(map[string]*slimFlightCall)
	}
	if existing, ok := m.slimFlights[flightKey]; ok {
		m.slimFlightsMu.Unlock()
		select {
		case <-existing.done:
			return existing.res, existing.err
		case <-ctx.Done():
			return FinanceOverview{}, ctx.Err()
		}
	}
	call := &slimFlightCall{done: make(chan struct{})}
	m.slimFlights[flightKey] = call
	m.slimFlightsMu.Unlock()

	execCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	res, err := m.getOverview(execCtx, sc, fromStr, toStr, true)

	call.res = res
	call.err = err
	close(call.done)

	m.slimFlightsMu.Lock()
	delete(m.slimFlights, flightKey)
	m.slimFlightsMu.Unlock()

	if ctx.Err() != nil && err != nil {
		return FinanceOverview{}, ctx.Err()
	}
	return res, err
}

func (m *Module) getOverview(ctx context.Context, sc Scope, fromStr, toStr string, slim bool) (FinanceOverview, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		fromDate, toDate, _, _, days := parsePeriodWIB(fromStr, toStr)
		return FinanceOverview{
			From:              fromDate.Format("2006-01-02"),
			To:                toDate.Format("2006-01-02"),
			Days:              days,
			AvailableMonths:   []string{},
			MissingHPPItems:   []MissingHPPItem{},
			DailyTrend:        []DailyFinancePoint{},
			CategoryBreakdown: []CategorySpend{},
		}, nil
	}

	effFrom, effTo := strings.TrimSpace(fromStr), strings.TrimSpace(toStr)
	availMonths := []string{}
	if !slim || (effFrom == "" && effTo == "") {
		minOrd, maxOrd, months := m.loadOrderSpanAndMonths(ctx, sc.MerchantID, filterStores, storeUUIDs)
		availMonths = months
		if effFrom == "" && effTo == "" && minOrd != nil && maxOrd != nil {
			effFrom = minOrd.Format("2006-01-02")
			effTo = maxOrd.Format("2006-01-02")
		}
	}

	fromDate, toDate, fromWIB, toExclWIB, days := parsePeriodWIB(effFrom, effTo)
	out := FinanceOverview{
		From:              fromDate.Format("2006-01-02"),
		To:                toDate.Format("2006-01-02"),
		Days:              days,
		AvailableMonths:   availMonths,
		MissingHPPItems:   []MissingHPPItem{},
		DailyTrend:        []DailyFinancePoint{},
		CategoryBreakdown: []CategorySpend{},
	}

	// With a product filter, what an order is charged as a whole is shared by the
	// value of the products in it, and what the store is charged by net sales.
	productIDs := sc.ProductIDs
	byProduct, wholeNetSales := len(productIDs) > 0, 0.0
	if byProduct {
		whole := sc
		whole.ProductIDs = nil
		w, err := m.getOverview(ctx, whole, fromStr, toStr, true)
		if err != nil {
			return out, err
		}
		wholeNetSales = w.NetSales
	} else {
		productIDs = []string{}
	}
	costs := newCostBase()

	// 1. Daily Order Sales, Escrow & Marketplace Fees + Variant COGS
	dailyMap := map[string]*DailyFinancePoint{}
	ordRows, err := m.pool.Query(ctx, `
		WITH whole_orders AS (
			SELECT
				o.id,
				COALESCE(o.seller_store_id::text, '') AS store,
				o.merchant_id,
				(UPPER(COALESCE(sc.code, '')) = 'OFFLINE_POS' OR UPPER(COALESCE(sc.category, '')) = 'POS') AS is_offline,
				to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS dt,
				COALESCE(o.buyer_paid_amount, 0)::float8 AS buyer_paid,
				COALESCE(mfd.commission_fee, 0)::float8 AS comm_fee,
				COALESCE(mfd.service_fee, 0)::float8 AS svc_fee,
				COALESCE(mfd.seller_transaction_fee, 0)::float8 AS txn_fee,
				`+shippingCostSQL+`::float8 AS ship_net,
				COALESCE(mfd.reverse_shipping_fee, 0)::float8 AS return_ship,
				COALESCE(mfd.other_charges, 0)::float8 AS other_chg,
				COALESCE(mfd.processing_fee, 0)::float8 AS proc_fee,
				COALESCE(mfd.tax_withheld, 0)::float8 AS tax_fee,
				COALESCE(mfd.affiliate_fee, 0)::float8 AS aff_fee,
				COALESCE(mfd.shipping_program_fee, 0)::float8 AS program_fee,
				CASE WHEN mfd.processing_fee IS NULL THEN 0 ELSE COALESCE(mfd.voucher_from_seller, 0) END::float8 AS voucher_fee,
				COALESCE(mfd.ads_topup_fee, 0)::float8 AS topup,
				(LEFT(mfd.source_endpoint, 4) = 'get_' AND mfd.processing_fee IS NULL) AS unitemised,
				COALESCE(mfd.seller_discount, 0)::float8 AS ord_disc,
				COALESCE(mfd.refund_amount, 0)::float8 AS refund_amt,
				-- Return requested, refund not posted by Shopee yet: the sale is taken back now.
				(o.order_status = 'TO_RETURN' AND COALESCE(mfd.refund_amount, 0) = 0) AS returning,
				mfd.escrow_amount::float8 AS escrow_amt,
				COALESCE(mfd.verification_status, 'ESTIMATED') AS ver_status
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.marketplace_fee_details mfd
			  ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		),
		oi_raw AS (
			SELECT
				oi.merchant_id,
				oi.order_id,
				oi.variant_id,
				oi.product_id,
				oi.internal_sku,
				oi.quantity,
				oi.original_price,
				oi.deal_price,
				oi.seller_discount
			FROM commerce.order_items oi
			JOIN whole_orders wo ON wo.id = oi.order_id
			WHERE oi.merchant_id = $1
		),
		distinct_keys AS (
			SELECT DISTINCT oi.variant_id, oi.internal_sku
			FROM oi_raw oi
		),
		key_hpp AS (
			SELECT
				dk.variant_id,
				dk.internal_sku,
				pv.product_id AS pv_product_id,
				COALESCE(NULLIF(pv.cost_price, 0), po_cost.unit_cost, pc.cogs, 0)::float8 AS cost
			FROM distinct_keys dk
			LEFT JOIN inventory.product_variants pv_by_id
			  ON dk.variant_id IS NOT NULL AND pv_by_id.id = dk.variant_id AND pv_by_id.merchant_id = $1
			LEFT JOIN inventory.product_variants pv_by_sku
			  ON dk.variant_id IS NULL AND dk.internal_sku IS NOT NULL AND dk.internal_sku <> ''
			 AND pv_by_sku.merchant_id = $1 AND pv_by_sku.sku = dk.internal_sku
			CROSS JOIN LATERAL (
				SELECT
					COALESCE(pv_by_id.id, pv_by_sku.id) AS id,
					COALESCE(pv_by_id.product_id, pv_by_sku.product_id) AS product_id,
					COALESCE(pv_by_id.cost_price, pv_by_sku.cost_price) AS cost_price
			) pv
			LEFT JOIN LATERAL (
				SELECT poi.unit_cost
				FROM procure.purchase_order_items poi
				WHERE COALESCE(pv.cost_price, 0) = 0
				  AND pv.id IS NOT NULL
				  AND poi.merchant_id = $1 AND poi.variant_id = pv.id AND poi.unit_cost > 0
				ORDER BY poi.created_at DESC
				LIMIT 1
			) po_cost ON true
			LEFT JOIN LATERAL (
				SELECT COALESCE(
					(SELECT pc_row.cogs FROM insight.product_cost pc_row
					 WHERE pv.id IS NOT NULL AND pc_row.merchant_id = $1 AND pc_row.variant_id = pv.id AND pc_row.cogs > 0
					 LIMIT 1),
					(SELECT pc_row.cogs FROM insight.product_cost pc_row
					 WHERE dk.internal_sku IS NOT NULL AND dk.internal_sku <> '' AND pc_row.merchant_id = $1 AND pc_row.variation_sku = dk.internal_sku AND pc_row.cogs > 0
					 LIMIT 1)
				) AS cogs
				WHERE COALESCE(pv.cost_price, 0) = 0 AND po_cost.unit_cost IS NULL
			) pc ON true
		),
		order_value AS (
			SELECT oi.order_id, SUM(oi.quantity * COALESCE(oi.deal_price, 0))::float8 AS deal_sales,
			       SUM(COALESCE(oi.seller_discount, 0))::float8 AS item_disc
			FROM oi_raw oi
			WHERE cardinality($6::uuid[]) > 0
			GROUP BY oi.order_id
		),
		line_agg AS (
			SELECT
				oi.order_id,
				COALESCE(SUM(oi.quantity), 0)::int AS units,
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)), 0)::float8 AS gross_sales,
				COALESCE(SUM(oi.quantity * COALESCE(oi.deal_price, 0)), 0)::float8 AS deal_sales,
				COALESCE(SUM(COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_disc,
				COALESCE(SUM(`+settlement.KeptUnitsSQL+` * COALESCE(kh.cost, 0)), 0)::float8 AS line_cogs
			FROM oi_raw oi
			LEFT JOIN key_hpp kh
			  ON kh.variant_id IS NOT DISTINCT FROM oi.variant_id
			 AND kh.internal_sku IS NOT DISTINCT FROM oi.internal_sku
			WHERE cardinality($6::uuid[]) = 0 OR COALESCE(oi.product_id, kh.pv_product_id) = ANY($6::uuid[])
			GROUP BY oi.order_id
		),
		filtered_orders AS (
			SELECT
				wo.id, wo.store, wo.is_offline, wo.dt, wo.ver_status, s.share,
				wo.buyer_paid * s.share AS buyer_paid, wo.comm_fee * s.share AS comm_fee, wo.svc_fee * s.share AS svc_fee,
				wo.txn_fee * s.share AS txn_fee, wo.ship_net * s.share AS ship_net, wo.return_ship * s.share AS return_ship,
				wo.other_chg * s.share AS other_chg, wo.proc_fee * s.share AS proc_fee, wo.tax_fee * s.share AS tax_fee,
				wo.aff_fee * s.share AS aff_fee, wo.program_fee * s.share AS program_fee, wo.voucher_fee * s.share AS voucher_fee, wo.topup * s.share AS topup, wo.unitemised, -- discount of the order not carried by its lines
				GREATEST(0, wo.ord_disc - COALESCE(ov.item_disc, la.item_disc, 0)) * s.share AS extra_disc, wo.refund_amt * s.share AS refund_amt,
				wo.escrow_amt * s.share AS escrow_amt, wo.returning
			FROM whole_orders wo
			LEFT JOIN line_agg la ON la.order_id = wo.id
			LEFT JOIN order_value ov ON ov.order_id = wo.id
			CROSS JOIN LATERAL (
				SELECT CASE WHEN cardinality($6::uuid[]) = 0 THEN 1
				            ELSE COALESCE(LEAST(1, la.deal_sales / NULLIF(ov.deal_sales, 0)), 0) END::float8 AS share
			) s
			WHERE cardinality($6::uuid[]) = 0 OR la.order_id IS NOT NULL
		)
		SELECT
			fo.dt,
			fo.store,
			COUNT(*)::int AS orders_cnt,
			COALESCE(SUM(la.units), 0)::int AS units_cnt,
			COALESCE(SUM(CASE WHEN COALESCE(la.gross_sales, 0) > 0 THEN la.gross_sales ELSE fo.buyer_paid END), 0)::float8 AS gross_sum,
			COALESCE(SUM((COALESCE(la.item_disc, 0) + fo.extra_disc)), 0)::float8 AS disc_sum,
			COALESCE(SUM(fo.buyer_paid), 0)::float8 AS buyer_paid_sum,
			COALESCE(SUM(fo.comm_fee), 0)::float8 AS comm_sum,
			COALESCE(SUM(fo.svc_fee), 0)::float8 AS svc_sum,
			COALESCE(SUM(fo.txn_fee), 0)::float8 AS txn_sum,
			COALESCE(SUM(fo.ship_net), 0)::float8 AS ship_sum,
			COALESCE(SUM(fo.return_ship), 0)::float8 AS return_ship_sum,
			COALESCE(SUM(fo.other_chg), 0)::float8 AS other_sum,
			COALESCE(SUM(fo.proc_fee), 0)::float8 AS proc_sum,
			COALESCE(SUM(fo.tax_fee), 0)::float8 AS tax_sum,
			COALESCE(SUM(fo.aff_fee), 0)::float8 AS aff_sum,
			COALESCE(SUM(fo.program_fee), 0)::float8 AS program_sum,
			COALESCE(SUM(fo.voucher_fee), 0)::float8 AS voucher_sum,
			COALESCE(SUM(fo.topup), 0)::float8 AS topup_sum,
			COUNT(*) FILTER (WHERE fo.unitemised)::int AS unitemised_cnt,
			COALESCE(SUM(fo.refund_amt), 0)::float8 AS refund_sum,
			COALESCE(SUM(CASE WHEN fo.returning THEN
				GREATEST(0, (CASE WHEN COALESCE(la.gross_sales, 0) > 0 THEN la.gross_sales ELSE fo.buyer_paid END) - (COALESCE(la.item_disc, 0) + fo.extra_disc))
			ELSE 0 END), 0)::float8 AS returning_sum,
			COUNT(*) FILTER (WHERE fo.returning)::int AS returning_cnt,
			COALESCE(SUM(CASE WHEN fo.ver_status = 'CONFIRMED' AND fo.escrow_amt IS NOT NULL THEN fo.escrow_amt ELSE 0 END), 0)::float8 AS confirmed_escrow,
			COALESCE(SUM(CASE WHEN fo.ver_status <> 'CONFIRMED' OR fo.escrow_amt IS NULL
				THEN GREATEST(0, fo.buyer_paid - fo.comm_fee - fo.svc_fee - fo.txn_fee - fo.ship_net - fo.other_chg - fo.refund_amt)
				ELSE 0 END), 0)::float8 AS pending_escrow,
			COUNT(*) FILTER (WHERE fo.ver_status = 'CONFIRMED' AND fo.escrow_amt IS NOT NULL)::int AS confirmed_cnt,
			COUNT(*) FILTER (WHERE fo.ver_status <> 'CONFIRMED' OR fo.escrow_amt IS NULL)::int AS pending_cnt,
			COALESCE(SUM(la.line_cogs), 0)::float8 AS cogs_sum,
			COUNT(*) FILTER (WHERE fo.is_offline)::int AS offline_cnt,
			COALESCE(SUM(CASE WHEN fo.is_offline THEN
				GREATEST(0, (CASE WHEN COALESCE(la.gross_sales, 0) > 0 THEN la.gross_sales ELSE fo.buyer_paid END) - (COALESCE(la.item_disc, 0) + fo.extra_disc) - fo.refund_amt)
			ELSE 0 END), 0)::float8 AS offline_net_sum,
			COALESCE(SUM(fo.share), 0)::float8 AS costed_orders
		FROM filtered_orders fo
		LEFT JOIN line_agg la ON la.order_id = fo.id
		GROUP BY fo.dt, fo.store
		ORDER BY fo.dt ASC`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, productIDs)
	if err != nil {
		return out, fmt.Errorf("query finance orders overview: %w", err)
	}
	for ordRows.Next() {
		var (
			dt                                                                      string
			store                                                                   string
			ordCnt, unitCnt, confCnt, pendCnt, offCnt                               int
			gross, disc, buyerPaid, comm, svc, txn, ship, returnShip, other, refund float64
			confEsc, pendEsc, cogs, offNet, costed                                  float64
			proc, tax, affiliate, program, voucher, topUp                           float64
			unitemised, returningCnt                                                int
			returning                                                               float64
		)
		if err := ordRows.Scan(
			&dt, &store, &ordCnt, &unitCnt, &gross, &disc, &buyerPaid,
			&comm, &svc, &txn, &ship, &returnShip, &other,
			&proc, &tax, &affiliate, &program, &voucher, &topUp, &unitemised, &refund, &returning, &returningCnt,
			&confEsc, &pendEsc, &confCnt, &pendCnt, &cogs,
			&offCnt, &offNet, &costed,
		); err != nil {
			ordRows.Close()
			return out, err
		}
		netSales := math.Max(0, gross-disc-refund-returning)
		if gross == 0 && buyerPaid > 0 {
			netSales = math.Max(0, buyerPaid-returning)
		}
		if offNet > netSales {
			offNet = netSales
		}
		mpFees := comm + svc + txn + ship + other
		costs.sale(dt, store, costed, netSales)
		out.TotalOrders += ordCnt
		out.TotalUnits += unitCnt
		out.GrossSales += gross
		out.SellerDiscounts += disc
		out.NetSales += netSales
		out.OfflineOrders += offCnt
		out.OfflineNetSales += math.Round(offNet)
		out.OnlineOrders += max(0, ordCnt-offCnt)
		out.OnlineNetSales += math.Max(0, math.Round(netSales-offNet))
		out.BuyerPaidTotal += buyerPaid
		out.CommissionFees += comm
		out.ServiceFees += svc
		out.TransactionFees += txn
		out.ShippingNetCost += ship - returnShip
		out.ReturnShippingCost += returnShip
		out.ProcessingFees += proc
		out.TaxWithheld += tax
		out.AffiliateFees += affiliate
		out.ShippingProgramFees += program
		out.SellerVouchers += voucher
		out.OtherCharges += other - proc - tax - affiliate - program - voucher
		out.AdsTopUp += topUp
		out.UnitemisedOrders += unitemised
		out.RefundTotal += refund
		out.ReturningTotal += returning
		out.ReturningOrders += returningCnt
		out.TotalMarketplaceFees += mpFees
		out.ConfirmedEscrow += confEsc
		out.EstimatedPendingEscrow += pendEsc
		out.ConfirmedOrdersCount += confCnt
		out.PendingSettlementOrders += pendCnt
		out.COGS += cogs

		pt := dailyMap[dt]
		if pt == nil {
			pt = &DailyFinancePoint{Date: dt}
			dailyMap[dt] = pt
		}
		pt.Orders += ordCnt
		pt.NetSales += math.Round(netSales)
		pt.SettledEscrow += math.Round(confEsc)
		pt.MarketplaceFees += math.Round(mpFees)
		pt.COGS += math.Round(cogs)
	}
	ordRows.Close()

	storeShare := 1.0
	if byProduct {
		if wholeNetSales > 0 {
			storeShare = math.Min(1, out.NetSales/wholeNetSales)
		} else if out.TotalOrders == 0 {
			storeShare = 0
		}
	}

	// 2. Daily Shopee Ads Spend over [fromDate, toDate]
	adSQL, adArgs := `
		SELECT
			to_char(d.date, 'YYYY-MM-DD') AS dt,
			COALESCE(SUM(d.expense), 0)::float8
		FROM insight.ads_daily d
		JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND d.date >= $2::date AND d.date <= $3::date
		  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
		GROUP BY d.date`, []any{sc.MerchantID, out.From, out.To, filterStores, storeUUIDs}
	if byProduct {
		adSQL, adArgs = `SELECT to_char(a.date, 'YYYY-MM-DD'), COALESCE(SUM(a.expense), 0)::float8 FROM `+insight.ProductAdsSQL+` GROUP BY a.date`, append(adArgs, productIDs)
	}
	adRows, err := m.pool.Query(ctx, adSQL, adArgs...)
	if err != nil && byProduct {
		return out, fmt.Errorf("query finance product ads: %w", err)
	}
	if err == nil {
		for adRows.Next() {
			var dt string
			var exp float64
			if adRows.Scan(&dt, &exp) == nil {
				out.AdTax += exp * settlement.AdsTaxRate
				exp = settlement.AdsCost(exp)
				out.AdSpend += exp
				pt := dailyMap[dt]
				if pt == nil {
					pt = &DailyFinancePoint{Date: dt}
					dailyMap[dt] = pt
				}
				pt.AdSpend = math.Round(exp)
			}
		}
		adRows.Close()
	}

	// 3. Configured Cost Rules from finance.costs (PER_ORDER, PER_MONTH, TOTAL_REVENUE)
	catByID := map[int64]*CategorySpend{}
	catRows, err := m.pool.Query(ctx, `SELECT id, name FROM finance.cost_categories ORDER BY id ASC`)
	if err == nil {
		for catRows.Next() {
			var cid int64
			var cname string
			if catRows.Scan(&cid, &cname) == nil {
				catByID[cid] = &CategorySpend{CategoryID: cid, CategoryName: cname}
			}
		}
		catRows.Close()
	}

	costRows, err := m.pool.Query(ctx, `
		SELECT
			c.category_id,
			ct.code,
			COALESCE(c.value, 0)::float8,
			COALESCE(c.value_type, 'amount'),
			COALESCE(c.seller_store_id::text, ''),
			COALESCE(c.target_parent_skus, '{}'::text[])
		FROM finance.costs c
		JOIN finance.calculation_types ct ON ct.id = c.calculation_type_id
		WHERE c.merchant_id = $1
		  AND c.is_active = true
		  AND (NOT $2::bool OR c.seller_store_id IS NULL OR c.seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs)
	if err == nil {
		for costRows.Next() {
			var catID int64
			var calcCode, valType, store string
			var val float64
			var targetParentSKUs []string
			if costRows.Scan(&catID, &calcCode, &val, &valType, &store, &targetParentSKUs) == nil {
				out.ActiveCostRulesCount++
				var impact float64
				if len(targetParentSKUs) > 0 {
					scopedOrders, scopedNet, scopedDaily := m.scopedParentSKUSales(ctx, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, store, targetParentSKUs)
					switch {
					case strings.EqualFold(valType, "percentage") || calcCode == "TOTAL_REVENUE":
						rate := val
						if rate > 1 {
							rate = rate / 100.0
						}
						impact = costs.addScopedPercentage(store, targetParentSKUs, rate, scopedNet, scopedDaily)
					case calcCode == "PER_ORDER":
						impact = costs.addScopedPerOrder(store, targetParentSKUs, val, scopedOrders, scopedDaily)
					default:
						impact = costs.addScopedFixed(store, targetParentSKUs, val*storeShare/30.0, days, scopedNet)
					}
				} else {
					switch {
					case strings.EqualFold(valType, "percentage") || calcCode == "TOTAL_REVENUE":
						rate := val
						if rate > 1 {
							rate = rate / 100.0
						}
						impact = costs.percentage(store, rate)
					case calcCode == "PER_ORDER":
						impact = costs.perOrder(store, val)
					default:
						impact = costs.fixed(store, val*storeShare/30.0, days)
					}
				}
				out.ConfiguredCostRulesAmt += impact
				if cs := catByID[catID]; cs != nil {
					cs.RuleImpact += math.Round(impact)
				}
			}
		}
		costRows.Close()
	}

	// 4. Posted Expense Entries from finance.expense_entries
	expRows, err := m.pool.Query(ctx, `
		SELECT
			to_char(e.entry_date, 'YYYY-MM-DD') AS dt,
			e.category_id,
			COALESCE(SUM(e.amount), 0)::float8,
			COUNT(*)::int,
			COALESCE(e.seller_store_id::text, '')
		FROM finance.expense_entries e
		WHERE e.merchant_id = $1
		  AND e.status = 'POSTED'
		  AND e.entry_date >= $2::date AND e.entry_date <= $3::date
		  AND (NOT $4::bool OR e.seller_store_id = ANY($5::uuid[]))
		GROUP BY e.entry_date, e.category_id, e.seller_store_id`,
		sc.MerchantID, out.From, out.To, filterStores, storeUUIDs)
	if err == nil {
		for expRows.Next() {
			var dt string
			var catID int64
			var amt float64
			var cnt int
			var store string
			if expRows.Scan(&dt, &catID, &amt, &cnt, &store) == nil {
				amt *= storeShare
				costs.spent(store, amt)
				out.PostedExpensesAmt += amt
				out.PostedExpensesCount += cnt
				if cs := catByID[catID]; cs != nil {
					cs.ExpenseTotal += math.Round(amt)
				}
				pt := dailyMap[dt]
				if pt == nil {
					pt = &DailyFinancePoint{Date: dt}
					dailyMap[dt] = pt
				}
				pt.OperatingCosts += amt
			}
		}
		expRows.Close()
	}

	// Build contiguous daily series across [fromDate, toDate]
	for d := fromDate; !d.After(toDate); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		pt := dailyMap[key]
		if pt == nil {
			pt = &DailyFinancePoint{Date: key}
		}
		pt.OperatingCosts = math.Round(pt.OperatingCosts + costs.rulesOn(key))
		pt.NetProfit = math.Round(pt.NetSales - pt.COGS - pt.MarketplaceFees - pt.AdSpend - pt.OperatingCosts)
		out.DailyTrend = append(out.DailyTrend, *pt)
	}

	out.costs = costs

	for _, cs := range catByID {
		cs.TotalAmount = math.Round(cs.RuleImpact + cs.ExpenseTotal)
		if cs.TotalAmount > 0 {
			out.CategoryBreakdown = append(out.CategoryBreakdown, *cs)
		}
	}

	out.GrossSales = math.Round(out.GrossSales)
	out.SellerDiscounts = math.Round(out.SellerDiscounts)
	out.NetSales = math.Round(out.NetSales)
	out.BuyerPaidTotal = math.Round(out.BuyerPaidTotal)
	out.ConfirmedEscrow = math.Round(out.ConfirmedEscrow)
	out.EstimatedPendingEscrow = math.Round(out.EstimatedPendingEscrow)
	out.CommissionFees = math.Round(out.CommissionFees)
	out.ServiceFees = math.Round(out.ServiceFees)
	out.TransactionFees = math.Round(out.TransactionFees)
	out.ShippingNetCost = math.Round(out.ShippingNetCost)
	out.ReturnShippingCost = math.Round(out.ReturnShippingCost)
	for _, v := range []*float64{&out.ProcessingFees, &out.TaxWithheld, &out.AffiliateFees, &out.ShippingProgramFees, &out.SellerVouchers, &out.OtherCharges, &out.AdsTopUp} {
		*v = math.Round(*v) + 0 // no -0
	}
	out.RefundTotal = math.Round(out.RefundTotal)
	out.ReturningTotal = math.Round(out.ReturningTotal)
	out.TotalMarketplaceFees = math.Round(out.TotalMarketplaceFees)
	out.COGS = math.Round(out.COGS)
	out.AdSpend, out.AdTax = math.Round(out.AdSpend), math.Round(out.AdTax)
	out.ConfiguredCostRulesAmt = math.Round(out.ConfiguredCostRulesAmt)
	out.PostedExpensesAmt = math.Round(out.PostedExpensesAmt)

	// Integrate Asset Depreciation, Asset Maintenance, and Loan Interest/Penalty in a single round-trip
	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE((
				SELECT SUM(d.depreciation_amount)
				FROM finance.asset_depreciation_logs d
				JOIN finance.assets a ON a.id = d.asset_id
				WHERE d.merchant_id = $1::uuid
				  AND d.period_ym >= $4 AND d.period_ym <= $5
				  AND (NOT $6::bool OR a.seller_store_id = ANY($7::uuid[]))
			), 0),
			COALESCE((
				SELECT SUM(mt.cost)
				FROM finance.asset_maintenances mt
				JOIN finance.assets a ON a.id = mt.asset_id
				WHERE mt.merchant_id = $1::uuid
				  AND mt.maintenance_date >= $2::date AND mt.maintenance_date <= $3::date
				  AND (NOT $6::bool OR a.seller_store_id = ANY($7::uuid[]))
			), 0),
			COALESCE((
				SELECT SUM(p.interest_paid + p.penalty_paid)
				FROM finance.liability_payments p
				JOIN finance.liabilities l ON l.id = p.liability_id
				WHERE p.merchant_id = $1::uuid
				  AND p.status = 'PAID'
				  AND p.payment_date >= $2::date AND p.payment_date <= $3::date
				  AND (NOT $6::bool OR l.seller_store_id = ANY($7::uuid[]))
			), 0)
	`, sc.MerchantID, out.From, out.To, out.From[:7], out.To[:7], filterStores, storeUUIDs).Scan(
		&out.AssetDepreciationAmt,
		&out.AssetMaintenanceAmt,
		&out.LoanInterestPenaltyAmt,
	)
	out.AssetDepreciationAmt = math.Round(out.AssetDepreciationAmt)
	out.AssetMaintenanceAmt = math.Round(out.AssetMaintenanceAmt)
	out.LoanInterestPenaltyAmt = math.Round(out.LoanInterestPenaltyAmt)

	out.GrossProfit = math.Round(out.NetSales - out.COGS - out.TotalMarketplaceFees)
	out.NetOperatingProfit = math.Round(out.GrossProfit - out.AdSpend - out.ConfiguredCostRulesAmt - out.PostedExpensesAmt - out.AssetDepreciationAmt - out.AssetMaintenanceAmt - out.LoanInterestPenaltyAmt)
	if out.NetSales > 0 {
		out.PlatformTakeRatePct = math.Round((out.TotalMarketplaceFees/out.NetSales)*10000) / 100
		out.NetMarginPct = math.Round((out.NetOperatingProfit/out.NetSales)*10000) / 100
	}

	if slim {
		return out, nil
	}

	if !byProduct {
		if out.Upcoming, err = m.upcomingFees(ctx, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs); err != nil {
			return out, err
		}
		if out.ShopeeSales, err = m.shopeeSales(ctx, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, out.NetSales, out.RefundTotal+out.ReturningTotal); err != nil {
			return out, err
		}
	}

	// 5. Diagnostic list of sold SKUs in this exact Store & Period without any known HPP.
	// Note: Does NOT alter COGS, GrossProfit, or NetOperatingProfit above.
	missingRows, err := m.pool.Query(ctx, `
		WITH filtered_orders AS (
			SELECT o.id
			FROM commerce.orders o
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		),
		zero_hpp_lines AS (
			SELECT
				oi.order_id,
				oi.quantity,
				GREATEST(
					0,
					(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0)) - COALESCE(oi.seller_discount, 0)
				)::float8 AS line_rev,
				pv.id AS resolved_variant_id,
				COALESCE(pv.product_id, oi.product_id) AS resolved_product_id,
				COALESCE(NULLIF(TRIM(pv.sku), ''), NULLIF(TRIM(oi.internal_sku), ''), NULLIF(TRIM(oi.external_sku), ''), 'TANPA-SKU') AS eff_sku,
				COALESCE(NULLIF(TRIM(oi.external_sku), ''), '') AS ext_sku,
				COALESCE(NULLIF(TRIM(p.name), ''), NULLIF(TRIM(oi.product_name), ''), 'Produk Tanpa Nama') AS prod_name,
				COALESCE(
					NULLIF(TRIM(pv.variant_name), ''),
					NULLIF(TRIM(pv.attributes->>'variation'), ''),
					NULLIF(TRIM(oi.variation_name), ''),
					''
				) AS var_name
			FROM commerce.order_items oi
			JOIN filtered_orders fo ON fo.id = oi.order_id`+unitCostJoinsSQL+`
			LEFT JOIN inventory.products p
			  ON p.id = COALESCE(pv.product_id, oi.product_id) AND p.merchant_id = $1
			WHERE oi.merchant_id = $1
			  AND oi.quantity > 0
			  AND (cardinality($6::uuid[]) = 0 OR COALESCE(oi.product_id, pv.product_id) = ANY($6::uuid[]))
			  AND unit_hpp.cost <= 0
		),
		grouped_missing AS (
			SELECT
				z.resolved_variant_id,
				MAX(z.resolved_product_id::text) AS product_id_txt,
				MAX(z.eff_sku) AS eff_sku,
				MAX(z.ext_sku) AS ext_sku,
				MAX(z.prod_name) AS prod_name,
				MAX(z.var_name) AS var_name,
				COUNT(DISTINCT z.order_id)::int AS orders_cnt,
				COALESCE(SUM(z.quantity), 0)::int AS units_sold,
				COALESCE(SUM(z.line_rev), 0)::float8 AS rev_amt
			FROM zero_hpp_lines z
			GROUP BY
				z.resolved_variant_id,
				CASE WHEN z.resolved_variant_id IS NOT NULL THEN '' ELSE z.eff_sku END,
				CASE WHEN z.resolved_variant_id IS NOT NULL THEN '' ELSE z.prod_name END,
				CASE WHEN z.resolved_variant_id IS NOT NULL THEN '' ELSE z.var_name END
		)
		SELECT
			COALESCE(g.resolved_variant_id::text, '') AS variant_id,
			COALESCE(g.product_id_txt, '') AS product_id,
			g.eff_sku,
			g.ext_sku,
			g.prod_name,
			g.var_name,
			g.orders_cnt,
			g.units_sold,
			g.rev_amt,
			COALESCE(po_last.unit_cost, 0)::float8 AS last_po_cost
		FROM grouped_missing g
		LEFT JOIN LATERAL (
			SELECT COALESCE(gi.landed_unit_cost, poi.unit_cost)::float8 AS unit_cost
			FROM procure.purchase_order_items poi
			LEFT JOIN procure.goods_receiving_items gi
			  ON gi.po_item_id = poi.id AND gi.merchant_id = poi.merchant_id
			WHERE poi.merchant_id = $1
			  AND g.resolved_variant_id IS NOT NULL
			  AND poi.variant_id = g.resolved_variant_id
			  AND COALESCE(gi.landed_unit_cost, poi.unit_cost, 0) > 0
			ORDER BY poi.created_at DESC
			LIMIT 1
		) po_last ON true
		ORDER BY g.rev_amt DESC, g.units_sold DESC`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, productIDs)
	if err != nil {
		return out, fmt.Errorf("query finance missing hpp items: %w", err)
	}
	for missingRows.Next() {
		var it MissingHPPItem
		if scanErr := missingRows.Scan(
			&it.VariantID,
			&it.ProductID,
			&it.SKU,
			&it.ExternalSKU,
			&it.ProductName,
			&it.VariationName,
			&it.OrdersCount,
			&it.UnitsSold,
			&it.RevenueAmount,
			&it.LastPOUnitCost,
		); scanErr != nil {
			missingRows.Close()
			return out, scanErr
		}
		it.RevenueAmount = math.Round(it.RevenueAmount)
		it.LastPOUnitCost = math.Round(it.LastPOUnitCost)
		if it.UnitsSold > 0 {
			it.AvgSellingPrice = math.Round(it.RevenueAmount / float64(it.UnitsSold))
		}
		if it.VariantID != "" {
			it.MappingStatus = "MAPPED"
			it.CanEdit = true
		} else {
			it.MappingStatus = "UNMAPPED"
			it.CanEdit = false
		}
		out.MissingHPPItems = append(out.MissingHPPItems, it)
		out.MissingHPPSKUsCount++
		out.MissingHPPUnitsCount += it.UnitsSold
		out.MissingHPPRevenue += it.RevenueAmount
	}
	missingRows.Close()
	out.MissingHPPRevenue = math.Round(out.MissingHPPRevenue)
	if out.MissingHPPSKUsCount > 0 {
		_ = m.pool.QueryRow(ctx, `
			SELECT COUNT(DISTINCT oi.order_id)::int
			FROM commerce.order_items oi
			JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id`+unitCostJoinsSQL+`
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND oi.quantity > 0
			  AND (cardinality($6::uuid[]) = 0 OR COALESCE(oi.product_id, pv.product_id) = ANY($6::uuid[]))
			  AND unit_hpp.cost <= 0`,
			sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, productIDs,
		).Scan(&out.MissingHPPOrdersCount)
	}

	return out, nil
}

// ============================================================================
// 2. Marketplace Escrow & Settlement Reconciliation
// ============================================================================

func (m *Module) ListSettlements(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, verificationFilter, search string,
	limit, offset int,
) (SettlementPage, error) {
	return m.listSettlements(ctx, sc, fromStr, toStr, verificationFilter, search, "", limit, offset, false, nil)
}

// ListSettlementsWithProfit adds each order's net profit as the dashboard computes it
// for the period (that day's ads, costs shared over the period). With orderIDs, only
// those orders are listed.
func (m *Module) ListSettlementsWithProfit(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, verificationFilter, search string,
	limit, offset int,
	orderIDs []string,
) (SettlementPage, error) {
	if len(orderIDs) > 0 {
		limit, offset = len(orderIDs), 0
	}
	return m.listSettlements(ctx, sc, fromStr, toStr, verificationFilter, search, "", limit, offset, true, orderIDs)
}

func (m *Module) ListSettlementsByFee(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, verificationFilter, search, feeType string,
	limit, offset int,
) (SettlementPage, error) {
	return m.listSettlements(ctx, sc, fromStr, toStr, verificationFilter, search, feeType, limit, offset, false, nil)
}

func (m *Module) listSettlements(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, verificationFilter, search, feeType string,
	limit, offset int,
	includeNetProfit bool,
	orderIDs []string, // when set, only these orders
) (SettlementPage, error) {
	if orderIDs == nil {
		orderIDs = []string{}
	}
	feeFilter := strings.ToLower(strings.TrimSpace(feeType))
	if feeFilter != "affiliate" && feeFilter != "program" {
		feeFilter = ""
	}
	maxLimit := 200
	if feeFilter != "" {
		maxLimit = 1000
	}
	if limit <= 0 || limit > maxLimit {
		if feeFilter != "" {
			limit = 500
		} else {
			limit = 50
		}
	}
	if offset < 0 {
		offset = 0
	}
	out := SettlementPage{Items: []SettlementRow{}, AvailableMonths: []string{}}

	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}

	effFrom, effTo := strings.TrimSpace(fromStr), strings.TrimSpace(toStr)
	if !includeNetProfit || (effFrom == "" && effTo == "") {
		minOrd, maxOrd, availMonths := m.loadOrderSpanAndMonths(ctx, sc.MerchantID, filterStores, storeUUIDs)
		out.AvailableMonths = availMonths
		if effFrom == "" && effTo == "" && minOrd != nil && maxOrd != nil {
			effFrom = minOrd.Format("2006-01-02")
			effTo = maxOrd.Format("2006-01-02")
		}
	}
	_, _, fromWIB, toExclWIB, _ := parsePeriodWIB(effFrom, effTo)

	ver := strings.ToUpper(strings.TrimSpace(verificationFilter))
	if ver == "ALL" {
		ver = ""
	}
	q := "%" + strings.TrimSpace(search) + "%"

	err := m.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COALESCE(SUM((
				SELECT COALESCE(SUM(`+settlement.KeptUnitsSQL+`), 0)
				FROM commerce.order_items oi
				WHERE oi.merchant_id = o.merchant_id AND oi.order_id = o.id
			)), 0)::int,
			COUNT(*) FILTER (WHERE COALESCE(mfd.verification_status, 'ESTIMATED') = 'CONFIRMED' AND mfd.escrow_amount IS NOT NULL)::int,
			COUNT(*) FILTER (WHERE COALESCE(mfd.verification_status, 'ESTIMATED') <> 'CONFIRMED' OR mfd.escrow_amount IS NULL)::int,
			COALESCE(SUM(o.buyer_paid_amount), 0)::float8,
			COALESCE(SUM(COALESCE(mfd.commission_fee,0) + COALESCE(mfd.service_fee,0) + COALESCE(mfd.seller_transaction_fee,0) + `+shippingCostSQL+` + COALESCE(mfd.other_charges,0)), 0)::float8,
			COALESCE(SUM(CASE WHEN COALESCE(mfd.verification_status, 'ESTIMATED') = 'CONFIRMED' AND mfd.escrow_amount IS NOT NULL THEN mfd.escrow_amount ELSE 0 END), 0)::float8,
			COALESCE(SUM(CASE WHEN COALESCE(mfd.verification_status, 'ESTIMATED') <> 'CONFIRMED' OR mfd.escrow_amount IS NULL
				THEN GREATEST(0, COALESCE(o.buyer_paid_amount,0) - COALESCE(mfd.commission_fee,0) - COALESCE(mfd.service_fee,0) - COALESCE(mfd.seller_transaction_fee,0) - `+shippingCostSQL+` - COALESCE(mfd.other_charges,0) - COALESCE(mfd.refund_amount,0))
				ELSE 0 END), 0)::float8
		FROM commerce.orders o
		LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND o.order_date >= $2 AND o.order_date < $3
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '' OR COALESCE(mfd.verification_status, 'ESTIMATED') = $6)
		  AND ($7 = '%%' OR o.external_order_sn ILIKE $7)
		  AND ($8 = '' OR ($8 = 'affiliate' AND COALESCE(mfd.affiliate_fee, 0) > 0) OR ($8 = 'program' AND COALESCE(mfd.shipping_program_fee, 0) > 0))
		  AND (cardinality($9::uuid[]) = 0 OR o.id = ANY($9::uuid[]))`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, ver, q, feeFilter, orderIDs,
	).Scan(
		&out.Total,
		&out.TotalQty,
		&out.ConfirmedCount,
		&out.EstimatedCount,
		&out.TotalBuyerPaid,
		&out.TotalMarketplaceFees,
		&out.TotalConfirmedEscrow,
		&out.TotalEstimatedReceivable,
	)
	if err != nil {
		return out, fmt.Errorf("count settlements: %w", err)
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			o.id::text,
			o.external_order_sn,
			to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
			COALESCE(o.seller_store_id::text, ''),
			COALESCE(ss.store_code, 'UNASSIGNED'),
			COALESCE(ss.store_name, 'Unassigned Store'),
			sc.name,
			COALESCE(ca.store_name, ss.store_name, sc.name),
			COALESCE((
				SELECT array_agg(product_label ORDER BY product_label)
				FROM (
					SELECT DISTINCT CONCAT_WS(' · ',
						COALESCE(NULLIF(BTRIM(oi.product_name), ''), 'Produk tanpa nama'),
						NULLIF(BTRIM(oi.variation_name), '')
					) AS product_label
					FROM commerce.order_items oi
					WHERE oi.order_id = o.id AND oi.merchant_id = o.merchant_id
				) order_products
			), ARRAY[]::text[]),
			o.order_status,
			COALESCE(mfd.verification_status, 'ESTIMATED'),
			COALESCE(o.buyer_paid_amount, 0)::float8,
			COALESCE(mfd.commission_fee, 0)::float8,
			COALESCE(mfd.service_fee, 0)::float8,
			COALESCE(mfd.seller_transaction_fee, 0)::float8,
			COALESCE(mfd.shipping_fee, 0)::float8,
			`+settlement.ShippingCreditSQL+`::float8,
			COALESCE(mfd.reverse_shipping_fee, 0)::float8,
			COALESCE(mfd.other_charges, 0)::float8,
			COALESCE(mfd.seller_discount, 0)::float8,
			COALESCE(mfd.refund_amount, 0)::float8,
			mfd.escrow_amount::float8,
			COALESCE(order_profit.gross_sales, 0)::float8,
			COALESCE(order_profit.item_discount, 0)::float8,
			COALESCE(order_profit.cogs, 0)::float8,
			COALESCE(order_profit.missing_hpp, false),
			COALESCE(order_profit.total_qty, 0)::int,
			COALESCE(mfd.processing_fee, 0)::float8,
			COALESCE(mfd.tax_withheld, 0)::float8,
			COALESCE(mfd.affiliate_fee, 0)::float8,
			COALESCE(mfd.shipping_program_fee, 0)::float8,
			CASE WHEN mfd.processing_fee IS NULL THEN 0 ELSE COALESCE(mfd.voucher_from_seller, 0) END::float8
		FROM commerce.orders o
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		LEFT JOIN commerce.channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
		LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)), 0)::float8 AS gross_sales,
				COALESCE(SUM(COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_discount,
				COALESCE(SUM(`+settlement.KeptUnitsSQL+` * unit_hpp.cost), 0)::float8 AS cogs,
				BOOL_OR(unit_hpp.cost = 0) AS missing_hpp,
				COALESCE(SUM(`+settlement.KeptUnitsSQL+`), 0)::int AS total_qty
			FROM commerce.order_items oi`+unitCostJoinsSQL+`
			WHERE oi.merchant_id = $1 AND oi.order_id = o.id
		) order_profit ON true
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND o.order_date >= $2 AND o.order_date < $3
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '' OR COALESCE(mfd.verification_status, 'ESTIMATED') = $6)
		  AND ($7 = '%%' OR o.external_order_sn ILIKE $7)
		  AND ($10 = '' OR ($10 = 'affiliate' AND COALESCE(mfd.affiliate_fee, 0) > 0) OR ($10 = 'program' AND COALESCE(mfd.shipping_program_fee, 0) > 0))
		  AND (cardinality($11::uuid[]) = 0 OR o.id = ANY($11::uuid[]))
		ORDER BY o.order_date DESC
		LIMIT $8 OFFSET $9`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, ver, q, limit, offset, feeFilter, orderIDs)
	if err != nil {
		return out, fmt.Errorf("list settlements: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var r SettlementRow
		if err := rows.Scan(
			&r.OrderID, &r.ExternalOrderSN, &r.OrderDate,
			&r.SellerStoreID, &r.StoreCode, &r.StoreName,
			&r.Channel, &r.ShopName, &r.ProductNames, &r.OrderStatus, &r.VerificationStatus,
			&r.BuyerPaidAmount, &r.CommissionFee, &r.ServiceFee, &r.TransactionFee,
			&r.ShippingFee, &r.ShippingRebate, &r.ReturnShippingFee, &r.OtherCharges, &r.SellerDiscount, &r.RefundAmount,
			&r.EscrowAmount, &r.grossSales, &r.itemDiscount, &r.cogs, &r.MissingHPP, &r.TotalQty,
			&r.ProcessingFee, &r.TaxWithheld, &r.AffiliateFee, &r.ShippingProgramFee, &r.SellerVoucher,
		); err != nil {
			return out, err
		}
		shipNet := math.Max(0, r.ShippingFee-r.ShippingRebate) + r.ReturnShippingFee
		r.TotalDeductions = math.Round(r.CommissionFee + r.ServiceFee + r.TransactionFee + shipNet + r.OtherCharges + r.RefundAmount)
		r.ExpectedNetPayout = math.Max(0, math.Round(r.BuyerPaidAmount-r.TotalDeductions))
		netSales := math.Max(0, r.grossSales-r.itemDiscount-math.Max(0, r.SellerDiscount-r.itemDiscount)-r.RefundAmount)
		if r.grossSales == 0 && r.BuyerPaidAmount > 0 {
			netSales = r.BuyerPaidAmount
		}
		r.netSales = netSales
		r.NetSales = netSales
		r.COGS = r.cogs
		r.MarketplaceFees = r.CommissionFee + r.ServiceFee + r.TransactionFee + shipNet + r.OtherCharges
		r.ProfitContribution = math.Round(netSales - r.cogs - r.CommissionFee - r.ServiceFee - r.TransactionFee - shipNet - r.OtherCharges)
		out.Items = append(out.Items, r)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if includeNetProfit && len(out.Items) > 0 {
		periodOverview, err := m.getOverviewSlim(ctx, sc, fromStr, toStr)
		if err != nil {
			return out, fmt.Errorf("calculate settlement net profit: %w", err)
		}
		ids := make([]string, len(out.Items))
		for i := range out.Items {
			ids[i] = out.Items[i].OrderID
		}
		ads, charged, err := m.adsPerOrder(ctx, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, ids)
		if err != nil {
			return out, err
		}
		out.AdSpend = periodOverview.AdSpend
		out.AdsWithoutOrders = math.Max(0, math.Round(periodOverview.AdSpend-charged))
		for i := range out.Items {
			row := &out.Items[i]
			a := ads[row.OrderID]
			row.AllocatedAdSpend, row.AdProductSpend, row.AdProductOrders = a.Spend, a.ProductDay, a.ProductSold
			perOrder, total := periodOverview.costs.ofOrder(row.SellerStoreID, row.netSales)
			row.PerOrderCosts, row.AllocatedOpex = math.Round(perOrder), math.Round(total)
			row.ProfitContribution -= row.AllocatedAdSpend + row.AllocatedOpex
		}

	}
	out.TotalBuyerPaid = math.Round(out.TotalBuyerPaid)
	out.TotalMarketplaceFees = math.Round(out.TotalMarketplaceFees)
	out.TotalConfirmedEscrow = math.Round(out.TotalConfirmedEscrow)
	out.TotalEstimatedReceivable = math.Round(out.TotalEstimatedReceivable)
	return out, rows.Err()
}

// ============================================================================
// 3. Operational Expense Ledger (finance.expense_entries)
// ============================================================================

func (m *Module) ListExpenses(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, statusFilter, search string,
	categoryID int64,
) ([]ExpenseEntry, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return []ExpenseEntry{}, nil
	}
	st := strings.ToUpper(strings.TrimSpace(statusFilter))
	if st == "ALL" {
		st = ""
	}
	q := "%" + strings.TrimSpace(search) + "%"

	rows, err := m.pool.Query(ctx, `
		SELECT
			e.id::text,
			e.entry_code,
			e.merchant_id::text,
			COALESCE(e.seller_store_id::text, ''),
			COALESCE(ss.store_code, ''),
			COALESCE(ss.store_name, 'Semua Store (Umum)'),
			e.category_id,
			cat.name,
			to_char(e.entry_date, 'YYYY-MM-DD'),
			e.title,
			e.vendor,
			e.payment_method,
			e.amount::float8,
			e.status,
			e.reference_no,
			e.notes,
			COALESCE(u.email, ''),
			e.created_at,
			e.updated_at
		FROM finance.expense_entries e
		JOIN finance.cost_categories cat ON cat.id = e.category_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = e.seller_store_id AND ss.seller_id = e.merchant_id
		LEFT JOIN identity.users u ON u.id = e.created_by
		WHERE e.merchant_id = $1
		  AND ($2 = '' OR e.entry_date >= $2::date)
		  AND ($3 = '' OR e.entry_date <= $3::date)
		  AND ($4 = '' OR e.status = $4)
		  AND ($5::bigint = 0 OR e.category_id = $5)
		  AND ($6 = '%%' OR e.title ILIKE $6 OR e.vendor ILIKE $6 OR e.entry_code ILIKE $6 OR e.reference_no ILIKE $6)
		  AND (NOT $7::bool OR e.seller_store_id = ANY($8::uuid[]))
		ORDER BY e.entry_date DESC, e.created_at DESC
		LIMIT 500`,
		sc.MerchantID, strings.TrimSpace(fromStr), strings.TrimSpace(toStr), st, categoryID, q, filterStores, storeUUIDs)
	if err != nil {
		return nil, fmt.Errorf("list finance expenses: %w", err)
	}
	defer rows.Close()

	out := []ExpenseEntry{}
	for rows.Next() {
		var it ExpenseEntry
		if err := rows.Scan(
			&it.ID, &it.EntryCode, &it.MerchantID,
			&it.SellerStoreID, &it.StoreCode, &it.StoreName,
			&it.CategoryID, &it.CategoryName, &it.EntryDate,
			&it.Title, &it.Vendor, &it.PaymentMethod,
			&it.Amount, &it.Status, &it.ReferenceNo, &it.Notes,
			&it.CreatedByMail, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (m *Module) CreateExpense(ctx context.Context, merchantID, actorID string, in ExpenseInput) (ExpenseEntry, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return ExpenseEntry{}, fmt.Errorf("%w: judul pengeluaran wajib diisi", ErrInvalidInput)
	}
	if in.CategoryID <= 0 {
		return ExpenseEntry{}, fmt.Errorf("%w: kategori pengeluaran wajib dipilih", ErrInvalidInput)
	}
	if in.Amount <= 0 {
		return ExpenseEntry{}, fmt.Errorf("%w: nominal pengeluaran harus lebih dari 0", ErrInvalidInput)
	}
	entryDate := strings.TrimSpace(in.EntryDate)
	if entryDate == "" {
		entryDate = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", entryDate); err != nil {
		return ExpenseEntry{}, fmt.Errorf("%w: tanggal harus format YYYY-MM-DD", ErrInvalidInput)
	}
	status := strings.ToUpper(strings.TrimSpace(in.Status))
	if status == "" {
		status = "POSTED"
	}
	if status != "DRAFT" && status != "POSTED" && status != "VOID" {
		return ExpenseEntry{}, fmt.Errorf("%w: status pengeluaran tidak valid", ErrInvalidInput)
	}
	payMethod := strings.ToUpper(strings.TrimSpace(in.PaymentMethod))
	if payMethod == "" {
		payMethod = "BANK_TRANSFER"
	}
	storeUUID := ""
	if strings.TrimSpace(in.SellerStoreID) != "" {
		storeUUID = m.ResolveStoreUUID(ctx, merchantID, in.SellerStoreID)
		if storeUUID == nilSentinelUUID {
			return ExpenseEntry{}, fmt.Errorf("%w: store tidak ditemukan", ErrInvalidInput)
		}
	}

	var newID string
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var seq int
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM finance.expense_entries WHERE merchant_id = $1`, merchantID).Scan(&seq)
		code := fmt.Sprintf("EXP-%s-%04d", time.Now().Format("060102"), seq+1)

		if err := tx.QueryRow(ctx, `
			INSERT INTO finance.expense_entries (
				entry_code, merchant_id, seller_store_id, category_id, entry_date,
				title, vendor, payment_method, amount, status, reference_no, notes, created_by
			) VALUES (
				$1, $2, NULLIF($3,'')::uuid, $4, $5::date,
				$6, $7, $8, $9, $10, $11, $12, NULLIF($13,'')::uuid
			) RETURNING id::text`,
			code, merchantID, storeUUID, in.CategoryID, entryDate,
			title, strings.TrimSpace(in.Vendor), payMethod, in.Amount, status,
			strings.TrimSpace(in.ReferenceNo), strings.TrimSpace(in.Notes), actorID,
		).Scan(&newID); err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "FINANCE_EXPENSE_CREATED", "expense_entry", newID, in)
	})
	if err != nil {
		return ExpenseEntry{}, err
	}
	return m.GetExpense(ctx, merchantID, newID)
}

func (m *Module) GetExpense(ctx context.Context, merchantID, id string) (ExpenseEntry, error) {
	list, err := m.ListExpenses(ctx, Scope{MerchantID: merchantID}, "", "", "", "", 0)
	if err != nil {
		return ExpenseEntry{}, err
	}
	for _, it := range list {
		if it.ID == id {
			return it, nil
		}
	}
	return ExpenseEntry{}, ErrNotFound
}

func (m *Module) UpdateExpense(ctx context.Context, merchantID, actorID, id string, in ExpenseInput) (ExpenseEntry, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return ExpenseEntry{}, fmt.Errorf("%w: judul pengeluaran wajib diisi", ErrInvalidInput)
	}
	if in.CategoryID <= 0 || in.Amount <= 0 {
		return ExpenseEntry{}, fmt.Errorf("%w: kategori dan nominal wajib valid", ErrInvalidInput)
	}
	entryDate := strings.TrimSpace(in.EntryDate)
	if _, err := time.Parse("2006-01-02", entryDate); err != nil {
		return ExpenseEntry{}, fmt.Errorf("%w: tanggal harus format YYYY-MM-DD", ErrInvalidInput)
	}
	status := strings.ToUpper(strings.TrimSpace(in.Status))
	if status != "DRAFT" && status != "POSTED" && status != "VOID" {
		status = "POSTED"
	}
	payMethod := strings.ToUpper(strings.TrimSpace(in.PaymentMethod))
	if payMethod == "" {
		payMethod = "BANK_TRANSFER"
	}
	storeUUID := ""
	if strings.TrimSpace(in.SellerStoreID) != "" {
		storeUUID = m.ResolveStoreUUID(ctx, merchantID, in.SellerStoreID)
		if storeUUID == nilSentinelUUID {
			return ExpenseEntry{}, fmt.Errorf("%w: store tidak ditemukan", ErrInvalidInput)
		}
	}

	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE finance.expense_entries
			SET seller_store_id = NULLIF($3,'')::uuid,
			    category_id     = $4,
			    entry_date      = $5::date,
			    title           = $6,
			    vendor          = $7,
			    payment_method  = $8,
			    amount          = $9,
			    status          = $10,
			    reference_no    = $11,
			    notes           = $12,
			    updated_at      = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, id, storeUUID, in.CategoryID, entryDate,
			title, strings.TrimSpace(in.Vendor), payMethod, in.Amount, status,
			strings.TrimSpace(in.ReferenceNo), strings.TrimSpace(in.Notes),
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "FINANCE_EXPENSE_UPDATED", "expense_entry", id, in)
	})
	if err != nil {
		return ExpenseEntry{}, err
	}
	return m.GetExpense(ctx, merchantID, id)
}

func (m *Module) DeleteExpense(ctx context.Context, merchantID, actorID, id string) error {
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM finance.expense_entries WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "FINANCE_EXPENSE_DELETED", "expense_entry", id, nil)
	})
}

func (m *Module) recordAuditTx(ctx context.Context, tx pgx.Tx, merchantID, actorID, action, entityType, entityID string, payload any) error {
	b, _ := json.Marshal(payload)
	_, err := tx.Exec(ctx, `
		INSERT INTO finance.audit_logs (merchant_id, actor_user_id, action, entity_type, entity_id, payload)
		VALUES ($1, NULLIF($2,'')::uuid, $3, $4, $5, $6)`,
		merchantID, actorID, action, entityType, entityID, b)
	return err
}

// scopedParentSKUSales computes matching distinct order count and net sales (total and per WIB day)
// for orders containing at least one item whose master product's internal_sku is in parentSKUs.
func (m *Module) scopedParentSKUSales(
	ctx context.Context,
	merchantID string,
	fromTime, toExcl time.Time,
	filterStores bool,
	storeUUIDs []string,
	ruleStore string,
	parentSKUs []string,
) (totalOrders, totalNet float64, daily map[string]*storeSales) {
	daily = map[string]*storeSales{}
	upperSKUs := make([]string, 0, len(parentSKUs))
	for _, s := range parentSKUs {
		if k := strings.ToUpper(strings.TrimSpace(s)); k != "" {
			upperSKUs = append(upperSKUs, k)
		}
	}
	if len(upperSKUs) == 0 {
		return 0, 0, daily
	}
	rows, err := m.pool.Query(ctx, `
		WITH matched_lines AS (
			SELECT
				o.id AS order_id,
				to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS day,
				GREATEST(0, (oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)) - COALESCE(oi.seller_discount, 0))::float8 AS line_net
			FROM commerce.orders o
			JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LEFT JOIN LATERAL (
				SELECT v.product_id
				FROM inventory.product_variants v
				WHERE v.merchant_id = $1
				  AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
				LIMIT 1
			) pv ON oi.product_id IS NULL
			JOIN inventory.products p ON p.id = COALESCE(oi.product_id, pv.product_id) AND p.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND ($6 = '' OR o.seller_store_id::text = $6)
			  AND UPPER(TRIM(COALESCE(p.internal_sku, ''))) = ANY($7::text[])
		)
		SELECT day, COUNT(DISTINCT order_id)::float8, COALESCE(SUM(line_net), 0)::float8
		FROM matched_lines
		GROUP BY day`,
		merchantID, fromTime, toExcl, filterStores, storeUUIDs, ruleStore, upperSKUs)
	if err != nil {
		return 0, 0, daily
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var orders, net float64
		if rows.Scan(&day, &orders, &net) == nil {
			daily[day] = &storeSales{orders: orders, net: net}
			totalOrders += orders
			totalNet += net
		}
	}
	return totalOrders, totalNet, daily
}

type ParentSKUOption struct {
	ProductID    string `json:"product_id"`
	ParentSKU    string `json:"parent_sku"`
	Name         string `json:"name"`
	ImageURL     string `json:"image_url"`
	VariantCount int    `json:"variant_count"`
}

// SearchParentSKUs searches master products (SKU Induk) for the merchant so Cost Management
// rules (e.g. Biaya Pengemasan) can optionally target specific SKU Induk.
func (m *Module) SearchParentSKUs(ctx context.Context, merchantID, q string, limit int) ([]ParentSKUOption, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	pattern := "%" + strings.TrimSpace(q) + "%"
	rows, err := m.pool.Query(ctx, `
		SELECT
			p.id::text,
			TRIM(p.internal_sku) AS parent_sku,
			COALESCE(p.name, '') AS name,
			COALESCE(p.image_url, '') AS image_url,
			COUNT(v.id)::int AS variant_count
		FROM inventory.products p
		LEFT JOIN inventory.product_variants v ON v.product_id = p.id AND v.merchant_id = p.merchant_id
		WHERE p.merchant_id = $1
		  AND TRIM(COALESCE(p.internal_sku, '')) <> ''
		  AND ($2 = '%%' OR p.internal_sku ILIKE $2 OR p.name ILIKE $2)
		GROUP BY p.id, p.internal_sku, p.name, p.image_url
		ORDER BY p.internal_sku ASC
		LIMIT $3`,
		merchantID, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ParentSKUOption, 0)
	for rows.Next() {
		var item ParentSKUOption
		if err := rows.Scan(&item.ProductID, &item.ParentSKU, &item.Name, &item.ImageURL, &item.VariantCount); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
