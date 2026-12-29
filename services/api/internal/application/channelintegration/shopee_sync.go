package channelintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"PROVIO/api/internal/infrastructure/providers/shopee"
)

const (
	defaultSyncDaysBack = 90
	shopeeOrderWindow   = 14 * 24 * time.Hour // Shopee v2 enforces <= 15 days per get_order_list call
	maxCatalogItemsSync = 3000
)

func derefFloat(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func mapShopeeOrderStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "UNPAID":
		return "UNPAID"
	case "READY_TO_SHIP":
		return "READY_TO_SHIP"
	case "PROCESSED", "RETRY_SHIP":
		return "PROCESSED"
	case "SHIPPED", "TO_CONFIRM_RECEIVE":
		return "SHIPPED"
	case "COMPLETED":
		return "COMPLETED"
	case "IN_CANCEL":
		return "IN_CANCEL"
	case "CANCELLED":
		return "CANCELLED"
	case "TO_RETURN":
		return "TO_RETURN"
	default:
		return "PROCESSED"
	}
}

func maskBuyerUsername(u string) string {
	u = strings.TrimSpace(u)
	if len(u) <= 2 {
		return u
	}
	return u[:2] + "***" + u[len(u)-1:]
}

// SyncShopeeAccount pulls Products, Variations/Models, Stock Balances, Orders,
// and Escrow Fee Breakdowns from Shopee Open Platform v2 into PostgreSQL.
func (s *Service) SyncShopeeAccount(ctx context.Context, sellerID, channelAccountID string, daysBack int) (SyncSummary, error) {
	sellerID = strings.TrimSpace(sellerID)
	channelAccountID = strings.TrimSpace(channelAccountID)
	if sellerID == "" || channelAccountID == "" {
		return SyncSummary{}, fmt.Errorf("%w: seller_id and channel_account_id are required", ErrInvalidInput)
	}
	if daysBack <= 0 || daysBack > 180 {
		daysBack = defaultSyncDaysBack
	}

	cfg, _, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return SyncSummary{}, err
	}
	if !cfg.Configured() {
		return SyncSummary{}, ErrNotConfigured
	}

	acc, err := s.repo.GetShopeeAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return SyncSummary{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
	if err != nil {
		return SyncSummary{}, err
	}

	// Auto-refresh token if expired or within 2 minutes of expiry.
	now := s.now()
	if !cred.AccessExpiresAt.IsZero() && cred.AccessExpiresAt.Before(now.Add(2*time.Minute)) && cred.RefreshToken != "" {
		if _, refErr := s.RefreshShopeeToken(ctx, sellerID, channelAccountID); refErr == nil {
			if freshCred, getErr := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID); getErr == nil {
				cred = freshCred
			}
		}
	}

	signer, err := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey())
	if err != nil {
		return SyncSummary{}, err
	}
	client, err := shopee.NewClient(cfg.ActiveBaseURL(), nil, signer)
	if err != nil {
		return SyncSummary{}, err
	}
	auth := shopee.ShopAuth{
		ShopID:      acc.ExternalShopID,
		AccessToken: cred.AccessToken,
	}

	summary := SyncSummary{
		ChannelAccountID: acc.ChannelAccountID,
		ShopID:           acc.ExternalShopID,
		ShopName:         acc.ShopName,
		Warnings:         []string{},
	}

	// 1. Pull Products, Variations & Stock Balances
	syncedProducts, prodWarn := s.fetchShopeeCatalog(ctx, client, auth)
	if prodWarn != "" {
		summary.Warnings = append(summary.Warnings, prodWarn)
	}
	if len(syncedProducts) > 0 {
		pCnt, vCnt, upErr := s.repo.UpsertSyncedCatalog(
			ctx, sellerID, acc.SellerStoreID, acc.ChannelAccountID, acc.IntegrationStoreID, syncedProducts,
		)
		if upErr != nil {
			return summary, fmt.Errorf("persist synced catalog: %w", upErr)
		}
		summary.ProductsSynced = pCnt
		summary.VariantsSynced = vCnt
	}

	// 2. Pull Orders & Escrow Fee Breakdowns across 14-day windows
	syncedOrders, ordWarn := s.fetchShopeeOrdersAndEscrows(ctx, client, auth, daysBack)
	if ordWarn != "" {
		summary.Warnings = append(summary.Warnings, ordWarn)
	}
	if len(syncedOrders) > 0 {
		oCnt, eCnt, upErr := s.repo.UpsertSyncedOrders(
			ctx, sellerID, acc.SellerStoreID, acc.ChannelAccountID, syncedOrders,
		)
		if upErr != nil {
			return summary, fmt.Errorf("persist synced orders: %w", upErr)
		}
		summary.OrdersSynced = oCnt
		summary.EscrowsConfirmed = eCnt
	}

	_ = s.repo.TouchChannelSynced(ctx, sellerID, acc.ChannelAccountID, acc.IntegrationStoreID)
	summary.SyncedAt = s.now()
	return summary, nil
}

