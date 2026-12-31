package postgres

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/domain/settlement"
	"PROVIO/api/internal/domain/skuformat"
)

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func ensureSellerDefaultWarehouse(ctx context.Context, tx pgx.Tx, sellerID, sellerStoreID string) (whID, whCode string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT id::text, code
		FROM warehouses
		WHERE merchant_id = $1 AND status = 'ACTIVE'
		ORDER BY created_at ASC
		LIMIT 1`, sellerID).Scan(&whID, &whCode)
	if errors.Is(err, pgx.ErrNoRows) {
		whID, err = newUUID()
		if err != nil {
			return "", "", err
		}
		whCode = "WH-UTAMA"
		if _, err := tx.Exec(ctx, `
			INSERT INTO warehouses (id, merchant_id, code, name, status)
			VALUES ($1, $2, $3, 'Gudang Utama (Central)', 'ACTIVE')
			ON CONFLICT (merchant_id, code) DO UPDATE SET status = 'ACTIVE'
			RETURNING id::text`, whID, sellerID, whCode); err != nil {
			return "", "", fmt.Errorf("create default warehouse: %w", err)
		}
	} else if err != nil {
		return "", "", fmt.Errorf("query default warehouse: %w", err)
	}

	if sellerStoreID != "" {
		swID, err := newUUID()
		if err != nil {
			return "", "", err
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO store_warehouses (id, seller_id, store_id, warehouse_id, priority_rank, can_fulfill, status)
			VALUES ($1, $2, $3, $4, 1, true, 'ACTIVE')
			ON CONFLICT (store_id, warehouse_id) DO NOTHING`,
			swID, sellerID, sellerStoreID, whID)
		_, _ = tx.Exec(ctx, `
			UPDATE seller_stores
			SET default_warehouse_id = COALESCE(default_warehouse_id, $3::uuid), updated_at = now()
			WHERE id = $1 AND seller_id = $2`,
			sellerStoreID, sellerID, whID)
	}
	return whID, whCode, nil
}

