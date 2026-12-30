// Package commerce implements PROViO Commerce (PostgreSQL schema `commerce`):
// Omnichannel Sales Channels Overview, Marketplace & Offline Unified Sales Ledger,
// Mini POS (Mode Kasir Cepat), Manual / Offline Orders (Walk-in, WhatsApp, B2B, Event),
// Customer Directory, POS Registers, and Bulk CSV/Excel Sales Import.
package commerce

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/contracts/inventory"
)

//go:embed schema.sql
var commerceSchemaSQL string

var (
	ErrNotFound     = errors.New("data penjualan tidak ditemukan")
	ErrInvalidInput = errors.New("input penjualan tidak valid")
)

const (
	nilSentinelUUID           = "00000000-0000-0000-0000-000000000000"
	offlineSalesChannelSeedID = "01970000-0000-7000-8100-000000000008"
)

type Module struct {
	pool       *pgxpool.Pool
	warehouses inventory.WarehouseDirectory
}

// WithInventory injects the Inventory context's published contract; the module
// reads warehouses through it instead of querying schema inventory (review R3).
func (m *Module) WithInventory(dir inventory.WarehouseDirectory) *Module {
	m.warehouses = dir
	return m
}

// activeWarehouses reads the merchant's warehouses through the Inventory contract.
func (m *Module) activeWarehouses(ctx context.Context, merchantID string) ([]inventory.Warehouse, error) {
	if m.warehouses == nil {
		return nil, errors.New("commerce: inventory warehouse directory not configured")
	}
	return m.warehouses.ActiveWarehouses(ctx, merchantID)
}

func New(pool *pgxpool.Pool) *Module {
	return &Module{pool: pool}
}

// EnsureSchema applies migration 0055 idempotently at API startup.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, commerceSchemaSQL); err != nil {
		return fmt.Errorf("apply PROViO Commerce schema (0055): %w", err)
	}
	return nil
}

// Scope carries tenant & store access boundaries for every PROViO Commerce query.
type Scope struct {
	MerchantID      string
	StoreID         string
	AllowedStoreIDs []string
	Restricted      bool
	ProductIDs      []string // GetOverview sales figures only: master products, empty = all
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

func (m *Module) availableMonths(ctx context.Context, merchantID string, filterStores bool, storeUUIDs []string) []string {
	months := []string{}
	_ = m.pool.QueryRow(ctx, `
		SELECT COALESCE(
			ARRAY_AGG(DISTINCT to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM')
			          ORDER BY to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM') DESC),
			'{}'
		)
		FROM commerce.orders o
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND (NOT $2::bool OR o.seller_store_id = ANY($3::uuid[]))`,
		merchantID, filterStores, storeUUIDs,
	).Scan(&months)
	if months == nil {
		months = []string{}
	}
	return months
}

// ============================================================================
// Models
// ============================================================================

type ChannelPerformanceRow struct {
	ChannelCode  string  `json:"channel_code"`
	ChannelLabel string  `json:"channel_label"`
	Category     string  `json:"category"` // MARKETPLACE | POS
	Orders       int     `json:"orders"`
	Units        int     `json:"units"`
	NetSales     float64 `json:"net_sales"`
	ChannelFees  float64 `json:"channel_fees"`
	SharePct     float64 `json:"share_pct"`
}

type DailyCommercePoint struct {
	Date             string  `json:"date"`
	MarketplaceSales float64 `json:"marketplace_sales"`
	OfflineSales     float64 `json:"offline_sales"`
	TotalOrders      int     `json:"total_orders"`
}

type RecentSalesLedgerRow struct {
	OrderID          string  `json:"order_id"`
	ExternalOrderSN  string  `json:"external_order_sn"`
	OrderDate        string  `json:"order_date"`
	StoreCode        string  `json:"store_code"`
	StoreName        string  `json:"store_name"`
	ChannelCode      string  `json:"channel_code"`
	ChannelLabel     string  `json:"channel_label"`
	ChannelCategory  string  `json:"channel_category"`
	CustomerName     string  `json:"customer_name"`
	PaymentMethod    string  `json:"payment_method"`
	OrderStatus      string  `json:"order_status"`
	SettlementStatus string  `json:"settlement_status"`
	BuyerPaidAmount  float64 `json:"buyer_paid_amount"`
}

type CommerceOverview struct {
	From                   string                  `json:"from"`
	To                     string                  `json:"to"`
	Days                   int                     `json:"days"`
	AvailableMonths        []string                `json:"available_months"`
	TotalOrders            int                     `json:"total_orders"`
	TotalUnits             int                     `json:"total_units"`
	GrossSales             float64                 `json:"gross_sales"`
	NetSales               float64                 `json:"net_sales"`
	AvgOrderValue          float64                 `json:"avg_order_value"`
	MarketplaceOrders      int                     `json:"marketplace_orders"`
	MarketplaceUnits       int                     `json:"marketplace_units"`
	MarketplaceNetSales    float64                 `json:"marketplace_net_sales"`
	OfflineOrders          int                     `json:"offline_orders"`
	OfflineUnits           int                     `json:"offline_units"`
	OfflineNetSales        float64                 `json:"offline_net_sales"`
	PendingTempoOrders     int                     `json:"pending_tempo_orders"`
	PendingTempoAmount     float64                 `json:"pending_tempo_amount"`
	ActiveStoresCount      int                     `json:"active_stores_count"`
	ConnectedChannelsCount int                     `json:"connected_channels_count"`
	CustomersCount         int                     `json:"customers_count"`
	ChannelBreakdown       []ChannelPerformanceRow `json:"channel_breakdown"`
	DailyTrend             []DailyCommercePoint    `json:"daily_trend"`
	RecentOrders           []RecentSalesLedgerRow  `json:"recent_orders"`
}

type StoreOption struct {
	ID                 string `json:"id"`
	StoreCode          string `json:"store_code"`
	StoreName          string `json:"store_name"`
	DefaultWarehouseID string `json:"default_warehouse_id"`
}

type WarehouseOption struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type PosRegisterView struct {
	ID                   string  `json:"id"`
	RegisterCode         string  `json:"register_code"`
	RegisterName         string  `json:"register_name"`
	SellerStoreID        string  `json:"seller_store_id"`
	WarehouseID          string  `json:"warehouse_id"`
	SubChannel           string  `json:"sub_channel"`
	DefaultPaymentMethod string  `json:"default_payment_method"`
	DefaultMDRPct        float64 `json:"default_mdr_pct"`
	AutoDeductStock      bool    `json:"auto_deduct_stock"`
}

type CustomerOption struct {
	ID          string  `json:"id"`
	Code        string  `json:"customer_code"`
	Name        string  `json:"name"`
	Phone       string  `json:"phone"`
	City        string  `json:"city"`
	Segment     string  `json:"segment"`
	TotalOrders int     `json:"total_orders"`
	TotalSpent  float64 `json:"total_spent"`
}

type CatalogVariant struct {
	VariantID    string  `json:"variant_id"`
	ProductID    string  `json:"product_id"`
	SKU          string  `json:"sku"`
	ProductName  string  `json:"product_name"`
	VariantName  string  `json:"variant_name"`
	Category     string  `json:"category"`
	SellingPrice float64 `json:"selling_price"`
	CostPrice    float64 `json:"cost_price"`
	OnHandQty    int     `json:"on_hand_qty"`
	AvailableQty int     `json:"available_qty"`
	ImageURL     string  `json:"image_url,omitempty"`
}

type PosCatalogResponse struct {
	Stores     []StoreOption     `json:"stores"`
	Warehouses []WarehouseOption `json:"warehouses"`
	Registers  []PosRegisterView `json:"registers"`
	Customers  []CustomerOption  `json:"customers"`
	Items      []CatalogVariant  `json:"items"`
}

type OfflineOrderItemView struct {
	ID             string  `json:"id"`
	VariantID      string  `json:"variant_id"`
	SKU            string  `json:"sku"`
	ProductName    string  `json:"product_name"`
	VariationName  string  `json:"variation_name"`
	Quantity       int     `json:"quantity"`
	OriginalPrice  float64 `json:"original_price"`
	DealPrice      float64 `json:"deal_price"`
	SellerDiscount float64 `json:"seller_discount"`
	CostPrice      float64 `json:"cost_price"`
	LineNet        float64 `json:"line_net"`
}

type OfflineOrderView struct {
	ID               string                 `json:"id"`
	InvoiceNo        string                 `json:"invoice_no"`
	OrderDate        string                 `json:"order_date"`
	SellerStoreID    string                 `json:"seller_store_id"`
	StoreCode        string                 `json:"store_code"`
	StoreName        string                 `json:"store_name"`
	WarehouseID      string                 `json:"warehouse_id"`
	WarehouseCode    string                 `json:"warehouse_code"`
	SubChannel       string                 `json:"sub_channel"`
	CustomerName     string                 `json:"customer_name"`
	CustomerPhone    string                 `json:"customer_phone"`
	City             string                 `json:"city"`
	PaymentMethod    string                 `json:"payment_method"`
	PaymentStatus    string                 `json:"payment_status"` // PAID | TEMPO | VOID
	OrderStatus      string                 `json:"order_status"`
	DueDate          string                 `json:"due_date"`
	ReferenceNo      string                 `json:"reference_no"`
	Notes            string                 `json:"notes"`
	DeductStock      bool                   `json:"deduct_stock"`
	CashierEmail     string                 `json:"cashier_email"`
	TotalUnits       int                    `json:"total_units"`
	GrossAmount      float64                `json:"gross_amount"`
	SellerDiscount   float64                `json:"seller_discount"`
	BuyerShippingFee float64                `json:"buyer_shipping_fee"`
	SellerShipCost   float64                `json:"seller_shipping_cost"`
	PaymentFee       float64                `json:"payment_fee"`
	BuyerPaidAmount  float64                `json:"buyer_paid_amount"`
	NetReceived      float64                `json:"net_received"`
	COGS             float64                `json:"cogs"`
	GrossProfit      float64                `json:"gross_profit"`
	Items            []OfflineOrderItemView `json:"items"`
}

type OfflineOrdersPage struct {
	Items             []OfflineOrderView `json:"items"`
	AvailableMonths   []string           `json:"available_months"`
	TotalOrders       int                `json:"total_orders"`
	TotalUnits        int                `json:"total_units"`
	NetSales          float64            `json:"net_sales"`
	ConfirmedCash     float64            `json:"confirmed_cash"`
	PendingReceivable float64            `json:"pending_receivable"`
	PaymentFees       float64            `json:"payment_fees"`
	TotalCOGS         float64            `json:"total_cogs"`
	GrossProfit       float64            `json:"gross_profit"`
}

type OfflineOrderItemInput struct {
	VariantID     string  `json:"variant_id"`
	SKU           string  `json:"sku"`
	ProductName   string  `json:"product_name"`
	VariationName string  `json:"variation_name"`
	Quantity      int     `json:"quantity"`
	UnitPrice     float64 `json:"unit_price"`
	LineDiscount  float64 `json:"line_discount"`
}

type CreateOfflineOrderInput struct {
	InvoiceNo        string                  `json:"invoice_no"`
	OrderDate        string                  `json:"order_date"`
	SellerStoreID    string                  `json:"seller_store_id"`
	WarehouseID      string                  `json:"warehouse_id"`
	RegisterID       string                  `json:"register_id"`
	SubChannel       string                  `json:"sub_channel"`    // WALK_IN | WHATSAPP | B2B | EVENT
	PaymentMethod    string                  `json:"payment_method"` // CASH | TRANSFER | QRIS | EDC | TEMPO
	PaymentStatus    string                  `json:"payment_status"` // PAID | TEMPO
	DueDate          string                  `json:"due_date"`
	CustomerName     string                  `json:"customer_name"`
	CustomerPhone    string                  `json:"customer_phone"`
	City             string                  `json:"city"`
	OrderDiscount    float64                 `json:"order_discount"`
	BuyerShippingFee float64                 `json:"buyer_shipping_fee"`
	SellerShipCost   float64                 `json:"seller_shipping_cost"`
	PaymentFee       float64                 `json:"payment_fee"`
	ReferenceNo      string                  `json:"reference_no"`
	Notes            string                  `json:"notes"`
	DeductStock      *bool                   `json:"deduct_stock"`
	Items            []OfflineOrderItemInput `json:"items"`
}

type OfflineImportRowInput struct {
	InvoiceNo     string  `json:"invoice_no"`
	OrderDate     string  `json:"order_date"`
	StoreCode     string  `json:"store_code"`
	WarehouseCode string  `json:"warehouse_code"`
	SubChannel    string  `json:"sub_channel"`
	CustomerName  string  `json:"customer_name"`
	CustomerPhone string  `json:"customer_phone"`
	City          string  `json:"city"`
	SKU           string  `json:"sku"`
	ProductName   string  `json:"product_name"`
	Quantity      int     `json:"quantity"`
	UnitPrice     float64 `json:"unit_price"`
	Discount      float64 `json:"discount"`
	PaymentMethod string  `json:"payment_method"`
	PaymentStatus string  `json:"payment_status"`
	PaymentFee    float64 `json:"payment_fee"`
	Notes         string  `json:"notes"`
}

type ImportOfflineOrdersInput struct {
	SellerStoreID string                  `json:"seller_store_id"`
	WarehouseID   string                  `json:"warehouse_id"`
	DeductStock   bool                    `json:"deduct_stock"`
	Rows          []OfflineImportRowInput `json:"rows"`
}

type ImportOfflineOrdersResult struct {
	ImportedOrders int      `json:"imported_orders"`
	ImportedItems  int      `json:"imported_items"`
	SkippedOrders  int      `json:"skipped_orders"`
	Errors         []string `json:"errors"`
}

// ============================================================================
// 1. Commerce Overview (All Marketplace + Offline + POS Sales Channels)
// ============================================================================

func subChannelLabel(code, fallback string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "WALK_IN":
		return "Kasir Toko Fisik (Walk-in POS)"
	case "WHATSAPP":
		return "WhatsApp & Chat Direct"
	case "B2B":
		return "Grosir / B2B & Reseller"
	case "EVENT":
		return "Event, Bazaar & Pop-up"
	case "OFFLINE_POS":
		return "Offline POS"
	case "SHOPEE":
		return "Shopee"
	case "LOOPA":
		return "Loopa Store"
	case "TIKTOK_SHOP", "TIKTOK":
		return "TikTok Shop"
	case "TOKOPEDIA":
		return "Tokopedia"
	case "LAZADA":
		return "Lazada"
	case "SHOPIFY":
		return "Shopify"
	default:
		if fallback != "" {
			return fallback
		}
		return code
	}
}

