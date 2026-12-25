package repositories

import (
	"context"
	"time"
)

// OrderReturnView is one returned order line (audit F-05): goods of a
// marketplace return or a failed delivery coming back to the warehouse.
type OrderReturnView struct {
	ID            string     `json:"id"`
	OrderID       string     `json:"order_id"`
	OrderSN       string     `json:"order_sn"`
	StoreID       string     `json:"store_id"`
	StoreCode     string     `json:"store_code"`
	StoreName     string     `json:"store_name"`
	ChannelCode   string     `json:"channel_code"`
	Source        string     `json:"source"` // RETURN | FAILED_DELIVERY
	VariantID     string     `json:"variant_id"`
	SKU           string     `json:"sku"`
	ProductName   string     `json:"product_name"`
	VariantName   string     `json:"variant_name"`
	WarehouseID   string     `json:"warehouse_id"`
	WarehouseCode string     `json:"warehouse_code"`
	QtyExpected   int        `json:"qty_expected"`
	QtySellable   int        `json:"qty_sellable"`
	QtyDamaged    int        `json:"qty_damaged"`
	Status        string     `json:"status"`     // AWAITING | RECEIVED | CLOSED
	AddsStock     bool       `json:"adds_stock"` // false: the opening stock has these goods already
	Note          string     `json:"note"`
	HandledBy     string     `json:"handled_by"`
	HandledAt     *time.Time `json:"handled_at"`
	OrderStatus   string     `json:"order_status"`
	OrderDate     time.Time  `json:"order_date"`
	CreatedAt     time.Time  `json:"created_at"`
}

// ReceiveReturnInput records the inspection of a returned line.
type ReceiveReturnInput struct {
	WarehouseID string
	Sellable    int
	Damaged     int
	Note        string
	ActorID     string
}

type OrderReturnRepository interface {
	ListReturns(ctx context.Context, merchantID, status string, limit int) ([]OrderReturnView, error)
	// ReceiveReturn posts CUSTOMER_RETURN for all received units and
	// STOCK_DAMAGE for the damaged ones, and marks the line RECEIVED.
	ReceiveReturn(ctx context.Context, merchantID, returnID string, in ReceiveReturnInput) (OrderReturnView, error)
	// CloseReturn marks an AWAITING line CLOSED without stock (nothing came back).
	CloseReturn(ctx context.Context, merchantID, returnID, note, actorID string) (OrderReturnView, error)
}