func (s *ChannelIntegrationStore) UpsertSyncedCatalog(
	ctx context.Context,
	sellerID, sellerStoreID, channelAccountID, integrationStoreID string,
	items []channelintegration.SyncedProductInput,
) (productsCount, variantsCount int, err error) {
	if len(items) == 0 {
		return 0, 0, nil
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		whID, whCode, err := ensureSellerDefaultWarehouse(ctx, tx, sellerID, sellerStoreID)
		if err != nil {
			return err
		}

		var invChannelID string
		if integrationStoreID != "" {
			_ = tx.QueryRow(ctx, `
				SELECT id::text FROM inventory_channels
				WHERE merchant_id = $1 AND integration_store_id = $2
				LIMIT 1`, sellerID, integrationStoreID).Scan(&invChannelID)
		}

		categoryItems := loadCategoryItems(ctx, tx)

		for _, item := range items {
			extProdID := strconv.FormatInt(item.ItemID, 10)
			name := strings.TrimSpace(item.ItemName)
			cat := strings.TrimSpace(item.Category)
			if cat == "" {
				cat = "General"
			}

			classified := skuformat.ClassifyProduct(name, cat, "", "", "", categoryItems)
			if classified.CategoryName != "" {
				cat = classified.CategoryName
			}
			catCode := classified.EffectiveCode()

			// Reuse existing Loopa-formatted SKU Induk if this Shopee listing was already mapped
			var existingMappedProdSKU string
			_ = tx.QueryRow(ctx, `
				SELECT p.internal_sku
				FROM channel_product_mappings cpm
				JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
				JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
				WHERE cpm.merchant_id = $1 AND cpm.channel_account_id = $2 AND cpm.external_product_id = $3
				LIMIT 1`, sellerID, channelAccountID, extProdID).Scan(&existingMappedProdSKU)

			rawParent := existingMappedProdSKU
			if !skuformat.IsValidParentSKU(rawParent) {
				rawParent = item.InternalSKU
			}
			prodSKU := skuformat.BuildParentSKUForCategoryCode(
				rawParent,
				catCode,
				cat,
				name,
				"SHOPEE:"+extProdID,
				func(cand string) bool {
					var ownerExtProd string
					_ = tx.QueryRow(ctx, `
						SELECT COALESCE(cpm.external_product_id, 'OTHER')
						FROM products p
						LEFT JOIN product_variants pv ON pv.product_id = p.id AND pv.merchant_id = p.merchant_id
						LEFT JOIN channel_product_mappings cpm
						       ON cpm.variant_id = pv.id AND cpm.merchant_id = p.merchant_id AND cpm.channel_account_id = $3
						WHERE p.merchant_id = $1 AND p.internal_sku = $2
						LIMIT 1`, sellerID, cand, channelAccountID).Scan(&ownerExtProd)
					return ownerExtProd != "" && ownerExtProd != extProdID
				},
			)

			if name == "" {
				name = prodSKU
			}

			newProdID, err := newUUID()
			if err != nil {
				return err
			}
			var productID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO products
				    (id, merchant_id, internal_sku, name, description, image_url, brand, category, subcategory,
				     category_id, subcategory_id, category_code, uom, product_type, tracking_type, status)
				VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8, NULLIF($9, ''), NULLIF($10, '')::uuid, NULLIF($11, '')::uuid, NULLIF($12, ''), 'PCS', 'STOCKABLE', 'NONE', 'ACTIVE')
				ON CONFLICT (merchant_id, internal_sku) DO UPDATE SET
				    name           = EXCLUDED.name,
				    description    = COALESCE(EXCLUDED.description, products.description),
				    image_url      = COALESCE(EXCLUDED.image_url, products.image_url),
				    brand          = COALESCE(EXCLUDED.brand, products.brand),
				    category       = COALESCE(EXCLUDED.category, products.category),
				    subcategory    = COALESCE(EXCLUDED.subcategory, products.subcategory),
				    category_id    = COALESCE(EXCLUDED.category_id, products.category_id),
				    subcategory_id = COALESCE(EXCLUDED.subcategory_id, products.subcategory_id),
				    category_code  = COALESCE(EXCLUDED.category_code, products.category_code),
				    -- A product archived (deleted) in PROVIO stays archived: the channel
				    -- catalog never brings it back.
				    status         = CASE WHEN products.status = 'ARCHIVED' THEN products.status ELSE 'ACTIVE' END,
				    updated_at     = now()
				RETURNING id::text`,
				newProdID, sellerID, prodSKU, truncateStr(name, 290), strings.TrimSpace(item.Description),
				strings.TrimSpace(item.ImageURL), truncateStr(item.BrandName, 140),
				truncateStr(cat, 140), truncateStr(classified.SubcategoryName, 140),
				classified.CategoryID, classified.SubcategoryID, catCode,
			).Scan(&productID); err != nil {
				return fmt.Errorf("upsert product %s: %w", prodSKU, err)
			}
			productsCount++

			if len(item.ImageURLs) > 0 {
				if _, err := tx.Exec(ctx, `DELETE FROM product_images WHERE merchant_id = $1 AND product_id = $2::uuid`, sellerID, productID); err != nil {
					return fmt.Errorf("clear product_images %s: %w", prodSKU, err)
				}
				for imgIdx, imgURL := range item.ImageURLs {
					imgID, _ := newUUID()
					if _, err := tx.Exec(ctx, `
						INSERT INTO product_images (id, merchant_id, product_id, image_url, sort_order, is_primary)
						VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6)
						ON CONFLICT (product_id, sort_order) DO UPDATE SET image_url = EXCLUDED.image_url, is_primary = EXCLUDED.is_primary`,
						imgID, sellerID, productID, imgURL, imgIdx, imgIdx == 0); err != nil {
						return fmt.Errorf("insert product_image %s: %w", prodSKU, err)
					}
				}
			}

			usedVarSKUs := make(map[string]bool)
			hasMultipleVars := len(item.Variants) > 1
			for _, v := range item.Variants {
				extVarID := strconv.FormatInt(v.ModelID, 10)
				variationLabel := strings.TrimSpace(v.VariationName)
				if variationLabel == "" {
					variationLabel = "Default"
				}

				var existingMappedVarSKU string
				_ = tx.QueryRow(ctx, `
					SELECT pv.sku
					FROM channel_product_mappings cpm
					JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
					WHERE cpm.merchant_id = $1 AND cpm.channel_account_id = $2
					  AND cpm.external_product_id = $3 AND cpm.external_variant_id = $4
					LIMIT 1`, sellerID, channelAccountID, extProdID, extVarID).Scan(&existingMappedVarSKU)

				isVarClaimed := func(cand string) bool {
					if usedVarSKUs[strings.ToUpper(cand)] {
						return true
					}
					var mappedExtProd, mappedExtVar string
					_ = tx.QueryRow(ctx, `
						SELECT COALESCE(cpm.external_product_id, 'OTHER'), COALESCE(cpm.external_variant_id, '')
						FROM product_variants pv
						LEFT JOIN channel_product_mappings cpm
						       ON cpm.variant_id = pv.id AND cpm.merchant_id = pv.merchant_id AND cpm.channel_account_id = $3
						WHERE pv.merchant_id = $1 AND pv.sku = $2
						LIMIT 1`, sellerID, cand, channelAccountID).Scan(&mappedExtProd, &mappedExtVar)
					return mappedExtProd != "" && (mappedExtProd != extProdID || mappedExtVar != extVarID)
				}

				var varSKU string
				if skuformat.IsValidVariantSKU(existingMappedVarSKU, prodSKU) && !isVarClaimed(existingMappedVarSKU) {
					varSKU = existingMappedVarSKU
				} else if cand := strings.ToUpper(strings.TrimSpace(v.SKU)); skuformat.IsValidVariantSKU(cand, prodSKU) && !isVarClaimed(cand) {
					varSKU = cand
				} else {
					varSKU = skuformat.BuildVariantSKU(prodSKU, variationLabel, hasMultipleVars, isVarClaimed)
				}
				usedVarSKUs[strings.ToUpper(varSKU)] = true
				attrsJSON, _ := json.Marshal(map[string]string{
					"variation":       variationLabel,
					"selling_price":   strconv.FormatFloat(v.Price, 'f', -1, 64),
					"original_price":  strconv.FormatFloat(v.OrigPrice, 'f', -1, 64),
					"shopee_item_id":  strconv.FormatInt(item.ItemID, 10),
					"shopee_model_id": strconv.FormatInt(v.ModelID, 10),
				})

				var weightPtr *int
				w := v.WeightGrams
				if w <= 0 {
					w = item.WeightGrams
				}
				if w > 0 {
					weightPtr = &w
				}

				newVarID, err := newUUID()
				if err != nil {
					return err
				}
				var variantID string
				if err := tx.QueryRow(ctx, `
					INSERT INTO product_variants
					    (id, merchant_id, product_id, sku, image_url, attributes, unit, weight_grams, status)
					VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, 'PCS', $7, 'ACTIVE')
					ON CONFLICT (merchant_id, sku) DO UPDATE SET
					    image_url    = COALESCE(EXCLUDED.image_url, product_variants.image_url),
					    attributes   = EXCLUDED.attributes,
					    weight_grams = COALESCE(EXCLUDED.weight_grams, product_variants.weight_grams),
					    status       = CASE WHEN product_variants.status = 'ARCHIVED' THEN product_variants.status ELSE 'ACTIVE' END,
					    updated_at   = now()
					RETURNING id::text`,
					newVarID, sellerID, productID, varSKU, strings.TrimSpace(v.ImageURL), attrsJSON, weightPtr,
				).Scan(&variantID); err != nil {
					return fmt.Errorf("upsert variant %s: %w", varSKU, err)
				}
				variantsCount++

				// Upsert channel_product_mappings + channel_inventory_snapshots
				mapID, err := newUUID()
				if err != nil {
					return err
				}
				if err := tx.QueryRow(ctx, `
					INSERT INTO channel_product_mappings
					    (id, merchant_id, channel_account_id, variant_id, internal_sku,
					     external_product_id, external_variant_id, external_sku, listing_title, sync_enabled, mapping_status)
					VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9, true, 'ACTIVE')
					ON CONFLICT (channel_account_id, external_product_id, external_variant_id) DO UPDATE SET
					    variant_id     = EXCLUDED.variant_id,
					    internal_sku   = EXCLUDED.internal_sku,
					    external_sku   = EXCLUDED.external_sku,
					    listing_title  = EXCLUDED.listing_title,
					    mapping_status = 'ACTIVE',
					    updated_at     = now()
					RETURNING id::text`,
					mapID, sellerID, channelAccountID, variantID, varSKU,
					extProdID, extVarID, truncateStr(v.ExternalSKU, 110), truncateStr(name, 290),
				).Scan(&mapID); err != nil {
					return fmt.Errorf("upsert channel_product_mapping: %w", err)
				}

				snapMapID, err := newUUID()
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO channel_inventory_snapshots
					    (id, merchant_id, mapping_id, channel_reported_qty, shopee_warehouse_qty, PROVIO_pushed_qty, sync_status, captured_at)
					VALUES ($1, $2, $3, $4, $5, $4, 'SYNCED', now())
					ON CONFLICT (mapping_id) DO UPDATE SET
					    channel_reported_qty = EXCLUDED.channel_reported_qty,
					    shopee_warehouse_qty = EXCLUDED.shopee_warehouse_qty,
					    sync_status          = 'SYNCED',
					    version              = channel_inventory_snapshots.version + 1,
					    captured_at          = now()`,
					snapMapID, sellerID, mapID, max(0, v.Available), max(0, v.ShopeeWarehouse)); err != nil {
					return fmt.Errorf("upsert channel_inventory_snapshot: %w", err)
				}

				// PROVIO is the stock authority (audit F-01). Shopee stock only
				// opens a balance for a variant PROVIO has never stocked; after
				// that a difference becomes an INVENTORY_MISMATCH conflict for
				// Stock Reconciliation and the balance is never overwritten.
				// Shopee "reserved" units are physically present: they count in
				// on_hand and are not copied into PROVIO reservations.
				targetOnHand := max(0, v.Available) + max(0, v.Reserved)
				targetReserved := 0

				var (
					balID                     string
					curOnHand, curRes, curDam int
					curVer                    int64
				)
				balErr := tx.QueryRow(ctx, `
					SELECT id::text, on_hand, reserved, damaged, version
					FROM inventory_balances
					WHERE merchant_id = $1 AND seller_store_id IS NULL AND warehouse_id = $2 AND variant_id = $3
					FOR UPDATE`,
					sellerID, whID, variantID,
				).Scan(&balID, &curOnHand, &curRes, &curDam, &curVer)

				if errors.Is(balErr, pgx.ErrNoRows) {
					if err := openChannelBalance(ctx, tx, sellerID, whID, variantID, targetOnHand,
						"SHOPEE_SYNC", extProdID+":"+extVarID,
						fmt.Sprintf("shopee-init|%s|%s|1", channelAccountID, variantID),
						"Initial stock import from Shopee Open Platform v2"); err != nil {
						return fmt.Errorf("open shopee balance %s: %w", varSKU, err)
					}
				} else if balErr != nil {
					return fmt.Errorf("query inventory_balance %s: %w", varSKU, balErr)
				} else {
					targetOnHand, targetReserved = curOnHand, curRes
					if err := recordInventoryMismatch(ctx, tx, inventoryMismatch{
						MerchantID: sellerID, ChannelCode: "SHOPEE", ChannelAccountID: channelAccountID,
						ProductID: productID, VariantID: variantID, InternalSKU: varSKU,
						ExternalSKU: v.ExternalSKU, ProductName: truncateStr(name, 250),
						ChannelAvailable: max(0, v.Available),
					}); err != nil {
						return fmt.Errorf("record stock mismatch %s: %w", varSKU, err)
					}
				}

				// Also populate inventory_snapshots & inventory_sync_states for Dashboard KPIs
				snapID, err := newUUID()
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO inventory_snapshots
					    (id, merchant_id, internal_sku, warehouse_code, physical_qty, reserved_qty, safety_stock, source, captured_at)
					VALUES ($1, $2, $3, $4, $5, $6, 0, 'RECONCILIATION', now())
					ON CONFLICT (merchant_id, internal_sku, warehouse_code) DO UPDATE SET
					    physical_qty = EXCLUDED.physical_qty,
					    reserved_qty = EXCLUDED.reserved_qty,
					    version      = inventory_snapshots.version + 1,
					    captured_at  = now(),
					    updated_at   = now()`,
					snapID, sellerID, varSKU, whCode, targetOnHand, targetReserved); err != nil {
					return fmt.Errorf("upsert inventory_snapshot %s: %w", varSKU, err)
				}

				if invChannelID != "" {
					stID, err := newUUID()
					if err != nil {
						return err
					}
					avail := max(0, v.Available)
					_, _ = tx.Exec(ctx, `
						INSERT INTO inventory_sync_states
						    (id, merchant_id, channel_id, internal_sku, warehouse_code,
						     last_requested_qty, last_confirmed_qty, last_external_qty, status, last_synced_at)
						VALUES ($1, $2, $3, $4, $5, $6, $6, $6, 'SYNCED', now())
						ON CONFLICT (channel_id, internal_sku, warehouse_code) DO UPDATE SET
						    last_confirmed_qty = EXCLUDED.last_confirmed_qty,
						    last_external_qty  = EXCLUDED.last_external_qty,
						    status             = 'SYNCED',
						    last_synced_at     = now(),
						    updated_at         = now()`,
						stID, sellerID, invChannelID, varSKU, whCode, avail)
				}
			}
		}
		_ = syncChannelCatalogTables(ctx, tx, sellerID, channelAccountID)
		return nil
	})
	return productsCount, variantsCount, err
}

func (s *ChannelIntegrationStore) UpsertSyncedOrders(
	ctx context.Context,
	sellerID, sellerStoreID, channelAccountID string,
	orders []channelintegration.SyncedOrderInput,
) (ordersCount, escrowsCount int, err error) {
	if len(orders) == 0 {
		return 0, 0, nil
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		whID, _, err := ensureSellerDefaultWarehouse(ctx, tx, sellerID, sellerStoreID)
		if err != nil {
			return err
		}
		var salesChannelID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM sales_channels WHERE code = 'SHOPEE'`).Scan(&salesChannelID); err != nil {
			return fmt.Errorf("lookup SHOPEE sales_channel: %w", err)
		}

		for _, ord := range orders {
			newOrdID, err := newUUID()
			if err != nil {
				return err
			}
			currency := strings.TrimSpace(ord.Currency)
			if currency == "" {
				currency = "IDR"
			}
			rawJSON := ord.RawPayload
			if len(rawJSON) == 0 {
				rawJSON = []byte("{}")
			}
			idemKey := "shopee-order|" + ord.ExternalOrderSN

			var orderID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO orders
				    (id, merchant_id, seller_store_id, sales_channel_id, channel_account_id, warehouse_id,
				     external_order_sn, order_status, external_status, refund_status, currency,
				     buyer_paid_amount, order_date, raw_payload, idempotency_key,
				     shipping_city, shipping_province, customer_masked,
				     ship_by_at, shipped_at, completed_at, cancelled_at, status_updated_at,
				     shipping_carrier, cancel_reason, cancelled_by, days_to_ship,
				     estimated_shipping_fee, actual_shipping_fee, weight_grams, payment_method, buyer_username,
				     external_update_time)
				VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6,
				        $7, $8, $9, $10, $11,
				        $12, $13, $14, $15,
				        NULLIF($16, ''), NULLIF($17, ''), NULLIF($18, ''),
				        $19, $20, $21, $22, $23,
				        NULLIF($24, ''), NULLIF($25, ''), NULLIF($26, ''), NULLIF($27, 0),
				        $28, $29, NULLIF($30, 0), NULLIF($31, ''), NULLIF($32, ''),
				        $23)
				ON CONFLICT (sales_channel_id, external_order_sn) DO UPDATE SET
				    seller_store_id   = COALESCE(EXCLUDED.seller_store_id, orders.seller_store_id),
				    channel_account_id = EXCLUDED.channel_account_id,
				    order_status      = EXCLUDED.order_status,
				    external_status   = EXCLUDED.external_status,
				    refund_status     = EXCLUDED.refund_status,
				    buyer_paid_amount = EXCLUDED.buyer_paid_amount,
				    raw_payload       = EXCLUDED.raw_payload,
				    shipping_city     = COALESCE(EXCLUDED.shipping_city, orders.shipping_city),
				    shipping_province = COALESCE(EXCLUDED.shipping_province, orders.shipping_province),
				    customer_masked   = COALESCE(EXCLUDED.customer_masked, orders.customer_masked),
				    ship_by_at        = COALESCE(EXCLUDED.ship_by_at, orders.ship_by_at),
				    -- First observed shipped/completed/cancelled time is kept.
				    shipped_at        = COALESCE(orders.shipped_at, EXCLUDED.shipped_at),
				    completed_at      = COALESCE(orders.completed_at, EXCLUDED.completed_at),
				    cancelled_at      = COALESCE(orders.cancelled_at, EXCLUDED.cancelled_at),
				    status_updated_at = COALESCE(EXCLUDED.status_updated_at, orders.status_updated_at),
				    external_update_time = COALESCE(EXCLUDED.external_update_time, orders.external_update_time),
				    shipping_carrier  = COALESCE(EXCLUDED.shipping_carrier, orders.shipping_carrier),
				    cancel_reason     = COALESCE(EXCLUDED.cancel_reason, orders.cancel_reason),
				    cancelled_by      = COALESCE(EXCLUDED.cancelled_by, orders.cancelled_by),
				    days_to_ship      = COALESCE(EXCLUDED.days_to_ship, orders.days_to_ship),
				    estimated_shipping_fee = COALESCE(EXCLUDED.estimated_shipping_fee, orders.estimated_shipping_fee),
				    actual_shipping_fee    = COALESCE(EXCLUDED.actual_shipping_fee, orders.actual_shipping_fee),
				    weight_grams      = COALESCE(EXCLUDED.weight_grams, orders.weight_grams),
				    payment_method    = COALESCE(EXCLUDED.payment_method, orders.payment_method),
				    buyer_username    = COALESCE(EXCLUDED.buyer_username, orders.buyer_username),
				    updated_at        = now()
				-- Event order guard (F-07): a snapshot older than the stored order
				-- (Shopee update_time) never overwrites it.
				-- Tenant guard (C2): never rewrite another merchant's order.
				WHERE orders.merchant_id = EXCLUDED.merchant_id
				  AND (EXCLUDED.status_updated_at IS NULL OR orders.status_updated_at IS NULL
				       OR EXCLUDED.status_updated_at >= orders.status_updated_at)
				RETURNING id::text`,
				newOrdID, sellerID, sellerStoreID, salesChannelID, channelAccountID, whID,
				ord.ExternalOrderSN, ord.CanonicalStatus, ord.ExternalStatus,
				refundStatusFor(ord.RefundAmount), currency,
				maxFloat(0, ord.BuyerPaidAmount), ord.OrderDate, rawJSON, idemKey,
				truncateStr(ord.ShippingCity, 110), truncateStr(ord.ShippingProvince, 110), truncateStr(ord.BuyerMasked, 140),
				ord.ShipByAt, ord.ShippedAt, ord.CompletedAt, ord.CancelledAt, ord.StatusUpdatedAt,
				truncateStr(ord.ShippingCarrier, 115), truncateStr(ord.CancelReason, 295), truncateStr(ord.CancelledBy, 38), ord.DaysToShip,
				ord.EstimatedShippingFee, ord.ActualShippingFee, ord.WeightGrams, truncateStr(ord.PaymentMethod, 78), truncateStr(ord.BuyerUsername, 138),
			).Scan(&orderID); errors.Is(err, pgx.ErrNoRows) {
				// Either a stale snapshot (the stored order is newer) or the key
				// belongs to another merchant; both are skipped.
				warnIfOrderOwnedElsewhere(ctx, tx, salesChannelID, ord.ExternalOrderSN, sellerID, "SHOPEE")
				continue
			} else if err != nil {
				return fmt.Errorf("upsert order %s: %w", ord.ExternalOrderSN, err)
			}
			ordersCount++

			if _, err := tx.Exec(ctx, `DELETE FROM order_items WHERE order_id = $1 AND merchant_id = $2`, orderID, sellerID); err != nil {
				return fmt.Errorf("refresh order_items %s: %w", ord.ExternalOrderSN, err)
			}

			var itemSellerDiscounts float64
			for _, it := range ord.Items {
				qty := max(1, it.Quantity)
				var prodID, varID *string
				var resolvedSKU string

				// Resolve variant via channel_product_mappings first, then by SKU
				var pID, vID string
				mapErr := tx.QueryRow(ctx, `
					SELECT pv.product_id::text, pv.id::text, pv.sku
					FROM channel_product_mappings cpm
					JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
					WHERE cpm.merchant_id = $1
					  AND cpm.channel_account_id = $2
					  AND cpm.external_product_id = $3
					  AND cpm.external_variant_id = $4
					LIMIT 1`,
					sellerID, channelAccountID, strconv.FormatInt(it.ItemID, 10), strconv.FormatInt(it.ModelID, 10),
				).Scan(&pID, &vID, &resolvedSKU)
				if mapErr == nil {
					prodID, varID = &pID, &vID
				} else if strings.TrimSpace(it.InternalSKU) != "" {
					if err := tx.QueryRow(ctx, `
						SELECT product_id::text, id::text, sku
						FROM product_variants
						WHERE merchant_id = $1 AND sku = $2
						LIMIT 1`, sellerID, strings.TrimSpace(it.InternalSKU)).Scan(&pID, &vID, &resolvedSKU); err == nil {
						prodID, varID = &pID, &vID
					}
				}
				if resolvedSKU == "" {
					parentFallback := skuformat.NormalizeOrBuildParentSKU(
						it.InternalSKU,
						"",
						it.ProductName,
						fmt.Sprintf("SHOPEE:%d", it.ItemID),
						nil,
					)
					resolvedSKU = skuformat.BuildVariantSKU(parentFallback, it.VariationName, strings.TrimSpace(it.VariationName) != "", nil)
				}

				origPrice := maxFloat(0, it.OriginalPrice)
				dealPrice := maxFloat(0, it.DealPrice)
				if origPrice == 0 && dealPrice > 0 {
					origPrice = dealPrice
				}
				lineDisc := maxFloat(0, it.SellerDiscount)
				if lineDisc == 0 && origPrice > dealPrice {
					lineDisc = (origPrice - dealPrice) * float64(qty)
				}
				itemSellerDiscounts += lineDisc

				oiID, err := newUUID()
				if err != nil {
					return err
				}
				pName := strings.TrimSpace(it.ProductName)
				if pName == "" {
					pName = resolvedSKU
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO order_items
					    (id, merchant_id, order_id, product_id, variant_id, external_sku, internal_sku,
					     product_name, variation_name, quantity, original_price, deal_price, seller_discount, weight_grams)
					VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, NULLIF($9, ''), $10, $11, $12, $13, NULLIF($14, 0))`,
					oiID, sellerID, orderID, prodID, varID,
					truncateStr(it.ExternalSKU, 110), truncateStr(resolvedSKU, 95),
					truncateStr(pName, 290), truncateStr(it.VariationName, 190),
					qty, origPrice, dealPrice, lineDisc, it.WeightGrams,
				); err != nil {
					return fmt.Errorf("insert order_item %s: %w", ord.ExternalOrderSN, err)
				}
			}

			sellerDiscount := maxFloat(itemSellerDiscounts, ord.SellerDiscount)

			verStatus := "ESTIMATED"
			if ord.EscrowConfirmed {
				verStatus = "CONFIRMED"
				escrowsCount++
			}

			feeID, err := newUUID()
			if err != nil {
				return err
			}
			srcEndpoint := ord.SourceEndpoint
			if srcEndpoint == "" {
				srcEndpoint = "get_order_detail"
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO marketplace_fee_details
				    (id, merchant_id, order_id, sales_channel_id, source_endpoint,
				     commission_fee, service_fee, seller_transaction_fee, seller_discount,
				     shipping_fee, shipping_rebate, other_charges, refund_amount,
				     escrow_amount, actual_payout_amount, verification_status, synced_at,
				     voucher_from_seller, voucher_from_shopee, coins, buyer_paid_shipping_fee, reverse_shipping_fee,
				     processing_fee, tax_withheld, affiliate_fee, ads_topup_fee, shipping_program_fee)
				VALUES ($1, $2, $3, $4, $5,
				        $6, $7, $8, $9,
				        $10, $11, 0, $12,
				        $13, $13, $14, now(),
				        $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
				ON CONFLICT (order_id) DO UPDATE SET
				    source_endpoint        = EXCLUDED.source_endpoint,
				    commission_fee         = EXCLUDED.commission_fee,
				    service_fee            = EXCLUDED.service_fee,
				    seller_transaction_fee = EXCLUDED.seller_transaction_fee,
				    seller_discount        = EXCLUDED.seller_discount,
				    shipping_fee           = EXCLUDED.shipping_fee,
				    shipping_rebate        = EXCLUDED.shipping_rebate,
				    refund_amount          = EXCLUDED.refund_amount,
				    escrow_amount          = EXCLUDED.escrow_amount,
				    actual_payout_amount   = EXCLUDED.actual_payout_amount,
				    verification_status    = EXCLUDED.verification_status,
				    voucher_from_seller    = COALESCE(EXCLUDED.voucher_from_seller, marketplace_fee_details.voucher_from_seller),
				    voucher_from_shopee    = COALESCE(EXCLUDED.voucher_from_shopee, marketplace_fee_details.voucher_from_shopee),
				    coins                  = COALESCE(EXCLUDED.coins, marketplace_fee_details.coins),
				    buyer_paid_shipping_fee = COALESCE(EXCLUDED.buyer_paid_shipping_fee, marketplace_fee_details.buyer_paid_shipping_fee),
				    reverse_shipping_fee   = COALESCE(EXCLUDED.reverse_shipping_fee, marketplace_fee_details.reverse_shipping_fee),
				    processing_fee         = EXCLUDED.processing_fee,
				    tax_withheld           = EXCLUDED.tax_withheld,
				    affiliate_fee          = EXCLUDED.affiliate_fee,
				    ads_topup_fee          = EXCLUDED.ads_topup_fee,
				    shipping_program_fee   = EXCLUDED.shipping_program_fee,
				    synced_at              = now()`,
				feeID, sellerID, orderID, salesChannelID, srcEndpoint,
				maxFloat(0, ord.CommissionFee), maxFloat(0, ord.ServiceFee), maxFloat(0, ord.SellerTransactionFee),
				sellerDiscount, maxFloat(0, ord.ShippingFee), maxFloat(0, ord.ShippingRebate),
				maxFloat(0, ord.RefundAmount), ord.EscrowAmount, verStatus,
				ord.VoucherFromSeller, ord.VoucherFromShopee, ord.Coins, ord.BuyerPaidShippingFee, ord.ReverseShippingFee,
				ord.ProcessingFee, ord.TaxWithheld, ord.AffiliateFee, ord.AdsTopUpFee, ord.ShippingProgramFee,
			); err != nil {
				return fmt.Errorf("upsert marketplace_fee_details %s: %w", ord.ExternalOrderSN, err)
			}
			if ord.ProcessingFee != nil {
				if _, err := tx.Exec(ctx, settlement.BalanceSQL, sellerID, []string{orderID}); err != nil {
					return fmt.Errorf("balance settlement %s: %w", ord.ExternalOrderSN, err)
				}
			}

		}
		return nil
	})
	return ordersCount, escrowsCount, err
}

func (s *ChannelIntegrationStore) TouchChannelSynced(ctx context.Context, sellerID, channelAccountID, integrationStoreID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE channel_accounts
		SET last_synced_at = now(), api_status = 'HEALTHY', sync_error_count = 0, updated_at = now()
		WHERE id = $1 AND merchant_id = $2`, channelAccountID, sellerID)
	if integrationStoreID != "" {
		_, _ = s.pool.Exec(ctx, `
			UPDATE integration_stores
			SET last_synced_at = now(), health_status = 'HEALTHY', updated_at = now()
			WHERE id = $1 AND merchant_id = $2`, integrationStoreID, sellerID)
	}
	return err
}

