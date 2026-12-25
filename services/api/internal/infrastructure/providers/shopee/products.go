// Shopee Open Platform v2 Product, Model/Variation & Stock Reader.
//
// Official Shopee Open Platform v2 endpoints implemented:
//   - GET /api/v2/product/get_item_list      (v2.product.get_item_list)
//   - GET /api/v2/product/get_item_base_info (v2.product.get_item_base_info)
//   - GET /api/v2/product/get_model_list     (v2.product.get_model_list)
package shopee

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	GetItemListPath             = "/api/v2/product/get_item_list"
	GetItemBaseInfoPath         = "/api/v2/product/get_item_base_info"
	GetModelListPath            = "/api/v2/product/get_model_list"
	GetLogisticsChannelListPath = "/api/v2/logistics/get_channel_list"
	CategoryRecommendPath       = "/api/v2/product/category_recommend"
	GetCategoryPath             = "/api/v2/product/get_category"
)

type ItemIndexEntry struct {
	ItemID     int64  `json:"item_id"`
	ItemStatus string `json:"item_status"`
	UpdateTime int64  `json:"update_time"`
}

type ItemListPage struct {
	Items       []ItemIndexEntry
	TotalCount  int
	HasNextPage bool
	NextOffset  int
}

type PriceEntry struct {
	Currency      string  `json:"currency"`
	OriginalPrice float64 `json:"original_price"`
	CurrentPrice  float64 `json:"current_price"`
}

type StockSummary struct {
	TotalReservedStock  int64 `json:"total_reserved_stock"`
	TotalAvailableStock int64 `json:"total_available_stock"`
}

type SellerStockLoc struct {
	LocationID string `json:"location_id"`
	Stock      int64  `json:"stock"`
}

type StockInfoV2 struct {
	SummaryInfo StockSummary     `json:"summary_info"`
	SellerStock []SellerStockLoc `json:"seller_stock"`
	ShopeeStock []SellerStockLoc `json:"shopee_stock"`
}

// ShopeeWarehouseStock returns the total Fulfilled by Shopee (Pengiriman Kilat) stock across Shopee warehouses.
func (s StockInfoV2) ShopeeWarehouseStock() int {
	total := 0
	for _, loc := range s.ShopeeStock {
		if loc.Stock > 0 {
			total += int(loc.Stock)
		}
	}
	return total
}

// AvailableAndReserved extracts available and reserved stock from stock_info_v2.
func (s StockInfoV2) AvailableAndReserved() (available int, reserved int) {
	avail := int(s.SummaryInfo.TotalAvailableStock)
	res := int(s.SummaryInfo.TotalReservedStock)
	if avail == 0 && (len(s.SellerStock) > 0 || len(s.ShopeeStock) > 0) {
		for _, loc := range s.SellerStock {
			if loc.Stock > 0 {
				avail += int(loc.Stock)
			}
		}
		for _, loc := range s.ShopeeStock {
			if loc.Stock > 0 {
				avail += int(loc.Stock)
			}
		}
	}
	if avail < 0 {
		avail = 0
	}
	if res < 0 {
		res = 0
	}
	return avail, res
}

type ItemBaseInfo struct {
	ItemID      int64
	CategoryID  int64
	ItemName    string
	Description string
	ImageURL    string
	ImageURLs   []string
	ItemSKU     string
	ItemStatus  string
	HasModel    bool
	BrandName   string
	WeightGrams int
	Price       float64
	OrigPrice   float64
	Available       int
	Reserved        int
	ShopeeWarehouse int
	LocationID      string
}

