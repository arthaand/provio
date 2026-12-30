package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/channeladapters"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

type sourceVariantSpec struct {
	SKUID    string  `json:"sku_id"`
	SKUCode  string  `json:"sku_code"`
	Name     string  `json:"name"`
	Price    float64 `json:"price"`
	Qty      int     `json:"qty"`
	ImageURL string  `json:"image_url"`
	Status   string  `json:"status"`
}

func addShopeeVariantsCLI(args []string) error {
	fs := flag.NewFlagSet("add-shopee-variants", flag.ExitOnError)
	sourceSKU := fs.String("source-sku", "", "source Loopa/PROViO parent SKU to copy variants from (e.g. SKU-LANTAU9BKF)")
	targetSKU := fs.String("target-sku", "", "target active Shopee parent SKU (e.g. SKU-LANTAII0KX)")
	loopaProdID := fs.String("loopa-product-id", "", "optional Loopa product UUID override")
	dryRun := fs.Bool("dry-run", false, "inspect current Shopee & Loopa state and print planned changes without writing")
	syncCatalog := fs.Bool("sync-catalog", true, "run Shopee catalog sync and remap SKUs in PROViO DB after adding models")
	_ = fs.Parse(args)

	srcSKU := strings.TrimSpace(*sourceSKU)
	dstSKU := strings.TrimSpace(*targetSKU)
	if srcSKU == "" || dstSKU == "" {
		return errors.New("-source-sku and -target-sku are required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	dsn := strings.TrimSpace(os.Getenv("PROVIO_DATABASE_URL"))
	activeKey := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"))
	rawKeys := strings.TrimSpace(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if dsn == "" || activeKey == "" || rawKeys == "" {
		return errors.New("PROVIO_DATABASE_URL, PROVIO_CREDENTIAL_ACTIVE_KEY, and PROVIO_CREDENTIAL_KEYS are required")
	}
	keys, err := crypto.ParseKeys(rawKeys)
	if err != nil {
		return err
	}
	vault, err := crypto.NewVault(activeKey, keys)
	if err != nil {
		return err
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	credStore := postgres.NewCredentialStore(pool, vault)
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	svc := newChannelService(channeladapters.ShopeeEnvConfig(), repo, nil, nil).
		WithLoopaSupport(channeladapters.NewLoopaGateway(), repo, nil)

	// 1. Resolve target active Shopee product mapping from PROViO DB.
	var merchantID, channelAccountID, extProductIDStr, targetProductID string
	var shopName string
	err = pool.QueryRow(ctx, `
		SELECT p.merchant_id::text, cpm.channel_account_id::text, cpm.external_product_id,
		       p.id::text, COALESCE(NULLIF(ca.store_name, ''), ca.account_identifier, '')
		FROM products p
		JOIN product_variants pv ON pv.product_id = p.id AND pv.merchant_id = p.merchant_id
		JOIN channel_product_mappings cpm ON cpm.variant_id = pv.id AND cpm.merchant_id = p.merchant_id
		JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = p.merchant_id
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE UPPER(TRIM(p.internal_sku)) = UPPER(TRIM($1))
		  AND sc.code = 'SHOPEE'
		  AND cpm.mapping_status = 'ACTIVE'
		  AND NULLIF(TRIM(cpm.external_product_id), '') IS NOT NULL
		ORDER BY cpm.updated_at DESC
		LIMIT 1`, dstSKU).Scan(&merchantID, &channelAccountID, &extProductIDStr, &targetProductID, &shopName)
	if err != nil {
		return fmt.Errorf("resolve target Shopee product %s: %w", dstSKU, err)
	}
	targetItemID, err := strconv.ParseInt(strings.TrimSpace(extProductIDStr), 10, 64)
	if err != nil || targetItemID <= 0 {
		return fmt.Errorf("invalid target Shopee item_id %q for SKU %s", extProductIDStr, dstSKU)
	}

	// 2. Fetch authoritative source variants (with image, qty, price) from Loopa catalog.
	variants, loopaStoreName, err := loadLoopaSourceVariants(ctx, svc, repo, merchantID, srcSKU, strings.TrimSpace(*loopaProdID))
	if err != nil {
		return err
	}

	// 3. Fetch current Shopee tier variations + models for the target item.
	shopeeCfg, shopAuth, err := svc.ShopeeAccess(ctx, merchantID, channelAccountID)
	if err != nil {
		return fmt.Errorf("build live Shopee client: %w", err)
	}
	cli, _, err := channeladapters.NewShopeeClient(shopeeCfg)
	if err != nil {
		return fmt.Errorf("build live Shopee client: %w", err)
	}
	auth := channeladapters.ShopeeAuth(shopAuth)
	tierState, err := cli.GetItemTierAndModels(ctx, auth, targetItemID)
	if err != nil {
		return fmt.Errorf("get Shopee tier & models for %d: %w", targetItemID, err)
	}
	if len(tierState.TierVariations) != 1 {
		return fmt.Errorf("target item %d has %d tiers; only single-tier variation items are supported",
			targetItemID, len(tierState.TierVariations))
	}

	existingTier := tierState.TierVariations[0]
	existingSKUs := make(map[string]shopee.ModelDetail, len(tierState.Models))
	existingModelByOptIdx := make(map[int]shopee.ModelDetail, len(tierState.Models))
	existingOpts := make(map[string]int, len(existingTier.OptionList))
	var locID string
	for _, m := range tierState.Models {
		if m.ModelSKU != "" {
			existingSKUs[strings.ToUpper(strings.TrimSpace(m.ModelSKU))] = m
		}
		if len(m.TierIndex) == 1 {
			existingModelByOptIdx[m.TierIndex[0]] = m
		}
		if locID == "" && strings.TrimSpace(m.LocationID) != "" {
			locID = strings.TrimSpace(m.LocationID)
		}
	}
	for i, opt := range existingTier.OptionList {
		existingOpts[strings.ToLower(strings.TrimSpace(opt.Option))] = i
	}

	type pendingVariant struct {
		OptionIndex    int
		OptionName     string
		NeedsOptionAdd bool
		Spec           sourceVariantSpec
	}
	var toAdd []pendingVariant
	var newOptions []pendingVariant
	var skipped []string

	nextOptIdx := len(existingTier.OptionList)
	for _, v := range variants {
		optName := truncateRunes(strings.TrimSpace(v.Name), shopee.MaxTierOptionLength)
		if optName == "" {
			optName = truncateRunes(strings.TrimSpace(v.SKUCode), shopee.MaxTierOptionLength)
		}
		if _, ok := existingSKUs[strings.ToUpper(strings.TrimSpace(v.SKUCode))]; ok {
			skipped = append(skipped, v.SKUCode+" (SKU model already on target)")
			continue
		}
		if optIdx, ok := existingOpts[strings.ToLower(optName)]; ok {
			if m, hasModel := existingModelByOptIdx[optIdx]; hasModel {
				skipped = append(skipped, fmt.Sprintf("%s (option %q at index %d already bound to model %d/%s)",
					v.SKUCode, optName, optIdx, m.ModelID, m.ModelSKU))
				continue
			}
			// Option exists on Shopee (e.g. after update_tier_variation) without a model yet.
			toAdd = append(toAdd, pendingVariant{
				OptionIndex:    optIdx,
				OptionName:     optName,
				NeedsOptionAdd: false,
				Spec:           v,
			})
			continue
		}
		pv := pendingVariant{
			OptionIndex:    nextOptIdx,
			OptionName:     optName,
			NeedsOptionAdd: true,
			Spec:           v,
		}
		toAdd = append(toAdd, pv)
		newOptions = append(newOptions, pv)
		existingOpts[strings.ToLower(optName)] = nextOptIdx
		nextOptIdx++
	}

	totalAfter := len(existingTier.OptionList) + len(newOptions)
	if totalAfter > shopee.MaxModelsPerUpdate {
		return fmt.Errorf("total variations after merge (%d = %d existing + %d new options) exceeds Shopee limit %d",
			totalAfter, len(existingTier.OptionList), len(newOptions), shopee.MaxModelsPerUpdate)
	}

	report := map[string]any{
		"dry_run":             *dryRun,
		"shop_name":           shopName,
		"loopa_store":         loopaStoreName,
		"target_sku":          dstSKU,
		"target_product_id":   targetProductID,
		"target_item_id":      targetItemID,
		"tier_name":           existingTier.Name,
		"location_id":         locID,
		"existing_options":    len(existingTier.OptionList),
		"existing_models":     len(tierState.Models),
		"existing_models_ref": tierState.Models,
		"source_variants":     len(variants),
		"planned_new_options": len(newOptions),
		"planned_add_count":   len(toAdd),
		"skipped":             skipped,
		"total_after_merge":   totalAfter,
		"existing_option_ref": existingTier.OptionList,
		"planned_variants":    toAdd,
	}

	if *dryRun || len(toAdd) == 0 {
		b, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(b))
		return nil
	}

	// 4. If any new options need adding to tier_variation, upload images and update_tier_variation first.
	if len(newOptions) > 0 {
		existingUploaded := make([]string, len(existingTier.OptionList))
		for i, opt := range existingTier.OptionList {
			if opt.Image != nil && strings.TrimSpace(opt.Image.ImageID) != "" {
				existingUploaded[i] = strings.TrimSpace(opt.Image.ImageID)
			} else if opt.Image != nil && strings.TrimSpace(opt.Image.ImageURL) != "" {
				id, err := cli.UploadImageFromURL(ctx, auth, opt.Image.ImageURL)
				if err != nil {
					return fmt.Errorf("upload existing option %q image: %w", opt.Option, err)
				}
				existingUploaded[i] = id
			}
		}

		newURLs := make([]string, len(newOptions))
		for i, p := range newOptions {
			newURLs[i] = p.Spec.ImageURL
		}
		newImageIDs, err := uploadImagesBounded(ctx, cli, auth, newURLs, 3)
		if err != nil {
			return err
		}

		mergedOptions := make([]shopee.TierOption, 0, totalAfter)
		for i, opt := range existingTier.OptionList {
			item := shopee.TierOption{Option: opt.Option}
			if existingUploaded[i] != "" {
				item.Image = &shopee.TierOptionImage{ImageID: existingUploaded[i]}
			}
			mergedOptions = append(mergedOptions, item)
		}
		for i, p := range newOptions {
			item := shopee.TierOption{Option: p.OptionName}
			if newImageIDs[i] != "" {
				item.Image = &shopee.TierOptionImage{ImageID: newImageIDs[i]}
			}
			mergedOptions = append(mergedOptions, item)
		}

		existingLinks := make([]shopee.TierModelLink, 0, len(tierState.Models))
		for _, m := range tierState.Models {
			existingLinks = append(existingLinks, shopee.TierModelLink{
				TierIndex: m.TierIndex,
				ModelID:   m.ModelID,
			})
		}

		if err := cli.UpdateTierVariation(ctx, auth, shopee.UpdateTierVariationRequest{
			ItemID: targetItemID,
			TierVariation: []shopee.TierVariation{{
				Name:       existingTier.Name,
				OptionList: mergedOptions,
			}},
			ModelList: existingLinks,
		}); err != nil {
			return fmt.Errorf("shopee update_tier_variation: %w", err)
		}
		time.Sleep(2 * time.Second)
	}

	// 5. Add all pending models with price, model_sku, and stock (+ location_id if shop uses it).
	addItems := make([]shopee.AddModelItem, 0, len(toAdd))
	for _, p := range toAdd {
		addItems = append(addItems, shopee.AddModelItem{
			TierIndex:     []int{p.OptionIndex},
			OriginalPrice: p.Spec.Price,
			ModelSKU:      p.Spec.SKUCode,
			SellerStock: []shopee.SellerStock{{
				LocationID: locID,
				Stock:      int64(max(0, p.Spec.Qty)),
			}},
		})
	}
	var addedModels []shopee.AddedModel
	for chunkStart := 0; chunkStart < len(addItems); chunkStart += 20 {
		chunkEnd := min(chunkStart+20, len(addItems))
		added, err := cli.AddModels(ctx, auth, shopee.AddModelRequest{
			ItemID:    targetItemID,
			ModelList: addItems[chunkStart:chunkEnd],
		})
		if err != nil {
			return fmt.Errorf("shopee add_model (batch %d:%d): %w", chunkStart, chunkEnd, err)
		}
		addedModels = append(addedModels, added...)
	}

	// 7. Reconcile PROViO DB mappings so dead product mappings for moved SKUs don't shadow 29629840112.
	if *syncCatalog {
		skuSet := make([]string, 0, len(toAdd))
		for _, p := range toAdd {
			skuSet = append(skuSet, p.Spec.SKUCode)
		}
		if _, dbErr := pool.Exec(ctx, `
			DELETE FROM channel_product_mappings cpm
			USING product_variants pv
			WHERE cpm.variant_id = pv.id
			  AND cpm.merchant_id = $1
			  AND cpm.channel_account_id = $2
			  AND cpm.external_product_id <> $3
			  AND UPPER(TRIM(pv.sku)) = ANY($4)`,
			merchantID, channelAccountID, strconv.FormatInt(targetItemID, 10), upperStrings(skuSet),
		); dbErr != nil {
			fmt.Fprintf(os.Stderr, "warning: clean stale channel_product_mappings: %v\n", dbErr)
		}
		summaries, syncErr := svc.SyncShopeeCatalogOnly(ctx, merchantID)
		report["catalog_sync"] = summaries
		if syncErr != nil {
			report["catalog_sync_error"] = syncErr.Error()
		}
	}

	verified, verifyErr := cli.GetItemTierAndModels(ctx, auth, targetItemID)
	if verifyErr == nil {
		report["verified_option_count"] = len(verified.TierVariations[0].OptionList)
		report["verified_model_count"] = len(verified.Models)
	} else {
		report["verify_error"] = verifyErr.Error()
	}
	report["added_models"] = addedModels

	b, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(b))
	return nil
}

func loadLoopaSourceVariants(
	ctx context.Context,
	svc *channelintegration.Service,
	repo *postgres.ChannelIntegrationStore,
	merchantID, sourceSKU, loopaProductID string,
) ([]sourceVariantSpec, string, error) {
	accounts, err := repo.ListChannelAccounts(ctx, merchantID, "")
	if err != nil {
		return nil, "", fmt.Errorf("list channel accounts: %w", err)
	}

	var loopaAccounts []channelintegration.ChannelAccountView
	for _, acc := range accounts {
		if strings.EqualFold(strings.TrimSpace(acc.ChannelCode), "LOOPA") &&
			strings.ToUpper(strings.TrimSpace(acc.ConnectionStatus)) == "CONNECTED" {
			loopaAccounts = append(loopaAccounts, acc)
		}
	}
	if len(loopaAccounts) == 0 {
		return nil, "", errors.New("no connected Loopa accounts found for merchant")
	}

	for _, acc := range loopaAccounts {
		lcfg, loopaStoreID, cred, err := svc.LoopaAccess(ctx, merchantID, acc.ID)
		if err != nil {
			continue
		}
		prov, err := channeladapters.NewLoopaClient(lcfg)
		if err != nil {
			continue
		}
		snap, err := prov.GetStoreCatalog(ctx, loopaStoreID, cred.AccessToken)
		if err != nil {
			return nil, "", fmt.Errorf("fetch Loopa catalog (%s): %w", acc.ShopName, err)
		}
		for _, p := range snap.Products {
			matchID := loopaProductID != "" && strings.EqualFold(strings.TrimSpace(p.ID), loopaProductID)
			matchSKU := strings.EqualFold(strings.TrimSpace(p.ParentSKU), sourceSKU)
			if !matchID && !matchSKU {
				continue
			}
			out := make([]sourceVariantSpec, 0, len(p.SKUs))
			for _, sku := range p.SKUs {
				st := strings.ToUpper(strings.TrimSpace(sku.Status))
				if st == "DELETED" || st == "INACTIVE" {
					continue
				}
				price := sku.Price
				if price <= 0 {
					price = p.Price
				}
				img := strings.TrimSpace(sku.ImageURL)
				if img == "" {
					img = strings.TrimSpace(p.ImageURL)
				}
				qty := sku.Stock.Available
				if qty < 0 {
					qty = 0
				}
				out = append(out, sourceVariantSpec{
					SKUID:    sku.ID,
					SKUCode:  strings.TrimSpace(sku.SKUCode),
					Name:     strings.TrimSpace(sku.SKUName),
					Price:    price,
					Qty:      qty,
					ImageURL: img,
					Status:   st,
				})
			}
			sort.SliceStable(out, func(i, j int) bool {
				ni, okI := leadingNumber(out[i].Name)
				nj, okJ := leadingNumber(out[j].Name)
				if okI && okJ && ni != nj {
					return ni < nj
				}
				if okI != okJ {
					return okI
				}
				return out[i].SKUCode < out[j].SKUCode
			})
			return out, snap.StoreName, nil
		}
	}
	return nil, "", fmt.Errorf("source product SKU %q not found in Loopa catalog", sourceSKU)
}

func uploadImagesBounded(
	ctx context.Context,
	cli *shopee.Client,
	auth shopee.ShopAuth,
	urls []string,
	workers int,
) ([]string, error) {
	out := make([]string, len(urls))
	var cacheMu sync.Mutex
	uploadedCache := map[string]string{}

	type job struct {
		idx int
		url string
	}
	jobs := make(chan job, len(urls))
	for i, u := range urls {
		if strings.TrimSpace(u) != "" {
			jobs <- job{idx: i, url: strings.TrimSpace(u)}
		}
	}
	close(jobs)

	var (
		wg       sync.WaitGroup
		firstErr error
		errOnce  sync.Once
	)
	for w := 0; w < max(1, workers); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					return
				}
				cacheMu.Lock()
				cached, ok := uploadedCache[j.url]
				cacheMu.Unlock()
				if ok {
					out[j.idx] = cached
					continue
				}
				imgID, err := cli.UploadImageFromURL(ctx, auth, j.url)
				if err != nil {
					errOnce.Do(func() {
						firstErr = fmt.Errorf("upload variant[%d] image (%s): %w", j.idx, j.url, err)
					})
					return
				}
				cacheMu.Lock()
				uploadedCache[j.url] = imgID
				cacheMu.Unlock()
				out[j.idx] = imgID
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func leadingNumber(s string) (int, bool) {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(s[:end])
	return n, err == nil
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(r[:maxRunes]))
}

func upperStrings(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToUpper(strings.TrimSpace(s))
	}
	return out
}
