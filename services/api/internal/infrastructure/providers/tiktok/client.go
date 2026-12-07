// Package tiktok implements the official TikTok Shop Partner Center Open API (v202309)
// client with HMAC-SHA256 request signing, product partial editing, and inventory updates.
package tiktok

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"sentrix/api/internal/infrastructure/netguard"
)

var tiktokCloudPolicy = netguard.PublicCloudPolicy("tiktokglobalshop.com", "tiktokapis.com", "byteoversea.com")

const DefaultBaseURL = "https://open-api.tiktokglobalshop.com"

type Config struct {
	AppKey     string
	AppSecret  string
	BaseURL    string
	HTTPClient *http.Client
}

func LoadConfigFromEnv() Config {
	base := strings.TrimSpace(os.Getenv("TIKTOK_API_BASE_URL"))
	if base == "" {
		base = DefaultBaseURL
	}
	return Config{
		AppKey:    strings.TrimSpace(os.Getenv("TIKTOK_APP_KEY")),
		AppSecret: strings.TrimSpace(os.Getenv("TIKTOK_APP_SECRET")),
		BaseURL:   strings.TrimRight(base, "/"),
	}
}

func (c Config) Configured() bool {
	return c.AppKey != "" && c.AppSecret != ""
}

type ShopAuth struct {
	ShopCipher  string
	ShopID      string
	AccessToken string
}

// ComputeSignature computes the official TikTok Shop v202309 HMAC-SHA256 signature:
//
//	sign = HMAC-SHA256(app_secret, app_secret + path + sorted(k+v excluding sign & access_token) + body + app_secret)
func ComputeSignature(appSecret, path string, query url.Values, body []byte) string {
	keys := make([]string, 0, len(query))
	for k := range query {
		if k == "sign" || k == "access_token" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	sb.WriteString(appSecret)
	sb.WriteString(path)
	for _, k := range keys {
		sb.WriteString(k)
		sb.WriteString(query.Get(k))
	}
	if len(body) > 0 {
		sb.Write(body)
	}
	sb.WriteString(appSecret)

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write([]byte(sb.String()))
	return hex.EncodeToString(mac.Sum(nil))
}

type Client struct {
	cfg    Config
	http   *http.Client
	nowUTC func() time.Time
}

func NewClient(cfg Config) *Client {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" || netguard.ValidateGatewayURL(base, tiktokCloudPolicy) != nil {
		if cfg.HTTPClient == nil {
			base = DefaultBaseURL
		}
	}
	cfg.BaseURL = base
	hc := cfg.HTTPClient
	if hc == nil {
		hc = netguard.NewHTTPClient(25*time.Second, tiktokCloudPolicy)
	}
	return &Client{
		cfg:    cfg,
		http:   hc,
		nowUTC: func() time.Time { return time.Now().UTC() },
	}
}

type apiEnvelope struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	RequestID string          `json:"request_id"`
	Data      json.RawMessage `json:"data"`
}

func (c *Client) doSignedJSON(ctx context.Context, method, path string, auth ShopAuth, extraQuery url.Values, payload any, out any) error {
	if !c.cfg.Configured() {
		return fmt.Errorf("tiktok shop partner credentials (TIKTOK_APP_KEY / TIKTOK_APP_SECRET) belum dikonfigurasi")
	}
	if strings.TrimSpace(auth.AccessToken) == "" {
		return fmt.Errorf("tiktok shop access_token kosong")
	}

	var rawBody []byte
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal tiktok payload: %w", err)
		}
		rawBody = b
	}

	q := url.Values{}
	for k, vals := range extraQuery {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	q.Set("app_key", c.cfg.AppKey)
	q.Set("timestamp", strconv.FormatInt(c.nowUTC().Unix(), 10))
	if strings.TrimSpace(auth.ShopCipher) != "" {
		q.Set("shop_cipher", strings.TrimSpace(auth.ShopCipher))
	}
	q.Set("sign", ComputeSignature(c.cfg.AppSecret, path, q, rawBody))

	endpoint := c.cfg.BaseURL + path + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tts-access-token", strings.TrimSpace(auth.AccessToken))

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("tiktok shop api %s: %w", path, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read tiktok response: %w", err)
	}
	var env apiEnvelope
	if err := json.Unmarshal(respBytes, &env); err != nil {
		return fmt.Errorf("tiktok HTTP %d: %s", resp.StatusCode, string(respBytes))
	}
	if resp.StatusCode >= 400 || env.Code != 0 {
		return fmt.Errorf("tiktok error %d (%s) [req=%s]", env.Code, env.Message, env.RequestID)
	}
	if out != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("decode tiktok data: %w", err)
		}
	}
	return nil
}

