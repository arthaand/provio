package tiktok

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestComputeSignatureAndUpdateInventory(t *testing.T) {
	q := url.Values{
		"app_key":     {"app-123"},
		"timestamp":   {"1700000000"},
		"shop_cipher": {"cipher-xyz"},
		"sign":        {"ignored"},
	}
	body := []byte(`{"skus":[{"id":"sku-1","inventory":[{"quantity":25}]}]}`)
	sig1 := ComputeSignature("secret-abc", "/product/202309/products/99/inventory/update", q, body)
	sig2 := ComputeSignature("secret-abc", "/product/202309/products/99/inventory/update", q, body)
	if sig1 == "" || sig1 != sig2 {
		t.Fatalf("expected deterministic non-empty signature, got %q vs %q", sig1, sig2)
	}

	var receivedPath, receivedToken, receivedSign string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		receivedToken = r.Header.Get("x-tts-access-token")
		raw, _ := io.ReadAll(r.Body)
		expected := ComputeSignature("secret-abc", r.URL.Path, r.URL.Query(), raw)
		receivedSign = r.URL.Query().Get("sign")
		if receivedSign != expected {
			t.Errorf("signature mismatch: got %s want %s", receivedSign, expected)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "Success", "data": map[string]any{}})
	}))
	defer srv.Close()

	cli := NewClient(Config{
		AppKey:     "app-123",
		AppSecret:  "secret-abc",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	cli.nowUTC = func() time.Time { return time.Unix(1700000000, 0).UTC() }

	err := cli.UpdateInventory(context.Background(), ShopAuth{
		ShopID:      "shop-1",
		ShopCipher:  "cipher-xyz",
		AccessToken: "tts-token-999",
	}, "1729384", []InventorySKUUpdate{{ID: "sku-1", Inventory: []InventoryWarehouseQty{{Quantity: 42}}}})
	if err != nil {
		t.Fatalf("UpdateInventory failed: %v", err)
	}
	if receivedPath != "/product/202309/products/1729384/inventory/update" {
		t.Fatalf("unexpected path: %s", receivedPath)
	}
	if receivedToken != "tts-token-999" {
		t.Fatalf("unexpected token: %s", receivedToken)
	}
}
