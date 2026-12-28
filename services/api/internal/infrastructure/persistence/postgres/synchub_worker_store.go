package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/application/synchub"
	"sentrix/api/internal/commerce"
)

func (s *SyncHubStore) ListConnectedChannelAccountIDs(ctx context.Context, sellerID, channelCode string, scope synchub.AccountScope) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ca.id::text
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE ca.merchant_id = $1 AND sc.code = $2 AND ca.connection_status = 'CONNECTED'
		  AND ($3 = '' OR ca.seller_store_id::text = $3)
		  AND ($4 = '' OR ca.id::text = $4)
		ORDER BY ca.created_at ASC`, sellerID, strings.ToUpper(strings.TrimSpace(channelCode)),
		strings.TrimSpace(scope.StoreID), strings.TrimSpace(scope.AccountID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (s *SyncHubStore) LoadOutboundProductPayload(
	ctx context.Context,
	sellerID, productID, destChannelCode string,
	scope synchub.AccountScope,
	selectedFields []string,
) (synchub.OutboundProductPayload, string, error) {
	var payload synchub.OutboundProductPayload
	payload.SelectedFields = selectedFields

	// A merchant may connect several shops of one channel (one per SENTRIX store). Push to
	// the shop that already lists this product; only an unlisted product falls back to the
	// oldest connected shop. Without this, a product of a second shop would be published
	// as a new listing in the first one.
	var accID string
	if err := s.pool.QueryRow(ctx, `
		SELECT ca.id::text
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE ca.merchant_id = $1 AND sc.code = $2 AND ca.connection_status = 'CONNECTED'
		  AND ($4 = '' OR ca.seller_store_id::text = $4)
		  AND ($5 = '' OR ca.id::text = $5)
		ORDER BY EXISTS (
		             SELECT 1 FROM channel_products cp
		             WHERE cp.channel_account_id = ca.id AND cp.merchant_id = ca.merchant_id
		               AND cp.master_product_id::text = $3
		         ) DESC,
		         ca.created_at ASC
		LIMIT 1`, sellerID, strings.ToUpper(strings.TrimSpace(destChannelCode)), productID,
		strings.TrimSpace(scope.StoreID), strings.TrimSpace(scope.AccountID)).Scan(&accID); err != nil {
		if scope.StoreID != "" {
			return payload, "", fmt.Errorf("%w: store yang dipilih belum punya akun %s yang terhubung", synchub.ErrChannelNotConnected, destChannelCode)
		}
		return payload, "", fmt.Errorf("%w: hubungkan akun %s pada menu Integrations terlebih dahulu", synchub.ErrChannelNotConnected, destChannelCode)
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT id::text, internal_sku, name, COALESCE(description, ''), COALESCE(brand, ''),
		       COALESCE(category, 'General'), COALESCE(subcategory, ''),
		       COALESCE(category_id::text, ''), COALESCE(subcategory_id::text, ''),
		       status, COALESCE(image_url, '')
		FROM products
		WHERE id = $1 AND merchant_id = $2`, productID, sellerID,
	).Scan(
		&payload.ProductID, &payload.MasterSKU, &payload.Name, &payload.Description,
		&payload.Brand, &payload.Category, &payload.Subcategory,
		&payload.CategoryID, &payload.SubcategoryID,
		&payload.Status, &payload.ImageURL,
	); err != nil {
		return payload, "", err
	}

	if imgRows, imgErr := s.pool.Query(ctx, `
		SELECT image_url FROM product_images
		WHERE merchant_id = $1 AND product_id = $2::uuid
		ORDER BY is_primary DESC, sort_order ASC`, sellerID, productID); imgErr == nil {
		for imgRows.Next() {
			var u string
			if imgRows.Scan(&u) == nil && strings.TrimSpace(u) != "" {
				payload.Images = append(payload.Images, strings.TrimSpace(u))
			}
		}
		imgRows.Close()
	}
	if payload.ImageURL == "" && len(payload.Images) > 0 {
		payload.ImageURL = payload.Images[0]
	}

	_ = s.pool.QueryRow(ctx, `
		SELECT external_product_id FROM channel_products
		WHERE merchant_id = $1 AND channel_account_id = $2 AND master_product_id = $3
		LIMIT 1`, sellerID, accID, productID).Scan(&payload.ExternalProductID)

	payload.SourceChannelAccountID = strings.TrimSpace(scope.SourceAccountID)
	if payload.SourceChannelAccountID != "" {
		_ = s.pool.QueryRow(ctx, `
			SELECT external_product_id FROM channel_products
			WHERE merchant_id = $1 AND channel_account_id::text = $2 AND master_product_id = $3
			LIMIT 1`, sellerID, payload.SourceChannelAccountID, productID).Scan(&payload.SourceExternalProductID)
	}

	vRows, err := s.pool.Query(ctx, `
		SELECT pv.id::text, pv.sku, COALESCE(pv.variant_name, pv.attributes->>'variation', 'Default'),
		       GREATEST(
		           pv.selling_price,
		           CASE WHEN (pv.attributes->>'selling_price') ~ '^[0-9]+(\.[0-9]+)?$'
		                THEN (pv.attributes->>'selling_price')::numeric(15,2)
		                ELSE 0 END,
		           COALESCE((
		               SELECT MAX(cpv.selling_price)
		               FROM channel_product_variants cpv
		               WHERE cpv.merchant_id = pv.merchant_id AND cpv.master_variant_id = pv.id
		                 AND ($4 = '' OR cpv.channel_account_id::text = $4)
		           ), 0)
		       )::float8,
		       COALESCE(pv.weight_grams, 200),
		       COALESCE(NULLIF(pv.image_url, ''), ''),
		       COALESCE((
		           SELECT SUM(GREATEST(0, ib.on_hand - ib.quarantined - ib.reserved - ib.safety_stock))
		           FROM inventory_balances ib
		           WHERE ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id AND ib.seller_store_id IS NULL
		       ), 0),
		       COALESCE(m.external_variant_id, ''),
		       COALESCE(m.external_sku, pv.sku),
		       COALESCE(m.external_product_id, '')
		FROM product_variants pv
		LEFT JOIN channel_sku_mappings m
		  ON m.master_variant_id = pv.id AND m.channel_account_id = $3 AND m.merchant_id = pv.merchant_id
		WHERE pv.product_id = $1 AND pv.merchant_id = $2 AND pv.status <> 'ARCHIVED'
		ORDER BY pv.sku ASC`,
		productID, sellerID, accID, payload.SourceChannelAccountID)
	if err != nil {
		return payload, "", err
	}
	defer vRows.Close()

	for vRows.Next() {
		var v synchub.OutboundVariantPayload
		var extProdFromMap string
		if err := vRows.Scan(
			&v.VariantID, &v.MasterSKU, &v.VariantName, &v.SellingPrice,
			&v.WeightGrams, &v.ImageURL, &v.AvailableStock,
			&v.ExternalVariantID, &v.ExternalSKU, &extProdFromMap,
		); err != nil {
			return payload, "", err
		}
		if payload.ExternalProductID == "" && extProdFromMap != "" && !strings.HasPrefix(extProdFromMap, "MANUAL-") {
			payload.ExternalProductID = extProdFromMap
		}
		if payload.SellingPrice <= 0 && v.SellingPrice > 0 {
			payload.SellingPrice = v.SellingPrice
		}
		if payload.WeightGrams <= 0 && v.WeightGrams > 0 {
			payload.WeightGrams = v.WeightGrams
		}
		payload.Variants = append(payload.Variants, v)
	}
	if payload.SellingPrice <= 0 && payload.SourceChannelAccountID != "" {
		_ = s.pool.QueryRow(ctx, `
			SELECT selling_price::float8 FROM channel_products
			WHERE merchant_id = $1 AND channel_account_id::text = $2 AND master_product_id = $3
			LIMIT 1`, sellerID, payload.SourceChannelAccountID, productID).Scan(&payload.SellingPrice)
	}
	return payload, accID, nil
}