// SyncShopeeCatalogOnly pulls Products, Variations & Stock Balances without re-pulling 90d orders.
func (s *Service) SyncShopeeCatalogOnly(ctx context.Context, sellerID string) ([]SyncSummary, error) {
	cfg, _, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	if !cfg.Configured() {
		return nil, ErrNotConfigured
	}
	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return nil, err
	}
	signer, err := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey())
	if err != nil {
		return nil, err
	}
	client, err := shopee.NewClient(cfg.ActiveBaseURL(), nil, signer)
	if err != nil {
		return nil, err
	}

	var results []SyncSummary
	for _, accView := range accounts {
		if accView.ChannelCode != "SHOPEE" || accView.ConnectionStatus != "CONNECTED" {
			continue
		}
		acc, err := s.repo.GetShopeeAccount(ctx, sellerID, accView.ID)
		if err != nil {
			continue
		}
		cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
		if err != nil {
			continue
		}
		now := s.now()
		if !cred.AccessExpiresAt.IsZero() && cred.AccessExpiresAt.Before(now.Add(2*time.Minute)) && cred.RefreshToken != "" {
			if _, refErr := s.RefreshShopeeToken(ctx, sellerID, accView.ID); refErr == nil {
				if freshCred, getErr := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID); getErr == nil {
					cred = freshCred
				}
			}
		}
		auth := shopee.ShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}
		sum := SyncSummary{
			ChannelAccountID: acc.ChannelAccountID,
			ShopID:           acc.ExternalShopID,
			ShopName:         acc.ShopName,
			Warnings:         []string{},
		}
		syncedProducts, prodWarn := s.fetchShopeeCatalog(ctx, client, auth)
		if prodWarn != "" {
			sum.Warnings = append(sum.Warnings, prodWarn)
		}
		if len(syncedProducts) > 0 {
			pCnt, vCnt, upErr := s.repo.UpsertSyncedCatalog(
				ctx, sellerID, acc.SellerStoreID, acc.ChannelAccountID, acc.IntegrationStoreID, syncedProducts,
			)
			if upErr != nil {
				return results, upErr
			}
			sum.ProductsSynced = pCnt
			sum.VariantsSynced = vCnt
		}
		_ = s.repo.TouchChannelSynced(ctx, sellerID, acc.ChannelAccountID, acc.IntegrationStoreID)
		sum.SyncedAt = s.now()
		results = append(results, sum)
	}
	return results, nil
}

