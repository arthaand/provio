package channelintegration

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func pickupOptions() ShopeeShippingOptions {
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	return ShopeeShippingOptions{
		Pickup: true, Dropoff: true,
		PickupFields: []string{"address_id", "pickup_time_id"},
		Addresses: []ShopeePickupAddress{
			{ID: 1, Label: "Gudang Lama", Default: true, Slots: []ShopeePickupSlot{{ID: "old", Date: day, Text: "09:00"}}},
			{ID: 2, Label: "Gudang Utama", PickupAddress: true, Slots: []ShopeePickupSlot{
				{ID: "s1", Date: day, Text: "09:00-12:00"}, {ID: "s2", Date: day, Text: "13:00-17:00", Recommended: true},
			}},
		},
		Branches: []ShopeeDropoffBranch{{ID: 9, Label: "SPX Point Bandung"}},
	}
}

func TestChooseShipment(t *testing.T) {
	opt := pickupOptions()
	// Auto: pickup address flagged for pickup, recommended slot.
	c, detail, err := chooseShipment(opt, ArrangeShipmentRequest{})
	if err != nil || c.Method != ShipMethodPickup || c.AddressID != 2 || c.PickupTimeID != "s2" || !strings.Contains(detail, "Gudang Utama") {
		t.Fatalf("auto = %+v %q %v", c, detail, err)
	}
	// An explicit address and slot win when offered.
	c, _, err = chooseShipment(opt, ArrangeShipmentRequest{Method: "pickup", AddressID: 1, PickupTimeID: "old"})
	if err != nil || c.AddressID != 1 || c.PickupTimeID != "old" {
		t.Fatalf("explicit pickup = %+v %v", c, err)
	}
	// A slot that is not offered falls back to the recommended one.
	c, _, _ = chooseShipment(opt, ArrangeShipmentRequest{PickupTimeID: "gone"})
	if c.PickupTimeID != "s2" {
		t.Fatalf("unknown slot = %+v", c)
	}
	// Drop-off without required fields.
	c, detail, err = chooseShipment(opt, ArrangeShipmentRequest{Method: ShipMethodDropoff})
	if err != nil || c.Method != ShipMethodDropoff || c.BranchID != 0 || detail != "drop-off" {
		t.Fatalf("dropoff = %+v %q %v", c, detail, err)
	}
	// Drop-off needing a branch: given one is used, none is refused.
	opt.DropoffFields = []string{"branch_id"}
	if c, _, err = chooseShipment(opt, ArrangeShipmentRequest{Method: ShipMethodDropoff, BranchID: 9}); err != nil || c.BranchID != 9 {
		t.Fatalf("dropoff with branch = %+v %v", c, err)
	}
	if _, _, err = chooseShipment(opt, ArrangeShipmentRequest{Method: ShipMethodDropoff}); err == nil || !strings.Contains(err.Error(), "cabang") {
		t.Fatalf("dropoff without branch: %v", err)
	}
	// Only drop-off offered: auto picks it; pickup asked is refused.
	only := ShopeeShippingOptions{Dropoff: true}
	if c, _, err = chooseShipment(only, ArrangeShipmentRequest{}); err != nil || c.Method != ShipMethodDropoff {
		t.Fatalf("auto with only dropoff = %+v %v", c, err)
	}
	if _, _, err = chooseShipment(only, ArrangeShipmentRequest{Method: ShipMethodPickup}); err == nil {
		t.Fatal("pickup must be refused when not offered")
	}
	// Pickup offered but no slot left.
	noSlot := ShopeeShippingOptions{Pickup: true, PickupFields: []string{"address_id", "pickup_time_id"},
		Addresses: []ShopeePickupAddress{{ID: 3, Label: "X"}}}
	if _, _, err = chooseShipment(noSlot, ArrangeShipmentRequest{Method: ShipMethodPickup}); err == nil || !strings.Contains(err.Error(), "jadwal") {
		t.Fatalf("no slot: %v", err)
	}
}

func TestShipmentBlocked(t *testing.T) {
	ok := AirwayBillOrder{ChannelCode: "SHOPEE", Status: "READY_TO_SHIP", LogisticsStatus: "LOGISTICS_READY", ChannelAccountID: "a"}
	if r := shipmentBlocked(ok); r != "" {
		t.Fatalf("ready order blocked: %s", r)
	}
	for name, o := range map[string]AirwayBillOrder{
		"tiktok":    {ChannelCode: "TIKTOK_SHOP", Status: "READY_TO_SHIP", ChannelAccountID: "a"},
		"processed": {ChannelCode: "SHOPEE", Status: "PROCESSED", ChannelAccountID: "a"},
		"arranged":  {ChannelCode: "SHOPEE", Status: "READY_TO_SHIP", LogisticsStatus: "LOGISTICS_REQUEST_CREATED", ChannelAccountID: "a"},
		"orphan":    {ChannelCode: "SHOPEE", Status: "READY_TO_SHIP"},
	} {
		if shipmentBlocked(o) == "" {
			t.Errorf("%s must be blocked", name)
		}
	}
}

// fakeShipmentSession serves options and records arranged shipments.
type fakeShipmentSession struct {
	ShopeeSession
	opts     ShopeeShippingOptions
	refuse   map[string]error
	arranged map[string]ShopeeShipmentChoice
	reread   [][]string
}

