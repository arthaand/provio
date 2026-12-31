package channeladapters

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// fakeShopeeLogistics plays the Shopee shipping-document API:
//   - O1: thermal, READY after one PROCESSING poll;
//   - O2: only NORMAL_AIR_WAYBILL selectable, its tracking number call fails;
//   - O3: refused by get_shipping_document_parameter;
//   - O4: create says the document already exists (a reprint);
//   - O5: create refuses it;
//   - O6: task FAILED.
type fakeShopeeLogistics struct {
	// mixedChannels: the orders use different couriers, so Shopee refuses to
	// download more than one package in a file.
	mixedChannels bool
	mu            sync.Mutex
	polls         int
	created       []map[string]any
	downloads     []map[string]any
}

func (f *fakeShopeeLogistics) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var body map[string]any
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
		}
		orders := func() []map[string]any {
			var out []map[string]any
			for _, o := range body["order_list"].([]any) {
				out = append(out, o.(map[string]any))
			}
			return out
		}
		reply := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"error": "", "response": v}) }
		switch r.URL.Path {
		case shopee.TrackingNumberPath:
			if r.URL.Query().Get("order_sn") == "O2" {
				_, _ = w.Write([]byte(`{"error":"error_not_found","message":"no tracking"}`))
				return
			}
			reply(map[string]any{"tracking_number": "TRK-" + r.URL.Query().Get("order_sn")})
		case shopee.ShippingDocumentParameterPath:
			var list []map[string]any
			for _, o := range orders() {
				sn := o["order_sn"].(string)
				switch sn {
				case "O2":
					list = append(list, map[string]any{"order_sn": sn, "suggest_shipping_document_type": "NORMAL_AIR_WAYBILL", "selectable_shipping_document_type": []string{"NORMAL_AIR_WAYBILL"}})
				case "O3":
					list = append(list, map[string]any{"order_sn": sn, "fail_error": "logistics.package_not_exist", "fail_message": "package can not be found"})
				default:
					list = append(list, map[string]any{"order_sn": sn, "suggest_shipping_document_type": "NORMAL_AIR_WAYBILL", "selectable_shipping_document_type": []string{"NORMAL_AIR_WAYBILL", "THERMAL_AIR_WAYBILL"}})
				}
			}
			reply(map[string]any{"result_list": list})
		case shopee.CreateShippingDocumentPath:
			var list []map[string]any
			for _, o := range orders() {
				f.created = append(f.created, o)
				sn := o["order_sn"].(string)
				switch sn {
				case "O4":
					list = append(list, map[string]any{"order_sn": sn, "fail_error": "logistics.shipping_document_already_created", "fail_message": "already created"})
				case "O5":
					list = append(list, map[string]any{"order_sn": sn, "fail_error": "logistics.tracking_number_invalid", "fail_message": "tracking number is required"})
				default:
					list = append(list, map[string]any{"order_sn": sn})
				}
			}
			reply(map[string]any{"result_list": list})
		case shopee.ShippingDocumentResultPath:
			f.polls++
			var list []map[string]any
			for _, o := range orders() {
				sn := o["order_sn"].(string)
				status := "READY"
				switch {
				case sn == "O1" && f.polls == 1:
					status = "PROCESSING"
				case sn == "O6":
					status = "FAILED"
				}
				list = append(list, map[string]any{"order_sn": sn, "status": status, "fail_error": map[bool]string{true: "logistics.document_failed"}[status == "FAILED"]})
			}
			reply(map[string]any{"result_list": list})
		case shopee.DownloadShippingDocumentPath:
			f.downloads = append(f.downloads, body)
			if f.mixedChannels && len(orders()) > 1 {
				_, _ = w.Write([]byte(`{"error":"logistics.packages_can_not_download_together","message":"Packages can not download together. Detail: different channel_id"}`))
				return
			}
			_, _ = w.Write([]byte("%PDF-1.4 " + body["shipping_document_type"].(string)))
		default:
			t.Errorf("unexpected Shopee call %s", r.URL.Path)
		}
	}
}