// SyncShopeeAccountCatalogOnly pulls only Products, Variations & Stock Balances for a single Shopee account
// (skipping 90-day order & escrow loops so catalog staging stays fast).
func (s *Service) SyncShopeeAccountCatalogOnly(ctx context.Context, sellerID, channelAccountID string) (SyncSummary, error) {
	sellerID = strings.TrimSpace(sellerID)
	channelAccountID = strings.TrimSpace(channelAccountID)
	if sellerID == "" || channelAccountID == "" {
		return SyncSummary{}, fmt.Errorf("%w: seller_id and channel_account_id are required", ErrInvalidInput)
	}
	cfg, _, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return SyncSummary{}, err
	}
	if !cfg.Configured() {
		return SyncSummary{}, ErrNotConfigured
	}
	acc, err := s.repo.GetShopeeAccount(ctx, sellerID, channelAccountID)
	if err != nil {
		return SyncSummary{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
	if err != nil {
		return SyncSummary{}, err
	}
	now := s.now()
	if !cred.AccessExpiresAt.IsZero() && cred.AccessExpiresAt.Before(now.Add(2*time.Minute)) && cred.RefreshToken != "" {
		if _, refErr := s.RefreshShopeeToken(ctx, sellerID, channelAccountID); refErr == nil {
			if freshCred, getErr := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID); getErr == nil {
				cred = freshCred
			}
		}
	}
	signer, err := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey())
	if err != nil {
		return SyncSummary{}, err
	}
	client, err := shopee.NewClient(cfg.ActiveBaseURL(), nil, signer)
	if err != nil {
		return SyncSummary{}, err
	}
	auth := shopee.ShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}
	sum := SyncSummary{
		ChannelAccountID: acc.ChannelAccountID,
		ShopID:           acc.ExternalShopID,
		ShopName:         acc.ShopName,
		Warnings:         []string{},
	}
	syncedProducts, prodWarn := s.fetchShopeeCatalog(ctx, client, auth)
	if prodWarn != "" {
		sum.Warnings = append(sum.Warnings, prodWarn)
	}
	if len(syncedProducts) > 0 {
		pCnt, vCnt, upErr := s.repo.UpsertSyncedCatalog(
			ctx, sellerID, acc.SellerStoreID, acc.ChannelAccountID, acc.IntegrationStoreID, syncedProducts,
		)
		if upErr != nil {
			return sum, upErr
		}
		sum.ProductsSynced = pCnt
		sum.VariantsSynced = vCnt
	}
	_ = s.repo.TouchChannelSynced(ctx, sellerID, acc.ChannelAccountID, acc.IntegrationStoreID)
	sum.SyncedAt = s.now()
	return sum, nil
}

// SyncShopeeOrdersOnly pulls Orders & Escrow Fee Breakdowns without re-pulling the entire product catalog.
func (s *Service) SyncShopeeOrdersOnly(ctx context.Context, sellerID string, daysBack int) ([]SyncSummary, error) {
	if daysBack <= 0 || daysBack > 180 {
		daysBack = defaultSyncDaysBack
	}
	now := s.now()
	return s.SyncShopeeOrdersRange(ctx, sellerID, now.Add(-time.Duration(daysBack)*24*time.Hour), now)
}

// SyncShopeeOrdersRange pulls Orders & Escrow Fee Breakdowns created in [from, to]
// without re-pulling the entire product catalog.
func (s *Service) SyncShopeeOrdersRange(ctx context.Context, sellerID string, from, to time.Time) ([]SyncSummary, error) {
	if !to.After(from) {
		return nil, fmt.Errorf("%w: end time must be after start time", ErrInvalidInput)
	}
	cfg, _, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	if !cfg.Configured() {
		return nil, ErrNotConfigured
	}
	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return nil, err
	}
	signer, err := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey())
	if err != nil {
		return nil, err
	}
	client, err := shopee.NewClient(cfg.ActiveBaseURL(), nil, signer)
	if err != nil {
		return nil, err
	}

	var results []SyncSummary
	for _, accView := range accounts {
		if accView.ChannelCode != "SHOPEE" || accView.ConnectionStatus != "CONNECTED" {
			continue
		}
		acc, err := s.repo.GetShopeeAccount(ctx, sellerID, accView.ID)
		if err != nil {
			continue
		}
		cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
		if err != nil {
			continue
		}
		now := s.now()
		if !cred.AccessExpiresAt.IsZero() && cred.AccessExpiresAt.Before(now.Add(2*time.Minute)) && cred.RefreshToken != "" {
			if _, refErr := s.RefreshShopeeToken(ctx, sellerID, accView.ID); refErr == nil {
				if freshCred, getErr := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID); getErr == nil {
					cred = freshCred
				}
			}
		}
		auth := shopee.ShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}
		sum := SyncSummary{
			ChannelAccountID: acc.ChannelAccountID,
			ShopID:           acc.ExternalShopID,
			ShopName:         acc.ShopName,
			Warnings:         []string{},
		}
		syncedOrders, ordWarn := s.fetchShopeeOrdersBy(ctx, client, auth, "create_time", from, to)
		if ordWarn != "" {
			sum.Warnings = append(sum.Warnings, ordWarn)
		}
		if len(syncedOrders) > 0 {
			oCnt, eCnt, upErr := s.repo.UpsertSyncedOrders(ctx, sellerID, acc.SellerStoreID, acc.ChannelAccountID, syncedOrders)
			if upErr != nil {
				return results, upErr
			}
			sum.OrdersSynced = oCnt
			sum.EscrowsConfirmed = eCnt
		}
		_ = s.repo.TouchChannelSynced(ctx, sellerID, acc.ChannelAccountID, acc.IntegrationStoreID)
		sum.SyncedAt = s.now()
		results = append(results, sum)
	}
	return results, nil
}

