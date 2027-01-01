package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/ports/repositories"
)

// StockOpnameStore runs physical stock counts. Counting never changes stock;
// approval posts each counted variance once as STOCK_COUNT_ADJUSTMENT through
// the Inventory Engine (postInTx), measured against on_hand at the moment the
// item was counted and applied to the current balance, so movements during the
// count (orders shipped, goods received) are kept.
type StockOpnameStore struct {
	pool *pgxpool.Pool
}

func NewStockOpnameStore(pool *pgxpool.Pool) *StockOpnameStore {
	return &StockOpnameStore{pool: pool}
}

// unitCostSQL is the unit cost of variant i.variant_id: the variant's cost
// price, else the active HPP of PROViO Insight, else 0.
const unitCostSQL = `COALESCE(
	    NULLIF((SELECT pv2.cost_price FROM product_variants pv2 WHERE pv2.id = i.variant_id AND pv2.merchant_id = i.merchant_id), 0),
	    (SELECT pc.cogs FROM insight.product_cost pc
	     WHERE pc.merchant_id = i.merchant_id AND pc.variant_id = i.variant_id AND pc.is_active
	     ORDER BY pc.updated_at DESC LIMIT 1),
	    0)::float8`

const opnameSummarySelect = `
	SELECT s.id::text, s.opname_no, s.warehouse_id::text, w.code, w.name, s.opname_type, s.status,
	       COALESCE(s.category_filter, ''), s.blind_count, COALESCE(s.notes, ''), COALESCE(s.decision_note, ''),
	       COALESCE(uc.email, ''), COALESCE(us.email, ''), COALESCE(ua.email, ''),
	       s.started_at, s.submitted_at, s.completed_at,
	       COALESCE(a.total, 0), COALESCE(a.counted, 0), COALESCE(a.var_items, 0),
	       COALESCE(a.surplus, 0), COALESCE(a.shortage, 0), COALESCE(a.value, 0), COALESCE(a.missing_cost, 0)
	FROM stock_opnames s
	JOIN warehouses w ON w.id = s.warehouse_id AND w.merchant_id = s.merchant_id
	LEFT JOIN users uc ON uc.id = s.created_by
	LEFT JOIN users us ON us.id = s.submitted_by
	LEFT JOIN users ua ON ua.id = s.approved_by
	LEFT JOIN LATERAL (
	    SELECT count(*)::int AS total, count(i.counted_qty)::int AS counted,
	           (count(*) FILTER (WHERE i.variance_qty <> 0))::int AS var_items,
	           COALESCE(SUM(i.variance_qty) FILTER (WHERE i.variance_qty > 0), 0)::int AS surplus,
	           COALESCE(-SUM(i.variance_qty) FILTER (WHERE i.variance_qty < 0), 0)::int AS shortage,
	           COALESCE(SUM(i.variance_qty * c.cost), 0)::float8 AS value,
	           (count(*) FILTER (WHERE i.variance_qty <> 0 AND c.cost = 0))::int AS missing_cost
	    FROM stock_opname_items i
	    CROSS JOIN LATERAL (SELECT ` + unitCostSQL + ` AS cost) c
	    WHERE i.opname_id = s.id AND i.merchant_id = s.merchant_id AND __ITEM_SCOPE__) a ON true`

// opnameSummarySQL scopes the item totals to the request's stores (argument $arg, a text[]), so a
// one-store view counts only that store's SKUs. Writes still act on the whole session.
func opnameSummarySQL(arg int) string {
	return strings.Replace(opnameSummarySelect, "__ITEM_SCOPE__", skuInStoreScopeSQL("i.variant_id", "i.merchant_id", arg), 1)
}

func scanOpnameSummary(row pgx.Row) (repositories.OpnameSummary, error) {
	var o repositories.OpnameSummary
	err := row.Scan(&o.ID, &o.OpnameNo, &o.WarehouseID, &o.WarehouseCode, &o.WarehouseName, &o.Type, &o.Status,
		&o.CategoryFilter, &o.BlindCount, &o.Notes, &o.DecisionNote,
		&o.CreatedBy, &o.SubmittedBy, &o.ApprovedBy,
		&o.StartedAt, &o.SubmittedAt, &o.CompletedAt,
		&o.TotalItems, &o.CountedItems, &o.VarianceItems,
		&o.SurplusUnits, &o.ShortageUnits, &o.VarianceValue, &o.MissingCostSKUs)
	return o, err
}

