package shopee

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLogisticsRequestsAndEnvelope(t *testing.T) {
	var gotPath, gotQuery string
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		gotBody = nil
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &gotBody)
		}
		switch r.URL.Path {
		case TrackingNumberPath:
			_, _ = w.Write([]byte(`{"error":"","message":"","response":{"tracking_number":"SPXID0123"}}`))
		case ShippingDocumentParameterPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"result_list":[{"order_sn":"A1","package_number":"P1","suggest_shipping_document_type":"NORMAL_AIR_WAYBILL","selectable_shipping_document_type":["NORMAL_AIR_WAYBILL","THERMAL_AIR_WAYBILL"]}]}}`))
		case CreateShippingDocumentPath:
			_, _ = w.Write([]byte(`{"error":"error_param","message":"order not ready","request_id":"rq1","response":{"result_list":[]}}`))
		}
	})
	l := NewLogistics(c)
	ctx := context.Background()

	tn, err := l.TrackingNumber(ctx, testAuth, "A1", "P1")
	if err != nil || tn != "SPXID0123" || gotPath != TrackingNumberPath ||
		!strings.Contains(gotQuery, "order_sn=A1") || !strings.Contains(gotQuery, "package_number=P1") || !strings.Contains(gotQuery, "sign=") {
		t.Fatalf("tracking number = %q, %v (path %s query %s)", tn, err, gotPath, gotQuery)
	}

	params, err := l.DocumentParameters(ctx, testAuth, []DocumentOrder{{OrderSN: "A1", PackageNumber: "P1"}})
	if err != nil || len(params) != 1 || params[0].SuggestShippingDocumentType != DocNormalAirWaybill || len(params[0].SelectableShippingDocumentType) != 2 {
		t.Fatalf("parameters = %+v, %v", params, err)
	}
	list, _ := gotBody["order_list"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["package_number"] != "P1" {
		t.Fatalf("parameter body = %v", gotBody)
	}

	_, err = l.CreateDocuments(ctx, testAuth, []CreateDocumentOrder{{OrderSN: "A1", PackageNumber: "P1", TrackingNumber: "SPXID0123", ShippingDocumentType: DocThermalAirWaybill}})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.RequestID != "rq1" || !strings.Contains(apiErr.Message, "not ready") {
		t.Fatalf("create error = %v", err)
	}
	entry := gotBody["order_list"].([]any)[0].(map[string]any)
	if entry["tracking_number"] != "SPXID0123" || entry["shipping_document_type"] != DocThermalAirWaybill {
		t.Fatalf("create body = %v", gotBody)
	}

	if _, err := l.DocumentResults(ctx, testAuth, nil); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("empty batch: %v", err)
	}
	if _, err := l.DocumentResults(ctx, testAuth, make([]ResultOrder, MaxDocumentOrders+1)); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("oversized batch: %v", err)
	}
}

func TestLogisticsDownload(t *testing.T) {
	pdf := []byte("%PDF-1.4\n%fake airway bill\n")
	mode := "pdf"
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		switch mode {
		case "pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(pdf)
		case "json-error":
			_, _ = w.Write([]byte(`{"error":"logistics.shipping_document_should_print_first","message":"call create first","request_id":"rq2"}`))
		case "http-500":
			w.WriteHeader(http.StatusBadGateway)
		}
	})
	l := NewLogistics(c)
	ctx := context.Background()
	orders := []DocumentOrder{{OrderSN: "A1", PackageNumber: "P1"}}

	got, err := l.DownloadDocuments(ctx, testAuth, DocThermalAirWaybill, orders)
	if err != nil || string(got) != string(pdf) || gotBody["shipping_document_type"] != DocThermalAirWaybill {
		t.Fatalf("download = %q, %v, body %v", got, err, gotBody)
	}
	mode = "json-error"
	var apiErr *APIError
	if _, err := l.DownloadDocuments(ctx, testAuth, DocThermalAirWaybill, orders); !errors.As(err, &apiErr) || apiErr.RequestID != "rq2" {
		t.Fatalf("JSON error not surfaced: %v", err)
	}
	mode = "http-500"
	if _, err := l.DownloadDocuments(ctx, testAuth, DocThermalAirWaybill, orders); !errors.As(err, &apiErr) || !apiErr.Retryable() {
		t.Fatalf("server error should be retryable: %v", err)
	}
	if _, err := l.DownloadDocuments(ctx, ShopAuth{}, DocThermalAirWaybill, orders); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("missing auth: %v", err)
	}
}

// batch_api_all_failed comes with the reason of each order in result_list;
// those reasons are returned, not the generic top-level error.
func TestLogisticsBatchAllFailedKeepsReasons(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"batch_api_all_failed","message":"All failed, please check result_list for detail","request_id":"rq3",
			"response":{"result_list":[{"order_sn":"A1","package_number":"P1","fail_error":"logistics.package_not_ready","fail_message":"The package is not arranged yet"}]}}`))
	})
	l := NewLogistics(c)
	params, err := l.DocumentParameters(context.Background(), testAuth, []DocumentOrder{{OrderSN: "A1", PackageNumber: "P1"}})
	if err != nil || len(params) != 1 || params[0].FailMessage != "The package is not arranged yet" {
		t.Fatalf("parameters = %+v, %v", params, err)
	}
	created, err := l.CreateDocuments(context.Background(), testAuth, []CreateDocumentOrder{{OrderSN: "A1"}})
	if err != nil || len(created) != 1 || created[0].FailError != "logistics.package_not_ready" {
		t.Fatalf("create = %+v, %v", created, err)
	}
}

