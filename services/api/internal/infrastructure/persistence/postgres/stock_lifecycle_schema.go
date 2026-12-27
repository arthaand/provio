package postgres

import (
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed stock_lifecycle_0030.sql
var stockLifecycleSchema string

//go:embed return_adds_stock_0066.sql
var returnAddsStockSchema string

// EnsureStockLifecycleSchema applies migrations 0030 and 0066 (idempotent):
// returns, sync quarantine and the order event queue.
func EnsureStockLifecycleSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, stockLifecycleSchema); err != nil {
		return err
	}
	var done bool // an ALTER would lock the table at every start
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = 'inventory' AND table_name = 'order_returns' AND column_name = 'adds_stock')`).Scan(&done); err != nil || done {
		return err
	}
	_, err := pool.Exec(ctx, returnAddsStockSchema)
	return err
}
