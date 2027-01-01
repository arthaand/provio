package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/ports/repositories"
)

// StockStore implements repositories.MasterDataRepository and
// repositories.LedgerRepository: the central inventory of PROVIO.
type StockStore struct {
	pool *pgxpool.Pool
}

func NewStockStore(pool *pgxpool.Pool) *StockStore {
	return &StockStore{pool: pool}
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func isConstraint(err error, name string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == name
}

// ---------------------------------------------------------------------------
// Master data
// ---------------------------------------------------------------------------

func (s *StockStore) CreateWarehouse(ctx context.Context, merchantID, code, name string) (repositories.Warehouse, error) {
	id, err := newUUID()
	if err != nil {
		return repositories.Warehouse{}, err
	}
	var w repositories.Warehouse
	err = s.pool.QueryRow(ctx, `
		INSERT INTO warehouses (id, merchant_id, code, name) VALUES ($1, $2, $3, $4)
		RETURNING id::text, code, name, status, created_at`,
		id, merchantID, code, name).Scan(&w.ID, &w.Code, &w.Name, &w.Status, &w.CreatedAt)
	if err != nil {
		return w, mapError("warehouse", err)
	}
	return w, nil
}

func (s *StockStore) ListWarehouses(ctx context.Context, merchantID string) ([]repositories.Warehouse, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT w.id::text, w.code, w.name,
		       COALESCE(w.warehouse_type, 'FULFILLMENT'),
		       COALESCE(w.city, ''),
		       COALESCE(w.address, ''),
		       COALESCE(w.manager_name, ''),
		       COALESCE(w.staff_count, 0),
		       COALESCE(w.capacity_units, 0),
		       COALESCE((SELECT count(*)::int FROM warehouse_locations wl WHERE wl.warehouse_id = w.id AND wl.merchant_id = w.merchant_id), 0),
		       COALESCE((SELECT SUM(wl.max_capacity)::int FROM warehouse_locations wl WHERE wl.warehouse_id = w.id AND wl.merchant_id = w.merchant_id AND wl.status IN ('ACTIVE', 'FULL')), 0),
		       COALESCE((SELECT SUM(ib.on_hand)::int FROM inventory_balances ib WHERE ib.warehouse_id = w.id AND ib.merchant_id = w.merchant_id), 0),
		       COALESCE((SELECT SUM(GREATEST(0, ib.on_hand - ib.reserved))::int FROM inventory_balances ib WHERE ib.warehouse_id = w.id AND ib.merchant_id = w.merchant_id), 0),
		       COALESCE((SELECT SUM(ib.reserved)::int FROM inventory_balances ib WHERE ib.warehouse_id = w.id AND ib.merchant_id = w.merchant_id), 0),
		       w.status, w.created_at
		FROM warehouses w
		WHERE w.merchant_id = $1
		ORDER BY w.code`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query warehouses: %w", err)
	}
	defer rows.Close()
	out := []repositories.Warehouse{}
	for rows.Next() {
		var w repositories.Warehouse
		if err := rows.Scan(
			&w.ID, &w.Code, &w.Name, &w.WarehouseType, &w.City, &w.Address,
			&w.ManagerName, &w.StaffCount, &w.CapacityUnits, &w.BinCount, &w.BinCapacity,
			&w.OccupiedUnits, &w.AvailableStock, &w.ReservedStock,
			&w.Status, &w.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan warehouse: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *StockStore) UpdateWarehouse(ctx context.Context, merchantID, warehouseID string, in repositories.WarehouseUpdateInput) (repositories.Warehouse, error) {
	var w repositories.Warehouse
	err := s.pool.QueryRow(ctx, `
		UPDATE warehouses
		SET name           = COALESCE(NULLIF($3, ''), name),
		    warehouse_type = COALESCE(NULLIF($4, ''), warehouse_type),
		    city           = $5,
		    address        = $6,
		    manager_name   = $7,
		    staff_count    = $8,
		    capacity_units = $9,
		    status         = COALESCE(NULLIF($10, ''), status),
		    updated_at     = now()
		WHERE id = $1::uuid AND merchant_id = $2::uuid
		RETURNING id::text, code, name,
		          COALESCE(warehouse_type, 'FULFILLMENT'),
		          COALESCE(city, ''),
		          COALESCE(address, ''),
		          COALESCE(manager_name, ''),
		          COALESCE(staff_count, 0),
		          COALESCE(capacity_units, 0),
		          status, created_at`,
		warehouseID, merchantID, in.Name, in.WarehouseType, in.City, in.Address,
		in.ManagerName, in.StaffCount, in.CapacityUnits, in.Status,
	).Scan(
		&w.ID, &w.Code, &w.Name, &w.WarehouseType, &w.City, &w.Address,
		&w.ManagerName, &w.StaffCount, &w.CapacityUnits, &w.Status, &w.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.Warehouse{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.Warehouse{}, mapError("warehouse", err)
	}
	return w, nil
}

func (s *StockStore) CreateProduct(ctx context.Context, merchantID string, in repositories.ProductInput) (repositories.ProductView, error) {
	productID, err := newUUID()
	if err != nil {
		return repositories.ProductView{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO products
			    (id, merchant_id, internal_sku, name, barcode, brand, category, subcategory,
			     category_id, subcategory_id, category_code, uom, product_type, tracking_type, image_url, video_url, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::uuid, $10::uuid, $11, $12, $13, $14, $15, $16, COALESCE(NULLIF($17, ''), 'ACTIVE'))`,
			productID, merchantID, in.InternalSKU, in.Name, nullStr(in.Barcode), nullStr(in.Brand),
			nullStr(in.Category), nullStr(in.Subcategory), nullStr(in.CategoryID), nullStr(in.SubcategoryID),
			nullStr(in.CategoryCode), in.UOM, in.ProductType, in.TrackingType, nullStr(in.ImageURL), nullStr(in.VideoURL), in.Status); err != nil {
			return mapError("product", err)
		}
		// Gallery of marketplace-hosted images, in order; the first is primary.
		for i, u := range in.ImageURLs {
			if _, err := tx.Exec(ctx, `
				INSERT INTO product_images (id, merchant_id, product_id, image_url, sort_order, is_primary)
				VALUES (uuid_generate_v7(), $1, $2, $3, $4, $5)`,
				merchantID, productID, u, i, i == 0); err != nil {
				return mapError("product image", err)
			}
		}
		for _, v := range in.Variants {
			vid, err := newUUID()
			if err != nil {
				return err
			}
			attrs, _ := json.Marshal(v.Attributes)
			if v.Attributes == nil {
				attrs = []byte("{}")
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO product_variants
				    (id, merchant_id, product_id, sku, barcode, attributes, unit, weight_grams, length_mm, width_mm, height_mm, image_url)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
				vid, merchantID, productID, v.SKU, nullStr(v.Barcode), attrs, v.Unit,
				v.WeightGrams, v.LengthMM, v.WidthMM, v.HeightMM, nullStr(v.ImageURL)); err != nil {
				return mapError("variant "+v.SKU, err)
			}
		}
		return nil
	})
	if err != nil {
		return repositories.ProductView{}, err
	}
	return s.GetProduct(ctx, merchantID, productID)
}