// Without a result_list the top-level error stays an error.
func TestLogisticsErrorWithoutResults(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"error_auth","message":"Invalid access_token","request_id":"rq4","response":{}}`))
	})
	var apiErr *APIError
	if _, err := NewLogistics(c).DocumentParameters(context.Background(), testAuth, []DocumentOrder{{OrderSN: "A1"}}); !errors.As(err, &apiErr) || apiErr.Code != "error_auth" {
		t.Fatalf("auth error = %v", err)
	}
}

func TestShippingParameterAndShipOrder(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			gotBody = nil
			_ = json.Unmarshal(raw, &gotBody)
		}
		switch r.URL.Path {
		case ShippingParameterPath:
			if r.URL.Query().Get("order_sn") != "A1" {
				t.Errorf("order_sn = %q", r.URL.Query().Get("order_sn"))
			}
			_, _ = w.Write([]byte(`{"error":"","response":{"info_needed":{"pickup":["address_id","pickup_time_id"],"dropoff":[]},
				"pickup":{"address_list":[{"address_id":11,"city":"Bandung","address":"Jl. A","address_flag":["default_address","pickup_address"],
				"time_slot_list":[{"date":1798736400,"time_text":"09:00-12:00","pickup_time_id":"slot-1","flags":["recommended"]}]}]},
				"dropoff":{"branch_list":[{"branch_id":5,"city":"Bandung","address":"SPX Point"}]}}}`))
		case ShipOrderPath:
			if gotBody["order_sn"] == "BAD" {
				_, _ = w.Write([]byte(`{"error":"logistics.ship_order_failed","message":"pickup time expired","request_id":"rq5"}`))
				return
			}
			_, _ = w.Write([]byte(`{"error":"","response":{}}`))
		}
	})
	l := NewLogistics(c)
	ctx := context.Background()
	p, err := l.ShippingParameter(ctx, testAuth, "A1", "P1")
	if err != nil || len(p.InfoNeeded.Pickup) != 2 || len(p.Pickup.AddressList) != 1 ||
		p.Pickup.AddressList[0].TimeSlotList[0].PickupTimeID != "slot-1" || p.Dropoff.BranchList[0].BranchID != 5 {
		t.Fatalf("parameter = %+v, %v", p, err)
	}
	if err := l.ShipOrder(ctx, testAuth, ShipOrderRequest{OrderSN: "A1", PackageNumber: "P1", Pickup: &ShipPickup{AddressID: 11, PickupTimeID: "slot-1"}}); err != nil {
		t.Fatal(err)
	}
	pickup, _ := gotBody["pickup"].(map[string]any)
	if gotPath != ShipOrderPath || gotBody["package_number"] != "P1" || pickup["pickup_time_id"] != "slot-1" || gotBody["dropoff"] != nil {
		t.Fatalf("ship body = %v", gotBody)
	}
	if err := l.ShipOrder(ctx, testAuth, ShipOrderRequest{OrderSN: "A1", Dropoff: &ShipDropoff{}}); err != nil || gotBody["dropoff"] == nil {
		t.Fatalf("empty dropoff must be sent as an object: %v, %v", err, gotBody)
	}
	var apiErr *APIError
	if err := l.ShipOrder(ctx, testAuth, ShipOrderRequest{OrderSN: "BAD", Dropoff: &ShipDropoff{}}); !errors.As(err, &apiErr) || !strings.Contains(apiErr.Message, "expired") {
		t.Fatalf("ship error = %v", err)
	}
	if err := l.ShipOrder(ctx, testAuth, ShipOrderRequest{OrderSN: "A1"}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("neither method: %v", err)
	}
	if err := l.ShipOrder(ctx, testAuth, ShipOrderRequest{OrderSN: "A1", Pickup: &ShipPickup{}, Dropoff: &ShipDropoff{}}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("both methods: %v", err)
	}
}
