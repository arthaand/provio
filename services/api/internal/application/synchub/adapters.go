package synchub

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"sentrix/api/internal/application/channelintegration"
	"sentrix/api/internal/infrastructure/providers/loopa"
	"sentrix/api/internal/infrastructure/providers/shopee"
	"sentrix/api/internal/ports/providers"
)

// ShopeeAdapterDeps supplies credential and partner config resolution without coupling
// the Synchronization Engine directly to transport internals.
type ShopeeAdapterDeps interface {
	SyncShopeeAccountCatalogOnly(ctx context.Context, sellerID, channelAccountID string) (channelintegration.SyncSummary, error)
	BuildLiveShopeeClient(ctx context.Context, sellerID, channelAccountID string) (*shopee.Client, shopee.ShopAuth, error)
}

type LoopaAdapterDeps interface {
	SyncLoopaAccount(ctx context.Context, sellerID, channelAccountID string) (channelintegration.SyncSummary, error)
	BuildLiveLoopaClient(ctx context.Context, sellerID, channelAccountID string) (*loopa.SentrixProviderClient, string, providers.ShopCredential, error)
}

// ShopeeChannelAdapter adapts Shopee Open Platform v2 to synchub.ChannelAdapter.
type ShopeeChannelAdapter struct {
	deps ShopeeAdapterDeps
}

func NewShopeeChannelAdapter(deps ShopeeAdapterDeps) *ShopeeChannelAdapter {
	return &ShopeeChannelAdapter{deps: deps}
}

func (a *ShopeeChannelAdapter) ChannelCode() string { return "SHOPEE" }

func (a *ShopeeChannelAdapter) PullCatalogToStaging(ctx context.Context, sellerID, channelAccountID string) (int, int, error) {
	if a.deps == nil {
		return 0, 0, fmt.Errorf("shopee adapter not configured")
	}
	sum, err := a.deps.SyncShopeeAccountCatalogOnly(ctx, sellerID, channelAccountID)
	return sum.ProductsSynced, sum.VariantsSynced, err
}

func (a *ShopeeChannelAdapter) PushProduct(ctx context.Context, sellerID, channelAccountID string, payload OutboundProductPayload) (OutboundProductResult, error) {
	if a.deps == nil {
		return OutboundProductResult{}, fmt.Errorf("shopee adapter not configured")
	}
	itemID, err := strconv.ParseInt(strings.TrimSpace(payload.ExternalProductID), 10, 64)
	if err != nil || itemID <= 0 {
		return OutboundProductResult{}, fmt.Errorf("Shopee membutuhkan item_id terdaftar untuk update produk (petakan SKU terlebih dahulu pada SKU Mapping)")
	}
	client, auth, err := a.deps.BuildLiveShopeeClient(ctx, sellerID, channelAccountID)
	if err != nil {
		return OutboundProductResult{}, err
	}

	hasField := func(f string) bool {
		return len(payload.SelectedFields) == 0 || slices.Contains(payload.SelectedFields, f)
	}

	updReq := shopee.UpdateItemRequest{ItemID: itemID}
	needMeta := false
	if hasField("name") && strings.TrimSpace(payload.Name) != "" {
		updReq.ItemName = payload.Name
		needMeta = true
	}
	if hasField("description") && strings.TrimSpace(payload.Description) != "" {
		updReq.Description = payload.Description
		needMeta = true
	}
	pushSKU := hasField("sku")
	if pushSKU && strings.TrimSpace(payload.MasterSKU) != "" {
		parentSKU := strings.TrimSpace(payload.MasterSKU)
		if len(parentSKU) > shopee.MaxSKULength {
			return OutboundProductResult{}, fmt.Errorf("SKU induk %q melebihi %d karakter", parentSKU, shopee.MaxSKULength)
		}
		updReq.ItemSKU = parentSKU
		needMeta = true
	}
	if hasField("status") {
		if strings.EqualFold(payload.Status, "INACTIVE") || strings.EqualFold(payload.Status, "ARCHIVED") {
			updReq.ItemStatus = "UNLIST"
		} else {
			updReq.ItemStatus = "NORMAL"
		}
		needMeta = true
	}
	if needMeta {
		if err := client.UpdateItem(ctx, auth, updReq); err != nil {
			return OutboundProductResult{}, err
		}
	}

	var pushedVariantSKUs map[string]string
	if pushSKU {
		pushedVariantSKUs, err = pushShopeeVariantSKUs(ctx, client, auth, itemID, payload.Variants)
		if err != nil {
			return OutboundProductResult{}, err
		}
	}

	if hasField("selling_price") {
		var prices []shopee.UpdatePriceItem
		for _, v := range payload.Variants {
			if v.SellingPrice <= 0 {
				continue
			}
			mID, _ := strconv.ParseInt(strings.TrimSpace(v.ExternalVariantID), 10, 64)
			prices = append(prices, shopee.UpdatePriceItem{
				ModelID:       max(int64(0), mID),
				OriginalPrice: v.SellingPrice,
			})
		}
		if len(prices) > 0 {
			if err := client.UpdatePrice(ctx, auth, shopee.UpdatePriceRequest{
				ItemID:    itemID,
				PriceList: prices,
			}); err != nil {
				return OutboundProductResult{}, err
			}
		}
	}

	out := OutboundProductResult{
		ExternalProductID: strconv.FormatInt(itemID, 10),
		VariantIDs:        make(map[string]string),
		ExternalSKUs:      make(map[string]string),
		Action:            "UPDATED",
		ParentSKU:         updReq.ItemSKU,
		PushedVariantSKUs: pushedVariantSKUs,
	}
	for _, v := range payload.Variants {
		out.VariantIDs[v.VariantID] = v.ExternalVariantID
		out.ExternalSKUs[v.VariantID] = v.ExternalSKU
	}
	return out, nil
}

