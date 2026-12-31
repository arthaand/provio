package channelintegration

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Airway bills (resi): the marketplace's own shipping label, with the
// courier's tracking number and the full address, printed through the
// channel's shipping document API. Only Shopee is supported.

// MaxAirwayBills bounds one print request.
const MaxAirwayBills = 200

// airwayBillBatch is how many orders go to Shopee per document call.
const airwayBillBatch = 50

var (
	// ErrIntegrationDisabled: the marketplace integration switch is off, so no
	// marketplace call is made (development).
	ErrIntegrationDisabled = errors.New("integrasi marketplace dinonaktifkan di lingkungan ini; atur pengiriman dan resi resmi Shopee hanya tersedia saat integrasi aktif")
	// ErrAirwayBillsUnavailable: the order reader is not wired.
	ErrAirwayBillsUnavailable = errors.New("cetak resi resmi belum dikonfigurasi")
)

// ShopeeAirwayBillOrder names one package to print.
type ShopeeAirwayBillOrder struct {
	OrderSN       string
	PackageNumber string
}

// ShopeeAirwayBillDoc is one document file (all orders of one document type).
type ShopeeAirwayBillDoc struct {
	DocumentType string
	OrderSNs     []string
	PDF          []byte
}

// ShopeeAirwayBillFailure is an order Shopee did not print.
type ShopeeAirwayBillFailure struct {
	OrderSN string
	Reason  string
}

// ShopeeAirwayBills is the result of one batch.
type ShopeeAirwayBills struct {
	Documents []ShopeeAirwayBillDoc
	Failed    []ShopeeAirwayBillFailure
}

// ShopeeLogisticsAPI prints Shopee airway bills for up to 50 packages of one
// shop. It is an optional capability of a ShopeeSession.
type ShopeeLogisticsAPI interface {
	AirwayBills(ctx context.Context, auth ShopeeShopAuth, orders []ShopeeAirwayBillOrder) (ShopeeAirwayBills, error)
}

// AirwayBillOrder is what printing needs to know about an order.
type AirwayBillOrder struct {
	OrderID          string
	OrderSN          string
	PackageNumber    string
	ChannelCode      string
	ChannelAccountID string
	Status           string
	LogisticsStatus  string // Shopee package logistics_status at the last sync
}

// explainAirwayBillFailure turns a refusal into what the seller should do,
// using the package's logistics status at the last sync. Shopee only issues
// an airway bill after the shipment is arranged (pickup or drop-off), when the
// package moves from LOGISTICS_READY to LOGISTICS_REQUEST_CREATED. The order
// is still sent to Shopee first: the seller may have arranged it in Seller
// Center since the last sync.
func explainAirwayBillFailure(o AirwayBillOrder, reason string) string {
	switch strings.ToUpper(strings.TrimSpace(o.LogisticsStatus)) {
	case "LOGISTICS_NOT_START", "LOGISTICS_READY":
		return fmt.Sprintf("pengiriman belum diatur di Shopee (status logistik %s): atur pengiriman (pickup/drop-off) di Shopee Seller Center, tunggu resi terbit, lalu cetak lagi. Detail Shopee: %s", o.LogisticsStatus, reason)
	case "LOGISTICS_REQUEST_CANCELED", "LOGISTICS_INVALID":
		return fmt.Sprintf("pengiriman di Shopee dibatalkan atau tidak valid (status logistik %s): atur ulang pengiriman di Seller Center. Detail Shopee: %s", o.LogisticsStatus, reason)
	}
	return reason
}

// AirwayBillScope is the caller's store access.
type AirwayBillScope struct {
	StoreID       string   // the active store (id or code), "" = all allowed
	Restricted    bool     // the user may only see AllowedStores
	AllowedStores []string // store ids or codes
}

// AirwayBillOrderReader loads orders for printing, within the store scope.
type AirwayBillOrderReader interface {
	AirwayBillOrders(ctx context.Context, sellerID string, orderIDs []string, scope AirwayBillScope) ([]AirwayBillOrder, error)
}

// AirwayBillDocument is a printable file of one Shopee shop.
type AirwayBillDocument struct {
	ChannelAccountID string   `json:"channel_account_id"`
	ShopName         string   `json:"shop_name"`
	DocumentType     string   `json:"document_type"`
	OrderSNs         []string `json:"order_sns"`
	PDF              []byte   `json:"pdf"` // base64 in JSON
}

// AirwayBillFailure is an order that was not printed, with the reason.
type AirwayBillFailure struct {
	OrderID string `json:"order_id"`
	OrderSN string `json:"order_sn"`
	Reason  string `json:"reason"`
}

// AirwayBillsResult is the outcome of a print request.
type AirwayBillsResult struct {
	Documents []AirwayBillDocument `json:"documents"`
	Failed    []AirwayBillFailure  `json:"failed"`
	Missing   int                  `json:"missing"` // not found or outside the store scope
}

// shopeeFulfilment prints Shopee shipping documents. It is its own part of
// the Service so shopeeChannel does not grow.
type shopeeFulfilment struct {
	*shopeeChannel
	orders   AirwayBillOrderReader
	bookings BookingStore // Shopee bookings ("Pesanan Kilat"); nil turns them off
	// orderQueries reads the unified orders page one tab at a time.
	orderQueries UnifiedOrderQueries
}

// WithAirwayBillOrders injects the order reader used to print airway bills.
func (s *Service) WithAirwayBillOrders(r AirwayBillOrderReader) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders = r
	return s
}

var orderIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// airwayBillBlocked is why an order cannot get an airway bill ("" = it can).
func airwayBillBlocked(o AirwayBillOrder) string {
	switch strings.ToUpper(o.Status) {
	case "UNPAID", "CANCELLED", "IN_CANCEL", "TO_RETURN", "COMPLETED":
		return fmt.Sprintf("status %s tidak dicetak resinya", o.Status)
	}
	if !strings.EqualFold(o.ChannelCode, "SHOPEE") {
		return fmt.Sprintf("resi resmi baru tersedia untuk Shopee (pesanan %s)", o.ChannelCode)
	}
	if strings.TrimSpace(o.PackageNumber) == "" {
		return "belum ada nomor paket: atur pengiriman di Shopee Seller Center, lalu sinkronkan pesanan"
	}
	if o.ChannelAccountID == "" {
		return "pesanan tidak terhubung ke akun Shopee"
	}
	return ""
}

// ShopeeAirwayBills prints the Shopee airway bills of the given orders, one
// document per shop and document type. Orders that cannot be printed are
// reported with the reason; the call itself fails only on bad input, a
// switched-off integration, or a missing configuration.
func (f *shopeeFulfilment) ShopeeAirwayBills(ctx context.Context, sellerID string, orderIDs []string, scope AirwayBillScope) (AirwayBillsResult, error) {
	ids := make([]string, 0, len(orderIDs))
	seen := map[string]bool{}
	for _, raw := range orderIDs {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" || seen[id] {
			continue
		}
		if !orderIDPattern.MatchString(id) {
			return AirwayBillsResult{}, fmt.Errorf("%w: order id %q", ErrInvalidInput, raw)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 || len(ids) > MaxAirwayBills {
		return AirwayBillsResult{}, fmt.Errorf("%w: pilih 1 sampai %d pesanan", ErrInvalidInput, MaxAirwayBills)
	}
	if !f.integrationEnabled() {
		return AirwayBillsResult{}, ErrIntegrationDisabled
	}
	f.mu.RLock()
	reader := f.orders
	f.mu.RUnlock()
	if reader == nil {
		return AirwayBillsResult{}, ErrAirwayBillsUnavailable
	}

	rows, err := reader.AirwayBillOrders(ctx, sellerID, ids, scope)
	if err != nil {
		return AirwayBillsResult{}, fmt.Errorf("load orders: %w", err)
	}
	res := AirwayBillsResult{Documents: []AirwayBillDocument{}, Failed: []AirwayBillFailure{}, Missing: len(ids) - len(rows)}

	byAccount := map[string][]AirwayBillOrder{}
	var accountOrder []string
	for _, o := range rows {
		if reason := airwayBillBlocked(o); reason != "" {
			res.Failed = append(res.Failed, AirwayBillFailure{OrderID: o.OrderID, OrderSN: o.OrderSN, Reason: reason})
			continue
		}
		if _, ok := byAccount[o.ChannelAccountID]; !ok {
			accountOrder = append(accountOrder, o.ChannelAccountID)
		}
		byAccount[o.ChannelAccountID] = append(byAccount[o.ChannelAccountID], o)
	}
	if len(byAccount) == 0 {
		return res, nil
	}

	shops, err := f.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return AirwayBillsResult{}, err
	}
	f.printShops(ctx, &res, accountOrder, byAccount, shops)
	return res, nil
}

// printShops prints each shop's orders in batches of airwayBillBatch.
func (f *shopeeFulfilment) printShops(ctx context.Context, res *AirwayBillsResult, accountOrder []string, byAccount map[string][]AirwayBillOrder, shops []shopeeShop) {
	shopByAccount := make(map[string]shopeeShop, len(shops))
	for _, sh := range shops {
		shopByAccount[sh.acc.ChannelAccountID] = sh
	}

	for _, accountID := range accountOrder {
		orders := byAccount[accountID]
		fail := func(list []AirwayBillOrder, reason string) {
			for _, o := range list {
				res.Failed = append(res.Failed, AirwayBillFailure{OrderID: o.OrderID, OrderSN: o.OrderSN, Reason: explainAirwayBillFailure(o, reason)})
			}
		}
		shop, ok := shopByAccount[accountID]
		if !ok {
			fail(orders, "akun Shopee pesanan ini tidak tersambung; sambungkan ulang di Integrasi Marketplace")
			continue
		}
		api, ok := shop.api.(ShopeeLogisticsAPI)
		if !ok {
			fail(orders, ErrChannelGatewayMissing.Error())
			continue
		}
		for start := 0; start < len(orders); start += airwayBillBatch {
			batch := orders[start:min(start+airwayBillBatch, len(orders))]
			req := make([]ShopeeAirwayBillOrder, len(batch))
			bySN := make(map[string]AirwayBillOrder, len(batch))
			for i, o := range batch {
				req[i] = ShopeeAirwayBillOrder{OrderSN: o.OrderSN, PackageNumber: o.PackageNumber}
				bySN[o.OrderSN] = o
			}
			out, err := api.AirwayBills(ctx, shop.auth, req)
			if err != nil {
				f.logger.Warn("shopee airway bills failed", "account_id", accountID, "orders", len(batch), "err", err)
				fail(batch, "Shopee menolak permintaan resi: "+err.Error())
				continue
			}
			for _, d := range out.Documents {
				res.Documents = append(res.Documents, AirwayBillDocument{
					ChannelAccountID: accountID, ShopName: shop.acc.ShopName,
					DocumentType: d.DocumentType, OrderSNs: d.OrderSNs, PDF: d.PDF,
				})
			}
			for _, fl := range out.Failed {
				o := bySN[fl.OrderSN]
				res.Failed = append(res.Failed, AirwayBillFailure{OrderID: o.OrderID, OrderSN: fl.OrderSN, Reason: explainAirwayBillFailure(o, fl.Reason)})
			}
		}
	}
}
