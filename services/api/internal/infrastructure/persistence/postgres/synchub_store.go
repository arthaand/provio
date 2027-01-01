package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/commerce"
)

type SyncHubStore struct {
	pool *pgxpool.Pool
}

func NewSyncHubStore(pool *pgxpool.Pool) *SyncHubStore {
	return &SyncHubStore{pool: pool}
}

// syncChannelCatalogTables keeps channel_products, channel_product_variants, and
// channel_sku_mappings synchronized whenever Shopee or Loopa catalog pull completes.
func syncChannelCatalogTables(ctx context.Context, tx pgx.Tx, sellerID, channelAccountID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO channel_products
		    (id, merchant_id, channel_account_id, channel_code, master_product_id, external_product_id,
		     external_parent_sku, name, description, category, brand, image_url, status, selling_price, last_pulled_at)
		SELECT DISTINCT ON (cpm.channel_account_id, cpm.external_product_id)
		    uuid_generate_v7(),
		    cpm.merchant_id,
		    cpm.channel_account_id,
		    sc.code,
		    pv.product_id,
		    cpm.external_product_id,
		    p.internal_sku,
		    COALESCE(NULLIF(cpm.listing_title, ''), p.name),
		    p.description,
		    p.category,
		    p.brand,
		    p.image_url,
		    p.status,
		    GREATEST(
		        pv.selling_price,
		        CASE WHEN (pv.attributes->>'selling_price') ~ '^[0-9]+(\.[0-9]+)?$'
		             THEN (pv.attributes->>'selling_price')::numeric(15,2)
		             ELSE 0
		        END
		    ),
		    now()
		FROM channel_product_mappings cpm
		JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
		JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		WHERE cpm.merchant_id = $1 AND cpm.channel_account_id = $2
		ON CONFLICT (channel_account_id, external_product_id) DO UPDATE SET
		    master_product_id = COALESCE(EXCLUDED.master_product_id, channel_products.master_product_id),
		    name              = EXCLUDED.name,
		    category          = COALESCE(EXCLUDED.category, channel_products.category),
		    brand             = COALESCE(EXCLUDED.brand, channel_products.brand),
		    image_url         = COALESCE(EXCLUDED.image_url, channel_products.image_url),
		    selling_price     = CASE WHEN EXCLUDED.selling_price > 0 THEN EXCLUDED.selling_price ELSE channel_products.selling_price END,
		    last_pulled_at    = now(),
		    updated_at        = now()`,
		sellerID, channelAccountID,
	)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO channel_product_variants
		    (id, merchant_id, channel_product_id, channel_account_id, master_variant_id,
		     external_product_id, external_variant_id, external_sku, variant_name,
		     selling_price, channel_reported_qty, last_synced_qty, weight_grams, image_url, status)
		SELECT
		    uuid_generate_v7(),
		    cpm.merchant_id,
		    cp.id,
		    cpm.channel_account_id,
		    cpm.variant_id,
		    cpm.external_product_id,
		    cpm.external_variant_id,
		    COALESCE(NULLIF(cpm.external_sku, ''), pv.sku),
		    COALESCE(pv.variant_name, pv.attributes->>'variation', 'Default'),
		    GREATEST(
		        pv.selling_price,
		        CASE WHEN (pv.attributes->>'selling_price') ~ '^[0-9]+(\.[0-9]+)?$'
		             THEN (pv.attributes->>'selling_price')::numeric(15,2)
		             ELSE 0
		        END
		    ),
		    COALESCE(cis.channel_reported_qty, 0),
		    cis.PROVIO_pushed_qty,
		    pv.weight_grams,
		    pv.image_url,
		    pv.status
		FROM channel_product_mappings cpm
		JOIN channel_products cp
		  ON cp.channel_account_id = cpm.channel_account_id
		 AND cp.external_product_id = cpm.external_product_id
		 AND cp.merchant_id = cpm.merchant_id
		JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
		LEFT JOIN channel_inventory_snapshots cis ON cis.mapping_id = cpm.id AND cis.merchant_id = cpm.merchant_id
		WHERE cpm.merchant_id = $1 AND cpm.channel_account_id = $2
		ON CONFLICT (channel_account_id, external_product_id, external_variant_id) DO UPDATE SET
		    master_variant_id    = COALESCE(EXCLUDED.master_variant_id, channel_product_variants.master_variant_id),
		    external_sku         = COALESCE(EXCLUDED.external_sku, channel_product_variants.external_sku),
		    variant_name         = EXCLUDED.variant_name,
		    selling_price        = CASE WHEN EXCLUDED.selling_price > 0 THEN EXCLUDED.selling_price ELSE channel_product_variants.selling_price END,
		    channel_reported_qty = EXCLUDED.channel_reported_qty,
		    updated_at           = now()`,
		sellerID, channelAccountID,
	)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO channel_sku_mappings
		    (id, merchant_id, master_product_id, master_variant_id, master_sku,
		     channel_account_id, channel_code, external_product_id, external_variant_id, external_sku,
		     mapping_method, validation_status, sync_enabled, verified_at)
		SELECT DISTINCT ON (cpm.channel_account_id, cpm.variant_id)
		    uuid_generate_v7(),
		    cpm.merchant_id,
		    pv.product_id,
		    cpm.variant_id,
		    pv.sku,
		    cpm.channel_account_id,
		    sc.code,
		    cpm.external_product_id,
		    cpm.external_variant_id,
		    COALESCE(NULLIF(cpm.external_sku, ''), pv.sku),
		    'AUTO_SKU',
		    'VALIDATED',
		    cpm.sync_enabled,
		    now()
		FROM channel_product_mappings cpm
		JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
		WHERE cpm.merchant_id = $1 AND cpm.channel_account_id = $2
		ON CONFLICT (channel_account_id, master_variant_id) DO UPDATE SET
		    external_product_id = EXCLUDED.external_product_id,
		    external_variant_id = EXCLUDED.external_variant_id,
		    external_sku        = EXCLUDED.external_sku,
		    updated_at          = now()`,
		sellerID, channelAccountID,
	)
	return err
}

// GetDashboardSummary builds the Sync Dashboard. With a storeID, everything that belongs to a store
// (mappings, channel accounts, jobs, conflicts, failed items) is limited to it; the master catalogue
// counts stay merchant-wide because products and stock are central.
func (s *SyncHubStore) GetDashboardSummary(ctx context.Context, sellerID, storeID string) (synchub.SyncDashboardSummary, error) {
	storeID = strings.TrimSpace(storeID)
	out := synchub.SyncDashboardSummary{
		ChannelStatuses:  []synchub.ChannelConnectionSummary{},
		RecentJobs:       []synchub.SyncJobSummary{},
		ActionableErrors: []synchub.SyncErrorAlert{},
	}

	_ = s.pool.QueryRow(ctx, `SELECT count(*) FROM products WHERE merchant_id = $1 AND status <> 'ARCHIVED'`, sellerID).Scan(&out.TotalMasterProducts)
	_ = s.pool.QueryRow(ctx, `SELECT count(*) FROM product_variants WHERE merchant_id = $1 AND status <> 'ARCHIVED'`, sellerID).Scan(&out.TotalMasterSKUs)
	_ = s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT m.master_product_id)
		FROM channel_sku_mappings m
		JOIN channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
		WHERE m.merchant_id = $1 AND m.sync_enabled = true
		  AND ($2 = '' OR ca.seller_store_id::text = $2)`, sellerID, storeID).Scan(&out.TotalConnectedProducts)
	out.ProductsNotSynced = max(0, out.TotalMasterProducts-out.TotalConnectedProducts)

	_ = s.pool.QueryRow(ctx, `
		SELECT count(*) FROM sync_jobs
		WHERE merchant_id = $1 AND status IN ('FAILED', 'COMPLETED_WITH_ERRORS', 'PARTIALLY_FAILED')
		  AND ($2 = '' OR seller_store_id::text = $2)`, sellerID, storeID).Scan(&out.SyncFailedCount)

	_ = s.pool.QueryRow(ctx, `
		SELECT count(*) FROM sync_conflicts sc
		WHERE sc.merchant_id = $1 AND sc.status IN ('OPEN', 'MANUAL_REVIEW')
		  AND ($2 = '' OR EXISTS (
		        SELECT 1 FROM channel_accounts ca
		        WHERE ca.id = sc.channel_account_id AND ca.merchant_id = sc.merchant_id AND ca.seller_store_id::text = $2)
		      OR EXISTS (
		        SELECT 1 FROM sync_jobs j
		        WHERE j.id = sc.job_id AND j.merchant_id = sc.merchant_id AND j.seller_store_id::text = $2))`, sellerID, storeID).Scan(&out.OpenConflicts)

	_ = s.pool.QueryRow(ctx, `
		SELECT count(*) FROM sync_dead_letter_queue d
		WHERE d.merchant_id = $1 AND d.status = 'OPEN'
		  AND ($2 = '' OR EXISTS (
		        SELECT 1 FROM sync_jobs j WHERE j.id = d.job_id AND j.merchant_id = d.merchant_id AND j.seller_store_id::text = $2))`, sellerID, storeID).Scan(&out.OpenDLQCount)

	// Inventory mismatches: mapped SKUs where channel_reported_qty != Available Stock (Physical - Reserved - Safety)
	_ = s.pool.QueryRow(ctx, `
		WITH central AS (
		    SELECT variant_id,
		           GREATEST(0, COALESCE(SUM(on_hand - quarantined - reserved - safety_stock), 0)) AS avail
		    FROM inventory_balances
		    WHERE merchant_id = $1 AND seller_store_id IS NULL
		    GROUP BY variant_id
		)
		SELECT count(*)
		FROM channel_product_mappings cpm
		JOIN channel_inventory_snapshots cis ON cis.mapping_id = cpm.id AND cis.merchant_id = cpm.merchant_id
		JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
		LEFT JOIN central c ON c.variant_id = cpm.variant_id
		WHERE cpm.merchant_id = $1
		  AND cpm.mapping_status = 'ACTIVE'
		  AND ($2 = '' OR ca.seller_store_id::text = $2)
		  AND cis.channel_reported_qty <> COALESCE(c.avail, 0)`, sellerID, storeID).Scan(&out.InventoryMismatches)

	var lastSync *time.Time
	_ = s.pool.QueryRow(ctx, `
		SELECT GREATEST(
		    (SELECT max(finished_at) FROM sync_jobs WHERE merchant_id = $1 AND ($2 = '' OR seller_store_id::text = $2)),
		    (SELECT max(last_synced_at) FROM channel_accounts WHERE merchant_id = $1 AND ($2 = '' OR seller_store_id::text = $2))
		)`, sellerID, storeID).Scan(&lastSync)
	out.LastSynchronization = lastSync

	// Channel statuses across all omnichannel marketplaces
	channelMap := map[string]synchub.ChannelConnectionSummary{
		"SHOPEE":      {ChannelCode: "SHOPEE", ChannelName: "Shopee", Connected: false, APIHealth: "DISCONNECTED"},
		"LOOPA":       {ChannelCode: "LOOPA", ChannelName: "Loopa", Connected: false, APIHealth: "DISCONNECTED"},
		"TIKTOK_SHOP": {ChannelCode: "TIKTOK_SHOP", ChannelName: "TikTok Shop", Connected: false, APIHealth: "DISCONNECTED"},
		"TOKOPEDIA":   {ChannelCode: "TOKOPEDIA", ChannelName: "Tokopedia", Connected: false, APIHealth: "DISCONNECTED"},
		"SHOPIFY":     {ChannelCode: "SHOPIFY", ChannelName: "Shopify", Connected: false, APIHealth: "DISCONNECTED"},
	}
	chRows, err := s.pool.Query(ctx, `
		SELECT sc.code, sc.name, ca.id::text, ca.store_name, COALESCE(ss.store_code, ''),
		       regexp_replace(ca.account_identifier, '^(shop_id|store_id):', ''),
		       ca.connection_status, ca.api_status, ca.last_synced_at,
		       (SELECT count(*) FROM channel_sku_mappings m WHERE m.channel_account_id = ca.id AND m.merchant_id = ca.merchant_id)
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = ca.merchant_id
		WHERE ca.merchant_id = $1
		  AND ($2 = '' OR ca.seller_store_id::text = $2)
		ORDER BY ca.connection_status = 'CONNECTED' DESC, ca.created_at DESC`, sellerID, storeID)
	if err == nil {
		defer chRows.Close()
		for chRows.Next() {
			var code, name, accID, storeName, storeCode, extID, connStatus, apiStatus string
			var syncedAt *time.Time
			var mappedCnt int
			if err := chRows.Scan(&code, &name, &accID, &storeName, &storeCode, &extID, &connStatus, &apiStatus, &syncedAt, &mappedCnt); err != nil {
				continue
			}
			cur := channelMap[code]
			cur.ChannelCode = code
			cur.ChannelName = name
			cur.MappedSKUs += mappedCnt
			if connStatus == "CONNECTED" {
				cur.Connected = true
				cur.ConnectedCount++
				cur.AccountID = accID
				cur.StoreName = storeName
				cur.SellerStoreCode = storeCode
				cur.ExternalStoreID = extID
				cur.APIHealth = apiStatus
				if syncedAt != nil && (cur.LastSynchronized == nil || syncedAt.After(*cur.LastSynchronized)) {
					cur.LastSynchronized = syncedAt
				}
			}
			channelMap[code] = cur
		}
	}
	out.ChannelStatuses = []synchub.ChannelConnectionSummary{
		channelMap["SHOPEE"],
		channelMap["LOOPA"],
		channelMap["TIKTOK_SHOP"],
		channelMap["TOKOPEDIA"],
		channelMap["SHOPIFY"],
	}

	jobs, _ := s.ListSyncJobs(ctx, sellerID, storeID, "", "", 8)
	if jobs != nil {
		out.RecentJobs = jobs
	}

	errRows, qErr := s.pool.Query(ctx, `
		SELECT sji.id::text, sji.job_id::text, sj.destination_channel, sji.internal_sku,
		       COALESCE(sji.product_name, sji.internal_sku), COALESCE(sji.error_code, 'SYNC_ERROR'),
		       COALESCE(sji.error_message, 'Item gagal disinkronkan'), sji.updated_at
		FROM sync_job_items sji
		JOIN sync_jobs sj ON sj.id = sji.job_id AND sj.merchant_id = sji.merchant_id
		WHERE sji.merchant_id = $1 AND sji.status IN ('FAILED', 'CONFLICT')
		  AND ($2 = '' OR sj.seller_store_id::text = $2)
		ORDER BY sji.updated_at DESC
		LIMIT 10`, sellerID, storeID)
	if qErr == nil {
		defer errRows.Close()
		for errRows.Next() {
			var a synchub.SyncErrorAlert
			if err := errRows.Scan(&a.ID, &a.JobID, &a.ChannelCode, &a.InternalSKU, &a.ProductName, &a.ErrorType, &a.Message, &a.OccurredAt); err == nil {
				out.ActionableErrors = append(out.ActionableErrors, a)
			}
		}
	}
	return out, nil
}