type TierOptionImage struct {
	ImageID  string `json:"image_id,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
}

type TierOption struct {
	Option string           `json:"option"`
	Image  *TierOptionImage `json:"image,omitempty"`
}

type TierVariation struct {
	Name       string       `json:"name"`
	OptionList []TierOption `json:"option_list"`
}

type ItemTierAndModels struct {
	TierVariations []TierVariation
	Models         []ModelDetail
}

type ModelDetail struct {
	ModelID     int64
	TierIndex   []int
	ModelName   string
	ModelSKU    string
	ModelStatus string
	ImageURL    string
	Price       float64
	OrigPrice   float64
	Available       int
	Reserved        int
	ShopeeWarehouse int
	LocationID      string
}

// GetItemList fetches one page of product IDs from GET /api/v2/product/get_item_list.
func (c *Client) GetItemList(ctx context.Context, auth ShopAuth, offset, pageSize int, statuses []string) (ItemListPage, error) {
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 50
	}
	if offset < 0 {
		offset = 0
	}
	if len(statuses) == 0 {
		statuses = []string{"NORMAL", "UNLIST"}
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(offset))
	params.Set("page_size", strconv.Itoa(pageSize))
	for _, st := range statuses {
		if trimmed := strings.TrimSpace(st); trimmed != "" {
			params.Add("item_status", trimmed)
		}
	}

	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			Item        []ItemIndexEntry `json:"item"`
			TotalCount  int              `json:"total_count"`
			HasNextPage bool             `json:"has_next_page"`
			NextOffset  int              `json:"next_offset"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetItemListPath, params, &env); err != nil {
		return ItemListPage{}, err
	}
	if hasError(env.Error) {
		return ItemListPage{}, &APIError{
			Code:      normalizeCode(env.Error),
			Message:   env.Message,
			RequestID: env.RequestID,
			Class:     Classify(env.Error, env.Message),
		}
	}
	return ItemListPage{
		Items:       env.Response.Item,
		TotalCount:  env.Response.TotalCount,
		HasNextPage: env.Response.HasNextPage,
		NextOffset:  env.Response.NextOffset,
	}, nil
}

