package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/application/synchub"
)

// --- SKU Mapping Methods (Strict SKU-only matching; never merges by product name!) ---

func (s *SyncHubStore) ListSKUMappings(
	ctx context.Context,
	sellerID, search, channelFilter, validationFilter string,
	limit, offset int,
) ([]synchub.SKUMappingRow, int, error) {
	q := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
	chF := strings.ToUpper(strings.TrimSpace(channelFilter))
	valF := strings.ToUpper(strings.TrimSpace(validationFilter))

	var total int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM channel_sku_mappings m
		JOIN products p ON p.id = m.master_product_id AND p.merchant_id = m.merchant_id
		WHERE m.merchant_id = $1
		  AND ($2 = '%%' OR lower(m.master_sku) LIKE $2 OR lower(p.internal_sku) LIKE $2 OR lower(m.external_sku) LIKE $2 OR lower(p.name) LIKE $2)
		  AND ($3 = '' OR m.channel_code = $3)
		  AND ($4 = '' OR m.validation_status = $4)`,
		sellerID, q, chF, valF,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT m.id::text, m.master_product_id::text, m.master_variant_id::text, p.internal_sku, pv.sku,
		       p.name, COALESCE(pv.variant_name, pv.attributes->>'variation', 'Default'),
		       m.channel_account_id::text, m.channel_code, ca.store_name,
		       m.external_product_id, m.external_variant_id, m.external_sku,
		       m.mapping_method, m.validation_status, m.sync_enabled, m.updated_at
		FROM channel_sku_mappings m
		JOIN products p ON p.id = m.master_product_id AND p.merchant_id = m.merchant_id
		JOIN product_variants pv ON pv.id = m.master_variant_id AND pv.merchant_id = m.merchant_id
		JOIN channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
		WHERE m.merchant_id = $1
		  AND ($2 = '%%' OR lower(m.master_sku) LIKE $2 OR lower(p.internal_sku) LIKE $2 OR lower(m.external_sku) LIKE $2 OR lower(p.name) LIKE $2)
		  AND ($3 = '' OR m.channel_code = $3)
		  AND ($4 = '' OR m.validation_status = $4)
		ORDER BY m.updated_at DESC, m.master_sku ASC
		LIMIT $5 OFFSET $6`,
		sellerID, q, chF, valF, limit, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []synchub.SKUMappingRow{}
	for rows.Next() {
		var r synchub.SKUMappingRow
		if err := rows.Scan(
			&r.ID, &r.MasterProductID, &r.MasterVariantID, &r.ParentSKU, &r.MasterSKU,
			&r.ProductName, &r.VariantName, &r.ChannelAccountID, &r.ChannelCode, &r.StoreName,
			&r.ExternalProductID, &r.ExternalVariantID, &r.ExternalSKU,
			&r.MappingMethod, &r.ValidationStatus, &r.SyncEnabled, &r.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, nil
}

func (s *SyncHubStore) ListUnmappedChannelSKUs(ctx context.Context, sellerID, channelFilter string) ([]synchub.UnmappedChannelSKURow, error) {
	chF := strings.ToUpper(strings.TrimSpace(channelFilter))
	rows, err := s.pool.Query(ctx, `
		SELECT cpv.id::text, cpv.channel_account_id::text, cp.channel_code, ca.store_name,
		       cpv.external_product_id, cpv.external_variant_id, COALESCE(cpv.external_sku, ''),
		       cp.name, COALESCE(cpv.variant_name, 'Default'), cpv.selling_price::float8, cpv.channel_reported_qty,
		       COALESCE(sug.id::text, ''), COALESCE(sug.sku, '')
		FROM channel_product_variants cpv
		JOIN channel_products cp ON cp.id = cpv.channel_product_id AND cp.merchant_id = cpv.merchant_id
		JOIN channel_accounts ca ON ca.id = cpv.channel_account_id AND ca.merchant_id = cpv.merchant_id
		LEFT JOIN channel_sku_mappings m
		  ON m.channel_account_id = cpv.channel_account_id
		 AND m.external_product_id = cpv.external_product_id
		 AND m.external_variant_id = cpv.external_variant_id
		LEFT JOIN LATERAL (
		    SELECT pv.id, pv.sku
		    FROM product_variants pv
		    WHERE pv.merchant_id = cpv.merchant_id
		      AND cpv.external_sku IS NOT NULL AND cpv.external_sku <> ''
		      AND upper(trim(pv.sku)) = upper(trim(cpv.external_sku))
		    LIMIT 1
		) sug ON true
		WHERE cpv.merchant_id = $1
		  AND m.id IS NULL
		  AND ($2 = '' OR cp.channel_code = $2)
		ORDER BY cp.channel_code ASC, cpv.external_sku ASC
		LIMIT 300`,
		sellerID, chF,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []synchub.UnmappedChannelSKURow{}
	for rows.Next() {
		var r synchub.UnmappedChannelSKURow
		if err := rows.Scan(
			&r.ChannelVariantID, &r.ChannelAccountID, &r.ChannelCode, &r.StoreName,
			&r.ExternalProductID, &r.ExternalVariantID, &r.ExternalSKU,
			&r.ListingName, &r.VariantName, &r.SellingPrice, &r.ChannelQty,
			&r.SuggestedMasterID, &r.SuggestedSKU,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *SyncHubStore) ListDuplicateChannelSKUs(ctx context.Context, sellerID string) ([]synchub.DuplicateSKURow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT upper(trim(cpv.external_sku)) AS norm_sku,
		       cp.channel_code,
		       ca.store_name,
		       count(*)::int AS cnt,
		       array_agg(cpv.external_product_id || ':' || cpv.external_variant_id ORDER BY cpv.external_product_id)
		FROM channel_product_variants cpv
		JOIN channel_products cp ON cp.id = cpv.channel_product_id AND cp.merchant_id = cpv.merchant_id
		JOIN channel_accounts ca ON ca.id = cpv.channel_account_id AND ca.merchant_id = cpv.merchant_id
		WHERE cpv.merchant_id = $1
		  AND cpv.external_sku IS NOT NULL
		  AND trim(cpv.external_sku) <> ''
		GROUP BY upper(trim(cpv.external_sku)), cp.channel_code, ca.store_name
		HAVING count(*) > 1
		ORDER BY cnt DESC, norm_sku ASC
		LIMIT 200`, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []synchub.DuplicateSKURow{}
	for rows.Next() {
		var r synchub.DuplicateSKURow
		if err := rows.Scan(&r.ExternalSKU, &r.ChannelCode, &r.StoreName, &r.Occurrences, &r.ListingIDs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *SyncHubStore) AutoMatchSKUs(ctx context.Context, sellerID, actorUserID string) (int, int, error) {
	var matched, conflicts int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Match strictly by exact normalized SKU code (NEVER by product name!) where external_sku is non-duplicate.
		tag, err := tx.Exec(ctx, `
			WITH unique_channel_skus AS (
			    SELECT cpv.channel_account_id,
			           cp.channel_code,
			           cpv.external_product_id,
			           cpv.external_variant_id,
			           cpv.external_sku,
			           upper(trim(cpv.external_sku)) AS norm_sku
			    FROM channel_product_variants cpv
			    JOIN channel_products cp ON cp.id = cpv.channel_product_id AND cp.merchant_id = cpv.merchant_id
			    WHERE cpv.merchant_id = $1
			      AND cpv.external_sku IS NOT NULL AND trim(cpv.external_sku) <> ''
			      AND NOT EXISTS (
			          SELECT 1 FROM channel_sku_mappings ex
			          WHERE ex.channel_account_id = cpv.channel_account_id
			            AND ex.external_product_id = cpv.external_product_id
			            AND ex.external_variant_id = cpv.external_variant_id
			      )
			),
			non_dup AS (
			    SELECT channel_account_id, norm_sku
			    FROM unique_channel_skus
			    GROUP BY channel_account_id, norm_sku
			    HAVING count(*) = 1
			)
			INSERT INTO channel_sku_mappings
			    (id, merchant_id, master_product_id, master_variant_id, master_sku,
			     channel_account_id, channel_code, external_product_id, external_variant_id, external_sku,
			     mapping_method, validation_status, sync_enabled, verified_by, verified_at)
			SELECT uuid_generate_v7(),
			       $1,
			       pv.product_id,
			       pv.id,
			       pv.sku,
			       u.channel_account_id,
			       u.channel_code,
			       u.external_product_id,
			       u.external_variant_id,
			       u.external_sku,
			       'AUTO_SKU',
			       'VALIDATED',
			       true,
			       NULLIF($2, '')::uuid,
			       now()
			FROM unique_channel_skus u
			JOIN non_dup nd ON nd.channel_account_id = u.channel_account_id AND nd.norm_sku = u.norm_sku
			JOIN product_variants pv ON pv.merchant_id = $1 AND upper(trim(pv.sku)) = u.norm_sku
			ON CONFLICT DO NOTHING`,
			sellerID, strings.TrimSpace(actorUserID),
		)
		if err != nil {
			return err
		}
		matched = int(tag.RowsAffected())

		_ = tx.QueryRow(ctx, `
			SELECT count(*) FROM (
			    SELECT upper(trim(external_sku))
			    FROM channel_product_variants
			    WHERE merchant_id = $1 AND external_sku IS NOT NULL AND trim(external_sku) <> ''
			    GROUP BY channel_account_id, upper(trim(external_sku))
			    HAVING count(*) > 1
			) d`, sellerID).Scan(&conflicts)
		return nil
	})
	return matched, conflicts, err
}

func (s *SyncHubStore) UpsertSKUMapping(ctx context.Context, in synchub.UpsertSKUMappingInput) (synchub.SKUMappingRow, error) {
	var mappingID string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var prodID, masterSKU string
		if err := tx.QueryRow(ctx, `
			SELECT product_id::text, sku FROM product_variants WHERE id = $1 AND merchant_id = $2`,
			in.MasterVariantID, in.SellerID).Scan(&prodID, &masterSKU); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return synchub.ErrVariantNotFound
			}
			return err
		}
		var chCode string
		if err := tx.QueryRow(ctx, `
			SELECT sc.code FROM channel_accounts ca JOIN sales_channels sc ON sc.id = ca.sales_channel_id
			WHERE ca.id = $1 AND ca.merchant_id = $2`, in.ChannelAccountID, in.SellerID).Scan(&chCode); err != nil {
			return synchub.ErrChannelNotConnected
		}

		extProd := strings.TrimSpace(in.ExternalProductID)
		if extProd == "" {
			extProd = "MANUAL-" + synchub.NormalizeSKU(in.ExternalSKU)
		}
		extVar := strings.TrimSpace(in.ExternalVariantID)
		method := strings.ToUpper(strings.TrimSpace(in.MappingMethod))
		if method != "BULK" && method != "AUTO_SKU" {
			method = "MANUAL"
		}
		var verBy any
		if strings.TrimSpace(in.ActorUserID) != "" {
			verBy = strings.TrimSpace(in.ActorUserID)
		}

		newID := synchub.NewUUIDv7()
		if err := tx.QueryRow(ctx, `
			INSERT INTO channel_sku_mappings
			    (id, merchant_id, master_product_id, master_variant_id, master_sku,
			     channel_account_id, channel_code, external_product_id, external_variant_id, external_sku,
			     mapping_method, validation_status, sync_enabled, verified_by, verified_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'VALIDATED', true, $12, now())
			ON CONFLICT (channel_account_id, master_variant_id) DO UPDATE SET
			    external_product_id = EXCLUDED.external_product_id,
			    external_variant_id = EXCLUDED.external_variant_id,
			    external_sku        = EXCLUDED.external_sku,
			    mapping_method      = EXCLUDED.mapping_method,
			    validation_status   = 'VALIDATED',
			    verified_by         = EXCLUDED.verified_by,
			    verified_at         = now(),
			    updated_at          = now()
			RETURNING id::text`,
			newID, in.SellerID, prodID, in.MasterVariantID, masterSKU,
			in.ChannelAccountID, chCode, extProd, extVar, strings.TrimSpace(in.ExternalSKU), method, verBy,
		).Scan(&mappingID); err != nil {
			return fmt.Errorf("%w: %v", synchub.ErrDuplicateSKUMapping, err)
		}

		// Mirror into channel_product_mappings so Inventory Service & Reconciliation share the mapping!
		cpmID := synchub.NewUUIDv7()
		_, _ = tx.Exec(ctx, `
			INSERT INTO channel_product_mappings
			    (id, merchant_id, channel_account_id, variant_id, internal_sku,
			     external_product_id, external_variant_id, external_sku, sync_enabled, mapping_status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true, 'ACTIVE')
			ON CONFLICT (channel_account_id, external_product_id, external_variant_id) DO UPDATE SET
			    variant_id   = EXCLUDED.variant_id,
			    internal_sku = EXCLUDED.internal_sku,
			    external_sku = EXCLUDED.external_sku,
			    updated_at   = now()`,
			cpmID, in.SellerID, in.ChannelAccountID, in.MasterVariantID, masterSKU, extProd, extVar, strings.TrimSpace(in.ExternalSKU))

		auditID := synchub.NewUUIDv7()
		afterJSON, _ := json.Marshal(map[string]any{
			"master_sku":   masterSKU,
			"channel_code": chCode,
			"external_sku": in.ExternalSKU,
			"method":       method,
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, $3, 'USER', 'SKU_MAPPING_VALIDATED', 'channel_sku_mapping', $4, $5)`,
			auditID, in.SellerID, verBy, mappingID, afterJSON)
		return nil
	})
	if err != nil {
		return synchub.SKUMappingRow{}, err
	}
	list, _, err := s.ListSKUMappings(ctx, in.SellerID, "", "", "", 50, 0)
	if err != nil {
		return synchub.SKUMappingRow{}, err
	}
	for _, r := range list {
		if r.ID == mappingID {
			return r, nil
		}
	}
	return synchub.SKUMappingRow{ID: mappingID}, nil
}

func (s *SyncHubStore) BulkUpsertSKUMappings(ctx context.Context, items []synchub.UpsertSKUMappingInput) (int, error) {
	applied := 0
	for _, it := range items {
		it.MappingMethod = "BULK"
		if _, err := s.UpsertSKUMapping(ctx, it); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

func (s *SyncHubStore) DeleteSKUMapping(ctx context.Context, sellerID, mappingID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM channel_sku_mappings WHERE id = $1 AND merchant_id = $2`, mappingID, sellerID)
	return err
}

// --- Conflict Resolution Methods ---

func (s *SyncHubStore) ListConflicts(ctx context.Context, sellerID, statusFilter, typeFilter string) ([]synchub.SyncConflictRow, error) {
	stF := strings.ToUpper(strings.TrimSpace(statusFilter))
	tpF := strings.ToUpper(strings.TrimSpace(typeFilter))
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, COALESCE(job_id::text, ''), COALESCE(channel_code, ''),
		       COALESCE(product_id::text, ''), COALESCE(variant_id::text, ''),
		       COALESCE(internal_sku, ''), COALESCE(external_sku, ''),
		       COALESCE(product_name, ''), conflict_type, COALESCE(field_name, ''),
		       sentrix_value, source_value, status,
		       COALESCE(resolution_strategy, ''), COALESCE(resolution_note, ''),
		       resolved_at, created_at
		FROM sync_conflicts
		WHERE merchant_id = $1
		  AND ($2::text = '' OR status = $2::text)
		  AND ($3::text = '' OR conflict_type = $3::text)
		ORDER BY status IN ('OPEN', 'MANUAL_REVIEW') DESC, created_at DESC
		LIMIT 200`, sellerID, stF, tpF)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []synchub.SyncConflictRow{}
	for rows.Next() {
		var r synchub.SyncConflictRow
		var svRaw, srcRaw []byte
		if err := rows.Scan(
			&r.ID, &r.JobID, &r.ChannelCode, &r.ProductID, &r.VariantID,
			&r.InternalSKU, &r.ExternalSKU, &r.ProductName, &r.ConflictType, &r.FieldName,
			&svRaw, &srcRaw, &r.Status, &r.ResolutionStrategy, &r.ResolutionNote,
			&r.ResolvedAt, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(svRaw, &r.SentrixValue)
		_ = json.Unmarshal(srcRaw, &r.SourceValue)
		out = append(out, r)
	}
	return out, nil
}

func (s *SyncHubStore) ResolveConflict(ctx context.Context, in synchub.ResolveConflictInput) (synchub.SyncConflictRow, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var cType, fieldName, prodID string
		var srcRaw []byte
		if err := tx.QueryRow(ctx, `
			SELECT conflict_type, COALESCE(field_name, ''), COALESCE(product_id::text, ''), source_value
			FROM sync_conflicts
			WHERE id = $1 AND merchant_id = $2
			FOR UPDATE`, in.ConflictID, in.SellerID).Scan(&cType, &fieldName, &prodID, &srcRaw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return synchub.ErrConflictNotFound
			}
			return err
		}

		// Business Rule §8 & §13: NEVER overwrite Sentrix master inventory directly from channel stock!
		if in.Strategy == "USE_SOURCE" && strings.Contains(strings.ToUpper(cType), "INVENTORY") {
			return synchub.ErrInventoryAuthority
		}

		newStatus := "RESOLVED"
		if in.Strategy == "MANUAL_REVIEW" {
			newStatus = "MANUAL_REVIEW"
		}

		if in.Strategy == "USE_SOURCE" && prodID != "" {
			switch fieldName {
			case "name":
				var newTitle string
				if json.Unmarshal(srcRaw, &newTitle) == nil && strings.TrimSpace(newTitle) != "" {
					_, _ = tx.Exec(ctx, `UPDATE products SET name = $3, updated_at = now() WHERE id = $1 AND merchant_id = $2`,
						prodID, in.SellerID, strings.TrimSpace(newTitle))
				}
			case "description":
				var newDesc string
				if json.Unmarshal(srcRaw, &newDesc) == nil {
					_, _ = tx.Exec(ctx, `UPDATE products SET description = $3, updated_at = now() WHERE id = $1 AND merchant_id = $2`,
						prodID, in.SellerID, newDesc)
				}
			case "selling_price":
				var newPrice float64
				if json.Unmarshal(srcRaw, &newPrice) == nil && newPrice > 0 {
					_, _ = tx.Exec(ctx, `UPDATE product_variants SET selling_price = $3, updated_at = now() WHERE product_id = $1 AND merchant_id = $2`,
						prodID, in.SellerID, newPrice)
				}
			}
		}

		var actor any
		if strings.TrimSpace(in.ActorUserID) != "" {
			actor = strings.TrimSpace(in.ActorUserID)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE sync_conflicts
			SET status = $3,
			    resolution_strategy = $4,
			    resolution_note = NULLIF($5, ''),
			    resolved_by = $6,
			    resolved_at = CASE WHEN $3 = 'RESOLVED' THEN now() ELSE resolved_at END,
			    updated_at = now()
			WHERE id = $1 AND merchant_id = $2`,
			in.ConflictID, in.SellerID, newStatus, in.Strategy, strings.TrimSpace(in.Note), actor,
		); err != nil {
			return err
		}

		auditID := synchub.NewUUIDv7()
		afterJSON, _ := json.Marshal(map[string]any{
			"conflict_id": in.ConflictID,
			"type":        cType,
			"strategy":    in.Strategy,
			"note":        in.Note,
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, $3, 'USER', 'SYNC_CONFLICT_RESOLVED', 'sync_conflict', $4, $5)`,
			auditID, in.SellerID, actor, in.ConflictID, afterJSON)
		return nil
	})
	if err != nil {
		return synchub.SyncConflictRow{}, err
	}
	list, err := s.ListConflicts(ctx, in.SellerID, "", "")
	if err != nil {
		return synchub.SyncConflictRow{}, err
	}
	for _, c := range list {
		if c.ID == in.ConflictID {
			return c, nil
		}
	}
	return synchub.SyncConflictRow{ID: in.ConflictID}, nil
}