func (f *fakeShipmentSession) ShippingOptions(context.Context, ShopeeShopAuth, string, string) (ShopeeShippingOptions, error) {
	return f.opts, nil
}

func (f *fakeShipmentSession) ArrangeShipment(_ context.Context, _ ShopeeShopAuth, sn, _ string, c ShopeeShipmentChoice) error {
	if err := f.refuse[sn]; err != nil {
		return err
	}
	if f.arranged == nil {
		f.arranged = map[string]ShopeeShipmentChoice{}
	}
	f.arranged[sn] = c
	return nil
}

func (f *fakeShipmentSession) OrdersBySN(_ context.Context, _ ShopeeShopAuth, sns []string) ([]SyncedOrderInput, string) {
	f.reread = append(f.reread, sns)
	out := make([]SyncedOrderInput, len(sns))
	for i, sn := range sns {
		out[i] = SyncedOrderInput{ExternalOrderSN: sn}
	}
	return out, ""
}

func TestArrangeShipments(t *testing.T) {
	ctx := context.Background()
	svc := NewService(ShopeeAppConfig{}, newMemRepo(), nil, nil)
	shop := &fakeShipmentSession{opts: pickupOptions(), refuse: map[string]error{"R-3": errors.New("pickup time expired")}}
	rows := []AirwayBillOrder{
		{OrderID: uuidFor(1), OrderSN: "R-1", ChannelCode: "SHOPEE", Status: "READY_TO_SHIP", LogisticsStatus: "LOGISTICS_READY", ChannelAccountID: "a"},
		{OrderID: uuidFor(2), OrderSN: "R-2", ChannelCode: "SHOPEE", Status: "PROCESSED", LogisticsStatus: "LOGISTICS_REQUEST_CREATED", ChannelAccountID: "a"},
		{OrderID: uuidFor(3), OrderSN: "R-3", ChannelCode: "SHOPEE", Status: "READY_TO_SHIP", ChannelAccountID: "a"},
		{OrderID: uuidFor(4), OrderSN: "R-4", ChannelCode: "SHOPEE", Status: "READY_TO_SHIP", ChannelAccountID: "gone"},
	}
	res := ArrangeShipmentsResult{}
	svc.arrangeOn(ctx, "m1", ArrangeShipmentRequest{}, rows,
		[]shopeeShop{{acc: StoredShopeeAccount{ChannelAccountID: "a"}, api: shop, auth: ShopeeShopAuth{ShopID: 1, AccessToken: "x"}}}, &res)

	byOrder := map[string]ArrangedShipment{}
	for _, r := range res.Results {
		byOrder[r.OrderSN] = r
	}
	if r := byOrder["R-1"]; !r.OK || r.Method != ShipMethodPickup || !strings.Contains(r.Detail, "31 Des 13:00-17:00") {
		t.Fatalf("R-1 = %+v", r)
	}
	if r := byOrder["R-2"]; r.OK || !strings.Contains(r.Detail, "Siap Dikirim") {
		t.Fatalf("R-2 = %+v", r)
	}
	if r := byOrder["R-3"]; r.OK || !strings.Contains(r.Detail, "expired") {
		t.Fatalf("R-3 = %+v", r)
	}
	if r := byOrder["R-4"]; r.OK || !strings.Contains(r.Detail, "tidak tersambung") {
		t.Fatalf("R-4 = %+v", r)
	}
	if len(shop.arranged) != 1 || shop.arranged["R-1"].PickupTimeID != "s2" {
		t.Fatalf("arranged = %+v", shop.arranged)
	}
	if len(shop.reread) != 1 || strings.Join(shop.reread[0], ",") != "R-1" {
		t.Fatalf("only arranged orders are re-read: %v", shop.reread)
	}
}

func TestArrangeShipmentsGuards(t *testing.T) {
	ctx := context.Background()
	svc := NewService(ShopeeAppConfig{}, newMemRepo(), nil, nil)
	if _, err := svc.ArrangeShopeeShipments(ctx, "m1", ArrangeShipmentRequest{OrderIDs: []string{"x"}}, AirwayBillScope{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad id: %v", err)
	}
	if _, err := svc.ArrangeShopeeShipments(ctx, "m1", ArrangeShipmentRequest{OrderIDs: []string{uuidFor(1)}, Method: "TELEPORT"}, AirwayBillScope{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad method: %v", err)
	}
	many := make([]string, MaxShipmentsPerRequest+1)
	for i := range many {
		many[i] = uuidFor(i)
	}
	if _, err := svc.ArrangeShopeeShipments(ctx, "m1", ArrangeShipmentRequest{OrderIDs: many}, AirwayBillScope{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("too many: %v", err)
	}
	reader := &fakeAirwayReader{}
	svc.WithAirwayBillOrders(reader).WithIntegrationSwitch(func() bool { return false })
	if _, err := svc.ArrangeShopeeShipments(ctx, "m1", ArrangeShipmentRequest{OrderIDs: []string{uuidFor(1)}}, AirwayBillScope{}); !errors.Is(err, ErrIntegrationDisabled) || reader.calls != 0 {
		t.Fatalf("disabled: %v", err)
	}
	if _, err := svc.ShopeeShippingOptions(ctx, "m1", uuidFor(1), AirwayBillScope{}); !errors.Is(err, ErrIntegrationDisabled) {
		t.Fatalf("options disabled: %v", err)
	}
}