// GetItemBaseInfo fetches base product details and stock_info_v2 for up to 50 item_ids
// via GET /api/v2/product/get_item_base_info.
func (c *Client) GetItemBaseInfo(ctx context.Context, auth ShopAuth, itemIDs []int64) ([]ItemBaseInfo, error) {
	if len(itemIDs) == 0 || len(itemIDs) > 50 {
		return nil, fmt.Errorf("%w: item_id_list must contain 1..50 item_ids", ErrInvalidRequest)
	}
	strs := make([]string, len(itemIDs))
	for i, id := range itemIDs {
		strs[i] = strconv.FormatInt(id, 10)
	}
	params := url.Values{}
	params.Set("item_id_list", strings.Join(strs, ","))

	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			ItemList []struct {
				ItemID      int64           `json:"item_id"`
				CategoryID  int64           `json:"category_id"`
				ItemName    string          `json:"item_name"`
				Description string          `json:"description"`
				ItemSKU     string          `json:"item_sku"`
				ItemStatus  string          `json:"item_status"`
				HasModel    bool            `json:"has_model"`
				Weight      json.RawMessage `json:"weight"`
				Image       struct {
					ImageURLList []string `json:"image_url_list"`
				} `json:"image"`
				Brand       struct {
					OriginalBrandName string `json:"original_brand_name"`
				} `json:"brand"`
				PriceInfo   []PriceEntry `json:"price_info"`
				StockInfoV2 StockInfoV2  `json:"stock_info_v2"`
			} `json:"item_list"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetItemBaseInfoPath, params, &env); err != nil {
		return nil, err
	}
	if hasError(env.Error) {
		return nil, &APIError{
			Code:      normalizeCode(env.Error),
			Message:   env.Message,
			RequestID: env.RequestID,
			Class:     Classify(env.Error, env.Message),
		}
	}

	out := make([]ItemBaseInfo, 0, len(env.Response.ItemList))
	for _, raw := range env.Response.ItemList {
		avail, res := raw.StockInfoV2.AvailableAndReserved()
		var locID string
		if len(raw.StockInfoV2.SellerStock) > 0 {
			locID = raw.StockInfoV2.SellerStock[0].LocationID
		}
		var price, orig float64
		if len(raw.PriceInfo) > 0 {
			price = raw.PriceInfo[0].CurrentPrice
			orig = raw.PriceInfo[0].OriginalPrice
			if price <= 0 {
				price = orig
			}
		}
		var imgURLs []string
		for _, u := range raw.Image.ImageURLList {
			if t := strings.TrimSpace(u); t != "" {
				imgURLs = append(imgURLs, t)
			}
		}
		primaryImg := ""
		if len(imgURLs) > 0 {
			primaryImg = imgURLs[0]
		}
		out = append(out, ItemBaseInfo{
			ItemID:      raw.ItemID,
			CategoryID:  raw.CategoryID,
			ItemName:    strings.TrimSpace(raw.ItemName),
			Description: strings.TrimSpace(raw.Description),
			ImageURL:    primaryImg,
			ImageURLs:   imgURLs,
			ItemSKU:     strings.TrimSpace(raw.ItemSKU),
			ItemStatus:  strings.TrimSpace(raw.ItemStatus),
			HasModel:    raw.HasModel,
			BrandName:   strings.TrimSpace(raw.Brand.OriginalBrandName),
			WeightGrams: parseWeightKgToGrams(raw.Weight),
			Price:       price,
			OrigPrice:       orig,
			Available:       avail,
			Reserved:        res,
			ShopeeWarehouse: raw.StockInfoV2.ShopeeWarehouseStock(),
			LocationID:      locID,
		})
	}
	return out, nil
}

// GetModelList fetches variation/model SKUs and per-model stock_info_v2 for an item
// via GET /api/v2/product/get_model_list.
func (c *Client) GetModelList(ctx context.Context, auth ShopAuth, itemID int64) ([]ModelDetail, error) {
	res, err := c.GetItemTierAndModels(ctx, auth, itemID)
	if err != nil {
		return nil, err
	}
	return res.Models, nil
}

// GetItemTierAndModels fetches tier variations (including option image_id) and
// models (including tier_index) via GET /api/v2/product/get_model_list.
func (c *Client) GetItemTierAndModels(ctx context.Context, auth ShopAuth, itemID int64) (ItemTierAndModels, error) {
	if itemID <= 0 {
		return ItemTierAndModels{}, fmt.Errorf("%w: item_id must be positive", ErrInvalidRequest)
	}
	params := url.Values{}
	params.Set("item_id", strconv.FormatInt(itemID, 10))

	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			TierVariation []struct {
				Name       string `json:"name"`
				OptionList []struct {
					Option string `json:"option"`
					Image  struct {
						ImageID  string `json:"image_id"`
						ImageURL string `json:"image_url"`
					} `json:"image"`
				} `json:"option_list"`
			} `json:"tier_variation"`
			Model []struct {
				ModelID     int64        `json:"model_id"`
				TierIndex   []int        `json:"tier_index"`
				ModelName   string       `json:"model_name"`
				ModelSKU    string       `json:"model_sku"`
				ModelStatus string       `json:"model_status"`
				PriceInfo   []PriceEntry `json:"price_info"`
				StockInfoV2 StockInfoV2  `json:"stock_info_v2"`
			} `json:"model"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetModelListPath, params, &env); err != nil {
		return ItemTierAndModels{}, err
	}
	if hasError(env.Error) {
		return ItemTierAndModels{}, &APIError{
			Code:      normalizeCode(env.Error),
			Message:   env.Message,
			RequestID: env.RequestID,
			Class:     Classify(env.Error, env.Message),
		}
	}

	tiers := make([]TierVariation, 0, len(env.Response.TierVariation))
	for _, tv := range env.Response.TierVariation {
		opts := make([]TierOption, 0, len(tv.OptionList))
		for _, o := range tv.OptionList {
			opt := TierOption{Option: strings.TrimSpace(o.Option)}
			imgID := strings.TrimSpace(o.Image.ImageID)
			imgURL := strings.TrimSpace(o.Image.ImageURL)
			if imgID != "" || imgURL != "" {
				opt.Image = &TierOptionImage{ImageID: imgID, ImageURL: imgURL}
			}
			opts = append(opts, opt)
		}
		tiers = append(tiers, TierVariation{
			Name:       strings.TrimSpace(tv.Name),
			OptionList: opts,
		})
	}

	out := make([]ModelDetail, 0, len(env.Response.Model))
	for _, m := range env.Response.Model {
		name := strings.TrimSpace(m.ModelName)
		modelImg := ""
		if len(m.TierIndex) > 0 {
			var parts []string
			for tierPos, optIdx := range m.TierIndex {
				if tierPos < len(env.Response.TierVariation) {
					opts := env.Response.TierVariation[tierPos].OptionList
					if optIdx >= 0 && optIdx < len(opts) {
						if strings.TrimSpace(opts[optIdx].Option) != "" {
							parts = append(parts, strings.TrimSpace(opts[optIdx].Option))
						}
						if modelImg == "" && strings.TrimSpace(opts[optIdx].Image.ImageURL) != "" {
							modelImg = strings.TrimSpace(opts[optIdx].Image.ImageURL)
						}
					}
				}
			}
			if name == "" {
				name = strings.Join(parts, " / ")
			}
		}
		if name == "" {
			name = fmt.Sprintf("Model %d", m.ModelID)
		}

		avail, res := m.StockInfoV2.AvailableAndReserved()
		var locID string
		if len(m.StockInfoV2.SellerStock) > 0 {
			locID = m.StockInfoV2.SellerStock[0].LocationID
		}
		var price, orig float64
		if len(m.PriceInfo) > 0 {
			price = m.PriceInfo[0].CurrentPrice
			orig = m.PriceInfo[0].OriginalPrice
			if price <= 0 {
				price = orig
			}
		}
		out = append(out, ModelDetail{
			ModelID:     m.ModelID,
			TierIndex:   append([]int(nil), m.TierIndex...),
			ModelName:   name,
			ModelSKU:    strings.TrimSpace(m.ModelSKU),
			ModelStatus: strings.TrimSpace(m.ModelStatus),
			ImageURL:    modelImg,
			Price:       price,
			OrigPrice:       orig,
			Available:       avail,
			Reserved:        res,
			ShopeeWarehouse: m.StockInfoV2.ShopeeWarehouseStock(),
			LocationID:      locID,
		})
	}
	return ItemTierAndModels{TierVariations: tiers, Models: out}, nil
}