const productSelect = `
	SELECT id::text, internal_sku, name, COALESCE(barcode, ''), COALESCE(image_url, ''), COALESCE(brand, ''), COALESCE(category, ''),
	       COALESCE(subcategory, ''), COALESCE(category_id::text, ''), COALESCE(subcategory_id::text, ''),
	       COALESCE(category_code, ''), uom, product_type, tracking_type, status, created_at
	FROM products`

const variantSelect = `
	SELECT id::text, product_id::text, sku, COALESCE(barcode, ''), COALESCE(image_url, ''), attributes, unit,
	       weight_grams, length_mm, width_mm, height_mm, status
	FROM product_variants`

func scanProduct(row pgx.Row) (repositories.ProductView, error) {
	var p repositories.ProductView
	err := row.Scan(&p.ID, &p.InternalSKU, &p.Name, &p.Barcode, &p.ImageURL, &p.Brand, &p.Category,
		&p.Subcategory, &p.CategoryID, &p.SubcategoryID, &p.CategoryCode,
		&p.UOM, &p.ProductType, &p.TrackingType, &p.Status, &p.CreatedAt)
	return p, err
}

func scanVariant(row pgx.Row) (repositories.VariantView, error) {
	var (
		v   repositories.VariantView
		raw []byte
	)
	if err := row.Scan(&v.ID, &v.ProductID, &v.SKU, &v.Barcode, &v.ImageURL, &raw, &v.Unit,
		&v.WeightGrams, &v.LengthMM, &v.WidthMM, &v.HeightMM, &v.Status); err != nil {
		return v, err
	}
	if err := json.Unmarshal(raw, &v.Attributes); err != nil {
		var generic map[string]any
		if json.Unmarshal(raw, &generic) == nil {
			v.Attributes = make(map[string]string, len(generic))
			for k, val := range generic {
				if val != nil {
					v.Attributes[k] = fmt.Sprint(val)
				}
			}
		}
	}
	return v, nil
}

