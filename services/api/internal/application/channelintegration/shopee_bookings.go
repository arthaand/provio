package channelintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Shopee bookings ("Pesanan Kilat"): stock reserved and shipped ahead to a
// Shopee hub under a booking_sn, before the buyer's order exists; Shopee later
// matches the booking to an order (order_sn). They are read with their own
// endpoints (v2.order.get_booking_list / get_booking_detail), so the order
// sync never sees them.

// Booking statuses Shopee sends.
const (
	BookingReadyToShip = "READY_TO_SHIP"
	BookingProcessed   = "PROCESSED"
	BookingShipped     = "SHIPPED"
	BookingMatched     = "MATCHED"
	BookingCancelled   = "CANCELLED"
)

// ShopeeBookingItem is one line of a booking.
type ShopeeBookingItem struct {
	ItemID    int64  `json:"item_id"`
	Name      string `json:"name"`
	SKU       string `json:"sku"`
	ModelID   int64  `json:"model_id"`
	ModelName string `json:"model_name"`
	ModelSKU  string `json:"model_sku"`
	Quantity  int    `json:"quantity"`
	ImageURL  string `json:"image_url"`
}

// ShopeeBooking is a booking as Shopee describes it.
type ShopeeBooking struct {
	BookingSN       string
	OrderSN         string
	Status          string
	MatchStatus     string
	Carrier         string
	FulfillmentFlag string
	HubName         string // the recipient: the Shopee hub the stock goes to
	HubCity         string
	Items           []ShopeeBookingItem
	ShipBy          time.Time
	PickupDoneAt    time.Time
	BookedAt        time.Time
	UpdatedAt       time.Time
	Raw             json.RawMessage
}

// ShopeeBookingAPI reads bookings; Shopee sessions implement it next to ShopeeSession.
type ShopeeBookingAPI interface {
	// BookingSNs lists the booking_sn updated in [from, to] (at most 15 days).
	BookingSNs(ctx context.Context, auth ShopeeShopAuth, from, to time.Time) ([]string, error)
	// Bookings reads the bookings with these booking_sn.
	Bookings(ctx context.Context, auth ShopeeShopAuth, bookingSNs []string) ([]ShopeeBooking, error)
	// BookingShippingOptions is how a booking may ship (get_booking_shipping_parameter).
	BookingShippingOptions(ctx context.Context, auth ShopeeShopAuth, bookingSN string) (ShopeeShippingOptions, error)
	// ShipBooking arranges the booking's shipment (ship_booking).
	ShipBooking(ctx context.Context, auth ShopeeShopAuth, bookingSN string, choice ShopeeShipmentChoice) error
}

// BookingView is a stored booking for the orders page.
type BookingView struct {
	ID              string              `json:"id"`
	BookingSN       string              `json:"bookingSn"`
	OrderSN         string              `json:"orderSn"`
	Status          string              `json:"status"`
	MatchStatus     string              `json:"matchStatus"`
	Carrier         string              `json:"carrier"`
	FulfillmentFlag string              `json:"fulfillmentFlag"`
	HubName         string              `json:"hubName"`
	HubCity         string              `json:"hubCity"`
	Items           []ShopeeBookingItem `json:"items"`
	TotalQty        int                 `json:"totalQty"`
	ShipBy          string              `json:"shipBy,omitempty"`
	PickupDoneAt    string              `json:"pickupDoneAt,omitempty"`
	BookedAt        string              `json:"bookedAt,omitempty"`
	SellerStoreCode string              `json:"sellerStoreCode"`
	SellerStoreName string              `json:"sellerStoreName"`
	StoreName       string              `json:"storeName"` // the Shopee shop
}

// BookingStore keeps the synced bookings.
type BookingStore interface {
	// LatestBookingUpdate is the newest Shopee update_time stored for the account (zero when none).
	LatestBookingUpdate(ctx context.Context, sellerID, channelAccountID string) (time.Time, error)
	UpsertBookings(ctx context.Context, sellerID, sellerStoreID, channelAccountID string, bookings []ShopeeBooking) error
	// ListBookings returns the bookings of the seller (store filter: ids or codes, comma separated; "" = all).
	ListBookings(ctx context.Context, sellerID, storeFilter string) ([]BookingView, error)
	// BookingsByID loads bookings of the seller within the store scope.
	BookingsByID(ctx context.Context, sellerID string, ids []string, scope AirwayBillScope) ([]StoredBooking, error)
}

