// Package loopa reads inventory from Loopa through Loopa's own API.
//
// Contract source (verified by reading Loopa's code, not assumed):
// loopa/services/catalog-service/delivery/http/inventory_handler.go
//
//	GET /api/v1/inventory/stock/{sku_id}
//	  sku_id  = Loopa ProductSKU.id (UUID) = PROVIO loopa_variant_id
//	  auth    = header X-Internal-Key (INVENTORY_INTERNAL_KEY / CATALOG_INTERNAL_KEY /
//	            INTERNAL_SERVICE_KEY); with it the full domain.Inventory JSON is returned
//	  unknown = HTTP 200 {"quantity":0,"available":0,"available_quantity":0}
//	            (no sku_id, no on_hand), which this adapter reports as ErrStockUnknown
//
// PROVIO never writes to Loopa inventory from here; Loopa owns the ledger.
package loopa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/netguard"
	"PROVIO/api/internal/ports/providers"

	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

const (
	stockPath        = "/api/v1/inventory/stock/"
	maxResponseBytes = 1 << 20
)

var (
	ErrUnauthorized = errors.New("loopa: internal key rejected")
	ErrUnavailable  = errors.New("loopa: inventory service unavailable")
)

type Client struct {
	baseURL     string
	internalKey string
	http        *http.Client
}

func NewClient(baseURL, internalKey string, httpClient *http.Client) (*Client, error) {
	if strings.TrimSpace(baseURL) == "" || internalKey == "" {
		return nil, errors.New("loopa: base URL and internal key are required")
	}
	pol := netguard.InternalGatewayPolicy()
	if err := netguard.ValidateGatewayURL(baseURL, pol); err != nil {
		return nil, fmt.Errorf("loopa: %w", err)
	}
	if httpClient == nil {
		httpClient = netguard.NewHTTPClient(10*time.Second, pol)
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), internalKey: internalKey, http: marketplaceguard.WrapClient(httpClient)}, nil
}

// inventoryJSON holds the fields PROVIO uses from Loopa's domain.Inventory.
// Pointers distinguish "absent" from zero.
type inventoryJSON struct {
	SKUID     *string `json:"sku_id"`
	StoreID   string  `json:"store_id"`
	OnHand    *int    `json:"on_hand"`
	Reserved  int     `json:"reserved"`
	Available int     `json:"available"`
}

// GetStock returns Loopa's stock for one SKU. When Loopa does not confirm the SKU
// it returns providers.ErrStockUnknown; callers must not treat that as zero.
func (c *Client) GetStock(ctx context.Context, skuID string) (providers.SourceStock, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+stockPath+url.PathEscape(skuID), nil)
	if err != nil {
		return providers.SourceStock{}, fmt.Errorf("loopa: build request: %w", err)
	}
	req.Header.Set("X-Internal-Key", c.internalKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return providers.SourceStock{}, fmt.Errorf("%w: %s", ErrUnavailable, transportMessage(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return providers.SourceStock{}, fmt.Errorf("%w: reading response failed", ErrUnavailable)
	}

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return providers.SourceStock{}, ErrUnauthorized
	case resp.StatusCode == http.StatusBadRequest:
		return providers.SourceStock{}, fmt.Errorf("%w: loopa rejected sku_id", providers.ErrStockUnknown)
	case resp.StatusCode >= 500:
		return providers.SourceStock{}, fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return providers.SourceStock{}, fmt.Errorf("loopa: unexpected HTTP %d", resp.StatusCode)
	}

	var inv inventoryJSON
	if err := json.Unmarshal(raw, &inv); err != nil {
		return providers.SourceStock{}, fmt.Errorf("loopa: decode inventory: %w", err)
	}
	if inv.SKUID == nil || inv.OnHand == nil {
		// Either the SKU has no inventory row, or the caller did not get the
		// privileged view. Both mean the stock is not confirmed.
		return providers.SourceStock{}, providers.ErrStockUnknown
	}
	if !strings.EqualFold(*inv.SKUID, skuID) {
		return providers.SourceStock{}, fmt.Errorf("loopa: response is for another sku")
	}
	return providers.SourceStock{
		SKUID:     *inv.SKUID,
		StoreID:   inv.StoreID,
		OnHand:    *inv.OnHand,
		Reserved:  inv.Reserved,
		Available: inv.Available,
	}, nil
}

// transportMessage drops the request URL from transport errors.
func transportMessage(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return err.Error()
}
