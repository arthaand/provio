package channelintegration

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const defaultSyncDaysBack = 90

func maskBuyerUsername(u string) string {
	u = strings.TrimSpace(u)
	if len(u) <= 2 {
		return u
	}
	return u[:2] + "***" + u[len(u)-1:]
}

// SyncShopeeAccount pulls Products, Variations/Models, Stock Balances, Orders,
// and Escrow Fee Breakdowns from Shopee Open Platform v2 into PostgreSQL.
func (s *shopeeChannel) SyncShopeeAccount(ctx context.Context, sellerID, channelAccountID string, daysBack int) (SyncSummary, error) {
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

	api, err := s.shopeeSession(cfg)
	if err != nil {
		return SyncSummary{}, err
	}
	auth := ShopeeShopAuth{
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
	syncedProducts, prodWarn := api.Catalog(ctx, auth)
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
	syncedOrders, ordWarn := api.OrdersBy(ctx, auth, "create_time", now.Add(-time.Duration(daysBack)*24*time.Hour), now)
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
func (s *shopeeChannel) SyncShopeeCatalogOnly(ctx context.Context, sellerID string) ([]SyncSummary, error) {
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
	api, err := s.shopeeSession(cfg)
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
		auth := ShopeeShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}
		sum := SyncSummary{
			ChannelAccountID: acc.ChannelAccountID,
			ShopID:           acc.ExternalShopID,
			ShopName:         acc.ShopName,
			Warnings:         []string{},
		}
		syncedProducts, prodWarn := api.Catalog(ctx, auth)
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
func (s *shopeeChannel) SyncShopeeAccountCatalogOnly(ctx context.Context, sellerID, channelAccountID string) (SyncSummary, error) {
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
	api, err := s.shopeeSession(cfg)
	if err != nil {
		return SyncSummary{}, err
	}
	auth := ShopeeShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}
	sum := SyncSummary{
		ChannelAccountID: acc.ChannelAccountID,
		ShopID:           acc.ExternalShopID,
		ShopName:         acc.ShopName,
		Warnings:         []string{},
	}
	syncedProducts, prodWarn := api.Catalog(ctx, auth)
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
func (s *shopeeChannel) SyncShopeeOrdersOnly(ctx context.Context, sellerID string, daysBack int) ([]SyncSummary, error) {
	if daysBack <= 0 || daysBack > 180 {
		daysBack = defaultSyncDaysBack
	}
	now := s.now()
	return s.SyncShopeeOrdersRange(ctx, sellerID, now.Add(-time.Duration(daysBack)*24*time.Hour), now)
}

// SyncShopeeOrdersRange pulls Orders & Escrow Fee Breakdowns created in [from, to]
// without re-pulling the entire product catalog.
func (s *shopeeChannel) SyncShopeeOrdersRange(ctx context.Context, sellerID string, from, to time.Time) ([]SyncSummary, error) {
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
	api, err := s.shopeeSession(cfg)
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
		auth := ShopeeShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}
		sum := SyncSummary{
			ChannelAccountID: acc.ChannelAccountID,
			ShopID:           acc.ExternalShopID,
			ShopName:         acc.ShopName,
			Warnings:         []string{},
		}
		syncedOrders, ordWarn := api.OrdersBy(ctx, auth, "create_time", from, to)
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

// itemiseBatch is how many older orders of a shop a poll asks Shopee about again: 20 calls.
const itemiseBatch = 1000

// itemiseOlderOrders fills in the deductions of orders stored before they were itemised.
func (s *shopeeChannel) itemiseOlderOrders(ctx context.Context, sellerID string, shop shopeeShop) {
	sns, err := s.repo.UnitemisedOrders(ctx, sellerID, shop.acc.ChannelAccountID, itemiseBatch)
	if err != nil {
		s.logger.Warn("older shopee settlements not loaded", "account_id", shop.acc.ChannelAccountID, "err", err)
		return
	}
	for start := 0; start < len(sns); start += 50 {
		orders, err := shop.api.Settlements(ctx, shop.auth, sns[start:min(start+50, len(sns))])
		if err != nil {
			s.logger.Warn("older shopee settlements not itemised", "account_id", shop.acc.ChannelAccountID, "err", err)
			return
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