// StoredBooking is what arranging a booking needs.
type StoredBooking struct {
	ID               string
	BookingSN        string
	Status           string
	ChannelAccountID string
	SellerStoreID    string
}

// ArrangeBookingsRequest arranges the shipment of stored bookings.
type ArrangeBookingsRequest struct {
	BookingIDs []string `json:"booking_ids"`
	Method     string   `json:"method"` // AUTO (default), PICKUP or DROPOFF
}

// ArrangeShopeeBookings arranges each booking that still waits for it
// (READY_TO_SHIP), then re-reads it so it moves to "awaiting pickup" at once.
// A failure of one booking does not stop the others.
func (f *shopeeFulfilment) ArrangeShopeeBookings(ctx context.Context, sellerID string, req ArrangeBookingsRequest, scope AirwayBillScope) (ArrangeShipmentsResult, error) {
	if !f.integrationEnabled() {
		return ArrangeShipmentsResult{}, ErrIntegrationDisabled
	}
	f.mu.RLock()
	store := f.bookings
	f.mu.RUnlock()
	if store == nil {
		return ArrangeShipmentsResult{}, ErrAirwayBillsUnavailable
	}
	ids := make([]string, 0, len(req.BookingIDs))
	seen := map[string]bool{}
	for _, raw := range req.BookingIDs {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" || seen[id] {
			continue
		}
		if !orderIDPattern.MatchString(id) {
			return ArrangeShipmentsResult{}, fmt.Errorf("%w: booking id %q", ErrInvalidInput, raw)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 || len(ids) > MaxShipmentsPerRequest {
		return ArrangeShipmentsResult{}, fmt.Errorf("%w: pilih 1 sampai %d Pesanan Kilat", ErrInvalidInput, MaxShipmentsPerRequest)
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	switch method {
	case "", ShipMethodAuto, ShipMethodPickup, ShipMethodDropoff:
	default:
		return ArrangeShipmentsResult{}, fmt.Errorf("%w: metode %q", ErrInvalidInput, req.Method)
	}
	rows, err := store.BookingsByID(ctx, sellerID, ids, scope)
	if err != nil {
		return ArrangeShipmentsResult{}, err
	}
	shops, err := f.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return ArrangeShipmentsResult{}, err
	}
	shopByAccount := make(map[string]shopeeShop, len(shops))
	for _, sh := range shops {
		shopByAccount[sh.acc.ChannelAccountID] = sh
	}
	res := ArrangeShipmentsResult{Results: []ArrangedShipment{}, Missing: len(ids) - len(rows)}
	arranged := map[string][]string{} // account -> booking_sn to re-read
	for _, b := range rows {
		r := ArrangedShipment{OrderID: b.ID, OrderSN: b.BookingSN}
		if !strings.EqualFold(b.Status, BookingReadyToShip) {
			r.Detail = fmt.Sprintf("hanya Pesanan Kilat yang perlu diatur yang bisa diatur (status %s)", b.Status)
			res.Results = append(res.Results, r)
			continue
		}
		shop, ok := shopByAccount[b.ChannelAccountID]
		api, okAPI := shop.api.(ShopeeBookingAPI)
		if !ok || !okAPI {
			r.Detail = "akun Shopee Pesanan Kilat ini tidak tersambung; sambungkan ulang di Integrasi Marketplace"
			res.Results = append(res.Results, r)
			continue
		}
		opt, err := api.BookingShippingOptions(ctx, shop.auth, b.BookingSN)
		if err != nil {
			r.Detail = "Shopee tidak memberi opsi pengiriman: " + err.Error()
			res.Results = append(res.Results, r)
			continue
		}
		choice, detail, err := chooseShipment(opt, ArrangeShipmentRequest{Method: method})
		if err != nil {
			r.Detail = err.Error()
			res.Results = append(res.Results, r)
			continue
		}
		if err := api.ShipBooking(ctx, shop.auth, b.BookingSN, choice); err != nil {
			f.logger.Warn("shopee ship booking failed", "account_id", b.ChannelAccountID, "booking_sn", b.BookingSN, "err", err)
			r.Detail = "Shopee menolak: " + err.Error()
			res.Results = append(res.Results, r)
			continue
		}
		r.OK, r.Method, r.Detail = true, choice.Method, detail
		res.Results = append(res.Results, r)
		arranged[b.ChannelAccountID] = append(arranged[b.ChannelAccountID], b.BookingSN)
	}
	// Re-read the arranged bookings: their new status shows at once.
	for accountID, sns := range arranged {
		shop := shopByAccount[accountID]
		api, _ := shop.api.(ShopeeBookingAPI)
		fresh, err := api.Bookings(ctx, shop.auth, sns)
		if err != nil {
			f.logger.Warn("re-read of arranged shopee bookings failed", "account_id", accountID, "err", err)
			continue
		}
		if err := store.UpsertBookings(ctx, sellerID, shop.acc.SellerStoreID, accountID, fresh); err != nil {
			f.logger.Warn("arranged shopee bookings not saved", "account_id", accountID, "err", err)
		}
	}
	return res, nil
}

// WithShopeeBookings injects the booking store; without it bookings are off.
func (s *Service) WithShopeeBookings(store BookingStore) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bookings = store
	return s
}

