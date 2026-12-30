package channeladapters

import (
	"PROVIO/api/internal/application/synchub"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"PROVIO/api/internal/infrastructure/providers/shopify"
	"errors"
)

// ShopifyChannelAdapter adapts Shopify Admin API (2024-10) to synchub.ChannelAdapter.
type ShopifyChannelAdapter struct {
	client   *shopify.Client
	resolver synchub.MarketplaceAuthResolver
}

func NewShopifyChannelAdapter(client *shopify.Client, resolver synchub.MarketplaceAuthResolver) *ShopifyChannelAdapter {
	if client == nil {
		client = shopify.NewClient(shopify.LoadConfigFromEnv())
	}
	return &ShopifyChannelAdapter{client: client, resolver: resolver}
}

func (a *ShopifyChannelAdapter) ChannelCode() string { return "SHOPIFY" }

func (a *ShopifyChannelAdapter) resolveAuth(ctx context.Context, sellerID, accountID string) (shopify.ShopAuth, error) {
	if a.resolver == nil {
		return shopify.ShopAuth{}, fmt.Errorf("shopify credential resolver belum dikonfigurasi")
	}
	ma, err := a.resolver.ResolveMarketplaceAccountAuth(ctx, sellerID, "SHOPIFY", accountID)
	if err != nil {
		return shopify.ShopAuth{}, err
	}
	return shopify.ShopAuth{
		ShopDomain:  ma.ExternalShopID,
		AccessToken: ma.AccessToken,
	}, nil
}

func (a *ShopifyChannelAdapter) PullCatalogToStaging(ctx context.Context, sellerID, channelAccountID string) (int, int, error) {
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return 0, 0, err
	}
	products, err := a.client.ListProducts(ctx, auth, 250)
	if err != nil && !errors.Is(err, shopify.ErrPageLimitReached) {
		return 0, 0, err
	}
	variants := 0
	for _, p := range products {
		variants += max(1, len(p.Variants))
	}
	return len(products), variants, nil
}

func (a *ShopifyChannelAdapter) PushProduct(ctx context.Context, sellerID, channelAccountID string, payload synchub.OutboundProductPayload) (synchub.OutboundProductResult, error) {
	prodID, err := strconv.ParseInt(strings.TrimSpace(payload.ExternalProductID), 10, 64)
	if err != nil || prodID <= 0 {
		return synchub.OutboundProductResult{}, fmt.Errorf("Shopify membutuhkan external_product_id numerik terdaftar (sinkronkan katalog atau petakan SKU terlebih dahulu)")
	}
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return synchub.OutboundProductResult{}, err
	}

	hasField := func(f string) bool {
		return len(payload.SelectedFields) == 0 || slices.Contains(payload.SelectedFields, f)
	}

	in := shopify.ProductUpdateInput{ID: prodID}
	if hasField("name") {
		in.Title = strings.TrimSpace(payload.Name)
	}
	if hasField("description") {
		in.BodyHTML = strings.TrimSpace(payload.Description)
	}
	pushSKU := hasField("sku")
	pushPrice := hasField("selling_price")
	if pushSKU || pushPrice {
		for _, v := range payload.Variants {
			vid, vErr := strconv.ParseInt(strings.TrimSpace(v.ExternalVariantID), 10, 64)
			if vErr != nil || vid <= 0 {
				continue
			}
			vu := shopify.VariantUpdateInput{ID: vid}
			if pushSKU {
				sku := strings.TrimSpace(v.MasterSKU)
				if sku == "" {
					sku = strings.TrimSpace(v.ExternalSKU)
				}
				vu.SKU = sku
			}
			if pushPrice && v.SellingPrice > 0 {
				vu.Price = strconv.FormatFloat(v.SellingPrice, 'f', 2, 64)
			}
			in.Variants = append(in.Variants, vu)
		}
	}

	updated, err := a.client.UpdateProduct(ctx, auth, in)
	if err != nil {
		return synchub.OutboundProductResult{}, err
	}

	out := synchub.OutboundProductResult{
		ExternalProductID: strconv.FormatInt(updated.ID, 10),
		VariantIDs:        make(map[string]string),
		ExternalSKUs:      make(map[string]string),
		Action:            "UPDATED",
		ParentSKU:         strings.TrimSpace(payload.MasterSKU),
		PushedVariantSKUs: make(map[string]string),
	}
	for _, v := range payload.Variants {
		out.VariantIDs[v.VariantID] = v.ExternalVariantID
		sku := strings.TrimSpace(v.MasterSKU)
		out.ExternalSKUs[v.VariantID] = sku
		if pushSKU && sku != "" {
			out.PushedVariantSKUs[v.VariantID] = sku
		}
	}
	return out, nil
}

func (a *ShopifyChannelAdapter) PushStock(ctx context.Context, sellerID, channelAccountID, _, externalVariantID, _ string, availableQty int) error {
	varID, err := strconv.ParseInt(strings.TrimSpace(externalVariantID), 10, 64)
	if err != nil || varID <= 0 {
		return fmt.Errorf("Shopify membutuhkan external_variant_id numerik valid untuk update stok")
	}
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	variant, err := a.client.GetVariant(ctx, auth, varID)
	if err != nil {
		return err
	}
	if variant.InventoryItemID <= 0 {
		return fmt.Errorf("Shopify variant %d tidak memiliki inventory_item_id", varID)
	}
	locs, err := a.client.ListLocations(ctx, auth)
	if err != nil {
		return err
	}
	var locationID int64
	for _, loc := range locs {
		if loc.Active {
			locationID = loc.ID
			break
		}
	}
	if locationID == 0 && len(locs) > 0 {
		locationID = locs[0].ID
	}
	if locationID == 0 {
		return fmt.Errorf("toko Shopify tidak memiliki lokasi gudang aktif")
	}
	return a.client.SetInventoryLevel(ctx, auth, locationID, variant.InventoryItemID, max(0, availableQty))
}
