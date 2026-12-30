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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/netguard"

	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

var tiktokCloudPolicy = netguard.PublicCloudPolicy("tiktokglobalshop.com", "tiktokapis.com", "byteoversea.com", "tiktok-shops.com", "tiktokshop.com")

const (
	DefaultBaseURL     = "https://open-api.tiktokglobalshop.com"
	DefaultAuthBaseURL = "https://auth.tiktok-shops.com"
	DefaultOAuthWebURL = "https://services.tiktokshop.com/open/authorize"
)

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
		http:   marketplaceguard.WrapClient(hc),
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
	TotalCount    int    `json:"total_count"`
	NextPageToken string `json:"next_page_token"`
	Products      []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		SKUs  []struct {
			ID        string `json:"id"`
			SellerSKU string `json:"seller_sku"`
		} `json:"skus"`
	} `json:"products"`
}

// MaxPages bounds paginated listings.
const MaxPages = 200

// ErrPageLimitReached is returned with the items fetched so far when a listing
// has more than MaxPages pages.
var ErrPageLimitReached = errors.New("tiktok: page limit reached; listing truncated")

// SearchAllProducts follows next_page_token until the last page (at most
// MaxPages pages of 100 products).
func (c *Client) SearchAllProducts(ctx context.Context, auth ShopAuth) (ProductSearchResponse, error) {
	var all ProductSearchResponse
	token := ""
	for i := 0; i < MaxPages; i++ {
		page, err := c.SearchProducts(ctx, auth, 100, token)
		if err != nil {
			return all, err
		}
		all.TotalCount = page.TotalCount
		all.Products = append(all.Products, page.Products...)
		if page.NextPageToken == "" || len(page.Products) == 0 {
			return all, nil
		}
		token = page.NextPageToken
	}
	return all, ErrPageLimitReached
}

// SearchProducts pulls one page of active products from TikTok Shop via POST /product/202309/products/search.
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

// AuthorizationURL builds the official TikTok Shop Partner Center OAuth consent URL.
func AuthorizationURL(appKey, serviceID, state, redirectURL string) string {
	q := url.Values{}
	if strings.TrimSpace(serviceID) != "" {
		q.Set("service_id", strings.TrimSpace(serviceID))
	} else {
		q.Set("app_key", strings.TrimSpace(appKey))
	}
	if strings.TrimSpace(state) != "" {
		q.Set("state", strings.TrimSpace(state))
	}
	if strings.TrimSpace(redirectURL) != "" {
		q.Set("redirect_uri", strings.TrimSpace(redirectURL))
	}
	return DefaultOAuthWebURL + "?" + q.Encode()
}

type TokenResponse struct {
	AccessToken          string `json:"access_token"`
	AccessTokenExpireIn  int64  `json:"access_token_expire_in"`
	RefreshToken         string `json:"refresh_token"`
	RefreshTokenExpireIn int64  `json:"refresh_token_expire_in"`
	OpenID               string `json:"open_id"`
	SellerName           string `json:"seller_name"`
	SellerBaseRegion     string `json:"seller_base_region"`
	UserType             int    `json:"user_type"`
}

// ExchangeToken exchanges an OAuth authorization code for access_token & refresh_token.
func (c *Client) ExchangeToken(ctx context.Context, authCode string) (TokenResponse, error) {
	if !c.cfg.Configured() {
		return TokenResponse{}, fmt.Errorf("tiktok shop partner credentials (TIKTOK_APP_KEY / TIKTOK_APP_SECRET) belum dikonfigurasi")
	}
	q := url.Values{}
	q.Set("app_key", c.cfg.AppKey)
	q.Set("app_secret", c.cfg.AppSecret)
	q.Set("auth_code", strings.TrimSpace(authCode))
	q.Set("grant_type", "authorized_code")
	return c.doAuthGet(ctx, DefaultAuthBaseURL+"/api/v2/token/get?"+q.Encode())
}

// RefreshToken exchanges a refresh_token for a new access_token & refresh_token.
func (c *Client) RefreshToken(ctx context.Context, refreshToken string) (TokenResponse, error) {
	if !c.cfg.Configured() {
		return TokenResponse{}, fmt.Errorf("tiktok shop partner credentials (TIKTOK_APP_KEY / TIKTOK_APP_SECRET) belum dikonfigurasi")
	}
	q := url.Values{}
	q.Set("app_key", c.cfg.AppKey)
	q.Set("app_secret", c.cfg.AppSecret)
	q.Set("refresh_token", strings.TrimSpace(refreshToken))
	q.Set("grant_type", "refresh_token")
	return c.doAuthGet(ctx, DefaultAuthBaseURL+"/api/v2/token/refresh?"+q.Encode())
}

func (c *Client) doAuthGet(ctx context.Context, endpoint string) (TokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TokenResponse{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return TokenResponse{}, fmt.Errorf("tiktok auth api: %w", err)
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return TokenResponse{}, fmt.Errorf("read tiktok auth response: %w", err)
	}
	var env apiEnvelope
	if err := json.Unmarshal(respBytes, &env); err != nil {
		return TokenResponse{}, fmt.Errorf("tiktok auth HTTP %d: %s", resp.StatusCode, string(respBytes))
	}
	if resp.StatusCode >= 400 || env.Code != 0 {
		return TokenResponse{}, fmt.Errorf("tiktok auth error %d (%s) [req=%s]", env.Code, env.Message, env.RequestID)
	}
	var out TokenResponse
	if err := json.Unmarshal(env.Data, &out); err != nil {
		return TokenResponse{}, fmt.Errorf("decode tiktok token data: %w", err)
	}
	return out, nil
}

type AuthorizedShop struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Region     string `json:"region"`
	Cipher     string `json:"cipher"`
	Code       string `json:"code"`
	SellerType string `json:"seller_type"`
}

// GetAuthorizedShops retrieves authorized shops and their shop_cipher via GET /authorization/202309/shops.
func (c *Client) GetAuthorizedShops(ctx context.Context, accessToken string) ([]AuthorizedShop, error) {
	var out struct {
		Shops []AuthorizedShop `json:"shops"`
	}
	err := c.doSignedJSON(ctx, http.MethodGet, "/authorization/202309/shops", ShopAuth{AccessToken: accessToken}, nil, nil, &out)
	return out.Shops, err
}
