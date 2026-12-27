package growth

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/channelintegration"

	"sentrix/api/internal/domain/settlement"
)

// ============================================================================
// 4. shopee-ads-adapter (Campaign Registry Sync, Config Verification & Execution)
// ============================================================================

type ShopeeAdsLiveProvider interface {
	FetchShopeeAds(ctx context.Context, sellerID string, from, to time.Time, withRaw bool) ([]channelintegration.ShopeeAdsResult, error)
	FetchShopeeCampaignSettings(ctx context.Context, sellerID string) ([]channelintegration.ShopeeAdsResult, error)
	GetShopeeCampaignLiveSetting(ctx context.Context, sellerID, channelAccountID string, campaignID int64) (channelintegration.ShopeeAdsLiveCampaignSetting, error)
	MutateShopeeCampaign(ctx context.Context, sellerID, channelAccountID string, campaignID int64, adType, editAction string, budget float64, referenceID string) (channelintegration.ShopeeAdsMutationResult, error)
	SetShopeeCampaignRoasTarget(ctx context.Context, sellerID, channelAccountID string, campaignID int64, adType string, roasTarget float64, referenceID string) (channelintegration.ShopeeAdsMutationResult, error)
}

type ShopeeAdsAdapter struct {
	pool     *pgxpool.Pool
	provider ShopeeAdsLiveProvider
}

func NewShopeeAdsAdapter(pool *pgxpool.Pool, provider ShopeeAdsLiveProvider) *ShopeeAdsAdapter {
	return &ShopeeAdsAdapter{pool: pool, provider: provider}
}

