package channeladapters

import (
	"context"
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
	if err != nil {
		return channelintegration.ShopeeShippingOptions{}, shopeeErr(err)
	}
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
	return out, nil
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
	return shopeeErr(l.lg.ShipOrder(ctx, ShopeeAuth(a), req))
}
