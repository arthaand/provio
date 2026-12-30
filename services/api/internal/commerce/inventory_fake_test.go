package commerce

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/contracts/inventory"
)

// testWarehouses implements the Inventory contract for this package's tests
// (the PostgreSQL implementation lives in persistence, which imports commerce).
type testWarehouses struct{ pool *pgxpool.Pool }

func (d testWarehouses) ActiveWarehouses(ctx context.Context, merchantID string) ([]inventory.Warehouse, error) {
	rows, err := d.pool.Query(ctx, `
		SELECT id::text, code, name, created_at FROM inventory.warehouses
		WHERE merchant_id = $1 AND status = 'ACTIVE' ORDER BY created_at, code`, merchantID)
	if err != nil {
		return nil, err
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

func (d testWarehouses) ResolveWarehouse(ctx context.Context, merchantID, idOrCode string) (inventory.Warehouse, bool, error) {
	var w inventory.Warehouse
	err := d.pool.QueryRow(ctx, `SELECT id::text, code, name, created_at FROM inventory.warehouses
		WHERE merchant_id = $1 AND (id::text = $2 OR UPPER(code) = UPPER($2)) LIMIT 1`, merchantID, idOrCode).
		Scan(&w.ID, &w.Code, &w.Name, &w.CreatedAt)
	if err != nil {
		return inventory.Warehouse{}, false, nil
	}
	return w, true, nil
}
