package loopa

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSentrixProviderClientHMACAndCatalog(t *testing.T) {
	const (
		partnerID  = "LP-SENTRIX-001"
		partnerKey = "5e9c3a71d48b20f6e1a94c73b8d205f19a3e6c84d1b7f0254a8c9e3d6b1f7042"
		storeID    = "22222222-3333-4444-5555-666666666666"
	)
	fixedNow := time.Date(2026, 12, 4, 2, 0, 0, 0, time.UTC)

	httpClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("X-Sentrix-Partner-Id") != partnerID {
				t.Fatalf("missing partner_id header")
			}
			expectedSig := SignPartnerRequest(partnerKey, partnerID, r.Header.Get("X-Sentrix-Timestamp"), r.Method, r.URL.Path)
			if r.Header.Get("X-Sentrix-Signature") != expectedSig {
				t.Fatalf("signature mismatch: got %s want %s", r.Header.Get("X-Sentrix-Signature"), expectedSig)
			}

			switch r.URL.Path {
			case "/api/v1/sentrix/stores/" + storeID + "/authorize":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"meta":{"code":200,"status":"success"},"data":{"store_id":"` + storeID + `","store_name":"Loopa Demo Store","access_token":"lpsx.tok.sig","refresh_token":"lpsx.ref.sig","granted_scopes":["loopa.catalog.read"]}}`)),
				}, nil
			case "/api/v1/sentrix/stores/" + storeID + "/catalog":
				if r.Header.Get("X-Sentrix-Store-Token") != "lpsx.tok.sig" {
					t.Fatalf("missing X-Sentrix-Store-Token")
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"meta":{"code":200,"status":"success"},"data":{"store_id":"` + storeID + `","store_name":"Loopa Demo Store","total_products":1,"total_skus":1,"total_available":25,"products":[{"id":"p1","store_id":"` + storeID + `","name":"Binder A5","parent_sku":"BND-A5","status":"ACTIVE","skus":[{"id":"s1","product_id":"p1","sku_code":"BND-A5-NVY","sku_name":"Navy","price":45000,"stock":{"sku_id":"s1","store_id":"` + storeID + `","on_hand":25,"reserved":0,"available":25,"inventory_confirmed":true}}]}]}}`)),
				}, nil
			default:
				return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			}
		}),
	}

	cli, err := NewSentrixProviderClient("http://localhost:8078", partnerID, partnerKey, httpClient)
	if err != nil {
		t.Fatalf("NewSentrixProviderClient: %v", err)
	}
	cli.nowFn = func() time.Time { return fixedNow }

	grant, err := cli.AuthorizeStore(context.Background(), storeID)
	if err != nil {
		t.Fatalf("AuthorizeStore: %v", err)
	}
	if grant.StoreName != "Loopa Demo Store" || grant.AccessToken != "lpsx.tok.sig" {
		t.Fatalf("unexpected grant: %+v", grant)
	}

	cat, err := cli.GetStoreCatalog(context.Background(), storeID, grant.AccessToken)
	if err != nil {
		t.Fatalf("GetStoreCatalog: %v", err)
	}
	if cat.TotalProducts != 1 || cat.TotalAvailable != 25 || len(cat.Products) != 1 {
		t.Fatalf("unexpected catalog: %+v", cat)
	}
}