func (s *StockStore) loadVariants(ctx context.Context, merchantID string, productIDs []string) (map[string][]repositories.VariantView, error) {
	rows, err := s.pool.Query(ctx, variantSelect+`
		WHERE merchant_id = $1 AND product_id = ANY($2::uuid[]) ORDER BY sku`, merchantID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("query variants: %w", err)
	}
	defer rows.Close()
	out := map[string][]repositories.VariantView{}
	for rows.Next() {
		v, err := scanVariant(rows)
		if err != nil {
			return nil, fmt.Errorf("scan variant: %w", err)
		}
		out[v.ProductID] = append(out[v.ProductID], v)
	}
	return out, rows.Err()
}

func (s *StockStore) ListProducts(ctx context.Context, merchantID, afterSKU string, limit int) ([]repositories.ProductView, error) {
	rows, err := s.pool.Query(ctx, productSelect+`
		WHERE merchant_id = $1 AND status <> 'ARCHIVED' AND internal_sku > $2
		  AND `+productSkusInStoreScopeSQL("products.id", "products.merchant_id", 4)+`
		ORDER BY internal_sku LIMIT $3`, merchantID, afterSKU, limit, storeScopeArg(ctx))
	if err != nil {
		return nil, fmt.Errorf("query products: %w", err)
	}
	var products []repositories.ProductView
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]string, len(products))
	for i, p := range products {
		ids[i] = p.ID
	}
	variants, err := s.loadVariants(ctx, merchantID, ids)
	if err != nil {
		return nil, err
	}
	for i := range products {
		products[i].Variants = variants[products[i].ID]
	}
	if products == nil {
		products = []repositories.ProductView{}
	}
	return products, nil
}

func (s *StockStore) GetProduct(ctx context.Context, merchantID, productID string) (repositories.ProductView, error) {
	p, err := scanProduct(s.pool.QueryRow(ctx, productSelect+` WHERE merchant_id = $1 AND id = $2`, merchantID, productID))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, repositories.ErrNotFound
	}
	if err != nil {
		return p, fmt.Errorf("query product: %w", err)
	}
	variants, err := s.loadVariants(ctx, merchantID, []string{p.ID})
	if err != nil {
		return p, err
	}
	p.Variants = variants[p.ID]
	return p, nil
}