const opnameItemSelect = `
	SELECT i.id::text, i.variant_id::text, pv.sku, COALESCE(NULLIF(pv.barcode, ''), p.barcode, ''),
	       COALESCE(p.name, ''), COALESCE(NULLIF(pv.variant_name, ''), pv.attributes->>'variation', ''),
	       COALESCE(p.category, ''), i.system_qty, i.system_qty_at_count, i.counted_qty, i.variance_qty,
	       ` + unitCostSQL + `, COALESCE(i.note, ''), COALESCE(u.email, ''), i.counted_at, i.adjusted_qty
	FROM stock_opname_items i
	JOIN product_variants pv ON pv.id = i.variant_id AND pv.merchant_id = i.merchant_id
	LEFT JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
	LEFT JOIN users u ON u.id = i.counted_by`

func scanOpnameItem(row pgx.Row) (repositories.OpnameItem, error) {
	var (
		it  repositories.OpnameItem
		sys int
	)
	err := row.Scan(&it.ID, &it.VariantID, &it.SKU, &it.Barcode, &it.ProductName, &it.VariantName, &it.Category,
		&sys, &it.SystemQtyAtCount, &it.CountedQty, &it.Variance, &it.CostPrice, &it.Note, &it.CountedBy,
		&it.CountedAt, &it.AdjustedQty)
	it.SystemQty = &sys
	return it, err
}

func (s *StockOpnameStore) summary(ctx context.Context, q querier, merchantID, id string) (repositories.OpnameSummary, error) {
	o, err := scanOpnameSummary(q.QueryRow(ctx, opnameSummarySQL(3)+` WHERE s.merchant_id = $1 AND s.id = $2::uuid`, merchantID, id, storeScopeArg(ctx)))
	if errors.Is(err, pgx.ErrNoRows) {
		return o, repositories.ErrNotFound
	}
	return o, err
}