// SyncAllShopeeAccounts syncs every CONNECTED Shopee and Loopa channel account belonging to sellerID.
func (s *Service) SyncAllShopeeAccounts(ctx context.Context, sellerID string, daysBack int) ([]SyncSummary, error) {
	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return nil, err
	}
	results := []SyncSummary{}
	for _, acc := range accounts {
		if acc.ConnectionStatus != "CONNECTED" {
			continue
		}
		switch acc.ChannelCode {
		case "SHOPEE":
			sum, syncErr := s.SyncShopeeAccount(ctx, sellerID, acc.ID, daysBack)
			if syncErr != nil {
				s.logger.Warn("sync shopee account failed", "account_id", acc.ID, "err", syncErr)
				sum = SyncSummary{
					ChannelAccountID: acc.ID,
					ShopName:         acc.ShopName,
					Warnings:         []string{syncErr.Error()},
					SyncedAt:         s.now(),
				}
			}
			results = append(results, sum)
		case "LOOPA":
			if !s.HasLoopaSupport() {
				continue
			}
			sum, syncErr := s.SyncLoopaAccount(ctx, sellerID, acc.ID)
			if syncErr != nil {
				s.logger.Warn("sync loopa account failed", "account_id", acc.ID, "err", syncErr)
				sum = SyncSummary{
					ChannelAccountID: acc.ID,
					ShopName:         acc.ShopName,
					Warnings:         []string{syncErr.Error()},
					SyncedAt:         s.now(),
				}
			}
			results = append(results, sum)
		}
	}
	return results, nil
}

