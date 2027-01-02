package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/synchub"
)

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