// ArchiveProduct soft-deletes a product (by UUID or internal_sku) and all its variants
// by setting status = 'ARCHIVED' while preserving inventory_ledger and order history integrity.
func (s *StockStore) ArchiveProduct(ctx context.Context, merchantID, productIDOrSKU string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var prodID string
		err := tx.QueryRow(ctx, `
			UPDATE products
			SET status = 'ARCHIVED', updated_at = now()
			WHERE merchant_id = $1
			  AND (id::text = $2 OR UPPER(internal_sku) = UPPER($2))
			RETURNING id::text`, merchantID, productIDOrSKU).Scan(&prodID)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("archive product: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE product_variants
			SET status = 'ARCHIVED', updated_at = now()
			WHERE merchant_id = $1 AND product_id = $2`, merchantID, prodID); err != nil {
			return fmt.Errorf("archive product variants: %w", err)
		}
		return nil
	})
}

func (s *StockStore) FindVariantBySKU(ctx context.Context, merchantID, sku string) (repositories.VariantView, error) {
	v, err := scanVariant(s.pool.QueryRow(ctx, variantSelect+` WHERE merchant_id = $1 AND sku = $2`, merchantID, sku))
	if errors.Is(err, pgx.ErrNoRows) {
		return v, repositories.ErrNotFound
	}
	if err != nil {
		return v, fmt.Errorf("query variant: %w", err)
	}
	return v, nil
}

// ---------------------------------------------------------------------------
// Ledger
// ---------------------------------------------------------------------------

type balanceKey struct{ warehouseID, variantID string }

type lockedBalance struct {
	id            string
	warehouseID   string
	warehouseCode string
	variantID     string
	sku           string
	bal           ledger.Balance
	lastEntryID   string
	touched       bool
}

// lockBalance validates that the warehouse and variant belong to the merchant,
// creates the balance row on first use, and locks it (SELECT ... FOR UPDATE).
func lockBalance(ctx context.Context, tx pgx.Tx, merchantID string, k balanceKey) (*lockedBalance, error) {
	lb := &lockedBalance{warehouseID: k.warehouseID, variantID: k.variantID}
	err := tx.QueryRow(ctx, `
		SELECT v.sku, w.code
		FROM product_variants v
		JOIN warehouses w ON w.merchant_id = v.merchant_id
		WHERE v.id = $1 AND w.id = $2 AND v.merchant_id = $3 AND w.status = 'ACTIVE'`,
		k.variantID, k.warehouseID, merchantID).Scan(&lb.sku, &lb.warehouseCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: warehouse or variant", repositories.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("resolve balance refs: %w", err)
	}
	id, err := newUUID()
	if err != nil {
		return nil, err
	}
	// Balances posted through the ledger use the central pool (seller_store_id NULL),
	// the same row the channel sync maintains. The unique key since migration 0014 is
	// (merchant_id, seller_store_id, warehouse_id, variant_id) with NULLS NOT DISTINCT.
	if _, err := tx.Exec(ctx, `
		INSERT INTO inventory_balances (id, merchant_id, seller_store_id, warehouse_id, variant_id) VALUES ($1, $2, NULL, $3, $4)
		ON CONFLICT (merchant_id, seller_store_id, warehouse_id, variant_id) DO NOTHING`,
		id, merchantID, k.warehouseID, k.variantID); err != nil {
		return nil, fmt.Errorf("create balance: %w", err)
	}
	err = tx.QueryRow(ctx, `
		SELECT id::text, on_hand, reserved, damaged, incoming, safety_stock, version
		FROM inventory_balances
		WHERE merchant_id = $1 AND seller_store_id IS NULL AND warehouse_id = $2 AND variant_id = $3
		FOR UPDATE`, merchantID, k.warehouseID, k.variantID,
	).Scan(&lb.id, &lb.bal.OnHand, &lb.bal.Reserved, &lb.bal.Damaged, &lb.bal.Incoming, &lb.bal.SafetyStock, &lb.bal.Version)
	if err != nil {
		return nil, fmt.Errorf("lock balance: %w", err)
	}
	return lb, nil
}

// postInTx applies moves inside tx. Balances are locked in a fixed order to
// avoid deadlocks between concurrent multi-balance operations (transfers).
func postInTx(ctx context.Context, tx pgx.Tx, merchantID string, moves []repositories.MovementInput,
	check repositories.BalanceCheck) ([]repositories.LedgerEntry, error) {
	keys := make([]balanceKey, 0, len(moves))
	seen := map[balanceKey]bool{}
	for _, m := range moves {
		k := balanceKey{m.WarehouseID, m.VariantID}
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].warehouseID != keys[j].warehouseID {
			return keys[i].warehouseID < keys[j].warehouseID
		}
		return keys[i].variantID < keys[j].variantID
	})
	locked := make(map[balanceKey]*lockedBalance, len(keys))
	for _, k := range keys {
		lb, err := lockBalance(ctx, tx, merchantID, k)
		if err != nil {
			return nil, err
		}
		locked[k] = lb
	}

	entries := make([]repositories.LedgerEntry, 0, len(moves))
	for i, m := range moves {
		lb := locked[balanceKey{m.WarehouseID, m.VariantID}]
		if check != nil {
			if err := check(i, lb.bal); err != nil {
				return nil, err
			}
		}
		after, err := ledger.Apply(lb.bal, m.Deltas)
		if err != nil {
			return nil, err
		}
		id, err := newUUID()
		if err != nil {
			return nil, err
		}
		var created time.Time
		err = tx.QueryRow(ctx, `
			INSERT INTO inventory_ledger
			    (id, merchant_id, warehouse_id, variant_id, movement_type, quantity,
			     on_hand_delta, reserved_delta, damaged_delta, incoming_delta,
			     on_hand_after, reserved_after, damaged_after,
			     reference_type, reference_id, idempotency_key, actor_type, actor_id, reason,
			     reverses_entry_id, correlation_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
			RETURNING created_at`,
			id, merchantID, m.WarehouseID, m.VariantID, string(m.Type), m.Quantity,
			m.Deltas.OnHand, m.Deltas.Reserved, m.Deltas.Damaged, m.Deltas.Incoming,
			after.OnHand, after.Reserved, after.Damaged,
			m.ReferenceType, m.ReferenceID, m.IdempotencyKey, m.ActorType, nullStr(m.ActorID), nullStr(m.Reason),
			nullStr(m.ReversesEntryID), nullStr(m.CorrelationID)).Scan(&created)
		if err != nil {
			if isConstraint(err, "inventory_ledger_reversal_uq") {
				return nil, fmt.Errorf("%w: the entry was already reversed", repositories.ErrConflict)
			}
			return nil, err // idempotency races are handled by the caller
		}
		lb.bal, lb.lastEntryID, lb.touched = after, id, true
		entries = append(entries, repositories.LedgerEntry{
			ID: id, WarehouseID: m.WarehouseID, WarehouseCode: lb.warehouseCode, VariantID: m.VariantID, SKU: lb.sku,
			Type: m.Type, Quantity: m.Quantity, Deltas: m.Deltas,
			OnHandAfter: after.OnHand, ReservedAfter: after.Reserved, DamagedAfter: after.Damaged,
			ReferenceType: m.ReferenceType, ReferenceID: m.ReferenceID, IdempotencyKey: m.IdempotencyKey,
			ActorType: m.ActorType, ActorID: m.ActorID, Reason: m.Reason, ReversesEntryID: m.ReversesEntryID,
			CreatedAt: created,
		})
	}

	lastType := string(moves[len(moves)-1].Type)
	for _, k := range keys {
		lb := locked[k]
		if !lb.touched {
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE inventory_balances
			SET on_hand = $2, reserved = $3, damaged = $4, incoming = $5, version = $6,
			    last_entry_id = $7, updated_at = now()
			WHERE id = $1`,
			lb.id, lb.bal.OnHand, lb.bal.Reserved, lb.bal.Damaged, lb.bal.Incoming, lb.bal.Version, lb.lastEntryID); err != nil {
			return nil, fmt.Errorf("update balance: %w", err)
		}
		if err := writeProjection(ctx, tx, merchantID, lb, lastType, moves[0].CorrelationID); err != nil {
			return nil, err
		}
	}
	return entries, nil
}

