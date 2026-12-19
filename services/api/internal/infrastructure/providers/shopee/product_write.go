// Shopee Open Platform v2 Outbound Product & Price Writer.
//
// Official Shopee Open Platform v2 endpoints implemented:
//   - POST /api/v2/product/update_item  (v2.product.update_item)
//   - POST /api/v2/product/update_price (v2.product.update_price)
//   - POST /api/v2/product/update_model (v2.product.update_model) — model_sku only
package shopee

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

const (
	UpdateItemPath          = "/api/v2/product/update_item"
	UpdatePricePath         = "/api/v2/product/update_price"
	UpdateModelPath         = "/api/v2/product/update_model"
	AddItemPath             = "/api/v2/product/add_item"
	InitTierVariationPath   = "/api/v2/product/init_tier_variation"
	UploadMediaImagePath    = "/api/v2/media_space/upload_image"
	UpdateTierVariationPath = "/api/v2/product/update_tier_variation"
	AddModelPath            = "/api/v2/product/add_model"

	// MaxSKULength is the longest item_sku / model_sku SENTRIX sends to Shopee.
	MaxSKULength = 100
	// MaxModelsPerUpdate bounds one update_model/add_model call; larger items are sent in chunks.
	MaxModelsPerUpdate = 50
	// MaxTierOptionLength is Shopee's 20-character limit per tier variation option name.
	MaxTierOptionLength = 20
	// MaxMediaUploadBytes caps image download/upload size (Shopee allows up to 10MB).
	MaxMediaUploadBytes = 10 << 20
)

type UpdateItemRequest struct {
	ItemID      int64   `json:"item_id"`
	ItemName    string  `json:"item_name,omitempty"`
	Description string  `json:"description,omitempty"`
	ItemSKU     string  `json:"item_sku,omitempty"`
	ItemStatus  string  `json:"item_status,omitempty"` // NORMAL | UNLIST
	Weight      float64 `json:"weight,omitempty"`
}

// UpdateModelItem changes one variation (model) of an item. Only model_sku is sent;
// price and stock have their own endpoints.
type UpdateModelItem struct {
	ModelID  int64  `json:"model_id"`
	ModelSKU string `json:"model_sku"`
}

type UpdateModelRequest struct {
	ItemID int64             `json:"item_id"`
	Model  []UpdateModelItem `json:"model"`
}

// Validate checks what can be checked without calling Shopee.
func (r UpdateModelRequest) Validate() error {
	if r.ItemID <= 0 {
		return fmt.Errorf("item_id must be positive")
	}
	if len(r.Model) == 0 || len(r.Model) > MaxModelsPerUpdate {
		return fmt.Errorf("model must hold 1-%d entries", MaxModelsPerUpdate)
	}
	seen := make(map[int64]bool, len(r.Model))
	for i, m := range r.Model {
		if m.ModelID <= 0 {
			return fmt.Errorf("model[%d].model_id must be positive", i)
		}
		if seen[m.ModelID] {
			return fmt.Errorf("model[%d]: repeated model_id %d", i, m.ModelID)
		}
		seen[m.ModelID] = true
		if sku := strings.TrimSpace(m.ModelSKU); sku == "" || len(sku) > MaxSKULength {
			return fmt.Errorf("model[%d].model_sku must be 1-%d characters", i, MaxSKULength)
		}
	}
	return nil
}

type UpdatePriceItem struct {
	ModelID       int64   `json:"model_id"`
	OriginalPrice float64 `json:"original_price"`
}

type UpdatePriceRequest struct {
	ItemID    int64             `json:"item_id"`
	PriceList []UpdatePriceItem `json:"price_list"`
}

func (c *Client) postShopSigned(ctx context.Context, auth ShopAuth, apiPath string, payload any) error {
	return c.postShopSignedResponse(ctx, auth, apiPath, payload, nil)
}

func (c *Client) postShopSignedResponse(ctx context.Context, auth ShopAuth, apiPath string, payload, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}
	return c.doShopSignedPost(ctx, auth, apiPath, "application/json", bytes.NewReader(body), out)
}