func (m *Module) GetOverview(ctx context.Context, sc Scope, fromStr, toStr string) (CommerceOverview, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	fromDate, toDate, fromWIB, toExclWIB, days := parsePeriodWIB(fromStr, toStr)

	out := CommerceOverview{
		From:             fromDate.Format("2006-01-02"),
		To:               toDate.Format("2006-01-02"),
		Days:             days,
		AvailableMonths:  []string{},
		ChannelBreakdown: []ChannelPerformanceRow{},
		DailyTrend:       []DailyCommercePoint{},
		RecentOrders:     []RecentSalesLedgerRow{},
	}
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}
	out.AvailableMonths = m.availableMonths(ctx, sc.MerchantID, filterStores, storeUUIDs)

	// Counts of stores, connected marketplace accounts, and offline customers
	_ = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM commerce.seller_stores
		WHERE seller_id = $1 AND status = 'ACTIVE'
		  AND (NOT $2::bool OR id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs).Scan(&out.ActiveStoresCount)

	_ = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM commerce.channel_accounts
		WHERE merchant_id = $1 AND connection_status = 'CONNECTED'
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs).Scan(&out.ConnectedChannelsCount)

	_ = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM commerce.customers
		WHERE merchant_id = $1
		  AND (NOT $2::bool OR seller_store_id IS NULL OR seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs).Scan(&out.CustomersCount)

	// Pending Tempo receivables in commerce.offline_transactions
	_ = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int, COALESCE(SUM(net_amount), 0)::float8
		FROM commerce.offline_transactions
		WHERE merchant_id = $1 AND payment_status = 'TEMPO'
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs).Scan(&out.PendingTempoOrders, &out.PendingTempoAmount)
	out.PendingTempoAmount = math.Round(out.PendingTempoAmount)

	productIDs := sc.ProductIDs
	if productIDs == nil {
		productIDs = []string{}
	}

	// Channel & daily breakdown across all active orders in [fromWIB, toExclWIB).
	// With a product filter, order-level amounts count for the share of those
	// products in the order.
	rows, err := m.pool.Query(ctx, `
		WITH filtered AS (
			SELECT
				o.id,
				to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS dt,
				CASE
					WHEN sc.code = 'OFFLINE_POS' OR sc.category = 'POS'
					THEN COALESCE(ot.sub_channel, COALESCE(NULLIF(o.raw_payload->>'sub_channel', ''), 'WALK_IN'))
					ELSE sc.code
				END AS eff_code,
				sc.name AS ch_name,
				CASE WHEN sc.code = 'OFFLINE_POS' OR sc.category = 'POS' THEN 'POS' ELSE 'MARKETPLACE' END AS cat,
				COALESCE(o.buyer_paid_amount, 0)::float8 AS buyer_paid,
				COALESCE(mfd.commission_fee, 0)::float8 + COALESCE(mfd.service_fee, 0)::float8 + COALESCE(mfd.seller_transaction_fee, 0)::float8 AS fees,
				COALESCE(mfd.seller_discount, 0)::float8 AS ord_disc,
				COALESCE(mfd.refund_amount, 0)::float8 AS refund_amt
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id AND ot.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		),
		line_agg AS (
			SELECT
				oi.order_id,
				COALESCE(SUM(oi.quantity), 0)::int AS units,
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)), 0)::float8 AS gross_sales,
				COALESCE(SUM(COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_disc,
				COALESCE(SUM(oi.quantity * COALESCE(oi.deal_price, 0)), 0)::float8 AS deal_sales
			FROM commerce.order_items oi
			JOIN filtered f ON f.id = oi.order_id
			WHERE oi.merchant_id = $1
			  AND (cardinality($6::uuid[]) = 0 OR oi.product_id = ANY($6::uuid[]))
			GROUP BY oi.order_id
		),
		order_value AS (
			SELECT oi.order_id, SUM(oi.quantity * COALESCE(oi.deal_price, 0))::float8 AS deal_sales,
			       SUM(COALESCE(oi.seller_discount, 0))::float8 AS item_disc
			FROM commerce.order_items oi
			JOIN filtered f ON f.id = oi.order_id
			WHERE oi.merchant_id = $1
			GROUP BY oi.order_id
		)
		SELECT
			f.dt,
			f.eff_code,
			f.ch_name,
			f.cat,
			COUNT(*)::int AS ord_cnt,
			COALESCE(SUM(la.units), 0)::int AS unit_cnt,
			COALESCE(SUM(CASE WHEN COALESCE(la.gross_sales, 0) > 0 THEN la.gross_sales ELSE f.buyer_paid * s.share END), 0)::float8 AS gross_sum,
			COALESCE(SUM(COALESCE(la.item_disc, 0) + GREATEST(0, f.ord_disc - COALESCE(ov.item_disc, 0)) * s.share), 0)::float8 AS disc_sum,
			COALESCE(SUM(f.refund_amt * s.share), 0)::float8 AS ref_sum,
			COALESCE(SUM(f.buyer_paid * s.share), 0)::float8 AS bp_sum,
			COALESCE(SUM(f.fees * s.share), 0)::float8 AS fee_sum
		FROM filtered f
		LEFT JOIN line_agg la ON la.order_id = f.id
		LEFT JOIN order_value ov ON ov.order_id = f.id
		CROSS JOIN LATERAL (
			SELECT CASE WHEN cardinality($6::uuid[]) = 0 THEN 1
			            ELSE COALESCE(LEAST(1, la.deal_sales / NULLIF(ov.deal_sales, 0)), 0) END::float8 AS share
		) s
		WHERE cardinality($6::uuid[]) = 0 OR la.order_id IS NOT NULL
		GROUP BY f.dt, f.eff_code, f.ch_name, f.cat`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, productIDs)
	if err != nil {
		return out, fmt.Errorf("query commerce overview: %w", err)
	}

	chMap := map[string]*ChannelPerformanceRow{}
	dailyMap := map[string]*DailyCommercePoint{}

	for rows.Next() {
		var (
			dt, code, chName, cat        string
			ordCnt, unitCnt              int
			gross, disc, ref, bp, feeSum float64
		)
		if err := rows.Scan(&dt, &code, &chName, &cat, &ordCnt, &unitCnt, &gross, &disc, &ref, &bp, &feeSum); err != nil {
			rows.Close()
			return out, err
		}
		net := math.Max(0, gross-disc-ref)
		if net == 0 && bp > 0 {
			net = bp
		}

		out.TotalOrders += ordCnt
		out.TotalUnits += unitCnt
		out.GrossSales += gross
		out.NetSales += net
		if cat == "POS" {
			out.OfflineOrders += ordCnt
			out.OfflineUnits += unitCnt
			out.OfflineNetSales += net
		} else {
			out.MarketplaceOrders += ordCnt
			out.MarketplaceUnits += unitCnt
			out.MarketplaceNetSales += net
		}

		ch, ok := chMap[code]
		if !ok {
			ch = &ChannelPerformanceRow{
				ChannelCode:  code,
				ChannelLabel: subChannelLabel(code, chName),
				Category:     cat,
			}
			chMap[code] = ch
		}
		ch.Orders += ordCnt
		ch.Units += unitCnt
		ch.NetSales += net
		ch.ChannelFees += feeSum

		dp, ok := dailyMap[dt]
		if !ok {
			dp = &DailyCommercePoint{Date: dt}
			dailyMap[dt] = dp
		}
		dp.TotalOrders += ordCnt
		if cat == "POS" {
			dp.OfflineSales += net
		} else {
			dp.MarketplaceSales += net
		}
	}
	rows.Close()

	out.GrossSales = math.Round(out.GrossSales)
	out.NetSales = math.Round(out.NetSales)
	out.MarketplaceNetSales = math.Round(out.MarketplaceNetSales)
	out.OfflineNetSales = math.Round(out.OfflineNetSales)
	if out.TotalOrders > 0 {
		out.AvgOrderValue = math.Round(out.NetSales / float64(out.TotalOrders))
	}

	for _, ch := range chMap {
		ch.NetSales = math.Round(ch.NetSales)
		ch.ChannelFees = math.Round(ch.ChannelFees)
		if out.NetSales > 0 {
			ch.SharePct = math.Round((ch.NetSales/out.NetSales)*10000) / 100
		}
		out.ChannelBreakdown = append(out.ChannelBreakdown, *ch)
	}
	// Sort channel breakdown descending by NetSales
	for i := 0; i < len(out.ChannelBreakdown); i++ {
		for j := i + 1; j < len(out.ChannelBreakdown); j++ {
			if out.ChannelBreakdown[j].NetSales > out.ChannelBreakdown[i].NetSales {
				out.ChannelBreakdown[i], out.ChannelBreakdown[j] = out.ChannelBreakdown[j], out.ChannelBreakdown[i]
			}
		}
	}

	for cur := fromDate; !cur.After(toDate); cur = cur.AddDate(0, 0, 1) {
		ds := cur.Format("2006-01-02")
		if dp, ok := dailyMap[ds]; ok {
			dp.MarketplaceSales = math.Round(dp.MarketplaceSales)
			dp.OfflineSales = math.Round(dp.OfflineSales)
			out.DailyTrend = append(out.DailyTrend, *dp)
		} else {
			out.DailyTrend = append(out.DailyTrend, DailyCommercePoint{Date: ds})
		}
	}

	// Recent 12 orders from commerce.unified_sales_ledger
	recRows, err := m.pool.Query(ctx, `
		SELECT
			order_id::text,
			external_order_sn,
			to_char(order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
			COALESCE(store_code, 'UNASSIGNED'),
			COALESCE(store_name, 'Unassigned Store'),
			sub_channel,
			channel_name,
			channel_category,
			customer_name,
			payment_method,
			order_status,
			settlement_status,
			COALESCE(buyer_paid_amount, 0)::float8
		FROM commerce.unified_sales_ledger
		WHERE merchant_id = $1
		  AND order_status <> 'CANCELLED'
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))
		ORDER BY order_date DESC
		LIMIT 12`, sc.MerchantID, filterStores, storeUUIDs)
	if err == nil {
		defer recRows.Close()
		for recRows.Next() {
			var r RecentSalesLedgerRow
			var chName string
			if recRows.Scan(
				&r.OrderID, &r.ExternalOrderSN, &r.OrderDate,
				&r.StoreCode, &r.StoreName,
				&r.ChannelCode, &chName, &r.ChannelCategory,
				&r.CustomerName, &r.PaymentMethod,
				&r.OrderStatus, &r.SettlementStatus, &r.BuyerPaidAmount,
			) == nil {
				r.ChannelLabel = subChannelLabel(r.ChannelCode, chName)
				out.RecentOrders = append(out.RecentOrders, r)
			}
		}
	}

	return out, nil
}

