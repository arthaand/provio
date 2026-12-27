package finance

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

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

// PriceTargets lists the marketplace listings matching a variant SKU, parent SKU, or
// channel_product_id UUID (e.g. from Promotion Engine losing-product warnings), within the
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
		FROM inventory.channel_product_variants cv
		JOIN inventory.channel_accounts ca ON ca.id = cv.channel_account_id AND ca.merchant_id = cv.merchant_id
		JOIN inventory.sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN inventory.channel_products cp ON cp.id = cv.channel_product_id AND cp.merchant_id = cv.merchant_id
		LEFT JOIN inventory.product_variants pv ON pv.id = cv.master_variant_id AND pv.merchant_id = cv.merchant_id
		LEFT JOIN inventory.products p ON p.id = cp.master_product_id AND p.merchant_id = cv.merchant_id
		WHERE cv.merchant_id = $1
		  AND (
		        cv.channel_product_id::text = $2
		     OR LOWER(COALESCE(pv.sku, '')) = LOWER($2)
		     OR LOWER(COALESCE(cv.external_sku, '')) = LOWER($2)
		     OR LOWER(COALESCE(p.internal_sku, '')) = LOWER($2)
		     OR LOWER(COALESCE(cp.external_parent_sku, '')) = LOWER($2)
		  )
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

// RecordListingPrice keeps the price just sent to a listing and logs it for before/after impact tracking.
func (m *Module) RecordListingPrice(ctx context.Context, merchantID, targetID string, price float64) error {
	_, _ = m.pool.Exec(ctx, `
		INSERT INTO finance.listing_price_updates (
			merchant_id, channel_account_id, channel_variant_id, master_variant_id,
			external_sku, product_name, variant_name, old_price, new_price
		)
		SELECT
			cv.merchant_id, cv.channel_account_id, cv.id, cv.master_variant_id,
			COALESCE(cv.external_sku, ''), COALESCE(cp.name, ''), COALESCE(cv.variant_name, ''),
			COALESCE(cv.selling_price, 0), $3
		FROM inventory.channel_product_variants cv
		LEFT JOIN inventory.channel_products cp ON cp.id = cv.channel_product_id AND cp.merchant_id = cv.merchant_id
		WHERE cv.merchant_id = $1 AND cv.id::text = $2`,
		merchantID, targetID, price)

	_, err := m.pool.Exec(ctx, `UPDATE inventory.channel_product_variants SET selling_price = $3, updated_at = now() WHERE merchant_id = $1 AND id::text = $2`,
		merchantID, targetID, price)
	return err
}

type PriceUpdateImpact struct {
	ID            string    `json:"id"`
	ProductName   string    `json:"product_name"`
	VariantName   string    `json:"variant_name"`
	ExternalSKU   string    `json:"external_sku"`
	OldPrice      float64   `json:"old_price"`
	NewPrice      float64   `json:"new_price"`
	UpdatedAt     time.Time `json:"updated_at"`
	SpanHours     float64   `json:"span_hours"`
	UnitsBefore   int       `json:"units_before"`
	UnitsAfter    int       `json:"units_after"`
	RevenueBefore float64   `json:"revenue_before"`
	RevenueAfter  float64   `json:"revenue_after"`
	ProfitBefore  float64   `json:"profit_before"`
	ProfitAfter   float64   `json:"profit_after"`
}

func (m *Module) ListPriceUpdateImpacts(ctx context.Context, sc Scope, channelAccountID string) ([]PriceUpdateImpact, error) {
	out := []PriceUpdateImpact{}
	rows, err := m.pool.Query(ctx, `
		SELECT
			u.id::text, u.product_name, u.variant_name, u.external_sku,
			u.old_price::float8, u.new_price::float8, u.created_at,
			COALESCE(u.master_variant_id::text, '')
		FROM finance.listing_price_updates u
		WHERE u.merchant_id = $1
		  AND ($2 = '' OR u.channel_account_id::text = $2)
		ORDER BY u.created_at DESC
		LIMIT 25`, sc.MerchantID, strings.TrimSpace(channelAccountID))
	if err != nil {
		return out, nil
	}
	type rawRow struct {
		item      PriceUpdateImpact
		masterVID string
	}
	var list []rawRow
	for rows.Next() {
		var r rawRow
		if err := rows.Scan(
			&r.item.ID, &r.item.ProductName, &r.item.VariantName, &r.item.ExternalSKU,
			&r.item.OldPrice, &r.item.NewPrice, &r.item.UpdatedAt, &r.masterVID,
		); err == nil {
			list = append(list, r)
		}
	}
	rows.Close()

	now := time.Now()
	for _, r := range list {
		it := r.item
		span := now.Sub(it.UpdatedAt)
		if span < 5*time.Minute {
			span = 5 * time.Minute
		}
		if span > 30*24*time.Hour {
			span = 30 * 24 * time.Hour
		}
		it.SpanHours = math.Round((span.Hours())*10) / 10
		if r.masterVID != "" || it.ExternalSKU != "" {
			measure := func(from, to time.Time) (units int, rev float64, prof float64) {
				var cogs float64
				_ = m.pool.QueryRow(ctx, `
					SELECT
						COALESCE(SUM(oi.quantity), 0)::int,
						COALESCE(SUM(oi.quantity * oi.deal_price), 0)::float8,
						COALESCE(SUM(oi.quantity * COALESCE(v.cost_price, 0)), 0)::float8
					FROM inventory.orders o
					JOIN inventory.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
					LEFT JOIN inventory.product_variants v ON v.id = oi.variant_id AND v.merchant_id = o.merchant_id
					WHERE o.merchant_id = $1
					  AND ($2 = '' OR o.channel_account_id::text = $2)
					  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
					  AND o.order_date >= $3 AND o.order_date < $4
					  AND (
					       ($5 <> '' AND oi.variant_id::text = $5)
					    OR ($6 <> '' AND LOWER(COALESCE(oi.external_sku, '')) = LOWER($6))
					  )`,
					sc.MerchantID, strings.TrimSpace(channelAccountID), from, to, r.masterVID, it.ExternalSKU,
				).Scan(&units, &rev, &cogs)
				// Approximate net payout after ~16% marketplace fee + HPP
				return units, math.Round(rev), math.Round(rev*0.84 - cogs)
			}
			it.UnitsAfter, it.RevenueAfter, it.ProfitAfter = measure(it.UpdatedAt, it.UpdatedAt.Add(span))
			it.UnitsBefore, it.RevenueBefore, it.ProfitBefore = measure(it.UpdatedAt.Add(-span), it.UpdatedAt)
		}
		out = append(out, it)
	}
	return out, nil
}
