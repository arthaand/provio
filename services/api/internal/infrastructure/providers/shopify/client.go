package shopify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultAPIVersion = "2024-10"
	DefaultScopes     = "read_products,write_products,read_inventory,write_inventory,read_orders,read_locations"
)

var (
	ErrInvalidShopDomain = errors.New("domain toko Shopify tidak valid (gunakan format namatoko.myshopify.com)")
	shopSubdomainRe      = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,98}[a-z0-9])?$`)
)

// Config holds optional Shopify Partner App OAuth credentials.
// Direct Custom App connections (shpat_...) do not require ClientID/ClientSecret.
type Config struct {
	ClientID     string
	ClientSecret string
	Scopes       string
	APIVersion   string
}

func LoadConfigFromEnv() Config {
	ver := strings.TrimSpace(os.Getenv("SHOPIFY_API_VERSION"))
	if ver == "" {
		ver = DefaultAPIVersion
	}
	scopes := strings.TrimSpace(os.Getenv("SHOPIFY_OAUTH_SCOPES"))
	if scopes == "" {
		scopes = DefaultScopes
	}
	return Config{
		ClientID:     strings.TrimSpace(os.Getenv("SHOPIFY_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("SHOPIFY_CLIENT_SECRET")),
		Scopes:       scopes,
		APIVersion:   ver,
	}
}

func (c Config) Configured() bool {
	return strings.TrimSpace(c.ClientID) != "" && strings.TrimSpace(c.ClientSecret) != ""
}

// NormalizeShopDomain strictly validates and normalizes a Shopify store input
// (e.g. "mystore", "mystore.myshopify.com", or "https://mystore.myshopify.com/admin")
// into "<subdomain>.myshopify.com", preventing SSRF (OWASP A10) to arbitrary hosts.
func NormalizeShopDomain(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", ErrInvalidShopDomain
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return "", ErrInvalidShopDomain
		}
		s = strings.ToLower(u.Host)
	} else if idx := strings.IndexByte(s, '/'); idx >= 0 {
		s = s[:idx]
	}
	if strings.ContainsAny(s, ":?#@ \t\r\n") {
		return "", ErrInvalidShopDomain
	}
	sub := strings.TrimSuffix(s, ".myshopify.com")
	if strings.Contains(sub, ".") || !shopSubdomainRe.MatchString(sub) {
		return "", ErrInvalidShopDomain
	}
	return sub + ".myshopify.com", nil
}

// ShopAuth carries the validated *.myshopify.com domain and decrypted Admin API token.
type ShopAuth struct {
	ShopDomain  string
	AccessToken string
}

func (a ShopAuth) String() string {
	return fmt.Sprintf("ShopAuth{ShopDomain:%s AccessToken:[REDACTED]}", a.ShopDomain)
}

type Client struct {
	cfg        Config
	httpClient *http.Client
	// baseURLOverride is used only in unit tests to point at httptest.Server.
	baseURLOverride string
}

func NewClient(cfg Config) *Client {
	if strings.TrimSpace(cfg.APIVersion) == "" {
		cfg.APIVersion = DefaultAPIVersion
	}
	if strings.TrimSpace(cfg.Scopes) == "" {
		cfg.Scopes = DefaultScopes
	}
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 25 * time.Second,
		},
	}
}

func (c *Client) adminBaseURL(shopDomain string) (string, error) {
	norm, err := NormalizeShopDomain(shopDomain)
	if err != nil {
		return "", err
	}
	if c.baseURLOverride != "" {
		return strings.TrimRight(c.baseURLOverride, "/") + "/admin/api/" + c.cfg.APIVersion, nil
	}
	return fmt.Sprintf("https://%s/admin/api/%s", norm, c.cfg.APIVersion), nil
}

// AuthorizationURL builds the Shopify OAuth 2.0 consent URL for a validated *.myshopify.com store.
func AuthorizationURL(shopDomain, clientID, scopes, redirectURI, state string) (string, error) {
	norm, err := NormalizeShopDomain(shopDomain)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(scopes) == "" {
		scopes = DefaultScopes
	}
	q := url.Values{}
	q.Set("client_id", strings.TrimSpace(clientID))
	q.Set("scope", strings.TrimSpace(scopes))
	if strings.TrimSpace(redirectURI) != "" {
		q.Set("redirect_uri", strings.TrimSpace(redirectURI))
	}
	q.Set("state", strings.TrimSpace(state))
	return fmt.Sprintf("https://%s/admin/oauth/authorize?%s", norm, q.Encode()), nil
}

// VerifyOAuthQueryHMAC verifies Shopify's hex HMAC-SHA256 signature on OAuth callback query parameters.
func VerifyOAuthQueryHMAC(clientSecret string, query url.Values) bool {
	secret := strings.TrimSpace(clientSecret)
	gotHex := strings.TrimSpace(query.Get("hmac"))
	if secret == "" || gotHex == "" {
		return false
	}
	keys := make([]string, 0, len(query))
	for k := range query {
		if k == "hmac" || k == "signature" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		vals := query[k]
		parts = append(parts, k+"="+strings.Join(vals, ","))
	}
	msg := strings.Join(parts, "&")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg))
	expectedHex := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(gotHex)), []byte(expectedHex))
}

// VerifyWebhookHMAC verifies Shopify's Base64 X-Shopify-Hmac-Sha256 webhook signature.
func VerifyWebhookHMAC(secret string, body []byte, headerHMAC string) bool {
	secret = strings.TrimSpace(secret)
	headerHMAC = strings.TrimSpace(headerHMAC)
	if secret == "" || headerHMAC == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(headerHMAC), []byte(expected))
}

type TokenResponse struct {
	AccessToken string `json:"access_token"`
	Scope       string `json:"scope"`
}

func (c *Client) ExchangeToken(ctx context.Context, shopDomain, code string) (TokenResponse, error) {
	norm, err := NormalizeShopDomain(shopDomain)
	if err != nil {
		return TokenResponse{}, err
	}
	if !c.cfg.Configured() {
		return TokenResponse{}, errors.New("Shopify Client ID & Client Secret belum dikonfigurasi")
	}
	endpoint := fmt.Sprintf("https://%s/admin/oauth/access_token", norm)
	if c.baseURLOverride != "" {
		endpoint = strings.TrimRight(c.baseURLOverride, "/") + "/admin/oauth/access_token"
	}
	payload, _ := json.Marshal(map[string]string{
		"client_id":     c.cfg.ClientID,
		"client_secret": c.cfg.ClientSecret,
		"code":          strings.TrimSpace(code),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return TokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TokenResponse{}, fmt.Errorf("shopify oauth token exchange: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TokenResponse{}, fmt.Errorf("shopify oauth token exchange HTTP %d: %s", resp.StatusCode, truncateErr(raw))
	}
	var out TokenResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return TokenResponse{}, fmt.Errorf("decode shopify token response: %w", err)
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return TokenResponse{}, errors.New("shopify oauth response tidak menyertakan access_token")
	}
	return out, nil
}

func (c *Client) doAdminJSON(ctx context.Context, auth ShopAuth, method, path string, query url.Values, body any, out any) error {
	base, err := c.adminBaseURL(auth.ShopDomain)
	if err != nil {
		return err
	}
	tok := strings.TrimSpace(auth.AccessToken)
	if tok == "" {
		return errors.New("shopify access token kosong")
	}
	fullURL := base + path
	if len(query) > 0 {
		fullURL += "?" + query.Encode()
	}

	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("X-Shopify-Access-Token", tok)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("shopify %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("shopify autentikasi ditolak (HTTP %d): pastikan Admin API Access Token dan scopes valid", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("shopify API HTTP %d pada %s: %s", resp.StatusCode, path, truncateErr(raw))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode shopify %s response: %w", path, err)
		}
	}
	return nil
}

type ShopInfo struct {
	ID                      int64  `json:"id"`
	Name                    string `json:"name"`
	Email                   string `json:"email"`
	Domain                  string `json:"domain"`
	MyshopifyDomain         string `json:"myshopify_domain"`
	Currency                string `json:"currency"`
	CountryCode             string `json:"country_code"`
	PrimaryLocationID       int64  `json:"primary_location_id"`
	PlanDisplayName         string `json:"plan_display_name"`
	IanaTimezone            string `json:"iana_timezone"`
}

func (c *Client) GetShop(ctx context.Context, auth ShopAuth) (ShopInfo, error) {
	var wrap struct {
		Shop ShopInfo `json:"shop"`
	}
	if err := c.doAdminJSON(ctx, auth, http.MethodGet, "/shop.json", nil, nil, &wrap); err != nil {
		return ShopInfo{}, err
	}
	return wrap.Shop, nil
}

type Location struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

func (c *Client) ListLocations(ctx context.Context, auth ShopAuth) ([]Location, error) {
	var wrap struct {
		Locations []Location `json:"locations"`
	}
	if err := c.doAdminJSON(ctx, auth, http.MethodGet, "/locations.json", nil, nil, &wrap); err != nil {
		return nil, err
	}
	return wrap.Locations, nil
}

type ProductImage struct {
	ID  int64  `json:"id"`
	Src string `json:"src"`
}

type ProductVariant struct {
	ID                int64   `json:"id"`
	ProductID         int64   `json:"product_id"`
	Title             string  `json:"title"`
	SKU               string  `json:"sku"`
	Price             string  `json:"price"`
	CompareAtPrice    *string `json:"compare_at_price"`
	Grams             int     `json:"grams"`
	InventoryItemID   int64   `json:"inventory_item_id"`
	InventoryQuantity int     `json:"inventory_quantity"`
}

type Product struct {
	ID          int64            `json:"id"`
	Title       string           `json:"title"`
	BodyHTML    string           `json:"body_html"`
	Vendor      string           `json:"vendor"`
	ProductType string           `json:"product_type"`
	Status      string           `json:"status"`
	Variants    []ProductVariant `json:"variants"`
	Image       *ProductImage    `json:"image"`
	Images      []ProductImage   `json:"images"`
}

func (c *Client) ListProducts(ctx context.Context, auth ShopAuth, limit int) ([]Product, error) {
	if limit <= 0 || limit > 250 {
		limit = 250
	}
	q := url.Values{}
	q.Set("limit", strconv.Itoa(limit))
	var wrap struct {
		Products []Product `json:"products"`
	}
	if err := c.doAdminJSON(ctx, auth, http.MethodGet, "/products.json", q, nil, &wrap); err != nil {
		return nil, err
	}
	return wrap.Products, nil
}

func (c *Client) GetVariant(ctx context.Context, auth ShopAuth, variantID int64) (ProductVariant, error) {
	var wrap struct {
		Variant ProductVariant `json:"variant"`
	}
	path := fmt.Sprintf("/variants/%d.json", variantID)
	if err := c.doAdminJSON(ctx, auth, http.MethodGet, path, nil, nil, &wrap); err != nil {
		return ProductVariant{}, err
	}
	return wrap.Variant, nil
}

type ProductUpdateInput struct {
	ID       int64                `json:"id"`
	Title    string               `json:"title,omitempty"`
	BodyHTML string               `json:"body_html,omitempty"`
	Variants []VariantUpdateInput `json:"variants,omitempty"`
}

type VariantUpdateInput struct {
	ID    int64  `json:"id"`
	SKU   string `json:"sku,omitempty"`
	Price string `json:"price,omitempty"`
}

func (c *Client) UpdateProduct(ctx context.Context, auth ShopAuth, in ProductUpdateInput) (Product, error) {
	path := fmt.Sprintf("/products/%d.json", in.ID)
	var wrap struct {
		Product Product `json:"product"`
	}
	err := c.doAdminJSON(ctx, auth, http.MethodPut, path, nil, map[string]any{"product": in}, &wrap)
	return wrap.Product, err
}

func (c *Client) SetInventoryLevel(ctx context.Context, auth ShopAuth, locationID, inventoryItemID int64, available int) error {
	if available < 0 {
		available = 0
	}
	body := map[string]any{
		"location_id":       locationID,
		"inventory_item_id": inventoryItemID,
		"available":         available,
	}
	return c.doAdminJSON(ctx, auth, http.MethodPost, "/inventory_levels/set.json", nil, body, nil)
}

type OrderCustomer struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
}

type OrderAddress struct {
	City     string `json:"city"`
	Province string `json:"province"`
}

type OrderLineItem struct {
	ID            int64  `json:"id"`
	ProductID     int64  `json:"product_id"`
	VariantID     int64  `json:"variant_id"`
	Title         string `json:"title"`
	VariantTitle  string `json:"variant_title"`
	SKU           string `json:"sku"`
	Quantity      int    `json:"quantity"`
	Price         string `json:"price"`
	TotalDiscount string `json:"total_discount"`
	Grams         int    `json:"grams"`
}

type Order struct {
	ID                int64           `json:"id"`
	Name              string          `json:"name"`
	OrderNumber       int64           `json:"order_number"`
	FinancialStatus   string          `json:"financial_status"`
	FulfillmentStatus *string         `json:"fulfillment_status"`
	CancelledAt       *time.Time      `json:"cancelled_at"`
	CancelReason      string          `json:"cancel_reason"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	Currency          string          `json:"currency"`
	TotalPrice        string          `json:"total_price"`
	TotalDiscounts    string          `json:"total_discounts"`
	Gateway           string          `json:"gateway"`
	Customer          *OrderCustomer  `json:"customer"`
	ShippingAddress   *OrderAddress   `json:"shipping_address"`
	LineItems         []OrderLineItem `json:"line_items"`
}

func (c *Client) ListOrders(ctx context.Context, auth ShopAuth, createdAtMin time.Time, limit int) ([]Order, error) {
	if limit <= 0 || limit > 250 {
		limit = 250
	}
	q := url.Values{}
	q.Set("status", "any")
	q.Set("limit", strconv.Itoa(limit))
	if !createdAtMin.IsZero() {
		q.Set("created_at_min", createdAtMin.UTC().Format(time.RFC3339))
	}
	var wrap struct {
		Orders []Order `json:"orders"`
	}
	if err := c.doAdminJSON(ctx, auth, http.MethodGet, "/orders.json", q, nil, &wrap); err != nil {
		return nil, err
	}
	return wrap.Orders, nil
}

func ParseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func truncateErr(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 260 {
		return s[:260] + "..."
	}
	return s
}
