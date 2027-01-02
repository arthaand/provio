// Package finance implements PROViO Finance (schema `finance`):
// Cost Management (`finance.costs`, `finance.cost_categories`, `finance.calculation_types`,
// `finance.cost_source_types`), Operational Expense Ledger (`finance.expense_entries`),
// Marketplace Escrow & Settlement Reconciliation, and Seller/Store P&L Overview.
package finance

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"sync"
	"time"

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