func (s *ChannelIntegrationStore) ListUnifiedOrders(ctx context.Context, sellerID, sellerStoreID string) ([]channelintegration.UnifiedOrderView, error) {
	return queryUnifiedOrders(ctx, s.pool, sellerID, sellerStoreID, channelintegration.UnifiedOrderFilter{IncludeRaw: true})
}

// queryUnifiedOrders lists the orders of the unified orders page. The filter
// narrows them to a status tab, a date range (WIB days) and a marketplace in
// SQL, so the page only downloads the orders it shows.
func queryUnifiedOrders(ctx context.Context, pool *pgxpool.Pool, sellerID, sellerStoreID string, f channelintegration.UnifiedOrderFilter) ([]channelintegration.UnifiedOrderView, error) {
	where, args := unifiedOrderWhere(f, 3)
	rawCol := "o.raw_payload"
	if !f.IncludeRaw {
		rawCol = "NULL::jsonb"
	}
	rows, err := pool.Query(ctx, `
		WITH page_orders AS (
		    SELECT o.id,
		           o.merchant_id,
		           o.sales_channel_id,
		           o.seller_store_id,
		           o.channel_account_id,
		           o.warehouse_id,
		           o.external_order_sn,
		           o.idempotency_key,
		           o.external_status,
		           o.order_status,
		           o.shipping_city,
		           o.shipping_province,
		           o.payment_method,
		           o.buyer_paid_amount,
		           o.order_date,
		           o.raw_payload,
		           ss.store_code AS seller_store_code,
		           ss.store_name AS seller_store_name
		    FROM orders o
		    LEFT JOIN seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		    WHERE o.merchant_id = $1
		      AND ($2 = '' OR o.seller_store_id::text = ANY(string_to_array($2, ',')) OR UPPER(COALESCE(ss.store_code, '')) = ANY(string_to_array(UPPER($2), ',')))`+where+`
		    ORDER BY o.order_date DESC
		    LIMIT 2500
		),
		item_summary AS (
		    SELECT oi.order_id,
		           (array_agg(oi.internal_sku ORDER BY oi.created_at ASC))[1] AS internal_sku,
		           (array_agg(oi.external_sku ORDER BY oi.created_at ASC))[1] AS external_sku,
		           (array_agg(oi.product_name ORDER BY oi.created_at ASC))[1] AS product_name,
		           COALESCE(sum(oi.quantity), 1)::int AS total_qty
		    FROM order_items oi
		    JOIN page_orders po ON po.id = oi.order_id AND po.merchant_id = oi.merchant_id
		    GROUP BY oi.order_id
		)
		SELECT o.id::text,
		       o.external_order_sn,
		       COALESCE(o.idempotency_key, lower(sc.name) || '|' || o.external_order_sn),
		       COALESCE(o.seller_store_code, 'UNASSIGNED'),
		       COALESCE(o.seller_store_name, 'Unassigned Store'),
		       sc.name,
		       COALESCE(ca.store_name, sc.name),
		       COALESCE(o.external_status, o.order_status),
		       o.order_status,
		       COALESCE(w.code, 'WH-UTAMA'),
		       COALESCE(o.shipping_city, '—'),
		       COALESCE(o.shipping_province, 'ID'),
		       COALESCE(first_item.internal_sku, '—'),
		       COALESCE(first_item.external_sku, '—'),
		       COALESCE(first_item.product_name, '—'),
		       COALESCE(first_item.total_qty, 1),
		       o.buyer_paid_amount::float8,
		       mfd.escrow_amount::float8,
		       COALESCE(mfd.verification_status, 'ESTIMATED'),
		       COALESCE(NULLIF(o.payment_method, ''), sc.name || ' Escrow'),
		       o.order_date,
		       `+rawCol+`
		FROM page_orders o
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		LEFT JOIN channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
		LEFT JOIN warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
		LEFT JOIN item_summary first_item ON first_item.order_id = o.id
		ORDER BY o.order_date DESC`, append([]any{sellerID, strings.TrimSpace(sellerStoreID)}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("query unified orders: %w", err)
	}
	defer rows.Close()

	out := []channelintegration.UnifiedOrderView{}
	for rows.Next() {
		var (
			v       channelintegration.UnifiedOrderView
			ordDate time.Time
			rawJSON []byte
		)
		if err := rows.Scan(
			&v.ID, &v.ExternalOrderSN, &v.IdempotencyKey,
			&v.SellerStoreCode, &v.SellerStoreName,
			&v.Channel, &v.ChannelAccountName,
			&v.ExternalStatus, &v.CanonicalStatus,
			&v.WarehouseCode, &v.DestinationCity, &v.DestinationZone,
			&v.SKU, &v.ExternalSKU, &v.ProductName, &v.Quantity,
			&v.BuyerPaidAmount, &v.EstimatedIncome, &v.IncomeStatus, &v.PaymentMethod, &ordDate, &rawJSON,
		); err != nil {
			return nil, fmt.Errorf("scan unified order: %w", err)
		}
		// Keep the absolute instant and timezone explicit; clients render it in
		// the merchant's display timezone instead of inheriting the server TZ.
		v.OrderDate = ordDate.UTC().Format(time.RFC3339Nano)
		switch v.CanonicalStatus {
		case "COMPLETED", "SHIPPED":
			v.ReservationStatus = "COMMITTED"
		case "CANCELLED":
			v.ReservationStatus = "RELEASED"
		default:
			v.ReservationStatus = "RESERVED"
		}
		if f.IncludeRaw {
			v.RawPayload = SanitizeOrderPayloadForDisplay(rawJSON)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, attachUnifiedOrderDetails(ctx, pool, sellerID, out)
}

func (s *ChannelIntegrationStore) ListSalesOrders(ctx context.Context, sellerID, sellerStoreID string) ([]channelintegration.SalesOrderView, error) {
	rows, err := s.pool.Query(ctx, `
		WITH page_orders AS (
		    SELECT o.id,
		           o.merchant_id,
		           o.sales_channel_id,
		           o.seller_store_id,
		           o.channel_account_id,
		           o.warehouse_id,
		           o.external_order_sn,
		           o.order_date,
		           o.buyer_paid_amount,
		           o.order_status,
		           ss.store_code AS seller_store_code,
		           ss.store_name AS seller_store_name
		    FROM orders o
		    LEFT JOIN seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		    WHERE o.merchant_id = $1
		      AND o.order_status <> 'CANCELLED'
		      AND ($2 = '' OR o.seller_store_id::text = ANY(string_to_array($2, ',')) OR UPPER(COALESCE(ss.store_code, '')) = ANY(string_to_array(UPPER($2), ',')))
		    ORDER BY o.order_date DESC
		    LIMIT 1500
		),
		item_summary AS (
		    SELECT oi.order_id,
		           (array_agg(oi.internal_sku ORDER BY oi.created_at ASC))[1] AS internal_sku,
		           (array_agg(oi.product_name ORDER BY oi.created_at ASC))[1] AS product_name,
		           (array_agg(COALESCE(oi.variation_name, 'Default') ORDER BY oi.created_at ASC))[1] AS variation_name,
		           (array_agg(COALESCE(p.category, 'Apparel') ORDER BY oi.created_at ASC))[1] AS category,
		           COALESCE(sum(oi.quantity), 1)::int AS total_qty,
		           CASE WHEN COALESCE(sum(oi.quantity), 0) > 0
		                THEN sum(oi.original_price * oi.quantity) / sum(oi.quantity)
		                ELSE 0 END AS avg_orig_price
		    FROM order_items oi
		    JOIN page_orders po ON po.id = oi.order_id AND po.merchant_id = oi.merchant_id
		    LEFT JOIN products p ON p.id = oi.product_id AND p.merchant_id = oi.merchant_id
		    GROUP BY oi.order_id
		)
		SELECT o.id::text,
		       o.external_order_sn,
		       o.order_date,
		       COALESCE(o.seller_store_code, 'UNASSIGNED'),
		       COALESCE(o.seller_store_name, 'Unassigned Store'),
		       sc.name,
		       COALESCE(ca.store_name, sc.name),
		       COALESCE(w.code, 'WH-UTAMA'),
		       COALESCE(first_item.category, 'Apparel'),
		       COALESCE(first_item.product_name, o.external_order_sn),
		       COALESCE(first_item.variation_name, 'Default'),
		       COALESCE(first_item.internal_sku, '—'),
		       COALESCE(first_item.total_qty, 1),
		       COALESCE(first_item.avg_orig_price, o.buyer_paid_amount)::float8,
		       COALESCE(mfd.seller_discount, 0)::float8,
		       o.buyer_paid_amount::float8,
		       COALESCE(mfd.refund_amount, 0)::float8,
		       o.order_status,
		       COALESCE(mfd.commission_fee, 0)::float8,
		       COALESCE(mfd.service_fee, 0)::float8,
		       COALESCE(mfd.seller_transaction_fee, 0)::float8,
		       COALESCE(mfd.shipping_fee, 0)::float8,
		       `+settlement.ShippingCreditSQL+`::float8,
		       COALESCE(mfd.other_charges, 0)::float8,
		       (COALESCE(mfd.verification_status, 'ESTIMATED') = 'CONFIRMED'),
		       COALESCE(mfd.source_endpoint, 'get_order_detail'),
		       mfd.escrow_amount::float8,
		       mfd.actual_payout_amount::float8
		FROM page_orders o
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
		LEFT JOIN warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
		LEFT JOIN marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		LEFT JOIN item_summary first_item ON first_item.order_id = o.id
		ORDER BY o.order_date DESC`, sellerID, strings.TrimSpace(sellerStoreID))
	if err != nil {
		return nil, fmt.Errorf("query sales orders: %w", err)
	}
	defer rows.Close()

	out := []channelintegration.SalesOrderView{}
	for rows.Next() {
		var (
			v         channelintegration.SalesOrderView
			ordDate   time.Time
			rawStatus string
		)
		if err := rows.Scan(
			&v.ID, &v.OrderSN, &ordDate,
			&v.SellerStoreCode, &v.SellerStoreName,
			&v.Marketplace, &v.StoreName, &v.WarehouseCode,
			&v.Category, &v.ProductName, &v.Variation, &v.SKU,
			&v.Quantity, &v.OriginalUnitPrice, &v.SellerDiscount,
			&v.BuyerPaidAmount, &v.SellerFundedRefund,
			&rawStatus,
			&v.CommissionFee, &v.ServiceFee, &v.SellerTransactionFee,
			&v.ShippingFeeCharged, &v.ShippingRebate, &v.OtherMarketplaceCharges,
			&v.EscrowConfirmed, &v.SourceEndpoint,
			&v.EscrowAmount, &v.ActualPayout,
		); err != nil {
			return nil, fmt.Errorf("scan sales order: %w", err)
		}
		v.OrderDate = ordDate.Local().Format("2006-01-02")
		switch rawStatus {
		case "COMPLETED":
			v.OrderStatus = "COMPLETED"
		case "SHIPPED":
			v.OrderStatus = "SHIPPED"
		case "TO_RETURN":
			v.OrderStatus = "TO_RETURN"
			v.ReturnUnits = 1
		default:
			v.OrderStatus = "PROCESSED"
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *ChannelIntegrationStore) ListChannelMappings(ctx context.Context, sellerID string) ([]channelintegration.ChannelMappingView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT cpm.id::text,
		       cpm.variant_id::text,
		       cpm.internal_sku,
		       COALESCE(cpm.listing_title, p.name, cpm.internal_sku),
		       sc.name,
		       ca.store_name,
		       COALESCE(ss.store_code, 'UNASSIGNED'),
		       cpm.external_product_id,
		       cpm.external_variant_id,
		       COALESCE(cpm.external_sku, cpm.internal_sku),
		       COALESCE(cis.channel_reported_qty, 0),
		       COALESCE((pv.attributes->>'selling_price')::float8, 0),
		       COALESCE(cis.sync_status, 'SYNCED')
		FROM channel_product_mappings cpm
		JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = ca.merchant_id
		LEFT JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
		LEFT JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		LEFT JOIN channel_inventory_snapshots cis ON cis.mapping_id = cpm.id AND cis.merchant_id = cpm.merchant_id
		WHERE cpm.merchant_id = $1 AND cpm.mapping_status = 'ACTIVE'
		ORDER BY cpm.updated_at DESC
		LIMIT 20000`, sellerID)
	if err != nil {
		return nil, fmt.Errorf("query channel mappings: %w", err)
	}
	defer rows.Close()

	out := []channelintegration.ChannelMappingView{}
	for rows.Next() {
		var v channelintegration.ChannelMappingView
		if err := rows.Scan(
			&v.ID, &v.VariantID, &v.InternalSKU, &v.ProductName,
			&v.Channel, &v.StoreName, &v.SellerStoreCode,
			&v.ExternalProductID, &v.ExternalVariantID, &v.ExternalSKU,
			&v.AllocatedQty, &v.SellingPrice, &v.SyncStatus,
		); err != nil {
			return nil, fmt.Errorf("scan channel mapping: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func sanitizeSKU(candidate, fallback string) string {
	s := strings.TrimSpace(candidate)
	if s == "" {
		s = strings.TrimSpace(fallback)
	}
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' || r == '/' {
			return r
		}
		if r == ' ' {
			return '-'
		}
		return -1
	}, s)
	if len(s) > 95 {
		s = s[:95]
	}
	if s == "" {
		return fallback
	}
	return s
}

func truncateStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func refundStatusFor(refundAmt float64) string {
	if refundAmt > 0 {
		return "PARTIAL_REFUNDED"
	}
	return "NONE"
}