func parseWeightKgToGrams(raw json.RawMessage) int {
	f := parseWeightKg(raw)
	if f <= 0 {
		return 0
	}
	return int(f * 1000)
}

func parseWeightKg(raw json.RawMessage) float64 {
	if len(raw) == 0 {
		return 0
	}
	s := strings.Trim(string(raw), `" `)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return f
}

type ItemDimension struct {
	PackageLength int `json:"package_length"`
	PackageWidth  int `json:"package_width"`
	PackageHeight int `json:"package_height"`
}

type ItemBrand struct {
	BrandID           int64  `json:"brand_id"`
	OriginalBrandName string `json:"original_brand_name"`
}

type ItemPreOrder struct {
	IsPreOrder bool `json:"is_pre_order"`
	DaysToShip int  `json:"days_to_ship,omitempty"`
}

type ItemAttributeValue struct {
	ValueID           int64  `json:"value_id"`
	OriginalValueName string `json:"original_value_name,omitempty"`
	ValueUnit         string `json:"value_unit,omitempty"`
}

type ItemAttribute struct {
	AttributeID        int64                `json:"attribute_id"`
	AttributeValueList []ItemAttributeValue `json:"attribute_value_list,omitempty"`
}

type ItemLogisticSetting struct {
	LogisticID   int64   `json:"logistic_id"`
	LogisticName string  `json:"logistic_name,omitempty"`
	Enabled      bool    `json:"enabled"`
	IsFree       bool    `json:"is_free,omitempty"`
	ShippingFee  float64 `json:"shipping_fee,omitempty"`
	SizeID       int64   `json:"size_id,omitempty"`
}