func TestShopeeAirwayBillsFlow(t *testing.T) {
	fake := &fakeShopeeLogistics{}
	srv := httptest.NewServer(fake.handler(t))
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
	var slept int
	session.shopeeLogistics.sleep = func(context.Context, time.Duration) error { slept++; return nil }

	var api channelintegration.ShopeeLogisticsAPI = session
	var orders []channelintegration.ShopeeAirwayBillOrder
	for _, sn := range []string{"O1", "O2", "O3", "O4", "O5", "O6"} {
		orders = append(orders, channelintegration.ShopeeAirwayBillOrder{OrderSN: sn, PackageNumber: "P-" + sn})
	}
	out, err := api.AirwayBills(context.Background(), channelintegration.ShopeeShopAuth{ShopID: 7, AccessToken: "tok"}, orders)
	if err != nil {
		t.Fatal(err)
	}

	// One document per type: thermal (O1, O4) and normal (O2).
	if len(out.Documents) != 2 {
		t.Fatalf("documents = %+v", out.Documents)
	}
	byType := map[string]channelintegration.ShopeeAirwayBillDoc{}
	for _, d := range out.Documents {
		byType[d.DocumentType] = d
	}
	thermal, normal := byType[shopee.DocThermalAirWaybill], byType[shopee.DocNormalAirWaybill]
	if strings.Join(thermal.OrderSNs, ",") != "O1,O4" || !strings.HasPrefix(string(thermal.PDF), "%PDF") {
		t.Fatalf("thermal document = %+v", thermal)
	}
	if strings.Join(normal.OrderSNs, ",") != "O2" || string(normal.PDF) != "%PDF-1.4 NORMAL_AIR_WAYBILL" {
		t.Fatalf("normal document = %+v", normal)
	}

	reasons := map[string]string{}
	for _, f := range out.Failed {
		reasons[f.OrderSN] = f.Reason
	}
	if len(reasons) != 3 || !strings.Contains(reasons["O3"], "package can not be found") ||
		!strings.Contains(reasons["O5"], "tracking number is required") || !strings.Contains(reasons["O6"], "document_failed") {
		t.Fatalf("failures = %v", reasons)
	}

	// The tracking number goes along when Shopee has one; its failure is not fatal.
	tracking := map[string]any{}
	for _, c := range fake.created {
		tracking[c["order_sn"].(string)] = c["tracking_number"]
	}
	if tracking["O1"] != "TRK-O1" || tracking["O2"] != nil {
		t.Fatalf("tracking numbers sent = %v", tracking)
	}
	if _, asked := tracking["O3"]; asked {
		t.Fatal("an order refused by the parameter call must not be created")
	}
	if fake.polls != 2 || slept != 1 {
		t.Fatalf("polls = %d, sleeps = %d; want 2 polls with one wait", fake.polls, slept)
	}
}

func TestShopeeAirwayBillsGivesUpOnProcessing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case shopee.ShippingDocumentParameterPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"result_list":[{"order_sn":"S1","selectable_shipping_document_type":["THERMAL_AIR_WAYBILL"]}]}}`))
		case shopee.TrackingNumberPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"tracking_number":"T"}}`))
		case shopee.CreateShippingDocumentPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"result_list":[{"order_sn":"S1"}]}}`))
		case shopee.ShippingDocumentResultPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"result_list":[{"order_sn":"S1","status":"PROCESSING"}]}}`))
		default:
			t.Errorf("unexpected call %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	signer, _ := shopee.NewSigner(1, "key")
	client, _ := shopee.NewClient(srv.URL, srv.Client(), signer)
	session := newShopeeSession(client, signer)
	session.shopeeLogistics.pollFor = 0
	session.shopeeLogistics.sleep = func(context.Context, time.Duration) error { return nil }
	out, err := session.AirwayBills(context.Background(), channelintegration.ShopeeShopAuth{ShopID: 7, AccessToken: "tok"},
		[]channelintegration.ShopeeAirwayBillOrder{{OrderSN: "S1", PackageNumber: "P"}})
	if err != nil || len(out.Documents) != 0 || len(out.Failed) != 1 || !strings.Contains(out.Failed[0].Reason, "masih diproses") {
		t.Fatalf("still processing = %+v, %v", out, err)
	}
}

// Orders of different couriers: one PDF each instead of a refused batch.
func TestShopeeAirwayBillsMixedCouriers(t *testing.T) {
	fake := &fakeShopeeLogistics{mixedChannels: true}
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()
	signer, _ := shopee.NewSigner(1, "key")
	client, _ := shopee.NewClient(srv.URL, srv.Client(), signer)
	session := newShopeeSession(client, signer)
	session.shopeeLogistics.sleep = func(context.Context, time.Duration) error { return nil }

	var api channelintegration.ShopeeLogisticsAPI = session
	orders := []channelintegration.ShopeeAirwayBillOrder{{OrderSN: "O7", PackageNumber: "P7"}, {OrderSN: "O8", PackageNumber: "P8"}}
	out, err := api.AirwayBills(context.Background(), channelintegration.ShopeeShopAuth{ShopID: 7, AccessToken: "tok"}, orders)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Failed) != 0 || len(out.Documents) != 2 {
		t.Fatalf("documents = %+v, failed = %+v", out.Documents, out.Failed)
	}
	got := []string{out.Documents[0].OrderSNs[0], out.Documents[1].OrderSNs[0]}
	if strings.Join(got, ",") != "O7,O8" || !strings.HasPrefix(string(out.Documents[0].PDF), "%PDF") {
		t.Fatalf("documents = %+v", out.Documents)
	}
	if len(fake.downloads) != 3 { // the refused batch, then one per order
		t.Fatalf("downloads = %d", len(fake.downloads))
	}
}
