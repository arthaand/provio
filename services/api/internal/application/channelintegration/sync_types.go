package channelintegration

import "time"

type SyncedVariantInput struct {
	ModelID         int64
	VariationName   string
	SKU             string
	ExternalSKU     string
	ImageURL        string
	Price           float64
	OrigPrice       float64
	WeightGrams     int
	Available       int
	Reserved        int
	ShopeeWarehouse int
}

type SyncedProductInput struct {
	ItemID      int64
	ItemName    string
	Description string
	ImageURL    string
	ImageURLs   []string
	InternalSKU string
	ExternalSKU string
	BrandName   string
	Category    string
	WeightGrams int
	Variants    []SyncedVariantInput
}

type SyncedOrderItemInput struct {
	ItemID         int64
	ModelID        int64
	ProductName    string
	VariationName  string
	ExternalSKU    string
	InternalSKU    string
	Quantity       int
	OriginalPrice  float64
	DealPrice      float64
	SellerDiscount float64
	WeightGrams    int
}

type SyncedOrderInput struct {
	ExternalOrderSN      string
	ExternalStatus       string
	CanonicalStatus      string
	OrderDate            time.Time
	Currency             string
	BuyerPaidAmount      float64
	PaymentMethod        string
	BuyerMasked          string
	ShippingCity         string
	ShippingProvince     string
	Items                []SyncedOrderItemInput
	EscrowConfirmed      bool
	SourceEndpoint       string
	CommissionFee        float64
	ServiceFee           float64
	SellerTransactionFee float64
	SellerDiscount       float64
	ShippingFee          float64
	ShippingRebate       float64
	RefundAmount         float64
	EscrowAmount         *float64
	RawPayload           []byte

	// Fulfilment details (Shopee get_order_detail); nil/empty when not reported.
	StatusUpdatedAt      *time.Time
	ShipByAt             *time.Time
	ShippedAt            *time.Time
	CompletedAt          *time.Time
	CancelledAt          *time.Time
	ShippingCarrier      string
	CancelReason         string
	CancelledBy          string
	DaysToShip           int
	EstimatedShippingFee *float64
	ActualShippingFee    *float64
	WeightGrams          int
	BuyerUsername        string

	// Extra settlement components (get_escrow_detail).
	VoucherFromSeller    *float64
	VoucherFromShopee    *float64
	Coins                *float64
	BuyerPaidShippingFee *float64
	ReverseShippingFee   *float64
	ProcessingFee        *float64 // nil: deductions not itemised
	TaxWithheld          *float64
	AffiliateFee         *float64
	ShippingProgramFee   *float64
	AdsTopUpFee          *float64 // moved to the ads balance
}

type SyncSummary struct {
	ChannelAccountID string    `json:"channel_account_id"`
	ShopID           int64     `json:"shop_id"`
	ShopName         string    `json:"shop_name"`
	ProductsSynced   int       `json:"products_synced"`
	VariantsSynced   int       `json:"variants_synced"`
	OrdersSynced     int       `json:"orders_synced"`
	EscrowsConfirmed int       `json:"escrows_confirmed"`
	Warnings         []string  `json:"warnings"`
	SyncedAt         time.Time `json:"synced_at"`
}

type UnifiedOrderView struct {
	ID                 string  `json:"id"`
	ExternalOrderSN    string  `json:"externalOrderSn"`
	IdempotencyKey     string  `json:"idempotencyKey"`
	SellerStoreCode    string  `json:"sellerStoreCode"`
	SellerStoreName    string  `json:"sellerStoreName"`
	Channel            string  `json:"channel"`
	ChannelAccountName string  `json:"channelAccountName"`
	ExternalStatus     string  `json:"externalStatus"`
	CanonicalStatus    string  `json:"canonicalStatus"`
	ReservationStatus  string  `json:"reservationStatus"`
	WarehouseCode      string  `json:"warehouseCode"`
	DestinationCity    string  `json:"destinationCity"`
	DestinationZone    string  `json:"destinationZone"`
	SKU                string  `json:"sku"`
	ExternalSKU        string  `json:"externalSku"`
	ProductName        string  `json:"productName"`
	Quantity           int     `json:"quantity"`
	BuyerPaidAmount    float64 `json:"buyerPaidAmount"`
	// EstimatedIncome is Shopee's escrow_amount from get_escrow_detail: what the
	// seller receives after fees, vouchers and shipping. Nil until the escrow is known.
	EstimatedIncome *float64 `json:"estimatedIncome"`
	// IncomeStatus is CONFIRMED when the amount came from get_escrow_detail, else ESTIMATED.
	IncomeStatus  string         `json:"incomeStatus"`
	PaymentMethod string         `json:"paymentMethod"`
	OrderDate     string         `json:"orderDate"`
	RawPayload    map[string]any `json:"rawPayload"`
	// Every line of the order and how it ships (unified orders page).
	Items           []UnifiedOrderItem `json:"items"`
	Carrier         string             `json:"carrier"`
	PackageNumber   string             `json:"packageNumber"`
	LogisticsStatus string             `json:"logisticsStatus"`
	ShipBy          string             `json:"shipBy,omitempty"`
	// Why and by whom (buyer, seller, system) a cancelled order was cancelled.
	CancelReason string `json:"cancelReason,omitempty"`
	CancelledBy  string `json:"cancelledBy,omitempty"`
}