// writeProjection keeps inventory_snapshots (used by allocation, sync and
// reconciliation) equal to the ledger balance and publishes the change.
func writeProjection(ctx context.Context, tx pgx.Tx, merchantID string, lb *lockedBalance, movementType, correlationID string) error {
	snapID, err := newUUID()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO inventory_snapshots
		    (id, merchant_id, internal_sku, warehouse_code, physical_qty, reserved_qty, safety_stock, source, captured_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'LEDGER', now())
		ON CONFLICT (merchant_id, internal_sku, warehouse_code) DO UPDATE SET
		    physical_qty = EXCLUDED.physical_qty,
		    reserved_qty = EXCLUDED.reserved_qty,
		    safety_stock = EXCLUDED.safety_stock,
		    source       = 'LEDGER',
		    version      = inventory_snapshots.version + 1,
		    captured_at  = now(),
		    updated_at   = now()`,
		snapID, merchantID, lb.sku, lb.warehouseCode, lb.bal.OnHand, lb.bal.Reserved, lb.bal.SafetyStock); err != nil {
		return fmt.Errorf("update snapshot projection: %w", err)
	}

	eventID, err := newUUID()
	if err != nil {
		return err
	}
	corr := correlationID
	if corr == "" {
		if corr, err = newUUID(); err != nil {
			return err
		}
	}
	return insertOutbox(ctx, tx, synchronization.Event{
		ID: eventID, Type: ledger.EventBalanceChanged, Version: 1, MerchantID: merchantID,
		AggregateType: ledger.AggregateBalance, AggregateID: lb.id, CorrelationID: corr, OccurredAt: time.Now().UTC(),
		Payload: map[string]any{
			"sku": lb.sku, "warehouse": lb.warehouseCode, "variant_id": lb.variantID,
			"on_hand": lb.bal.OnHand, "reserved": lb.bal.Reserved, "damaged": lb.bal.Damaged,
			"safety_stock": lb.bal.SafetyStock, "available": ledger.AvailableToSell(lb.bal),
			"version": lb.bal.Version, "movement_type": movementType,
		},
	})
}

func (s *StockStore) Post(ctx context.Context, merchantID string, moves []repositories.MovementInput,
	check repositories.BalanceCheck) ([]repositories.LedgerEntry, bool, error) {
	if len(moves) == 0 {
		return nil, false, errors.New("no movements to post")
	}
	keys := make([]string, len(moves))
	for i, m := range moves {
		keys[i] = m.IdempotencyKey
	}

	var (
		out      []repositories.LedgerEntry
		replayed bool
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		existing, err := entriesByKeys(ctx, tx, merchantID, keys)
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			if len(existing) != len(moves) {
				return fmt.Errorf("%w: idempotency key partially used", repositories.ErrConflict)
			}
			out, replayed = existing, true
			return nil
		}
		out, err = postInTx(ctx, tx, merchantID, moves, check)
		return err
	})
	if isConstraint(err, "inventory_ledger_idempotency_uq") {
		// A concurrent request with the same key won the race: return its result.
		existing, rerr := entriesByKeys(ctx, s.pool, merchantID, keys)
		if rerr == nil && len(existing) == len(moves) {
			return existing, true, nil
		}
		return nil, false, fmt.Errorf("%w: idempotency key in use", repositories.ErrConflict)
	}
	if err != nil {
		return nil, false, err
	}
	return out, replayed, nil
}

const entrySelect = `
	SELECT e.id::text, e.warehouse_id::text, w.code, e.variant_id::text, v.sku,
	       COALESCE(p.name, ''), COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''),
	       e.movement_type, e.quantity,
	       e.on_hand_delta, e.reserved_delta, e.damaged_delta, e.incoming_delta,
	       e.on_hand_after, e.reserved_after, e.damaged_after,
	       e.reference_type, e.reference_id, e.idempotency_key, e.actor_type, COALESCE(e.actor_id, ''),
	       COALESCE(e.reason, ''), COALESCE(e.reverses_entry_id::text, ''), COALESCE(r.id::text, ''), e.created_at
	FROM inventory_ledger e
	JOIN warehouses w ON w.id = e.warehouse_id AND w.merchant_id = e.merchant_id
	JOIN product_variants v ON v.id = e.variant_id AND v.merchant_id = e.merchant_id
	LEFT JOIN products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id
	LEFT JOIN inventory_ledger r ON r.reverses_entry_id = e.id`

func scanEntry(row pgx.Row) (repositories.LedgerEntry, error) {
	var (
		e  repositories.LedgerEntry
		mt string
	)
	err := row.Scan(&e.ID, &e.WarehouseID, &e.WarehouseCode, &e.VariantID, &e.SKU, &e.ProductName, &e.VariantName, &mt, &e.Quantity,
		&e.Deltas.OnHand, &e.Deltas.Reserved, &e.Deltas.Damaged, &e.Deltas.Incoming,
		&e.OnHandAfter, &e.ReservedAfter, &e.DamagedAfter,
		&e.ReferenceType, &e.ReferenceID, &e.IdempotencyKey, &e.ActorType, &e.ActorID,
		&e.Reason, &e.ReversesEntryID, &e.ReversedBy, &e.CreatedAt)
	e.Type = ledger.MovementType(mt)
	return e, err
}

func entriesByKeys(ctx context.Context, q querier, merchantID string, keys []string) ([]repositories.LedgerEntry, error) {
	rows, err := q.Query(ctx, entrySelect+`
		WHERE e.merchant_id = $1 AND e.idempotency_key = ANY($2) ORDER BY e.created_at, e.id`, merchantID, keys)
	if err != nil {
		return nil, fmt.Errorf("query entries by key: %w", err)
	}
	defer rows.Close()
	var out []repositories.LedgerEntry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("scan entry: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *StockStore) GetEntry(ctx context.Context, merchantID, entryID string) (repositories.LedgerEntry, error) {
	e, err := scanEntry(s.pool.QueryRow(ctx, entrySelect+` WHERE e.merchant_id = $1 AND e.id = $2`, merchantID, entryID))
	if errors.Is(err, pgx.ErrNoRows) {
		return e, repositories.ErrNotFound
	}
	if err != nil {
		return e, fmt.Errorf("query entry: %w", err)
	}
	return e, nil
}

func (s *StockStore) ListEntries(ctx context.Context, merchantID string, f repositories.LedgerFilter) ([]repositories.LedgerEntry, error) {
	rows, err := s.pool.Query(ctx, entrySelect+`
		WHERE e.merchant_id = $1
		  AND ($2 = '' OR v.sku = $2)
		  AND ($3 = '' OR e.warehouse_id::text = $3)
		  AND ($4::timestamptz IS NULL OR e.created_at < $4)
		  AND (cardinality($6::text[]) = 0
		       OR (e.seller_store_id IS NOT NULL AND `+storeIDInScopeSQL("e.seller_store_id", 6)+`)
		       OR (e.seller_store_id IS NULL AND `+skuInStoreScopeSQL("e.variant_id", "e.merchant_id", 6)+`))
		ORDER BY e.created_at DESC, e.id DESC
		LIMIT $5`, merchantID, f.SKU, f.WarehouseID, f.Before, f.Limit, storeScopeArg(ctx))
	if err != nil {
		return nil, fmt.Errorf("query ledger: %w", err)
	}
	defer rows.Close()
	out := []repositories.LedgerEntry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("scan entry: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

const balanceSelect = `
	SELECT b.warehouse_id::text, w.code, b.variant_id::text, v.sku,
	       b.on_hand, b.reserved, b.damaged, b.incoming, b.safety_stock, b.version, b.updated_at
	FROM inventory_balances b
	JOIN warehouses w ON w.id = b.warehouse_id AND w.merchant_id = b.merchant_id
	JOIN product_variants v ON v.id = b.variant_id AND v.merchant_id = b.merchant_id`

func scanBalance(row pgx.Row) (repositories.BalanceView, error) {
	var b repositories.BalanceView
	err := row.Scan(&b.WarehouseID, &b.WarehouseCode, &b.VariantID, &b.SKU,
		&b.OnHand, &b.Reserved, &b.Damaged, &b.Incoming, &b.SafetyStock, &b.Version, &b.UpdatedAt)
	return b, err
}

func (s *StockStore) ListBalances(ctx context.Context, merchantID, sku string, limit int) ([]repositories.BalanceView, error) {
	rows, err := s.pool.Query(ctx, balanceSelect+`
		WHERE b.merchant_id = $1 AND ($2 = '' OR v.sku = $2)
		  AND `+skuInStoreScopeSQL("b.variant_id", "b.merchant_id", 4)+`
		ORDER BY v.sku, w.code LIMIT $3`, merchantID, sku, limit, storeScopeArg(ctx))
	if err != nil {
		return nil, fmt.Errorf("query balances: %w", err)
	}
	defer rows.Close()
	out := []repositories.BalanceView{}
	for rows.Next() {
		b, err := scanBalance(rows)
		if err != nil {
			return nil, fmt.Errorf("scan balance: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SetSafetyStock changes the policy (not a movement, so no ledger entry) and
// republishes the projection, because available stock changes.
func (s *StockStore) SetSafetyStock(ctx context.Context, merchantID, warehouseID, variantID string, qty int) (repositories.BalanceView, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		lb, err := lockBalance(ctx, tx, merchantID, balanceKey{warehouseID, variantID})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE inventory_balances SET safety_stock = $2, updated_at = now() WHERE id = $1`,
			lb.id, qty); err != nil {
			return fmt.Errorf("update safety stock: %w", err)
		}
		lb.bal.SafetyStock = qty
		return writeProjection(ctx, tx, merchantID, lb, "SAFETY_STOCK_CHANGED", "")
	})
	if err != nil {
		return repositories.BalanceView{}, err
	}
	return scanBalance(s.pool.QueryRow(ctx, balanceSelect+`
		WHERE b.merchant_id = $1 AND b.warehouse_id = $2 AND b.variant_id = $3`, merchantID, warehouseID, variantID))
}