func (s *StockOpnameStore) ListOpnames(ctx context.Context, merchantID, status string, limit int) ([]repositories.OpnameSummary, error) {
	rows, err := s.pool.Query(ctx, opnameSummarySQL(4)+`
		WHERE s.merchant_id = $1 AND ($2::text = '' OR s.status = $2::text)
		  AND (cardinality($4::text[]) = 0
		       OR NOT EXISTS (SELECT 1 FROM stock_opname_items si WHERE si.merchant_id = s.merchant_id AND si.opname_id = s.id)
		       OR EXISTS (SELECT 1 FROM stock_opname_items si WHERE si.merchant_id = s.merchant_id AND si.opname_id = s.id
		                  AND `+skuInStoreScopeSQL("si.variant_id", "si.merchant_id", 4)+`))
		ORDER BY s.status IN ('IN_PROGRESS', 'PENDING_APPROVAL') DESC, s.started_at DESC
		LIMIT $3`, merchantID, status, limit, storeScopeArg(ctx))
	if err != nil {
		return nil, fmt.Errorf("query opnames: %w", err)
	}
	defer rows.Close()
	out := []repositories.OpnameSummary{}
	for rows.Next() {
		o, err := scanOpnameSummary(rows)
		if err != nil {
			return nil, fmt.Errorf("scan opname: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *StockOpnameStore) ScopeCategories(ctx context.Context, merchantID, warehouseID string) ([]repositories.OpnameCategory, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.category, count(*)::int
		FROM inventory_balances b
		JOIN product_variants pv ON pv.id = b.variant_id AND pv.merchant_id = b.merchant_id
		JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		WHERE b.merchant_id = $1 AND b.warehouse_id = $2::uuid AND b.seller_store_id IS NULL
		  AND COALESCE(p.category, '') <> ''
		GROUP BY p.category
		ORDER BY count(*) DESC, p.category`, merchantID, warehouseID)
	if err != nil {
		return nil, fmt.Errorf("query opname categories: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (repositories.OpnameCategory, error) {
		var c repositories.OpnameCategory
		return c, r.Scan(&c.Name, &c.SKUs)
	})
}

// CreateOpname opens a counting session and snapshots the system quantity of
// every SKU in scope. A SKU already in an open session of the same warehouse
// is left out, so no variance can be posted twice.
func (s *StockOpnameStore) CreateOpname(ctx context.Context, merchantID string, in repositories.CreateOpnameInput) (repositories.OpnameSummary, error) {
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1::uuid AND merchant_id = $2 AND status = 'ACTIVE')`,
			in.WarehouseID, merchantID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: warehouse", repositories.ErrNotFound)
		}
		// Session numbers are sequential per merchant and month.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('stock-opname-no|' || $1::text))`, merchantID); err != nil {
			return err
		}
		var no string
		if err := tx.QueryRow(ctx, `
			WITH p AS (SELECT 'OPN-' || to_char(now() AT TIME ZONE 'Asia/Jakarta', 'YYYYMM') || '-' AS prefix)
			SELECT p.prefix || lpad((count(o.id) + 1)::text, 4, '0')
			FROM p LEFT JOIN stock_opnames o ON o.merchant_id = $1 AND o.opname_no LIKE p.prefix || '%'
			GROUP BY p.prefix`, merchantID).Scan(&no); err != nil {
			return err
		}
		var err error
		if id, err = newUUID(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_opnames
			    (id, merchant_id, opname_no, warehouse_id, opname_type, status, category_filter, blind_count, notes, created_by)
			VALUES ($1, $2, $3, $4::uuid, $5, 'IN_PROGRESS', NULLIF($6, ''), $7, NULLIF($8, ''), NULLIF($9, '')::uuid)`,
			id, merchantID, no, in.WarehouseID, in.Type, truncateStr(in.Category, 200), in.BlindCount,
			truncateStr(in.Notes, 500), in.ActorID); err != nil {
			return fmt.Errorf("insert opname: %w", err)
		}
		limit := in.SKULimit
		if in.Type != "CYCLE_COUNT" {
			limit = 1_000_000
		}
		variantIDs := in.VariantIDs
		if variantIDs == nil {
			variantIDs = []string{}
		}
		// Cycle count priority: SKUs that sell most (last 30 days of orders)
		// and were counted longest ago (never counted = 90 days) come first.
		tag, err := tx.Exec(ctx, `
			INSERT INTO stock_opname_items (id, merchant_id, opname_id, variant_id, system_qty)
			SELECT uuid_generate_v7(), $1, $2::uuid, c.variant_id, c.on_hand
			FROM (
			    SELECT pv.id AS variant_id, GREATEST(0, COALESCE(b.on_hand, 0)) AS on_hand
			    FROM product_variants pv
			    JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
			    LEFT JOIN inventory_balances b
			           ON b.variant_id = pv.id AND b.merchant_id = pv.merchant_id
			          AND b.warehouse_id = $3::uuid AND b.seller_store_id IS NULL
			    LEFT JOIN (
			        SELECT oi.variant_id, SUM(oi.quantity) AS sold
			        FROM order_items oi
			        JOIN orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			        WHERE oi.merchant_id = $1 AND oi.variant_id IS NOT NULL
			          AND o.order_status <> 'CANCELLED' AND o.order_date > now() - interval '30 days'
			        GROUP BY oi.variant_id) v ON v.variant_id = pv.id
			    LEFT JOIN LATERAL (
			        SELECT max(x.counted_at) AS last
			        FROM stock_opname_items x
			        JOIN stock_opnames xo ON xo.id = x.opname_id AND xo.merchant_id = x.merchant_id
			        WHERE x.merchant_id = $1 AND x.variant_id = pv.id AND xo.status = 'COMPLETED') lc ON true
			    WHERE pv.merchant_id = $1
			      AND ($4::text = '' OR p.category = $4::text)
			      AND (CASE WHEN $7::text = 'SPOT_CHECK' THEN pv.id = ANY($5::uuid[]) ELSE b.id IS NOT NULL END)
			      AND NOT EXISTS (
			          SELECT 1 FROM stock_opname_items x
			          JOIN stock_opnames xo ON xo.id = x.opname_id AND xo.merchant_id = x.merchant_id
			          WHERE x.merchant_id = $1 AND x.variant_id = pv.id AND xo.warehouse_id = $3::uuid
			            AND xo.id <> $2::uuid AND xo.status IN ('IN_PROGRESS', 'PENDING_APPROVAL'))
			    ORDER BY (COALESCE(v.sold, 0) + 1)
			             * LEAST(90, COALESCE(EXTRACT(epoch FROM now() - lc.last) / 86400, 90)) DESC,
			             COALESCE(b.on_hand, 0) DESC, pv.sku
			    LIMIT $6) c`,
			merchantID, id, in.WarehouseID, in.Category, variantIDs, limit, in.Type)
		if err != nil {
			return fmt.Errorf("snapshot opname items: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: no SKU in this scope (or every SKU is already in an open count of this warehouse)",
				repositories.ErrPrecondition)
		}
		return nil
	})
	if err != nil {
		return repositories.OpnameSummary{}, err
	}
	return s.summary(ctx, s.pool, merchantID, id)
}

func (s *StockOpnameStore) GetOpname(ctx context.Context, merchantID, opnameID string) (repositories.OpnameDetail, error) {
	sum, err := s.summary(ctx, s.pool, merchantID, opnameID)
	if err != nil {
		return repositories.OpnameDetail{}, err
	}
	rows, err := s.pool.Query(ctx, opnameItemSelect+`
		WHERE i.opname_id = $1::uuid AND i.merchant_id = $2
		  AND `+skuInStoreScopeSQL("i.variant_id", "i.merchant_id", 3)+`
		ORDER BY COALESCE(p.category, ''), pv.sku`, opnameID, merchantID, storeScopeArg(ctx))
	if err != nil {
		return repositories.OpnameDetail{}, fmt.Errorf("query opname items: %w", err)
	}
	defer rows.Close()
	d := repositories.OpnameDetail{OpnameSummary: sum, Items: []repositories.OpnameItem{}}
	for rows.Next() {
		it, err := scanOpnameItem(rows)
		if err != nil {
			return d, fmt.Errorf("scan opname item: %w", err)
		}
		d.Items = append(d.Items, it)
	}
	return d, rows.Err()
}

func (s *StockOpnameStore) OpnameState(ctx context.Context, merchantID, opnameID string) (bool, string, error) {
	var (
		blind  bool
		status string
	)
	err := s.pool.QueryRow(ctx, `SELECT blind_count, status FROM stock_opnames WHERE id = $1::uuid AND merchant_id = $2`,
		opnameID, merchantID).Scan(&blind, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", repositories.ErrNotFound
	}
	return blind, status, err
}

// lockOpname locks the session row and checks its status.
func lockOpname(ctx context.Context, tx pgx.Tx, merchantID, opnameID, mode string, allowed ...string) (warehouseID, opnameNo string, err error) {
	var status string
	err = tx.QueryRow(ctx, `
		SELECT status, warehouse_id::text, opname_no FROM stock_opnames
		WHERE id = $1::uuid AND merchant_id = $2 FOR `+mode, opnameID, merchantID).Scan(&status, &warehouseID, &opnameNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", repositories.ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	for _, a := range allowed {
		if status == a {
			return warehouseID, opnameNo, nil
		}
	}
	return "", "", fmt.Errorf("%w: the count is %s", repositories.ErrPrecondition, status)
}

// currentOnHand reads the variant's on_hand in the warehouse (0 when unstocked).
func currentOnHand(ctx context.Context, tx pgx.Tx, merchantID, warehouseID, variantID string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `
		SELECT COALESCE((SELECT on_hand FROM inventory_balances
		                 WHERE merchant_id = $1 AND warehouse_id = $2::uuid AND variant_id = $3::uuid AND seller_store_id IS NULL), 0)`,
		merchantID, warehouseID, variantID).Scan(&n)
	return n, err
}

func (s *StockOpnameStore) item(ctx context.Context, q querier, merchantID, itemID string) (repositories.OpnameItem, error) {
	it, err := scanOpnameItem(q.QueryRow(ctx, opnameItemSelect+` WHERE i.merchant_id = $1 AND i.id = $2::uuid`, merchantID, itemID))
	if errors.Is(err, pgx.ErrNoRows) {
		return it, repositories.ErrNotFound
	}
	return it, err
}

func (s *StockOpnameStore) CountItem(ctx context.Context, merchantID, opnameID, itemID string, counted *int, note, actorID string) (repositories.OpnameItem, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		warehouseID, _, err := lockOpname(ctx, tx, merchantID, opnameID, "SHARE", "IN_PROGRESS")
		if err != nil {
			return err
		}
		var variantID string
		if err := tx.QueryRow(ctx, `
			SELECT variant_id::text FROM stock_opname_items
			WHERE id = $1::uuid AND opname_id = $2::uuid AND merchant_id = $3 FOR UPDATE`,
			itemID, opnameID, merchantID).Scan(&variantID); errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		} else if err != nil {
			return err
		}
		if counted == nil {
			_, err := tx.Exec(ctx, `
				UPDATE stock_opname_items
				SET counted_qty = NULL, system_qty_at_count = NULL, counted_by = NULL, counted_at = NULL, note = NULLIF($2, '')
				WHERE id = $1::uuid`, itemID, truncateStr(note, 300))
			return err
		}
		onHand, err := currentOnHand(ctx, tx, merchantID, warehouseID, variantID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE stock_opname_items
			SET counted_qty = $2, system_qty_at_count = $3, counted_by = NULLIF($4, '')::uuid, counted_at = now(),
			    note = NULLIF($5, '')
			WHERE id = $1::uuid`, itemID, *counted, onHand, actorID, truncateStr(note, 300))
		return err
	})
	if err != nil {
		return repositories.OpnameItem{}, err
	}
	return s.item(ctx, s.pool, merchantID, itemID)
}