// ============================================================================
// 2. Mini POS Catalog, Registers, Stores, Warehouses & Customers
// ============================================================================

func (m *Module) ListPosCatalog(ctx context.Context, sc Scope, warehouseID, search string) (PosCatalogResponse, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	out := PosCatalogResponse{
		Stores:     []StoreOption{},
		Warehouses: []WarehouseOption{},
		Registers:  []PosRegisterView{},
		Customers:  []CustomerOption{},
		Items:      []CatalogVariant{},
	}
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}

	stRows, err := m.pool.Query(ctx, `
		SELECT id::text, store_code, store_name, COALESCE(default_warehouse_id::text, '')
		FROM commerce.seller_stores
		WHERE seller_id = $1 AND status = 'ACTIVE'
		  AND (NOT $2::bool OR id = ANY($3::uuid[]))
		ORDER BY store_name ASC`, sc.MerchantID, filterStores, storeUUIDs)
	if err != nil {
		return out, fmt.Errorf("list commerce stores: %w", err)
	}
	for stRows.Next() {
		var st StoreOption
		if err := stRows.Scan(&st.ID, &st.StoreCode, &st.StoreName, &st.DefaultWarehouseID); err != nil {
			stRows.Close()
			return out, err
		}
		out.Stores = append(out.Stores, st)
	}
	stRows.Close()

	whs, err := m.activeWarehouses(ctx, sc.MerchantID)
	if err != nil {
		return out, fmt.Errorf("list commerce warehouses: %w", err)
	}
	for _, w := range whs {
		out.Warehouses = append(out.Warehouses, WarehouseOption{ID: w.ID, Code: w.Code, Name: w.Name})
	}

	// Auto-seed default POS register in commerce.pos_registers if merchant has none yet
	if len(out.Stores) > 0 {
		defStoreID := out.Stores[0].ID
		defWhID := out.Stores[0].DefaultWarehouseID
		if defWhID == "" && len(out.Warehouses) > 0 {
			defWhID = out.Warehouses[0].ID
		}
		_, _ = m.pool.Exec(ctx, `
			INSERT INTO commerce.pos_registers (
				merchant_id, seller_store_id, warehouse_id, register_code, register_name,
				sub_channel, default_payment_method, default_mdr_pct, auto_deduct_stock
			) VALUES (
				$1::uuid, NULLIF($2,'')::uuid, NULLIF($3,'')::uuid, 'POS-01', 'Kasir Utama (Mini POS)',
				'WALK_IN', 'CASH', 0, true
			) ON CONFLICT (merchant_id, register_code) DO NOTHING`,
			sc.MerchantID, defStoreID, defWhID)
	}

	regRows, err := m.pool.Query(ctx, `
		SELECT
			id::text, register_code, register_name,
			COALESCE(seller_store_id::text, ''), COALESCE(warehouse_id::text, ''),
			sub_channel, default_payment_method, default_mdr_pct::float8, auto_deduct_stock
		FROM commerce.pos_registers
		WHERE merchant_id = $1 AND is_active = true
		  AND (NOT $2::bool OR seller_store_id IS NULL OR seller_store_id = ANY($3::uuid[]))
		ORDER BY register_code ASC`, sc.MerchantID, filterStores, storeUUIDs)
	if err == nil {
		for regRows.Next() {
			var rg PosRegisterView
			if regRows.Scan(&rg.ID, &rg.RegisterCode, &rg.RegisterName, &rg.SellerStoreID, &rg.WarehouseID,
				&rg.SubChannel, &rg.DefaultPaymentMethod, &rg.DefaultMDRPct, &rg.AutoDeductStock) == nil {
				out.Registers = append(out.Registers, rg)
			}
		}
		regRows.Close()
	}

	custRows, err := m.pool.Query(ctx, `
		SELECT id::text, customer_code, name, phone, city, segment, total_orders, total_spent::float8
		FROM commerce.customers
		WHERE merchant_id = $1
		  AND (NOT $2::bool OR seller_store_id IS NULL OR seller_store_id = ANY($3::uuid[]))
		ORDER BY last_order_at DESC NULLS LAST, name ASC
		LIMIT 50`, sc.MerchantID, filterStores, storeUUIDs)
	if err == nil {
		for custRows.Next() {
			var c CustomerOption
			if custRows.Scan(&c.ID, &c.Code, &c.Name, &c.Phone, &c.City, &c.Segment, &c.TotalOrders, &c.TotalSpent) == nil {
				out.Customers = append(out.Customers, c)
			}
		}
		custRows.Close()
	}

	whFilter := strings.TrimSpace(warehouseID)
	if whFilter != "" {
		var resolvedWH string
		_ = m.pool.QueryRow(ctx, `
			SELECT id::text FROM inventory.warehouses
			WHERE merchant_id = $1 AND (id::text = $2 OR UPPER(code) = UPPER($2))
			LIMIT 1`, sc.MerchantID, whFilter).Scan(&resolvedWH)
		whFilter = resolvedWH
	}

	q := "%"
	if s := strings.TrimSpace(search); s != "" {
		q = "%" + s + "%"
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			pv.id::text,
			pv.product_id::text,
			pv.sku,
			COALESCE(p.name, pv.sku) AS prod_name,
			COALESCE(NULLIF(pv.variant_name, ''), pv.attributes->>'variation', 'Default') AS var_name,
			COALESCE(p.category, 'General') AS cat_name,
			COALESCE(
				NULLIF(pv.selling_price, 0),
				NULLIF((CASE WHEN COALESCE(pv.attributes->>'selling_price', '') ~ '^[0-9]+(\.[0-9]+)?$' THEN (pv.attributes->>'selling_price')::numeric ELSE 0 END), 0),
				recent_deal.deal_price,
				0
			)::float8 AS sell_price,
			COALESCE(NULLIF(pv.cost_price, 0), pc.cogs, 0)::float8 AS cost_price,
			COALESCE(bal.on_hand_qty, 0)::int AS on_hand_qty,
			COALESCE(bal.avail_qty, 0)::int AS avail_qty,
			COALESCE(
				NULLIF(pv.image_url, ''),
				NULLIF(p.image_url, ''),
				NULLIF(img.image_url, ''),
				NULLIF(cp.image_url, ''),
				''
			) AS image_url
		FROM inventory.product_variants pv
		JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		LEFT JOIN LATERAL (
			SELECT pi.image_url
			FROM inventory.product_images pi
			WHERE pi.merchant_id = pv.merchant_id
			  AND pi.product_id = pv.product_id
			  AND COALESCE(pi.image_url, '') <> ''
			ORDER BY pi.is_primary DESC, pi.sort_order ASC
			LIMIT 1
		) img ON true
		LEFT JOIN LATERAL (
			SELECT cp_row.image_url
			FROM inventory.channel_products cp_row
			WHERE cp_row.merchant_id = pv.merchant_id
			  AND cp_row.master_product_id = pv.product_id
			  AND COALESCE(cp_row.image_url, '') <> ''
			LIMIT 1
		) cp ON true
		LEFT JOIN LATERAL (
			SELECT
				SUM(b.on_hand)::int AS on_hand_qty,
				SUM(GREATEST(0, b.on_hand - b.damaged - COALESCE(b.quarantined, 0) - COALESCE(b.locked, 0) - b.reserved))::int AS avail_qty
			FROM inventory.inventory_balances b
			WHERE b.merchant_id = pv.merchant_id
			  AND b.variant_id = pv.id
			  AND b.seller_store_id IS NULL
			  AND ($2 = '' OR b.warehouse_id = $2::uuid)
		) bal ON true
		LEFT JOIN LATERAL (
			SELECT oi.deal_price::float8 AS deal_price
			FROM commerce.order_items oi
			WHERE oi.merchant_id = pv.merchant_id
			  AND (oi.variant_id = pv.id OR oi.internal_sku = pv.sku)
			  AND oi.deal_price > 0
			ORDER BY oi.created_at DESC
			LIMIT 1
		) recent_deal ON true
		LEFT JOIN LATERAL (
			SELECT pc_row.cogs::float8 AS cogs
			FROM insight.product_cost pc_row
			WHERE pc_row.merchant_id = pv.merchant_id
			  AND (pc_row.variant_id = pv.id OR pc_row.variation_sku = pv.sku)
			LIMIT 1
		) pc ON true
		WHERE pv.merchant_id = $1
		  AND pv.status <> 'ARCHIVED'
		  AND p.status <> 'ARCHIVED'
		  AND ($3 = '%' OR pv.sku ILIKE $3 OR p.name ILIKE $3 OR COALESCE(pv.variant_name, '') ILIKE $3)
		ORDER BY COALESCE(bal.avail_qty, 0) DESC, p.name ASC, pv.sku ASC
		LIMIT 250`, sc.MerchantID, whFilter, q)
	if err != nil {
		return out, fmt.Errorf("list commerce catalog variants: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var it CatalogVariant
		if err := rows.Scan(
			&it.VariantID, &it.ProductID, &it.SKU, &it.ProductName, &it.VariantName,
			&it.Category, &it.SellingPrice, &it.CostPrice, &it.OnHandQty, &it.AvailableQty,
			&it.ImageURL,
		); err != nil {
			return out, err
		}
		out.Items = append(out.Items, it)
	}
	return out, rows.Err()
}

// ============================================================================
// 3. Offline Orders & Mini POS Transactions (schema commerce)
// ============================================================================

func normalizeSubChannel(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "WA") || strings.Contains(s, "WHATSAPP") || strings.Contains(s, "CHAT"):
		return "WHATSAPP"
	case strings.Contains(s, "B2B") || strings.Contains(s, "GROSIR") || strings.Contains(s, "RESELLER") || strings.Contains(s, "DISTRIBUTOR"):
		return "B2B"
	case strings.Contains(s, "EVENT") || strings.Contains(s, "BAZAAR") || strings.Contains(s, "PAMERAN") || strings.Contains(s, "POPUP"):
		return "EVENT"
	default:
		return "WALK_IN"
	}
}

func normalizePaymentMethod(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "QRIS") || strings.Contains(s, "GOPAY") || strings.Contains(s, "OVO") || strings.Contains(s, "EWALLET"):
		return "QRIS"
	case strings.Contains(s, "TRANSFER") || strings.Contains(s, "BANK") || strings.Contains(s, "BCA") || strings.Contains(s, "MANDIRI") || strings.Contains(s, "VA"):
		return "TRANSFER"
	case strings.Contains(s, "EDC") || strings.Contains(s, "DEBIT") || strings.Contains(s, "KREDIT") || strings.Contains(s, "CARD"):
		return "EDC"
	case strings.Contains(s, "TEMPO") || strings.Contains(s, "TERMIN") || strings.Contains(s, "INVOICE") || strings.Contains(s, "PIUTANG"):
		return "TEMPO"
	default:
		return "CASH"
	}
}

func normalizePaymentStatus(rawStatus, method string) string {
	s := strings.ToUpper(strings.TrimSpace(rawStatus))
	switch {
	case s == "TEMPO" || s == "PENDING" || s == "UNPAID" || s == "BELUM_LUNAS" || s == "BELUM LUNAS" || s == "PIUTANG":
		return "TEMPO"
	case s == "PAID" || s == "LUNAS" || s == "CONFIRMED":
		return "PAID"
	default:
		if method == "TEMPO" {
			return "TEMPO"
		}
		return "PAID"
	}
}

func parseOrderTimeWIB(raw string) time.Time {
	wib := time.FixedZone("WIB", 7*3600)
	now := time.Now().In(wib)
	s := strings.TrimSpace(raw)
	if s == "" {
		return now
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if t, err := time.ParseInLocation(layout, s, wib); err == nil {
			return t
		}
	}
	if d, err := time.ParseInLocation("2006-01-02", s, wib); err == nil {
		if d.Year() == now.Year() && d.Month() == now.Month() && d.Day() == now.Day() {
			return now
		}
		return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, wib)
	}
	return now
}

func generateInvoiceNo(subCh string, ordTime time.Time) string {
	prefix := "POS"
	switch subCh {
	case "WHATSAPP":
		prefix = "WA"
	case "B2B":
		prefix = "B2B"
	case "EVENT":
		prefix = "EVT"
	}
	var b [2]byte
	_, _ = rand.Read(b[:])
	suffix := strings.ToUpper(hex.EncodeToString(b[:]))
	return fmt.Sprintf("%s-%s-%s%02d", prefix, ordTime.Format("20060102"), suffix, ordTime.Second()%100)
}

func truncStr(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func containsUUID(list []string, target string) bool {
	for _, x := range list {
		if strings.EqualFold(x, target) {
			return true
		}
	}
	return false
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func ensureOfflineSalesChannelTx(ctx context.Context, tx pgx.Tx) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM commerce.sales_channels WHERE code = 'OFFLINE_POS' LIMIT 1`).Scan(&id)
	if err == nil && id != "" {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) && err != nil {
		return "", err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO commerce.sales_channels (id, code, name, category, rate_limit_per_min)
		VALUES ($1::uuid, 'OFFLINE_POS', 'Offline POS', 'POS', 1200)
		ON CONFLICT (code) DO UPDATE SET status = 'ACTIVE'
		RETURNING id::text`, offlineSalesChannelSeedID).Scan(&id); err != nil {
		return "", fmt.Errorf("ensure OFFLINE_POS channel: %w", err)
	}
	return id, nil
}

func (m *Module) ListOfflineOrders(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, subChannel, paymentStatus, search string,
) (OfflineOrdersPage, error) {
	_, _, fromWIB, toExclWIB, _ := parsePeriodWIB(fromStr, toStr)
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)

	out := OfflineOrdersPage{
		Items:           []OfflineOrderView{},
		AvailableMonths: []string{},
	}
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}
	out.AvailableMonths = m.availableMonths(ctx, sc.MerchantID, filterStores, storeUUIDs)

	q := "%%"
	if s := strings.TrimSpace(search); s != "" {
		q = "%" + s + "%"
	}
	subFilter := strings.ToUpper(strings.TrimSpace(subChannel))
	if subFilter == "ALL" {
		subFilter = ""
	}
	payFilter := strings.ToUpper(strings.TrimSpace(paymentStatus))
	if payFilter == "ALL" {
		payFilter = ""
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			o.id::text,
			o.external_order_sn,
			to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
			COALESCE(o.seller_store_id::text, ''),
			COALESCE(ss.store_code, 'UNASSIGNED'),
			COALESCE(ss.store_name, 'Unassigned Store'),
			COALESCE(o.warehouse_id::text, ''),
			COALESCE(w.code, 'WH-UTAMA'),
			o.order_status,
			COALESCE(ot.sub_channel, ''),
			COALESCE(ot.payment_method, o.payment_method, 'CASH'),
			COALESCE(ot.payment_status, ''),
			COALESCE(to_char(ot.due_date, 'YYYY-MM-DD'), ''),
			COALESCE(ot.reference_no, ''),
			COALESCE(ot.notes, ''),
			COALESCE(ot.deduct_stock, true),
			COALESCE(ot.cashier_email, ''),
			COALESCE(ot.city, o.shipping_city, ''),
			COALESCE(ot.customer_name, o.buyer_username, o.customer_masked, ''),
			COALESCE(ot.customer_phone, ''),
			COALESCE(o.buyer_paid_amount, 0)::float8,
			COALESCE(mfd.seller_discount, COALESCE(ot.discount_amount, 0))::float8,
			COALESCE(mfd.seller_transaction_fee, COALESCE(ot.payment_fee, 0))::float8,
			COALESCE(mfd.shipping_fee, COALESCE(ot.seller_shipping_cost, 0))::float8,
			COALESCE(mfd.shipping_rebate, COALESCE(ot.buyer_shipping_fee, 0))::float8,
			mfd.escrow_amount::float8,
			COALESCE(mfd.verification_status, 'ESTIMATED'),
			COALESCE(o.raw_payload, '{}'::jsonb)
		FROM commerce.orders o
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id AND ot.merchant_id = o.merchant_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		LEFT JOIN inventory.warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
		LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1
		  AND (sc.code = 'OFFLINE_POS' OR sc.category = 'POS' OR ot.id IS NOT NULL)
		  AND o.order_date >= $2 AND o.order_date < $3
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '%%' OR o.external_order_sn ILIKE $6 OR COALESCE(ot.customer_name, o.buyer_username, '') ILIKE $6 OR COALESCE(ot.customer_phone, '') ILIKE $6)
		ORDER BY o.order_date DESC, o.created_at DESC
		LIMIT 500`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, q)
	if err != nil {
		return out, fmt.Errorf("list commerce offline orders: %w", err)
	}

	type rawOrd struct {
		view      OfflineOrderView
		verStatus string
		escrow    *float64
	}
	rawList := make([]rawOrd, 0, 32)
	orderIDs := make([]string, 0, 32)

	for rows.Next() {
		var (
			v         OfflineOrderView
			verStatus string
			escrow    *float64
			rawBytes  []byte
			shipFee   float64
			shipReb   float64
			otSubCh   string
			otPayStat string
		)
		if err := rows.Scan(
			&v.ID, &v.InvoiceNo, &v.OrderDate,
			&v.SellerStoreID, &v.StoreCode, &v.StoreName,
			&v.WarehouseID, &v.WarehouseCode,
			&v.OrderStatus, &otSubCh, &v.PaymentMethod, &otPayStat,
			&v.DueDate, &v.ReferenceNo, &v.Notes, &v.DeductStock, &v.CashierEmail,
			&v.City, &v.CustomerName, &v.CustomerPhone,
			&v.BuyerPaidAmount, &v.SellerDiscount, &v.PaymentFee,
			&shipFee, &shipReb, &escrow, &verStatus, &rawBytes,
		); err != nil {
			rows.Close()
			return out, err
		}
		payload := map[string]any{}
		_ = json.Unmarshal(rawBytes, &payload)

		if otSubCh != "" {
			v.SubChannel = otSubCh
		} else {
			v.SubChannel = normalizeSubChannel(asString(payload["sub_channel"]))
		}
		if v.CustomerName == "" {
			v.CustomerName = asString(payload["customer_name"])
		}
		if v.CustomerPhone == "" {
			v.CustomerPhone = asString(payload["customer_phone"])
		}
		if v.DueDate == "" {
			v.DueDate = asString(payload["due_date"])
		}
		if v.ReferenceNo == "" {
			v.ReferenceNo = asString(payload["reference_no"])
		}
		if v.Notes == "" {
			v.Notes = asString(payload["notes"])
		}
		v.BuyerShippingFee = shipReb
		v.SellerShipCost = shipFee

		switch {
		case v.OrderStatus == "CANCELLED" || otPayStat == "VOID":
			v.PaymentStatus = "VOID"
		case otPayStat == "PAID" || verStatus == "CONFIRMED":
			v.PaymentStatus = "PAID"
		default:
			v.PaymentStatus = "TEMPO"
		}

		if subFilter != "" && v.SubChannel != subFilter {
			continue
		}
		if payFilter != "" && v.PaymentStatus != payFilter {
			continue
		}

		v.Items = []OfflineOrderItemView{}
		rawList = append(rawList, rawOrd{view: v, verStatus: verStatus, escrow: escrow})
		orderIDs = append(orderIDs, v.ID)
	}
	rows.Close()

	if len(orderIDs) == 0 {
		return out, nil
	}

	itemRows, err := m.pool.Query(ctx, `
		SELECT
			oi.id::text,
			oi.order_id::text,
			COALESCE(oi.variant_id::text, ''),
			COALESCE(oi.internal_sku, oi.external_sku, 'CUSTOM'),
			oi.product_name,
			COALESCE(oi.variation_name, ''),
			oi.quantity,
			COALESCE(oi.original_price, 0)::float8,
			COALESCE(oi.deal_price, 0)::float8,
			COALESCE(oi.seller_discount, 0)::float8,
			COALESCE(pv.cost_price, 0)::float8
		FROM commerce.order_items oi
		LEFT JOIN LATERAL (
			SELECT v.cost_price
			FROM inventory.product_variants v
			WHERE v.merchant_id = $1
			  AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
			LIMIT 1
		) pv ON true
		WHERE oi.merchant_id = $1
		  AND oi.order_id::text = ANY($2::text[])
		ORDER BY oi.created_at ASC`, sc.MerchantID, orderIDs)
	if err != nil {
		return out, fmt.Errorf("list commerce offline items: %w", err)
	}
	defer itemRows.Close()

	itemsByOrder := make(map[string][]OfflineOrderItemView, len(orderIDs))
	for itemRows.Next() {
		var (
			it      OfflineOrderItemView
			orderID string
		)
		if err := itemRows.Scan(
			&it.ID, &orderID, &it.VariantID, &it.SKU, &it.ProductName, &it.VariationName,
			&it.Quantity, &it.OriginalPrice, &it.DealPrice, &it.SellerDiscount, &it.CostPrice,
		); err != nil {
			return out, err
		}
		it.LineNet = math.Max(0, float64(it.Quantity)*it.OriginalPrice-it.SellerDiscount)
		itemsByOrder[orderID] = append(itemsByOrder[orderID], it)
	}

	for _, ro := range rawList {
		v := ro.view
		v.Items = itemsByOrder[v.ID]
		if v.Items == nil {
			v.Items = []OfflineOrderItemView{}
		}
		var units int
		var grossItems, itemDiscs, cogs float64
		for _, it := range v.Items {
			units += it.Quantity
			grossItems += float64(it.Quantity) * it.OriginalPrice
			itemDiscs += it.SellerDiscount
			cogs += float64(it.Quantity) * it.CostPrice
		}
		if grossItems == 0 {
			grossItems = v.BuyerPaidAmount + v.SellerDiscount
		}
		totalDisc := math.Max(v.SellerDiscount, itemDiscs)
		v.TotalUnits = units
		v.GrossAmount = math.Round(grossItems)
		v.SellerDiscount = math.Round(totalDisc)
		v.COGS = math.Round(cogs)

		shipNet := math.Max(0, v.SellerShipCost-v.BuyerShippingFee)
		expectedNet := math.Max(0, v.BuyerPaidAmount-v.PaymentFee-shipNet)
		if ro.verStatus == "CONFIRMED" && ro.escrow != nil {
			v.NetReceived = math.Round(*ro.escrow)
		} else {
			v.NetReceived = math.Round(expectedNet)
		}
		netSales := math.Max(0, grossItems-totalDisc)
		v.GrossProfit = math.Round(netSales - cogs - v.PaymentFee - shipNet)

		if v.OrderStatus != "CANCELLED" && v.PaymentStatus != "VOID" {
			out.TotalOrders++
			out.TotalUnits += units
			out.NetSales += netSales
			out.PaymentFees += v.PaymentFee + shipNet
			out.TotalCOGS += cogs
			out.GrossProfit += v.GrossProfit
			if v.PaymentStatus == "PAID" {
				out.ConfirmedCash += v.NetReceived
			} else {
				out.PendingReceivable += v.NetReceived
			}
		}
		out.Items = append(out.Items, v)
	}

	out.NetSales = math.Round(out.NetSales)
	out.ConfirmedCash = math.Round(out.ConfirmedCash)
	out.PendingReceivable = math.Round(out.PendingReceivable)
	out.PaymentFees = math.Round(out.PaymentFees)
	out.TotalCOGS = math.Round(out.TotalCOGS)
	out.GrossProfit = math.Round(out.GrossProfit)
	return out, nil
}