// UnifiedOrderItem is one order line; ImageURL comes from the PROViO catalog.
type UnifiedOrderItem struct {
	SKU           string  `json:"sku"`
	ExternalSKU   string  `json:"externalSku"`
	ProductName   string  `json:"productName"`
	VariationName string  `json:"variationName"`
	Quantity      int     `json:"quantity"`
	OriginalPrice float64 `json:"originalPrice"`
	DealPrice     float64 `json:"dealPrice"`
	ImageURL      string  `json:"imageUrl"`
	// UnitCost is the HPP of one unit: the variant cost price, else the
	// latest purchase cost (as Insight uses it); 0 when unknown.
	UnitCost float64 `json:"unitCost"`
	// StockLeft is the variant's available stock over all warehouses (on hand
	// − reserved − damaged − quarantined); nil when the line has no variant.
	StockLeft *int `json:"stockLeft,omitempty"`
	// Stock policy from the Demand module (latest forecast): average daily
	// demand, safety stock, reorder point and lead time; nil when unknown.
	DailyDemand  *float64 `json:"dailyDemand,omitempty"`
	SafetyStock  *int     `json:"safetyStock,omitempty"`
	ReorderPoint *int     `json:"reorderPoint,omitempty"`
	LeadTimeDays int      `json:"leadTimeDays,omitempty"`
}

// SalesOrderView is one non-cancelled order with its first item and marketplace
// fees, used for sales figures (Consolidated Analytics, Stores, purchase velocity).
type SalesOrderView struct {
	ID                      string   `json:"id"`
	OrderSN                 string   `json:"orderSn"`
	OrderDate               string   `json:"orderDate"`
	SellerStoreCode         string   `json:"sellerStoreCode"`
	SellerStoreName         string   `json:"sellerStoreName"`
	Marketplace             string   `json:"marketplace"`
	StoreName               string   `json:"storeName"`
	WarehouseCode           string   `json:"warehouseCode"`
	Category                string   `json:"category"`
	ProductName             string   `json:"productName"`
	Variation               string   `json:"variation"`
	SKU                     string   `json:"sku"`
	Quantity                int      `json:"quantity"`
	OriginalUnitPrice       float64  `json:"originalUnitPrice"`
	SellerDiscount          float64  `json:"sellerDiscount"`
	BuyerPaidAmount         float64  `json:"buyerPaidAmount"`
	SellerFundedRefund      float64  `json:"sellerFundedRefund"`
	ReturnUnits             int      `json:"returnUnits"`
	OrderStatus             string   `json:"orderStatus"`
	CommissionFee           float64  `json:"commissionFee"`
	ServiceFee              float64  `json:"serviceFee"`
	SellerTransactionFee    float64  `json:"sellerTransactionFee"`
	ShippingFeeCharged      float64  `json:"shippingFeeCharged"`
	ShippingRebate          float64  `json:"shippingRebate"`
	OtherMarketplaceCharges float64  `json:"otherMarketplaceCharges"`
	EscrowConfirmed         bool     `json:"escrowConfirmed"`
	SourceEndpoint          string   `json:"sourceEndpoint"`
	EscrowAmount            *float64 `json:"escrowAmount"`
	ActualPayout            *float64 `json:"actualPayout"`
}

type ChannelMappingView struct {
	ID                string  `json:"id"`
	VariantID         string  `json:"variantId"`
	InternalSKU       string  `json:"internalSku"`
	ProductName       string  `json:"productName"`
	Channel           string  `json:"channel"`
	StoreName         string  `json:"storeName"`
	SellerStoreCode   string  `json:"sellerStoreCode"`
	ExternalProductID string  `json:"externalProductId"`
	ExternalVariantID string  `json:"externalVariantId"`
	ExternalSKU       string  `json:"externalSku"`
	AllocatedQty      int     `json:"allocatedQty"`
	SellingPrice      float64 `json:"sellingPrice"`
	SyncStatus        string  `json:"syncStatus"`
}
