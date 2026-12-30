package synchub

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"PROVIO/api/internal/infrastructure/providers/tiktok"
	"PROVIO/api/internal/infrastructure/providers/tokopedia"
	"errors"
)

// MarketplaceAccountAuth carries resolved shop identifier & decrypted OAuth token
// for external marketplace adapters (TikTok Shop, Tokopedia).
type MarketplaceAccountAuth struct {
	ExternalShopID string
	ShopCipher     string
	AccessToken    string
}

// MarketplaceAuthResolver resolves credentials for a channelAccountID without coupling
// SyncHub to database or vault internals.
type MarketplaceAuthResolver interface {
	ResolveMarketplaceAccountAuth(ctx context.Context, sellerID, channelCode, channelAccountID string) (MarketplaceAccountAuth, error)
}

// TikTokShopChannelAdapter adapts TikTok Shop Open API (v202309) to synchub.ChannelAdapter.
type TikTokShopChannelAdapter struct {
	client   *tiktok.Client
	resolver MarketplaceAuthResolver
}

func NewTikTokShopChannelAdapter(client *tiktok.Client, resolver MarketplaceAuthResolver) *TikTokShopChannelAdapter {
	if client == nil {
		client = tiktok.NewClient(tiktok.LoadConfigFromEnv())
	}
	return &TikTokShopChannelAdapter{client: client, resolver: resolver}
}

func (a *TikTokShopChannelAdapter) ChannelCode() string { return "TIKTOK_SHOP" }

func (a *TikTokShopChannelAdapter) resolveAuth(ctx context.Context, sellerID, accountID string) (tiktok.ShopAuth, error) {
	if a.resolver == nil {
		return tiktok.ShopAuth{}, fmt.Errorf("tiktok credential resolver belum dikonfigurasi")
	}
	ma, err := a.resolver.ResolveMarketplaceAccountAuth(ctx, sellerID, "TIKTOK_SHOP", accountID)
	if err != nil {
		return tiktok.ShopAuth{}, err
	}
	return tiktok.ShopAuth{
		ShopID:      ma.ExternalShopID,
		ShopCipher:  ma.ShopCipher,
		AccessToken: ma.AccessToken,
	}, nil
}

func (a *TikTokShopChannelAdapter) PullCatalogToStaging(ctx context.Context, sellerID, channelAccountID string) (int, int, error) {
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return 0, 0, err
	}
	res, err := a.client.SearchAllProducts(ctx, auth)
	if err != nil && !errors.Is(err, tiktok.ErrPageLimitReached) {
		return 0, 0, err
	}
	variants := 0
	for _, p := range res.Products {
		variants += max(1, len(p.SKUs))
	}
	return len(res.Products), variants, nil
}

func (a *TikTokShopChannelAdapter) PushProduct(ctx context.Context, sellerID, channelAccountID string, payload OutboundProductPayload) (OutboundProductResult, error) {
	productID := strings.TrimSpace(payload.ExternalProductID)
	if productID == "" {
		return OutboundProductResult{}, fmt.Errorf("TikTok Shop membutuhkan external_product_id terdaftar (petakan terlebih dahulu pada SKU Mapping)")
	}
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return OutboundProductResult{}, err
	}

	hasField := func(f string) bool {
		return len(payload.SelectedFields) == 0 || slices.Contains(payload.SelectedFields, f)
	}

	req := tiktok.PartialEditRequest{}
	if hasField("name") {
		req.Title = strings.TrimSpace(payload.Name)
	}
	if hasField("description") {
		req.Description = strings.TrimSpace(payload.Description)
	}
	pushSKU := hasField("sku")
	pushPrice := hasField("selling_price")
	if pushSKU || pushPrice {
		for _, v := range payload.Variants {
			item := tiktok.PartialEditSKU{ID: strings.TrimSpace(v.ExternalVariantID)}
			if pushSKU {
				sku := strings.TrimSpace(v.MasterSKU)
				if sku == "" {
					sku = strings.TrimSpace(v.ExternalSKU)
				}
				item.SellerSKU = sku
			}
			if pushPrice && v.SellingPrice > 0 {
				item.Price = &tiktok.PriceInput{
					Amount:   strconv.FormatInt(int64(v.SellingPrice), 10),
					Currency: "IDR",
				}
			}
			req.SKUs = append(req.SKUs, item)
		}
	}

	res, err := a.client.PartialEditProduct(ctx, auth, productID, req)
	if err != nil {
		return OutboundProductResult{}, err
	}

	out := OutboundProductResult{
		ExternalProductID: res.ProductID,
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

func (a *TikTokShopChannelAdapter) PushStock(ctx context.Context, sellerID, channelAccountID, externalProductID, externalVariantID, _ string, availableQty int) error {
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	return a.client.UpdateInventory(ctx, auth, externalProductID, []tiktok.InventorySKUUpdate{
		{
			ID:        strings.TrimSpace(externalVariantID),
			Inventory: []tiktok.InventoryWarehouseQty{{Quantity: max(0, availableQty)}},
		},
	})
}

// TokopediaChannelAdapter adapts Tokopedia Seller API (fs_id) to synchub.ChannelAdapter.
type TokopediaChannelAdapter struct {
	client   *tokopedia.Client
	resolver MarketplaceAuthResolver
}

func NewTokopediaChannelAdapter(client *tokopedia.Client, resolver MarketplaceAuthResolver) *TokopediaChannelAdapter {
	if client == nil {
		client = tokopedia.NewClient(tokopedia.LoadConfigFromEnv())
	}
	return &TokopediaChannelAdapter{client: client, resolver: resolver}
}

func (a *TokopediaChannelAdapter) ChannelCode() string { return "TOKOPEDIA" }

func (a *TokopediaChannelAdapter) resolveAuth(ctx context.Context, sellerID, accountID string) (tokopedia.ShopAuth, error) {
	if a.resolver == nil {
		return tokopedia.ShopAuth{}, fmt.Errorf("tokopedia credential resolver belum dikonfigurasi")
	}
	ma, err := a.resolver.ResolveMarketplaceAccountAuth(ctx, sellerID, "TOKOPEDIA", accountID)
	if err != nil {
		return tokopedia.ShopAuth{}, err
	}
	return tokopedia.ShopAuth{
		ShopID:      ma.ExternalShopID,
		AccessToken: ma.AccessToken,
	}, nil
}

func (a *TokopediaChannelAdapter) PullCatalogToStaging(ctx context.Context, sellerID, channelAccountID string) (int, int, error) {
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return 0, 0, err
	}
	items, err := a.client.ListAllProducts(ctx, auth)
	if err != nil {
		return 0, 0, err
	}
	return len(items), len(items), nil
}