func (s *Service) fetchShopeeCatalog(ctx context.Context, client *shopee.Client, auth shopee.ShopAuth) ([]SyncedProductInput, string) {
	var allIDs []int64
	seenID := make(map[int64]bool)

	for _, status := range []string{"NORMAL", "UNLIST"} {
		offset := 0
		for len(allIDs) < maxCatalogItemsSync {
			page, err := client.GetItemList(ctx, auth, offset, 50, []string{status})
			if err != nil {
				if len(allIDs) == 0 {
					return nil, fmt.Sprintf("product/get_item_list (%s): %v", status, err)
				}
				break
			}
			for _, entry := range page.Items {
				if entry.ItemID > 0 && !seenID[entry.ItemID] {
					seenID[entry.ItemID] = true
					allIDs = append(allIDs, entry.ItemID)
				}
			}
			if !page.HasNextPage || page.NextOffset <= offset {
				break
			}
			offset = page.NextOffset
		}
	}

	if len(allIDs) == 0 {
		return nil, ""
	}

	var out []SyncedProductInput
	for start := 0; start < len(allIDs); start += 50 {
		end := min(start+50, len(allIDs))
		infos, err := client.GetItemBaseInfo(ctx, auth, allIDs[start:end])
		if err != nil {
			return out, fmt.Sprintf("product/get_item_base_info: %v", err)
		}
		// Fetch variations concurrently (bounded worker pool of 6) for items with models
		modelsByItem := make(map[int64][]shopee.ModelDetail, len(infos))
		var mu sync.Mutex
		sem := make(chan struct{}, 6)
		var wg sync.WaitGroup
		for _, info := range infos {
			if !info.HasModel {
				continue
			}
			wg.Add(1)
			go func(itemID int64) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if models, mErr := client.GetModelList(ctx, auth, itemID); mErr == nil && len(models) > 0 {
					mu.Lock()
					modelsByItem[itemID] = models
					mu.Unlock()
				}
			}(info.ItemID)
		}
		wg.Wait()

		for _, info := range infos {
			prod := SyncedProductInput{
				ItemID:      info.ItemID,
				ItemName:    info.ItemName,
				Description: info.Description,
				ImageURL:    info.ImageURL,
				ImageURLs:   info.ImageURLs,
				InternalSKU: info.ItemSKU,
				ExternalSKU: info.ItemSKU,
				BrandName:   info.BrandName,
				Category:    "Apparel",
				WeightGrams: info.WeightGrams,
			}
			if models := modelsByItem[info.ItemID]; len(models) > 0 {
				for _, m := range models {
					sku := m.ModelSKU
					if sku == "" && info.ItemSKU != "" {
						sku = fmt.Sprintf("%s-%d", info.ItemSKU, m.ModelID)
					}
					vImg := m.ImageURL
					if vImg == "" {
						vImg = info.ImageURL
					}
					prod.Variants = append(prod.Variants, SyncedVariantInput{
						ModelID:         m.ModelID,
						VariationName:   m.ModelName,
						SKU:             sku,
						ExternalSKU:     m.ModelSKU,
						ImageURL:        vImg,
						Price:           m.Price,
						OrigPrice:       m.OrigPrice,
						WeightGrams:     info.WeightGrams,
						Available:       m.Available,
						Reserved:        m.Reserved,
						ShopeeWarehouse: m.ShopeeWarehouse,
					})
				}
			}
			if len(prod.Variants) == 0 {
				prod.Variants = append(prod.Variants, SyncedVariantInput{
					ModelID:         0,
					VariationName:   "Default",
					SKU:             info.ItemSKU,
					ExternalSKU:     info.ItemSKU,
					ImageURL:        info.ImageURL,
					Price:           info.Price,
					OrigPrice:       info.OrigPrice,
					WeightGrams:     info.WeightGrams,
					Available:       info.Available,
					Reserved:        info.Reserved,
					ShopeeWarehouse: info.ShopeeWarehouse,
				})
			}
			out = append(out, prod)
		}
	}
	return out, ""
}

// maxOrdersPerSync bounds one historical sync. It used to be 500, which stopped
// after the first 15-day window for busy shops, so older orders never received
// their details (and PROViO Insight missed them).
const maxOrdersPerSync = 20000

func (s *Service) fetchShopeeOrdersAndEscrows(ctx context.Context, client *shopee.Client, auth shopee.ShopAuth, daysBack int) ([]SyncedOrderInput, string) {
	now := s.now()
	return s.fetchShopeeOrdersBy(ctx, client, auth, "create_time", now.Add(-time.Duration(daysBack)*24*time.Hour), now)
}

// fetchShopeeOrdersBy lists the orders created (create_time) or changed
// (update_time) in [earliest, now] and loads their details and escrow.
func (s *Service) fetchShopeeOrdersBy(ctx context.Context, client *shopee.Client, auth shopee.ShopAuth, field string, earliest, now time.Time) ([]SyncedOrderInput, string) {

	var orderSNs []string
	seenSN := make(map[string]bool)

	winTo := now
	for winTo.After(earliest) && len(orderSNs) < maxOrdersPerSync {
		winFrom := winTo.Add(-shopeeOrderWindow)
		if winFrom.Before(earliest) {
			winFrom = earliest
		}
		cursor := ""
		for {
			list, nextCursor, more, err := client.GetOrderListBy(ctx, auth, field, winFrom.Unix(), winTo.Unix(), 50, cursor)
			if err != nil {
				if len(orderSNs) == 0 {
					return nil, fmt.Sprintf("order/get_order_list: %v", err)
				}
				break
			}
			for _, summary := range list {
				if summary.OrderSN != "" && !seenSN[summary.OrderSN] {
					seenSN[summary.OrderSN] = true
					orderSNs = append(orderSNs, summary.OrderSN)
				}
			}
			if !more || nextCursor == "" || nextCursor == cursor {
				break
			}
			cursor = nextCursor
		}
		winTo = winFrom.Add(-time.Second)
	}

	if len(orderSNs) == 0 {
		return nil, ""
	}
	return s.shopeeOrdersBySN(ctx, client, auth, orderSNs)
}

