package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/domain/costing"
	"sentrix/api/internal/ports/repositories"
)

//go:embed cost_management_0032.sql
var costManagementSchema string

// EnsureCostManagementSchema applies migration 0032 (idempotent).
func EnsureCostManagementSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, costManagementSchema)
	return err
}

// CostStore determines and records HPP (product_variants.cost_price). Every
// change goes through applyCost, which locks the variant and writes one
// variant_cost_history row, whatever its source (manual edit, import, goods
// receipt, last purchase).
type CostStore struct {
	pool *pgxpool.Pool
}

func NewCostStore(pool *pgxpool.Pool) *CostStore {
	return &CostStore{pool: pool}
}

// costChange describes why an HPP changes.
type costChange struct {
	source, refType, refID, note, actorID string
	qty, stockBefore                      *int
	unitPurchaseCost                      *float64
}

// lockVariantCost locks the variant row and returns its current HPP.
func lockVariantCost(ctx context.Context, tx pgx.Tx, merchantID, variantID string) (float64, error) {
	var cost float64
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(cost_price, 0)::float8 FROM product_variants
		WHERE id = $1::uuid AND merchant_id = $2 FOR UPDATE`, variantID, merchantID).Scan(&cost)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, repositories.ErrNotFound
	}
	return cost, err
}

// applyCost sets the variant's HPP and records the change; it reports false
// when the HPP is already that value.
func applyCost(ctx context.Context, tx pgx.Tx, merchantID, variantID string, newCost float64, ch costChange) (bool, error) {
	newCost = costing.Round(newCost)
	old, err := lockVariantCost(ctx, tx, merchantID, variantID)
	if err != nil {
		return false, err
	}
	if math.Abs(old-newCost) < 0.005 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE product_variants
		SET cost_price = $3::numeric(15,2),
		    attributes = jsonb_set(COALESCE(attributes, '{}'::jsonb), '{cost_price}', to_jsonb(($3::numeric(15,2))::text), true),
		    cost_source = $4, cost_updated_at = now(), updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2`, variantID, merchantID, newCost, ch.source); err != nil {
		return false, fmt.Errorf("update hpp: %w", err)
	}
	id, err := newUUID()
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO variant_cost_history
		    (id, merchant_id, variant_id, old_cost, new_cost, source, reference_type, reference_id,
		     qty, unit_purchase_cost, stock_before, note, actor_id)
		VALUES ($1, $2, $3::uuid, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), $9, $10, $11, NULLIF($12, ''), NULLIF($13, '')::uuid)`,
		id, merchantID, variantID, old, newCost, ch.source, ch.refType, truncateStr(ch.refID, 100),
		ch.qty, ch.unitPurchaseCost, ch.stockBefore, truncateStr(ch.note, 500), ch.actorID); err != nil {
		return false, fmt.Errorf("record hpp history: %w", err)
	}
	return true, nil
}

// resolveCostStoreUUIDs resolves Seller Store IDs or store_codes into validated Store UUIDs
// belonging to merchantID. Empty storeRefs returns an empty slice (meaning "Semua Store").
// Non-empty storeRefs that match no active store return a sentinel UUID so queries safely return 0 rows.
func resolveCostStoreUUIDs(ctx context.Context, q querier, merchantID string, storeRefs []string) ([]string, error) {
	if len(storeRefs) == 0 {
		return []string{}, nil
	}
	cleaned := make([]string, 0, len(storeRefs))
	upper := make([]string, 0, len(storeRefs))
	for _, r := range storeRefs {
		t := strings.TrimSpace(r)
		if t != "" && !strings.EqualFold(t, "ALL") {
			cleaned = append(cleaned, t)
			upper = append(upper, strings.ToUpper(t))
		}
	}
	if len(cleaned) == 0 {
		return []string{}, nil
	}
	rows, err := q.Query(ctx, `
		SELECT id::text
		FROM seller_stores
		WHERE seller_id = $1
		  AND (id::text = ANY($2::text[]) OR upper(store_code) = ANY($3::text[]))`,
		merchantID, cleaned, upper)
	if err != nil {
		return nil, fmt.Errorf("resolve seller store scope: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []string{"00000000-0000-0000-0000-000000000000"}, nil
	}
	return ids, nil
}

// variantInStoreScopeSQL filters product_variants pv (with pv.merchant_id and pv.product_id)
// to variants associated with any Seller Store in storeArrayParam (e.g. "$6::uuid[]") via
// SKU mappings, channel listings, store Purchase Orders, or store Orders.
// Uses an un-correlated UNION ALL set (QR-01) so PostgreSQL builds a single Hash Semi Join
// instead of running 4 correlated EXISTS scans per variant row.
func variantInStoreScopeSQL(storeArrayParam string) string {
	return `(cardinality(` + storeArrayParam + `) = 0
	      OR pv.id IN (
	          SELECT m.master_variant_id
	          FROM channel_sku_mappings m
	          JOIN channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
	          WHERE m.merchant_id = $1
	            AND m.master_variant_id IS NOT NULL
	            AND ca.seller_store_id = ANY(` + storeArrayParam + `)
	          UNION ALL
	          SELECT pv2.id
	          FROM channel_sku_mappings m
	          JOIN channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
	          JOIN product_variants pv2 ON pv2.merchant_id = m.merchant_id AND pv2.product_id = m.master_product_id
	          WHERE m.merchant_id = $1
	            AND m.master_variant_id IS NULL
	            AND m.master_product_id IS NOT NULL
	            AND ca.seller_store_id = ANY(` + storeArrayParam + `)
	          UNION ALL
	          SELECT pv3.id
	          FROM channel_products cp
	          JOIN channel_accounts ca ON ca.id = cp.channel_account_id AND ca.merchant_id = cp.merchant_id
	          JOIN product_variants pv3 ON pv3.merchant_id = cp.merchant_id AND pv3.product_id = cp.master_product_id
	          WHERE cp.merchant_id = $1
	            AND cp.master_product_id IS NOT NULL
	            AND ca.seller_store_id = ANY(` + storeArrayParam + `)
	          UNION ALL
	          SELECT poi.variant_id
	          FROM purchase_order_items poi
	          JOIN purchase_orders po ON po.id = poi.po_id AND po.merchant_id = poi.merchant_id
	          WHERE po.merchant_id = $1
	            AND po.seller_store_id = ANY(` + storeArrayParam + `)
	          UNION ALL
	          SELECT oi.variant_id
	          FROM order_items oi
	          JOIN orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
	          WHERE o.merchant_id = $1
	            AND oi.variant_id IS NOT NULL
	            AND o.seller_store_id = ANY(` + storeArrayParam + `)
	          UNION ALL
	          SELECT pv4.id
	          FROM order_items oi
	          JOIN orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
	          JOIN product_variants pv4 ON pv4.merchant_id = oi.merchant_id AND pv4.sku = oi.internal_sku
	          WHERE o.merchant_id = $1
	            AND oi.variant_id IS NULL
	            AND o.seller_store_id = ANY(` + storeArrayParam + `)
	      ))`
}

// lastPurchaseScopedSQL returns the latest posted receipt of variant pv.id, scoped to
// storeArrayParam (including store-neutral/general PO receipts) when a Store is selected.
func lastPurchaseScopedSQL(storeArrayParam string) string {
	return `
	LEFT JOIN LATERAL (
	    SELECT COALESCE(gi.landed_unit_cost, poi.unit_cost)::float8 AS unit_cost, g.posted_at, g.grn_number, sp.name AS supplier
	    FROM goods_receiving_items gi
	    JOIN goods_receivings g ON g.id = gi.grn_id AND g.merchant_id = gi.merchant_id AND g.status = 'POSTED'
	    JOIN purchase_order_items poi ON poi.id = gi.po_item_id AND poi.merchant_id = gi.merchant_id
	    LEFT JOIN purchase_orders po ON po.id = poi.po_id AND po.merchant_id = poi.merchant_id
	    LEFT JOIN suppliers sp ON sp.id = g.supplier_id AND sp.merchant_id = g.merchant_id
	    WHERE gi.merchant_id = pv.merchant_id AND gi.variant_id = pv.id
	      AND gi.current_received_qty - gi.damaged_qty - gi.rejected_qty > 0
	      AND (cardinality(` + storeArrayParam + `) = 0
	           OR COALESCE(g.seller_store_id, po.seller_store_id) IS NULL
	           OR COALESCE(g.seller_store_id, po.seller_store_id) = ANY(` + storeArrayParam + `))
	    ORDER BY CASE WHEN cardinality(` + storeArrayParam + `) > 0
	                   AND COALESCE(g.seller_store_id, po.seller_store_id) = ANY(` + storeArrayParam + `)
	                  THEN 0 ELSE 1 END,
	             g.posted_at DESC NULLS LAST, g.created_at DESC
	    LIMIT 1) lp ON true`
}

// resolveCostTargets returns the variants an update targets, respecting storeUUIDs if non-empty.
func resolveCostTargets(ctx context.Context, tx pgx.Tx, merchantID string, storeUUIDs []string, u repositories.CostUpdate) ([]string, error) {
	collect := func(sql string, arg string) ([]string, error) {
		rows, err := tx.Query(ctx, sql, merchantID, arg, storeUUIDs)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[string])
	}
	storeCond := ` AND ` + variantInStoreScopeSQL("$3::uuid[]")
	byParent := `
		SELECT pv.id::text FROM product_variants pv
		JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		WHERE pv.merchant_id = $1 AND upper(trim(p.internal_sku)) = upper(trim($2)) AND pv.status <> 'ARCHIVED'` + storeCond
	switch {
	case strings.TrimSpace(u.VariantID) != "":
		return collect(`SELECT pv.id::text FROM product_variants pv WHERE pv.merchant_id = $1 AND pv.id::text = $2`+storeCond, strings.TrimSpace(u.VariantID))
	case strings.TrimSpace(u.ParentSKU) != "":
		return collect(byParent, u.ParentSKU)
	case strings.TrimSpace(u.SKU) != "":
		ids, err := collect(`SELECT pv.id::text FROM product_variants pv WHERE pv.merchant_id = $1 AND upper(trim(pv.sku)) = upper(trim($2))`+storeCond, u.SKU)
		if err != nil || len(ids) > 0 {
			return ids, err
		}
		return collect(byParent, u.SKU) // a parent SKU in the SKU column
	}
	return nil, nil
}

// updateCostsInTx applies a batch of HPP updates inside tx.
func updateCostsInTx(ctx context.Context, tx pgx.Tx, merchantID string, storeUUIDs []string, items []repositories.CostUpdate, ch costChange) (repositories.CostUpdateResult, error) {
	out := repositories.CostUpdateResult{NotFound: []string{}}
	for _, u := range items {
		ids, err := resolveCostTargets(ctx, tx, merchantID, storeUUIDs, u)
		if err != nil {
			return out, err
		}
		if len(ids) == 0 {
			label := strings.TrimSpace(u.SKU)
			if label == "" {
				label = strings.TrimSpace(u.ParentSKU)
			}
			if label == "" {
				label = strings.TrimSpace(u.VariantID)
			}
			out.NotFound = append(out.NotFound, label)
			continue
		}
		for _, id := range ids {
			changed, err := applyCost(ctx, tx, merchantID, id, u.Cost, ch)
			if err != nil {
				return out, err
			}
			if changed {
				out.Updated++
			} else {
				out.Unchanged++
			}
		}
	}
	return out, nil
}

func (s *CostStore) UpdateCosts(ctx context.Context, merchantID string, items []repositories.CostUpdate, source, note, actorID string) (repositories.CostUpdateResult, error) {
	var out repositories.CostUpdateResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		storeUUIDs, err := resolveCostStoreUUIDs(ctx, tx, merchantID, repositories.CostStoreRefsFrom(ctx))
		if err != nil {
			return err
		}
		out, err = updateCostsInTx(ctx, tx, merchantID, storeUUIDs, items, costChange{source: source, note: note, actorID: actorID})
		return err
	})
	return out, err
}

func getCostSettings(ctx context.Context, q querier, merchantID string) (costing.Settings, error) {
	s := costing.DefaultSettings()
	var method string
	err := q.QueryRow(ctx, `SELECT method, include_tax, include_shipping FROM cost_settings WHERE merchant_id = $1`, merchantID).
		Scan(&method, &s.IncludeTax, &s.IncludeShipping)
	if errors.Is(err, pgx.ErrNoRows) {
		return costing.DefaultSettings(), nil
	}
	s.Method = costing.Method(method)
	return s, err
}

func (s *CostStore) GetCostSettings(ctx context.Context, merchantID string) (costing.Settings, error) {
	return getCostSettings(ctx, s.pool, merchantID)
}

func (s *CostStore) SaveCostSettings(ctx context.Context, merchantID string, set costing.Settings, actorID string) (costing.Settings, error) {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO cost_settings (merchant_id, method, include_tax, include_shipping, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, now())
		ON CONFLICT (merchant_id) DO UPDATE SET
		    method = EXCLUDED.method, include_tax = EXCLUDED.include_tax,
		    include_shipping = EXCLUDED.include_shipping, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		merchantID, string(set.Method), set.IncludeTax, set.IncludeShipping, actorID)
	if err != nil {
		return set, err
	}
	return getCostSettings(ctx, s.pool, merchantID)
}

func (s *CostStore) ListCosts(ctx context.Context, merchantID string, f repositories.CostFilter) (repositories.CostPage, error) {
	page := repositories.CostPage{Items: []repositories.CostRow{}, Categories: []string{}}
	refs := f.StoreRefs
	if len(refs) == 0 {
		refs = repositories.CostStoreRefsFrom(ctx)
	}
	storeUUIDs, err := resolveCostStoreUUIDs(ctx, s.pool, merchantID, refs)
	if err != nil {
		return page, err
	}
	productIDs := f.ProductIDs
	if productIDs == nil {
		productIDs = []string{}
	}
	order := map[string]string{
		"SKU":     "sku ASC",
		"ON_HAND": "on_hand DESC, sku",
		"COST":    "cost DESC, sku",
		"UPDATED": "cost_updated_at DESC NULLS LAST, sku",
	}[f.Sort]
	if order == "" {
		order = "stock_value DESC, on_hand DESC, sku"
	}
	statusCond := map[string]string{
		"MISSING":         "cost = 0",
		"SET":             "cost > 0",
		"DEVIATION":       "cost > 0 AND last_cost > 0 AND abs(cost - last_cost) / last_cost > 0.10",
		"NEGATIVE_MARGIN": "cost > 0 AND price > 0 AND cost > price",
	}[f.Status]
	if statusCond == "" {
		statusCond = "true"
	}
	rows, err := s.pool.Query(ctx, `
		WITH stock AS (
		    SELECT variant_id, SUM(on_hand)::int AS on_hand
		    FROM inventory_balances
		    WHERE merchant_id = $1
		      AND (seller_store_id IS NULL OR (cardinality($6::uuid[]) > 0 AND seller_store_id = ANY($6::uuid[])))
		    GROUP BY variant_id
		), base AS (
		    SELECT pv.id::text AS variant_id, pv.sku, COALESCE(p.internal_sku, '') AS parent_sku,
		           COALESCE(p.name, '') AS product_name,
		           COALESCE(NULLIF(pv.variant_name, ''), pv.attributes->>'variation', '') AS variant_name,
		           COALESCE(NULLIF(pv.image_url, ''), NULLIF(p.image_url, ''), '') AS image_url,
		           COALESCE(p.category, '') AS category, COALESCE(st.on_hand, 0) AS on_hand,
		           COALESCE(pv.cost_price, 0)::float8 AS cost, COALESCE(pv.cost_source, '') AS cost_source,
		           pv.cost_updated_at, COALESCE(pv.selling_price, 0)::float8 AS price,
		           COALESCE(lp.unit_cost, 0) AS last_cost, lp.posted_at, COALESCE(lp.grn_number, '') AS grn,
		           COALESCE(lp.supplier, '') AS supplier,
		           (GREATEST(COALESCE(st.on_hand, 0), 0) * COALESCE(pv.cost_price, 0))::float8 AS stock_value
		    FROM product_variants pv
		    JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		    LEFT JOIN stock st ON st.variant_id = pv.id
		    `+lastPurchaseScopedSQL("$6::uuid[]")+`
		    WHERE pv.merchant_id = $1
		      AND p.status <> 'ARCHIVED' AND pv.status <> 'ARCHIVED' -- deleted products are not costed
		      AND `+variantInStoreScopeSQL("$6::uuid[]")+`
		      AND ($2::text = '' OR pv.sku ILIKE '%' || $2::text || '%' OR p.internal_sku ILIKE '%' || $2::text || '%'
		           OR p.name ILIKE '%' || $2::text || '%')
		      AND ($3::text = '' OR p.category = $3::text)
		      AND (cardinality($7::uuid[]) = 0 OR p.id = ANY($7::uuid[]))
		)
		SELECT variant_id, sku, parent_sku, product_name, variant_name, image_url, category, on_hand, cost, cost_source,
		       cost_updated_at, price, last_cost, posted_at, grn, supplier, stock_value, count(*) OVER ()
		FROM base
		WHERE `+statusCond+`
		ORDER BY `+order+`
		LIMIT $4 OFFSET $5`,
		merchantID, strings.TrimSpace(f.Search), f.Category, f.Limit, f.Offset, storeUUIDs, productIDs)
	if err != nil {
		return page, fmt.Errorf("query costs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			r        repositories.CostRow
			lastCost float64
		)
		if err := rows.Scan(&r.VariantID, &r.SKU, &r.ParentSKU, &r.ProductName, &r.VariantName, &r.ImageURL, &r.Category, &r.OnHand,
			&r.Cost, &r.CostSource, &r.CostUpdatedAt, &r.SellingPrice, &lastCost, &r.LastPurchaseAt, &r.LastGRN,
			&r.LastSupplier, &r.StockValue, &page.Total); err != nil {
			return page, fmt.Errorf("scan cost row: %w", err)
		}
		if lastCost > 0 {
			r.LastPurchaseCost = &lastCost
		}
		if r.SellingPrice > 0 && r.Cost > 0 {
			m := costing.Round((r.SellingPrice - r.Cost) / r.SellingPrice * 100)
			r.MarginPct = &m
		}
		page.Items = append(page.Items, r)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}

	if err := s.pool.QueryRow(ctx, `
		WITH stock AS (
		    SELECT variant_id, SUM(on_hand)::int AS on_hand
		    FROM inventory_balances
		    WHERE merchant_id = $1
		      AND (seller_store_id IS NULL OR (cardinality($2::uuid[]) > 0 AND seller_store_id = ANY($2::uuid[])))
		    GROUP BY variant_id
		)
		SELECT count(*)::int,
		       (count(*) FILTER (WHERE COALESCE(pv.cost_price, 0) > 0))::int,
		       (count(*) FILTER (WHERE COALESCE(pv.cost_price, 0) = 0))::int,
		       (count(*) FILTER (WHERE COALESCE(pv.cost_price, 0) = 0 AND COALESCE(st.on_hand, 0) > 0))::int,
		       COALESCE(SUM(GREATEST(COALESCE(st.on_hand, 0), 0) * COALESCE(pv.cost_price, 0)), 0)::float8,
		       (SELECT count(DISTINCT h.variant_id)::int
		        FROM variant_cost_history h
		        JOIN product_variants pv ON pv.id = h.variant_id AND pv.merchant_id = h.merchant_id
		        WHERE h.merchant_id = $1
		          AND h.created_at > now() - interval '30 days'
		          AND pv.status <> 'ARCHIVED'
		          AND (cardinality($3::uuid[]) = 0 OR pv.product_id = ANY($3::uuid[]))
		          AND `+variantInStoreScopeSQL("$2::uuid[]")+`)
		FROM product_variants pv
		JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		LEFT JOIN stock st ON st.variant_id = pv.id
		WHERE pv.merchant_id = $1
		  AND p.status <> 'ARCHIVED' AND pv.status <> 'ARCHIVED'
		  AND (cardinality($3::uuid[]) = 0 OR p.id = ANY($3::uuid[]))
		  AND `+variantInStoreScopeSQL("$2::uuid[]"), merchantID, storeUUIDs, productIDs).Scan(
		&page.Summary.TotalSKUs, &page.Summary.WithCost, &page.Summary.MissingCost,
		&page.Summary.MissingWithStock, &page.Summary.InventoryValue, &page.Summary.ChangedLast30d); err != nil {
		return page, fmt.Errorf("cost summary: %w", err)
	}
	crow, err := s.pool.Query(ctx, `
		SELECT DISTINCT p.category
		FROM products p
		WHERE p.merchant_id = $1
		  AND p.status <> 'ARCHIVED'
		  AND COALESCE(p.category, '') <> ''
		  AND EXISTS (
		      SELECT 1 FROM product_variants pv
		      WHERE pv.product_id = p.id AND pv.merchant_id = p.merchant_id AND pv.status <> 'ARCHIVED'
		        AND `+variantInStoreScopeSQL("$2::uuid[]")+`
		  )
		ORDER BY 1`, merchantID, storeUUIDs)
	if err != nil {
		return page, err
	}
	if page.Categories, err = pgx.CollectRows(crow, pgx.RowTo[string]); err != nil {
		return page, err
	}
	return page, nil
}

func (s *CostStore) ApplyLastPurchaseCosts(ctx context.Context, merchantID string, variantIDs []string, actorID string) (repositories.CostUpdateResult, error) {
	out := repositories.CostUpdateResult{NotFound: []string{}}
	if variantIDs == nil {
		variantIDs = []string{} // NULL would match nothing
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		storeUUIDs, err := resolveCostStoreUUIDs(ctx, tx, merchantID, repositories.CostStoreRefsFrom(ctx))
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT pv.id::text, pv.sku, lp.unit_cost, lp.grn_number
			FROM product_variants pv
			`+lastPurchaseScopedSQL("$3::uuid[]")+`
			WHERE pv.merchant_id = $1
			  AND `+variantInStoreScopeSQL("$3::uuid[]")+`
			  AND (cardinality($2::uuid[]) > 0 AND pv.id = ANY($2::uuid[])
			       OR cardinality($2::uuid[]) = 0 AND COALESCE(pv.cost_price, 0) = 0 AND pv.status <> 'ARCHIVED')
			ORDER BY pv.sku`, merchantID, variantIDs, storeUUIDs)
		if err != nil {
			return err
		}
		type cand struct {
			id, sku, grn string
			cost         *float64
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (cand, error) {
			var c cand
			var grn *string
			err := r.Scan(&c.id, &c.sku, &c.cost, &grn)
			if grn != nil {
				c.grn = *grn
			}
			return c, err
		})
		if err != nil {
			return err
		}
		for _, c := range list {
			if c.cost == nil || *c.cost <= 0 {
				out.NotFound = append(out.NotFound, c.sku) // no purchase yet
				continue
			}
			changed, err := applyCost(ctx, tx, merchantID, c.id, *c.cost, costChange{
				source: repositories.CostSourceLastPurchase, refType: "GOODS_RECEIVING", refID: c.grn,
				unitPurchaseCost: c.cost, actorID: actorID, note: "HPP diambil dari harga beli terakhir",
			})
			if err != nil {
				return err
			}
			if changed {
				out.Updated++
			} else {
				out.Unchanged++
			}
		}
		return nil
	})
	return out, err
}