func (s *SyncHubStore) ApplyInboundToSentrixMaster(
	ctx context.Context,
	sellerID, sourceChannel, productID string,
	scope synchub.AccountScope,
	_ []string,
	conflictRule string,
) (map[string]any, map[string]any, bool, error) {
	beforeSnap := map[string]any{}
	afterSnap := map[string]any{}
	conflictCreated := false

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var mName, mDesc, mSKU string
		var mPrice float64
		if err := tx.QueryRow(ctx, `
			SELECT p.name, COALESCE(p.description, ''), p.internal_sku,
			       COALESCE((SELECT MAX(pv.selling_price) FROM product_variants pv WHERE pv.product_id = p.id AND pv.merchant_id = p.merchant_id), 0)::float8
			FROM products p
			WHERE p.id = $1 AND p.merchant_id = $2
			FOR UPDATE`, productID, sellerID).Scan(&mName, &mDesc, &mSKU, &mPrice); err != nil {
			return err
		}
		beforeSnap["name"] = mName
		beforeSnap["master_sku"] = mSKU
		beforeSnap["selling_price"] = mPrice

		var chName, chDesc, extSKU string
		var chPrice float64
		err := tx.QueryRow(ctx, `
			SELECT name, COALESCE(description, ''), COALESCE(external_parent_sku, ''), selling_price::float8
			FROM channel_products
			WHERE merchant_id = $1 AND channel_code = $2 AND master_product_id = $3
			  AND ($4 = '' OR channel_account_id IN (
			        SELECT id FROM channel_accounts WHERE merchant_id = $1 AND seller_store_id::text = $4))
			  AND ($5 = '' OR channel_account_id::text = $5)
			ORDER BY updated_at DESC
			LIMIT 1`, sellerID, sourceChannel, productID,
			strings.TrimSpace(scope.StoreID), strings.TrimSpace(scope.AccountID)).Scan(&chName, &chDesc, &extSKU, &chPrice)
		if errors.Is(err, pgx.ErrNoRows) {
			afterSnap = beforeSnap
			return nil
		}
		if err != nil {
			return err
		}

		// Detect price / title differences and apply Conflict Resolution Policy (never touching inventory!)
		if chPrice > 0 && mPrice > 0 && chPrice != mPrice {
			switch conflictRule {
			case "USE_SOURCE":
				_, _ = tx.Exec(ctx, `UPDATE product_variants SET selling_price = $3, updated_at = now() WHERE product_id = $1 AND merchant_id = $2`,
					productID, sellerID, chPrice)
				mPrice = chPrice
			case "MANUAL_REVIEW":
				svJSON, _ := json.Marshal(mPrice)
				srcJSON, _ := json.Marshal(chPrice)
				_, _ = tx.Exec(ctx, `
					INSERT INTO sync_conflicts
					    (id, merchant_id, channel_code, product_id, internal_sku, external_sku, product_name,
					     conflict_type, field_name, sentrix_value, source_value, status)
					VALUES (uuid_generate_v7(), $1, $2, $3, $4, $5, $6,
					        'PRICE_MISMATCH', 'selling_price', $7, $8, 'OPEN')`,
					sellerID, sourceChannel, productID, mSKU, extSKU, mName, svJSON, srcJSON)
				conflictCreated = true
			}
		}

		if strings.TrimSpace(chName) != "" && chName != mName && conflictRule == "USE_SOURCE" {
			_, _ = tx.Exec(ctx, `UPDATE products SET name = $3, description = COALESCE(NULLIF($4, ''), description), updated_at = now() WHERE id = $1 AND merchant_id = $2`,
				productID, sellerID, chName, chDesc)
			mName = chName
		}

		afterSnap["name"] = mName
		afterSnap["master_sku"] = mSKU
		afterSnap["selling_price"] = mPrice
		return nil
	})
	return beforeSnap, afterSnap, conflictCreated, err
}