// shopeeOrdersBySN loads the details and escrow of the given orders and maps
// them to SyncedOrderInput (used by polling and by order status webhooks).
func (s *Service) shopeeOrdersBySN(ctx context.Context, client *shopee.Client, auth shopee.ShopAuth, orderSNs []string) ([]SyncedOrderInput, string) {
	now := s.now()
	var details []shopee.OrderDetail
	var warnMsg string
	for start := 0; start < len(orderSNs); start += 50 {
		end := min(start+50, len(orderSNs))
		batch, err := client.GetOrderDetail(ctx, auth, orderSNs[start:end])
		if err != nil {
			warnMsg = fmt.Sprintf("order/get_order_detail partial warning: %v", err)
			break
		}
		details = append(details, batch...)
	}
	if len(details) == 0 {
		return nil, warnMsg
	}

	// Fetch escrow breakdowns for eligible orders
	escrowBySN := make(map[string]shopee.EscrowDetail)
	var escrowSNs []string
	for _, d := range details {
		st := mapShopeeOrderStatus(d.OrderStatus)
		if st != "UNPAID" && st != "CANCELLED" {
			escrowSNs = append(escrowSNs, d.OrderSN)
		}
	}
	for start := 0; start < len(escrowSNs); start += 50 {
		end := min(start+50, len(escrowSNs))
		chunk := escrowSNs[start:end]
		batch, err := client.GetEscrowDetailBatch(ctx, auth, chunk)
		if err == nil {
			for _, ed := range batch {
				if ed.OrderSN != "" {
					escrowBySN[ed.OrderSN] = ed
				}
			}
			continue
		}
		// Per-order fallback via get_escrow_detail ONLY for COMPLETED orders (bounded concurrency)
		var completedChunk []string
		for _, d := range details {
			if d.OrderStatus == "COMPLETED" {
				for _, sn := range chunk {
					if d.OrderSN == sn {
						completedChunk = append(completedChunk, sn)
					}
				}
			}
		}
		var emu sync.Mutex
		esem := make(chan struct{}, 6)
		var ewg sync.WaitGroup
		for _, sn := range completedChunk {
			ewg.Add(1)
			go func(orderSN string) {
				defer ewg.Done()
				esem <- struct{}{}
				defer func() { <-esem }()
				if ed, singleErr := client.GetEscrowDetail(ctx, auth, orderSN); singleErr == nil {
					emu.Lock()
					escrowBySN[orderSN] = ed
					emu.Unlock()
				}
			}(sn)
		}
		ewg.Wait()
	}

	out := make([]SyncedOrderInput, 0, len(details))
	for _, d := range details {
		rawBytes, _ := json.Marshal(d)
		ordTime := now
		if d.CreateTime > 0 {
			ordTime = time.Unix(d.CreateTime, 0)
		}

		items := make([]SyncedOrderItemInput, 0, len(d.ItemList))
		for _, it := range d.ItemList {
			sku := strings.TrimSpace(it.ModelSKU)
			if sku == "" {
				sku = strings.TrimSpace(it.ItemSKU)
			}
			orig := derefFloat(it.ModelOriginalPrice)
			deal := derefFloat(it.ModelDiscountPrice)
			if deal == 0 && orig > 0 {
				deal = orig
			}
			if orig == 0 && deal > 0 {
				orig = deal
			}
			qty := int(it.ModelQuantity)
			if qty <= 0 {
				qty = 1
			}
			var disc float64
			if orig > deal {
				disc = (orig - deal) * float64(qty)
			}
			items = append(items, SyncedOrderItemInput{
				ItemID:         it.ItemID,
				ModelID:        it.ModelID,
				ProductName:    it.ItemName,
				VariationName:  it.ModelName,
				ExternalSKU:    sku,
				InternalSKU:    sku,
				Quantity:       qty,
				OriginalPrice:  orig,
				DealPrice:      deal,
				SellerDiscount: disc,
				WeightGrams:    int(math.Round(it.Weight * 1000)),
			})
		}

		synced := SyncedOrderInput{
			ExternalOrderSN:  d.OrderSN,
			ExternalStatus:   d.OrderStatus,
			CanonicalStatus:  mapShopeeOrderStatus(d.OrderStatus),
			OrderDate:        ordTime,
			Currency:         d.Currency,
			BuyerPaidAmount:  derefFloat(d.TotalAmount),
			PaymentMethod:    d.PaymentMethod,
			BuyerMasked:      maskBuyerUsername(d.BuyerUsername),
			ShippingCity:     d.RecipientAddress.City,
			ShippingProvince: d.RecipientAddress.State,
			Items:            items,
			SourceEndpoint:   "get_order_detail",
			RawPayload:       rawBytes,
		}
		applyShopeeFulfilment(&synced, d)

		if ed, ok := escrowBySN[d.OrderSN]; ok {
			applyShopeeEscrow(&synced, ed.OrderIncome)
		}

		out = append(out, synced)
	}
	return out, warnMsg
}

