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

	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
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
		httpClient: marketplaceguard.WrapClient(&http.Client{
			Timeout: 25 * time.Second,
		}),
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
	_, err := c.doAdminJSONHeaders(ctx, auth, method, path, query, body, out)
	return err
}

// doAdminJSONHeaders is doAdminJSON that also returns the response headers
// (needed for the Link header of cursor pagination).
func (c *Client) doAdminJSONHeaders(ctx context.Context, auth ShopAuth, method, path string, query url.Values, body any, out any) (http.Header, error) {
	base, err := c.adminBaseURL(auth.ShopDomain)
	if err != nil {
		return nil, err
	}
	tok := strings.TrimSpace(auth.AccessToken)
	if tok == "" {
		return nil, errors.New("shopify access token kosong")
	}
	fullURL := base + path
	if len(query) > 0 {
		fullURL += "?" + query.Encode()
	}

	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Shopify-Access-Token", tok)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("shopify %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("shopify autentikasi ditolak (HTTP %d): pastikan Admin API Access Token dan scopes valid", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("shopify API HTTP %d pada %s: %s", resp.StatusCode, path, truncateErr(raw))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, fmt.Errorf("decode shopify %s response: %w", path, err)
		}
	}
	return resp.Header, nil
}

type ShopInfo struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Email             string `json:"email"`
	Domain            string `json:"domain"`
	MyshopifyDomain   string `json:"myshopify_domain"`
	Currency          string `json:"currency"`
	CountryCode       string `json:"country_code"`
	PrimaryLocationID int64  `json:"primary_location_id"`
	PlanDisplayName   string `json:"plan_display_name"`
	IanaTimezone      string `json:"iana_timezone"`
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

// ListProducts returns every product of the shop, following cursor pagination
// (Link header, page_info) with `limit` items per page. It stops after
// MaxPages pages and then returns what it has with ErrPageLimitReached.
func (c *Client) ListProducts(ctx context.Context, auth ShopAuth, limit int) ([]Product, error) {
	if limit <= 0 || limit > 250 {
		limit = 250
	}
	first := url.Values{}
	first.Set("limit", strconv.Itoa(limit))
	var all []Product
	err := c.paginate(ctx, auth, "/products.json", first, limit, func(raw func(any) error) (int, error) {
		var wrap struct {
			Products []Product `json:"products"`
		}
		if err := raw(&wrap); err != nil {
			return 0, err
		}
		all = append(all, wrap.Products...)
		return len(wrap.Products), nil
	})
	return all, err
}

// MaxPages bounds every paginated listing (250 items per page).
const MaxPages = 200

// ErrPageLimitReached is returned with the items fetched so far when a listing
// has more than MaxPages pages.
var ErrPageLimitReached = errors.New("shopify: page limit reached; listing truncated")

// paginate fetches path page by page. Shopify only accepts limit (and fields)
// together with page_info, so filters go in the first request only.
func (c *Client) paginate(ctx context.Context, auth ShopAuth, path string, first url.Values, limit int,
	page func(decode func(any) error) (int, error)) error {
	q := first
	for i := 0; i < MaxPages; i++ {
		var body json.RawMessage
		hdr, err := c.doAdminJSONHeaders(ctx, auth, http.MethodGet, path, q, nil, &body)
		if err != nil {
			return err
		}
		if _, err := page(func(v any) error { return json.Unmarshal(body, v) }); err != nil {
			return fmt.Errorf("decode shopify %s page: %w", path, err)
		}
		next := nextPageInfo(hdr.Get("Link"))
		if next == "" {
			return nil
		}
		q = url.Values{}
		q.Set("limit", strconv.Itoa(limit))
		q.Set("page_info", next)
	}
	return ErrPageLimitReached
}

// nextPageInfo extracts page_info of the rel="next" entry of a Link header:
//
//	<https://x.myshopify.com/admin/api/2024-10/products.json?limit=250&page_info=abc>; rel="next"
func nextPageInfo(link string) string {
	for _, part := range strings.Split(link, ",") {
		segs := strings.Split(part, ";")
		if len(segs) < 2 {
			continue
		}
		isNext := false
		for _, p := range segs[1:] {
			if strings.EqualFold(strings.ReplaceAll(strings.TrimSpace(p), " ", ""), `rel="next"`) {
				isNext = true
			}
		}
		if !isNext {
			continue
		}
		raw := strings.Trim(strings.TrimSpace(segs[0]), "<>")
		u, err := url.Parse(raw)
		if err != nil {
			return ""
		}
		return u.Query().Get("page_info")
	}
	return ""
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
	ClosedAt          *time.Time      `json:"closed_at"`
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

// ListOrders returns every order created since createdAtMin (all pages).
func (c *Client) ListOrders(ctx context.Context, auth ShopAuth, createdAtMin time.Time, limit int) ([]Order, error) {
	q := url.Values{}
	if !createdAtMin.IsZero() {
		q.Set("created_at_min", createdAtMin.UTC().Format(time.RFC3339))
	}
	return c.listOrders(ctx, auth, q, limit)
}

// ListOrdersUpdatedSince returns every order changed since updatedAtMin (all
// pages), for incremental polling.
func (c *Client) ListOrdersUpdatedSince(ctx context.Context, auth ShopAuth, updatedAtMin time.Time, limit int) ([]Order, error) {
	q := url.Values{}
	if !updatedAtMin.IsZero() {
		q.Set("updated_at_min", updatedAtMin.UTC().Format(time.RFC3339))
	}
	return c.listOrders(ctx, auth, q, limit)
}

// GetOrdersByIDs fetches specific orders (any status) in batches of 250.
func (c *Client) GetOrdersByIDs(ctx context.Context, auth ShopAuth, ids []int64) ([]Order, error) {
	var all []Order
	for start := 0; start < len(ids); start += 250 {
		batch := ids[start:min(start+250, len(ids))]
		parts := make([]string, len(batch))
		for i, id := range batch {
			parts[i] = strconv.FormatInt(id, 10)
		}
		q := url.Values{}
		q.Set("ids", strings.Join(parts, ","))
		q.Set("status", "any")
		q.Set("limit", "250")
		var wrap struct {
			Orders []Order `json:"orders"`
		}
		if err := c.doAdminJSON(ctx, auth, http.MethodGet, "/orders.json", q, nil, &wrap); err != nil {
			return all, err
		}
		all = append(all, wrap.Orders...)
	}
	return all, nil
}

func (c *Client) listOrders(ctx context.Context, auth ShopAuth, filters url.Values, limit int) ([]Order, error) {
	if limit <= 0 || limit > 250 {
		limit = 250
	}
	filters.Set("status", "any")
	filters.Set("limit", strconv.Itoa(limit))
	var all []Order
	err := c.paginate(ctx, auth, "/orders.json", filters, limit, func(decode func(any) error) (int, error) {
		var wrap struct {
			Orders []Order `json:"orders"`
		}
		if err := decode(&wrap); err != nil {
			return 0, err
		}
		all = append(all, wrap.Orders...)
		return len(wrap.Orders), nil
	})
	return all, err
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
