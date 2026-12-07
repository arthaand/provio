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

func TestUpdateModelValidate(t *testing.T) {
	long := strings.Repeat("A", MaxSKULength+1)
	many := make([]UpdateModelItem, MaxModelsPerUpdate+1)
	for i := range many {
		many[i] = UpdateModelItem{ModelID: int64(i + 1), ModelSKU: "X"}
	}
	cases := []struct {
		name string
		req  UpdateModelRequest
		ok   bool
	}{
		{"valid", UpdateModelRequest{ItemID: 1, Model: []UpdateModelItem{{ModelID: 2, ModelSKU: "SKU-A"}}}, true},
		{"item id", UpdateModelRequest{Model: []UpdateModelItem{{ModelID: 2, ModelSKU: "SKU-A"}}}, false},
		{"empty", UpdateModelRequest{ItemID: 1}, false},
		{"too many", UpdateModelRequest{ItemID: 1, Model: many}, false},
		{"model id", UpdateModelRequest{ItemID: 1, Model: []UpdateModelItem{{ModelSKU: "SKU-A"}}}, false},
		{"repeated", UpdateModelRequest{ItemID: 1, Model: []UpdateModelItem{{ModelID: 2, ModelSKU: "A"}, {ModelID: 2, ModelSKU: "B"}}}, false},
		{"blank sku", UpdateModelRequest{ItemID: 1, Model: []UpdateModelItem{{ModelID: 2, ModelSKU: "  "}}}, false},
		{"long sku", UpdateModelRequest{ItemID: 1, Model: []UpdateModelItem{{ModelID: 2, ModelSKU: long}}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate()
			if tc.ok != (err == nil) {
				t.Fatalf("ok=%v err=%v", tc.ok, err)
			}
		})
	}
}

func TestUpdateModelSendsSignedBody(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Method != http.MethodPost || r.URL.Query().Get("sign") == "" || r.URL.Query().Get("shop_id") == "" {
			t.Errorf("unsigned or wrong method: %s %s", r.Method, r.URL.RawQuery)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"error":"","message":"","request_id":"r1","response":{}}`))
	})
	err := c.UpdateModel(context.Background(), testAuth, UpdateModelRequest{
		ItemID: 26025855151,
		Model:  []UpdateModelItem{{ModelID: 242613820284, ModelSKU: "SKU-DASIXO4BZP-01HI"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != UpdateModelPath {
		t.Fatalf("path = %s", gotPath)
	}
	models, _ := gotBody["model"].([]any)
	if gotBody["item_id"] != float64(26025855151) || len(models) != 1 {
		t.Fatalf("body = %v", gotBody)
	}
	m := models[0].(map[string]any)
	if m["model_id"] != float64(242613820284) || m["model_sku"] != "SKU-DASIXO4BZP-01HI" {
		t.Fatalf("model = %v", m)
	}
}

func TestUpdateModelSurfacesAPIError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"error":"product.error_param","message":"model_sku invalid","request_id":"r2"}`))
	})
	err := c.UpdateModel(context.Background(), testAuth, UpdateModelRequest{
		ItemID: 1, Model: []UpdateModelItem{{ModelID: 2, ModelSKU: "X"}},
	})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "product.error_param" {
		t.Fatalf("want APIError product.error_param, got %v", err)
	}
}