// applyShopeeEscrow copies what Shopee pays out for an order, and what it takes off.
func applyShopeeEscrow(o *SyncedOrderInput, inc shopee.OrderIncome) {
	if inc.EscrowAmount == nil && inc.CommissionFee == nil && inc.ServiceFee == nil && inc.SellerTransactionFee == nil {
		return
	}
	o.EscrowConfirmed = inc.EscrowAmount != nil
	o.SourceEndpoint = "get_escrow_detail"
	o.CommissionFee = derefFloat(inc.CommissionFee)
	o.ServiceFee = derefFloat(inc.ServiceFee)
	o.SellerTransactionFee = derefFloat(inc.SellerTransactionFee)
	o.SellerDiscount = derefFloat(inc.SellerDiscount)
	o.ShippingFee = derefFloat(inc.ActualShippingFee)
	o.ShippingRebate = derefFloat(inc.ShopeeShippingRebate) + derefFloat(inc.ShippingDiscount3PL)
	o.RefundAmount = math.Abs(derefFloat(inc.SellerReturnRefund)) // Shopee reports it as a deduction, below zero
	o.EscrowAmount = inc.EscrowAmount
	o.VoucherFromSeller = inc.VoucherFromSeller
	o.VoucherFromShopee = inc.VoucherFromShopee
	o.Coins = inc.Coins
	o.BuyerPaidShippingFee = inc.BuyerPaidShippingFee
	o.ReverseShippingFee = inc.ReverseShippingFee
	if o.EscrowConfirmed {
		amount := func(parts ...*float64) *float64 {
			var sum float64
			for _, p := range parts {
				sum += math.Abs(derefFloat(p))
			}
			return &sum
		}
		o.ProcessingFee = amount(inc.ProcessingFee)
		o.TaxWithheld = amount(inc.WithholdingTax, inc.EscrowTax)
		o.AffiliateFee = amount(inc.AffiliateFee)
		o.ShippingProgramFee = amount(inc.ShippingProgramFee)
		o.AdsTopUpFee = amount(inc.AdsTopUpFee)
	}
	if o.BuyerPaidAmount == 0 && inc.BuyerTotalAmount != nil {
		o.BuyerPaidAmount = *inc.BuyerTotalAmount
	}
}

// itemiseBatch is how many older orders of a shop a poll asks Shopee about again: 20 calls.
const itemiseBatch = 1000