// shopeeModelSKUClient is the part of the Shopee client used to push variation SKUs.
type shopeeModelSKUClient interface {
	UpdateModel(ctx context.Context, auth shopee.ShopAuth, req shopee.UpdateModelRequest) error
	GetModelList(ctx context.Context, auth shopee.ShopAuth, itemID int64) ([]shopee.ModelDetail, error)
}

// pushShopeeVariantSKUs sets each mapped model's model_sku to the SENTRIX variant SKU,
// then reads the models back and fails unless Shopee holds every requested SKU.
// Variants without a Shopee model_id (items without variations) are covered by item_sku.
// It returns MasterVariantID -> SKU for the confirmed models.
func pushShopeeVariantSKUs(ctx context.Context, client shopeeModelSKUClient, auth shopee.ShopAuth,
	itemID int64, variants []OutboundVariantPayload) (map[string]string, error) {
	want := make(map[int64]string)
	variantOf := make(map[int64]string)
	var order []int64
	for _, v := range variants {
		modelID, _ := strconv.ParseInt(strings.TrimSpace(v.ExternalVariantID), 10, 64)
		sku := strings.TrimSpace(v.MasterSKU)
		if modelID <= 0 || sku == "" {
			continue
		}
		if len(sku) > shopee.MaxSKULength {
			return nil, fmt.Errorf("SKU variasi %q melebihi %d karakter", sku, shopee.MaxSKULength)
		}
		if _, dup := want[modelID]; dup {
			return nil, fmt.Errorf("model Shopee %d dipetakan ke lebih dari satu varian SENTRIX; perbaiki SKU Mapping", modelID)
		}
		want[modelID] = sku
		variantOf[modelID] = v.VariantID
		order = append(order, modelID)
	}
	if len(order) == 0 {
		return nil, nil
	}

	for start := 0; start < len(order); start += shopee.MaxModelsPerUpdate {
		end := min(start+shopee.MaxModelsPerUpdate, len(order))
		req := shopee.UpdateModelRequest{ItemID: itemID}
		for _, id := range order[start:end] {
			req.Model = append(req.Model, shopee.UpdateModelItem{ModelID: id, ModelSKU: want[id]})
		}
		if err := client.UpdateModel(ctx, auth, req); err != nil {
			return nil, fmt.Errorf("update SKU variasi Shopee: %w", err)
		}
	}

	models, err := client.GetModelList(ctx, auth, itemID)
	if err != nil {
		return nil, fmt.Errorf("verifikasi SKU variasi Shopee: %w", err)
	}
	got := make(map[int64]string, len(models))
	for _, m := range models {
		got[m.ModelID] = strings.TrimSpace(m.ModelSKU)
	}
	confirmed := make(map[string]string, len(order))
	var mismatches []string
	for _, id := range order {
		if got[id] == want[id] {
			confirmed[variantOf[id]] = want[id]
			continue
		}
		if len(mismatches) < 5 {
			mismatches = append(mismatches, fmt.Sprintf("model %d: diminta %q, Shopee %q", id, want[id], got[id]))
		}
	}
	if len(confirmed) < len(order) {
		return nil, fmt.Errorf("Shopee belum menerapkan %d dari %d SKU variasi (%s)",
			len(order)-len(confirmed), len(order), strings.Join(mismatches, "; "))
	}
	return confirmed, nil
}

