// Package inventory is the published contract of the Inventory bounded context
// for other modules (architecture review R3). Modules read inventory data
// through these interfaces instead of querying schema inventory themselves;
// the PostgreSQL implementation lives in infrastructure/persistence/postgres.
package inventory

import (
	"context"
	"time"
)

// Warehouse is the public view of a warehouse.
type Warehouse struct {
	ID        string
	Code      string
	Name      string
	CreatedAt time.Time
}

// WarehouseDirectory lists a merchant's warehouses.
type WarehouseDirectory interface {
	// ActiveWarehouses returns the merchant's ACTIVE warehouses by creation
	// time, then code (the oldest one is the merchant's default warehouse).
	ActiveWarehouses(ctx context.Context, merchantID string) ([]Warehouse, error)
	// ResolveWarehouse finds a warehouse by ID or code (any status).
	ResolveWarehouse(ctx context.Context, merchantID, idOrCode string) (Warehouse, bool, error)
}