func (a *TokopediaChannelAdapter) PushProduct(ctx context.Context, sellerID, channelAccountID string, payload OutboundProductPayload) (OutboundProductResult, error) {
	prodID, err := strconv.ParseInt(strings.TrimSpace(payload.ExternalProductID), 10, 64)
	if err != nil || prodID <= 0 {
		return OutboundProductResult{}, fmt.Errorf("Tokopedia membutuhkan product_id numerik terdaftar (petakan terlebih dahulu pada SKU Mapping)")
	}
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return OutboundProductResult{}, err
	}

	hasField := func(f string) bool {
		return len(payload.SelectedFields) == 0 || slices.Contains(payload.SelectedFields, f)
	}

	editItem := tokopedia.ProductEditV3Item{ID: prodID}
	needEdit := false
	if hasField("name") && strings.TrimSpace(payload.Name) != "" {
		editItem.Name = strings.TrimSpace(payload.Name)
		needEdit = true
	}
	if hasField("description") && strings.TrimSpace(payload.Description) != "" {
		editItem.Description = strings.TrimSpace(payload.Description)
		needEdit = true
	}
	if hasField("sku") && strings.TrimSpace(payload.MasterSKU) != "" {
		editItem.SKU = strings.TrimSpace(payload.MasterSKU)
		needEdit = true
	}
	if needEdit {
		if err := a.client.EditProductsV3(ctx, auth, []tokopedia.ProductEditV3Item{editItem}); err != nil {
			return OutboundProductResult{}, err
		}
	}

	if hasField("selling_price") {
		var prices []tokopedia.PriceUpdateItem
		for _, v := range payload.Variants {
			if v.SellingPrice <= 0 {
				continue
			}
			varID, _ := strconv.ParseInt(strings.TrimSpace(v.ExternalVariantID), 10, 64)
			if varID <= 0 {
				varID = prodID
			}
			prices = append(prices, tokopedia.PriceUpdateItem{
				ProductID: varID,
				SKU:       strings.TrimSpace(v.MasterSKU),
				NewPrice:  v.SellingPrice,
			})
		}
		if len(prices) > 0 {
			if err := a.client.UpdatePriceOnly(ctx, auth, prices); err != nil {
				return OutboundProductResult{}, err
			}
		}
	}

	out := OutboundProductResult{
		ExternalProductID: strconv.FormatInt(prodID, 10),
		VariantIDs:        make(map[string]string),
		ExternalSKUs:      make(map[string]string),
		Action:            "UPDATED",
		ParentSKU:         editItem.SKU,
	}
	for _, v := range payload.Variants {
		out.VariantIDs[v.VariantID] = v.ExternalVariantID
		out.ExternalSKUs[v.VariantID] = strings.TrimSpace(v.MasterSKU)
	}
	return out, nil
}

func (a *TokopediaChannelAdapter) PushStock(ctx context.Context, sellerID, channelAccountID, externalProductID, externalVariantID, internalSKU string, availableQty int) error {
	auth, err := a.resolveAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	targetID, _ := strconv.ParseInt(strings.TrimSpace(externalVariantID), 10, 64)
	if targetID <= 0 {
		targetID, _ = strconv.ParseInt(strings.TrimSpace(externalProductID), 10, 64)
	}
	return a.client.UpdateStockOnly(ctx, auth, []tokopedia.StockUpdateItem{
		{
			ProductID: targetID,
			SKU:       strings.TrimSpace(internalSKU),
			NewStock:  max(0, availableQty),
		},
	})
}