func (s *SyncHubStore) ListSyncableProducts(
	ctx context.Context,
	sellerID, storeID, search, category, skuFilter, channelFilter string,
	limit, offset int,
) ([]synchub.SyncableProductRow, int, error) {
	return s.ListSyncableProductsForSourceAccount(ctx, sellerID, storeID, "", search, category, skuFilter, channelFilter, limit, offset)
}

func (s *SyncHubStore) ListSyncableProductsForSourceAccount(
	ctx context.Context,
	sellerID, storeID, sourceAccountID, search, category, skuFilter, channelFilter string,
	limit, offset int,
) ([]synchub.SyncableProductRow, int, error) {
	storeID = strings.TrimSpace(storeID)
	srcAccID := strings.TrimSpace(sourceAccountID)
	q := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
	cat := strings.TrimSpace(category)
	skuQ := "%" + strings.ToLower(strings.TrimSpace(skuFilter)) + "%"
	chF := strings.ToUpper(strings.TrimSpace(channelFilter))

	var total int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM products p
		WHERE p.merchant_id = $1
		  AND p.status <> 'ARCHIVED'
		  AND ($2 = '%%' OR lower(p.name) LIKE $2 OR lower(p.internal_sku) LIKE $2)
		  AND ($3 = '' OR p.category = $3)
		  AND ($4 = '%%' OR lower(p.internal_sku) LIKE $4 OR EXISTS (
		        SELECT 1 FROM product_variants pv WHERE pv.product_id = p.id AND pv.merchant_id = p.merchant_id AND lower(pv.sku) LIKE $4
		      ))
		  AND ($5 = '' OR ($5 = 'UNMAPPED' AND NOT EXISTS (
		        SELECT 1 FROM channel_sku_mappings m WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id
		      )) OR EXISTS (
		        SELECT 1 FROM channel_sku_mappings m WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id AND m.channel_code = $5
		          AND ($6 = '' OR m.channel_account_id IN (SELECT id FROM channel_accounts WHERE merchant_id = $1 AND seller_store_id::text = $6))
		      ))
		  AND ($7 = '' OR EXISTS (
		        SELECT 1 FROM channel_products cp
		        WHERE cp.merchant_id = p.merchant_id AND cp.master_product_id = p.id AND cp.channel_account_id::text = $7
		      ) OR EXISTS (
		        SELECT 1 FROM channel_sku_mappings m
		        WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id AND m.channel_account_id::text = $7
		      ))
		  AND ($7 <> '' OR $6 = '' OR EXISTS (
		        SELECT 1 FROM channel_products cp
		        JOIN channel_accounts ca ON ca.id = cp.channel_account_id AND ca.merchant_id = cp.merchant_id
		        WHERE cp.merchant_id = p.merchant_id AND cp.master_product_id = p.id AND ca.seller_store_id::text = $6
		      ) OR EXISTS (
		        SELECT 1 FROM channel_sku_mappings m
		        JOIN channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
		        WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id AND ca.seller_store_id::text = $6
		      ) OR (
		        NOT EXISTS (SELECT 1 FROM channel_products cp WHERE cp.merchant_id = p.merchant_id AND cp.master_product_id = p.id)
		        AND NOT EXISTS (SELECT 1 FROM channel_sku_mappings m WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id)
		      ))`,
		sellerID, q, cat, skuQ, chF, storeID, srcAccID,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT p.id::text,
		       p.internal_sku,
		       p.name,
		       COALESCE(p.description, ''),
		       COALESCE(p.category, 'General'),
		       COALESCE(p.brand, ''),
		       COALESCE(p.image_url, ''),
		       p.status,
		       COALESCE((
		           SELECT GREATEST(
		               MAX(pv.selling_price),
		               MAX(CASE WHEN (pv.attributes->>'selling_price') ~ '^[0-9]+(\.[0-9]+)?$'
		                        THEN (pv.attributes->>'selling_price')::numeric(15,2)
		                        ELSE 0 END)
		           )
		           FROM product_variants pv
		           WHERE pv.product_id = p.id AND pv.merchant_id = p.merchant_id
		       ), 0)::float8,
		       (SELECT count(*) FROM product_variants pv WHERE pv.product_id = p.id AND pv.merchant_id = p.merchant_id),
		       COALESCE((
		           SELECT SUM(GREATEST(0, ib.on_hand - ib.quarantined - ib.reserved - ib.safety_stock))
		           FROM inventory_balances ib
		           JOIN product_variants pv ON pv.id = ib.variant_id AND pv.merchant_id = ib.merchant_id
		           WHERE pv.product_id = p.id AND ib.merchant_id = p.merchant_id AND ib.seller_store_id IS NULL
		       ), 0),
		       p.updated_at
		FROM products p
		WHERE p.merchant_id = $1
		  AND p.status <> 'ARCHIVED'
		  AND ($2 = '%%' OR lower(p.name) LIKE $2 OR lower(p.internal_sku) LIKE $2)
		  AND ($3 = '' OR p.category = $3)
		  AND ($4 = '%%' OR lower(p.internal_sku) LIKE $4 OR EXISTS (
		        SELECT 1 FROM product_variants pv WHERE pv.product_id = p.id AND pv.merchant_id = p.merchant_id AND lower(pv.sku) LIKE $4
		      ))
		  AND ($5 = '' OR ($5 = 'UNMAPPED' AND NOT EXISTS (
		        SELECT 1 FROM channel_sku_mappings m WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id
		      )) OR EXISTS (
		        SELECT 1 FROM channel_sku_mappings m WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id AND m.channel_code = $5
		          AND ($8 = '' OR m.channel_account_id IN (SELECT id FROM channel_accounts WHERE merchant_id = $1 AND seller_store_id::text = $8))
		      ))
		  AND ($9 = '' OR EXISTS (
		        SELECT 1 FROM channel_products cp
		        WHERE cp.merchant_id = p.merchant_id AND cp.master_product_id = p.id AND cp.channel_account_id::text = $9
		      ) OR EXISTS (
		        SELECT 1 FROM channel_sku_mappings m
		        WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id AND m.channel_account_id::text = $9
		      ))
		  AND ($9 <> '' OR $8 = '' OR EXISTS (
		        SELECT 1 FROM channel_products cp
		        JOIN channel_accounts ca ON ca.id = cp.channel_account_id AND ca.merchant_id = cp.merchant_id
		        WHERE cp.merchant_id = p.merchant_id AND cp.master_product_id = p.id AND ca.seller_store_id::text = $8
		      ) OR EXISTS (
		        SELECT 1 FROM channel_sku_mappings m
		        JOIN channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
		        WHERE m.master_product_id = p.id AND m.merchant_id = p.merchant_id AND ca.seller_store_id::text = $8
		      ) OR (
		        NOT EXISTS (SELECT 1 FROM channel_products cp WHERE cp.merchant_id = p.merchant_id AND cp.master_product_id = p.id)
		        AND NOT EXISTS (SELECT 1 FROM channel_sku_mappings m WHERE m.master_product_id = p.id AND m.merchant_id = p.id)
		      ))
		ORDER BY p.updated_at DESC, p.internal_sku ASC
		LIMIT $6 OFFSET $7`,
		sellerID, q, cat, skuQ, chF, limit, offset, storeID, srcAccID,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []synchub.SyncableProductRow{}
	prodIdx := map[string]int{}
	prodIDs := []string{}
	for rows.Next() {
		var r synchub.SyncableProductRow
		if err := rows.Scan(
			&r.ProductID, &r.MasterSKU, &r.Name, &r.Description, &r.Category, &r.Brand,
			&r.ImageURL, &r.Status, &r.SellingPrice, &r.VariantsCount, &r.AvailableStock, &r.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		r.MappedChannels = []string{}
		r.ChannelSKUs = map[string]string{}
		r.ChannelPrices = map[string]float64{}
		r.ChannelTitles = map[string]string{}
		prodIdx[r.ProductID] = len(out)
		prodIDs = append(prodIDs, r.ProductID)
		out = append(out, r)
	}

	if len(prodIDs) > 0 {
		mRows, mErr := s.pool.Query(ctx, `
			SELECT cp.master_product_id::text, cp.channel_code,
			       COALESCE(cp.external_parent_sku, ''), cp.selling_price::float8, cp.name
			FROM channel_products cp
			WHERE cp.merchant_id = $1 AND cp.master_product_id::text = ANY($2)
			  AND ($3 = '' OR cp.channel_account_id IN (
			        SELECT id FROM channel_accounts WHERE merchant_id = $1 AND seller_store_id::text = $3))`,
			sellerID, prodIDs, storeID)
		if mErr == nil {
			defer mRows.Close()
			for mRows.Next() {
				var pid, chCode, extSKU, title string
				var price float64
				if err := mRows.Scan(&pid, &chCode, &extSKU, &price, &title); err == nil {
					if idx, ok := prodIdx[pid]; ok {
						if !slices.Contains(out[idx].MappedChannels, chCode) {
							out[idx].MappedChannels = append(out[idx].MappedChannels, chCode)
						}
						out[idx].ChannelSKUs[chCode] = extSKU
						out[idx].ChannelPrices[chCode] = price
						out[idx].ChannelTitles[chCode] = title
						if price > 0 && out[idx].SellingPrice > 0 && math.Abs(price-out[idx].SellingPrice) >= 1 {
							out[idx].HasPriceConflict = true
						}
					}
				}
			}
		}
	}
	return out, total, nil
}

func (s *SyncHubStore) resolveCandidateProducts(ctx context.Context, in synchub.StartProductSyncInput) ([]synchub.SyncableProductRow, error) {
	if in.Scope == "SELECTIVE" && len(in.ProductIDs) > 0 {
		all, _, err := s.ListSyncableProductsForSourceAccount(ctx, in.SellerID, in.StoreID, in.SourceAccountID, "", "", "", "", 100000, 0)
		if err != nil {
			return nil, err
		}
		want := make(map[string]bool, len(in.ProductIDs))
		for _, id := range in.ProductIDs {
			want[strings.TrimSpace(id)] = true
		}
		filtered := make([]synchub.SyncableProductRow, 0, len(in.ProductIDs))
		for _, r := range all {
			if want[r.ProductID] {
				filtered = append(filtered, r)
			}
		}
		return filtered, nil
	}
	// FULL scope covers every matching product (previously capped at 500).
	rows, _, err := s.ListSyncableProductsForSourceAccount(ctx, in.SellerID, in.StoreID, in.SourceAccountID, in.SearchQuery, in.CategoryFilter, "", "", 100000, 0)
	return rows, err
}

func (s *SyncHubStore) BuildProductSyncPreview(ctx context.Context, in synchub.StartProductSyncInput) (synchub.ProductSyncPreviewResponse, error) {
	route, err := synchub.ParseProductRoute(in.RoutePattern)
	if err != nil {
		return synchub.ProductSyncPreviewResponse{}, err
	}
	if err := s.validateRouteAccounts(ctx, in, route); err != nil {
		return synchub.ProductSyncPreviewResponse{}, err
	}
	candidates, err := s.resolveCandidateProducts(ctx, in)
	if err != nil {
		return synchub.ProductSyncPreviewResponse{}, err
	}

	resp := synchub.ProductSyncPreviewResponse{
		RoutePattern:       route.RoutePattern,
		SourceChannel:      route.SourceChannel,
		DestinationChannel: route.DestinationChannel,
		Scope:              in.Scope,
		SelectedFields:     in.SelectedFields,
		TotalCandidates:    len(candidates),
		Items:              make([]synchub.ProductSyncPreviewItem, 0, len(candidates)),
	}

	hasField := func(f string) bool {
		return len(in.SelectedFields) == 0 || slices.Contains(in.SelectedFields, f)
	}

	var destListings map[string]destChannelProductInfo
	if strings.TrimSpace(in.DestAccountID) != "" && route.DestinationChannel != "PROVIO" {
		ids := make([]string, 0, len(candidates))
		for _, c := range candidates {
			ids = append(ids, c.ProductID)
		}
		destListings, err = s.loadDestAccountProducts(ctx, in.SellerID, in.DestAccountID, ids)
		if err != nil {
			return synchub.ProductSyncPreviewResponse{}, err
		}
	}

	var variantSKUs map[string]variantSKUDiff
	if hasField("sku") && route.DestinationChannel == "SHOPEE" {
		ids := make([]string, 0, len(candidates))
		for _, c := range candidates {
			ids = append(ids, c.ProductID)
		}
		variantSKUs, err = s.variantSKUDiffsForAccount(ctx, in.SellerID, route.DestinationChannel, in.DestAccountID, ids)
		if err != nil {
			return synchub.ProductSyncPreviewResponse{}, err
		}
	}

	for _, c := range candidates {
		var vsku *variantSKUDiff
		if d, ok := variantSKUs[c.ProductID]; ok {
			vsku = &d
		}
		var destOv *destChannelProductInfo
		if destListings != nil {
			info := destListings[c.ProductID]
			destOv = &info
		}
		plan := planProductSyncForDest(route, c, hasField, vsku, destOv)
		if plan.AnyChanged {
			resp.WillModifyCount++
		}
		if plan.HasConflict {
			resp.ConflictsDetected++
		}
		if len(resp.Items) < 150 {
			resp.Items = append(resp.Items, synchub.ProductSyncPreviewItem{
				ProductID:          c.ProductID,
				ProductName:        c.Name,
				MasterSKU:          c.MasterSKU,
				SourceChannel:      route.SourceChannel,
				DestinationChannel: route.DestinationChannel,
				SourceSKU:          plan.SourceSKU,
				DestinationSKU:     plan.DestinationSKU,
				Category:           c.Category,
				VariantsCount:      c.VariantsCount,
				ImageURL:           c.ImageURL,
				Action:             plan.Action,
				FieldChanges:       plan.Diffs,
				HasConflict:        plan.HasConflict,
			})
		}
	}
	return resp, nil
}

func (s *SyncHubStore) EnqueueProductSyncJob(ctx context.Context, in synchub.StartProductSyncInput) (synchub.SyncJobSummary, error) {
	route, err := synchub.ParseProductRoute(in.RoutePattern)
	if err != nil {
		return synchub.SyncJobSummary{}, err
	}
	if err := s.validateRouteAccounts(ctx, in, route); err != nil {
		return synchub.SyncJobSummary{}, err
	}
	candidates, err := s.resolveCandidateProducts(ctx, in)
	if err != nil {
		return synchub.SyncJobSummary{}, err
	}

	hasField := func(f string) bool {
		return len(in.SelectedFields) == 0 || slices.Contains(in.SelectedFields, f)
	}
	var destListings map[string]destChannelProductInfo
	if strings.TrimSpace(in.DestAccountID) != "" && route.DestinationChannel != "PROVIO" {
		ids := make([]string, 0, len(candidates))
		for _, c := range candidates {
			ids = append(ids, c.ProductID)
		}
		if destListings, err = s.loadDestAccountProducts(ctx, in.SellerID, in.DestAccountID, ids); err != nil {
			return synchub.SyncJobSummary{}, err
		}
	}

	var variantSKUs map[string]variantSKUDiff
	if hasField("sku") && route.DestinationChannel == "SHOPEE" {
		ids := make([]string, 0, len(candidates))
		for _, c := range candidates {
			ids = append(ids, c.ProductID)
		}
		if variantSKUs, err = s.variantSKUDiffsForAccount(ctx, in.SellerID, route.DestinationChannel, in.DestAccountID, ids); err != nil {
			return synchub.SyncJobSummary{}, err
		}
	}

	var jobID string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Idempotent replay check
		if err := tx.QueryRow(ctx, `
			SELECT id::text FROM sync_jobs WHERE merchant_id = $1 AND idempotency_key = $2`,
			in.SellerID, in.IdempotencyKey).Scan(&jobID); err == nil && jobID != "" {
			return nil
		}

		jobID = synchub.NewUUIDv7()
		corrID := synchub.NewUUIDv7()
		fieldsJSON, _ := json.Marshal(in.SelectedFields)
		var initBy any
		if strings.TrimSpace(in.ActorUserID) != "" {
			initBy = strings.TrimSpace(in.ActorUserID)
		}
		actorName := strings.TrimSpace(in.ActorName)
		if actorName == "" {
			actorName = "Business Owner"
		}

		provCode := route.DestinationChannel
		if provCode == "PROVIO" {
			provCode = route.SourceChannel
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO sync_jobs
			    (id, merchant_id, provider_code, job_type, direction, trigger_type, status,
			     idempotency_key, correlation_id, max_attempts, next_attempt_at,
			     source_channel, destination_channel, route_pattern, sync_scope, selected_fields,
			     total_items, processed_items, success_items, failed_items, initiated_by, initiated_by_name,
			     seller_store_id, source_account_id, dest_account_id)
			VALUES ($1, $2, $3, 'PRODUCT_SYNC', $4, 'MANUAL', 'PENDING',
			        $5, $6, 5, now(),
			        $7, $8, $9, $10, $11,
			        $12, 0, 0, 0, $13, $14,
			        NULLIF($15, '')::uuid, NULLIF($16, '')::uuid, NULLIF($17, '')::uuid)`,
			jobID, in.SellerID, provCode, route.Direction,
			in.IdempotencyKey, corrID,
			route.SourceChannel, route.DestinationChannel, route.RoutePattern, in.Scope, fieldsJSON,
			len(candidates), initBy, actorName,
			strings.TrimSpace(in.StoreID), strings.TrimSpace(in.SourceAccountID), strings.TrimSpace(in.DestAccountID),
		); err != nil {
			return fmt.Errorf("insert product sync_job: %w", err)
		}

		for _, c := range candidates {
			itemID := synchub.NewUUIDv7()
			var vsku *variantSKUDiff
			if d, ok := variantSKUs[c.ProductID]; ok {
				vsku = &d
			}
			var destOv *destChannelProductInfo
			if destListings != nil {
				info := destListings[c.ProductID]
				destOv = &info
			}
			plan := planProductSyncForDest(route, c, hasField, vsku, destOv)
			before := map[string]any{
				"name":           c.Name,
				"master_sku":     c.MasterSKU,
				"category":       c.Category,
				"selling_price":  c.SellingPrice,
				"channel_prices": c.ChannelPrices,
				// The plan the user confirmed in the preview, kept for Sync History.
				"selected_fields": in.SelectedFields,
				"planned_action":  plan.Action,
				"planned_changes": plan.Diffs,
			}
			if vsku != nil {
				before["variant_sku_plan"] = vsku.Rows
			}
			beforeJSON, _ := json.Marshal(before)
			extSKU := c.ChannelSKUs[route.DestinationChannel]
			if extSKU == "" {
				extSKU = c.MasterSKU
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO sync_job_items
				    (id, merchant_id, job_id, product_id, internal_sku, external_sku, warehouse_code,
				     product_name, action_type, requested_qty, status, before_data)
				VALUES ($1, $2, $3, $4, $5, $6, 'DEFAULT', $7, 'PRODUCT_SYNC', 0, 'PENDING', $8)
				ON CONFLICT (job_id, internal_sku, warehouse_code) DO NOTHING`,
				itemID, in.SellerID, jobID, c.ProductID, truncateStr(c.MasterSKU, 95), truncateStr(extSKU, 95),
				truncateStr(c.Name, 290), beforeJSON,
			); err != nil {
				return fmt.Errorf("insert product sync_job_item %s: %w", c.MasterSKU, err)
			}
		}

		auditID := synchub.NewUUIDv7()
		afterAudit, _ := json.Marshal(map[string]any{
			"route_pattern":   route.RoutePattern,
			"scope":           in.Scope,
			"seller_store_id": in.StoreID,
			"total_products":  len(candidates),
			"selected_fields": in.SelectedFields,
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, $3, 'USER', 'PRODUCT_SYNC_JOB_QUEUED', 'sync_job', $4, $5)`,
			auditID, in.SellerID, initBy, jobID, afterAudit)
		return nil
	})
	if err != nil {
		return synchub.SyncJobSummary{}, err
	}
	det, err := s.GetSyncJobDetail(ctx, in.SellerID, jobID)
	return det.Job, err
}

func (s *SyncHubStore) ListInventorySyncRows(
	ctx context.Context,
	sellerID, storeID, search, warehouseID, channelFilter string,
	mismatchesOnly bool,
	limit, offset int,
) ([]synchub.InventorySyncRow, int, error) {
	storeID = strings.TrimSpace(storeID)
	q := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
	whF := strings.TrimSpace(warehouseID)
	chF := strings.ToUpper(strings.TrimSpace(channelFilter))

	rows, err := s.pool.Query(ctx, `
		SELECT pv.id::text,
		       p.id::text,
		       p.internal_sku,
		       pv.sku,
		       p.name,
		       COALESCE(pv.variant_name, pv.attributes->>'variation', 'Default'),
		       COALESCE(NULLIF(pv.image_url, ''), p.image_url, ''),
		       COALESCE(p.category, 'General'),
		       w.id::text,
		       w.code,
		       w.name,
		       GREATEST(0, ib.on_hand - ib.quarantined) AS physical_stock,
		       ib.reserved,
		       GREATEST(ib.safety_stock, pv.safety_stock) AS safety_stock,
		       ib.updated_at
		FROM inventory_balances ib
		JOIN warehouses w ON w.id = ib.warehouse_id AND w.merchant_id = ib.merchant_id
		JOIN product_variants pv ON pv.id = ib.variant_id AND pv.merchant_id = ib.merchant_id
		JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		WHERE ib.merchant_id = $1
		  AND ib.seller_store_id IS NULL
		  AND ($2 = '%%' OR lower(pv.sku) LIKE $2 OR lower(p.internal_sku) LIKE $2 OR lower(p.name) LIKE $2)
		  AND ($3 = '' OR w.id::text = $3 OR w.code = $3)
		  AND ($4 = '' OR EXISTS (
		        SELECT 1 FROM channel_sku_mappings m
		        WHERE m.master_variant_id = pv.id AND m.merchant_id = pv.merchant_id AND m.channel_code = $4
		          AND ($5 = '' OR m.channel_account_id IN (SELECT id FROM channel_accounts WHERE merchant_id = $1 AND seller_store_id::text = $5))
		      ))
		  AND ($5 = '' OR EXISTS (
		        SELECT 1 FROM channel_sku_mappings m
		        WHERE m.master_variant_id = pv.id AND m.merchant_id = pv.merchant_id
		          AND m.channel_account_id IN (SELECT id FROM channel_accounts WHERE merchant_id = $1 AND seller_store_id::text = $5)
		      ))
		ORDER BY (ib.on_hand - ib.reserved) DESC, pv.sku ASC
		LIMIT 50000`,
		sellerID, q, whF, chF, storeID,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	all := []synchub.InventorySyncRow{}
	varIdx := map[string][]int{}
	varIDs := []string{}
	for rows.Next() {
		var r synchub.InventorySyncRow
		var updAt time.Time
		if err := rows.Scan(
			&r.VariantID, &r.ProductID, &r.ParentSKU, &r.MasterSKU, &r.ProductName, &r.VariantName, &r.ImageURL, &r.Category,
			&r.WarehouseID, &r.WarehouseCode, &r.WarehouseName,
			&r.PhysicalStock, &r.ReservedStock, &r.SafetyStock, &updAt,
		); err != nil {
			return nil, 0, err
		}
		r.AvailableStock = synchub.ComputeAvailableStock(r.PhysicalStock, r.ReservedStock, r.SafetyStock)
		r.ChannelAllocation = map[string]int{}
		r.ChannelReported = map[string]int{}
		r.ShopeeWarehouseStock = map[string]int{}
		r.LastSyncedStock = map[string]int{}
		r.MappedChannels = []string{}
		varIdx[r.VariantID] = append(varIdx[r.VariantID], len(all))
		varIDs = append(varIDs, r.VariantID)
		all = append(all, r)
	}

	activeRules := loadActiveChannelRules(ctx, s.pool, sellerID)

	if len(varIDs) > 0 {
		cRows, cErr := s.pool.Query(ctx, `
			SELECT cpm.variant_id::text, sc.code, COALESCE(ca.seller_store_id::text, ''),
			       COALESCE(cis.channel_reported_qty, 0),
			       COALESCE(cis.shopee_warehouse_qty, 0),
			       COALESCE(cis.PROVIO_pushed_qty, cis.channel_reported_qty, 0),
			       cis.captured_at
			FROM channel_product_mappings cpm
			JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
			JOIN sales_channels sc ON sc.id = ca.sales_channel_id
			LEFT JOIN channel_inventory_snapshots cis ON cis.mapping_id = cpm.id AND cis.merchant_id = cpm.merchant_id
			WHERE cpm.merchant_id = $1 AND cpm.variant_id::text = ANY($2) AND cpm.mapping_status = 'ACTIVE'
			  AND ($3 = '' OR ca.seller_store_id::text = $3)`,
			sellerID, varIDs, storeID)
		if cErr == nil {
			defer cRows.Close()
			for cRows.Next() {
				var vid, chCode, accStoreID string
				var repQty, whQty, pushedQty int
				var capAt *time.Time
				if err := cRows.Scan(&vid, &chCode, &accStoreID, &repQty, &whQty, &pushedQty, &capAt); err == nil {
					for _, idx := range varIdx[vid] {
						if !slices.Contains(all[idx].MappedChannels, chCode) {
							all[idx].MappedChannels = append(all[idx].MappedChannels, chCode)
						}
						allocQty, _, _ := commerce.EvaluateChannelAllocation(all[idx].AvailableStock, commerce.AllocationEvalContext{
							SellerStoreID: accStoreID,
							ChannelCode:   chCode,
							VariantSKU:    all[idx].MasterSKU,
							ParentSKU:     all[idx].ParentSKU,
							Category:      all[idx].Category,
							WarehouseID:   all[idx].WarehouseID,
							WarehouseCode: all[idx].WarehouseCode,
						}, activeRules)
						all[idx].ChannelAllocation[chCode] = allocQty
						all[idx].ChannelReported[chCode] = repQty
						if whQty > 0 {
							all[idx].ShopeeWarehouseStock[chCode] = whQty
						}
						all[idx].LastSyncedStock[chCode] = pushedQty
						if repQty != allocQty {
							all[idx].HasMismatch = true
						}
						if capAt != nil && (all[idx].LastSyncedAt == nil || capAt.After(*all[idx].LastSyncedAt)) {
							all[idx].LastSyncedAt = capAt
						}
					}
				}
			}
		}
	}

	filtered := make([]synchub.InventorySyncRow, 0, len(all))
	for _, r := range all {
		if mismatchesOnly && !r.HasMismatch {
			continue
		}
		filtered = append(filtered, r)
	}
	total := len(filtered)
	if offset >= total {
		return []synchub.InventorySyncRow{}, total, nil
	}
	end := min(total, offset+limit)
	return filtered[offset:end], total, nil
}

// productSyncPlan is what a product sync will change for one product. The preview
// shows it, and the job stores it on each item so Sync History can show it later.
type productSyncPlan struct {
	SourceSKU      string
	DestinationSKU string
	Action         string
	Diffs          []synchub.FieldDiff
	HasConflict    bool
	AnyChanged     bool
}

type destChannelProductInfo struct {
	Exists bool
	SKU    string
	Title  string
	Price  float64
}

func (s *SyncHubStore) loadDestAccountProducts(ctx context.Context, sellerID, destAccountID string, productIDs []string) (map[string]destChannelProductInfo, error) {
	out := make(map[string]destChannelProductInfo, len(productIDs))
	destAccountID = strings.TrimSpace(destAccountID)
	if destAccountID == "" || len(productIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT cp.master_product_id::text, COALESCE(cp.external_parent_sku, ''), cp.selling_price::float8, cp.name
		FROM channel_products cp
		WHERE cp.merchant_id = $1 AND cp.channel_account_id::text = $2 AND cp.master_product_id::text = ANY($3)`,
		sellerID, destAccountID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("query destination account products: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var pid, sku, name string
		var price float64
		if err := rows.Scan(&pid, &sku, &price, &name); err != nil {
			return nil, err
		}
		out[pid] = destChannelProductInfo{Exists: true, SKU: sku, Title: name, Price: price}
	}
	return out, rows.Err()
}

func planProductSync(route synchub.RouteSpec, c synchub.SyncableProductRow, hasField func(string) bool, vsku *variantSKUDiff) productSyncPlan {
	return planProductSyncForDest(route, c, hasField, vsku, nil)
}

func planProductSyncForDest(route synchub.RouteSpec, c synchub.SyncableProductRow, hasField func(string) bool, vsku *variantSKUDiff, destOverride *destChannelProductInfo) productSyncPlan {
	srcSKU := c.MasterSKU
	if route.SourceChannel != "PROVIO" {
		if sSKU := c.ChannelSKUs[route.SourceChannel]; sSKU != "" {
			srcSKU = sSKU
		}
	}
	destSKU := c.MasterSKU
	if route.DestinationChannel != "PROVIO" {
		if destOverride != nil {
			if destOverride.Exists && destOverride.SKU != "" {
				destSKU = destOverride.SKU
			}
		} else if dSKU := c.ChannelSKUs[route.DestinationChannel]; dSKU != "" {
			destSKU = dSKU
		}
	}

	var diffs []synchub.FieldDiff
	action := "UPDATE_FIELDS"
	hasConflict := false

	destExists := route.DestinationChannel == "PROVIO" || slices.Contains(c.MappedChannels, route.DestinationChannel)
	if destOverride != nil && route.DestinationChannel != "PROVIO" {
		destExists = destOverride.Exists
	}
	if !destExists {
		action = "CREATE_LISTING"
	} else if route.Direction == "INBOUND" {
		action = "INBOUND_IMPORT"
	}

	destTitle := c.Name
	if route.DestinationChannel != "PROVIO" {
		if destOverride != nil {
			if destOverride.Exists && destOverride.Title != "" {
				destTitle = destOverride.Title
			} else if !destExists {
				destTitle = "(Belum dipublikasikan di toko tujuan)"
			}
		} else if t, ok := c.ChannelTitles[route.DestinationChannel]; ok && t != "" {
			destTitle = t
		} else if !destExists {
			destTitle = "(Belum dipublikasikan)"
		}
	}
	srcTitle := c.Name
	if route.SourceChannel != "PROVIO" {
		if t := c.ChannelTitles[route.SourceChannel]; t != "" {
			srcTitle = t
		}
	}

	if hasField("name") {
		changed := !destExists || srcTitle != destTitle
		conflict := destExists && srcTitle != destTitle && route.Direction == "INBOUND"
		if conflict {
			hasConflict = true
		}
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "name",
			BeforeValue: destTitle,
			AfterValue:  srcTitle,
			Changed:     changed,
			Conflict:    conflict,
		})
	}

	if hasField("sku") {
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "sku",
			BeforeValue: destSKU,
			AfterValue:  c.MasterSKU,
			Changed:     !destExists || destSKU != c.MasterSKU,
		})
		if vsku != nil {
			before := fmt.Sprintf("%d dari %d SKU variasi berbeda", vsku.Differing, vsku.Total)
			if len(vsku.Samples) > 0 {
				before += " · contoh: " + strings.Join(vsku.Samples, ", ")
			}
			diffs = append(diffs, synchub.FieldDiff{
				Field:       "variant_sku",
				BeforeValue: before,
				AfterValue:  fmt.Sprintf("%d SKU variasi = SKU PROVIO", vsku.Total),
				Changed:     vsku.Differing > 0,
			})
		}
	}

	if hasField("category") {
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "category",
			BeforeValue: c.Category,
			AfterValue:  c.Category,
			Changed:     !destExists,
		})
	}

	if hasField("variants") {
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "variants",
			BeforeValue: fmt.Sprintf("%d varian", c.VariantsCount),
			AfterValue:  fmt.Sprintf("%d varian (%d unit tersedia)", c.VariantsCount, c.AvailableStock),
			Changed:     !destExists,
		})
	}

	if hasField("selling_price") {
		srcPrice := c.SellingPrice
		if route.SourceChannel != "PROVIO" && c.ChannelPrices[route.SourceChannel] > 0 {
			srcPrice = c.ChannelPrices[route.SourceChannel]
		}
		destPrice := c.SellingPrice
		if route.DestinationChannel != "PROVIO" {
			if destOverride != nil {
				destPrice = destOverride.Price
			} else {
				destPrice = c.ChannelPrices[route.DestinationChannel]
			}
		}
		changed := !destExists || math.Abs(srcPrice-destPrice) >= 1
		conflict := destExists && destPrice > 0 && srcPrice > 0 && math.Abs(srcPrice-destPrice) >= 1
		if conflict {
			hasConflict = true
		}
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "selling_price",
			BeforeValue: destPrice,
			AfterValue:  srcPrice,
			Changed:     changed,
			Conflict:    conflict,
		})
	}

	anyChanged := !destExists
	for _, d := range diffs {
		if d.Changed {
			anyChanged = true
		}
	}
	if !anyChanged && route.Direction == "OUTBOUND" {
		// Force push still permitted on explicit sync; mark clearly.
		action = "VERIFY_AND_SYNC"
	}
	return productSyncPlan{
		SourceSKU:      srcSKU,
		DestinationSKU: destSKU,
		Action:         action,
		Diffs:          diffs,
		HasConflict:    hasConflict,
		AnyChanged:     anyChanged,
	}
}

