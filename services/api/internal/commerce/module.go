// Package commerce implements PROViO Commerce (PostgreSQL schema `commerce`):
// Omnichannel Sales Channels Overview, Marketplace & Offline Unified Sales Ledger,
// Mini POS (Mode Kasir Cepat), Manual / Offline Orders (Walk-in, WhatsApp, B2B, Event),
// Customer Directory, POS Registers, and Bulk CSV/Excel Sales Import.
package commerce

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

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