func (s *CostStore) ListCostHistory(ctx context.Context, merchantID, variantID string, limit int) ([]repositories.CostHistoryRow, error) {
	storeUUIDs, err := resolveCostStoreUUIDs(ctx, s.pool, merchantID, repositories.CostStoreRefsFrom(ctx))
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT h.id::text, h.variant_id::text, pv.sku, COALESCE(p.name, ''), h.old_cost::float8, h.new_cost::float8,
		       h.source, COALESCE(h.reference_type, ''), COALESCE(h.reference_id, ''), h.qty,
		       h.unit_purchase_cost::float8, h.stock_before, COALESCE(h.note, ''), COALESCE(u.email, ''), h.created_at
		FROM variant_cost_history h
		JOIN product_variants pv ON pv.id = h.variant_id AND pv.merchant_id = h.merchant_id
		LEFT JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		LEFT JOIN users u ON u.id = h.actor_id
		WHERE h.merchant_id = $1
		  AND ($2::text = '' OR h.variant_id::text = $2::text)
		  AND `+variantInStoreScopeSQL("$4::uuid[]")+`
		ORDER BY h.created_at DESC, h.id DESC
		LIMIT $3`, merchantID, variantID, limit, storeUUIDs)
	if err != nil {
		return nil, fmt.Errorf("query hpp history: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (repositories.CostHistoryRow, error) {
		var h repositories.CostHistoryRow
		return h, r.Scan(&h.ID, &h.VariantID, &h.SKU, &h.ProductName, &h.OldCost, &h.NewCost, &h.Source,
			&h.ReferenceType, &h.ReferenceID, &h.Qty, &h.UnitPurchaseCost, &h.StockBefore, &h.Note, &h.Actor, &h.CreatedAt)
	})
	if out == nil {
		out = []repositories.CostHistoryRow{}
	}
	return out, err
}

// normalizeProductName compares product names case- and space-insensitively.
func normalizeProductName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// ApplyCostToAll sets one HPP on several SKUs of the same product. SKUs of
// products with different names are refused: one cost for different goods is
// almost always a mistake.
func (s *CostStore) ApplyCostToAll(ctx context.Context, merchantID string, in repositories.ApplyAllInput) (repositories.ApplyAllResult, error) {
	out := repositories.ApplyAllResult{CostUpdateResult: repositories.CostUpdateResult{NotFound: []string{}}}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		storeUUIDs, err := resolveCostStoreUUIDs(ctx, tx, merchantID, repositories.CostStoreRefsFrom(ctx))
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT pv.id::text, p.id::text, COALESCE(p.name, '')
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
			WHERE pv.merchant_id = $1
			  AND pv.id = ANY($2::uuid[])
			  AND `+variantInStoreScopeSQL("$3::uuid[]"), merchantID, in.VariantIDs, storeUUIDs)
		if err != nil {
			return err
		}
		type ref struct{ variantID, productID, name string }
		refs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ref, error) {
			var x ref
			return x, r.Scan(&x.variantID, &x.productID, &x.name)
		})
		if err != nil {
			return err
		}
		if len(refs) == 0 {
			return fmt.Errorf("%w: SKU", repositories.ErrNotFound)
		}
		names := map[string]string{} // normalized -> as written
		var order []string
		productIDs := map[string]bool{}
		for _, r := range refs {
			key := normalizeProductName(r.name)
			if _, ok := names[key]; !ok {
				names[key] = r.name
				order = append(order, r.name)
			}
			productIDs[r.productID] = true
		}
		if len(names) > 1 {
			if len(order) > 5 {
				order = append(order[:5], "…")
			}
			return fmt.Errorf("%w: HPP hanya bisa diterapkan ke SKU dengan nama produk yang sama; yang dipilih berasal dari %d produk berbeda (%s)",
				repositories.ErrPrecondition, len(names), strings.Join(order, ", "))
		}
		out.ProductName = refs[0].name

		targets := make([]string, 0, len(refs))
		if in.Scope == "PRODUCT" {
			ids := make([]string, 0, len(productIDs))
			for id := range productIDs {
				ids = append(ids, id)
			}
			rows, err := tx.Query(ctx, `
				SELECT pv.id::text FROM product_variants pv
				WHERE pv.merchant_id = $1
				  AND pv.product_id = ANY($2::uuid[])
				  AND pv.status <> 'ARCHIVED'
				  AND `+variantInStoreScopeSQL("$3::uuid[]")+`
				ORDER BY pv.sku`, merchantID, ids, storeUUIDs)
			if err != nil {
				return err
			}
			if targets, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
				return err
			}
		} else {
			for _, r := range refs {
				targets = append(targets, r.variantID)
			}
		}
		out.Variants = len(targets)
		note := in.Note
		if note == "" {
			note = "Terapkan semua · " + out.ProductName
		}
		for _, id := range targets {
			changed, err := applyCost(ctx, tx, merchantID, id, in.Cost, costChange{
				source: repositories.CostSourceManual, note: note, actorID: in.ActorID,
			})
			if err != nil {
				return err
			}
			if changed {
				out.Updated++
			} else {
				out.Unchanged++
			}
		}
		return nil
	})
	return out, err
}

