package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/skuformat"
	"sentrix/api/internal/ports/repositories"
)

type queryable interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadLoopaCatalogItems(ctx context.Context, q queryable) []skuformat.CategoryItem {
	rows, err := q.Query(ctx, `
		SELECT id::text, COALESCE(parent_id::text, ''), code, name, slug,
		       COALESCE(icon, ''), COALESCE(color, ''), level, sort_order, is_leaf, is_active
		FROM product_categories
		WHERE is_active = true
		ORDER BY level ASC, sort_order ASC, name ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var out []skuformat.CategoryItem
	for rows.Next() {
		var item skuformat.CategoryItem
		if err := rows.Scan(
			&item.ID, &item.ParentID, &item.Code, &item.Name, &item.Slug,
			&item.Icon, &item.Color, &item.Level, &item.SortOrder, &item.IsLeaf, &item.IsActive,
		); err == nil {
			out = append(out, item)
		}
	}
	return out
}

func (s *StockStore) ListCategories(ctx context.Context) ([]repositories.CategoryNode, error) {
	items := loadLoopaCatalogItems(ctx, s.pool)
	if len(items) == 0 {
		return []repositories.CategoryNode{}, nil
	}

	var roots []repositories.CategoryNode
	rootIdx := make(map[string]int)
	for _, it := range items {
		if it.ParentID == "" || it.Level == 0 {
			node := repositories.CategoryNode{
				ID:            it.ID,
				Code:          it.Code,
				Name:          it.Name,
				Slug:          it.Slug,
				Icon:          it.Icon,
				Color:         it.Color,
				Level:         0,
				SortOrder:     it.SortOrder,
				IsLeaf:        it.IsLeaf,
				IsActive:      it.IsActive,
				Subcategories: []repositories.CategoryNode{},
			}
			rootIdx[it.ID] = len(roots)
			roots = append(roots, node)
		}
	}
	for _, it := range items {
		if it.ParentID == "" || it.Level == 0 {
			continue
		}
		if idx, ok := rootIdx[it.ParentID]; ok {
			roots[idx].Subcategories = append(roots[idx].Subcategories, repositories.CategoryNode{
				ID:        it.ID,
				ParentID:  it.ParentID,
				Code:      it.Code,
				Name:      it.Name,
				Slug:      it.Slug,
				Icon:      it.Icon,
				Color:     it.Color,
				Level:     it.Level,
				SortOrder: it.SortOrder,
				IsLeaf:    true,
				IsActive:  it.IsActive,
			})
		}
	}
	return roots, nil
}

func (s *StockStore) UpsertCategories(ctx context.Context, roots []repositories.CategoryNode) (int, error) {
	if len(roots) == 0 {
		return 0, nil
	}
	total := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		upsertOne := func(c repositories.CategoryNode, parentID *string, level int, isLeaf bool) error {
			code := strings.ToUpper(strings.TrimSpace(c.Code))
			if len(code) != 5 {
				code = skuformat.CategoryCode(c.Name, c.Slug)
			}
			slug := strings.TrimSpace(c.Slug)
			if slug == "" {
				slug = strings.ToLower(code)
			}
			// Remove any stale row holding the same code or slug under a different UUID
			_, _ = tx.Exec(ctx, `
				DELETE FROM product_categories
				WHERE (code = $2 OR slug = $3) AND id <> $1::uuid`, c.ID, code, slug)

			var pID any
			if parentID != nil && strings.TrimSpace(*parentID) != "" {
				pID = strings.TrimSpace(*parentID)
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO product_categories
				    (id, parent_id, code, name, slug, icon, color, level, sort_order, is_leaf, is_active, synced_at, updated_at)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), $8, $9, $10, $11, now(), now())
				ON CONFLICT (id) DO UPDATE SET
				    parent_id  = EXCLUDED.parent_id,
				    code       = EXCLUDED.code,
				    name       = EXCLUDED.name,
				    slug       = EXCLUDED.slug,
				    icon       = EXCLUDED.icon,
				    color      = EXCLUDED.color,
				    level      = EXCLUDED.level,
				    sort_order = EXCLUDED.sort_order,
				    is_leaf    = EXCLUDED.is_leaf,
				    is_active  = EXCLUDED.is_active,
				    synced_at  = now(),
				    updated_at = now()`,
				c.ID, pID, code, strings.TrimSpace(c.Name), slug,
				strings.TrimSpace(c.Icon), strings.TrimSpace(c.Color),
				level, c.SortOrder, isLeaf, c.IsActive,
			)
			if err != nil {
				return fmt.Errorf("upsert category %s (%s): %w", c.Name, code, err)
			}
			total++
			return nil
		}

		for _, r := range roots {
			isLeaf := len(r.Subcategories) == 0 && r.IsLeaf
			if err := upsertOne(r, nil, 0, isLeaf); err != nil {
				return err
			}
			rID := r.ID
			for _, sub := range r.Subcategories {
				if err := upsertOne(sub, &rID, 1, true); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return total, err
}

// ReclassifyAndRegenerateSKUs classifies all products for merchantID against the Loopa product_categories
// catalog by product name and regenerates SKU Induk + SKU Variasi using Loopa's exact 5-letter subcategory codes.
func (s *StockStore) ReclassifyAndRegenerateSKUs(ctx context.Context, merchantID string) (repositories.RegenerateSKUsResult, error) {
	var out repositories.RegenerateSKUsResult
	catalog := loadLoopaCatalogItems(ctx, s.pool)
	if len(catalog) == 0 {
		return out, fmt.Errorf("tabel product_categories masih kosong; sinkronkan kategori Loopa terlebih dahulu")
	}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		type prodRow struct {
			id            string
			oldSKU        string
			name          string
			category      string
			subcategory   string
			categoryID    string
			subcategoryID string
			categoryCode  string
			extSeed       string
		}
		pRows, err := tx.Query(ctx, `
			SELECT p.id::text, p.internal_sku, p.name,
			       COALESCE(p.category, ''), COALESCE(p.subcategory, ''),
			       COALESCE(p.category_id::text, ''), COALESCE(p.subcategory_id::text, ''),
			       COALESCE(p.category_code, ''),
			       COALESCE((
			           SELECT sc.code || ':' || cpm.external_product_id
			           FROM product_variants pv
			           JOIN channel_product_mappings cpm ON cpm.variant_id = pv.id AND cpm.merchant_id = pv.merchant_id
			           JOIN channel_accounts ca ON ca.id = cpm.channel_account_id AND ca.merchant_id = cpm.merchant_id
			           JOIN sales_channels sc ON sc.id = ca.sales_channel_id
			           WHERE pv.product_id = p.id AND pv.merchant_id = p.merchant_id
			           ORDER BY cpm.created_at ASC
			           LIMIT 1
			       ), 'SENTRIX:' || p.id::text)
			FROM products p
			WHERE p.merchant_id = $1
			ORDER BY p.created_at ASC, p.id ASC`, merchantID)
		if err != nil {
			return fmt.Errorf("query products for classification: %w", err)
		}
		var prods []prodRow
		for pRows.Next() {
			var r prodRow
			if err := pRows.Scan(
				&r.id, &r.oldSKU, &r.name, &r.category, &r.subcategory,
				&r.categoryID, &r.subcategoryID, &r.categoryCode, &r.extSeed,
			); err != nil {
				pRows.Close()
				return err
			}
			prods = append(prods, r)
		}
		pRows.Close()
		if len(prods) == 0 {
			return nil
		}

		usedParents := make(map[string]bool, len(prods))
		parentByProdID := make(map[string]string, len(prods))

		// Temporary unique step if any new SKU collides with another row's pre-update SKU
		type prodUpdate struct {
			id            string
			newSKU        string
			catName       string
			subName       string
			catID         *string
			subID         *string
			catCode       string
			skuChanged    bool
			catChanged    bool
		}
		updates := make([]prodUpdate, 0, len(prods))

		for _, pr := range prods {
			// Classify primarily from product name (unless an explicit Loopa subcategory UUID was manually chosen by user)
			res := skuformat.ClassifyProduct(pr.name, pr.category, pr.subcategory, "", pr.subcategoryID, catalog)
			code := res.EffectiveCode()
			newParent := skuformat.BuildParentSKUForCategoryCode(
				pr.oldSKU,
				code,
				res.CategoryName,
				pr.name,
				pr.extSeed,
				func(cand string) bool { return usedParents[cand] },
			)
			usedParents[newParent] = true
			parentByProdID[pr.id] = newParent

			var catIDPtr, subIDPtr *string
			if res.CategoryID != "" {
				catID := res.CategoryID
				catIDPtr = &catID
			}
			if res.SubcategoryID != "" {
				subID := res.SubcategoryID
				subIDPtr = &subID
			}

			skuChanged := newParent != pr.oldSKU
			catChanged := res.CategoryName != pr.category || res.SubcategoryName != pr.subcategory || code != pr.categoryCode || res.SubcategoryID != pr.subcategoryID
			if skuChanged {
				out.ParentSKUsUpdated++
			}
			if catChanged || skuChanged {
				out.ProductsClassified++
				updates = append(updates, prodUpdate{
					id:         pr.id,
					newSKU:     newParent,
					catName:    res.CategoryName,
					subName:    res.SubcategoryName,
					catID:      catIDPtr,
					subID:      subIDPtr,
					catCode:    code,
					skuChanged: skuChanged,
					catChanged: catChanged,
				})
			}
		}

		if len(updates) > 0 {
			// Two-phase SKU update avoids transient unique constraint violation on (merchant_id, internal_sku)
			for i, u := range updates {
				if u.skuChanged {
					tmpSKU := fmt.Sprintf("__TMP_PARENT_%d__", i)
					if _, err := tx.Exec(ctx, `
						UPDATE products SET internal_sku = $3 WHERE merchant_id = $1 AND id = $2::uuid`,
						merchantID, u.id, tmpSKU); err != nil {
						return fmt.Errorf("stage parent sku %s: %w", u.id, err)
					}
				}
			}
			for _, u := range updates {
				if _, err := tx.Exec(ctx, `
					UPDATE products
					SET internal_sku   = $3,
					    category       = NULLIF($4, ''),
					    subcategory    = NULLIF($5, ''),
					    category_id    = $6::uuid,
					    subcategory_id = $7::uuid,
					    category_code  = NULLIF($8, ''),
					    updated_at     = now()
					WHERE merchant_id = $1 AND id = $2::uuid`,
					merchantID, u.id, u.newSKU, u.catName, u.subName, u.catID, u.subID, u.catCode,
				); err != nil {
					return fmt.Errorf("apply parent sku & category %s: %w", u.newSKU, err)
				}
			}
		}

		type varRow struct {
			id        string
			productID string
			oldSKU    string
			varLabel  string
		}
		vRows, err := tx.Query(ctx, `
			SELECT id::text, product_id::text, sku,
			       COALESCE(NULLIF(trim(variant_name), ''), NULLIF(trim(attributes->>'variation'), ''), 'Default')
			FROM product_variants
			WHERE merchant_id = $1
			ORDER BY product_id ASC, created_at ASC, id ASC`, merchantID)
		if err != nil {
			return fmt.Errorf("query variants for sku regeneration: %w", err)
		}
		varsByProd := make(map[string][]varRow)
		for vRows.Next() {
			var vr varRow
			if err := vRows.Scan(&vr.id, &vr.productID, &vr.oldSKU, &vr.varLabel); err != nil {
				vRows.Close()
				return err
			}
			varsByProd[vr.productID] = append(varsByProd[vr.productID], vr)
		}
		vRows.Close()

		usedVars := make(map[string]bool)
		var updVarIDs, updOldSKUs, updNewSKUs []string

		for _, pr := range prods {
			pSKU := parentByProdID[pr.id]
			vlist := varsByProd[pr.id]
			hasMultiple := len(vlist) > 1
			for _, vr := range vlist {
				newVar := skuformat.BuildVariantSKU(
					pSKU,
					vr.varLabel,
					hasMultiple,
					func(cand string) bool { return usedVars[cand] },
				)
				usedVars[newVar] = true
				if newVar == vr.oldSKU {
					continue
				}
				updVarIDs = append(updVarIDs, vr.id)
				updOldSKUs = append(updOldSKUs, vr.oldSKU)
				updNewSKUs = append(updNewSKUs, newVar)
				out.VariantSKUsUpdated++
			}
		}

		if len(updVarIDs) > 0 {
			tmpSKUs := make([]string, len(updVarIDs))
			for i := range updVarIDs {
				tmpSKUs[i] = fmt.Sprintf("__TMP_VAR_%d__", i)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE product_variants pv
				SET sku = u.tmp_sku
				FROM unnest($2::uuid[], $3::text[]) AS u(var_id, tmp_sku)
				WHERE pv.merchant_id = $1 AND pv.id = u.var_id`,
				merchantID, updVarIDs, tmpSKUs); err != nil {
				return fmt.Errorf("stage variant skus: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE product_variants pv
				SET sku        = u.new_sku,
				    updated_at = now()
				FROM unnest($2::uuid[], $3::text[]) AS u(var_id, new_sku)
				WHERE pv.merchant_id = $1 AND pv.id = u.var_id`,
				merchantID, updVarIDs, updNewSKUs); err != nil {
				return fmt.Errorf("apply variant skus: %w", err)
			}
		}

		// Propagate internal_sku / master_sku while strictly preserving external_sku
		if _, err := tx.Exec(ctx, `
			UPDATE channel_product_mappings cpm
			SET internal_sku = pv.sku,
			    external_sku = COALESCE(NULLIF(cpm.external_sku, ''), cpm.internal_sku),
			    updated_at   = now()
			FROM product_variants pv
			WHERE cpm.merchant_id = $1
			  AND pv.id = cpm.variant_id
			  AND pv.merchant_id = cpm.merchant_id
			  AND cpm.internal_sku <> pv.sku`, merchantID); err != nil {
			return fmt.Errorf("propagate channel_product_mappings: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE channel_sku_mappings m
			SET master_sku = pv.sku,
			    updated_at = now()
			FROM product_variants pv
			WHERE m.merchant_id = $1
			  AND pv.id = m.master_variant_id
			  AND pv.merchant_id = m.merchant_id
			  AND m.master_sku <> pv.sku`, merchantID); err != nil {
			return fmt.Errorf("propagate channel_sku_mappings: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE order_items oi
			SET internal_sku = pv.sku
			FROM product_variants pv
			WHERE oi.merchant_id = $1
			  AND oi.variant_id = pv.id
			  AND pv.merchant_id = oi.merchant_id
			  AND oi.internal_sku <> pv.sku`, merchantID); err != nil {
			return fmt.Errorf("propagate order_items: %w", err)
		}

		if len(updOldSKUs) > 0 {
			_, _ = tx.Exec(ctx, `
				DELETE FROM inventory_snapshots s
				USING unnest($2::text[], $3::text[]) AS u(old_sku, new_sku)
				WHERE s.merchant_id = $1 AND s.internal_sku = u.old_sku
				  AND EXISTS (
				      SELECT 1 FROM inventory_snapshots s2
				      WHERE s2.merchant_id = $1 AND s2.internal_sku = u.new_sku AND s2.warehouse_code = s.warehouse_code
				  )`, merchantID, updOldSKUs, updNewSKUs)
			_, _ = tx.Exec(ctx, `
				UPDATE inventory_snapshots s
				SET internal_sku = u.new_sku
				FROM unnest($2::text[], $3::text[]) AS u(old_sku, new_sku)
				WHERE s.merchant_id = $1 AND s.internal_sku = u.old_sku`, merchantID, updOldSKUs, updNewSKUs)

			_, _ = tx.Exec(ctx, `
				DELETE FROM inventory_sync_states s
				USING unnest($2::text[], $3::text[]) AS u(old_sku, new_sku)
				WHERE s.merchant_id = $1 AND s.internal_sku = u.old_sku
				  AND EXISTS (
				      SELECT 1 FROM inventory_sync_states s2
				      WHERE s2.channel_id = s.channel_id AND s2.internal_sku = u.new_sku AND s2.warehouse_code = s.warehouse_code
				  )`, merchantID, updOldSKUs, updNewSKUs)
			_, _ = tx.Exec(ctx, `
				UPDATE inventory_sync_states s
				SET internal_sku = u.new_sku
				FROM unnest($2::text[], $3::text[]) AS u(old_sku, new_sku)
				WHERE s.merchant_id = $1 AND s.internal_sku = u.old_sku`, merchantID, updOldSKUs, updNewSKUs)
		}

		return nil
	})
	return out, err
}

