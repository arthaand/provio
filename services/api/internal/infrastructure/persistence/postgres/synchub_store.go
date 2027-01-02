package postgres

import (
	"context"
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