// SyncLiveCampaignSettings pulls real campaign_status & campaign_budget directly from
// Shopee Open API v2 into insight.shopee_ads_campaigns & growth.ads_campaigns.
func (a *ShopeeAdsAdapter) SyncLiveCampaignSettings(ctx context.Context, merchantID string) error {
	if a.provider == nil {
		return nil
	}
	_, _ = a.pool.Exec(ctx, `
		ALTER TABLE insight.shopee_ads_campaigns ADD COLUMN IF NOT EXISTS daily_budget numeric(16,2) NOT NULL DEFAULT 0;
		ALTER TABLE insight.shopee_ads_campaigns ADD COLUMN IF NOT EXISTS roas_target numeric(10,2) NOT NULL DEFAULT 0;
		ALTER TABLE insight.shopee_ads_campaigns ADD COLUMN IF NOT EXISTS settings_synced boolean NOT NULL DEFAULT false;
	`)
	shops, err := a.provider.FetchShopeeCampaignSettings(ctx, merchantID)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		for _, sh := range shops {
			for _, cp := range sh.Campaigns {
				items := cp.ItemIDs
				if items == nil {
					items = []int64{}
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO insight.shopee_ads_campaigns
					    (merchant_id, channel_account_id, campaign_id, ad_type, name, status, placement, daily_budget, roas_target, settings_synced, item_ids, updated_at)
					VALUES ($1, $2::uuid, $3, NULLIF($4,''), NULLIF($5,''), NULLIF($6,''), NULLIF($7,''), $8, $9, true, $10, now())
					ON CONFLICT (merchant_id, channel_account_id, campaign_id) DO UPDATE SET
					    ad_type = COALESCE(EXCLUDED.ad_type, insight.shopee_ads_campaigns.ad_type),
					    name = COALESCE(EXCLUDED.name, insight.shopee_ads_campaigns.name),
					    status = COALESCE(EXCLUDED.status, insight.shopee_ads_campaigns.status),
					    placement = COALESCE(EXCLUDED.placement, insight.shopee_ads_campaigns.placement),
					    daily_budget = EXCLUDED.daily_budget,
					    roas_target = EXCLUDED.roas_target,
					    settings_synced = true,
					    item_ids = CASE WHEN cardinality(EXCLUDED.item_ids) > 0 THEN EXCLUDED.item_ids ELSE insight.shopee_ads_campaigns.item_ids END,
					    updated_at = now()`,
					merchantID, sh.ChannelAccountID, cp.CampaignID, cp.AdType, cp.Name, cp.Status, cp.Placement, cp.DailyBudget, cp.RoasTarget, items); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// SyncRegistry synchronizes growth.ads_accounts, growth.ads_stores, and
// growth.ads_campaigns from connected Shopee channel accounts, insight.shopee_ads_*,
// and exact product mappings (inventory.channel_products & channel_product_mappings).
// Product matching NEVER uses product names — only exact external_product_id!
func (a *ShopeeAdsAdapter) SyncRegistry(ctx context.Context, merchantID string) error {
	_, _ = a.pool.Exec(ctx, `
		ALTER TABLE insight.shopee_ads_campaigns ADD COLUMN IF NOT EXISTS daily_budget numeric(16,2) NOT NULL DEFAULT 0;
		ALTER TABLE insight.shopee_ads_campaigns ADD COLUMN IF NOT EXISTS roas_target numeric(10,2) NOT NULL DEFAULT 0;
		ALTER TABLE insight.shopee_ads_campaigns ADD COLUMN IF NOT EXISTS settings_synced boolean NOT NULL DEFAULT false;
	`)
	var syncedCnt, totalCnt int
	_ = a.pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE settings_synced), COUNT(*)
		FROM insight.shopee_ads_campaigns WHERE merchant_id = $1`, merchantID).Scan(&syncedCnt, &totalCnt)
	if totalCnt > 0 && syncedCnt == 0 && a.provider != nil {
		_ = a.SyncLiveCampaignSettings(ctx, merchantID)
	}
	return withAdapterRetry(ctx, func(qCtx context.Context) error {
		return pgx.BeginFunc(qCtx, a.pool, func(tx pgx.Tx) error {
			// 1. Upsert growth.ads_stores from inventory.seller_stores
			if _, err := tx.Exec(qCtx, `
				INSERT INTO growth.ads_stores (merchant_id, seller_store_id, store_code, store_name)
				SELECT ss.seller_id, ss.id, ss.store_code, ss.store_name
				FROM inventory.seller_stores ss
				WHERE ss.seller_id = $1 AND ss.status = 'ACTIVE'
				ON CONFLICT (merchant_id, seller_store_id) DO UPDATE SET
					store_code = EXCLUDED.store_code,
					store_name = EXCLUDED.store_name,
					updated_at = now()`, merchantID); err != nil {
				return fmt.Errorf("sync ads_stores: %w", err)
			}

			// 2. Upsert growth.ads_accounts from Shopee channel_accounts + insight.shopee_ads_sync
			if _, err := tx.Exec(qCtx, `
				INSERT INTO growth.ads_accounts (
					merchant_id, seller_store_id, channel_account_id, channel_code,
					external_shop_id, shop_name, ads_credit_balance, api_read_ready,
					api_write_ready, permission_denied, connection_status, last_synced_at, last_error, updated_at
				)
				SELECT
					ca.merchant_id,
					ca.seller_store_id,
					ca.id,
					sc.code,
					regexp_replace(ca.account_identifier, '^(shop_id|store_id):', ''),
					COALESCE(NULLIF(ca.store_name, ''), NULLIF(sas.shop_name, ''), ca.account_identifier),
					sas.balance,
					(ca.connection_status = 'CONNECTED' AND NOT COALESCE(sas.permission_denied, false)),
					(ca.connection_status = 'CONNECTED' AND NOT COALESCE(sas.permission_denied, false)),
					COALESCE(sas.permission_denied, false),
					ca.connection_status,
					COALESCE(sas.last_synced_at, ca.last_synced_at),
					sas.last_error,
					now()
				FROM inventory.channel_accounts ca
				JOIN inventory.sales_channels sc ON sc.id = ca.sales_channel_id
				LEFT JOIN insight.shopee_ads_sync sas
				  ON sas.merchant_id = ca.merchant_id AND sas.channel_account_id = ca.id
				WHERE ca.merchant_id = $1 AND UPPER(sc.code) = 'SHOPEE'
				ON CONFLICT (merchant_id, channel_account_id) DO UPDATE SET
					seller_store_id    = EXCLUDED.seller_store_id,
					external_shop_id   = EXCLUDED.external_shop_id,
					shop_name          = EXCLUDED.shop_name,
					ads_credit_balance = COALESCE(EXCLUDED.ads_credit_balance, growth.ads_accounts.ads_credit_balance),
					api_read_ready     = EXCLUDED.api_read_ready,
					api_write_ready    = EXCLUDED.api_write_ready,
					permission_denied  = EXCLUDED.permission_denied,
					connection_status  = EXCLUDED.connection_status,
					last_synced_at     = COALESCE(EXCLUDED.last_synced_at, growth.ads_accounts.last_synced_at),
					last_error         = EXCLUDED.last_error,
					updated_at         = now()`, merchantID); err != nil {
				return fmt.Errorf("sync ads_accounts: %w", err)
			}

			// 3. Upsert growth.ads_campaigns from insight.shopee_ads_campaigns mapped strictly
			//    via external_product_id = item_ids[1]::text (NEVER by product name!).
			if _, err := tx.Exec(qCtx, `
				WITH camp_spend AS (
					SELECT
						merchant_id,
						channel_account_id,
						campaign_id,
						COALESCE(AVG(expense) FILTER (WHERE expense > 0), 0)::numeric(18,2) AS avg_active_spend
					FROM insight.shopee_ads_campaign_daily
					WHERE merchant_id = $1
					  AND date >= CURRENT_DATE - 30
					GROUP BY merchant_id, channel_account_id, campaign_id
				),
				exact_map AS (
					SELECT DISTINCT ON (cpm.channel_account_id, cpm.external_product_id)
						cpm.channel_account_id,
						cpm.external_product_id,
						pv.product_id,
						cpm.variant_id,
						COALESCE(NULLIF(pv.sku, ''), cpm.internal_sku) AS sku
					FROM inventory.channel_product_mappings cpm
					JOIN inventory.product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
					WHERE cpm.merchant_id = $1
					  AND cpm.external_product_id IS NOT NULL
					  AND cpm.external_product_id <> ''
					ORDER BY cpm.channel_account_id, cpm.external_product_id, pv.cost_price DESC NULLS LAST, cpm.updated_at DESC
				)
				INSERT INTO growth.ads_campaigns (
					merchant_id, ads_account_id, seller_store_id, channel_account_id,
					external_campaign_id, campaign_name, ad_type, status, placement,
					bidding_mode, external_item_id, product_id, primary_variant_id, sku,
					daily_budget, target_roas, mapping_status, last_synced_at, updated_at
				)
				SELECT
					c.merchant_id,
					aa.id,
					ca.seller_store_id,
					c.channel_account_id,
					c.campaign_id,
					COALESCE(NULLIF(c.name, ''), 'Kampanye ' || c.campaign_id::text),
					COALESCE(NULLIF(c.ad_type, ''), 'manual'),
					COALESCE(NULLIF(c.status, ''), 'ongoing'),
					COALESCE(NULLIF(c.placement, ''), 'all'),
					CASE WHEN COALESCE(c.ad_type, '') = 'auto' THEN 'auto_bidding' ELSE 'manual_cpc' END,
					NULLIF((c.item_ids[1])::text, ''),
					COALESCE(em.product_id, cp.master_product_id),
					em.variant_id,
					COALESCE(em.sku, p.internal_sku),
					CASE
						WHEN COALESCE(c.settings_synced, false) THEN COALESCE(c.daily_budget, 0)::numeric(18,2)
						WHEN COALESCE(c.daily_budget, 0) > 0 THEN c.daily_budget::numeric(18,2)
						ELSE GREATEST(
							100000::numeric(18,2),
							ROUND(COALESCE(NULLIF(cs.avg_active_spend, 0), 100000) / 5000.0) * 5000
						)
					END,
					NULLIF(COALESCE(c.roas_target, 0), 0)::numeric(8,2),
					CASE WHEN COALESCE(em.product_id, cp.master_product_id) IS NOT NULL THEN 'MAPPED' ELSE 'UNMAPPED' END,
					COALESCE(c.updated_at, now()),
					now()
				FROM insight.shopee_ads_campaigns c
				JOIN inventory.channel_accounts ca ON ca.id = c.channel_account_id AND ca.merchant_id = c.merchant_id
				LEFT JOIN growth.ads_accounts aa ON aa.channel_account_id = c.channel_account_id AND aa.merchant_id = c.merchant_id
				LEFT JOIN camp_spend cs
				  ON cs.merchant_id = c.merchant_id
				 AND cs.channel_account_id = c.channel_account_id
				 AND cs.campaign_id = c.campaign_id
				LEFT JOIN exact_map em
				  ON em.channel_account_id = c.channel_account_id
				 AND em.external_product_id = (c.item_ids[1])::text
				LEFT JOIN inventory.channel_products cp
				  ON cp.merchant_id = c.merchant_id
				 AND cp.channel_account_id = c.channel_account_id
				 AND cp.external_product_id = (c.item_ids[1])::text
				LEFT JOIN inventory.products p
				  ON p.id = COALESCE(em.product_id, cp.master_product_id) AND p.merchant_id = c.merchant_id
				WHERE c.merchant_id = $1
				ON CONFLICT (merchant_id, channel_account_id, external_campaign_id) DO UPDATE SET
					ads_account_id     = EXCLUDED.ads_account_id,
					seller_store_id    = EXCLUDED.seller_store_id,
					campaign_name      = EXCLUDED.campaign_name,
					ad_type            = EXCLUDED.ad_type,
					status             = CASE
						WHEN growth.ads_campaigns.updated_at > EXCLUDED.last_synced_at THEN growth.ads_campaigns.status
						ELSE EXCLUDED.status
					END,
					placement          = EXCLUDED.placement,
					external_item_id   = EXCLUDED.external_item_id,
					product_id         = EXCLUDED.product_id,
					primary_variant_id = EXCLUDED.primary_variant_id,
					sku                = EXCLUDED.sku,
					mapping_status     = EXCLUDED.mapping_status,
					daily_budget       = EXCLUDED.daily_budget,
					target_roas        = COALESCE(EXCLUDED.target_roas, growth.ads_campaigns.target_roas),
					last_synced_at     = EXCLUDED.last_synced_at,
					updated_at         = now()`, merchantID); err != nil {
				return fmt.Errorf("sync ads_campaigns: %w", err)
			}

			return nil
		})
	})
}

// ============================================================================
// Unified Intelligence Context Builder (Section 4)
// ============================================================================

func (m *Module) BuildUnifiedContexts(ctx context.Context, merchantID, storeFilter string, periodDays int) ([]UnifiedIntelligenceContext, string, error) {
	if periodDays <= 0 || periodDays > 180 {
		periodDays = 30
	}
	storeUUID, err := m.resolveStoreUUID(ctx, merchantID, storeFilter)
	if err != nil {
		return nil, "", err
	}

	if err := m.shopeeAds.SyncRegistry(ctx, merchantID); err != nil {
		return nil, "", err
	}

	policy, _ := m.GetPolicy(ctx, merchantID)
	maxStale := policy.MaxDataStalenessHours
	if maxStale <= 0 {
		maxStale = 24
	}

	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	to := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -(periodDays - 1))
	periodStr := fmt.Sprintf("%s s/d %s (%dH)", from.Format("2006-01-02"), to.Format("2006-01-02"), periodDays)

	insBundle, err := m.insightAdapter.LoadMerchantBundle(ctx, merchantID, storeUUID, from, to, maxStale)
	if err != nil {
		return nil, "", err
	}
	procBundle, err := m.procureAdapter.LoadMerchantBundle(ctx, merchantID, periodStr, maxStale)
	if err != nil {
		return nil, "", err
	}
	snxBundle, err := m.sentrixAdapter.LoadMerchantBundle(ctx, merchantID, periodStr, periodDays, maxStale)
	if err != nil {
		return nil, "", err
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			c.id::text,
			COALESCE(c.seller_store_id::text, ''),
			COALESCE(ss.store_code, ''),
			COALESCE(ss.store_name, 'Semua Store'),
			c.channel_account_id::text,
			COALESCE(aa.shop_name, ''),
			c.external_campaign_id,
			c.campaign_name,
			c.status,
			c.ad_type,
			c.placement,
			c.bidding_mode,
			c.daily_budget::float8,
			COALESCE(c.target_roas, 0)::float8,
			COALESCE(c.external_item_id, ''),
			COALESCE(c.product_id::text, ''),
			COALESCE(c.primary_variant_id::text, ''),
			COALESCE(c.sku, ''),
			c.mapping_status,
			COALESCE(
				NULLIF(pv.selling_price, 0),
				(SELECT MAX(pv2.selling_price) FROM inventory.product_variants pv2 WHERE pv2.merchant_id = c.merchant_id AND pv2.product_id = c.product_id),
				0
			)::float8 AS catalog_price,
			COALESCE(p.name, '') AS master_product_name
		FROM growth.ads_campaigns c
		LEFT JOIN inventory.seller_stores ss ON ss.id = c.seller_store_id AND ss.seller_id = c.merchant_id
		LEFT JOIN growth.ads_accounts aa ON aa.id = c.ads_account_id
		LEFT JOIN inventory.products p ON p.id = c.product_id AND p.merchant_id = c.merchant_id
		LEFT JOIN inventory.product_variants pv ON pv.id = c.primary_variant_id AND pv.merchant_id = c.merchant_id
		WHERE c.merchant_id = $1
		  AND ($2 = '' OR c.seller_store_id = NULLIF($2, '')::uuid)
		ORDER BY c.status = 'ongoing' DESC, c.daily_budget DESC, c.external_campaign_id ASC`,
		merchantID, storeUUID)
	if err != nil {
		return nil, "", fmt.Errorf("load growth.ads_campaigns: %w", err)
	}
	defer rows.Close()

	var contexts []UnifiedIntelligenceContext
	for rows.Next() {
		var u UnifiedIntelligenceContext
		var catalogPrice float64
		var masterProdName string
		if err := rows.Scan(
			&u.CampaignUUID, &u.SellerStoreID, &u.StoreCode, &u.StoreName,
			&u.ChannelAccountID, &u.ShopName, &u.ExternalCampaignID, &u.CampaignName,
			&u.CampaignStatus, &u.AdType, &u.Placement, &u.BiddingMode, &u.CurrentDailyBudget, &u.TargetROAS,
			&u.ExternalItemID, &u.ProductID, &u.VariantID, &u.SKU, &u.MappingStatus,
			&catalogPrice, &masterProdName,
		); err != nil {
			return nil, "", err
		}
		if !StoreAllowedInContext(ctx, u.SellerStoreID, u.StoreCode) {
			continue
		}
		u.MerchantID = merchantID
		u.AnalysisPeriod = periodStr
		u.PeriodDays = periodDays

		// 1. Insight Intelligence
		campKey := fmt.Sprintf("%s|%d", u.ChannelAccountID, u.ExternalCampaignID)
		if ins, ok := insBundle.ByCampaign[campKey]; ok {
			u.Insight = ins
		} else {
			u.Insight = InsightCampaignIntel{
				ExternalCampaignID: u.ExternalCampaignID,
				ChannelAccountID:   u.ChannelAccountID,
				Meta: SourceMetadata{
					SourceModule:    SourceInsight,
					SnapshotID:      insBundle.SnapshotID,
					DataVersion:     "insight.v2",
					AnalysisPeriod:  periodStr,
					Available:       true,
					Freshness:       freshnessFromTime(insBundle.LastAdsSyncAt, maxStale),
					CompletenessPct: insBundle.CompletenessPct,
					LastUpdated:     insBundle.LastAdsSyncAt,
					Notes:           "Tidak ada aktivitas klik/biaya pada periode analisis",
				},
			}
			if u.Insight.Meta.Freshness == "UNAVAILABLE" {
				u.Insight.Meta.Freshness = "AGING"
			}
		}

		// Attach product/variant sales analytics from Insight
		var sales variantSalesAgg
		var hasSales bool
		if u.ProductID != "" {
			sales, hasSales = insBundle.ByProductSales[u.ProductID]
		}
		if !hasSales && u.VariantID != "" {
			sales, hasSales = insBundle.ByVariantSales[u.VariantID]
		}
		feePct := insBundle.PlatformFeePct
		if hasSales {
			u.Insight.ProductGrossSales = sales.GrossSales
			u.Insight.ProductNetSales = sales.NetSales
			u.Insight.ProductTotalOrders = sales.TotalOrders
			u.Insight.ProductConfirmedOrders = sales.ConfirmedOrders
			u.Insight.ProductCancelledOrders = sales.CancelledOrders
			u.Insight.ProductReturnedOrders = sales.ReturnedOrders
			u.Insight.ProductUnitsSold = sales.UnitsSold
			u.Insight.ProductSettledEscrow = sales.SettledEscrow
			if sales.ConfirmedOrders > 0 {
				u.Insight.AverageOrderValue = math.Round(sales.NetSales / float64(sales.ConfirmedOrders))
			}
			if sales.ActualFeePct > 0 {
				feePct = sales.ActualFeePct
			}
			if sales.FirstHalfSales > 0 {
				u.Insight.SalesTrendPct = math.Round(((sales.SecondHalfSales-sales.FirstHalfSales)/sales.FirstHalfSales)*1000) / 10
			} else if sales.SecondHalfSales > 0 {
				u.Insight.SalesTrendPct = 100.0
			}
		} else if u.Insight.Prev7dRevenue > 0 {
			u.Insight.SalesTrendPct = math.Round(((u.Insight.Recent7dRevenue-u.Insight.Prev7dRevenue)/u.Insight.Prev7dRevenue)*1000) / 10
		}
		u.Insight.EffectivePlatformFeePct = math.Round(feePct*100) / 100

		// Selling price priority: Insight realized deal price -> ad GMV / ad items -> Sentrix catalog selling_price
		sellingPrice := sales.AvgSellingPrice
		if sellingPrice <= 0 && u.Insight.AdItemsSold > 0 && u.Insight.AdRevenue > 0 {
			sellingPrice = u.Insight.AdRevenue / float64(u.Insight.AdItemsSold)
		}
		if sellingPrice <= 0 {
			sellingPrice = catalogPrice
		}
		u.Insight.SellingPrice = math.Round(sellingPrice)

		// 2. Procure Intelligence (strictly by VariantID / ProductID — NEVER by name!)
		if u.VariantID != "" {
			if pr, ok := procBundle.ByVariant[u.VariantID]; ok {
				u.Procure = pr
			}
		}
		if !u.Procure.Meta.Available && u.ProductID != "" {
			if pr, ok := procBundle.ByProduct[u.ProductID]; ok {
				u.Procure = pr
			}
		}
		if u.Procure.Meta.SourceModule == "" {
			u.Procure.Meta = SourceMetadata{
				SourceModule:   SourceProcure,
				SnapshotID:     procBundle.SnapshotID,
				DataVersion:    "procure.v1",
				AnalysisPeriod: periodStr,
				Available:      false,
				Freshness:      "UNAVAILABLE",
				Notes:          "SKU kampanye belum terpetakan atau HPP belum diisi di PROViO Procure",
			}
		}

		// 3. Sentrix Inventory Intelligence (strictly by ProductID / VariantID — Incoming NEVER in Available!)
		if u.ProductID != "" {
			if snx, ok := snxBundle.ByProduct[u.ProductID]; ok {
				u.Sentrix = snx
			}
		}
		if !u.Sentrix.Meta.Available && u.VariantID != "" {
			if snx, ok := snxBundle.ByVariant[u.VariantID]; ok {
				u.Sentrix = snx
			}
		}
		if u.Sentrix.Meta.Available {
			finalizeInventoryMetrics(&u.Sentrix, u.Insight.ProductUnitsSold, periodDays)
		} else {
			u.Sentrix.ProductName = masterProdName
			u.Sentrix.Meta = SourceMetadata{
				SourceModule:   SourceSentrix,
				SnapshotID:     snxBundle.SnapshotID,
				DataVersion:    "sentrix.v2",
				AnalysisPeriod: periodStr,
				Available:      false,
				Freshness:      "UNAVAILABLE",
				Notes:          "Listing kampanye belum terhubung ke saldo gudang PROViO Sentrix",
			}
		}

		// 4. Compute contribution margin, break-even ROAS & actual ad profit when final HPP is available
		if u.Procure.Meta.Available && u.Insight.SellingPrice > 0 {
			feePerUnit := u.Insight.SellingPrice * (u.Insight.EffectivePlatformFeePct / 100.0)
			unitGrossProfit := u.Insight.SellingPrice - u.Procure.FinalHPP
			unitContrib := unitGrossProfit - feePerUnit
			contribMarginRatio := unitContrib / u.Insight.SellingPrice
			u.Insight.ContributionMarginPct = math.Round(contribMarginRatio*10000) / 100

			itemsAttributed := u.Insight.AdItemsSold
			if itemsAttributed <= 0 && u.Insight.AdRevenue > 0 && u.Insight.SellingPrice > 0 {
				itemsAttributed = int(math.Round(u.Insight.AdRevenue / u.Insight.SellingPrice))
			}
			u.Insight.GrossProfit = math.Round(u.Insight.AdRevenue - (float64(itemsAttributed) * u.Procure.FinalHPP))
			u.Insight.ContributionProfit = math.Round(u.Insight.AdRevenue * contribMarginRatio)
			u.Insight.ActualAdProfit = math.Round(u.Insight.ContributionProfit - settlement.AdsCost(u.Insight.AdSpend))
			u.Insight.NetProfit = u.Insight.ActualAdProfit
			if u.Insight.AdRevenue > 0 {
				u.Insight.ProfitMarginPct = math.Round((u.Insight.ActualAdProfit/u.Insight.AdRevenue)*10000) / 100
			}
			if contribMarginRatio > 0.01 {
				u.Insight.BreakevenROAS = breakEvenROAS(contribMarginRatio)
			} else {
				u.Insight.BreakevenROAS = 99.99
			}
			if u.Insight.AdSpend > 0 {
				u.Insight.AdvertisingROI = math.Round((u.Insight.ActualAdProfit/settlement.AdsCost(u.Insight.AdSpend))*10000) / 100
			}
		}

		// Overall context completeness & freshness
		sourcesAvail := 1 // Insight always connected
		if u.Procure.Meta.Available {
			sourcesAvail++
		}
		if u.Sentrix.Meta.Available {
			sourcesAvail++
		}
		u.CompletenessPct = math.Round((float64(sourcesAvail)/3.0)*1000) / 10
		u.FreshnessStatus = u.Insight.Meta.Freshness
		if u.FreshnessStatus == "" || u.FreshnessStatus == "UNAVAILABLE" {
			u.FreshnessStatus = "AGING"
		}

		contexts = append(contexts, u)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	return contexts, periodStr, nil
}

func (m *Module) persistSnapshotsTx(ctx context.Context, tx pgx.Tx, u UnifiedIntelligenceContext, reason string) (intelSnapID, campSnapID string, err error) {
	var procSnap, snxSnap any
	if u.Procure.Meta.Available {
		procSnap = u.Procure.Meta.SnapshotID
	}
	if u.Sentrix.Meta.Available {
		snxSnap = u.Sentrix.Meta.SnapshotID
	}
	digest, _ := json.Marshal(map[string]any{
		"ad_spend":        u.Insight.AdSpend,
		"ad_revenue":      u.Insight.AdRevenue,
		"roas":            u.Insight.ROAS,
		"actual_profit":   u.Insight.ActualAdProfit,
		"breakeven_roas":  u.Insight.BreakevenROAS,
		"final_hpp":       u.Procure.FinalHPP,
		"hpp_change_pct":  u.Procure.HPPChangePct,
		"available_stock": u.Sentrix.AvailableStock,
		"reserved_stock":  u.Sentrix.ReservedStock,
		"incoming_stock":  u.Sentrix.IncomingStock,
		"coverage_days":   u.Sentrix.StockCoverageDays,
	})

	err = tx.QueryRow(ctx, `
		INSERT INTO growth.ads_intelligence_snapshots (
			merchant_id, seller_store_id, campaign_id, product_id, variant_id, sku,
			insight_snapshot_id, procure_snapshot_id, sentric_snapshot_id,
			source_module, source_data_version, data_timestamp, analysis_period,
			insight_connected, procure_connected, sentric_connected,
			freshness_status, completeness_pct, context_digest
		) VALUES (
			$1, NULLIF($2,'')::uuid, $3::uuid, NULLIF($4,'')::uuid, NULLIF($5,'')::uuid, NULLIF($6,''),
			$7, $8, $9,
			'UNIFIED_INTELLIGENCE_CONTEXT', 'v1.0', now(), $10,
			$11, $12, $13,
			$14, $15, $16
		) RETURNING id::text`,
		u.MerchantID, u.SellerStoreID, u.CampaignUUID, u.ProductID, u.VariantID, u.SKU,
		u.Insight.Meta.SnapshotID, procSnap, snxSnap, u.AnalysisPeriod,
		u.Insight.Meta.Available, u.Procure.Meta.Available, u.Sentrix.Meta.Available,
		u.FreshnessStatus, u.CompletenessPct, digest,
	).Scan(&intelSnapID)
	if err != nil {
		return "", "", fmt.Errorf("insert intelligence snapshot: %w", err)
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO growth.ads_campaign_snapshots (
			merchant_id, campaign_id, snapshot_reason, analysis_period,
			status, daily_budget, bidding_mode, ad_spend, ad_revenue,
			impressions, clicks, orders, roas
		) VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id::text`,
		u.MerchantID, u.CampaignUUID, reason, u.AnalysisPeriod,
		u.CampaignStatus, u.CurrentDailyBudget, u.BiddingMode,
		u.Insight.AdSpend, u.Insight.AdRevenue, u.Insight.Impressions,
		u.Insight.Clicks, u.Insight.AdOrders, u.Insight.ROAS,
	).Scan(&campSnapID)
	if err != nil {
		return "", "", fmt.Errorf("insert campaign snapshot: %w", err)
	}
	return intelSnapID, campSnapID, nil
}

type growthAllowedStoresKey struct{}

// WithAllowedStores attaches an allowlist of normalized store references (UUIDs and/or
// uppercase store codes) to ctx so multi-store SELECTED_STORES queries never leak
// campaigns, recommendations, approvals, or tasks of unpermitted stores.
func WithAllowedStores(ctx context.Context, refs []string) context.Context {
	set := make(map[string]bool, len(refs)*2)
	for _, r := range refs {
		t := strings.TrimSpace(r)
		if t != "" {
			set[strings.ToLower(t)] = true
			set[strings.ToUpper(t)] = true
		}
	}
	return context.WithValue(ctx, growthAllowedStoresKey{}, set)
}

// StoreAllowedInContext reports whether a campaign/record belonging to (storeID, storeCode)
// is permitted by the SELECTED_STORES allowlist in ctx (always true when unrestricted).
func StoreAllowedInContext(ctx context.Context, storeID, storeCode string) bool {
	set, restricted := ctx.Value(growthAllowedStoresKey{}).(map[string]bool)
	if !restricted {
		return true
	}
	if len(set) == 0 {
		return false
	}
	if id := strings.ToLower(strings.TrimSpace(storeID)); id != "" && set[id] {
		return true
	}
	if code := strings.ToUpper(strings.TrimSpace(storeCode)); code != "" && set[code] {
		return true
	}
	return false
}

func (m *Module) resolveStoreUUID(ctx context.Context, merchantID, storeRef string) (string, error) {
	ref := strings.TrimSpace(storeRef)
	if ref == "" || strings.EqualFold(ref, "ALL") || strings.EqualFold(ref, "ALL_STORES") {
		return "", nil
	}
	if ref == "00000000-0000-0000-0000-000000000000" {
		return ref, nil
	}
	var id string
	err := m.pool.QueryRow(ctx, `
		SELECT id::text
		FROM inventory.seller_stores
		WHERE seller_id = $1
		  AND (id::text = $2 OR lower(store_code) = lower($2))
		LIMIT 1`, merchantID, ref).Scan(&id)
	if err != nil {
		return "00000000-0000-0000-0000-000000000000", nil
	}
	return id, nil
}