func (m *Module) CreateOfflineOrder(
	ctx context.Context,
	sc Scope,
	actorUserID, actorEmail string,
	in CreateOfflineOrderInput,
) (OfflineOrderView, error) {
	if len(in.Items) == 0 {
		return OfflineOrderView{}, fmt.Errorf("%w: minimal 1 item produk wajib dipilih", ErrInvalidInput)
	}

	resolvedStoreID, err := m.resolveAllowedStore(ctx, sc, in.SellerStoreID)
	if err != nil {
		return OfflineOrderView{}, err
	}

	deductStock := true
	if in.DeductStock != nil {
		deductStock = *in.DeductStock
	}

	subCh := normalizeSubChannel(in.SubChannel)
	ordTime := parseOrderTimeWIB(in.OrderDate)
	invoiceNo := strings.TrimSpace(in.InvoiceNo)
	if invoiceNo == "" {
		invoiceNo = generateInvoiceNo(subCh, ordTime)
	}
	payMethod := normalizePaymentMethod(in.PaymentMethod)
	payStatus := normalizePaymentStatus(in.PaymentStatus, payMethod)

	var dueDatePtr *string
	if d := strings.TrimSpace(in.DueDate); d != "" {
		if _, dErr := time.Parse("2006-01-02", d); dErr == nil {
			dueDatePtr = &d
		}
	}

	var createdOrderID string

	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		channelID, err := ensureOfflineSalesChannelTx(ctx, tx)
		if err != nil {
			return err
		}

		whID, err := resolveWarehouseTx(ctx, tx, sc.MerchantID, resolvedStoreID, in.WarehouseID)
		if err != nil {
			return err
		}

		var baseline time.Time
		_ = tx.QueryRow(ctx, `
			WITH ins AS (
				INSERT INTO commerce.order_stock_deduction_state (merchant_id) VALUES ($1)
				ON CONFLICT (merchant_id) DO NOTHING
				RETURNING enabled_since
			)
			SELECT enabled_since FROM ins
			UNION ALL
			SELECT enabled_since FROM commerce.order_stock_deduction_state WHERE merchant_id = $1
			LIMIT 1`, sc.MerchantID).Scan(&baseline)

		type resolvedLine struct {
			prodID    *string
			varID     *string
			sku       string
			prodName  string
			varName   string
			qty       int
			origPrice float64
			dealPrice float64
			lineDisc  float64
		}

		lines := make([]resolvedLine, 0, len(in.Items))
		var grossItems, sumLineDisc float64

		for idx, rawIt := range in.Items {
			if rawIt.Quantity <= 0 {
				return fmt.Errorf("%w: qty item #%d harus lebih dari 0", ErrInvalidInput, idx+1)
			}
			if rawIt.UnitPrice < 0 || rawIt.LineDiscount < 0 {
				return fmt.Errorf("%w: harga atau diskon item #%d tidak boleh negatif", ErrInvalidInput, idx+1)
			}

			var (
				pID, vID, sku, pName, vName string
				catSellPrice                float64
				prodPtr, varPtr             *string
			)
			lookupVar := strings.TrimSpace(rawIt.VariantID)
			lookupSKU := strings.TrimSpace(rawIt.SKU)
			if lookupVar != "" || lookupSKU != "" {
				qErr := tx.QueryRow(ctx, `
					SELECT
						pv.product_id::text,
						pv.id::text,
						pv.sku,
						COALESCE(p.name, pv.sku),
						COALESCE(NULLIF(pv.variant_name, ''), pv.attributes->>'variation', ''),
						COALESCE(NULLIF(pv.selling_price, 0), 0)::float8
					FROM inventory.product_variants pv
					JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
					WHERE pv.merchant_id = $1
					  AND (($2 <> '' AND pv.id::text = $2) OR ($3 <> '' AND UPPER(pv.sku) = UPPER($3)))
					LIMIT 1`, sc.MerchantID, lookupVar, lookupSKU).
					Scan(&pID, &vID, &sku, &pName, &vName, &catSellPrice)
				if qErr == nil {
					pCopy, vCopy := pID, vID
					prodPtr, varPtr = &pCopy, &vCopy
				}
			}

			if sku == "" {
				sku = lookupSKU
				if sku == "" {
					sku = fmt.Sprintf("POS-ITEM-%02d", idx+1)
				}
			}
			if strings.TrimSpace(rawIt.ProductName) != "" {
				pName = strings.TrimSpace(rawIt.ProductName)
			}
			if pName == "" {
				pName = sku
			}
			if strings.TrimSpace(rawIt.VariationName) != "" {
				vName = strings.TrimSpace(rawIt.VariationName)
			}

			origPrice := rawIt.UnitPrice
			if origPrice == 0 && catSellPrice > 0 {
				origPrice = catSellPrice
			}
			maxLineGross := origPrice * float64(rawIt.Quantity)
			lineDisc := math.Min(maxLineGross, math.Max(0, rawIt.LineDiscount))
			dealPrice := origPrice
			if rawIt.Quantity > 0 && lineDisc > 0 {
				dealPrice = math.Max(0, origPrice-lineDisc/float64(rawIt.Quantity))
			}

			grossItems += maxLineGross
			sumLineDisc += lineDisc
			lines = append(lines, resolvedLine{
				prodID:    prodPtr,
				varID:     varPtr,
				sku:       sku,
				prodName:  pName,
				varName:   vName,
				qty:       rawIt.Quantity,
				origPrice: origPrice,
				dealPrice: dealPrice,
				lineDisc:  lineDisc,
			})
		}

		extraOrderDisc := math.Max(0, in.OrderDiscount)
		totalSellerDisc := math.Min(grossItems, sumLineDisc+extraOrderDisc)
		if extraOrderDisc > 0 && grossItems-sumLineDisc > 0 {
			rem := grossItems - sumLineDisc
			for i := range lines {
				lineNet := float64(lines[i].qty)*lines[i].origPrice - lines[i].lineDisc
				share := extraOrderDisc * (lineNet / rem)
				lines[i].lineDisc = math.Min(float64(lines[i].qty)*lines[i].origPrice, lines[i].lineDisc+share)
				lines[i].dealPrice = math.Max(0, lines[i].origPrice-lines[i].lineDisc/float64(lines[i].qty))
			}
		}

		buyerShip := math.Max(0, in.BuyerShippingFee)
		sellerShip := math.Max(0, in.SellerShipCost)
		payFee := math.Max(0, in.PaymentFee)
		buyerPaid := math.Max(0, math.Round(grossItems-totalSellerDisc+buyerShip))
		shipNet := math.Max(0, sellerShip-buyerShip)
		netPayout := math.Max(0, math.Round(buyerPaid-payFee-shipNet))

		orderStatus := "COMPLETED"
		extStatus := "OFFLINE_PAID"
		verStatus := "CONFIRMED"
		var escrowPtr *float64 = &netPayout
		var completedAt *time.Time = &ordTime
		var paidAt *time.Time = &ordTime
		if payStatus == "TEMPO" {
			orderStatus = "SHIPPED"
			extStatus = "OFFLINE_TEMPO"
			verStatus = "ESTIMATED"
			escrowPtr = nil
			completedAt = nil
			paidAt = nil
		}

		// Upsert customer in commerce.customers when customer name or phone is provided
		var customerID string
		custName := strings.TrimSpace(in.CustomerName)
		custPhone := strings.TrimSpace(in.CustomerPhone)
		if custName != "" || custPhone != "" {
			dispName := custName
			if dispName == "" {
				dispName = custPhone
			}
			seg := "RETAIL"
			if subCh == "B2B" {
				seg = "B2B"
			}
			customerID = upsertCustomerTx(ctx, tx, sc.MerchantID, resolvedStoreID, dispName, custPhone, strings.TrimSpace(in.City), seg, buyerPaid, ordTime)
		}

		createEpoch := time.Now().Unix()
		if !baseline.IsZero() && createEpoch <= baseline.Unix() {
			createEpoch = baseline.Unix() + 1
		}

		payloadMap := map[string]any{
			"source":               "PROVIO_COMMERCE",
			"sub_channel":          subCh,
			"payment_method":       payMethod,
			"payment_status":       payStatus,
			"customer_name":        custName,
			"customer_phone":       custPhone,
			"due_date":             strings.TrimSpace(in.DueDate),
			"reference_no":         strings.TrimSpace(in.ReferenceNo),
			"notes":                strings.TrimSpace(in.Notes),
			"created_by_email":     actorEmail,
			"skip_stock_deduction": strconv.FormatBool(!deductStock),
		}
		if deductStock {
			payloadMap["create_time"] = strconv.FormatInt(createEpoch, 10)
		}
		rawPayload, _ := json.Marshal(payloadMap)

		idemKey := "commerce_pos|" + strings.ToLower(invoiceNo)
		err = tx.QueryRow(ctx, `
			INSERT INTO commerce.orders (
				id, merchant_id, seller_store_id, sales_channel_id, channel_account_id, warehouse_id,
				external_order_sn, order_status, external_status, refund_status, currency,
				buyer_paid_amount, order_date, completed_at, status_updated_at,
				shipping_city, customer_masked, buyer_username, payment_method,
				actual_shipping_fee, raw_payload, idempotency_key
			) VALUES (
				public.uuid_generate_v7(), $1::uuid, NULLIF($2, '')::uuid, $3::uuid, NULL, NULLIF($4, '')::uuid,
				$5, $6, $7, 'NONE', 'IDR',
				$8, $9, $10, now(),
				NULLIF($11, ''), NULLIF($12, ''), NULLIF($12, ''), $13,
				$14, $15::jsonb, $16
			)
			RETURNING id::text`,
			sc.MerchantID, resolvedStoreID, channelID, whID,
			truncStr(invoiceNo, 118), orderStatus, extStatus,
			buyerPaid, ordTime, completedAt,
			truncStr(in.City, 110), truncStr(custName, 138), payMethod,
			sellerShip, string(rawPayload), idemKey,
		).Scan(&createdOrderID)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return fmt.Errorf("%w: nomor nota/invoice %q sudah terdaftar", ErrInvalidInput, invoiceNo)
			}
			return fmt.Errorf("insert commerce order: %w", err)
		}

		for _, ln := range lines {
			if _, err := tx.Exec(ctx, `
				INSERT INTO commerce.order_items (
					id, merchant_id, order_id, product_id, variant_id,
					external_sku, internal_sku, product_name, variation_name,
					quantity, original_price, deal_price, seller_discount
				) VALUES (
					public.uuid_generate_v7(), $1::uuid, $2::uuid, $3::uuid, $4::uuid,
					$5, $5, $6, NULLIF($7, ''),
					$8, $9, $10, $11
				)`,
				sc.MerchantID, createdOrderID, ln.prodID, ln.varID,
				truncStr(ln.sku, 95), truncStr(ln.prodName, 290), truncStr(ln.varName, 190),
				ln.qty, ln.origPrice, ln.dealPrice, ln.lineDisc,
			); err != nil {
				return fmt.Errorf("insert commerce order item: %w", err)
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO commerce.marketplace_fee_details (
				id, merchant_id, order_id, sales_channel_id, source_endpoint,
				commission_fee, service_fee, seller_transaction_fee, seller_discount,
				shipping_fee, shipping_rebate, other_charges, refund_amount,
				escrow_amount, actual_payout_amount, verification_status,
				buyer_paid_shipping_fee, synced_at
			) VALUES (
				public.uuid_generate_v7(), $1::uuid, $2::uuid, $3::uuid, 'commerce_pos',
				0, 0, $4, $5,
				$6, $7, 0, 0,
				$8, $8, $9,
				$7, now()
			)`,
			sc.MerchantID, createdOrderID, channelID,
			payFee, totalSellerDisc,
			sellerShip, buyerShip,
			escrowPtr, verStatus,
		); err != nil {
			return fmt.Errorf("insert commerce fee details: %w", err)
		}

		// Record in native `commerce.offline_transactions`
		regID := strings.TrimSpace(in.RegisterID)
		if _, err := tx.Exec(ctx, `
			INSERT INTO commerce.offline_transactions (
				order_id, merchant_id, seller_store_id, warehouse_id, register_id, customer_id,
				invoice_no, sub_channel, customer_name, customer_phone, city,
				payment_method, payment_status, due_date, reference_no,
				gross_amount, discount_amount, buyer_shipping_fee, seller_shipping_cost,
				payment_fee, net_amount, deduct_stock, notes,
				cashier_user_id, cashier_email, paid_at
			) VALUES (
				$1::uuid, $2::uuid, NULLIF($3,'')::uuid, NULLIF($4,'')::uuid, NULLIF($5,'')::uuid, NULLIF($6,'')::uuid,
				$7, $8, $9, $10, $11,
				$12, $13, $14::date, $15,
				$16, $17, $18, $19,
				$20, $21, $22, $23,
				NULLIF($24,'')::uuid, $25, $26
			)`,
			createdOrderID, sc.MerchantID, resolvedStoreID, whID, regID, customerID,
			truncStr(invoiceNo, 118), subCh, truncStr(custName, 158), truncStr(custPhone, 38), truncStr(in.City, 118),
			payMethod, payStatus, dueDatePtr, truncStr(in.ReferenceNo, 98),
			math.Round(grossItems), math.Round(totalSellerDisc), buyerShip, sellerShip,
			payFee, netPayout, deductStock, strings.TrimSpace(in.Notes),
			actorUserID, truncStr(actorEmail, 178), paidAt,
		); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return fmt.Errorf("%w: nomor nota/invoice %q sudah terdaftar di PROViO Commerce", ErrInvalidInput, invoiceNo)
			}
			return fmt.Errorf("insert commerce.offline_transactions: %w", err)
		}

		return m.recordAuditTx(ctx, tx, sc.MerchantID, actorUserID, "COMMERCE_OFFLINE_ORDER_CREATED", "offline_transaction", createdOrderID, map[string]any{
			"seller_store_id": resolvedStoreID,
			"invoice_no":      invoiceNo,
			"sub_channel":     subCh,
			"payment_method":  payMethod,
			"payment_status":  payStatus,
			"net_amount":      netPayout,
			"deduct_stock":    deductStock,
		})
	})
	if err != nil {
		return OfflineOrderView{}, err
	}

	ordDateStr := ordTime.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02")
	page, err := m.ListOfflineOrders(ctx, sc, ordDateStr, ordDateStr, "", "", invoiceNo)
	if err == nil {
		for _, it := range page.Items {
			if it.ID == createdOrderID {
				return it, nil
			}
		}
	}
	return OfflineOrderView{ID: createdOrderID, InvoiceNo: invoiceNo}, nil
}

func upsertCustomerTx(
	ctx context.Context,
	tx pgx.Tx,
	merchantID, storeID, name, phone, city, segment string,
	orderSpent float64,
	ordTime time.Time,
) string {
	var id string
	if phone != "" {
		_ = tx.QueryRow(ctx, `
			SELECT id::text FROM commerce.customers
			WHERE merchant_id = $1 AND phone = $2 LIMIT 1`, merchantID, phone).Scan(&id)
	}
	if id == "" && name != "" {
		_ = tx.QueryRow(ctx, `
			SELECT id::text FROM commerce.customers
			WHERE merchant_id = $1 AND LOWER(name) = LOWER($2) LIMIT 1`, merchantID, name).Scan(&id)
	}
	if id != "" {
		_, _ = tx.Exec(ctx, `
			UPDATE commerce.customers
			SET total_orders = total_orders + 1,
			    total_spent  = total_spent + $3,
			    last_order_at = GREATEST(COALESCE(last_order_at, $4), $4),
			    city = COALESCE(NULLIF($5, ''), city),
			    updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			id, merchantID, orderSpent, ordTime, truncStr(city, 118))
		return id
	}

	var b [3]byte
	_, _ = rand.Read(b[:])
	code := "CUST-" + strings.ToUpper(hex.EncodeToString(b[:]))
	_ = tx.QueryRow(ctx, `
		INSERT INTO commerce.customers (
			merchant_id, seller_store_id, customer_code, name, phone, city, segment,
			total_orders, total_spent, last_order_at
		) VALUES (
			$1::uuid, NULLIF($2,'')::uuid, $3, $4, $5, $6, $7,
			1, $8, $9
		) RETURNING id::text`,
		merchantID, storeID, code, truncStr(name, 158), truncStr(phone, 38), truncStr(city, 118), segment,
		orderSpent, ordTime,
	).Scan(&id)
	return id
}