type RawItemDetail struct {
	ItemID          int64
	CategoryID      int64
	ItemName        string
	Description     string
	DescriptionType string
	ItemSKU         string
	ItemStatus      string
	HasModel        bool
	WeightKg        float64
	Condition       string
	Dimension       ItemDimension
	Brand           ItemBrand
	PreOrder        ItemPreOrder
	Attributes      []ItemAttribute
	Logistics       []ItemLogisticSetting
	ImageURLs       []string
	OrigPrice       float64
	Available       int
	LocationID      string
}

// GetRawItemDetail fetches full Shopee base item metadata (category, brand,
// attributes, dimension, pre_order, logistics, images) for copying/transferring
// an existing Shopee listing to another Shopee shop.
func (c *Client) GetRawItemDetail(ctx context.Context, auth ShopAuth, itemID int64) (RawItemDetail, error) {
	if itemID <= 0 {
		return RawItemDetail{}, fmt.Errorf("%w: item_id must be positive", ErrInvalidRequest)
	}
	params := url.Values{}
	params.Set("item_id_list", strconv.FormatInt(itemID, 10))
	params.Set("need_complaint_policy", "false")
	params.Set("need_tax_info", "false")

	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			ItemList []struct {
				ItemID          int64                 `json:"item_id"`
				CategoryID      int64                 `json:"category_id"`
				ItemName        string                `json:"item_name"`
				Description     string                `json:"description"`
				DescriptionType string                `json:"description_type"`
				DescriptionInfo *struct {
					ExtendedDescription *struct {
						FieldList []struct {
							FieldType string `json:"field_type"`
							Text      string `json:"text"`
						} `json:"field_list"`
					} `json:"extended_description"`
				} `json:"description_info"`
				ItemSKU       string                `json:"item_sku"`
				ItemStatus    string                `json:"item_status"`
				HasModel      bool                  `json:"has_model"`
				Weight        json.RawMessage       `json:"weight"`
				Condition     string                `json:"condition"`
				Dimension     ItemDimension         `json:"dimension"`
				Brand         ItemBrand             `json:"brand"`
				PreOrder      ItemPreOrder          `json:"pre_order"`
				AttributeList []ItemAttribute       `json:"attribute_list"`
				LogisticInfo  []ItemLogisticSetting `json:"logistic_info"`
				Image         struct {
					ImageURLList []string `json:"image_url_list"`
				} `json:"image"`
				PriceInfo   []PriceEntry `json:"price_info"`
				StockInfoV2 StockInfoV2  `json:"stock_info_v2"`
			} `json:"item_list"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetItemBaseInfoPath, params, &env); err != nil {
		return RawItemDetail{}, err
	}
	if hasError(env.Error) {
		return RawItemDetail{}, &APIError{
			Code:      normalizeCode(env.Error),
			Message:   env.Message,
			RequestID: env.RequestID,
			Class:     Classify(env.Error, env.Message),
		}
	}
	if len(env.Response.ItemList) == 0 {
		return RawItemDetail{}, fmt.Errorf("shopee item %d not found", itemID)
	}
	raw := env.Response.ItemList[0]
	desc := strings.TrimSpace(raw.Description)
	if desc == "" && raw.DescriptionInfo != nil && raw.DescriptionInfo.ExtendedDescription != nil {
		var parts []string
		for _, f := range raw.DescriptionInfo.ExtendedDescription.FieldList {
			if strings.EqualFold(f.FieldType, "text") && strings.TrimSpace(f.Text) != "" {
				parts = append(parts, strings.TrimSpace(f.Text))
			}
		}
		desc = strings.Join(parts, "\n")
	}
	avail, _ := raw.StockInfoV2.AvailableAndReserved()
	var locID string
	if len(raw.StockInfoV2.SellerStock) > 0 {
		locID = raw.StockInfoV2.SellerStock[0].LocationID
	}
	var orig float64
	if len(raw.PriceInfo) > 0 {
		orig = raw.PriceInfo[0].OriginalPrice
		if orig <= 0 {
			orig = raw.PriceInfo[0].CurrentPrice
		}
	}
	var imgs []string
	for _, u := range raw.Image.ImageURLList {
		if t := strings.TrimSpace(u); t != "" {
			imgs = append(imgs, t)
		}
	}
	return RawItemDetail{
		ItemID:          raw.ItemID,
		CategoryID:      raw.CategoryID,
		ItemName:        strings.TrimSpace(raw.ItemName),
		Description:     desc,
		DescriptionType: strings.TrimSpace(raw.DescriptionType),
		ItemSKU:         strings.TrimSpace(raw.ItemSKU),
		ItemStatus:      strings.TrimSpace(raw.ItemStatus),
		HasModel:        raw.HasModel,
		WeightKg:        parseWeightKg(raw.Weight),
		Condition:       strings.TrimSpace(raw.Condition),
		Dimension:       raw.Dimension,
		Brand:           raw.Brand,
		PreOrder:        raw.PreOrder,
		Attributes:      raw.AttributeList,
		Logistics:       raw.LogisticInfo,
		ImageURLs:       imgs,
		OrigPrice:       orig,
		Available:       avail,
		LocationID:      locID,
	}, nil
}

type LogisticsChannel struct {
	LogisticsChannelID   int64  `json:"logistics_channel_id"`
	LogisticsChannelName string `json:"logistics_channel_name"`
	Enabled              bool   `json:"enabled"`
	MaskChannelID        int64  `json:"mask_channel_id"`
	CODEnabled           bool   `json:"cod_enabled"`
}

// GetLogisticsChannels fetches available logistics channels for the authorized shop
// via GET /api/v2/logistics/get_channel_list.
func (c *Client) GetLogisticsChannels(ctx context.Context, auth ShopAuth) ([]LogisticsChannel, error) {
	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			List []LogisticsChannel `json:"logistics_channel_list"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetLogisticsChannelListPath, url.Values{}, &env); err != nil {
		return nil, err
	}
	if hasError(env.Error) {
		return nil, &APIError{
			Code:      normalizeCode(env.Error),
			Message:   env.Message,
			RequestID: env.RequestID,
			Class:     Classify(env.Error, env.Message),
		}
	}
	return env.Response.List, nil
}

