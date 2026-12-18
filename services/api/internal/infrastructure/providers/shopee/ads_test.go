package shopee

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A real get_all_cpc_ads_daily_performance answer (Shopee, Dec 2026). Note
// broad_conversions / direct_conversions are rates, not order counts.
const adsDailySample = `{"error":"","message":"","request_id":"r1","response":[
{"date":"28-11-2026","impression":90935,"clicks":4150,"ctr":0.0456,"direct_order":108,"broad_order":117,"direct_conversions":0.026,"broad_conversions":0.0282,"direct_item_sold":130,"broad_item_sold":142,"direct_gmv":4499006,"broad_gmv":4751756,"expense":644038,"cost_per_conversion":5504.6,"direct_roas":6.99,"broad_roas":7.38},
{"date":"29-11-2026","impression":87173,"clicks":3868,"ctr":0.0444,"direct_order":108,"broad_order":110,"direct_conversions":0.0279,"broad_conversions":0.0284,"direct_item_sold":139,"broad_item_sold":142,"direct_gmv":4007179,"broad_gmv":4064579,"expense":572919,"cost_per_conversion":5208.35,"direct_roas":6.99,"broad_roas":7.09}]}`

func TestGetAllCPCAdsDailyPerformance(t *testing.T) {
	var gotPath, gotStart string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotStart = r.URL.Path, r.URL.Query().Get("start_date")
		_, _ = w.Write([]byte(adsDailySample))
	}))
	defer srv.Close()
	signer, _ := NewSigner(1, "partner-key")
	c, err := NewClient(srv.URL, srv.Client(), signer)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	days, err := c.GetAllCPCAdsDailyPerformance(context.Background(), ShopAuth{ShopID: 42, AccessToken: "tok"}, from, from.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != AdsAllCPCDailyPerformancePath || gotStart != "28-11-2026" {
		t.Fatalf("request %s start %s", gotPath, gotStart)
	}
	if len(days) != 2 {
		t.Fatalf("days = %d", len(days))
	}
	d := days[0]
	if !d.Date.Equal(from) || d.Impressions != 90935 || d.Clicks != 4150 || d.Expense != 644038 ||
		d.BroadOrders != 117 || d.DirectOrders != 108 || d.BroadItemsSold != 142 || d.BroadGMV != 4751756 || d.DirectGMV != 4499006 {
		t.Fatalf("parsed %+v", d)
	}
}

