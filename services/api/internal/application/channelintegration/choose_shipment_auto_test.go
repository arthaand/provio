package channelintegration

import (
	"strings"
	"testing"
)

// A courier that only offers drop-off: AUTO drops off, an explicit pickup is refused with the reason.
func TestChooseShipmentDropoffOnly(t *testing.T) {
	opt := ShopeeShippingOptions{Dropoff: true, DropoffFields: []string{}}
	c, _, err := chooseShipment(opt, ArrangeShipmentRequest{Method: ShipMethodAuto})
	if err != nil || c.Method != ShipMethodDropoff {
		t.Fatalf("auto = %+v %v", c, err)
	}
	if _, _, err := chooseShipment(opt, ArrangeShipmentRequest{Method: ShipMethodPickup}); err == nil || !strings.Contains(err.Error(), "tidak menawarkan pickup") {
		t.Fatalf("pickup must be refused: %v", err)
	}
	// Pickup offered with an address: AUTO picks it up.
	opt = ShopeeShippingOptions{Pickup: true, Dropoff: true, Addresses: []ShopeePickupAddress{{ID: 7, Label: "Gudang", PickupAddress: true, Slots: []ShopeePickupSlot{{ID: "s1", Recommended: true}}}}}
	c, _, err = chooseShipment(opt, ArrangeShipmentRequest{Method: ShipMethodAuto})
	if err != nil || c.Method != ShipMethodPickup || c.AddressID != 7 || c.PickupTimeID != "s1" {
		t.Fatalf("auto with pickup = %+v %v", c, err)
	}
}