// RecommendCategory asks Shopee for the best matching leaf category IDs for an item title.
func (c *Client) RecommendCategory(ctx context.Context, auth ShopAuth, itemName string) (int64, error) {
	name := strings.TrimSpace(itemName)
	if name == "" {
		return 0, fmt.Errorf("%w: item_name is required", ErrInvalidRequest)
	}
	params := url.Values{}
	params.Set("item_name", name)
	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			CategoryID []int64 `json:"category_id"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, CategoryRecommendPath, params, &env); err != nil {
		return 0, err
	}
	if hasError(env.Error) {
		return 0, &APIError{
			Code:      normalizeCode(env.Error),
			Message:   env.Message,
			RequestID: env.RequestID,
			Class:     Classify(env.Error, env.Message),
		}
	}
	if len(env.Response.CategoryID) == 0 {
		return 0, fmt.Errorf("shopee returned no recommended category for %q", name)
	}
	return env.Response.CategoryID[0], nil
}

type CategoryEntry struct {
	CategoryID          int64  `json:"category_id"`
	ParentCategoryID    int64  `json:"parent_category_id"`
	OriginalCategoryName string `json:"original_category_name"`
	DisplayCategoryName string `json:"display_category_name"`
	HasChildren         bool   `json:"has_children"`
}

// GetCategories fetches Shopee's category list for the shop region.
func (c *Client) GetCategories(ctx context.Context, auth ShopAuth, language string) ([]CategoryEntry, error) {
	params := url.Values{}
	if strings.TrimSpace(language) != "" {
		params.Set("language", strings.TrimSpace(language))
	}
	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			CategoryList []CategoryEntry `json:"category_list"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetCategoryPath, params, &env); err != nil {
		return nil, err
	}
	if hasError(env.Error) {
		return nil, &APIError{
			Code:      normalizeCode(env.Error),
			Message:   env.Message,
			RequestID: env.RequestID,
			Class:     Classify(env.Error, env.Message),
		}
	}
	return env.Response.CategoryList, nil
}