func TestAdsPermissionError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"error":"error_permission","message":"no permission to call this api","request_id":"r2"}`))
	}))
	defer srv.Close()
	signer, _ := NewSigner(1, "partner-key")
	c, _ := NewClient(srv.URL, srv.Client(), signer)
	_, err := c.GetAdsTotalBalance(context.Background(), ShopAuth{ShopID: 42, AccessToken: "tok"})
	if err == nil || !IsPermissionError(err) || !strings.Contains(err.Error(), "permission") {
		t.Fatalf("want a permission error, got %v", err)
	}
}

func TestCampaignMetricsReadItemsSoldFromOrderAmount(t *testing.T) {
	m, ok := metricsFrom(map[string]any{"date": "03-12-2026", "broad_order": 5.0, "broad_order_amount": 7.0, "direct_order_amount": 6.0, "expense": 1000.0})
	if !ok || m.BroadOrders != 5 || m.BroadItemsSold != 7 || m.DirectItemSold != 6 {
		t.Fatalf("metrics = %+v", m)
	}
}

func TestAdsHourlyPerformance(t *testing.T) {
	calls := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls[r.URL.Path] = r.URL.Query().Get("performance_date") + "|" + r.URL.Query().Get("campaign_id_list")
		if r.URL.Path == AdsAllCPCHourlyPerformancePath {
			_, _ = w.Write([]byte(`{"error":"","response":[
				{"hour":0,"date":"04-12-2026","impression":900,"clicks":40,"broad_order":1,"broad_conversions":0.025,"broad_gmv":30000,"expense":5000},
				{"hour":20,"date":"04-12-2026","impression":5000,"clicks":300,"broad_order":12,"broad_conversions":0.04,"broad_gmv":400000,"expense":60000},
				{"date":"04-12-2026","clicks":7},
				{"hour":24,"date":"04-12-2026","clicks":7}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"error":"","response":[{"shop_id":42,"campaign_list":[
			{"campaign_id":11,"metrics_list":[{"hour":20,"date":"04-12-2026","clicks":90,"broad_order":4,"broad_order_amount":6}]},
			{"campaign_id":12,"metrics_list":[]}]}]}`))
	}))
	defer srv.Close()
	signer, _ := NewSigner(1, "partner-key")
	c, _ := NewClient(srv.URL, srv.Client(), signer)
	date, auth := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), ShopAuth{ShopID: 42, AccessToken: "tok"}

	hours, err := c.GetAllCPCAdsHourlyPerformance(context.Background(), auth, date)
	if err != nil {
		t.Fatal(err)
	}
	// Records without a valid hour must not land on midnight.
	if len(hours) != 2 || hours[0].Hour != 0 || hours[0].Clicks != 40 || hours[1].Hour != 20 || hours[1].BroadOrders != 12 || !hours[1].Date.Equal(date) {
		t.Fatalf("hours = %+v", hours)
	}
	camps, err := c.GetProductCampaignHourlyPerformance(context.Background(), auth, []int64{11, 12}, date)
	if err != nil {
		t.Fatal(err)
	}
	if len(camps) != 1 || len(camps[11]) != 1 || camps[11][0].Clicks != 90 || camps[11][0].BroadOrders != 4 {
		t.Fatalf("campaigns = %+v", camps)
	}
	if calls[AdsAllCPCHourlyPerformancePath] != "04-12-2026|" || calls[AdsProductCampaignHourlyPath] != "04-12-2026|11,12" {
		t.Fatalf("calls = %v", calls)
	}
}

func TestGetProductCampaignsFetchesAllAndAutoFallback(t *testing.T) {
	var queriedTypes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case AdsProductCampaignIDListPath:
			adType := r.URL.Query().Get("ad_type")
			queriedTypes = append(queriedTypes, adType)
			if adType == "all" {
				_, _ = w.Write([]byte(`{"error":"","response":{"has_next_page":false,"campaign_list":[{"ad_type":"manual","campaign_id":101}]}}`))
				return
			}
			if adType == "auto" {
				_, _ = w.Write([]byte(`{"error":"","response":{"has_next_page":false,"campaign_list":[{"ad_type":"manual","campaign_id":101},{"ad_type":"","campaign_id":202}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"error":"","response":{"has_next_page":false,"campaign_list":[]}}`))
		case AdsProductCampaignSettingPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"campaign_list":[
				{"campaign_id":101,"common_info":{"ad_name":"Produk Manual","campaign_status":"ongoing","item_id_list":[111]}},
				{"campaign_id":202,"common_info":{"ad_name":"Iklan Produk Otomatis","campaign_status":"ongoing","item_id_list":[111,222]}}
			]}}`))
		}
	}))
	defer srv.Close()

	signer, _ := NewSigner(1, "partner-key")
	c, err := NewClient(srv.URL, srv.Client(), signer)
	if err != nil {
		t.Fatal(err)
	}

	camps, err := c.GetProductCampaigns(context.Background(), ShopAuth{ShopID: 42, AccessToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(queriedTypes, ",") != "all,auto" {
		t.Fatalf("queried ad_type = %v, want [all auto]", queriedTypes)
	}
	if len(camps) != 2 {
		t.Fatalf("got %d campaigns, want 2: %+v", len(camps), camps)
	}
	if camps[0].CampaignID != 101 || camps[0].AdType != "manual" {
		t.Fatalf("first campaign = %+v", camps[0])
	}
	if camps[1].CampaignID != 202 || camps[1].AdType != "auto" || camps[1].Name != "Iklan Produk Otomatis" || len(camps[1].ItemIDs) != 2 {
		t.Fatalf("auto campaign = %+v", camps[1])
	}
}