func (c *Client) doShopSignedPost(ctx context.Context, auth ShopAuth, apiPath, contentType string, body io.Reader, out any) error {
	if auth.ShopID <= 0 || strings.TrimSpace(auth.AccessToken) == "" {
		return fmt.Errorf("%w: shop id and access token are required", ErrInvalidRequest)
	}

	ts := c.now().Unix()
	q := url.Values{}
	q.Set("partner_id", strconv.FormatInt(c.signer.PartnerID(), 10))
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("access_token", auth.AccessToken)
	q.Set("shop_id", strconv.FormatInt(auth.ShopID, 10))
	q.Set("sign", c.signer.SignShop(apiPath, ts, auth.AccessToken, auth.ShopID))
	endpoint := c.baseURL + apiPath + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := c.http.Do(req)
	if err != nil {
		return &APIError{Code: "error_network", Message: transportMessage(err), Class: ClassRetryable}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return &APIError{Code: "error_network", Message: "reading response failed", Class: ClassRetryable}
	}

	var envelope struct {
		Error     string          `json:"error"`
		Message   string          `json:"message"`
		RequestID string          `json:"request_id"`
		Response  json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			return &APIError{Code: "http_" + strconv.Itoa(resp.StatusCode), Message: "upstream error", Class: ClassRetryable}
		}
		return &APIError{Code: "invalid_json", Message: "response is not valid JSON", Class: ClassUnknown}
	}
	if envelope.Error != "" && envelope.Error != "-" {
		return &APIError{
			Code:      envelope.Error,
			Message:   envelope.Message,
			RequestID: envelope.RequestID,
			Class:     Classify(envelope.Error, envelope.Message),
		}
	}
	if out != nil && len(envelope.Response) > 0 && string(envelope.Response) != "null" {
		if err := json.Unmarshal(envelope.Response, out); err != nil {
			return fmt.Errorf("decode response payload: %w", err)
		}
	}
	return nil
}

func (c *Client) UpdateItem(ctx context.Context, auth ShopAuth, req UpdateItemRequest) error {
	if req.ItemID <= 0 {
		return fmt.Errorf("%w: item_id must be positive", ErrInvalidRequest)
	}
	return c.postShopSigned(ctx, auth, UpdateItemPath, req)
}

// UpdateModel sets model_sku for up to MaxModelsPerUpdate models of one item.
// Shopee may accept the call yet not apply every model, so callers should confirm
// the result with GetModelList.
func (c *Client) UpdateModel(ctx context.Context, auth ShopAuth, req UpdateModelRequest) error {
	if err := req.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	return c.postShopSigned(ctx, auth, UpdateModelPath, req)
}

type AddItemImage struct {
	ImageIDList []string `json:"image_id_list"`
}

type AddItemRequest struct {
	OriginalPrice float64               `json:"original_price"`
	Description   string                `json:"description"`
	Weight        float64               `json:"weight"`
	ItemName      string                `json:"item_name"`
	ItemStatus    string                `json:"item_status,omitempty"`
	Dimension     *ItemDimension        `json:"dimension,omitempty"`
	LogisticInfo  []ItemLogisticSetting `json:"logistic_info"`
	AttributeList []ItemAttribute       `json:"attribute_list,omitempty"`
	CategoryID    int64                 `json:"category_id"`
	Image         AddItemImage          `json:"image"`
	PreOrder      *ItemPreOrder         `json:"pre_order,omitempty"`
	ItemSKU       string                `json:"item_sku,omitempty"`
	Condition     string                `json:"condition,omitempty"`
	Brand         *ItemBrand            `json:"brand,omitempty"`
	SellerStock   []SellerStock         `json:"seller_stock,omitempty"`
}

// AddItem creates a new product listing on Shopee via POST /api/v2/product/add_item
// and returns the assigned item_id.
func (c *Client) AddItem(ctx context.Context, auth ShopAuth, req AddItemRequest) (int64, error) {
	if strings.TrimSpace(req.ItemName) == "" || req.CategoryID <= 0 || len(req.Image.ImageIDList) == 0 {
		return 0, fmt.Errorf("%w: item_name, category_id, and at least one image_id are required", ErrInvalidRequest)
	}
	var out struct {
		ItemID int64 `json:"item_id"`
	}
	if err := c.postShopSignedResponse(ctx, auth, AddItemPath, req, &out); err != nil {
		return 0, err
	}
	if out.ItemID <= 0 {
		return 0, fmt.Errorf("shopee add_item returned invalid item_id %d", out.ItemID)
	}
	return out.ItemID, nil
}

type InitTierVariationRequest struct {
	ItemID        int64           `json:"item_id"`
	TierVariation []TierVariation `json:"tier_variation"`
	Model         []AddModelItem  `json:"model"`
}

// InitTierVariation initializes variation tiers and models on a newly created Shopee
// item via POST /api/v2/product/init_tier_variation.
func (c *Client) InitTierVariation(ctx context.Context, auth ShopAuth, req InitTierVariationRequest) error {
	if req.ItemID <= 0 || len(req.TierVariation) == 0 || len(req.Model) == 0 {
		return fmt.Errorf("%w: item_id, tier_variation, and model are required", ErrInvalidRequest)
	}
	return c.postShopSigned(ctx, auth, InitTierVariationPath, req)
}

