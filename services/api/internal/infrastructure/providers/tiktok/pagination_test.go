package tiktok

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// T1.4: SearchAllProducts follows next_page_token to the last page.
func TestSearchAllProductsFollowsPageToken(t *testing.T) {
	var tokens []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.URL.Query().Get("page_token")
		tokens = append(tokens, tok)
		next := map[string]string{"": "t2", "t2": "t3", "t3": ""}[tok]
		id := map[string]string{"": "1", "t2": "2", "t3": "3"}[tok]
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "Success", "data": map[string]any{
			"total_count": 3, "next_page_token": next,
			"products": []map[string]any{{"id": id, "title": "P" + id, "skus": []map[string]any{{"id": "s" + id, "seller_sku": "SKU-" + id}}}},
		}})
	}))
	defer srv.Close()
	cli := NewClient(Config{AppKey: "k", AppSecret: "s", BaseURL: srv.URL, HTTPClient: srv.Client()})
	res, err := cli.SearchAllProducts(context.Background(), ShopAuth{ShopID: "1", ShopCipher: "c", AccessToken: "t"})
	if err != nil || len(res.Products) != 3 || res.Products[2].ID != "3" {
		t.Fatalf("got %+v, %v", res, err)
	}
	if len(tokens) != 3 || tokens[0] != "" || tokens[1] != "t2" || tokens[2] != "t3" {
		t.Fatalf("page tokens %v", tokens)
	}
}