func (s *SyncHubStore) RecordOutboundProductSuccess(
	ctx context.Context,
	sellerID, channelAccountID, channelCode string,
	payload synchub.OutboundProductPayload,
	res synchub.OutboundProductResult,
) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var chProdID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO channel_products
			    (id, merchant_id, channel_account_id, channel_code, master_product_id, external_product_id,
			     external_parent_sku, name, description, category, brand, image_url, status, selling_price, last_pushed_at)
			VALUES (uuid_generate_v7(), $1, $2, $3, $4, $5,
			        $6, $7, $8, $9, $10, $11, $12, $13, now())
			ON CONFLICT (channel_account_id, external_product_id) DO UPDATE SET
			    master_product_id   = EXCLUDED.master_product_id,
			    name                = EXCLUDED.name,
			    selling_price       = EXCLUDED.selling_price,
			    external_parent_sku = CASE WHEN $14 <> '' THEN $14 ELSE channel_products.external_parent_sku END,
			    last_pushed_at      = now(),
			    updated_at          = now()
			RETURNING id::text`,
			sellerID, channelAccountID, channelCode, payload.ProductID, res.ExternalProductID,
			payload.MasterSKU, payload.Name, payload.Description, payload.Category, payload.Brand,
			payload.ImageURL, payload.Status, payload.SellingPrice, res.ParentSKU,
		).Scan(&chProdID); err != nil {
			return err
		}

		for _, v := range payload.Variants {
			extVarID := res.VariantIDs[v.VariantID]
			extSKU := res.ExternalSKUs[v.VariantID]
			if extSKU == "" {
				extSKU = v.MasterSKU
			}
			// For Shopee the adapter only echoes the SKU it was given, so the existing
			// mapping keeps the SKU last read from Shopee unless this push changed it and
			// read it back. Other channels report the SKU they stored.
			skuConfirmed := !strings.EqualFold(channelCode, "SHOPEE")
			if pushed, ok := res.PushedVariantSKUs[v.VariantID]; ok {
				extSKU = pushed
				skuConfirmed = true
			}

			_, _ = tx.Exec(ctx, `
				INSERT INTO channel_product_variants
				    (id, merchant_id, channel_product_id, channel_account_id, master_variant_id,
				     external_product_id, external_variant_id, external_sku, variant_name,
				     selling_price, channel_reported_qty, last_synced_qty, status)
				VALUES (uuid_generate_v7(), $1, $2, $3, $4,
				        $5, $6, $7, $8,
				        $9, $10, $10, 'ACTIVE')
				ON CONFLICT (channel_account_id, external_product_id, external_variant_id) DO UPDATE SET
				    master_variant_id    = EXCLUDED.master_variant_id,
				    external_sku         = CASE WHEN $11 THEN EXCLUDED.external_sku ELSE channel_product_variants.external_sku END,
				    selling_price        = EXCLUDED.selling_price,
				    channel_reported_qty = EXCLUDED.channel_reported_qty,
				    last_synced_qty      = EXCLUDED.last_synced_qty,
				    updated_at           = now()`,
				sellerID, chProdID, channelAccountID, v.VariantID,
				res.ExternalProductID, extVarID, extSKU, v.VariantName,
				v.SellingPrice, v.AvailableStock, skuConfirmed,
			)

			_, _ = tx.Exec(ctx, `
				INSERT INTO channel_sku_mappings
				    (id, merchant_id, master_product_id, master_variant_id, master_sku,
				     channel_account_id, channel_code, external_product_id, external_variant_id, external_sku,
				     mapping_method, validation_status, sync_enabled, verified_at)
				VALUES (uuid_generate_v7(), $1, $2, $3, $4,
				        $5, $6, $7, $8, $9,
				        'PUBLISHED', 'VALIDATED', true, now())
				ON CONFLICT (channel_account_id, master_variant_id) DO UPDATE SET
				    external_product_id = EXCLUDED.external_product_id,
				    external_variant_id = EXCLUDED.external_variant_id,
				    external_sku        = EXCLUDED.external_sku,
				    validation_status   = 'VALIDATED',
				    updated_at          = now()`,
				sellerID, payload.ProductID, v.VariantID, v.MasterSKU,
				channelAccountID, channelCode, res.ExternalProductID, extVarID, extSKU,
			)

			var mapID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO channel_product_mappings
				    (id, merchant_id, channel_account_id, variant_id, internal_sku,
				     external_product_id, external_variant_id, external_sku, listing_title, sync_enabled, mapping_status)
				VALUES (uuid_generate_v7(), $1, $2, $3, $4,
				        $5, $6, $7, $8, true, 'ACTIVE')
				ON CONFLICT (channel_account_id, external_product_id, external_variant_id) DO UPDATE SET
				    variant_id     = EXCLUDED.variant_id,
				    internal_sku   = EXCLUDED.internal_sku,
				    external_sku   = CASE WHEN $9 THEN EXCLUDED.external_sku ELSE channel_product_mappings.external_sku END,
				    listing_title  = EXCLUDED.listing_title,
				    mapping_status = 'ACTIVE',
				    updated_at     = now()
				RETURNING id::text`,
				sellerID, channelAccountID, v.VariantID, v.MasterSKU,
				res.ExternalProductID, extVarID, extSKU, truncateStr(payload.Name, 290), skuConfirmed,
			).Scan(&mapID); err == nil {
				_, _ = tx.Exec(ctx, `
					INSERT INTO channel_inventory_snapshots
					    (id, merchant_id, mapping_id, channel_reported_qty, sentrix_pushed_qty, sync_status, captured_at)
					VALUES (uuid_generate_v7(), $1, $2, $3, $3, 'SYNCED', now())
					ON CONFLICT (mapping_id) DO UPDATE SET
					    channel_reported_qty = EXCLUDED.channel_reported_qty,
					    sentrix_pushed_qty   = EXCLUDED.sentrix_pushed_qty,
					    sync_status          = 'SYNCED',
					    captured_at          = now()`,
					sellerID, mapID, max(0, v.AvailableStock))
			}
		}
		return nil
	})
}

