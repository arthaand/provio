package channeladapters

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// The booking airway bills use the booking endpoints with booking_list /
// booking_sn: B1 prints, B2 is refused by the parameter call.
func TestShopeeBookingAirwayBillsFlow(t *testing.T) {
	var downloads []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			if _, ok := body["order_list"]; ok {
				t.Errorf("%s got order_list, want booking_list", r.URL.Path)
			}
		}
		sns := func() []string {
			var out []string
			for _, b := range body["booking_list"].([]any) {
				out = append(out, b.(map[string]any)["booking_sn"].(string))
			}
			return out
		}
		reply := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"error": "", "response": v}) }
		switch r.URL.Path {
		case shopee.BookingTrackingNumberPath:
			reply(map[string]any{"tracking_number": "TRK-" + r.URL.Query().Get("booking_sn")})
		case shopee.BookingShippingDocumentParameterPath:
			var list []map[string]any
			for _, sn := range sns() {
				if sn == "B2" {
					list = append(list, map[string]any{"booking_sn": sn, "fail_error": "logistics.booking_not_ready", "fail_message": "not arranged"})
					continue
				}
				list = append(list, map[string]any{"booking_sn": sn, "selectable_shipping_document_type": []string{"THERMAL_AIR_WAYBILL"}})
			}
			reply(map[string]any{"result_list": list})
		case shopee.CreateBookingShippingDocumentPath:
			var list []map[string]any
			for _, b := range body["booking_list"].([]any) {
				m := b.(map[string]any)
				if m["tracking_number"] != "TRK-B1" {
					t.Errorf("create got tracking %v", m["tracking_number"])
				}
				list = append(list, map[string]any{"booking_sn": m["booking_sn"]})
			}
			reply(map[string]any{"result_list": list})
		case shopee.BookingShippingDocumentResultPath:
			var list []map[string]any
			for _, sn := range sns() {
				list = append(list, map[string]any{"booking_sn": sn, "status": "READY"})
			}
			reply(map[string]any{"result_list": list})
		case shopee.DownloadBookingShippingDocumentPath:
			downloads = append(downloads, body)
			_, _ = w.Write([]byte("%PDF-1.4 booking"))
		default:
			t.Errorf("unexpected Shopee call %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	signer, err := shopee.NewSigner(1, "key")
	if err != nil {
		t.Fatal(err)
	}
	client, err := shopee.NewClient(srv.URL, srv.Client(), signer)
	if err != nil {
		t.Fatal(err)
	}
	session := newShopeeSession(client, signer)
	session.shopeeLogistics.sleep = func(context.Context, time.Duration) error { return nil }

	var api channelintegration.ShopeeBookingLogisticsAPI = session
	out, err := api.BookingAirwayBills(context.Background(), channelintegration.ShopeeShopAuth{ShopID: 7, AccessToken: "tok"},
		[]channelintegration.ShopeeAirwayBillOrder{{OrderSN: "B1"}, {OrderSN: "B2"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Documents) != 1 || out.Documents[0].DocumentType != shopee.DocThermalAirWaybill ||
		len(out.Documents[0].OrderSNs) != 1 || out.Documents[0].OrderSNs[0] != "B1" || !strings.HasPrefix(string(out.Documents[0].PDF), "%PDF") {
		t.Fatalf("documents = %+v", out.Documents)
	}
	if len(out.Failed) != 1 || out.Failed[0].OrderSN != "B2" || !strings.Contains(out.Failed[0].Reason, "not arranged") {
		t.Fatalf("failed = %+v", out.Failed)
	}
	if len(downloads) != 1 || downloads[0]["shipping_document_type"] != shopee.DocThermalAirWaybill {
		t.Fatalf("downloads = %+v", downloads)
	}
}
