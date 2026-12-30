// Package loopa also implements PROVIO's client for Loopa's official omnichannel
// gateway at /Users/mac/Antigravity/loopa/integrations/PROVIO-providers (:8078).
package loopa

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
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/netguard"

	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

const (
	DefaultPROVIOProviderURL = "http://localhost:8078"
	DefaultPROVIOPartnerID   = "LP-PROVIO-001"
	maxPartnerResponseBytes  = 12 << 20
)

var (
	ErrPartnerUnauthorized = errors.New("loopa PROVIO-providers: partner signature or credentials rejected")
	ErrPartnerUnavailable  = errors.New("loopa PROVIO-providers: gateway unreachable or upstream unavailable")
	ErrLoopaStoreNotFound  = errors.New("loopa PROVIO-providers: store not found")
	ErrLoopaStoreInactive  = errors.New("loopa PROVIO-providers: store is not active")
)

// PartnerAppConfig holds non-leaking configuration for Loopa's PROVIO-providers gateway.
type PartnerAppConfig struct {
	BaseURL    string
	PartnerID  string
	partnerKey string
}

func NewPartnerAppConfig(baseURL, partnerID, partnerKey string) PartnerAppConfig {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if u == "" {
		u = DefaultPROVIOProviderURL
	}
	pid := strings.TrimSpace(partnerID)
	if pid == "" {
		pid = DefaultPROVIOPartnerID
	}
	return PartnerAppConfig{
		BaseURL:    u,
		PartnerID:  pid,
		partnerKey: strings.TrimSpace(partnerKey),
	}
}

func LoadPartnerConfigFromEnv() PartnerAppConfig {
	base := strings.TrimSpace(os.Getenv("LOOPA_PROVIO_PROVIDER_URL"))
	if base == "" {
		base = DefaultPROVIOProviderURL
	}
	pid := strings.TrimSpace(os.Getenv("LOOPA_PROVIO_PARTNER_ID"))
	if pid == "" {
		pid = DefaultPROVIOPartnerID
	}
	key := strings.TrimSpace(os.Getenv("LOOPA_PROVIO_PARTNER_KEY"))
	return NewPartnerAppConfig(base, pid, key)
}

func (c PartnerAppConfig) PartnerKey() string { return c.partnerKey }
func (c PartnerAppConfig) Configured() bool {
	return c.BaseURL != "" && c.PartnerID != "" && len(c.partnerKey) >= 16
}
func (c PartnerAppConfig) String() string {
	return fmt.Sprintf("LoopaPartnerAppConfig{BaseURL:%s PartnerID:%s Key:[REDACTED]}", c.BaseURL, c.PartnerID)
}

type UpstreamHealth struct {
	Service   string `json:"service"`
	BaseURL   string `json:"base_url"`
	Healthy   bool   `json:"healthy"`
	LatencyMs int64  `json:"latency_ms"`
	Message   string `json:"message,omitempty"`
}

type ContractStatus struct {
	ProviderCode    string           `json:"provider_code"`
	Service         string           `json:"service"`
	ContractVersion string           `json:"contract_version"`
	PartnerID       string           `json:"partner_id"`
	Configured      bool             `json:"configured"`
	GrantedScopes   []string         `json:"granted_scopes"`
	Upstreams       []UpstreamHealth `json:"upstreams"`
	AllHealthy      bool             `json:"all_healthy"`
	CheckedAt       time.Time        `json:"checked_at"`
}

type DiscoveredStore struct {
	ID                 string `json:"id"`
	SellerID           string `json:"seller_id,omitempty"`
	OwnerUserID        string `json:"owner_user_id,omitempty"`
	OwnerEmail         string `json:"owner_email,omitempty"`
	Name               string `json:"name"`
	DomainSlug         string `json:"domain_slug"`
	Location           string `json:"location,omitempty"`
	Description        string `json:"description,omitempty"`
	LogoURL            string `json:"logo_url,omitempty"`
	Badge              string `json:"badge,omitempty"`
	Status             string `json:"status"`
	RegisteredBusiness bool   `json:"registered_business"`
	ProductCount       int    `json:"product_count"`
	SKUCount           int    `json:"sku_count"`
	TotalAvailable     int    `json:"total_available"`
}

type StoreAuthGrant struct {
	StoreID          string    `json:"store_id"`
	StoreName        string    `json:"store_name"`
	DomainSlug       string    `json:"domain_slug"`
	Status           string    `json:"status"`
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	GrantedScopes    []string  `json:"granted_scopes"`
}

