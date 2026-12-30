package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/contracts/inventory"
)

// InventoryDirectory implements the Inventory context's published contract
// (contracts/inventory) on schema inventory.
type InventoryDirectory struct{ pool *pgxpool.Pool }

func NewInventoryDirectory(pool *pgxpool.Pool) *InventoryDirectory {
	return &InventoryDirectory{pool: pool}
}

var _ inventory.WarehouseDirectory = (*InventoryDirectory)(nil)

func (d *InventoryDirectory) ActiveWarehouses(ctx context.Context, merchantID string) ([]inventory.Warehouse, error) {
	rows, err := d.pool.Query(ctx, `
		SELECT id::text, code, name, created_at
		FROM inventory.warehouses
		WHERE merchant_id = $1 AND status = 'ACTIVE'
		ORDER BY created_at ASC, code ASC`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("list active warehouses: %w", err)
	}
	defer rows.Close()
	var out []inventory.Warehouse
	for rows.Next() {
		var w inventory.Warehouse
		if err := rows.Scan(&w.ID, &w.Code, &w.Name, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (d *InventoryDirectory) ResolveWarehouse(ctx context.Context, merchantID, idOrCode string) (inventory.Warehouse, bool, error) {
	var w inventory.Warehouse
	err := d.pool.QueryRow(ctx, `
		SELECT id::text, code, name, created_at FROM inventory.warehouses
		WHERE merchant_id = $1 AND (id::text = $2 OR UPPER(code) = UPPER($2))
		LIMIT 1`, merchantID, strings.TrimSpace(idOrCode)).Scan(&w.ID, &w.Code, &w.Name, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return inventory.Warehouse{}, false, nil
	}
	if err != nil {
		return inventory.Warehouse{}, false, fmt.Errorf("resolve warehouse: %w", err)
	}
	return w, true, nil
}