func (m *Module) resolveAllowedStore(ctx context.Context, sc Scope, inputStore string) (string, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return "", fmt.Errorf("%w: akun Anda belum memiliki akses Store", ErrInvalidInput)
	}
	cand := strings.TrimSpace(inputStore)
	if cand == "" && sc.StoreID != "" {
		cand = sc.StoreID
	}
	if cand != "" {
		resolved := m.ResolveStoreUUID(ctx, sc.MerchantID, cand)
		if resolved == "" || resolved == nilSentinelUUID {
			return "", fmt.Errorf("%w: Store %q tidak ditemukan", ErrInvalidInput, cand)
		}
		if filterStores && !containsUUID(storeUUIDs, resolved) {
			return "", fmt.Errorf("%w: Anda tidak memiliki akses ke Store tersebut", ErrInvalidInput)
		}
		return resolved, nil
	}

	var defID string
	err := m.pool.QueryRow(ctx, `
		SELECT id::text
		FROM commerce.seller_stores
		WHERE seller_id = $1 AND status = 'ACTIVE'
		  AND (NOT $2::bool OR id = ANY($3::uuid[]))
		ORDER BY created_at ASC
		LIMIT 1`, sc.MerchantID, filterStores, storeUUIDs).Scan(&defID)
	if err != nil || defID == "" {
		return "", fmt.Errorf("%w: belum ada Store aktif untuk mencatat penjualan", ErrInvalidInput)
	}
	return defID, nil
}

