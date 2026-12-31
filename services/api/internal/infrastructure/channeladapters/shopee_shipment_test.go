package channeladapters

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

func TestShopeeShippingOptionsAndArrange(t *testing.T) {
	var shipBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case shopee.ShippingParameterPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"info_needed":{"pickup":["address_id","pickup_time_id"],"dropoff":[]},
				"pickup":{"address_list":[{"address_id":11,"address":"Jl. Merdeka 1","district":"Coblong","city":"Bandung","state":"Jawa Barat",
				"address_flag":["pickup_address"],"time_slot_list":[{"date":1798736400,"time_text":"09:00-12:00","pickup_time_id":"slot-1","flags":["recommended"]}]}]}}}`))
		case shopee.ShipOrderPath:
			raw, _ := io.ReadAll(r.Body)
			shipBody = nil
			_ = json.Unmarshal(raw, &shipBody)
			_, _ = w.Write([]byte(`{"error":"","response":{}}`))
		default:
			t.Errorf("unexpected call %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	signer, _ := shopee.NewSigner(1, "key")
	client, _ := shopee.NewClient(srv.URL, srv.Client(), signer)
	var api channelintegration.ShopeeShipmentAPI = newShopeeSession(client, signer)
	auth := channelintegration.ShopeeShopAuth{ShopID: 7, AccessToken: "tok"}

	opt, err := api.ShippingOptions(context.Background(), auth, "O1", "P1")
	if err != nil {
		t.Fatal(err)
	}
	if !opt.Pickup || !opt.Dropoff || len(opt.Addresses) != 1 || opt.Addresses[0].Label != "Jl. Merdeka 1, Coblong, Bandung, Jawa Barat" ||
		!opt.Addresses[0].PickupAddress || len(opt.Addresses[0].Slots) != 1 || !opt.Addresses[0].Slots[0].Recommended || opt.Addresses[0].Slots[0].Date.Unix() != 1798736400 {
		t.Fatalf("options = %+v", opt)
	}
	if err := api.ArrangeShipment(context.Background(), auth, "O1", "P1", channelintegration.ShopeeShipmentChoice{Method: channelintegration.ShipMethodPickup, AddressID: 11, PickupTimeID: "slot-1"}); err != nil {
		t.Fatal(err)
	}
	pickup, _ := shipBody["pickup"].(map[string]any)
	if shipBody["order_sn"] != "O1" || shipBody["package_number"] != "P1" || pickup["address_id"] != float64(11) || pickup["pickup_time_id"] != "slot-1" {
		t.Fatalf("ship_order body = %v", shipBody)
	}
	if err := api.ArrangeShipment(context.Background(), auth, "O1", "", channelintegration.ShopeeShipmentChoice{Method: channelintegration.ShipMethodDropoff}); err != nil {
		t.Fatal(err)
	}
	if _, ok := shipBody["dropoff"].(map[string]any); !ok || shipBody["pickup"] != nil || shipBody["package_number"] != nil {
		t.Fatalf("drop-off body = %v", shipBody)
	}
}

// An order that is not split: Shopee refuses the package number, and the
// shipment is arranged again without it.
func TestShopeeArrangeRetriesWithoutPackageNumber(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		if body["package_number"] != nil {
			_, _ = w.Write([]byte(`{"error":"logistics.ship_order_not_need_pacakge_number","message":"Please don't request with package_number for this unsplit order.","response":{}}`))
			return
		}
		_, _ = w.Write([]byte(`{"error":"","response":{}}`))
	}))
	defer srv.Close()
	signer, _ := shopee.NewSigner(1, "key")
	client, _ := shopee.NewClient(srv.URL, srv.Client(), signer)
	var api channelintegration.ShopeeShipmentAPI = newShopeeSession(client, signer)
	auth := channelintegration.ShopeeShopAuth{ShopID: 7, AccessToken: "tok"}

	if err := api.ArrangeShipment(context.Background(), auth, "O1", "P1", channelintegration.ShopeeShipmentChoice{Method: channelintegration.ShipMethodDropoff}); err != nil {
		t.Fatalf("arrange after retry: %v", err)
	}
	if len(bodies) != 2 || bodies[0]["package_number"] != "P1" || bodies[1]["package_number"] != nil {
		t.Fatalf("calls = %v", bodies)
	}
}