func (a *ShopeeChannelAdapter) PushStock(ctx context.Context, sellerID, channelAccountID, externalProductID, externalVariantID, _ string, availableQty int) error {
	if a.deps == nil {
		return fmt.Errorf("shopee adapter not configured")
	}
	itemID, err := strconv.ParseInt(strings.TrimSpace(externalProductID), 10, 64)
	if err != nil || itemID <= 0 {
		return fmt.Errorf("invalid shopee item_id %q", externalProductID)
	}
	modelID, _ := strconv.ParseInt(strings.TrimSpace(externalVariantID), 10, 64)
	if modelID < 0 {
		modelID = 0
	}

	client, auth, err := a.deps.BuildLiveShopeeClient(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	_, err = client.UpdateStock(ctx, auth, shopee.UpdateStockRequest{
		ItemID: itemID,
		StockList: []shopee.StockItem{
			{
				ModelID: modelID,
				SellerStock: []shopee.SellerStock{
					{Stock: int64(max(0, availableQty))},
				},
			},
		},
	})
	return err
}

// LoopaChannelAdapter adapts Loopa's sentrix-providers (:8078 -> catalog-service :8080)
// to synchub.ChannelAdapter for both Inbound Pull and Outbound Product/Stock Publishing.

// ControlledProductFields are the listing fields a seller can choose to keep per store
// in Sync Settings → Sinkronisasi Produk.
var ControlledProductFields = []string{"name", "description", "selling_price"}

// keepFieldsFor returns the controlled fields NOT selected for this push, which the
// channel must keep unchanged (Loopa upserts are full-replace, so they are sent explicitly).
func keepFieldsFor(selected []string) []string {
	if len(selected) == 0 {
		return nil
	}
	var keep []string
	for _, f := range ControlledProductFields {
		if !slices.Contains(selected, f) {
			keep = append(keep, f)
		}
	}
	return keep
}
type LoopaChannelAdapter struct {
	deps LoopaAdapterDeps
}

func NewLoopaChannelAdapter(deps LoopaAdapterDeps) *LoopaChannelAdapter {
	return &LoopaChannelAdapter{deps: deps}
}

func (a *LoopaChannelAdapter) ChannelCode() string { return "LOOPA" }

func (a *LoopaChannelAdapter) PullCatalogToStaging(ctx context.Context, sellerID, channelAccountID string) (int, int, error) {
	if a.deps == nil {
		return 0, 0, fmt.Errorf("loopa adapter not configured")
	}
	sum, err := a.deps.SyncLoopaAccount(ctx, sellerID, channelAccountID)
	return sum.ProductsSynced, sum.VariantsSynced, err
}

func (a *LoopaChannelAdapter) PushProduct(ctx context.Context, sellerID, channelAccountID string, payload OutboundProductPayload) (OutboundProductResult, error) {
	if a.deps == nil {
		return OutboundProductResult{}, fmt.Errorf("loopa adapter not configured")
	}
	client, loopaStoreID, cred, err := a.deps.BuildLiveLoopaClient(ctx, sellerID, channelAccountID)
	if err != nil {
		return OutboundProductResult{}, err
	}

	skus := make([]loopa.UpsertSKUInput, 0, len(payload.Variants))
	totalStock := 0
	basePrice := payload.SellingPrice
	for _, v := range payload.Variants {
		p := v.SellingPrice
		if p <= 0 {
			p = basePrice
		}
		if p <= 0 {
			p = 1000
		}
		if basePrice <= 0 {
			basePrice = p
		}
		extSKU := strings.TrimSpace(v.ExternalSKU)
		if extSKU == "" {
			extSKU = strings.TrimSpace(v.MasterSKU)
		}
		skus = append(skus, loopa.UpsertSKUInput{
			ID:          strings.TrimSpace(v.ExternalVariantID),
			SKUCode:     extSKU,
			SKUName:     strings.TrimSpace(v.VariantName),
			Price:       p,
			Stock:       max(0, v.AvailableStock),
			WeightGrams: float64(max(0, v.WeightGrams)),
			ImageURL:    strings.TrimSpace(v.ImageURL),
		})
		totalStock += max(0, v.AvailableStock)
	}
	if basePrice <= 0 {
		basePrice = 1000
	}

	images := append([]string(nil), payload.Images...)
	if len(images) == 0 && strings.TrimSpace(payload.ImageURL) != "" {
		images = []string{strings.TrimSpace(payload.ImageURL)}
	}
	primaryImg := strings.TrimSpace(payload.ImageURL)
	if primaryImg == "" && len(images) > 0 {
		primaryImg = images[0]
	}

	res, err := client.UpsertStoreProduct(ctx, loopaStoreID, loopa.UpsertProductInput{
		ExternalProductID: strings.TrimSpace(payload.ExternalProductID),
		ParentSKU:         strings.TrimSpace(payload.MasterSKU),
		Name:              payload.Name,
		Description:       payload.Description,
		Brand:             payload.Brand,
		Category:          payload.Category,
		Subcategory:       payload.Subcategory,
		CategoryID:        payload.CategoryID,
		SubcategoryID:     payload.SubcategoryID,
		HasVariant:        len(skus) > 1,
		Price:             basePrice,
		Stock:             totalStock,
		WeightGrams:       float64(max(100, payload.WeightGrams)),
		ImageURL:          primaryImg,
		Images:            images,
		Status:            payload.Status,
		SKUs:              skus,
		KeepFields:        keepFieldsFor(payload.SelectedFields),
	}, cred.AccessToken)
	if err != nil {
		return OutboundProductResult{}, err
	}

	out := OutboundProductResult{
		ExternalProductID: res.Product.ID,
		VariantIDs:        make(map[string]string),
		ExternalSKUs:      make(map[string]string),
		Action:            res.Action,
	}
	byCode := make(map[string]loopa.CatalogSKU, len(res.Product.SKUs))
	for _, s := range res.Product.SKUs {
		byCode[NormalizeSKU(s.SKUCode)] = s
	}
	for i, v := range payload.Variants {
		lookup := NormalizeSKU(v.ExternalSKU)
		if lookup == "" {
			lookup = NormalizeSKU(v.MasterSKU)
		}
		if matched, ok := byCode[lookup]; ok {
			out.VariantIDs[v.VariantID] = matched.ID
			out.ExternalSKUs[v.VariantID] = matched.SKUCode
		} else if i < len(res.Product.SKUs) {
			out.VariantIDs[v.VariantID] = res.Product.SKUs[i].ID
			out.ExternalSKUs[v.VariantID] = res.Product.SKUs[i].SKUCode
		}
	}
	return out, nil
}

func (a *LoopaChannelAdapter) PushStock(ctx context.Context, sellerID, channelAccountID, _, externalVariantID, _ string, availableQty int) error {
	if a.deps == nil {
		return fmt.Errorf("loopa adapter not configured")
	}
	if strings.TrimSpace(externalVariantID) == "" {
		return fmt.Errorf("missing loopa sku_id on mapping")
	}
	client, loopaStoreID, cred, err := a.deps.BuildLiveLoopaClient(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	return client.UpdateSKUStock(ctx, loopaStoreID, externalVariantID, max(0, availableQty), "SENTRIX_INVENTORY_SYNC", cred.AccessToken)
}