func (s *SyncHubStore) LoadInventoryPushTargets(
	ctx context.Context,
	sellerID, variantID, warehouseCode, channelCode string,
	scope synchub.AccountScope,
) ([]synchub.InventoryPushTarget, error) {
	channelCode = strings.ToUpper(strings.TrimSpace(channelCode))
	var internalSKU, parentSKU, category, resolvedWhID, resolvedWhCode string
	var phys, resv, safe int
	if err := s.pool.QueryRow(ctx, `
		SELECT pv.sku,
		       COALESCE(p.internal_sku, ''),
		       COALESCE(p.category, ''),
		       COALESCE(MAX(w.id::text), ''),
		       COALESCE(MAX(w.code), ''),
		       COALESCE(SUM(GREATEST(0, ib.on_hand - ib.quarantined)), 0),
		       COALESCE(SUM(ib.reserved), 0),
		       COALESCE(MAX(GREATEST(ib.safety_stock, pv.safety_stock)), 0)
		FROM product_variants pv
		LEFT JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		LEFT JOIN inventory_balances ib ON ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id AND ib.seller_store_id IS NULL
		LEFT JOIN warehouses w ON w.id = ib.warehouse_id AND w.merchant_id = pv.merchant_id
		WHERE pv.id = $1 AND pv.merchant_id = $2
		  AND ($3 = '' OR $3 = 'DEFAULT' OR w.code = $3)
		GROUP BY pv.sku, p.internal_sku, p.category`, variantID, sellerID, warehouseCode,
	).Scan(&internalSKU, &parentSKU, &category, &resolvedWhID, &resolvedWhCode, &phys, &resv, &safe); err != nil {
		return nil, err
	}
	avail := synchub.ComputeAvailableStock(phys, resv, safe)
	activeRules := loadActiveChannelRules(ctx, s.pool, sellerID)

	// One listing per account: DISTINCT ON keeps a single mapping per channel
	// account so a variant listed in two shops of the same channel (or in two
	// stores) receives the stock in both.
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (m.channel_account_id)
		       m.channel_account_id::text, COALESCE(ca.seller_store_id::text, ''),
		       m.external_product_id, m.external_variant_id, m.external_sku,
		       cis.channel_reported_qty
		FROM channel_sku_mappings m
		JOIN channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
		LEFT JOIN channel_product_mappings cpm
		       ON cpm.merchant_id = m.merchant_id
		      AND cpm.channel_account_id = m.channel_account_id
		      AND cpm.external_product_id = m.external_product_id
		      AND cpm.external_variant_id = m.external_variant_id
		LEFT JOIN channel_inventory_snapshots cis
		       ON cis.mapping_id = cpm.id AND cis.merchant_id = m.merchant_id
		WHERE m.merchant_id = $1
		  AND m.master_variant_id = $2
		  AND m.channel_code = $3
		  AND m.sync_enabled = true
		  AND ca.connection_status = 'CONNECTED'
		  AND ($4 = '' OR ca.seller_store_id::text = $4)
		  AND ($5 = '' OR ca.id::text = $5)
		ORDER BY m.channel_account_id`, sellerID, variantID, channelCode,
		strings.TrimSpace(scope.StoreID), strings.TrimSpace(scope.AccountID))
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (synchub.InventoryPushTarget, error) {
		var accStoreID string
		t := synchub.InventoryPushTarget{ChannelCode: channelCode, InternalSKU: internalSKU, AvailableQty: avail}
		err := r.Scan(&t.ChannelAccountID, &accStoreID, &t.ExternalProductID, &t.ExternalVariantID, &t.ExternalSKU, &t.PreviousSyncedQty)
		if err == nil && len(activeRules) > 0 {
			whCode := resolvedWhCode
			if whCode == "" {
				whCode = warehouseCode
			}
			allocQty, _, _ := commerce.EvaluateChannelAllocation(avail, commerce.AllocationEvalContext{
				SellerStoreID: accStoreID,
				ChannelCode:   channelCode,
				VariantSKU:    internalSKU,
				ParentSKU:     parentSKU,
				Category:      category,
				WarehouseID:   resolvedWhID,
				WarehouseCode: whCode,
			}, activeRules)
			t.AvailableQty = allocQty
		}
		return t, err
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("SKU %s belum terpetakan ke akun %s yang aktif", internalSKU, channelCode)
	}
	return out, nil
}

// validateInventoryStore checks that an inventory sync (store-scoped or seller-wide)
// belongs to a seller with at least one active Store and connected channel account.
func (s *SyncHubStore) validateInventoryStore(ctx context.Context, in synchub.StartInventorySyncInput, route synchub.RouteSpec) error {
	storeID := strings.TrimSpace(in.StoreID)
	var hasStore bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM seller_stores
			WHERE seller_id = $1 AND status = 'ACTIVE'
			  AND ($2 = '' OR id::text = $2 OR store_code = $2)
		)`, in.SellerID, storeID).Scan(&hasStore); err != nil {
		return err
	}
	if !hasStore {
		return fmt.Errorf("%w: belum ada Store aktif untuk Seller ini. Buat Store dan hubungkan akun marketplace terlebih dahulu",
			synchub.ErrChannelNotConnected)
	}
	var missing []string
	for _, ch := range append(route.OutboundChannels, route.InboundChannel) {
		if ch == "" {
			continue
		}
		ids, err := s.ListConnectedChannelAccountIDs(ctx, in.SellerID, ch, synchub.AccountScope{StoreID: storeID})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			missing = append(missing, ch)
		}
	}
	// SENTRIX_TO_ALL_CHANNELS only needs one of its channels connected.
	if len(route.OutboundChannels) > 1 && route.InboundChannel == "" && len(missing) < len(route.OutboundChannels) {
		return nil
	}
	if len(missing) > 0 {
		if storeID != "" {
			return fmt.Errorf("%w: store yang dipilih belum punya akun %s yang terhubung. Hubungkan atau pindahkan akun ke store ini di menu Integrations",
				synchub.ErrChannelNotConnected, strings.Join(missing, " / "))
		}
		return fmt.Errorf("%w: belum ada akun %s yang terhubung. Hubungkan toko di menu Integrations terlebih dahulu",
			synchub.ErrChannelNotConnected, strings.Join(missing, " / "))
	}
	return nil
}

func (s *SyncHubStore) RecordInventoryPushSuccess(
	ctx context.Context,
	sellerID, channelAccountID, variantID, internalSKU, warehouseCode string,
	pushedQty int,
) error {
	_, _ = s.pool.Exec(ctx, `
		UPDATE channel_inventory_snapshots cis
		SET channel_reported_qty = $4,
		    sentrix_pushed_qty   = $4,
		    sync_status          = 'SYNCED',
		    version              = cis.version + 1,
		    captured_at          = now()
		FROM channel_product_mappings cpm
		WHERE cis.mapping_id = cpm.id
		  AND cpm.merchant_id = $1
		  AND cpm.channel_account_id = $2
		  AND cpm.variant_id = $3`,
		sellerID, channelAccountID, variantID, pushedQty)

	_, _ = s.pool.Exec(ctx, `
		UPDATE channel_product_variants
		SET channel_reported_qty = $4,
		    last_synced_qty      = $4,
		    updated_at           = now()
		WHERE merchant_id = $1 AND channel_account_id = $2 AND master_variant_id = $3`,
		sellerID, channelAccountID, variantID, pushedQty)
	_ = internalSKU
	_ = warehouseCode
	return nil
}