// variantSKUPlanRow is one variation's SKU before and after a product sync. It is
// stored in sync_job_items.before_data ("variant_sku_plan") for Sync History.
type variantSKUPlanRow struct {
	VariantID   string `json:"variant_id"`
	VariantName string `json:"variant_name"`
	ModelID     string `json:"shopee_model_id"`
	CurrentSKU  string `json:"current_sku"`
	TargetSKU   string `json:"target_sku"`
	Changed     bool   `json:"changed"`
}

// variantSKUDiff compares a product's variation SKUs in PROVIO with the SKUs last
// read from the destination channel (channel_product_mappings.external_sku).
type variantSKUDiff struct {
	Total     int
	Differing int
	Samples   []string // "current → new", at most two
	Rows      []variantSKUPlanRow
}

// variantSKUDiffs reads the variation SKUs of the channel account a product push uses:
// the connected account that already lists the product, else the oldest connected one
// (the same choice as LoadOutboundProductPayload).
func (s *SyncHubStore) variantSKUDiffs(ctx context.Context, sellerID, channelCode string, productIDs []string) (map[string]variantSKUDiff, error) {
	return s.variantSKUDiffsForAccount(ctx, sellerID, channelCode, "", productIDs)
}

func (s *SyncHubStore) variantSKUDiffsForAccount(ctx context.Context, sellerID, channelCode, destAccountID string, productIDs []string) (map[string]variantSKUDiff, error) {
	out := make(map[string]variantSKUDiff, len(productIDs))
	destAccountID = strings.TrimSpace(destAccountID)
	if len(productIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		WITH accs AS (
		    SELECT ca.id, ca.created_at
		    FROM channel_accounts ca
		    JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		    WHERE ca.merchant_id = $1 AND sc.code = $2 AND ca.connection_status = 'CONNECTED'
		      AND ($4 = '' OR ca.id::text = $4)
		),
		prod_acc AS (
		    SELECT p.pid,
		           (SELECT a.id FROM accs a
		            ORDER BY EXISTS (
		                         SELECT 1 FROM channel_products cp
		                         WHERE cp.channel_account_id = a.id AND cp.merchant_id = $1
		                           AND cp.master_product_id::text = p.pid
		                     ) DESC,
		                     a.created_at ASC
		            LIMIT 1) AS acc_id
		    FROM unnest($3::text[]) AS p(pid)
		)
		SELECT DISTINCT ON (v.product_id, v.sku)
		       v.product_id::text, v.id::text,
		       COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''),
		       COALESCE(m.external_variant_id, ''), COALESCE(m.external_sku, ''), v.sku
		FROM product_variants v
		JOIN prod_acc pa ON pa.pid = v.product_id::text
		JOIN channel_product_mappings m
		  ON m.variant_id = v.id AND m.merchant_id = v.merchant_id AND m.channel_account_id = pa.acc_id
		WHERE v.merchant_id = $1 AND v.status <> 'ARCHIVED'
		ORDER BY v.product_id, v.sku, m.updated_at DESC`, sellerID, channelCode, productIDs, destAccountID)
	if err != nil {
		return nil, fmt.Errorf("query variant sku diffs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var pid string
		var r variantSKUPlanRow
		if err := rows.Scan(&pid, &r.VariantID, &r.VariantName, &r.ModelID, &r.CurrentSKU, &r.TargetSKU); err != nil {
			return nil, fmt.Errorf("scan variant sku diff: %w", err)
		}
		r.Changed = r.CurrentSKU != r.TargetSKU
		d := out[pid]
		d.Total++
		if r.Changed {
			d.Differing++
			if len(d.Samples) < 2 {
				cur := r.CurrentSKU
				if cur == "" {
					cur = "(kosong)"
				}
				d.Samples = append(d.Samples, cur+" → "+r.TargetSKU)
			}
		}
		d.Rows = append(d.Rows, r)
		out[pid] = d
	}
	return out, rows.Err()
}

// validateRouteAccounts checks, before a product sync is previewed or queued,
// that the chosen store has exactly one usable account for each channel the
// route reads from or writes to (or that the explicit account is valid).
func (s *SyncHubStore) validateRouteAccounts(ctx context.Context, in synchub.StartProductSyncInput, route synchub.RouteSpec) error {
	storeID := strings.TrimSpace(in.StoreID)
	check := func(channel, accountID, role string) error {
		accountID = strings.TrimSpace(accountID)
		// When an explicit accountID is supplied (including cross-store transfers),
		// validate that account across the merchant without locking it to storeID.
		filterStore := storeID
		if accountID != "" {
			filterStore = ""
		}
		rows, err := s.pool.Query(ctx, `
			SELECT ca.id::text, ca.store_name
			FROM channel_accounts ca
			JOIN sales_channels sc ON sc.id = ca.sales_channel_id
			WHERE ca.merchant_id = $1 AND sc.code = $2 AND ca.connection_status = 'CONNECTED'
			  AND ($3 = '' OR ca.seller_store_id::text = $3)
			  AND ($4 = '' OR ca.id::text = $4)`, in.SellerID, channel, filterStore, accountID)
		if err != nil {
			return err
		}
		names, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
			var id, name string
			err := r.Scan(&id, &name)
			return name, err
		})
		if err != nil {
			return err
		}
		switch {
		case len(names) == 0 && accountID != "":
			return fmt.Errorf("%w: akun %s %s tidak ditemukan, tidak terhubung, atau bukan milik store yang dipilih", synchub.ErrChannelNotConnected, role, channel)
		case len(names) == 0 && storeID != "":
			return fmt.Errorf("%w: store yang dipilih belum punya akun %s yang terhubung. Hubungkan atau pindahkan akun %s ke store ini di menu Integrations", synchub.ErrChannelNotConnected, channel, channel)
		case len(names) > 1 && storeID != "" && accountID == "":
			return fmt.Errorf("%w: store ini punya %d akun %s (%s); pilih akun %s yang dipakai", synchub.ErrInvalidScope, len(names), channel, strings.Join(names, ", "), role)
		}
		return nil
	}
	if err := sameAccountRouteError(ctx, s.pool, in, route); err != nil {
		return err
	}
	if route.InboundChannel != "" && (storeID != "" || in.SourceAccountID != "") {
		if err := check(route.InboundChannel, in.SourceAccountID, "sumber"); err != nil {
			return err
		}
	}
	if storeID != "" || in.DestAccountID != "" {
		for _, ch := range route.OutboundChannels {
			acc := ""
			if len(route.OutboundChannels) == 1 {
				acc = in.DestAccountID
			}
			if err := check(ch, acc, "tujuan"); err != nil {
				return err
			}
		}
	}
	return nil
}
