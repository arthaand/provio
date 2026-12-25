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

func TestGetItemTierAndModelsParsesImageIDAndTierIndex(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != GetModelListPath {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
			"error": "",
			"response": {
				"tier_variation": [{
					"name": "Warna",
					"option_list": [{
						"option": "Nike Blue",
						"image": {"image_id": "img-1", "image_url": "https://cf.shopee.co.id/file/img-1"}
					}]
				}],
				"model": [{
					"model_id": 149074060940,
					"tier_index": [0],
					"model_sku": "SKU-LANTAII0KX-BLU",
					"model_status": "MODEL_NORMAL",
					"price_info": [{"original_price": 29500, "current_price": 29500}],
					"stock_info_v2": {"seller_stock": [{"location_id": "IDZ", "stock": 12}]}
				}]
			}
		}`))
	})
	res, err := c.GetItemTierAndModels(context.Background(), testAuth, 29629840112)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TierVariations) != 1 || res.TierVariations[0].OptionList[0].Image.ImageID != "img-1" {
		t.Fatalf("unexpected tiers: %+v", res.TierVariations)
	}
	if len(res.Models) != 1 || len(res.Models[0].TierIndex) != 1 || res.Models[0].TierIndex[0] != 0 || res.Models[0].LocationID != "IDZ" {
		t.Fatalf("unexpected models: %+v", res.Models)
	}
}

func TestUploadImageFromURLAndUpdateTierAndAddModels(t *testing.T) {
	var imageBase string
	var gotScene string
	var tierUpdated bool
	var addedModelsReq AddModelRequest

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file/sample":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("fake-jpeg-bytes"))
		case UploadMediaImagePath:
			if r.URL.Query().Get("sign") == "" || r.URL.Query().Get("shop_id") == "" {
				t.Errorf("upload_image missing shop sign")
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("parse multipart: %v", err)
			}
			gotScene = r.FormValue("scene")
			f, _, err := r.FormFile("image")
			if err != nil {
				t.Fatalf("missing image form file: %v", err)
			}
			_ = f.Close()
			_, _ = w.Write([]byte(`{"error":"","response":{"image_info":{"image_id":"sg-11134201-uploaded"}}}`))
		case UpdateTierVariationPath:
			tierUpdated = true
			_, _ = w.Write([]byte(`{"error":"","response":{}}`))
		case AddModelPath:
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &addedModelsReq)
			_, _ = w.Write([]byte(`{"error":"","response":{"model":[{"model_id":999001,"tier_index":[1],"model_sku":"SKU-NEW-1","model_status":"MODEL_NORMAL"}]}}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	})
	imageBase = c.baseURL

	imgID, err := c.UploadImageFromURL(context.Background(), testAuth, imageBase+"/file/sample")
	if err != nil {
		t.Fatal(err)
	}
	if imgID != "sg-11134201-uploaded" || gotScene != "normal" {
		t.Fatalf("got imgID=%q scene=%q", imgID, gotScene)
	}

	err = c.UpdateTierVariation(context.Background(), testAuth, UpdateTierVariationRequest{
		ItemID: 29629840112,
		TierVariation: []TierVariation{{
			Name: "Variasi",
			OptionList: []TierOption{
				{Option: "Nike Blue", Image: &TierOptionImage{ImageID: "existing-id"}},
				{Option: "10 tali panjang", Image: &TierOptionImage{ImageID: imgID}},
			},
		}},
		ModelList: []TierModelLink{{TierIndex: []int{0}, ModelID: 149074060940}},
	})
	if err != nil || !tierUpdated {
		t.Fatalf("UpdateTierVariation err=%v updated=%v", err, tierUpdated)
	}

	added, err := c.AddModels(context.Background(), testAuth, AddModelRequest{
		ItemID: 29629840112,
		ModelList: []AddModelItem{{
			TierIndex:     []int{1},
			OriginalPrice: 29500,
			ModelSKU:      "SKU-NEW-1",
			SellerStock:   []SellerStock{{Stock: 27}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || added[0].ModelID != 999001 || len(addedModelsReq.ModelList) != 1 {
		t.Fatalf("unexpected added models: %+v req=%+v", added, addedModelsReq)
	}
}

func TestAddItemInitTierLogisticsAndCategory(t *testing.T) {
	var addReq AddItemRequest
	var initReq InitTierVariationRequest

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case GetLogisticsChannelListPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"logistics_channel_list":[{"logistics_channel_id":80014,"logistics_channel_name":"Reguler","enabled":true,"mask_channel_id":0}]}}`))
		case CategoryRecommendPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"category_id":[100532,100533]}}`))
		case GetItemBaseInfoPath:
			_, _ = w.Write([]byte(`{"error":"","response":{"item_list":[{"item_id":777,"category_id":100532,"item_name":"Lanyard Minio","description":"Deskripsi Minio","item_sku":"SKU-M","item_status":"NORMAL","weight":"0.25","condition":"NEW","dimension":{"package_length":20,"package_width":15,"package_height":4},"brand":{"brand_id":0,"original_brand_name":"No Brand"},"image":{"image_url_list":["https://cf.shopee.co.id/file/a"]},"price_info":[{"original_price":25000,"current_price":25000}]}]}}`))
		case AddItemPath:
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &addReq)
			_, _ = w.Write([]byte(`{"error":"","response":{"item_id":888999}}`))
		case InitTierVariationPath:
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &initReq)
			_, _ = w.Write([]byte(`{"error":"","response":{}}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	})

	chans, err := c.GetLogisticsChannels(context.Background(), testAuth)
	if err != nil || len(chans) != 1 || chans[0].LogisticsChannelID != 80014 {
		t.Fatalf("GetLogisticsChannels got %+v err=%v", chans, err)
	}
	catID, err := c.RecommendCategory(context.Background(), testAuth, "Lanyard Minio")
	if err != nil || catID != 100532 {
		t.Fatalf("RecommendCategory got %d err=%v", catID, err)
	}
	rawItem, err := c.GetRawItemDetail(context.Background(), testAuth, 777)
	if err != nil || rawItem.CategoryID != 100532 || rawItem.WeightKg != 0.25 || len(rawItem.ImageURLs) != 1 {
		t.Fatalf("GetRawItemDetail got %+v err=%v", rawItem, err)
	}
	newID, err := c.AddItem(context.Background(), testAuth, AddItemRequest{
		OriginalPrice: 25000,
		Description:   "Deskripsi Minio",
		Weight:        0.25,
		ItemName:      "Lanyard Minio",
		CategoryID:    catID,
		Image:         AddItemImage{ImageIDList: []string{"img-1"}},
		LogisticInfo:  []ItemLogisticSetting{{LogisticID: 80014, Enabled: true}},
		AttributeList: []ItemAttribute{{
			AttributeID:        100061,
			AttributeValueList: []ItemAttributeValue{{ValueID: 0, OriginalValueName: "Custom"}},
		}},
		SellerStock: []SellerStock{{Stock: 10}},
	})
	if err != nil || newID != 888999 || addReq.CategoryID != 100532 {
		t.Fatalf("AddItem got id=%d req=%+v err=%v", newID, addReq, err)
	}
	rawAttrBytes, _ := json.Marshal(addReq.AttributeList)
	if !strings.Contains(string(rawAttrBytes), `"value_id":0`) {
		t.Fatalf("expected explicit value_id:0 in AttributeList JSON, got %s", string(rawAttrBytes))
	}
	err = c.InitTierVariation(context.Background(), testAuth, InitTierVariationRequest{
		ItemID: newID,
		TierVariation: []TierVariation{{
			Name:       "Warna",
			OptionList: []TierOption{{Option: "Merah", Image: &TierOptionImage{ImageID: "img-1"}}},
		}},
		Model: []AddModelItem{{
			TierIndex:     []int{0},
			OriginalPrice: 25000,
			ModelSKU:      "SKU-M-RED",
			SellerStock:   []SellerStock{{Stock: 10}},
		}},
	})
	if err != nil || initReq.ItemID != 888999 || len(initReq.Model) != 1 {
		t.Fatalf("InitTierVariation req=%+v err=%v", initReq, err)
	}
}
