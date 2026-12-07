package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/domain/mapping"
	"sentrix/api/internal/domain/shared"
	"sentrix/api/internal/ports/repositories"
)

const uniqueViolation = "23505"

// CatalogStore implements repositories.MappingRepository.
type CatalogStore struct {
	pool *pgxpool.Pool
}

func NewCatalogStore(pool *pgxpool.Pool) *CatalogStore {
	return &CatalogStore{pool: pool}
}

func (s *CatalogStore) GetStore(ctx context.Context, merchantID, storeID string) (repositories.StoreRef, error) {
	var ref repositories.StoreRef
	err := s.pool.QueryRow(ctx, `
		SELECT s.id::text, p.code, s.external_store_id
		FROM integration_stores s
		JOIN integration_providers p ON p.id = s.provider_id
		WHERE s.id = $1 AND s.merchant_id = $2`,
		storeID, merchantID,
	).Scan(&ref.ID, &ref.ProviderCode, &ref.ExternalStoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.StoreRef{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.StoreRef{}, fmt.Errorf("query store: %w", err)
	}
	return ref, nil
}

func (s *CatalogStore) CreateVariantMappings(ctx context.Context, merchantID, storeID string, batch []mapping.VariantMapping) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, m := range batch {
			productID, err := ensureProductMapping(ctx, tx, merchantID, storeID, m)
			if err != nil {
				return err
			}

			variantID, err := newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO external_variant_mappings
				    (id, merchant_id, product_mapping_id, external_model_id, loopa_variant_id)
				VALUES ($1, $2, $3, $4, $5)`,
				variantID, merchantID, productID, m.Shopee.ModelID, m.Loopa.VariantID,
			); err != nil {
				return mapError("variant mapping", err)
			}

			skuID, err := newUUID()
			if err != nil {
				return err
			}
			var externalSKU any
			if m.Shopee.SKU != "" {
				externalSKU = m.Shopee.SKU
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO external_sku_mappings
				    (id, merchant_id, variant_mapping_id, internal_sku, external_sku, source)
				VALUES ($1, $2, $3, $4, $5, 'MANUAL')`,
				skuID, merchantID, variantID, m.Loopa.SKU, externalSKU,
			); err != nil {
				return mapError("sku mapping", err)
			}
		}
		return nil
	})
}

// ensureProductMapping reuses the product mapping for the Shopee item if it exists
// and points to the same Loopa product. A different Loopa product is a conflict.
func ensureProductMapping(ctx context.Context, tx pgx.Tx, merchantID, storeID string, m mapping.VariantMapping) (string, error) {
	var id, loopaMerchant, loopaStore, loopaProduct string
	err := tx.QueryRow(ctx, `
		SELECT id::text, loopa_merchant_id, loopa_store_id, loopa_product_id
		FROM external_product_mappings
		WHERE integration_store_id = $1 AND external_item_id = $2`,
		storeID, m.Shopee.ItemID,
	).Scan(&id, &loopaMerchant, &loopaStore, &loopaProduct)
	if err == nil {
		if loopaMerchant != m.Loopa.MerchantID || loopaStore != m.Loopa.StoreID || loopaProduct != m.Loopa.ProductID {
			return "", fmt.Errorf("%w: shopee item %d is already mapped to another loopa product",
				repositories.ErrConflict, m.Shopee.ItemID)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("query product mapping: %w", err)
	}

	id, err = newUUID()
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO external_product_mappings
		    (id, merchant_id, integration_store_id, external_item_id,
		     loopa_merchant_id, loopa_store_id, loopa_product_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id, merchantID, storeID, m.Shopee.ItemID,
		m.Loopa.MerchantID, m.Loopa.StoreID, m.Loopa.ProductID,
	); err != nil {
		return "", mapError("product mapping", err)
	}
	return id, nil
}

func (s *CatalogStore) ListVariantMappings(ctx context.Context, merchantID string, limit int) ([]repositories.VariantMappingRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ip.integration_store_id::text,
		       ist.external_store_id,
		       ip.external_item_id,
		       ev.external_model_id,
		       COALESCE(esm.external_sku, ''),
		       ip.loopa_store_id,
		       ip.loopa_product_id,
		       ev.loopa_variant_id,
		       COALESCE(esm.internal_sku, ''),
		       ev.status
		FROM external_variant_mappings ev
		JOIN external_product_mappings ip
		  ON ip.id = ev.product_mapping_id AND ip.merchant_id = ev.merchant_id
		JOIN integration_stores ist
		  ON ist.id = ip.integration_store_id AND ist.merchant_id = ev.merchant_id
		LEFT JOIN external_sku_mappings esm
		  ON esm.variant_mapping_id = ev.id AND esm.merchant_id = ev.merchant_id
		WHERE ev.merchant_id = $1
		ORDER BY ev.created_at DESC
		LIMIT $2`,
		merchantID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query variant mappings: %w", err)
	}
	defer rows.Close()

	out := make([]repositories.VariantMappingRow, 0, limit)
	for rows.Next() {
		var r repositories.VariantMappingRow
		if err := rows.Scan(&r.StoreID, &r.ShopID, &r.ItemID, &r.ModelID, &r.ShopeeSKU,
			&r.LoopaStoreID, &r.LoopaProductID, &r.LoopaVariantID, &r.InternalSKU, &r.Status); err != nil {
			return nil, fmt.Errorf("scan variant mapping: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate variant mappings: %w", err)
	}
	return out, nil
}

// InventoryStore implements repositories.InventoryRepository.
type InventoryStore struct {
	pool *pgxpool.Pool
}

func NewInventoryStore(pool *pgxpool.Pool) *InventoryStore {
	return &InventoryStore{pool: pool}
}

func (s *InventoryStore) UpsertSnapshot(ctx context.Context, merchantID, sku, warehouse string, snap allocation.Snapshot) error {
	if err := refuseLedgerManaged(ctx, s.pool, merchantID, sku); err != nil {
		return err
	}
	id, err := newUUID()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO inventory_snapshots
		    (id, merchant_id, internal_sku, warehouse_code, physical_qty, reserved_qty, safety_stock, source, captured_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'MANUAL', now())
		ON CONFLICT (merchant_id, internal_sku, warehouse_code) DO UPDATE SET
		    physical_qty = EXCLUDED.physical_qty,
		    reserved_qty = EXCLUDED.reserved_qty,
		    safety_stock = EXCLUDED.safety_stock,
		    source       = 'MANUAL',
		    version      = inventory_snapshots.version + 1,
		    captured_at  = now(),
		    updated_at   = now()`,
		id, merchantID, sku, warehouse, snap.Physical, snap.Reserved, snap.SafetyStock,
	)
	if err != nil {
		return fmt.Errorf("upsert snapshot: %w", err)
	}
	return nil
}