type StockBreakdown struct {
	SKUID              string    `json:"sku_id"`
	StoreID            string    `json:"store_id"`
	Quantity           int       `json:"quantity"`
	OnHand             int       `json:"on_hand"`
	Reserved           int       `json:"reserved"`
	ReservedQuantity   int       `json:"reserved_quantity"`
	PackingQuantity    int       `json:"packing_quantity"`
	Available          int       `json:"available"`
	DamagedQuantity    int       `json:"damaged_quantity"`
	QuarantineQuantity int       `json:"quarantine_quantity"`
	SoldQuantity       int       `json:"sold_quantity"`
	InventoryConfirmed bool      `json:"inventory_confirmed"`
	UpdatedAt          time.Time `json:"updated_at,omitempty"`
}

type CatalogSKU struct {
	ID           string         `json:"id"`
	ProductID    string         `json:"product_id"`
	SKUCode      string         `json:"sku_code"`
	SKUName      string         `json:"sku_name"`
	Price        float64        `json:"price"`
	ComparePrice float64        `json:"compare_price"`
	WeightGrams  int            `json:"weight_grams"`
	Status       string         `json:"status"`
	ImageURL     string         `json:"image_url,omitempty"`
	Stock        StockBreakdown `json:"stock"`
}

type CategoryNode struct {
	ID            string         `json:"id"`
	ParentID      *string        `json:"parent_id,omitempty"`
	Code          string         `json:"code"`
	Name          string         `json:"name"`
	Slug          string         `json:"slug"`
	Icon          *string        `json:"icon,omitempty"`
	Color         *string        `json:"color,omitempty"`
	Level         int            `json:"level"`
	SortOrder     int            `json:"sort_order"`
	IsLeaf        bool           `json:"is_leaf"`
	IsActive      bool           `json:"is_active"`
	Subcategories []CategoryNode `json:"subcategories,omitempty"`
}

type CatalogProduct struct {
	ID            string       `json:"id"`
	StoreID       string       `json:"store_id"`
	Name          string       `json:"name"`
	Slug          string       `json:"slug"`
	ParentSKU     string       `json:"parent_sku"`
	Brand         string       `json:"brand,omitempty"`
	Category      string       `json:"category"`
	Subcategory   string       `json:"subcategory,omitempty"`
	CategoryID    string       `json:"category_id,omitempty"`
	SubcategoryID string       `json:"subcategory_id,omitempty"`
	Condition     string       `json:"condition"`
	HasVariant    bool         `json:"has_variant"`
	WeightGrams   int          `json:"weight_grams"`
	Price         float64      `json:"price"`
	Status        string       `json:"status"`
	ImageURL      string       `json:"image_url,omitempty"`
	SoldCount     int          `json:"sold_count"`
	SKUs          []CatalogSKU `json:"skus"`
}

type StoreCatalogSnapshot struct {
	StoreID        string           `json:"store_id"`
	StoreName      string           `json:"store_name"`
	TotalProducts  int              `json:"total_products"`
	TotalSKUs      int              `json:"total_skus"`
	TotalOnHand    int              `json:"total_on_hand"`
	TotalReserved  int              `json:"total_reserved"`
	TotalAvailable int              `json:"total_available"`
	SyncedAt       time.Time        `json:"synced_at"`
	Products       []CatalogProduct `json:"products"`
}

type StoreOrderItem struct {
	ID                string  `json:"id"`
	ProductID         string  `json:"product_id"`
	SKUID             string  `json:"sku_id"`
	SKUCode           string  `json:"sku_code"`
	ProductName       string  `json:"product_name"`
	VariantName       string  `json:"variant_name"`
	Quantity          int     `json:"quantity"`
	CancelledQuantity int     `json:"cancelled_quantity"`
	UnitPrice         float64 `json:"unit_price"`
}