// BulkUpdateVariantCostPrices sets HPP from the product pages. It goes through
// the HPP manager (applyCost) so every change is in the HPP history.
func (s *StockStore) BulkUpdateVariantCostPrices(ctx context.Context, merchantID string, items []repositories.VariantCostPriceUpdate) (repositories.VariantCostPriceResult, error) {
	out := repositories.VariantCostPriceResult{NotFound: []string{}}
	if len(items) == 0 {
		return out, nil
	}
	updates := make([]repositories.CostUpdate, 0, len(items))
	for _, it := range items {
		if it.CostPrice < 0 {
			continue
		}
		updates = append(updates, repositories.CostUpdate{
			VariantID: it.VariantID, SKU: it.SKU, ParentSKU: it.ParentSKU, Cost: it.CostPrice,
		})
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		storeUUIDs, err := resolveCostStoreUUIDs(ctx, tx, merchantID, repositories.CostStoreRefsFrom(ctx))
		if err != nil {
			return err
		}
		res, err := updateCostsInTx(ctx, tx, merchantID, storeUUIDs, updates, costChange{
			source: repositories.CostSourceManual, note: "Diubah dari halaman Produk",
		})
		// Unchanged rows still count as found and applied, as before.
		out.Updated, out.NotFound = res.Updated+res.Unchanged, res.NotFound
		return err
	})
	return out, err
}