// itemiseOlderOrders fills in the deductions of orders stored before they were itemised.
func (s *Service) itemiseOlderOrders(ctx context.Context, sellerID string, shop shopeeShop) {
	sns, err := s.repo.UnitemisedOrders(ctx, sellerID, shop.acc.ChannelAccountID, itemiseBatch)
	if err != nil {
		s.logger.Warn("older shopee settlements not loaded", "account_id", shop.acc.ChannelAccountID, "err", err)
		return
	}
	for start := 0; start < len(sns); start += 50 {
		details, err := shop.client.GetEscrowDetailBatch(ctx, shop.auth, sns[start:min(start+50, len(sns))])
		if err != nil {
			s.logger.Warn("older shopee settlements not itemised", "account_id", shop.acc.ChannelAccountID, "err", err)
			return
		}
		orders := make([]SyncedOrderInput, 0, len(details))
		for _, d := range details {
			o := SyncedOrderInput{ExternalOrderSN: d.OrderSN}
			if applyShopeeEscrow(&o, d.OrderIncome); d.OrderSN != "" && o.EscrowConfirmed {
				orders = append(orders, o)
			}
		}
		if _, err := s.repo.SaveSettlements(ctx, sellerID, shop.acc.ChannelAccountID, orders); err != nil {
			s.logger.Warn("older shopee settlements not saved", "account_id", shop.acc.ChannelAccountID, "err", err)
			return
		}
	}
	if len(sns) > 0 {
		s.logger.Info("older shopee settlements itemised", "account_id", shop.acc.ChannelAccountID, "orders", len(sns))
	}
}

func (s *Service) ListUnifiedOrders(ctx context.Context, sellerID, storeID string) ([]UnifiedOrderView, error) {
	storeFilter := strings.TrimSpace(storeID)
	if strings.EqualFold(storeFilter, "ALL") {
		storeFilter = ""
	}
	return s.repo.ListUnifiedOrders(ctx, sellerID, storeFilter)
}

func (s *Service) ListSalesOrders(ctx context.Context, sellerID, storeID string) ([]SalesOrderView, error) {
	storeFilter := strings.TrimSpace(storeID)
	if strings.EqualFold(storeFilter, "ALL") {
		storeFilter = ""
	}
	return s.repo.ListSalesOrders(ctx, sellerID, storeFilter)
}

func (s *Service) ListChannelMappings(ctx context.Context, sellerID string) ([]ChannelMappingView, error) {
	return s.repo.ListChannelMappings(ctx, sellerID)
}

// unixTime converts a Shopee Unix timestamp; 0 means "not reported".
func unixTime(sec int64) *time.Time {
	if sec <= 0 {
		return nil
	}
	t := time.Unix(sec, 0)
	return &t
}

// applyShopeeFulfilment copies the fulfilment fields of get_order_detail that
// PROViO Insight needs: ship-by deadline, pickup (shipped) time, completion and
// cancellation time, courier, cancellation details, shipping fees and weight.
// Shopee reports no completion timestamp, so update_time of an order seen as
// COMPLETED (or CANCELLED) is used; the store keeps the earliest value.
func applyShopeeFulfilment(o *SyncedOrderInput, d shopee.OrderDetail) {
	o.StatusUpdatedAt = unixTime(d.UpdateTime)
	o.ShipByAt = unixTime(d.ShipByDate)
	o.ShippedAt = unixTime(d.PickupDoneTime)
	switch o.CanonicalStatus {
	case "COMPLETED":
		o.CompletedAt = o.StatusUpdatedAt
	case "CANCELLED":
		o.CancelledAt = o.StatusUpdatedAt
	}
	o.ShippingCarrier = strings.TrimSpace(d.ShippingCarrier)
	if o.ShippingCarrier == "" {
		for _, p := range d.PackageList {
			if c := strings.TrimSpace(p.ShippingCarrier); c != "" {
				o.ShippingCarrier = c
				break
			}
		}
	}
	if o.ShippingCarrier == "" {
		o.ShippingCarrier = strings.TrimSpace(d.CheckoutShippingCarrier)
	}
	o.CancelReason = strings.TrimSpace(d.CancelReason)
	if o.CancelReason == "" {
		o.CancelReason = strings.TrimSpace(d.BuyerCancelReason)
	}
	o.CancelledBy = strings.TrimSpace(d.CancelBy)
	o.DaysToShip = d.DaysToShip
	o.EstimatedShippingFee = d.EstimatedShippingFee
	o.ActualShippingFee = d.ActualShippingFee
	o.WeightGrams = int(d.OrderChargeableWeightGram)
	o.BuyerUsername = strings.TrimSpace(d.BuyerUsername)
}
