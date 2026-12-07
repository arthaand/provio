package loopa

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sentrix/api/internal/ports/providers"
)

const (
	skuID       = "0197a000-0000-7000-8000-000000000001"
	internalKey = "internal-key-do-not-leak"
)

func newTestClient(t *testing.T, status int, body string) (*Client, *http.Request) {
	t.Helper()
	var seen http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = *r
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL, internalKey, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return c, &seen
}

func TestGetStockFullView(t *testing.T) {
	// Shape of Loopa's domain.Inventory (subset of fields).
	body := `{"id":"x","sku_id":"` + skuID + `","store_id":"store-9","quantity":97,"on_hand":100,
		"reserved_quantity":3,"packing_quantity":3,"reserved":6,"available_quantity":94,"available":94}`
	c, seen := newTestClient(t, http.StatusOK, body)

	got, err := c.GetStock(context.Background(), skuID)
	if err != nil {
		t.Fatalf("GetStock: %v", err)
	}
	if got.OnHand != 100 || got.Reserved != 6 || got.Available != 94 || got.StoreID != "store-9" {
		t.Fatalf("stock = %+v", got)
	}
	if seen.Method != http.MethodGet || seen.URL.Path != "/api/v1/inventory/stock/"+skuID {
		t.Errorf("request = %s %s", seen.Method, seen.URL.Path)
	}
	if seen.Header.Get("X-Internal-Key") != internalKey {
		t.Error("X-Internal-Key header missing")
	}
}

func TestGetStockUnknownIsNotZero(t *testing.T) {
	// Loopa's response for a SKU without inventory row.
	c, _ := newTestClient(t, http.StatusOK, `{"quantity":0,"available":0,"available_quantity":0}`)
	if _, err := c.GetStock(context.Background(), skuID); !errors.Is(err, providers.ErrStockUnknown) {
		t.Fatalf("want ErrStockUnknown, got %v", err)
	}
	// Public view (no privileged fields) is also not a confirmed stock.
	c, _ = newTestClient(t, http.StatusOK, `{"sku_id":"`+skuID+`","quantity":5,"available":5,"available_quantity":5}`)
	if _, err := c.GetStock(context.Background(), skuID); !errors.Is(err, providers.ErrStockUnknown) {
		t.Fatalf("public view: want ErrStockUnknown, got %v", err)
	}
}

func TestGetStockErrors(t *testing.T) {
	cases := []struct {
		status int
		want   error
	}{
		{http.StatusUnauthorized, ErrUnauthorized},
		{http.StatusInternalServerError, ErrUnavailable},
		{http.StatusBadRequest, providers.ErrStockUnknown},
	}
	for _, tc := range cases {
		c, _ := newTestClient(t, tc.status, `{"error":"x"}`)
		if _, err := c.GetStock(context.Background(), skuID); !errors.Is(err, tc.want) {
			t.Errorf("HTTP %d: want %v, got %v", tc.status, tc.want, err)
		}
	}
}

func TestGetStockRejectsResponseForOtherSKU(t *testing.T) {
	c, _ := newTestClient(t, http.StatusOK, `{"sku_id":"other","store_id":"s","on_hand":1,"reserved":0,"available":1}`)
	if _, err := c.GetStock(context.Background(), skuID); err == nil {
		t.Fatal("response for another SKU must be rejected")
	}
}

func TestTransportErrorDoesNotLeakKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL
	srv.Close()
	c, _ := NewClient(base, internalKey, nil)
	_, err := c.GetStock(context.Background(), skuID)
	if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), internalKey) {
		t.Fatalf("err = %v", err)
	}
}