func resolveWarehouseTx(ctx context.Context, tx pgx.Tx, merchantID, storeID, rawWH string) (string, error) {
	cand := strings.TrimSpace(rawWH)
	var whID string
	if cand != "" {
		err := tx.QueryRow(ctx, `
			SELECT id::text
			FROM inventory.warehouses
			WHERE merchant_id = $1 AND status = 'ACTIVE'
			  AND (id::text = $2 OR UPPER(code) = UPPER($2))
			LIMIT 1`, merchantID, cand).Scan(&whID)
		if err == nil && whID != "" {
			return whID, nil
		}
		return "", fmt.Errorf("%w: Gudang %q tidak ditemukan atau tidak aktif", ErrInvalidInput, cand)
	}
	if storeID != "" {
		_ = tx.QueryRow(ctx, `
			SELECT default_warehouse_id::text
			FROM commerce.seller_stores
			WHERE id = $1::uuid AND seller_id = $2 AND default_warehouse_id IS NOT NULL`,
			storeID, merchantID).Scan(&whID)
		if whID != "" {
			return whID, nil
		}
	}
	_ = tx.QueryRow(ctx, `
		SELECT id::text
		FROM inventory.warehouses
		WHERE merchant_id = $1 AND status = 'ACTIVE'
		ORDER BY created_at ASC
		LIMIT 1`, merchantID).Scan(&whID)
	return whID, nil
}

