package channeladapters

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

var _ channelintegration.ShopeeShipmentAPI = (*shopeeSession)(nil)

func joinPlace(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

// ShippingOptions maps get_shipping_parameter to the application's options.
func (l shopeeLogistics) ShippingOptions(ctx context.Context, a channelintegration.ShopeeShopAuth, orderSN, packageNumber string) (channelintegration.ShopeeShippingOptions, error) {
	p, err := l.lg.ShippingParameter(ctx, ShopeeAuth(a), orderSN, packageNumber)
	if packageNumber != "" && isUnsplitPackageError(err) {
		p, err = l.lg.ShippingParameter(ctx, ShopeeAuth(a), orderSN, "")
	}
	if err != nil {
		return channelintegration.ShopeeShippingOptions{}, shopeeErr(err)
	}
	return shippingOptionsOf(p), nil
}

// ArrangeShipment calls ship_order with the chosen pickup or drop-off.
func (l shopeeLogistics) ArrangeShipment(ctx context.Context, a channelintegration.ShopeeShopAuth, orderSN, packageNumber string, c channelintegration.ShopeeShipmentChoice) error {
	req := shopee.ShipOrderRequest{OrderSN: orderSN, PackageNumber: packageNumber}
	switch c.Method {
	case channelintegration.ShipMethodPickup:
		req.Pickup = &shopee.ShipPickup{AddressID: c.AddressID, PickupTimeID: c.PickupTimeID}
	default:
		req.Dropoff = &shopee.ShipDropoff{BranchID: c.BranchID, SenderRealName: c.SenderName}
	}
	err := l.lg.ShipOrder(ctx, ShopeeAuth(a), req)
	if req.PackageNumber != "" && isUnsplitPackageError(err) {
		// The order was never split: Shopee wants it without the package number.
		req.PackageNumber = ""
		err = l.lg.ShipOrder(ctx, ShopeeAuth(a), req)
	}
	return shopeeErr(err)
}

// isUnsplitPackageError is Shopee refusing a package_number for an order that
// is not split into packages ("ship_order_not_need_pacakge_number", sic).
func isUnsplitPackageError(err error) bool {
	var api *shopee.APIError
	if !errors.As(err, &api) {
		return false
	}
	code := strings.ToLower(api.Code)
	return strings.Contains(code, "not_need_pac") || strings.Contains(code, "not_need_package")
}

// shippingOptionsOf maps get_shipping_parameter (orders) and
// get_booking_shipping_parameter (bookings): both answer the same shape.
func shippingOptionsOf(p shopee.ShippingParameter) channelintegration.ShopeeShippingOptions {
	out := channelintegration.ShopeeShippingOptions{
		Pickup:        p.InfoNeeded.Pickup != nil || len(p.Pickup.AddressList) > 0,
		Dropoff:       p.InfoNeeded.Dropoff != nil || len(p.Dropoff.BranchList) > 0,
		PickupFields:  append([]string{}, p.InfoNeeded.Pickup...),
		DropoffFields: append([]string{}, p.InfoNeeded.Dropoff...),
		Addresses:     []channelintegration.ShopeePickupAddress{},
		Branches:      []channelintegration.ShopeeDropoffBranch{},
	}
	for _, ad := range p.Pickup.AddressList {
		addr := channelintegration.ShopeePickupAddress{
			ID:            ad.AddressID,
			Label:         joinPlace(ad.Address, ad.District, ad.City, ad.State),
			Default:       slices.Contains(ad.AddressFlag, "default_address"),
			PickupAddress: slices.Contains(ad.AddressFlag, "pickup_address"),
			Slots:         []channelintegration.ShopeePickupSlot{},
		}
		for _, s := range ad.TimeSlotList {
			addr.Slots = append(addr.Slots, channelintegration.ShopeePickupSlot{
				ID: s.PickupTimeID, Date: time.Unix(s.Date, 0).UTC(), Text: s.TimeText,
				Recommended: slices.Contains(s.Flags, "recommended"),
			})
		}
		out.Addresses = append(out.Addresses, addr)
	}
	for _, b := range p.Dropoff.BranchList {
		out.Branches = append(out.Branches, channelintegration.ShopeeDropoffBranch{
			ID: b.BranchID, Label: joinPlace(b.Address, b.District, b.City, b.State),
		})
	}
	return out
}
