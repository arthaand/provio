package channeladapters

import (
	"context"
	"encoding/json"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// shopeeBookings reads Shopee bookings ("Pesanan Kilat"); embedded in
// shopeeSession so the session type does not grow.
type shopeeBookings struct{ bk shopee.Bookings }

var _ channelintegration.ShopeeBookingAPI = (*shopeeSession)(nil)

// BookingSNs pages through get_booking_list by update_time.
func (b shopeeBookings) BookingSNs(ctx context.Context, a channelintegration.ShopeeShopAuth, from, to time.Time) ([]string, error) {
	auth := ShopeeAuth(a)
	seen := map[string]bool{}
	var out []string
	cursor := ""
	for page := 0; page < 200; page++ {
		rows, next, more, _, err := b.bk.List(ctx, auth, "update_time", from.Unix(), to.Unix(), 100, cursor)
		if err != nil {
			return out, shopeeErr(err)
		}
		for _, r := range rows {
			if r.BookingSN != "" && !seen[r.BookingSN] {
				seen[r.BookingSN] = true
				out = append(out, r.BookingSN)
			}
		}
		if !more || next == "" || next == cursor {
			break
		}
		cursor = next
	}
	return out, nil
}

func unixOrZero(sec int64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

// BookingShippingOptions maps get_booking_shipping_parameter.
func (b shopeeBookings) BookingShippingOptions(ctx context.Context, a channelintegration.ShopeeShopAuth, bookingSN string) (channelintegration.ShopeeShippingOptions, error) {
	p, _, err := b.bk.ShippingParameter(ctx, ShopeeAuth(a), bookingSN)
	if err != nil {
		return channelintegration.ShopeeShippingOptions{}, shopeeErr(err)
	}
	return shippingOptionsOf(p), nil
}

// ShipBooking calls ship_booking with the chosen pickup or drop-off.
func (b shopeeBookings) ShipBooking(ctx context.Context, a channelintegration.ShopeeShopAuth, bookingSN string, c channelintegration.ShopeeShipmentChoice) error {
	req := shopee.ShipBookingRequest{BookingSN: bookingSN}
	switch c.Method {
	case channelintegration.ShipMethodPickup:
		req.Pickup = &shopee.ShipPickup{AddressID: c.AddressID, PickupTimeID: c.PickupTimeID}
	default:
		req.Dropoff = &shopee.ShipDropoff{BranchID: c.BranchID, SenderRealName: c.SenderName}
	}
	return shopeeErr(b.bk.Ship(ctx, ShopeeAuth(a), req))
}

// Bookings maps get_booking_detail.
func (b shopeeBookings) Bookings(ctx context.Context, a channelintegration.ShopeeShopAuth, bookingSNs []string) ([]channelintegration.ShopeeBooking, error) {
	list, _, err := b.bk.Detail(ctx, ShopeeAuth(a), bookingSNs)
	if err != nil {
		return nil, shopeeErr(err)
	}
	out := make([]channelintegration.ShopeeBooking, 0, len(list))
	for _, d := range list {
		var extra struct {
			ShipByDate      int64  `json:"ship_by_date"`
			PickupDoneTime  int64  `json:"pickup_done_time"`
			FulfillmentFlag string `json:"fulfillment_flag"`
			Recipient       struct {
				Name string `json:"name"`
				City string `json:"city"`
			} `json:"recipient_address"`
		}
		_ = json.Unmarshal(d.Raw, &extra)
		items := make([]channelintegration.ShopeeBookingItem, 0, len(d.ItemList))
		for _, it := range d.ItemList {
			items = append(items, channelintegration.ShopeeBookingItem{
				ItemID: it.ItemID, Name: it.ItemName, SKU: it.ItemSKU, ModelID: it.ModelID,
				ModelName: it.ModelName, ModelSKU: it.ModelSKU, Quantity: it.Quantity, ImageURL: it.ImageInfo.ImageURL,
			})
		}
		out = append(out, channelintegration.ShopeeBooking{
			BookingSN: d.BookingSN, OrderSN: d.OrderSN, Status: d.BookingStatus, MatchStatus: d.MatchStatus,
			Carrier: d.ShippingCarrier, FulfillmentFlag: extra.FulfillmentFlag,
			HubName: extra.Recipient.Name, HubCity: extra.Recipient.City, Items: items,
			ShipBy: unixOrZero(extra.ShipByDate), PickupDoneAt: unixOrZero(extra.PickupDoneTime),
			BookedAt: unixOrZero(d.CreateTime), UpdatedAt: unixOrZero(d.UpdateTime), Raw: d.Raw,
		})
	}
	return out, nil
}
