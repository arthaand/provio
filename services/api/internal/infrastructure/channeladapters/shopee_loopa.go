package channeladapters

import (
	"PROVIO/api/internal/application/synchub"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/loopa"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/ports/providers"
)

// ShopeeAdapterDeps supplies credential and partner config resolution without coupling
// the Synchronization Engine directly to transport internals.
type ShopeeAdapterDeps interface {
	SyncShopeeAccountCatalogOnly(ctx context.Context, sellerID, channelAccountID string) (channelintegration.SyncSummary, error)
	ShopeeAccess(ctx context.Context, sellerID, channelAccountID string) (channelintegration.ShopeeAppConfig, channelintegration.ShopeeShopAuth, error)
}

type LoopaAdapterDeps interface {
	SyncLoopaAccount(ctx context.Context, sellerID, channelAccountID string) (channelintegration.SyncSummary, error)
	LoopaAccess(ctx context.Context, sellerID, channelAccountID string) (channelintegration.LoopaPartnerConfig, string, providers.ShopCredential, error)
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

func (a *ShopeeChannelAdapter) PushProduct(ctx context.Context, sellerID, channelAccountID string, payload synchub.OutboundProductPayload) (synchub.OutboundProductResult, error) {
	if a.deps == nil {
		return synchub.OutboundProductResult{}, fmt.Errorf("shopee adapter not configured")
	}
	client, auth, err := liveShopeeClient(ctx, a.deps, sellerID, channelAccountID)
	if err != nil {
		return synchub.OutboundProductResult{}, err
	}
	extID := strings.TrimSpace(payload.ExternalProductID)
	if extID == "" {
		return a.createShopeeListing(ctx, sellerID, client, auth, payload)
	}
	itemID, err := strconv.ParseInt(extID, 10, 64)
	if err != nil || itemID <= 0 {
		return synchub.OutboundProductResult{}, fmt.Errorf("item_id Shopee tidak valid (%q) untuk update produk", extID)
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
			return synchub.OutboundProductResult{}, fmt.Errorf("SKU induk %q melebihi %d karakter", parentSKU, shopee.MaxSKULength)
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
			return synchub.OutboundProductResult{}, err
		}
	}

	var pushedVariantSKUs map[string]string
	if pushSKU {
		pushedVariantSKUs, err = pushShopeeVariantSKUs(ctx, client, auth, itemID, payload.Variants)
		if err != nil {
			return synchub.OutboundProductResult{}, err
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
				return synchub.OutboundProductResult{}, err
			}
		}
	}

	out := synchub.OutboundProductResult{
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

// pushShopeeVariantSKUs sets each mapped model's model_sku to the PROVIO variant SKU,
// then reads the models back and fails unless Shopee holds every requested SKU.
// Variants without a Shopee model_id (items without variations) are covered by item_sku.
// It returns MasterVariantID -> SKU for the confirmed models.
func pushShopeeVariantSKUs(ctx context.Context, client shopeeModelSKUClient, auth shopee.ShopAuth,
	itemID int64, variants []synchub.OutboundVariantPayload) (map[string]string, error) {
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
			return nil, fmt.Errorf("model Shopee %d dipetakan ke lebih dari satu varian PROVIO; perbaiki SKU Mapping", modelID)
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

	client, auth, err := liveShopeeClient(ctx, a.deps, sellerID, channelAccountID)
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

// LoopaChannelAdapter adapts Loopa's PROVIO-providers (:8078 -> catalog-service :8080)
// to synchub.ChannelAdapter for both Inbound Pull and Outbound Product/Stock Publishing.

// keepFieldsFor returns the controlled fields NOT selected for this push, which the
// channel must keep unchanged (Loopa upserts are full-replace, so they are sent explicitly).
func keepFieldsFor(selected []string) []string {
	if len(selected) == 0 {
		return nil
	}
	var keep []string
	for _, f := range synchub.ControlledProductFields {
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

func (a *LoopaChannelAdapter) PushProduct(ctx context.Context, sellerID, channelAccountID string, payload synchub.OutboundProductPayload) (synchub.OutboundProductResult, error) {
	if a.deps == nil {
		return synchub.OutboundProductResult{}, fmt.Errorf("loopa adapter not configured")
	}
	client, loopaStoreID, cred, err := a.loopaClient(ctx, sellerID, channelAccountID)
	if err != nil {
		return synchub.OutboundProductResult{}, err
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
		KeepFields: func() []string {
			if strings.TrimSpace(payload.ExternalProductID) == "" {
				return nil
			}
			return keepFieldsFor(payload.SelectedFields)
		}(),
	}, cred.AccessToken)
	if err != nil {
		return synchub.OutboundProductResult{}, err
	}

	out := synchub.OutboundProductResult{
		ExternalProductID: res.Product.ID,
		VariantIDs:        make(map[string]string),
		ExternalSKUs:      make(map[string]string),
		Action:            res.Action,
	}
	byCode := make(map[string]loopa.CatalogSKU, len(res.Product.SKUs))
	for _, s := range res.Product.SKUs {
		byCode[synchub.NormalizeSKU(s.SKUCode)] = s
	}
	for i, v := range payload.Variants {
		lookup := synchub.NormalizeSKU(v.ExternalSKU)
		if lookup == "" {
			lookup = synchub.NormalizeSKU(v.MasterSKU)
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
	client, loopaStoreID, cred, err := a.loopaClient(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	return client.UpdateSKUStock(ctx, loopaStoreID, externalVariantID, max(0, availableQty), "PROVIO_INVENTORY_SYNC", cred.AccessToken)
}

func (a *ShopeeChannelAdapter) createShopeeListing(
	ctx context.Context,
	sellerID string,
	destClient *shopee.Client,
	destAuth shopee.ShopAuth,
	payload synchub.OutboundProductPayload,
) (synchub.OutboundProductResult, error) {
	// 1. If the source account is Shopee and has a live item_id, read its full metadata
	//    (leaf category_id, brand, attributes, dimensions, images, and multi-tier structure).
	var (
		rawSrc   shopee.RawItemDetail
		srcTiers shopee.ItemTierAndModels
		hasSrc   bool
	)
	if strings.TrimSpace(payload.SourceChannelAccountID) != "" && strings.TrimSpace(payload.SourceExternalProductID) != "" {
		if srcItemID, err := strconv.ParseInt(strings.TrimSpace(payload.SourceExternalProductID), 10, 64); err == nil && srcItemID > 0 {
			if srcClient, srcAuth, err := liveShopeeClient(ctx, a.deps, sellerID, payload.SourceChannelAccountID); err == nil {
				if det, dErr := srcClient.GetRawItemDetail(ctx, srcAuth, srcItemID); dErr == nil {
					rawSrc = det
					hasSrc = true
					if det.HasModel {
						srcTiers, _ = srcClient.GetItemTierAndModels(ctx, srcAuth, srcItemID)
					}
				}
			}
		}
	}

	itemName := strings.TrimSpace(payload.Name)
	if itemName == "" && hasSrc {
		itemName = rawSrc.ItemName
	}
	if itemName == "" {
		return synchub.OutboundProductResult{}, fmt.Errorf("nama produk kosong, tidak dapat membuat produk di Shopee")
	}

	// 2. Upload product gallery images (max 9) to the destination Shopee shop's media space.
	var srcURLs []string
	if hasSrc && len(rawSrc.ImageURLs) > 0 {
		srcURLs = append(srcURLs, rawSrc.ImageURLs...)
	} else {
		srcURLs = append(srcURLs, payload.Images...)
		if len(srcURLs) == 0 && strings.TrimSpace(payload.ImageURL) != "" {
			srcURLs = append(srcURLs, strings.TrimSpace(payload.ImageURL))
		}
	}
	seenURL := map[string]bool{}
	imageIDCache := map[string]string{}
	var imageIDs []string
	for _, u := range srcURLs {
		u = strings.TrimSpace(u)
		if u == "" || seenURL[u] {
			continue
		}
		seenURL[u] = true
		id, err := destClient.UploadImageFromURL(ctx, destAuth, u)
		if err != nil {
			continue
		}
		imageIDCache[u] = id
		imageIDs = append(imageIDs, id)
		if len(imageIDs) >= 9 {
			break
		}
	}
	if len(imageIDs) == 0 {
		return synchub.OutboundProductResult{}, fmt.Errorf("produk %q membutuhkan minimal 1 gambar valid yang bisa diunggah ke Shopee", itemName)
	}

	// 3. Resolve leaf category_id.
	catID := int64(0)
	if hasSrc && rawSrc.CategoryID > 0 {
		catID = rawSrc.CategoryID
	} else {
		recID, recErr := destClient.RecommendCategory(ctx, destAuth, itemName)
		if recErr != nil {
			return synchub.OutboundProductResult{}, fmt.Errorf("gagal menentukan kategori Shopee untuk %q: %w", itemName, recErr)
		}
		catID = recID
	}

	// 4. Resolve destination shop enabled logistics channels (intersecting source if available).
	destChans, err := destClient.GetLogisticsChannels(ctx, destAuth)
	if err != nil {
		return synchub.OutboundProductResult{}, fmt.Errorf("ambil daftar jasa kirim Shopee tujuan: %w", err)
	}
	srcEnabled := map[int64]bool{}
	if hasSrc {
		for _, lc := range rawSrc.Logistics {
			if lc.Enabled {
				srcEnabled[lc.LogisticID] = true
			}
		}
	}
	var logits []shopee.ItemLogisticSetting
	for _, ch := range destChans {
		if ch.Enabled && ch.MaskChannelID == 0 {
			if len(srcEnabled) == 0 || srcEnabled[ch.LogisticsChannelID] {
				logits = append(logits, shopee.ItemLogisticSetting{LogisticID: ch.LogisticsChannelID, Enabled: true})
			}
		}
	}
	if len(logits) == 0 {
		for _, ch := range destChans {
			if ch.Enabled && ch.MaskChannelID == 0 {
				logits = append(logits, shopee.ItemLogisticSetting{LogisticID: ch.LogisticsChannelID, Enabled: true})
			}
		}
	}
	if len(logits) == 0 {
		return synchub.OutboundProductResult{}, fmt.Errorf("aktifkan minimal 1 jasa kirim di toko Shopee tujuan sebelum copy produk")
	}

	desc := strings.TrimSpace(payload.Description)
	if desc == "" && hasSrc {
		desc = rawSrc.Description
	}
	if len([]rune(desc)) < 20 {
		if desc == "" {
			desc = itemName + " — Produk original berkualitas siap kirim."
		} else {
			desc = desc + " — " + itemName
		}
	}

	weightKg := float64(payload.WeightGrams) / 1000.0
	if weightKg <= 0 && hasSrc && rawSrc.WeightKg > 0 {
		weightKg = rawSrc.WeightKg
	}
	if weightKg <= 0 {
		weightKg = 0.2
	}

	basePrice := payload.SellingPrice
	totalStock := 0
	for _, v := range payload.Variants {
		if basePrice <= 0 && v.SellingPrice > 0 {
			basePrice = v.SellingPrice
		}
		totalStock += max(0, v.AvailableStock)
	}
	if basePrice <= 0 && hasSrc && rawSrc.OrigPrice > 0 {
		basePrice = rawSrc.OrigPrice
	}
	if basePrice <= 0 {
		return synchub.OutboundProductResult{}, fmt.Errorf("harga jual produk %q belum diset (> 0) untuk dikirim ke Shopee", itemName)
	}

	itemStatus := "NORMAL"
	if strings.EqualFold(payload.Status, "INACTIVE") || strings.EqualFold(payload.Status, "ARCHIVED") {
		itemStatus = "UNLIST"
	}
	brandName := strings.TrimSpace(payload.Brand)
	if brandName == "" {
		brandName = "No Brand"
	}
	brand := &shopee.ItemBrand{BrandID: 0, OriginalBrandName: brandName}
	if hasSrc && (rawSrc.Brand.BrandID > 0 || strings.TrimSpace(rawSrc.Brand.OriginalBrandName) != "") {
		bCopy := rawSrc.Brand
		brand = &bCopy
	}
	cond := "NEW"
	if hasSrc && rawSrc.Condition != "" {
		cond = rawSrc.Condition
	}

	addReq := shopee.AddItemRequest{
		OriginalPrice: basePrice,
		Description:   desc,
		Weight:        weightKg,
		ItemName:      itemName,
		ItemStatus:    itemStatus,
		LogisticInfo:  logits,
		CategoryID:    catID,
		Image:         shopee.AddItemImage{ImageIDList: imageIDs},
		ItemSKU:       strings.TrimSpace(payload.MasterSKU),
		Condition:     cond,
		Brand:         brand,
		SellerStock:   []shopee.SellerStock{{Stock: int64(totalStock)}},
	}
	if hasSrc {
		if rawSrc.Dimension.PackageLength > 0 && rawSrc.Dimension.PackageWidth > 0 && rawSrc.Dimension.PackageHeight > 0 {
			d := rawSrc.Dimension
			addReq.Dimension = &d
		}
		if len(rawSrc.Attributes) > 0 && rawSrc.CategoryID == catID {
			var validAttrs []shopee.ItemAttribute
			for _, attr := range rawSrc.Attributes {
				if attr.AttributeID <= 0 {
					continue
				}
				var vals []shopee.ItemAttributeValue
				for _, av := range attr.AttributeValueList {
					if av.ValueID > 0 || strings.TrimSpace(av.OriginalValueName) != "" {
						vals = append(vals, av)
					}
				}
				if len(vals) > 0 {
					validAttrs = append(validAttrs, shopee.ItemAttribute{
						AttributeID:        attr.AttributeID,
						AttributeValueList: vals,
					})
				}
			}
			addReq.AttributeList = validAttrs
		}
		if rawSrc.PreOrder.IsPreOrder && rawSrc.PreOrder.DaysToShip > 0 {
			po := rawSrc.PreOrder
			addReq.PreOrder = &po
		}
	}

	newItemID, err := destClient.AddItem(ctx, destAuth, addReq)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicates another in your shop") {
			return synchub.OutboundProductResult{}, fmt.Errorf(
				"produk %q (SKU: %s) ditolak Shopee karena terdeteksi duplikat dengan produk yang sudah ada di toko tujuan (aktif, nonaktif/diarsipkan, ditinjau, atau diblokir di Shopee Seller Center). Cek/hapus duplikat atau ubah judul & gambar utama produk, lalu coba lagi (%w)",
				itemName, addReq.ItemSKU, err,
			)
		}
		return synchub.OutboundProductResult{}, fmt.Errorf("shopee add_item: %w", err)
	}

	out := synchub.OutboundProductResult{
		ExternalProductID: strconv.FormatInt(newItemID, 10),
		VariantIDs:        make(map[string]string, len(payload.Variants)),
		ExternalSKUs:      make(map[string]string, len(payload.Variants)),
		Action:            "CREATED",
		ParentSKU:         addReq.ItemSKU,
		PushedVariantSKUs: make(map[string]string),
	}

	hasNamedSingle := len(payload.Variants) == 1 && !strings.EqualFold(strings.TrimSpace(payload.Variants[0].VariantName), "Default")
	needTiers := (hasSrc && len(srcTiers.TierVariations) > 0 && len(srcTiers.Models) > 0) ||
		len(payload.Variants) > 1 || hasNamedSingle
	if !needTiers {
		for _, v := range payload.Variants {
			out.VariantIDs[v.VariantID] = "0"
			out.ExternalSKUs[v.VariantID] = addReq.ItemSKU
			out.PushedVariantSKUs[v.VariantID] = addReq.ItemSKU
		}
		return out, nil
	}

	initReq, err := buildInitTierRequest(ctx, destClient, destAuth, newItemID, basePrice, imageIDs[0], imageIDCache, payload, srcTiers)
	if err != nil {
		return synchub.OutboundProductResult{}, err
	}
	if err := destClient.InitTierVariation(ctx, destAuth, initReq); err != nil {
		return synchub.OutboundProductResult{}, fmt.Errorf("shopee init_tier_variation (item %d): %w", newItemID, err)
	}

	models, err := destClient.GetModelList(ctx, destAuth, newItemID)
	if err != nil {
		return synchub.OutboundProductResult{}, fmt.Errorf("verifikasi model baru Shopee (item %d): %w", newItemID, err)
	}
	bySKU := make(map[string]shopee.ModelDetail, len(models))
	for _, m := range models {
		if m.ModelSKU != "" {
			bySKU[synchub.NormalizeSKU(m.ModelSKU)] = m
		}
	}
	for i, v := range payload.Variants {
		if m, ok := bySKU[synchub.NormalizeSKU(v.MasterSKU)]; ok {
			out.VariantIDs[v.VariantID] = strconv.FormatInt(m.ModelID, 10)
			out.ExternalSKUs[v.VariantID] = m.ModelSKU
			out.PushedVariantSKUs[v.VariantID] = m.ModelSKU
		} else if i < len(models) {
			out.VariantIDs[v.VariantID] = strconv.FormatInt(models[i].ModelID, 10)
			out.ExternalSKUs[v.VariantID] = models[i].ModelSKU
			if models[i].ModelSKU != "" {
				out.PushedVariantSKUs[v.VariantID] = models[i].ModelSKU
			}
		}
	}
	return out, nil
}

func buildInitTierRequest(
	ctx context.Context,
	destClient *shopee.Client,
	destAuth shopee.ShopAuth,
	itemID int64,
	basePrice float64,
	fallbackImgID string,
	imgCache map[string]string,
	payload synchub.OutboundProductPayload,
	srcTiers shopee.ItemTierAndModels,
) (shopee.InitTierVariationRequest, error) {
	uploadCached := func(u string) string {
		u = strings.TrimSpace(u)
		if u == "" {
			return ""
		}
		if id, ok := imgCache[u]; ok {
			return id
		}
		id, err := destClient.UploadImageFromURL(ctx, destAuth, u)
		if err != nil {
			return ""
		}
		imgCache[u] = id
		return id
	}

	// Preserve exact multi-tier structure when copying Shopee -> Shopee with matching counts.
	if len(srcTiers.TierVariations) > 0 && len(srcTiers.Models) > 0 {
		tiers := make([]shopee.TierVariation, len(srcTiers.TierVariations))
		for ti, tv := range srcTiers.TierVariations {
			opts := make([]shopee.TierOption, len(tv.OptionList))
			anyImg := false
			for oi, o := range tv.OptionList {
				opt := shopee.TierOption{Option: trimOptionName(o.Option, oi)}
				if ti == 0 && o.Image != nil && strings.TrimSpace(o.Image.ImageURL) != "" {
					if id := uploadCached(o.Image.ImageURL); id != "" {
						opt.Image = &shopee.TierOptionImage{ImageID: id}
						anyImg = true
					}
				}
				opts[oi] = opt
			}
			if ti == 0 && anyImg {
				for oi := range opts {
					if opts[oi].Image == nil {
						opts[oi].Image = &shopee.TierOptionImage{ImageID: fallbackImgID}
					}
				}
			}
			tiers[ti] = shopee.TierVariation{Name: trimTierName(tv.Name), OptionList: opts}
		}

		bySKU := make(map[string]synchub.OutboundVariantPayload, len(payload.Variants))
		byName := make(map[string]synchub.OutboundVariantPayload, len(payload.Variants))
		for _, v := range payload.Variants {
			bySKU[synchub.NormalizeSKU(v.MasterSKU)] = v
			byName[strings.ToLower(strings.TrimSpace(v.VariantName))] = v
		}

		models := make([]shopee.AddModelItem, 0, len(srcTiers.Models))
		for i, sm := range srcTiers.Models {
			matched, ok := bySKU[synchub.NormalizeSKU(sm.ModelSKU)]
			if !ok {
				matched, ok = byName[strings.ToLower(strings.TrimSpace(sm.ModelName))]
			}
			if !ok && i < len(payload.Variants) {
				matched = payload.Variants[i]
				ok = true
			}
			sku := strings.TrimSpace(sm.ModelSKU)
			price := sm.OrigPrice
			if price <= 0 {
				price = sm.Price
			}
			stock := max(0, sm.Available)
			if ok {
				if strings.TrimSpace(matched.MasterSKU) != "" {
					sku = strings.TrimSpace(matched.MasterSKU)
				}
				if matched.SellingPrice > 0 {
					price = matched.SellingPrice
				}
				stock = max(0, matched.AvailableStock)
			}
			if price <= 0 {
				price = basePrice
			}
			models = append(models, shopee.AddModelItem{
				TierIndex:     sm.TierIndex,
				OriginalPrice: price,
				ModelSKU:      sku,
				SellerStock:   []shopee.SellerStock{{Stock: int64(stock)}},
			})
		}
		return shopee.InitTierVariationRequest{
			ItemID:        itemID,
			TierVariation: tiers,
			Model:         models,
		}, nil
	}

	// Generic 1-tier build from PROVIO/Loopa variants (capped at Shopee 50-model limit).
	variants := payload.Variants
	if len(variants) > shopee.MaxModelsPerUpdate {
		variants = variants[:shopee.MaxModelsPerUpdate]
	}
	opts := make([]shopee.TierOption, len(variants))
	models := make([]shopee.AddModelItem, len(variants))
	seenOpt := map[string]bool{}
	anyImg := false
	for i, v := range variants {
		label := trimOptionName(v.VariantName, i)
		if seenOpt[strings.ToLower(label)] {
			label = trimOptionName(fmt.Sprintf("%s-%d", label, i+1), i)
		}
		seenOpt[strings.ToLower(label)] = true
		opt := shopee.TierOption{Option: label}
		if id := uploadCached(v.ImageURL); id != "" {
			opt.Image = &shopee.TierOptionImage{ImageID: id}
			anyImg = true
		}
		opts[i] = opt

		price := v.SellingPrice
		if price <= 0 {
			price = basePrice
		}
		models[i] = shopee.AddModelItem{
			TierIndex:     []int{i},
			OriginalPrice: price,
			ModelSKU:      strings.TrimSpace(v.MasterSKU),
			SellerStock:   []shopee.SellerStock{{Stock: int64(max(0, v.AvailableStock))}},
		}
	}
	if anyImg {
		for i := range opts {
			if opts[i].Image == nil {
				opts[i].Image = &shopee.TierOptionImage{ImageID: fallbackImgID}
			}
		}
	}
	return shopee.InitTierVariationRequest{
		ItemID: itemID,
		TierVariation: []shopee.TierVariation{{
			Name:       "Variasi",
			OptionList: opts,
		}},
		Model: models,
	}, nil
}

func trimTierName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "Variasi"
	}
	r := []rune(s)
	if len(r) > 14 {
		return strings.TrimSpace(string(r[:14]))
	}
	return s
}

func trimOptionName(s string, idx int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return fmt.Sprintf("Varian %d", idx+1)
	}
	r := []rune(s)
	if len(r) > shopee.MaxTierOptionLength {
		return strings.TrimSpace(string(r[:shopee.MaxTierOptionLength]))
	}
	return s
}

// loopaClient builds the Loopa client for one connected account.
func (a *LoopaChannelAdapter) loopaClient(ctx context.Context, sellerID, channelAccountID string) (*loopa.PROVIOProviderClient, string, providers.ShopCredential, error) {
	cfg, loopaStoreID, cred, err := a.deps.LoopaAccess(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, "", providers.ShopCredential{}, err
	}
	client, err := NewLoopaClient(cfg)
	if err != nil {
		return nil, "", providers.ShopCredential{}, err
	}
	return client, loopaStoreID, cred, nil
}

// shopeeAccessor resolves the Shopee app and shop auth of a connected account.
type shopeeAccessor interface {
	ShopeeAccess(ctx context.Context, sellerID, channelAccountID string) (channelintegration.ShopeeAppConfig, channelintegration.ShopeeShopAuth, error)
}

// liveShopeeClient builds the raw Shopee client for one connected account.
func liveShopeeClient(ctx context.Context, deps shopeeAccessor, sellerID, channelAccountID string) (*shopee.Client, shopee.ShopAuth, error) {
	cfg, auth, err := deps.ShopeeAccess(ctx, sellerID, channelAccountID)
	if err != nil {
		return nil, shopee.ShopAuth{}, err
	}
	client, _, err := NewShopeeClient(cfg)
	if err != nil {
		return nil, shopee.ShopAuth{}, err
	}
	return client, ShopeeAuth(auth), nil
}
