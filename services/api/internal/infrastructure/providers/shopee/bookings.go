package shopee

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Shopee bookings ("Pesanan Kilat" in Indonesia): a reservation with its own
// booking_sn, made before the buyer's order exists; Shopee later matches it
// to an order (order_sn). Bookings are listed and read with their own
// endpoints, apart from get_order_list. Own type so Client does not grow.
const (
	GetBookingListPath   = "/api/v2/order/get_booking_list"
	GetBookingDetailPath = "/api/v2/order/get_booking_detail"
	// Arranging a booking's shipment, like an order's but keyed by booking_sn.
	BookingShippingParameterPath = "/api/v2/logistics/get_booking_shipping_parameter"
	ShipBookingPath              = "/api/v2/logistics/ship_booking"
	// MaxBookingDetail is how many booking_sn one detail call takes.
	MaxBookingDetail = 50
)

// Bookings reads Shopee bookings.
type Bookings struct{ c *Client }

// NewBookings wraps a Shopee client for the booking endpoints.
func NewBookings(c *Client) Bookings { return Bookings{c: c} }

// BookingSummary is one row of get_booking_list.
type BookingSummary struct {
	BookingSN     string `json:"booking_sn"`
	OrderSN       string `json:"order_sn"`
	BookingStatus string `json:"booking_status"`
}

// BookingItem is one line of a booking.
type BookingItem struct {
	ItemID    int64  `json:"item_id"`
	ItemName  string `json:"item_name"`
	ItemSKU   string `json:"item_sku"`
	ModelID   int64  `json:"model_id"`
	ModelName string `json:"model_name"`
	ModelSKU  string `json:"model_sku"`
	Quantity  int    `json:"model_quantity_purchased"`
	ImageInfo struct {
		ImageURL string `json:"image_url"`
	} `json:"image_info"`
}

// BookingDetail is a booking from get_booking_detail; Raw keeps every field
// Shopee sent, so nothing is lost when the documented fields differ.
type BookingDetail struct {
	BookingSN       string          `json:"booking_sn"`
	OrderSN         string          `json:"order_sn"`
	BookingStatus   string          `json:"booking_status"`
	MatchStatus     string          `json:"match_status"`
	ShippingCarrier string          `json:"shipping_carrier"`
	CreateTime      int64           `json:"create_time"`
	UpdateTime      int64           `json:"update_time"`
	CancelBy        string          `json:"cancel_by"`
	CancelReason    string          `json:"cancel_reason"`
	ItemList        []BookingItem   `json:"item_list"`
	Raw             json.RawMessage `json:"-"`
}

// List returns bookings created or updated (field "create_time" or
// "update_time") in [timeFrom, timeTo], unix seconds, at most 15 days apart.
func (b Bookings) List(ctx context.Context, auth ShopAuth, field string, timeFrom, timeTo int64, pageSize int, cursor string) (rows []BookingSummary, next string, more bool, raw json.RawMessage, err error) {
	if field == "" {
		field = "update_time"
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 100
	}
	q := url.Values{}
	q.Set("time_range_field", field)
	q.Set("time_from", strconv.FormatInt(timeFrom, 10))
	q.Set("time_to", strconv.FormatInt(timeTo, 10))
	q.Set("page_size", strconv.Itoa(pageSize))
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var env envelope[json.RawMessage]
	if err := b.c.doShopGET(ctx, auth, GetBookingListPath, q, &env); err != nil {
		return nil, "", false, nil, err
	}
	if err := env.err(); err != nil {
		return nil, "", false, env.Response, err
	}
	var out struct {
		More        bool             `json:"more"`
		NextCursor  string           `json:"next_cursor"`
		BookingList []BookingSummary `json:"booking_list"`
	}
	if len(env.Response) > 0 {
		if err := json.Unmarshal(env.Response, &out); err != nil {
			return nil, "", false, env.Response, fmt.Errorf("decode booking list: %w", err)
		}
	}
	return out.BookingList, out.NextCursor, out.More, env.Response, nil
}