// ---------------------------------------------------------------------------
// Reservations
// ---------------------------------------------------------------------------

// Holds created by the marketplace order lifecycle (OrderStockStore) carry the
// idempotency key "order|<order id>|<variant id>" and follow the order status;
// they are shown with the order number and cannot be committed or released by
// hand (that would deduct the stock a second time when the order ships).
const reservationSelect = `
	SELECT r.id::text, r.warehouse_id::text, w.code, r.variant_id::text, v.sku, r.order_ref, r.channel_code,
	       COALESCE(r.integration_store_id::text, ''), r.quantity, r.status, r.expires_at, r.created_at, r.finished_at,
	       COALESCE(o.external_order_sn, ''), COALESCE(o.order_status, ''), COALESCE(p.name, ''),
	       COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''), r.idempotency_key LIKE 'order|%'
	FROM stock_reservations r
	JOIN warehouses w ON w.id = r.warehouse_id AND w.merchant_id = r.merchant_id
	JOIN product_variants v ON v.id = r.variant_id AND v.merchant_id = r.merchant_id
	LEFT JOIN products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id
	LEFT JOIN orders o ON o.merchant_id = r.merchant_id AND o.id::text = r.order_ref`

func scanReservation(row pgx.Row) (repositories.ReservationView, error) {
	var r repositories.ReservationView
	err := row.Scan(&r.ID, &r.WarehouseID, &r.WarehouseCode, &r.VariantID, &r.SKU, &r.OrderRef, &r.ChannelCode,
		&r.StoreID, &r.Quantity, &r.Status, &r.ExpiresAt, &r.CreatedAt, &r.FinishedAt,
		&r.OrderSN, &r.OrderStatus, &r.ProductName, &r.VariantName, &r.OrderManaged)
	return r, err
}