func (c *Client) UpdatePrice(ctx context.Context, auth ShopAuth, req UpdatePriceRequest) error {
	if req.ItemID <= 0 || len(req.PriceList) == 0 {
		return fmt.Errorf("%w: item_id and price_list are required", ErrInvalidRequest)
	}
	return c.postShopSigned(ctx, auth, UpdatePricePath, req)
}

type TierModelLink struct {
	TierIndex []int `json:"tier_index"`
	ModelID   int64 `json:"model_id"`
}

type UpdateTierVariationRequest struct {
	ItemID        int64           `json:"item_id"`
	TierVariation []TierVariation `json:"tier_variation"`
	ModelList     []TierModelLink `json:"model_list,omitempty"`
}

// UpdateTierVariation updates an item's tier options (and optionally remaps existing models)
// via POST /api/v2/product/update_tier_variation.
func (c *Client) UpdateTierVariation(ctx context.Context, auth ShopAuth, req UpdateTierVariationRequest) error {
	if req.ItemID <= 0 || len(req.TierVariation) == 0 {
		return fmt.Errorf("%w: item_id and tier_variation are required", ErrInvalidRequest)
	}
	return c.postShopSigned(ctx, auth, UpdateTierVariationPath, req)
}

type AddModelItem struct {
	TierIndex     []int         `json:"tier_index"`
	OriginalPrice float64       `json:"original_price"`
	ModelSKU      string        `json:"model_sku"`
	SellerStock   []SellerStock `json:"seller_stock"`
}

type AddModelRequest struct {
	ItemID    int64          `json:"item_id"`
	ModelList []AddModelItem `json:"model_list"`
}

type AddedModel struct {
	ModelID     int64  `json:"model_id"`
	TierIndex   []int  `json:"tier_index"`
	ModelSKU    string `json:"model_sku"`
	ModelStatus string `json:"model_status"`
}

// AddModels creates up to MaxModelsPerUpdate new models on a tiered item via
// POST /api/v2/product/add_model and returns the assigned model IDs.
func (c *Client) AddModels(ctx context.Context, auth ShopAuth, req AddModelRequest) ([]AddedModel, error) {
	if req.ItemID <= 0 || len(req.ModelList) == 0 || len(req.ModelList) > MaxModelsPerUpdate {
		return nil, fmt.Errorf("%w: item_id must be positive and model_list must hold 1-%d entries", ErrInvalidRequest, MaxModelsPerUpdate)
	}
	var out struct {
		Model []AddedModel `json:"model"`
	}
	if err := c.postShopSignedResponse(ctx, auth, AddModelPath, req, &out); err != nil {
		return nil, err
	}
	return out.Model, nil
}

// UploadImageFromURL downloads an image and uploads it to Shopee Media Space
// (POST /api/v2/media_space/upload_image), returning the resulting image_id.
func (c *Client) UploadImageFromURL(ctx context.Context, auth ShopAuth, imageURL string) (string, error) {
	u := strings.TrimSpace(imageURL)
	if u == "" {
		return "", fmt.Errorf("%w: image_url is required", ErrInvalidRequest)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", fmt.Errorf("build image download request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("download image %s: %w", u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download image %s: http %d", u, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxMediaUploadBytes+1))
	if err != nil {
		return "", fmt.Errorf("read image %s: %w", u, err)
	}
	if len(data) == 0 || len(data) > MaxMediaUploadBytes {
		return "", fmt.Errorf("invalid image size %d bytes for %s", len(data), u)
	}
	name := path.Base(req.URL.Path)
	if name == "" || name == "." || name == "/" {
		name = "variation.jpg"
	}
	if !strings.Contains(name, ".") {
		name += ".jpg"
	}
	return c.UploadImageBytes(ctx, auth, name, data)
}

// UploadImageBytes uploads image bytes to Shopee Media Space with scene=normal
// and returns the assigned image_id.
func (c *Client) UploadImageBytes(ctx context.Context, auth ShopAuth, filename string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: image payload is empty", ErrInvalidRequest)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("image", filename)
	if err != nil {
		return "", fmt.Errorf("create multipart image field: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return "", fmt.Errorf("write multipart image: %w", err)
	}
	if err := mw.WriteField("scene", "normal"); err != nil {
		return "", fmt.Errorf("write multipart scene: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("close multipart writer: %w", err)
	}

	var out struct {
		ImageInfo struct {
			ImageID string `json:"image_id"`
		} `json:"image_info"`
	}
	if err := c.doShopSignedPost(ctx, auth, UploadMediaImagePath, mw.FormDataContentType(), &buf, &out); err != nil {
		return "", err
	}
	id := strings.TrimSpace(out.ImageInfo.ImageID)
	if id == "" {
		return "", fmt.Errorf("shopee media_space/upload_image returned empty image_id")
	}
	return id, nil
}