// Detail returns the bookings with these booking_sn (up to MaxBookingDetail).
func (b Bookings) Detail(ctx context.Context, auth ShopAuth, bookingSNs []string) ([]BookingDetail, json.RawMessage, error) {
	if len(bookingSNs) == 0 {
		return nil, nil, nil
	}
	if len(bookingSNs) > MaxBookingDetail {
		return nil, nil, fmt.Errorf("%w: at most %d booking_sn per call", ErrInvalidRequest, MaxBookingDetail)
	}
	q := url.Values{}
	q.Set("booking_sn_list", strings.Join(bookingSNs, ","))
	q.Set("response_optional_fields", "item_list,cancel_by,cancel_reason,fulfillment_flag,pickup_done_time,shipping_carrier,recipient_address,dropshipper,dropshipper_phone")
	var env envelope[json.RawMessage]
	if err := b.c.doShopGET(ctx, auth, GetBookingDetailPath, q, &env); err != nil {
		return nil, nil, err
	}
	if err := env.err(); err != nil {
		return nil, env.Response, err
	}
	var out struct {
		BookingList []json.RawMessage `json:"booking_list"`
	}
	if len(env.Response) > 0 {
		if err := json.Unmarshal(env.Response, &out); err != nil {
			return nil, env.Response, fmt.Errorf("decode booking detail: %w", err)
		}
	}
	list := make([]BookingDetail, 0, len(out.BookingList))
	for _, raw := range out.BookingList {
		var d BookingDetail
		if err := json.Unmarshal(raw, &d); err != nil {
			return nil, env.Response, fmt.Errorf("decode booking: %w", err)
		}
		d.Raw = raw
		list = append(list, d)
	}
	return list, env.Response, nil
}

// ShippingParameter returns how a booking may ship (same shape as an order's).
func (b Bookings) ShippingParameter(ctx context.Context, auth ShopAuth, bookingSN string) (ShippingParameter, json.RawMessage, error) {
	if strings.TrimSpace(bookingSN) == "" {
		return ShippingParameter{}, nil, fmt.Errorf("%w: booking_sn is required", ErrInvalidRequest)
	}
	q := url.Values{}
	q.Set("booking_sn", bookingSN)
	var env envelope[json.RawMessage]
	if err := b.c.doShopGET(ctx, auth, BookingShippingParameterPath, q, &env); err != nil {
		return ShippingParameter{}, nil, err
	}
	if err := env.err(); err != nil {
		return ShippingParameter{}, env.Response, err
	}
	var p ShippingParameter
	if len(env.Response) > 0 {
		if err := json.Unmarshal(env.Response, &p); err != nil {
			return ShippingParameter{}, env.Response, fmt.Errorf("decode booking shipping parameter: %w", err)
		}
	}
	return p, env.Response, nil
}

// ShipBookingRequest arranges a booking by pickup or drop-off.
type ShipBookingRequest struct {
	BookingSN string       `json:"booking_sn"`
	Pickup    *ShipPickup  `json:"pickup,omitempty"`
	Dropoff   *ShipDropoff `json:"dropoff,omitempty"`
}

// Ship arranges the booking's shipment. Exactly one of Pickup and Dropoff is set.
func (b Bookings) Ship(ctx context.Context, auth ShopAuth, req ShipBookingRequest) error {
	if strings.TrimSpace(req.BookingSN) == "" {
		return fmt.Errorf("%w: booking_sn is required", ErrInvalidRequest)
	}
	if (req.Pickup == nil) == (req.Dropoff == nil) {
		return fmt.Errorf("%w: set either pickup or dropoff", ErrInvalidRequest)
	}
	var out envelope[map[string]any]
	if err := NewLogistics(b.c).post(ctx, auth, ShipBookingPath, req, &out); err != nil {
		return err
	}
	return out.err()
}