type InventoryWarehouseQty struct {
	WarehouseID string `json:"warehouse_id,omitempty"`
	Quantity    int    `json:"quantity"`
}

type InventorySKUUpdate struct {
	ID        string                  `json:"id"`
	Inventory []InventoryWarehouseQty `json:"inventory"`
}

// UpdateInventory updates available stock for one or more SKUs of a TikTok Shop product
// via POST /product/202309/products/{product_id}/inventory/update.
func (c *Client) UpdateInventory(ctx context.Context, auth ShopAuth, productID string, skus []InventorySKUUpdate) error {
	productID = strings.TrimSpace(productID)
	if productID == "" {
		return fmt.Errorf("tiktok product_id wajib diisi")
	}
	path := fmt.Sprintf("/product/202309/products/%s/inventory/update", url.PathEscape(productID))
	return c.doSignedJSON(ctx, http.MethodPost, path, auth, nil, map[string]any{"skus": skus}, nil)
}

type PartialEditSKU struct {
	ID        string      `json:"id,omitempty"`
	SellerSKU string      `json:"seller_sku,omitempty"`
	Price     *PriceInput `json:"price,omitempty"`
}

type PriceInput struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type PartialEditRequest struct {
	Title       string           `json:"title,omitempty"`
	Description string           `json:"description,omitempty"`
	SKUs        []PartialEditSKU `json:"skus,omitempty"`
}

type PartialEditResponse struct {
	ProductID string `json:"product_id"`
	SKUs      []struct {
		ID        string `json:"id"`
		SellerSKU string `json:"seller_sku"`
	} `json:"skus"`
}

// PartialEditProduct updates selected product metadata/SKUs/prices on TikTok Shop
// via POST /product/202309/products/{product_id}/partial_edit.
func (c *Client) PartialEditProduct(ctx context.Context, auth ShopAuth, productID string, req PartialEditRequest) (PartialEditResponse, error) {
	productID = strings.TrimSpace(productID)
	if productID == "" {
		return PartialEditResponse{}, fmt.Errorf("tiktok product_id wajib diisi")
	}
	path := fmt.Sprintf("/product/202309/products/%s/partial_edit", url.PathEscape(productID))
	var out PartialEditResponse
	err := c.doSignedJSON(ctx, http.MethodPost, path, auth, nil, req, &out)
	if out.ProductID == "" {
		out.ProductID = productID
	}
	return out, err
}

type ProductSearchResponse struct {
	TotalCount int `json:"total_count"`
	Products   []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		SKUs  []struct {
			ID        string `json:"id"`
			SellerSKU string `json:"seller_sku"`
		} `json:"skus"`
	} `json:"products"`
}

// SearchProducts pulls active products from TikTok Shop via POST /product/202309/products/search.
func (c *Client) SearchProducts(ctx context.Context, auth ShopAuth, pageSize int, pageToken string) (ProductSearchResponse, error) {
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 50
	}
	q := url.Values{}
	q.Set("page_size", strconv.Itoa(pageSize))
	if pageToken != "" {
		q.Set("page_token", pageToken)
	}
	var out ProductSearchResponse
	err := c.doSignedJSON(ctx, http.MethodPost, "/product/202309/products/search", auth, q, map[string]any{"status": "ACTIVATE"}, &out)
	return out, err
}
