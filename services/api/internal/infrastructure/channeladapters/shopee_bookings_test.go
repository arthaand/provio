package channeladapters

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// Shapes as Shopee returned them for a real shop (shortened).
func TestShopeeBookings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case shopee.GetBookingListPath:
			if r.URL.Query().Get("time_range_field") != "update_time" {
				t.Errorf("time_range_field = %q", r.URL.Query().Get("time_range_field"))
			}
			if r.URL.Query().Get("cursor") == "" {
				_, _ = w.Write([]byte(`{"error":"","response":{"more":true,"next_cursor":"100","booking_list":[{"booking_sn":"261230AAR6D4ASHKY2I","order_sn":"","booking_status":"PROCESSED"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"error":"","response":{"more":false,"next_cursor":"","booking_list":[{"booking_sn":"261223AAR635HWGNFPA","order_sn":"261226V9D2H46J","booking_status":"MATCHED"}]}}`))
		case shopee.GetBookingDetailPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"booking_list":[{"booking_sn":"261230AAR6D4ASHKY2I","order_sn":"","region":"id","booking_status":"PROCESSED","match_status":"MATCH_PENDING","create_time":1798643763,"update_time":1798696310,"ship_by_date":1798727434,"shipping_carrier":"SPX Hemat","recipient_address":{"name":"Surabaya NDC - Pengiriman Kilat","city":"KOTA SURABAYA"},"item_list":[{"item_id":26025855151,"item_name":"Dasi Resleting Pria","item_sku":"SKU-DASIXO4BZP","model_id":242613820284,"model_name":"01 Hitam","model_sku":"SKU-DASIXO4BZP-01HI","model_quantity_purchased":2,"image_info":{"image_url":"https://cf.shopee.co.id/file/x_tn"}}],"fulfillment_flag":"fulfilled_by_seller","pickup_done_time":0}]}}`))
		default:
			t.Errorf("unexpected call %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	signer, _ := shopee.NewSigner(1, "key")
	client, _ := shopee.NewClient(srv.URL, srv.Client(), signer)
	var api channelintegration.ShopeeBookingAPI = newShopeeSession(client, signer)
	auth := channelintegration.ShopeeShopAuth{ShopID: 7, AccessToken: "tok"}

	sns, err := api.BookingSNs(context.Background(), auth, time.Now().Add(-time.Hour), time.Now())
	if err != nil || len(sns) != 2 || sns[0] != "261230AAR6D4ASHKY2I" || sns[1] != "261223AAR635HWGNFPA" {
		t.Fatalf("sns = %v %v", sns, err)
	}
	got, err := api.Bookings(context.Background(), auth, sns[:1])
	if err != nil || len(got) != 1 {
		t.Fatalf("bookings = %+v %v", got, err)
	}
	b := got[0]
	if b.Status != "PROCESSED" || b.MatchStatus != "MATCH_PENDING" || b.Carrier != "SPX Hemat" || b.HubName != "Surabaya NDC - Pengiriman Kilat" ||
		b.HubCity != "KOTA SURABAYA" || b.ShipBy.Unix() != 1798727434 || b.BookedAt.Unix() != 1798643763 || !b.PickupDoneAt.IsZero() ||
		len(b.Items) != 1 || b.Items[0].Quantity != 2 || b.Items[0].ModelSKU != "SKU-DASIXO4BZP-01HI" || b.FulfillmentFlag != "fulfilled_by_seller" || len(b.Raw) == 0 {
		t.Fatalf("booking = %+v", b)
	}
}

// A Kilat booking ships by drop-off only (Shopee's real answer), and
// ship_booking carries the booking_sn instead of an order_sn.
func TestShopeeBookingArrange(t *testing.T) {
	var shipBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case shopee.BookingShippingParameterPath:
			if r.URL.Query().Get("booking_sn") != "261230AASCRQ7MT6FIU" {
				t.Errorf("booking_sn = %q", r.URL.Query().Get("booking_sn"))
			}
			_, _ = w.Write([]byte(`{"error":"","response":{"info_needed":{"dropoff":[]},"dropoff":{}}}`))
		case shopee.ShipBookingPath:
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &shipBody)
			_, _ = w.Write([]byte(`{"error":"","response":{}}`))
		default:
			t.Errorf("unexpected call %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	signer, _ := shopee.NewSigner(1, "key")
	client, _ := shopee.NewClient(srv.URL, srv.Client(), signer)
	var api channelintegration.ShopeeBookingAPI = newShopeeSession(client, signer)
	auth := channelintegration.ShopeeShopAuth{ShopID: 7, AccessToken: "tok"}

	opt, err := api.BookingShippingOptions(context.Background(), auth, "261230AASCRQ7MT6FIU")
	if err != nil || opt.Pickup || !opt.Dropoff || len(opt.DropoffFields) != 0 {
		t.Fatalf("options = %+v %v", opt, err)
	}
	if err := api.ShipBooking(context.Background(), auth, "261230AASCRQ7MT6FIU", channelintegration.ShopeeShipmentChoice{Method: channelintegration.ShipMethodDropoff}); err != nil {
		t.Fatal(err)
	}
	if shipBody["booking_sn"] != "261230AASCRQ7MT6FIU" || shipBody["dropoff"] == nil || shipBody["pickup"] != nil || shipBody["order_sn"] != nil {
		t.Fatalf("ship_booking body = %v", shipBody)
	}
}
