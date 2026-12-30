// Package tokopedia implements the official Tokopedia Seller API (Fulfillment Service / fs_id)
// OAuth2 client for catalog discovery, product metadata/price updates, and stock synchronization.
package tokopedia

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/netguard"

	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

var tokopediaCloudPolicy = netguard.PublicCloudPolicy("tokopedia.net", "tokopedia.com")

const (
	DefaultBaseURL     = "https://fs.tokopedia.net"
	DefaultAccountsURL = "https://accounts.tokopedia.com"
)

type Config struct {
	FSID         int64
	ClientID     string
	ClientSecret string
	BaseURL      string
	AccountsURL  string
	HTTPClient   *http.Client
}

func LoadConfigFromEnv() Config {
	fsID, _ := strconv.ParseInt(strings.TrimSpace(os.Getenv("TOKOPEDIA_FS_ID")), 10, 64)
	base := strings.TrimSpace(os.Getenv("TOKOPEDIA_API_BASE_URL"))
	if base == "" {
		base = DefaultBaseURL
	}
	acc := strings.TrimSpace(os.Getenv("TOKOPEDIA_ACCOUNTS_URL"))
	if acc == "" {
		acc = DefaultAccountsURL
	}
	return Config{
		FSID:         fsID,
		ClientID:     strings.TrimSpace(os.Getenv("TOKOPEDIA_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("TOKOPEDIA_CLIENT_SECRET")),
		BaseURL:      strings.TrimRight(base, "/"),
		AccountsURL:  strings.TrimRight(acc, "/"),
	}
}

func (c Config) Configured() bool {
	return c.FSID > 0 && c.ClientID != "" && c.ClientSecret != ""
}

type ShopAuth struct {
	ShopID      string
	AccessToken string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" || (cfg.HTTPClient == nil && netguard.ValidateGatewayURL(cfg.BaseURL, tokopediaCloudPolicy) != nil) {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.AccountsURL == "" || (cfg.HTTPClient == nil && netguard.ValidateGatewayURL(cfg.AccountsURL, tokopediaCloudPolicy) != nil) {
		cfg.AccountsURL = DefaultAccountsURL
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = netguard.NewHTTPClient(25*time.Second, tokopediaCloudPolicy)
	}
	return &Client{cfg: cfg, http: marketplaceguard.WrapClient(hc)}
}

// FetchClientToken exchanges client_id + client_secret via OAuth2 client_credentials.
func (c *Client) FetchClientToken(ctx context.Context) (string, time.Duration, error) {
	if !c.cfg.Configured() {
		return "", 0, fmt.Errorf("tokopedia partner credentials (TOKOPEDIA_FS_ID / TOKOPEDIA_CLIENT_ID / TOKOPEDIA_CLIENT_SECRET) belum dikonfigurasi")
	}
	endpoint := c.cfg.AccountsURL + "/token?grant_type=client_credentials"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return "", 0, err
	}
	basic := base64.StdEncoding.EncodeToString([]byte(c.cfg.ClientID + ":" + c.cfg.ClientSecret))
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("Content-Length", "0")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("tokopedia token exchange: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return "", 0, fmt.Errorf("tokopedia token HTTP %d: %s", resp.StatusCode, string(body))
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", 0, err
	}
	if parsed.AccessToken == "" {
		return "", 0, fmt.Errorf("tokopedia token kosong (%s)", parsed.Error)
	}
	return parsed.AccessToken, time.Duration(max(60, parsed.ExpiresIn)) * time.Second, nil
}

type apiEnvelope struct {
	Header struct {
		ProcessTime float64 `json:"process_time"`
		Messages    string  `json:"messages"`
		Reason      string  `json:"reason"`
		ErrorCode   string  `json:"error_code"`
	} `json:"header"`
	Data json.RawMessage `json:"data"`
}

func (c *Client) resolveBearer(ctx context.Context, auth ShopAuth) (string, error) {
	if tok := strings.TrimSpace(auth.AccessToken); tok != "" {
		return tok, nil
	}
	tok, _, err := c.FetchClientToken(ctx)
	return tok, err
}

func (c *Client) doJSON(ctx context.Context, method, pathWithQuery string, auth ShopAuth, payload any, out any) error {
	if c.cfg.FSID <= 0 {
		return fmt.Errorf("tokopedia fs_id (TOKOPEDIA_FS_ID) belum dikonfigurasi")
	}
	bearer, err := c.resolveBearer(ctx, auth)
	if err != nil {
		return err
	}
	var raw []byte
	if payload != nil {
		b, mErr := json.Marshal(payload)
		if mErr != nil {
			return mErr
		}
		raw = b
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+pathWithQuery, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("tokopedia api %s: %w", pathWithQuery, err)
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	var env apiEnvelope
	if err := json.Unmarshal(respBytes, &env); err != nil {
		return fmt.Errorf("tokopedia HTTP %d: %s", resp.StatusCode, string(respBytes))
	}
	if resp.StatusCode >= 400 || env.Header.ErrorCode != "" {
		return fmt.Errorf("tokopedia error %s: %s (%s)", env.Header.ErrorCode, env.Header.Messages, env.Header.Reason)
	}
	if out != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("decode tokopedia data: %w", err)
		}
	}
	return nil
}

