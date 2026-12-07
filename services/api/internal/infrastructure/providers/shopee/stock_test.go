package shopee

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func validRequest() UpdateStockRequest {
	return UpdateStockRequest{
		ItemID: 1000,
		StockList: []StockItem{
			{ModelID: 0, SellerStock: []SellerStock{{LocationID: "", Stock: 5}}},
		},
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*UpdateStockRequest)
		ok     bool
	}{
		{"valid", func(*UpdateStockRequest) {}, true},
		{"item id required", func(r *UpdateStockRequest) { r.ItemID = 0 }, false},
		{"empty stock list", func(r *UpdateStockRequest) { r.StockList = nil }, false},
		{"more than 50 models", func(r *UpdateStockRequest) {
			r.StockList = make([]StockItem, 51)
			for i := range r.StockList {
				r.StockList[i] = StockItem{ModelID: int64(i + 1), SellerStock: []SellerStock{{Stock: 1}}}
			}
		}, false},
		{"repeated model id", func(r *UpdateStockRequest) {
			r.StockList = append(r.StockList, StockItem{ModelID: 0, SellerStock: []SellerStock{{Stock: 1}}})
		}, false},
		{"negative stock", func(r *UpdateStockRequest) { r.StockList[0].SellerStock[0].Stock = -1 }, false},
		{"seller_stock required", func(r *UpdateStockRequest) { r.StockList[0].SellerStock = nil }, false},
		{"repeated location", func(r *UpdateStockRequest) {
			r.StockList[0].SellerStock = []SellerStock{{LocationID: "A", Stock: 1}, {LocationID: "A", Stock: 2}}
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := validRequest()
			tc.mutate(&r)
			err := r.Validate()
			if tc.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		code, msg string
		want      ErrorClass
	}{
		{"product.error_auth", "Total stock must be more than reserved stock.", ClassStockBelowReserved},
		{"product.error_param", "Can not update item with stock less than reserved stock", ClassStockBelowReserved},
		{"product.error_in_item_promotion_nomodel_to_models", "Can't to edit item stock directly while item has models.", ClassNeedsModelID},
		{"product.error_busi", "The merchant/shop has multi warehouse, please input location id", ClassNeedsLocationID},
		{"product.error_auth", "Lack of location_id, please double check.", ClassNeedsLocationID},
		{"product.error_network", "", ClassRetryable},
		{"product.error_system_busy", "Our system is taking some time to respond", ClassRetryable},
		{"product.error_server", "Something wrong. Please try later.", ClassRetryable},
		{"product.error_item_not_found", "Item_id is not found.", ClassNotFound},
		{"product.error_busi_update_stock_failed", "Update stock failed, please check failure_list", ClassPartialFailure},
		{"product.error_item_uneditable", "Can't edit this item.", ClassBlocked},
		{"product.error_holiday_mode_change_stock", "Cannot change stock in holiday mode.", ClassBlocked},
		{"product.error_param", "Repeat model_id.", ClassInvalidRequest},
		{"product.error_xyz", "something new", ClassUnknown},
	}
	for _, tc := range cases {
		if got := Classify(tc.code, tc.msg); got != tc.want {
			t.Errorf("Classify(%q, %q) = %s, want %s", tc.code, tc.msg, got, tc.want)
		}
	}
}

const (
	testPartnerID  = int64(2009988)
	testPartnerKey = "test_partner_key_do_not_leak"
	testToken      = "shop-access-token-do-not-leak"
	testShopID     = int64(554433)
	testTimestamp  = int64(1700001234)
)

var testAuth = ShopAuth{ShopID: testShopID, AccessToken: testToken}

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return newClientFor(t, srv.URL, srv.Client())
}

func newClientFor(t *testing.T, baseURL string, hc *http.Client) *Client {
	t.Helper()
	signer, err := NewSigner(testPartnerID, testPartnerKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewClient(baseURL, hc, signer)
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return time.Unix(testTimestamp, 0) }
	return c
}