// receiptCost is one goods receipt line for HPP purposes.
type receiptCost struct {
	poItemID, variantID string
	acceptedQty         int
}

// applyReceiptCosts runs inside the goods receipt transaction, before the
// receipt is posted to the ledger: it computes each line's landed unit cost
// and, per the merchant's method, the new HPP of the SKU from the stock it
// had before the receipt. It returns the landed cost per PO item.
func applyReceiptCosts(ctx context.Context, tx pgx.Tx, merchantID, poID, grnNumber, actorID string, lines []receiptCost) (map[string]float64, error) {
	landed := map[string]float64{}
	if len(lines) == 0 {
		return landed, nil
	}
	set, err := getCostSettings(ctx, tx, merchantID)
	if err != nil {
		return nil, err
	}
	var subtotal, discount, tax, shipping float64
	if err := tx.QueryRow(ctx, `
		SELECT subtotal::float8, discount_amount::float8, tax_amount::float8, shipping_cost::float8
		FROM purchase_orders WHERE id = $1::uuid AND merchant_id = $2`, poID, merchantID).
		Scan(&subtotal, &discount, &tax, &shipping); err != nil {
		return nil, fmt.Errorf("read po totals: %w", err)
	}
	// Additional PO costs in HPP (import / local shipping …) are spread over
	// the lines by value, like the PO shipping.
	extra, err := extraLandedCosts(ctx, tx, merchantID, poID)
	if err != nil {
		return nil, err
	}
	source := repositories.CostSourceGRNAverage
	if set.Method == costing.LastPurchase {
		source = repositories.CostSourceGRNLast
	}
	for _, l := range lines {
		var unitPrice float64
		if err := tx.QueryRow(ctx, `SELECT unit_cost::float8 FROM purchase_order_items WHERE id = $1::uuid AND merchant_id = $2`,
			l.poItemID, merchantID).Scan(&unitPrice); err != nil {
			return nil, fmt.Errorf("read po item cost: %w", err)
		}
		unit := costing.LandedUnitCost(unitPrice, subtotal, discount, tax, shipping, set)
		if extra > 0 && subtotal > 0 {
			unit = costing.Round(unit + extra*unitPrice/subtotal)
		}
		landed[l.poItemID] = unit
		if set.Method == costing.Manual || l.acceptedQty <= 0 {
			continue
		}
		old, err := lockVariantCost(ctx, tx, merchantID, l.variantID)
		if err != nil {
			return nil, err
		}
		var stockBefore int
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(SUM(on_hand), 0)::int FROM inventory_balances
			WHERE merchant_id = $1 AND variant_id = $2::uuid AND seller_store_id IS NULL`, merchantID, l.variantID).Scan(&stockBefore); err != nil {
			return nil, err
		}
		next, changed := costing.NextCost(set.Method, stockBefore, old, l.acceptedQty, unit)
		if !changed {
			continue
		}
		qty, sb, u := l.acceptedQty, stockBefore, unit
		if _, err := applyCost(ctx, tx, merchantID, l.variantID, next, costChange{
			source: source, refType: "GOODS_RECEIVING", refID: grnNumber, actorID: actorID,
			qty: &qty, stockBefore: &sb, unitPurchaseCost: &u,
		}); err != nil {
			return nil, err
		}
	}
	return landed, nil
}