type StockUpdateItem struct {
	ProductID int64  `json:"product_id,omitempty"`
	SKU       string `json:"sku,omitempty"`
	NewStock  int    `json:"new_stock"`
}

// UpdateStockOnly updates stock on Tokopedia via POST /inventory/v1/fs/{fs_id}/stock/update?shop_id={shop_id}.
func (c *Client) UpdateStockOnly(ctx context.Context, auth ShopAuth, items []StockUpdateItem) error {
	if strings.TrimSpace(auth.ShopID) == "" {
		return fmt.Errorf("tokopedia shop_id wajib diisi")
	}
	path := fmt.Sprintf("/inventory/v1/fs/%d/stock/update?shop_id=%s", c.cfg.FSID, url.QueryEscape(strings.TrimSpace(auth.ShopID)))
	var data struct {
		FailedRowsData []struct {
			ProductID int64  `json:"product_id"`
			SKU       string `json:"sku"`
			Message   string `json:"message"`
		} `json:"failed_rows_data"`
	}
	if err := c.doJSON(ctx, http.MethodPost, path, auth, items, &data); err != nil {
		return err
	}
	if len(data.FailedRowsData) > 0 {
		f := data.FailedRowsData[0]
		return fmt.Errorf("tokopedia tolak update stok SKU %s (id=%d): %s", f.SKU, f.ProductID, f.Message)
	}
	return nil
}

type PriceUpdateItem struct {
	ProductID int64   `json:"product_id,omitempty"`
	SKU       string  `json:"sku,omitempty"`
	NewPrice  float64 `json:"new_price"`
}

// UpdatePriceOnly updates selling prices via POST /inventory/v1/fs/{fs_id}/price/update?shop_id={shop_id}.
func (c *Client) UpdatePriceOnly(ctx context.Context, auth ShopAuth, items []PriceUpdateItem) error {
	if strings.TrimSpace(auth.ShopID) == "" {
		return fmt.Errorf("tokopedia shop_id wajib diisi")
	}
	path := fmt.Sprintf("/inventory/v1/fs/%d/price/update?shop_id=%s", c.cfg.FSID, url.QueryEscape(strings.TrimSpace(auth.ShopID)))
	return c.doJSON(ctx, http.MethodPost, path, auth, items, nil)
}

type ProductEditV3Item struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name,omitempty"`
	Description string  `json:"description,omitempty"`
	SKU         string  `json:"sku,omitempty"`
	Price       float64 `json:"price,omitempty"`
}

// EditProductsV3 updates product metadata via PATCH /v3/products/fs/{fs_id}/edit?shop_id={shop_id}.
func (c *Client) EditProductsV3(ctx context.Context, auth ShopAuth, products []ProductEditV3Item) error {
	if strings.TrimSpace(auth.ShopID) == "" {
		return fmt.Errorf("tokopedia shop_id wajib diisi")
	}
	path := fmt.Sprintf("/v3/products/fs/%d/edit?shop_id=%s", c.cfg.FSID, url.QueryEscape(strings.TrimSpace(auth.ShopID)))
	return c.doJSON(ctx, http.MethodPatch, path, auth, map[string]any{"products": products}, nil)
}

type ProductInfoItem struct {
	Basic struct {
		ProductID int64  `json:"productID"`
		Name      string `json:"name"`
	} `json:"basic"`
	Other struct {
		SKU string `json:"sku"`
	} `json:"other"`
}

// ListProducts fetches shop catalog pages via GET /inventory/v1/fs/{fs_id}/product/info.
// ListAllProducts reads pages of 50 until a short page (at most 200 pages).
func (c *Client) ListAllProducts(ctx context.Context, auth ShopAuth) ([]ProductInfoItem, error) {
	var all []ProductInfoItem
	for page := 1; page <= 200; page++ {
		items, err := c.ListProducts(ctx, auth, page, 50)
		if err != nil {
			return all, err
		}
		all = append(all, items...)
		if len(items) < 50 {
			return all, nil
		}
	}
	return all, errors.New("tokopedia: page limit reached; listing truncated")
}

func (c *Client) ListProducts(ctx context.Context, auth ShopAuth, page, perPage int) ([]ProductInfoItem, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 50 {
		perPage = 50
	}
	path := fmt.Sprintf("/inventory/v1/fs/%d/product/info?shop_id=%s&page=%d&per_page=%d",
		c.cfg.FSID, url.QueryEscape(strings.TrimSpace(auth.ShopID)), page, perPage)
	var out []ProductInfoItem
	err := c.doJSON(ctx, http.MethodGet, path, auth, nil, &out)
	return out, err
}
