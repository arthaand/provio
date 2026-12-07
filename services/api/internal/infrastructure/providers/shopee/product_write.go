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
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	UpdateItemPath  = "/api/v2/product/update_item"
	UpdatePricePath = "/api/v2/product/update_price"
	UpdateModelPath = "/api/v2/product/update_model"

	// MaxSKULength is the longest item_sku / model_sku SENTRIX sends to Shopee.
	MaxSKULength = 100
	// MaxModelsPerUpdate bounds one update_model call; larger items are sent in chunks.
	MaxModelsPerUpdate = 50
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
	if auth.ShopID <= 0 || strings.TrimSpace(auth.AccessToken) == "" {
		return fmt.Errorf("%w: shop id and access token are required", ErrInvalidRequest)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}

	ts := c.now().Unix()
	q := url.Values{}
	q.Set("partner_id", strconv.FormatInt(c.signer.PartnerID(), 10))
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("access_token", auth.AccessToken)
	q.Set("shop_id", strconv.FormatInt(auth.ShopID, 10))
	q.Set("sign", c.signer.SignShop(apiPath, ts, auth.AccessToken, auth.ShopID))
	endpoint := c.baseURL + apiPath + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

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
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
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

func (c *Client) UpdatePrice(ctx context.Context, auth ShopAuth, req UpdatePriceRequest) error {
	if req.ItemID <= 0 || len(req.PriceList) == 0 {
		return fmt.Errorf("%w: item_id and price_list are required", ErrInvalidRequest)
	}
	return c.postShopSigned(ctx, auth, UpdatePricePath, req)
}
