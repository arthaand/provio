package tiktok

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetCategories(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != GetCategoriesPath || r.URL.Query().Get("locale") != "id-ID" || r.Header.Get("x-tts-access-token") != "tok" {
			t.Fatalf("request %s %s", r.URL.String(), r.Header.Get("x-tts-access-token"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"categories": []map[string]any{
			{"id": "600001", "parent_id": "0", "local_name": "Pakaian Pria", "is_leaf": false},
			{"id": "601226", "parent_id": "600001", "local_name": "Kaos", "is_leaf": true},
		}}})
	}))
	defer srv.Close()
	cli := NewClient(Config{AppKey: "app", AppSecret: "secret", BaseURL: srv.URL, HTTPClient: srv.Client()})
	got, err := cli.GetCategories(context.Background(), ShopAuth{ShopCipher: "c", AccessToken: "tok"}, "id-ID")
	if err != nil || len(got) != 2 || got[1].Name != "Kaos" || !got[1].IsLeaf || got[1].ParentID != "600001" {
		t.Fatalf("categories = %+v %v", got, err)
	}
}
