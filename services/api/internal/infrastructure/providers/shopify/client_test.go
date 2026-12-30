package shopify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestNormalizeShopDomain_SSRFSafe(t *testing.T) {
	valid := map[string]string{
		"provio-demo":                            "provio-demo.myshopify.com",
		"PROVIO-Demo.myshopify.com":              "provio-demo.myshopify.com",
		"https://provio-demo.myshopify.com/admin": "provio-demo.myshopify.com",
	}
	for in, want := range valid {
		got, err := NormalizeShopDomain(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeShopDomain(%q) = (%q, %v), want (%q, nil)", in, got, err, want)
		}
	}

	invalid := []string{
		"",
		"127.0.0.1",
		"http://169.254.169.254/latest/meta-data",
		"evil.com",
		"sub.evil.myshopify.com",
		"provio-demo.myshopify.com:8080",
		"-bad.myshopify.com",
		"bad-.myshopify.com",
	}
	for _, in := range invalid {
		if got, err := NormalizeShopDomain(in); err == nil {
			t.Fatalf("NormalizeShopDomain(%q) unexpectedly succeeded with %q", in, got)
		}
	}
}

func TestVerifyHMACSignatures(t *testing.T) {
	secret := "shpss_test_secret_123"
	msg := "code=abc&shop=provio-demo.myshopify.com&state=xyz&timestamp=1700000000"
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg))
	sigHex := hex.EncodeToString(mac.Sum(nil))

	q, _ := url.ParseQuery(msg + "&hmac=" + sigHex)
	if !VerifyOAuthQueryHMAC(secret, q) {
		t.Fatal("expected OAuth HMAC verification to pass")
	}
	q.Set("shop", "tampered.myshopify.com")
	if VerifyOAuthQueryHMAC(secret, q) {
		t.Fatal("expected tampered OAuth query HMAC to fail")
	}

	body := []byte(`{"id":991,"name":"#1001"}`)
	wmac := hmac.New(sha256.New, []byte(secret))
	wmac.Write(body)
	wSig := base64.StdEncoding.EncodeToString(wmac.Sum(nil))
	if !VerifyWebhookHMAC(secret, body, wSig) {
		t.Fatal("expected Webhook HMAC verification to pass")
	}
	if VerifyWebhookHMAC(secret, []byte(`{"id":992}`), wSig) {
		t.Fatal("expected tampered Webhook HMAC to fail")
	}
}

func TestClientGetShopAndProducts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Shopify-Access-Token") != "shpat_live_token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/admin/api/2024-10/shop.json":
			_, _ = w.Write([]byte(`{"shop":{"id":778899,"name":"PROViO Flagship","myshopify_domain":"provio-flagship.myshopify.com","currency":"IDR","primary_location_id":551}}`))
		case "/admin/api/2024-10/products.json":
			_, _ = w.Write([]byte(`{"products":[{"id":101,"title":"Kemeja Linen","product_type":"Fashion","variants":[{"id":201,"sku":"KMJ-001","price":"159000.00","inventory_item_id":301,"inventory_quantity":18}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(Config{APIVersion: "2024-10"})
	c.baseURLOverride = srv.URL

	auth := ShopAuth{ShopDomain: "provio-flagship.myshopify.com", AccessToken: "shpat_live_token"}
	shop, err := c.GetShop(context.Background(), auth)
	if err != nil {
		t.Fatalf("GetShop error: %v", err)
	}
	if shop.ID != 778899 || shop.Name != "PROViO Flagship" || shop.PrimaryLocationID != 551 {
		t.Fatalf("unexpected shop: %+v", shop)
	}
	prods, err := c.ListProducts(context.Background(), auth, 50)
	if err != nil || len(prods) != 1 || len(prods[0].Variants) != 1 {
		t.Fatalf("ListProducts error=%v prods=%+v", err, prods)
	}
}