func (s *InventoryStore) GetAllocationState(ctx context.Context, merchantID, sku, warehouse string) (repositories.AllocationState, error) {
	var st repositories.AllocationState
	err := s.pool.QueryRow(ctx, `
		SELECT physical_qty, reserved_qty, safety_stock
		FROM inventory_snapshots
		WHERE merchant_id = $1 AND internal_sku = $2 AND warehouse_code = $3`,
		merchantID, sku, warehouse,
	).Scan(&st.Snapshot.Physical, &st.Snapshot.Reserved, &st.Snapshot.SafetyStock)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.AllocationState{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.AllocationState{}, fmt.Errorf("query snapshot: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT c.integration_store_id::text, a.mode, a.value, a.min_qty, a.max_qty
		FROM inventory_allocations a
		JOIN inventory_channels c ON c.id = a.channel_id AND c.merchant_id = a.merchant_id
		WHERE a.merchant_id = $1 AND a.internal_sku = $2 AND a.warehouse_code = $3
		  AND c.integration_store_id IS NOT NULL
		ORDER BY c.integration_store_id`,
		merchantID, sku, warehouse,
	)
	if err != nil {
		return repositories.AllocationState{}, fmt.Errorf("query allocations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			r    repositories.AllocationRule
			mode string
		)
		if err := rows.Scan(&r.StoreID, &mode, &r.Value, &r.Min, &r.Max); err != nil {
			return repositories.AllocationState{}, fmt.Errorf("scan allocation: %w", err)
		}
		r.Mode = allocation.Mode(mode)
		st.Rules = append(st.Rules, r)
	}
	if err := rows.Err(); err != nil {
		return repositories.AllocationState{}, fmt.Errorf("iterate allocations: %w", err)
	}
	return st, nil
}

// ReplaceAllocations runs in one transaction. The snapshot row is locked first, so
// concurrent allocation changes for the same SKU and warehouse run one after another.
func (s *InventoryStore) ReplaceAllocations(ctx context.Context, merchantID, sku, warehouse string,
	rules []repositories.AllocationRule, compute func(allocation.Snapshot) (allocation.Result, error)) (allocation.Result, error) {
	var out allocation.Result
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var snap allocation.Snapshot
		err := tx.QueryRow(ctx, `
			SELECT physical_qty, reserved_qty, safety_stock
			FROM inventory_snapshots
			WHERE merchant_id = $1 AND internal_sku = $2 AND warehouse_code = $3
			FOR UPDATE`,
			merchantID, sku, warehouse,
		).Scan(&snap.Physical, &snap.Reserved, &snap.SafetyStock)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock snapshot: %w", err)
		}

		res, err := compute(snap)
		if err != nil {
			return err // rolls back; stored rules are unchanged
		}

		if _, err := tx.Exec(ctx, `
			DELETE FROM inventory_allocations
			WHERE merchant_id = $1 AND internal_sku = $2 AND warehouse_code = $3`,
			merchantID, sku, warehouse,
		); err != nil {
			return fmt.Errorf("clear allocations: %w", err)
		}

		for _, r := range rules {
			channelID, err := resolveChannel(ctx, tx, merchantID, r.StoreID)
			if err != nil {
				return err
			}
			id, err := newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO inventory_allocations
				    (id, merchant_id, channel_id, internal_sku, warehouse_code, mode, value, min_qty, max_qty)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				id, merchantID, channelID, sku, warehouse, string(r.Mode), r.Value, r.Min, r.Max,
			); err != nil {
				return fmt.Errorf("insert allocation: %w", err)
			}
		}

		out = res
		return nil
	})
	if err != nil {
		return allocation.Result{}, err
	}
	return out, nil
}

// resolveChannel returns the inventory channel for a store, creating it on first use.
func resolveChannel(ctx context.Context, tx pgx.Tx, merchantID, storeID string) (string, error) {
	var providerID, providerCode string
	err := tx.QueryRow(ctx, `
		SELECT s.provider_id::text, p.code
		FROM integration_stores s
		JOIN integration_providers p ON p.id = s.provider_id
		WHERE s.id = $1 AND s.merchant_id = $2`,
		storeID, merchantID,
	).Scan(&providerID, &providerCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", repositories.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("query store for channel: %w", err)
	}

	id, err := newUUID()
	if err != nil {
		return "", err
	}
	var channelID string
	err = tx.QueryRow(ctx, `
		INSERT INTO inventory_channels (id, merchant_id, provider_id, integration_store_id, channel_code)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (merchant_id, provider_id, integration_store_id)
		DO UPDATE SET updated_at = now()
		RETURNING id::text`,
		id, merchantID, providerID, storeID, providerCode,
	).Scan(&channelID)
	if err != nil {
		return "", fmt.Errorf("upsert channel: %w", err)
	}
	return channelID, nil
}

func newUUID() (string, error) {
	id, err := shared.NewUUIDv7()
	if err != nil {
		return "", fmt.Errorf("new id: %w", err)
	}
	return id, nil
}

func mapError(what string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return fmt.Errorf("%w: %s already exists (%s)", repositories.ErrConflict, what, pgErr.ConstraintName)
	}
	return fmt.Errorf("insert %s: %w", what, err)
}

func (s *CatalogStore) FindLoopaVariant(ctx context.Context, merchantID, sku string) (repositories.LoopaVariantRef, error) {
	var ref repositories.LoopaVariantRef
	err := s.pool.QueryRow(ctx, `
		SELECT ev.loopa_variant_id, ip.loopa_store_id
		FROM external_sku_mappings esm
		JOIN external_variant_mappings ev ON ev.id = esm.variant_mapping_id AND ev.merchant_id = esm.merchant_id
		JOIN external_product_mappings ip ON ip.id = ev.product_mapping_id AND ip.merchant_id = esm.merchant_id
		WHERE esm.merchant_id = $1 AND esm.internal_sku = $2
		  AND esm.status = 'ACTIVE' AND ev.status = 'ACTIVE' AND ip.status = 'ACTIVE'`,
		merchantID, sku,
	).Scan(&ref.VariantID, &ref.StoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.LoopaVariantRef{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.LoopaVariantRef{}, fmt.Errorf("query loopa variant: %w", err)
	}
	return ref, nil
}

// UpsertSnapshotFromSource writes on-hand and reserved stock reported by Loopa.
// The safety stock stays as the merchant configured it.
func (s *InventoryStore) UpsertSnapshotFromSource(ctx context.Context, merchantID, sku, warehouse string,
	onHand, reserved int) (allocation.Snapshot, error) {
	if err := refuseLedgerManaged(ctx, s.pool, merchantID, sku); err != nil {
		return allocation.Snapshot{}, err
	}
	id, err := newUUID()
	if err != nil {
		return allocation.Snapshot{}, err
	}
	var snap allocation.Snapshot
	err = s.pool.QueryRow(ctx, `
		INSERT INTO inventory_snapshots
		    (id, merchant_id, internal_sku, warehouse_code, physical_qty, reserved_qty, safety_stock, source, captured_at)
		VALUES ($1, $2, $3, $4, $5, $6, 0, 'LOOPA_API', now())
		ON CONFLICT (merchant_id, internal_sku, warehouse_code) DO UPDATE SET
		    physical_qty = EXCLUDED.physical_qty,
		    reserved_qty = EXCLUDED.reserved_qty,
		    source       = 'LOOPA_API',
		    version      = inventory_snapshots.version + 1,
		    captured_at  = now(),
		    updated_at   = now()
		RETURNING physical_qty, reserved_qty, safety_stock`,
		id, merchantID, sku, warehouse, onHand, reserved,
	).Scan(&snap.Physical, &snap.Reserved, &snap.SafetyStock)
	if err != nil {
		return allocation.Snapshot{}, fmt.Errorf("upsert snapshot from source: %w", err)
	}
	return snap, nil
}

// refuseLedgerManaged keeps a single source of truth: stock of a SKU that exists
// in the SENTRIX product master changes only through ledger movements.
func refuseLedgerManaged(ctx context.Context, q querier, merchantID, sku string) error {
	var managed bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_variants WHERE merchant_id = $1 AND sku = $2)`,
		merchantID, sku).Scan(&managed); err != nil {
		return fmt.Errorf("check ledger-managed sku: %w", err)
	}
	if managed {
		return fmt.Errorf("%w: SKU is managed by the SENTRIX inventory ledger; post a movement instead", repositories.ErrPrecondition)
	}
	return nil
}