func (s *StockOpnameStore) ScanItem(ctx context.Context, merchantID, opnameID, code string, qty int, actorID string) (repositories.OpnameItem, bool, error) {
	var (
		itemID string
		added  bool
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		warehouseID, _, err := lockOpname(ctx, tx, merchantID, opnameID, "SHARE", "IN_PROGRESS")
		if err != nil {
			return err
		}
		var variantID string
		err = tx.QueryRow(ctx, `
			SELECT i.id::text, i.variant_id::text
			FROM stock_opname_items i
			JOIN product_variants pv ON pv.id = i.variant_id AND pv.merchant_id = i.merchant_id
			WHERE i.opname_id = $1::uuid AND i.merchant_id = $2 AND (upper(pv.sku) = upper($3) OR pv.barcode = $3)
			LIMIT 1 FOR UPDATE OF i`, opnameID, merchantID, code).Scan(&itemID, &variantID)
		if errors.Is(err, pgx.ErrNoRows) {
			// A SKU found on the shelf that the sheet did not list.
			if err := tx.QueryRow(ctx, `
				SELECT pv.id::text FROM product_variants pv
				WHERE pv.merchant_id = $1 AND (upper(pv.sku) = upper($2) OR pv.barcode = $2)
				ORDER BY upper(pv.sku) = upper($2) DESC LIMIT 1`, merchantID, code).Scan(&variantID); errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: no SKU or barcode %q", repositories.ErrNotFound, code)
			} else if err != nil {
				return err
			}
			var busy bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (
				    SELECT 1 FROM stock_opname_items x
				    JOIN stock_opnames xo ON xo.id = x.opname_id AND xo.merchant_id = x.merchant_id
				    WHERE x.merchant_id = $1 AND x.variant_id = $2::uuid AND xo.warehouse_id = $3::uuid
				      AND xo.id <> $4::uuid AND xo.status IN ('IN_PROGRESS', 'PENDING_APPROVAL'))`,
				merchantID, variantID, warehouseID, opnameID).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return fmt.Errorf("%w: %s is being counted in another open session of this warehouse", repositories.ErrPrecondition, code)
			}
			onHand, err := currentOnHand(ctx, tx, merchantID, warehouseID, variantID)
			if err != nil {
				return err
			}
			if itemID, err = newUUID(); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO stock_opname_items (id, merchant_id, opname_id, variant_id, system_qty)
				VALUES ($1, $2, $3::uuid, $4::uuid, $5)`, itemID, merchantID, opnameID, variantID, max(0, onHand)); err != nil {
				return err
			}
			added = true
		} else if err != nil {
			return err
		}
		onHand, err := currentOnHand(ctx, tx, merchantID, warehouseID, variantID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE stock_opname_items
			SET counted_qty = COALESCE(counted_qty, 0) + $2, system_qty_at_count = $3,
			    counted_by = NULLIF($4, '')::uuid, counted_at = now()
			WHERE id = $1::uuid`, itemID, qty, onHand, actorID)
		return err
	})
	if err != nil {
		return repositories.OpnameItem{}, false, err
	}
	it, err := s.item(ctx, s.pool, merchantID, itemID)
	return it, added, err
}

func (s *StockOpnameStore) SubmitOpname(ctx context.Context, merchantID, opnameID, actorID string) (repositories.OpnameSummary, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, _, err := lockOpname(ctx, tx, merchantID, opnameID, "UPDATE", "IN_PROGRESS"); err != nil {
			return err
		}
		var counted int
		if err := tx.QueryRow(ctx, `SELECT count(counted_qty) FROM stock_opname_items WHERE opname_id = $1::uuid AND merchant_id = $2`,
			opnameID, merchantID).Scan(&counted); err != nil {
			return err
		}
		if counted == 0 {
			return fmt.Errorf("%w: count at least one SKU before submitting", repositories.ErrPrecondition)
		}
		_, err := tx.Exec(ctx, `
			UPDATE stock_opnames
			SET status = 'PENDING_APPROVAL', submitted_at = now(), submitted_by = NULLIF($3, '')::uuid, updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`, opnameID, merchantID, actorID)
		return err
	})
	if err != nil {
		return repositories.OpnameSummary{}, err
	}
	return s.summary(ctx, s.pool, merchantID, opnameID)
}

func (s *StockOpnameStore) ApproveOpname(ctx context.Context, merchantID, opnameID, actorID, note string, requireSeparate bool) (repositories.OpnameSummary, []string, error) {
	var changed []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		warehouseID, opnameNo, err := lockOpname(ctx, tx, merchantID, opnameID, "UPDATE", "PENDING_APPROVAL")
		if err != nil {
			return err
		}
		if requireSeparate {
			var submittedBy string
			if err := tx.QueryRow(ctx, `SELECT COALESCE(submitted_by::text, '') FROM stock_opnames WHERE id = $1::uuid AND merchant_id = $2`,
				opnameID, merchantID).Scan(&submittedBy); err != nil {
				return err
			}
			if submittedBy != "" && submittedBy == actorID {
				return fmt.Errorf("%w: dual control: stock opname %s harus disetujui user lain, bukan yang mengajukan", repositories.ErrPrecondition, opnameNo)
			}
		}
		rows, err := tx.Query(ctx, `
			SELECT id::text, variant_id::text, counted_qty, COALESCE(system_qty_at_count, system_qty), variance_qty
			FROM stock_opname_items
			WHERE opname_id = $1::uuid AND merchant_id = $2 AND counted_qty IS NOT NULL`, opnameID, merchantID)
		if err != nil {
			return err
		}
		type line struct {
			itemID, variantID         string
			counted, system, variance int
		}
		lines, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (line, error) {
			var l line
			return l, r.Scan(&l.itemID, &l.variantID, &l.counted, &l.system, &l.variance)
		})
		if err != nil {
			return err
		}
		// Lock balances in the engine's order (warehouse, variant) to avoid deadlocks.
		sort.Slice(lines, func(i, j int) bool { return lines[i].variantID < lines[j].variantID })

		type pending struct {
			itemID string
			delta  int
		}
		var (
			moves []repositories.MovementInput
			posts []pending
		)
		for _, l := range lines {
			if l.variance == 0 {
				if _, err := tx.Exec(ctx, `UPDATE stock_opname_items SET adjusted_qty = 0 WHERE id = $1::uuid`, l.itemID); err != nil {
					return err
				}
				continue
			}
			lb, err := lockBalance(ctx, tx, merchantID, balanceKey{warehouseID, l.variantID})
			if err != nil {
				return err
			}
			// The variance is applied to today's balance; physical stock never
			// goes below zero.
			delta := max(l.variance, -lb.bal.OnHand)
			if delta == 0 {
				if _, err := tx.Exec(ctx, `UPDATE stock_opname_items SET adjusted_qty = 0 WHERE id = $1::uuid`, l.itemID); err != nil {
					return err
				}
				continue
			}
			moves = append(moves, repositories.MovementInput{
				WarehouseID: warehouseID, VariantID: l.variantID, Type: ledger.StockCountAdjustment,
				Quantity: absInt(delta), Deltas: ledger.Deltas{OnHand: delta},
				ReferenceType: "STOCK_OPNAME", ReferenceID: opnameNo,
				IdempotencyKey: "opname|" + opnameID + "|" + l.itemID,
				ActorType:      "USER", ActorID: actorID,
				Reason: fmt.Sprintf("Stock opname %s: dihitung %d, sistem saat dihitung %d (selisih %+d)",
					opnameNo, l.counted, l.system, l.variance),
			})
			posts = append(posts, pending{l.itemID, delta})
			changed = append(changed, l.variantID)
		}
		if len(moves) > 0 {
			entries, err := postInTx(ctx, tx, merchantID, moves, nil)
			if err != nil {
				return err
			}
			for k, p := range posts {
				if _, err := tx.Exec(ctx, `
					UPDATE stock_opname_items SET adjusted_qty = $2, adjustment_entry_id = $3::uuid WHERE id = $1::uuid`,
					p.itemID, p.delta, entries[k].ID); err != nil {
					return err
				}
			}
		}
		_, err = tx.Exec(ctx, `
			UPDATE stock_opnames
			SET status = 'COMPLETED', approved_by = NULLIF($3, '')::uuid, completed_at = now(),
			    decision_note = NULLIF($4, ''), updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`, opnameID, merchantID, actorID, truncateStr(note, 500))
		return err
	})
	if err != nil {
		return repositories.OpnameSummary{}, nil, err
	}
	sum, err := s.summary(ctx, s.pool, merchantID, opnameID)
	return sum, changed, err
}

func (s *StockOpnameStore) RejectOpname(ctx context.Context, merchantID, opnameID, actorID, note string) (repositories.OpnameSummary, error) {
	return s.transition(ctx, merchantID, opnameID, []string{"PENDING_APPROVAL"}, `
		UPDATE stock_opnames
		SET status = 'IN_PROGRESS', submitted_at = NULL, submitted_by = NULL, decision_note = NULLIF($3, ''), updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2`, note)
}

func (s *StockOpnameStore) CancelOpname(ctx context.Context, merchantID, opnameID, actorID, note string) (repositories.OpnameSummary, error) {
	return s.transition(ctx, merchantID, opnameID, []string{"IN_PROGRESS", "PENDING_APPROVAL"}, `
		UPDATE stock_opnames
		SET status = 'CANCELLED', cancelled_at = now(), decision_note = NULLIF($3, ''), updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2`, note)
}

func (s *StockOpnameStore) transition(ctx context.Context, merchantID, opnameID string, from []string, sql, note string) (repositories.OpnameSummary, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, _, err := lockOpname(ctx, tx, merchantID, opnameID, "UPDATE", from...); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sql, opnameID, merchantID, truncateStr(strings.TrimSpace(note), 500))
		return err
	})
	if err != nil {
		return repositories.OpnameSummary{}, err
	}
	return s.summary(ctx, s.pool, merchantID, opnameID)
}
