package tokopedia

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchClientTokenAndUpdateStockOnly(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Errorf("missing Basic auth header")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "tokopedia-oauth-token",
			"expires_in":   3600,
		})
	})
	mux.HandleFunc("/inventory/v1/fs/15001/stock/update", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tokopedia-oauth-token" {
			t.Errorf("unexpected bearer: %s", r.Header.Get("Authorization"))
		}
		if r.URL.Query().Get("shop_id") != "889900" {
			t.Errorf("unexpected shop_id: %s", r.URL.Query().Get("shop_id"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"header": map[string]any{"process_time": 0.01, "messages": "OK"},
			"data":   map[string]any{"failed_rows_data": []any{}},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cli := NewClient(Config{
		FSID:         15001,
		ClientID:     "cid",
		ClientSecret: "csec",
		BaseURL:      srv.URL,
		AccountsURL:  srv.URL,
		HTTPClient:   srv.Client(),
	})

	if err := cli.UpdateStockOnly(context.Background(), ShopAuth{ShopID: "889900"}, []StockUpdateItem{
		{ProductID: 100200, SKU: "SKU-01", NewStock: 18},
	}); err != nil {
		t.Fatalf("UpdateStockOnly failed: %v", err)
	}
}