func (s *StockStore) Reserve(ctx context.Context, in repositories.ReservationInput) (repositories.ReservationView, bool, error) {
	var (
		out      repositories.ReservationView
		replayed bool
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		existing, err := scanReservation(tx.QueryRow(ctx, reservationSelect+`
			WHERE r.merchant_id = $1 AND r.idempotency_key = $2`, in.MerchantID, in.IdempotencyKey))
		if err == nil {
			out, replayed = existing, true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("query reservation by key: %w", err)
		}

		id, err := newUUID()
		if err != nil {
			return err
		}
		move := repositories.MovementInput{
			WarehouseID: in.WarehouseID, VariantID: in.VariantID, Type: ledger.SalesReservation,
			Quantity: in.Quantity, Deltas: ledger.Deltas{Reserved: in.Quantity},
			ReferenceType: "RESERVATION", ReferenceID: id, IdempotencyKey: "reservation:" + id + ":reserve",
			ActorType: in.ActorType, ActorID: in.ActorID, Reason: "order " + in.OrderRef + " via " + in.ChannelCode,
		}
		// The availability check runs on the locked balance, so two concurrent
		// orders can never take the same units.
		if _, err := postInTx(ctx, tx, in.MerchantID, []repositories.MovementInput{move},
			func(_ int, b ledger.Balance) error { return ledger.CanReserve(b, in.Quantity) }); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_reservations
			    (id, merchant_id, warehouse_id, variant_id, order_ref, channel_code, integration_store_id,
			     quantity, expires_at, idempotency_key)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			id, in.MerchantID, in.WarehouseID, in.VariantID, in.OrderRef, in.ChannelCode, nullStr(in.StoreID),
			in.Quantity, in.ExpiresAt, in.IdempotencyKey); err != nil {
			if isConstraint(err, "stock_reservations_idempotency_uq") {
				return err
			}
			return mapError("reservation", err)
		}
		out, err = scanReservation(tx.QueryRow(ctx, reservationSelect+` WHERE r.merchant_id = $1 AND r.id = $2`, in.MerchantID, id))
		return err
	})
	if isConstraint(err, "stock_reservations_idempotency_uq") {
		existing, rerr := scanReservation(s.pool.QueryRow(ctx, reservationSelect+`
			WHERE r.merchant_id = $1 AND r.idempotency_key = $2`, in.MerchantID, in.IdempotencyKey))
		if rerr == nil {
			return existing, true, nil
		}
	}
	if err != nil {
		return repositories.ReservationView{}, false, err
	}
	return out, replayed, nil
}

