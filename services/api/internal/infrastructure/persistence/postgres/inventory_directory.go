package postgres

import (
	"context"
	"fmt"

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