type StoreOrder struct {
	ID                string           `json:"id"`
	OrderNumber       string           `json:"order_number"`
	StoreOrderNumber  string           `json:"store_order_number"`
	StoreID           string           `json:"store_id"`
	Status            string           `json:"status"`
	PaymentStatus     string           `json:"payment_status"`
	FulfillmentStatus string           `json:"fulfillment_status"`
	RecipientName     string           `json:"recipient_name"`
	CourierCode       string           `json:"courier_code,omitempty"`
	CourierService    string           `json:"courier_service,omitempty"`
	Subtotal          float64          `json:"subtotal"`
	ShippingCost      float64          `json:"shipping_cost"`
	ProductDiscount   float64          `json:"product_discount"`
	VoucherDiscount   float64          `json:"voucher_discount"`
	TotalAmount       float64          `json:"total_amount"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	Items             []StoreOrderItem `json:"items"`
}

type PROVIOProviderClient struct {
	baseURL    string
	partnerID  string
	partnerKey string
	http       *http.Client
	nowFn      func() time.Time
}

func NewPROVIOProviderClient(baseURL, partnerID, partnerKey string, httpClient *http.Client) (*PROVIOProviderClient, error) {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	pid := strings.TrimSpace(partnerID)
	key := strings.TrimSpace(partnerKey)
	if u == "" || pid == "" || len(key) < 16 {
		return nil, errors.New("loopa PROVIO-providers: base URL, partner_id, and >=16-char partner_key are required")
	}
	pol := netguard.InternalGatewayPolicy()
	if err := netguard.ValidateGatewayURL(u, pol); err != nil {
		return nil, fmt.Errorf("loopa PROVIO-providers: %w", err)
	}
	if httpClient == nil {
		httpClient = netguard.NewHTTPClient(20*time.Second, pol)
	}
	return &PROVIOProviderClient{
		baseURL:    u,
		partnerID:  pid,
		partnerKey: key,
		http:       marketplaceguard.WrapClient(httpClient),
		nowFn:      time.Now,
	}, nil
}

// SignPartnerRequest computes hex(HMAC-SHA256(partnerKey, partnerID + "|" + ts + "|" + METHOD + "|" + path)).
func SignPartnerRequest(partnerKey, partnerID, timestamp, method, path string) string {
	canonical := strings.TrimSpace(partnerID) + "|" +
		strings.TrimSpace(timestamp) + "|" +
		strings.ToUpper(strings.TrimSpace(method)) + "|" +
		strings.TrimSpace(path)
	mac := hmac.New(sha256.New, []byte(strings.TrimSpace(partnerKey)))
	mac.Write([]byte(canonical))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *PROVIOProviderClient) doJSON(ctx context.Context, method, pathWithQuery, storeToken string, reqBody any, out any) error {
	parsedRel, err := url.Parse(pathWithQuery)
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}
	cleanPath := parsedRel.Path

	var bodyReader io.Reader
	if reqBody != nil {
		rawReq, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		bodyReader = bytes.NewReader(rawReq)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+pathWithQuery, bodyReader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	ts := strconv.FormatInt(c.nowFn().UTC().Unix(), 10)
	sig := SignPartnerRequest(c.partnerKey, c.partnerID, ts, method, cleanPath)

	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-PROVIO-Partner-Id", c.partnerID)
	req.Header.Set("X-PROVIO-Timestamp", ts)
	req.Header.Set("X-PROVIO-Signature", sig)
	if strings.TrimSpace(storeToken) != "" {
		req.Header.Set("X-PROVIO-Store-Token", strings.TrimSpace(storeToken))
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrPartnerUnavailable, transportMessage(err))
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPartnerResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: reading response failed", ErrPartnerUnavailable)
	}

	var envelope struct {
		Meta struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
			Status  string `json:"status"`
		} `json:"meta"`
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(raw, &envelope)

	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		if envelope.Meta.Message != "" {
			return fmt.Errorf("%w: %s", ErrPartnerUnauthorized, envelope.Meta.Message)
		}
		return ErrPartnerUnauthorized
	case resp.StatusCode == http.StatusNotFound:
		return ErrLoopaStoreNotFound
	case resp.StatusCode == http.StatusForbidden:
		return ErrLoopaStoreInactive
	case resp.StatusCode >= 500:
		msg := envelope.Meta.Message
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("%w: %s", ErrPartnerUnavailable, msg)
	case resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated:
		return fmt.Errorf("loopa PROVIO-providers HTTP %d: %s", resp.StatusCode, envelope.Meta.Message)
	}

	if out != nil && len(envelope.Data) > 0 {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf("decode PROVIO-providers data: %w", err)
		}
	}
	return nil
}

func (c *PROVIOProviderClient) GetContractStatus(ctx context.Context) (ContractStatus, error) {
	var out ContractStatus
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/PROVIO/contract", "", nil, &out)
	return out, err
}

func (c *PROVIOProviderClient) ListCategories(ctx context.Context) ([]CategoryNode, error) {
	var out []CategoryNode
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/PROVIO/categories", "", nil, &out)
	if out == nil {
		out = []CategoryNode{}
	}
	return out, err
}

func (c *PROVIOProviderClient) ListStores(ctx context.Context, query, ownerEmail string, limit int) ([]DiscoveredStore, error) {
	q := url.Values{}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	if strings.TrimSpace(query) != "" {
		q.Set("q", strings.TrimSpace(query))
	}
	if strings.TrimSpace(ownerEmail) != "" {
		q.Set("owner_email", strings.TrimSpace(ownerEmail))
	}
	path := "/api/v1/PROVIO/stores"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var out []DiscoveredStore
	err := c.doJSON(ctx, http.MethodGet, path, "", nil, &out)
	if out == nil {
		out = []DiscoveredStore{}
	}
	return out, err
}

func (c *PROVIOProviderClient) AuthorizeStore(ctx context.Context, storeID string) (StoreAuthGrant, error) {
	var out StoreAuthGrant
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/PROVIO/stores/"+url.PathEscape(strings.TrimSpace(storeID))+"/authorize", "", nil, &out)
	return out, err
}

func (c *PROVIOProviderClient) RefreshStoreToken(ctx context.Context, storeID, refreshToken string) (StoreAuthGrant, error) {
	var out StoreAuthGrant
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/PROVIO/stores/"+url.PathEscape(strings.TrimSpace(storeID))+"/refresh", "", map[string]string{
		"refresh_token": strings.TrimSpace(refreshToken),
	}, &out)
	return out, err
}

func (c *PROVIOProviderClient) GetStoreCatalog(ctx context.Context, storeID, storeToken string) (StoreCatalogSnapshot, error) {
	var out StoreCatalogSnapshot
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/PROVIO/stores/"+url.PathEscape(strings.TrimSpace(storeID))+"/catalog", storeToken, nil, &out)
	return out, err
}

func (c *PROVIOProviderClient) UpdateSKUStock(ctx context.Context, storeID, skuID string, quantity int, reason, storeToken string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/v1/PROVIO/stores/"+url.PathEscape(strings.TrimSpace(storeID))+"/inventory/stock", storeToken, map[string]any{
		"sku_id":   strings.TrimSpace(skuID),
		"quantity": quantity,
		"reason":   reason,
	}, nil)
}

func (c *PROVIOProviderClient) ListStoreOrders(ctx context.Context, storeID, storeToken string) ([]StoreOrder, error) {
	var out []StoreOrder
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/PROVIO/stores/"+url.PathEscape(strings.TrimSpace(storeID))+"/orders", storeToken, nil, &out)
	if out == nil {
		out = []StoreOrder{}
	}
	return out, err
}

type UpsertSKUInput struct {
	ID           string   `json:"id,omitempty"`
	SKUCode      string   `json:"sku_code"`
	SKUName      string   `json:"sku_name"`
	Price        float64  `json:"price"`
	ComparePrice *float64 `json:"compare_price,omitempty"`
	Stock        int      `json:"stock"`
	WeightGrams  float64  `json:"weight_grams,omitempty"`
	ImageURL     string   `json:"image_url,omitempty"`
}

type UpsertProductInput struct {
	ExternalProductID string           `json:"external_product_id,omitempty"`
	ParentSKU         string           `json:"parent_sku,omitempty"`
	Name              string           `json:"name"`
	Slug              string           `json:"slug"`
	Description       string           `json:"description,omitempty"`
	Brand             string           `json:"brand,omitempty"`
	Category          string           `json:"category,omitempty"`
	Subcategory       string           `json:"subcategory,omitempty"`
	CategoryID        string           `json:"category_id,omitempty"`
	SubcategoryID     string           `json:"subcategory_id,omitempty"`
	Condition         string           `json:"condition,omitempty"`
	HasVariant        bool             `json:"has_variant"`
	Price             float64          `json:"price"`
	Stock             int              `json:"stock"`
	WeightGrams       float64          `json:"weight_grams,omitempty"`
	ImageURL          string           `json:"image_url,omitempty"`
	Images            []string         `json:"images,omitempty"`
	Status            string           `json:"status,omitempty"`
	SKUs              []UpsertSKUInput `json:"skus"`
	// KeepFields: listing fields Loopa must keep unchanged on update ("name", "description", "selling_price").
	KeepFields []string `json:"keep_fields,omitempty"`
}

type UpsertProductResult struct {
	Action    string         `json:"action"`
	Product   CatalogProduct `json:"product"`
	UpdatedAt time.Time      `json:"updated_at"`
}

func (c *PROVIOProviderClient) UpsertStoreProduct(ctx context.Context, storeID string, in UpsertProductInput, storeToken string) (UpsertProductResult, error) {
	var out UpsertProductResult
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/PROVIO/stores/"+url.PathEscape(strings.TrimSpace(storeID))+"/products", storeToken, in, &out)
	return out, err
}
