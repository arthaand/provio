package finance

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// PriceTarget is a marketplace listing of a SKU whose price the calculator can set.
type PriceTarget struct {
	ID                string  `json:"id"` // channel product variant
	Channel           string  `json:"channel"`
	ChannelAccountID  string  `json:"channel_account_id"`
	ShopName          string  `json:"shop_name"`
	ProductName       string  `json:"product_name"`
	VariantName       string  `json:"variant_name"`
	ExternalSKU       string  `json:"external_sku"`
	ExternalProductID string  `json:"external_product_id"`
	ExternalVariantID string  `json:"external_variant_id"`
	ImageURL          string  `json:"image_url"`
	Price             float64 `json:"price"` // listing price PROViO knows
	Status            string  `json:"status"`
	Connected         bool    `json:"connected"`
	Supported         bool    `json:"supported"` // the price can be sent from PROViO
}

// PriceTargets lists the marketplace listings of the master variant with the SKU, in the
// stores of the scope.
func (m *Module) PriceTargets(ctx context.Context, sc Scope, sku string) ([]PriceTarget, error) {
	out := []PriceTarget{}
	sku = strings.TrimSpace(sku)
	if sku == "" {
		return out, nil
	}
	filterStores, stores := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(stores) == 0 {
		return out, nil
	}
	if stores == nil {
		stores = []string{}
	}
	rows, err := m.pool.Query(ctx, `
		SELECT cv.id::text, UPPER(sc.code), ca.id::text, ca.store_name, COALESCE(cp.name, ''), COALESCE(cv.variant_name, ''),
		       COALESCE(cv.external_sku, ''), cv.external_product_id, COALESCE(cv.external_variant_id, ''),
		       COALESCE(NULLIF(cv.image_url, ''), cp.image_url, ''), cv.selling_price::float8, cv.status,
		       ca.connection_status = 'CONNECTED'
		FROM sentrix.product_variants pv
		JOIN sentrix.channel_product_variants cv ON cv.merchant_id = pv.merchant_id AND cv.master_variant_id = pv.id
		JOIN sentrix.channel_accounts ca ON ca.id = cv.channel_account_id AND ca.merchant_id = cv.merchant_id
		JOIN sentrix.sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN sentrix.channel_products cp ON cp.id = cv.channel_product_id AND cp.merchant_id = cv.merchant_id
		WHERE pv.merchant_id = $1 AND (LOWER(pv.sku) = LOWER($2) OR LOWER(COALESCE(cv.external_sku, '')) = LOWER($2))
		  AND (NOT $3::bool OR ca.seller_store_id = ANY($4::uuid[]))
		ORDER BY ca.store_name, cv.variant_name`, sc.MerchantID, sku, filterStores, stores)
	if err != nil {
		return nil, fmt.Errorf("price targets: %w", err)
	}
	var t PriceTarget
	_, err = pgx.ForEachRow(rows, []any{&t.ID, &t.Channel, &t.ChannelAccountID, &t.ShopName, &t.ProductName, &t.VariantName,
		&t.ExternalSKU, &t.ExternalProductID, &t.ExternalVariantID, &t.ImageURL, &t.Price, &t.Status, &t.Connected}, func() error {
		t.Supported = t.Channel == "SHOPEE"
		out = append(out, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("price targets: %w", err)
	}
	return out, nil
}

// RecordListingPrice keeps the price just sent to a listing.
func (m *Module) RecordListingPrice(ctx context.Context, merchantID, targetID string, price float64) error {
	_, err := m.pool.Exec(ctx, `UPDATE sentrix.channel_product_variants SET selling_price = $3, updated_at = now() WHERE merchant_id = $1 AND id::text = $2`,
		merchantID, targetID, price)
	return err
}