// ============================================================================
// 4. Bulk CSV / Excel Import, Mark Paid, and Cancel / Void
// ============================================================================

func (m *Module) ImportOfflineOrders(
	ctx context.Context,
	sc Scope,
	actorUserID, actorEmail string,
	in ImportOfflineOrdersInput,
) (ImportOfflineOrdersResult, error) {
	res := ImportOfflineOrdersResult{Errors: []string{}}
	if len(in.Rows) == 0 {
		return res, fmt.Errorf("%w: data baris import kosong", ErrInvalidInput)
	}
	if len(in.Rows) > 1000 {
		return res, fmt.Errorf("%w: maksimal 1.000 baris per sekali import", ErrInvalidInput)
	}

	type groupedInvoice struct {
		key   string
		first OfflineImportRowInput
		items []OfflineOrderItemInput
	}
	orderSeq := make([]*groupedInvoice, 0, len(in.Rows))
	byInv := map[string]*groupedInvoice{}

	for idx, r := range in.Rows {
		sku := strings.TrimSpace(r.SKU)
		pName := strings.TrimSpace(r.ProductName)
		if sku == "" && pName == "" && r.UnitPrice == 0 && r.Quantity == 0 {
			continue
		}
		qty := r.Quantity
		if qty <= 0 {
			qty = 1
		}
		if r.UnitPrice < 0 {
			res.SkippedOrders++
			res.Errors = append(res.Errors, fmt.Sprintf("Baris #%d: harga satuan negatif", idx+1))
			continue
		}
		inv := strings.TrimSpace(r.InvoiceNo)
		groupKey := strings.ToUpper(inv)
		if groupKey == "" {
			groupKey = fmt.Sprintf("__AUTO_ROW_%d__", idx+1)
		}
		g, exists := byInv[groupKey]
		if !exists {
			g = &groupedInvoice{key: inv, first: r, items: []OfflineOrderItemInput{}}
			byInv[groupKey] = g
			orderSeq = append(orderSeq, g)
		}
		g.items = append(g.items, OfflineOrderItemInput{
			SKU:          sku,
			ProductName:  pName,
			Quantity:     qty,
			UnitPrice:    r.UnitPrice,
			LineDiscount: math.Max(0, r.Discount),
		})
	}

	for idx, g := range orderSeq {
		storeRef := strings.TrimSpace(g.first.StoreCode)
		if storeRef == "" {
			storeRef = in.SellerStoreID
		}
		whRef := strings.TrimSpace(g.first.WarehouseCode)
		if whRef == "" {
			whRef = in.WarehouseID
		}
		deduct := in.DeductStock
		_, err := m.CreateOfflineOrder(ctx, sc, actorUserID, actorEmail, CreateOfflineOrderInput{
			InvoiceNo:     g.key,
			OrderDate:     g.first.OrderDate,
			SellerStoreID: storeRef,
			WarehouseID:   whRef,
			SubChannel:    g.first.SubChannel,
			PaymentMethod: g.first.PaymentMethod,
			PaymentStatus: g.first.PaymentStatus,
			CustomerName:  g.first.CustomerName,
			CustomerPhone: g.first.CustomerPhone,
			City:          g.first.City,
			PaymentFee:    math.Max(0, g.first.PaymentFee),
			Notes:         g.first.Notes,
			DeductStock:   &deduct,
			Items:         g.items,
		})
		if err != nil {
			res.SkippedOrders++
			label := g.key
			if label == "" {
				label = fmt.Sprintf("Nota #%d", idx+1)
			}
			if len(res.Errors) < 25 {
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %s", label, err.Error()))
			}
			continue
		}
		res.ImportedOrders++
		res.ImportedItems += len(g.items)
	}
	return res, nil
}