func (s *StockStore) Transition(ctx context.Context, merchantID, reservationID, to, actorType, actorID string) (repositories.ReservationView, error) {
	var out repositories.ReservationView
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			status, warehouseID, variantID, orderRef, key string
			qty                                           int
		)
		err := tx.QueryRow(ctx, `
			SELECT status, warehouse_id::text, variant_id::text, quantity, order_ref, idempotency_key
			FROM stock_reservations WHERE id = $1 AND merchant_id = $2 FOR UPDATE`,
			reservationID, merchantID).Scan(&status, &warehouseID, &variantID, &qty, &orderRef, &key)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock reservation: %w", err)
		}
		if strings.HasPrefix(key, "order|") && actorType == "USER" && status != to {
			return fmt.Errorf("%w: this hold belongs to a marketplace order and follows the order status automatically",
				repositories.ErrPrecondition)
		}
		if status != to {
			mt, err := ledger.ReservationTransition(status, to)
			if err != nil {
				return err
			}
			deltas, err := ledger.DeltasFor(mt, qty, 0)
			if err != nil {
				return err
			}
			if _, err := postInTx(ctx, tx, merchantID, []repositories.MovementInput{{
				WarehouseID: warehouseID, VariantID: variantID, Type: mt, Quantity: qty, Deltas: deltas,
				ReferenceType: "RESERVATION", ReferenceID: reservationID,
				IdempotencyKey: "reservation:" + reservationID + ":" + strings.ToLower(to),
				ActorType:      actorType, ActorID: actorID,
				Reason: "order " + orderRef + " " + strings.ToLower(to),
			}}, nil); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE stock_reservations SET status = $3, finished_at = now(), updated_at = now()
				WHERE id = $1 AND merchant_id = $2`, reservationID, merchantID, to); err != nil {
				return fmt.Errorf("update reservation: %w", err)
			}
		}
		out, err = scanReservation(tx.QueryRow(ctx, reservationSelect+` WHERE r.merchant_id = $1 AND r.id = $2`, merchantID, reservationID))
		return err
	})
	return out, err
}

func (s *StockStore) DueReservations(ctx context.Context, now time.Time, limit int) ([]repositories.ReservationRef, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, merchant_id::text FROM stock_reservations
		WHERE status = 'PENDING' AND expires_at < $1 ORDER BY expires_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("query due reservations: %w", err)
	}
	defer rows.Close()
	var out []repositories.ReservationRef
	for rows.Next() {
		var r repositories.ReservationRef
		if err := rows.Scan(&r.ID, &r.MerchantID); err != nil {
			return nil, fmt.Errorf("scan due reservation: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *StockStore) ListReservations(ctx context.Context, merchantID string, f repositories.ReservationFilter) ([]repositories.ReservationView, error) {
	rows, err := s.pool.Query(ctx, reservationSelect+`
		WHERE r.merchant_id = $1 AND ($2::text = '' OR r.status = $2::text)
		  AND ($3::text = '' OR r.order_ref = $3::text OR o.external_order_sn = $3::text)
		  AND (cardinality($5::text[]) = 0
		       OR (o.seller_store_id IS NOT NULL AND `+storeIDInScopeSQL("o.seller_store_id", 5)+`)
		       OR (o.seller_store_id IS NULL AND `+skuInStoreScopeSQL("r.variant_id", "r.merchant_id", 5)+`))
		ORDER BY r.created_at DESC, r.id DESC LIMIT $4`, merchantID, f.Status, f.OrderRef, f.Limit, storeScopeArg(ctx))
	if err != nil {
		return nil, fmt.Errorf("query reservations: %w", err)
	}
	defer rows.Close()
	out := []repositories.ReservationView{}
	for rows.Next() {
		r, err := scanReservation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan reservation: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
