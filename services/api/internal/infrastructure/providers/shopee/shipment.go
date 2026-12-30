package shopee

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// Arranging a shipment (pickup or drop-off) for an order that is READY_TO_SHIP;
// afterwards Shopee issues the tracking number and the airway bill. Paths are
// those of the v2 logistics module; github.com/ultramcu/go-shopee v0.2.0 puts
// them under /api/v2/order/, so check them on the Shopee sandbox first.
const (
	ShippingParameterPath = "/api/v2/logistics/get_shipping_parameter"
	ShipOrderPath         = "/api/v2/logistics/ship_order"
)

// ShippingParameter is how an order may ship and what each method needs.
type ShippingParameter struct {
	InfoNeeded struct {
		Dropoff       []string `json:"dropoff"`
		Pickup        []string `json:"pickup"`
		NonIntegrated []string `json:"non_integrated"`
	} `json:"info_needed"`
	Dropoff struct {
		BranchList []DropoffBranch `json:"branch_list"`
		SlugList   []DropoffSlug   `json:"slug_list"`
	} `json:"dropoff"`
	Pickup struct {
		AddressList []PickupAddress `json:"address_list"`
	} `json:"pickup"`
}

// PickupAddress is a seller address the courier can collect from.
type PickupAddress struct {
	AddressID    int64        `json:"address_id"`
	Region       string       `json:"region"`
	State        string       `json:"state"`
	City         string       `json:"city"`
	District     string       `json:"district"`
	Town         string       `json:"town"`
	Address      string       `json:"address"`
	Zipcode      string       `json:"zipcode"`
	AddressFlag  []string     `json:"address_flag"` // default_address, pickup_address, return_address
	TimeSlotList []PickupSlot `json:"time_slot_list"`
}

// PickupSlot is a pickup time window.
type PickupSlot struct {
	Date         int64    `json:"date"` // unix seconds
	TimeText     string   `json:"time_text"`
	PickupTimeID string   `json:"pickup_time_id"`
	Flags        []string `json:"flags"` // recommended
}

// DropoffBranch is a courier branch to drop the package at.
type DropoffBranch struct {
	BranchID int64  `json:"branch_id"`
	Region   string `json:"region"`
	State    string `json:"state"`
	City     string `json:"city"`
	District string `json:"district"`
	Town     string `json:"town"`
	Address  string `json:"address"`
	Zipcode  string `json:"zipcode"`
}

// DropoffSlug is a courier for a drop-off channel that offers several.
type DropoffSlug struct {
	Slug     string `json:"slug"`
	SlugName string `json:"slug_name"`
}

// ShipPickup carries the pickup choice.
type ShipPickup struct {
	AddressID    int64  `json:"address_id,omitempty"`
	PickupTimeID string `json:"pickup_time_id,omitempty"`
}

// ShipDropoff carries the drop-off choice; empty fields are left out.
type ShipDropoff struct {
	BranchID       int64  `json:"branch_id,omitempty"`
	SenderRealName string `json:"sender_real_name,omitempty"`
	Slug           string `json:"slug,omitempty"`
}

// ShipOrderRequest arranges one package by pickup or drop-off.
type ShipOrderRequest struct {
	OrderSN       string       `json:"order_sn"`
	PackageNumber string       `json:"package_number,omitempty"`
	Pickup        *ShipPickup  `json:"pickup,omitempty"`
	Dropoff       *ShipDropoff `json:"dropoff,omitempty"`
}

// ShippingParameter returns how the order may ship.
func (l *Logistics) ShippingParameter(ctx context.Context, auth ShopAuth, orderSN, packageNumber string) (ShippingParameter, error) {
	if strings.TrimSpace(orderSN) == "" {
		return ShippingParameter{}, fmt.Errorf("%w: order_sn is required", ErrInvalidRequest)
	}
	q := url.Values{}
	q.Set("order_sn", orderSN)
	if packageNumber != "" {
		q.Set("package_number", packageNumber)
	}
	var out envelope[ShippingParameter]
	if err := l.c.doShopGET(ctx, auth, ShippingParameterPath, q, &out); err != nil {
		return ShippingParameter{}, err
	}
	return out.Response, out.err()
}

// ShipOrder arranges the shipment. Exactly one of Pickup and Dropoff is set.
func (l *Logistics) ShipOrder(ctx context.Context, auth ShopAuth, req ShipOrderRequest) error {
	if strings.TrimSpace(req.OrderSN) == "" {
		return fmt.Errorf("%w: order_sn is required", ErrInvalidRequest)
	}
	if (req.Pickup == nil) == (req.Dropoff == nil) {
		return fmt.Errorf("%w: set either pickup or dropoff", ErrInvalidRequest)
	}
	var out envelope[map[string]any]
	if err := l.post(ctx, auth, ShipOrderPath, req, &out); err != nil {
		return err
	}
	return out.err()
}