func (m *Module) MarkOfflineOrderPaid(
	ctx context.Context,
	sc Scope,
	actorUserID, actorEmail, orderID, paymentMethod, referenceNo string,
) error {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return ErrNotFound
	}

	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var (
			storeID   string
			status    string
			currPay   string
			rawBytes  []byte
			buyerPaid float64
			txnFee    float64
			shipFee   float64
			shipReb   float64
		)
		err := tx.QueryRow(ctx, `
			SELECT
				COALESCE(o.seller_store_id::text, ''),
				o.order_status,
				COALESCE(o.payment_method, 'TRANSFER'),
				COALESCE(o.raw_payload, '{}'::jsonb),
				COALESCE(o.buyer_paid_amount, 0)::float8,
				COALESCE(mfd.seller_transaction_fee, 0)::float8,
				COALESCE(mfd.shipping_fee, 0)::float8,
				COALESCE(mfd.shipping_rebate, 0)::float8
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.id = $1::uuid AND o.merchant_id = $2
			  AND (sc.code = 'OFFLINE_POS' OR sc.category = 'POS')
			  AND (NOT $3::bool OR o.seller_store_id = ANY($4::uuid[]))
			FOR UPDATE OF o`,
			orderID, sc.MerchantID, filterStores, storeUUIDs,
		).Scan(&storeID, &status, &currPay, &rawBytes, &buyerPaid, &txnFee, &shipFee, &shipReb)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == "CANCELLED" {
			return fmt.Errorf("%w: transaksi yang sudah dibatalkan tidak dapat ditandai lunas", ErrInvalidInput)
		}

		method := currPay
		if strings.TrimSpace(paymentMethod) != "" {
			method = normalizePaymentMethod(paymentMethod)
		} else if method == "TEMPO" {
			method = "TRANSFER"
		}

		payload := map[string]any{}
		_ = json.Unmarshal(rawBytes, &payload)
		payload["payment_status"] = "PAID"
		payload["payment_method"] = method
		payload["paid_at"] = time.Now().Format(time.RFC3339)
		payload["paid_by_email"] = actorEmail
		if strings.TrimSpace(referenceNo) != "" {
			payload["reference_no"] = strings.TrimSpace(referenceNo)
		}
		newPayload, _ := json.Marshal(payload)

		if _, err := tx.Exec(ctx, `
			UPDATE commerce.orders
			SET order_status = 'COMPLETED',
			    external_status = 'OFFLINE_PAID',
			    payment_method = $3,
			    completed_at = COALESCE(completed_at, now()),
			    status_updated_at = now(),
			    raw_payload = $4::jsonb,
			    updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, method, string(newPayload)); err != nil {
			return err
		}

		netPayout := math.Max(0, math.Round(buyerPaid-txnFee-math.Max(0, shipFee-shipReb)))
		if _, err := tx.Exec(ctx, `
			UPDATE commerce.marketplace_fee_details
			SET verification_status = 'CONFIRMED',
			    escrow_amount = $3,
			    actual_payout_amount = $3,
			    synced_at = now()
			WHERE order_id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, netPayout); err != nil {
			return err
		}

		_, _ = tx.Exec(ctx, `
			UPDATE commerce.offline_transactions
			SET payment_status = 'PAID',
			    payment_method = $3,
			    reference_no = COALESCE(NULLIF($4, ''), reference_no),
			    net_amount = $5,
			    paid_at = COALESCE(paid_at, now()),
			    updated_at = now()
			WHERE order_id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, method, truncStr(referenceNo, 98), netPayout)

		return m.recordAuditTx(ctx, tx, sc.MerchantID, actorUserID, "COMMERCE_OFFLINE_ORDER_PAID", "offline_transaction", orderID, map[string]any{
			"seller_store_id": storeID,
			"payment_method":  method,
			"net_received":    netPayout,
			"reference_no":    referenceNo,
		})
	})
}

func (m *Module) CancelOfflineOrder(
	ctx context.Context,
	sc Scope,
	actorUserID, actorEmail, orderID, reason string,
) error {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return ErrNotFound
	}
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "Void transaksi penjualan offline"
	}

	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var (
			storeID  string
			status   string
			rawBytes []byte
		)
		err := tx.QueryRow(ctx, `
			SELECT
				COALESCE(o.seller_store_id::text, ''),
				o.order_status,
				COALESCE(o.raw_payload, '{}'::jsonb)
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			WHERE o.id = $1::uuid AND o.merchant_id = $2
			  AND (sc.code = 'OFFLINE_POS' OR sc.category = 'POS')
			  AND (NOT $3::bool OR o.seller_store_id = ANY($4::uuid[]))
			FOR UPDATE OF o`,
			orderID, sc.MerchantID, filterStores, storeUUIDs,
		).Scan(&storeID, &status, &rawBytes)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == "CANCELLED" {
			return nil
		}

		payload := map[string]any{}
		_ = json.Unmarshal(rawBytes, &payload)
		payload["payment_status"] = "VOID"
		payload["void_reason"] = cleanReason
		payload["voided_by_email"] = actorEmail
		payload["voided_at"] = time.Now().Format(time.RFC3339)
		newPayload, _ := json.Marshal(payload)

		if _, err := tx.Exec(ctx, `
			UPDATE commerce.orders
			SET order_status = 'CANCELLED',
			    external_status = 'OFFLINE_VOID',
			    shipped_at = NULL,
			    cancelled_at = now(),
			    cancel_reason = $3,
			    cancelled_by = 'SELLER',
			    status_updated_at = now(),
			    raw_payload = $4::jsonb,
			    updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, truncStr(cleanReason, 290), string(newPayload)); err != nil {
			return err
		}

		_, _ = tx.Exec(ctx, `
			UPDATE commerce.offline_transactions
			SET payment_status = 'VOID',
			    voided_at = now(),
			    void_reason = $3,
			    updated_at = now()
			WHERE order_id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, truncStr(cleanReason, 290))

		return m.recordAuditTx(ctx, tx, sc.MerchantID, actorUserID, "COMMERCE_OFFLINE_ORDER_VOIDED", "offline_transaction", orderID, map[string]any{
			"seller_store_id": storeID,
			"reason":          cleanReason,
		})
	})
}

func (m *Module) recordAuditTx(ctx context.Context, tx pgx.Tx, merchantID, actorID, action, entityType, entityID string, payload any) error {
	b, _ := json.Marshal(payload)
	_, err := tx.Exec(ctx, `
		INSERT INTO commerce.audit_logs (merchant_id, actor_user_id, action, entity_type, entity_id, payload)
		VALUES ($1, NULLIF($2,'')::uuid, $3, $4, $5, $6)`,
		merchantID, actorID, action, entityType, entityID, b)
	return err
}
