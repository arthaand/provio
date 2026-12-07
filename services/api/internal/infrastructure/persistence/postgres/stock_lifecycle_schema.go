package postgres

import (
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed stock_lifecycle_0030.sql
var stockLifecycleSchema string

// EnsureStockLifecycleSchema applies migration 0030 (idempotent): returns,
// sync quarantine and the order event queue.
func EnsureStockLifecycleSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, stockLifecycleSchema)
	return err
}