const (
	bookingWindow  = 15 * 24 * time.Hour // Shopee's longest list window
	bookingOverlap = time.Hour           // re-read the last hour: updates may land late
	bookingChunk   = 50                  // booking_sn per detail call
)

// SyncShopeeBookings reads the bookings updated since the last sync (the last
// 15 days the first time) of every connected Shopee shop and stores them.
func (f *shopeeFulfilment) SyncShopeeBookings(ctx context.Context, sellerID string) error {
	if !f.integrationEnabled() {
		return ErrIntegrationDisabled
	}
	f.mu.RLock()
	store := f.bookings
	f.mu.RUnlock()
	if store == nil {
		return nil
	}
	shops, err := f.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return err
	}
	now := f.now()
	for _, shop := range shops {
		api, ok := shop.api.(ShopeeBookingAPI)
		if !ok {
			continue
		}
		from := now.Add(-bookingWindow)
		if last, err := store.LatestBookingUpdate(ctx, sellerID, shop.acc.ChannelAccountID); err == nil && !last.IsZero() && last.Add(-bookingOverlap).After(from) {
			from = last.Add(-bookingOverlap)
		}
		sns, err := api.BookingSNs(ctx, shop.auth, from, now)
		if err != nil {
			f.logger.Warn("shopee booking list failed", "account_id", shop.acc.ChannelAccountID, "err", err)
			continue
		}
		for i := 0; i < len(sns); i += bookingChunk {
			chunk := sns[i:min(i+bookingChunk, len(sns))]
			bookings, err := api.Bookings(ctx, shop.auth, chunk)
			if err != nil {
				f.logger.Warn("shopee booking detail failed", "account_id", shop.acc.ChannelAccountID, "err", err)
				continue
			}
			if err := store.UpsertBookings(ctx, sellerID, shop.acc.SellerStoreID, shop.acc.ChannelAccountID, bookings); err != nil {
				return err
			}
		}
	}
	return nil
}

// ListShopeeBookings returns the stored bookings for the orders page.
func (f *shopeeFulfilment) ListShopeeBookings(ctx context.Context, sellerID, storeID string) ([]BookingView, error) {
	f.mu.RLock()
	store := f.bookings
	f.mu.RUnlock()
	if store == nil {
		return []BookingView{}, nil
	}
	filter := strings.TrimSpace(storeID)
	if strings.EqualFold(filter, "ALL") {
		filter = ""
	}
	return store.ListBookings(ctx, sellerID, filter)
}