// expectedSign recomputes the signature independently of Signer.
func expectedSign(path string) string {
	mac := hmac.New(sha256.New, []byte(testPartnerKey))
	mac.Write([]byte(fmt.Sprintf("%d%s%d%s%d", testPartnerID, path, testTimestamp, testToken, testShopID)))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestUpdateStockSendsDocumentedShapeAndSignature(t *testing.T) {
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != UpdateStockPath {
			t.Errorf("method/path = %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		want := map[string]string{
			"partner_id":   fmt.Sprint(testPartnerID),
			"timestamp":    fmt.Sprint(testTimestamp),
			"shop_id":      fmt.Sprint(testShopID),
			"access_token": testToken,
			"sign":         expectedSign(UpdateStockPath),
		}
		for k, v := range want {
			if q.Get(k) != v {
				t.Errorf("query %s = %q, want %q", k, q.Get(k), v)
			}
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = io.WriteString(w, `{"error":"-","message":"-","request_id":"r1",
			"response":{"success_list":[{"model_id":0,"location_id":"-","stock":5}],"failure_list":[]}}`)
	})

	res, err := c.UpdateStock(context.Background(), testAuth, validRequest())
	if err != nil {
		t.Fatalf("UpdateStock: %v", err)
	}
	if len(res.Applied) != 1 || res.Applied[0].Stock != 5 {
		t.Fatalf("applied = %+v", res.Applied)
	}
	if gotBody["item_id"] != float64(1000) {
		t.Errorf("item_id in body = %v", gotBody["item_id"])
	}
	first := gotBody["stock_list"].([]any)[0].(map[string]any)
	if _, ok := first["model_id"]; !ok {
		t.Error("model_id must be sent even when 0")
	}
	seller := first["seller_stock"].([]any)[0].(map[string]any)
	if _, ok := seller["location_id"]; ok {
		t.Error("empty location_id must be omitted")
	}
}

func TestUpdateStockTopLevelErrorIsClassified(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"error":"product.error_item_not_found","message":"Item_id is not found.","request_id":"r2"}`)
	})
	_, err := c.UpdateStock(context.Background(), testAuth, validRequest())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("want *APIError, got %v", err)
	}
	if apiErr.Class != ClassNotFound || apiErr.Retryable() || apiErr.RequestID != "r2" {
		t.Fatalf("apiErr = %+v", apiErr)
	}
}

func TestUpdateStockPartialFailureReturnsPerModel(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"error":"product.error_busi_update_stock_failed",
			"message":"Update stock failed, please check failure_list for detailed reason","request_id":"r3",
			"response":{"success_list":[],"failure_list":[{"model_id":0,"failed_reason":"stock less than reserved"}]}}`)
	})
	res, err := c.UpdateStock(context.Background(), testAuth, validRequest())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Class != ClassPartialFailure {
		t.Fatalf("want PARTIAL_FAILURE, got %v", err)
	}
	if len(res.Failed) != 1 || res.Failed[0].FailedReason != "stock less than reserved" {
		t.Fatalf("failed = %+v", res.Failed)
	}
}

func TestUpdateStockRejectsInvalidRequestBeforeSending(t *testing.T) {
	called := false
	c := newTestClient(t, func(http.ResponseWriter, *http.Request) { called = true })
	bad := validRequest()
	bad.ItemID = 0
	if _, err := c.UpdateStock(context.Background(), testAuth, bad); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("want ErrInvalidRequest, got %v", err)
	}
	if _, err := c.UpdateStock(context.Background(), ShopAuth{ShopID: 1}, validRequest()); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("missing token: want ErrInvalidRequest, got %v", err)
	}
	if called {
		t.Fatal("invalid request must not reach the network")
	}
}

func TestNetworkFailureIsRetryableAndDoesNotLeakToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL
	srv.Close() // connection refused
	c := newClientFor(t, base, &http.Client{Timeout: time.Second})

	_, err := c.UpdateStock(context.Background(), testAuth, validRequest())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.Retryable() {
		t.Fatalf("want retryable network error, got %v", err)
	}
	for _, secret := range []string{testToken, "sign=", "access_token"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaks %q: %v", secret, err)
		}
	}
}

func TestNewClientBlocksSSRFBaseURLs(t *testing.T) {
	signer, err := NewSigner(testPartnerID, testPartnerKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, badURL := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"https://127.0.0.1:8080",
		"https://evil-attacker.example.com",
		"http://partner.shopeemobile.com",
	} {
		if _, err := NewClient(badURL, nil, signer); err == nil {
			t.Errorf("expected NewClient(%q) to be blocked by SSRF policy", badURL)
		}
	}
}

func TestHTTP429IsRetryable(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, "too many requests")
	})
	_, err := c.UpdateStock(context.Background(), testAuth, validRequest())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.Retryable() {
		t.Fatalf("want retryable 429, got %v", err)
	}
}

func TestSecretsAreNotPrinted(t *testing.T) {
	signer, _ := NewSigner(testPartnerID, testPartnerKey)
	out := fmt.Sprintf("%v %+v %#v %v %+v %#v", signer, signer, signer, testAuth, testAuth, testAuth)
	if strings.Contains(out, testPartnerKey) || strings.Contains(out, testToken) {
		t.Fatalf("formatted output leaks a secret: %s", out)
	}
}
