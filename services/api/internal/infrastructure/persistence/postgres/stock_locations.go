package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/ports/repositories"
)

func (s *StockStore) ListWarehouseLocations(ctx context.Context, merchantID, warehouseID string) ([]repositories.WarehouseLocation, error) {
	warehouseID = strings.TrimSpace(warehouseID)
	rows, err := s.pool.Query(ctx, `
		SELECT wl.id::text,
		       wl.warehouse_id::text,
		       COALESCE(w.code, ''),
		       COALESCE(w.name, ''),
		       wl.location_code,
		       wl.zone_code,
		       COALESCE(wl.aisle_code, ''),
		       COALESCE(wl.rack_code, ''),
		       COALESCE(wl.bin_code, ''),
		       wl.location_type,
		       wl.max_capacity,
		       wl.occupied_qty,
		       wl.status,
		       wl.created_at,
		       wl.updated_at
		FROM warehouse_locations wl
		JOIN warehouses w ON w.id = wl.warehouse_id AND w.merchant_id = wl.merchant_id
		WHERE wl.merchant_id = $1
		  AND ($2 = '' OR wl.warehouse_id::text = $2)
		ORDER BY w.code, wl.zone_code, wl.location_code`,
		merchantID, warehouseID,
	)
	if err != nil {
		return nil, fmt.Errorf("query warehouse_locations: %w", err)
	}
	defer rows.Close()

	out := []repositories.WarehouseLocation{}
	for rows.Next() {
		var loc repositories.WarehouseLocation
		if err := rows.Scan(
			&loc.ID,
			&loc.WarehouseID,
			&loc.WarehouseCode,
			&loc.WarehouseName,
			&loc.LocationCode,
			&loc.ZoneCode,
			&loc.AisleCode,
			&loc.RackCode,
			&loc.BinCode,
			&loc.LocationType,
			&loc.MaxCapacity,
			&loc.OccupiedQty,
			&loc.Status,
			&loc.CreatedAt,
			&loc.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan warehouse_location: %w", err)
		}
		out = append(out, loc)
	}
	return out, rows.Err()
}

func (s *StockStore) CreateWarehouseLocation(ctx context.Context, merchantID string, in repositories.WarehouseLocationInput) (repositories.WarehouseLocation, error) {
	id, err := newUUID()
	if err != nil {
		return repositories.WarehouseLocation{}, err
	}
	var out repositories.WarehouseLocation
	err = s.pool.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO warehouse_locations
			    (id, merchant_id, warehouse_id, location_code, zone_code, aisle_code, rack_code, bin_code,
			     location_type, max_capacity, occupied_qty, status)
			VALUES ($1, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			RETURNING id, merchant_id, warehouse_id, location_code, zone_code, aisle_code, rack_code, bin_code,
			          location_type, max_capacity, occupied_qty, status, created_at, updated_at
		)
		SELECT i.id::text, i.warehouse_id::text, COALESCE(w.code, ''), COALESCE(w.name, ''),
		       i.location_code, i.zone_code, COALESCE(i.aisle_code, ''), COALESCE(i.rack_code, ''), COALESCE(i.bin_code, ''),
		       i.location_type, i.max_capacity, i.occupied_qty, i.status, i.created_at, i.updated_at
		FROM inserted i
		JOIN warehouses w ON w.id = i.warehouse_id AND w.merchant_id = i.merchant_id`,
		id, merchantID, in.WarehouseID, in.LocationCode, in.ZoneCode,
		nullStr(in.AisleCode), nullStr(in.RackCode), nullStr(in.BinCode),
		in.LocationType, in.MaxCapacity, in.OccupiedQty, in.Status,
	).Scan(
		&out.ID,
		&out.WarehouseID,
		&out.WarehouseCode,
		&out.WarehouseName,
		&out.LocationCode,
		&out.ZoneCode,
		&out.AisleCode,
		&out.RackCode,
		&out.BinCode,
		&out.LocationType,
		&out.MaxCapacity,
		&out.OccupiedQty,
		&out.Status,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		return repositories.WarehouseLocation{}, mapError("warehouse_location", err)
	}
	return out, nil
}

func (s *StockStore) UpdateWarehouseLocation(ctx context.Context, merchantID, locationID string, in repositories.WarehouseLocationInput) (repositories.WarehouseLocation, error) {
	var out repositories.WarehouseLocation
	err := s.pool.QueryRow(ctx, `
		WITH updated AS (
			UPDATE warehouse_locations
			SET zone_code     = COALESCE(NULLIF($3, ''), zone_code),
			    aisle_code    = $4,
			    rack_code     = $5,
			    bin_code      = $6,
			    location_type = COALESCE(NULLIF($7, ''), location_type),
			    max_capacity  = $8,
			    occupied_qty  = $9,
			    status        = COALESCE(NULLIF($10, ''), status),
			    updated_at    = now()
			WHERE id = $1::uuid AND merchant_id = $2::uuid
			RETURNING id, merchant_id, warehouse_id, location_code, zone_code, aisle_code, rack_code, bin_code,
			          location_type, max_capacity, occupied_qty, status, created_at, updated_at
		)
		SELECT u.id::text, u.warehouse_id::text, COALESCE(w.code, ''), COALESCE(w.name, ''),
		       u.location_code, u.zone_code, COALESCE(u.aisle_code, ''), COALESCE(u.rack_code, ''), COALESCE(u.bin_code, ''),
		       u.location_type, u.max_capacity, u.occupied_qty, u.status, u.created_at, u.updated_at
		FROM updated u
		JOIN warehouses w ON w.id = u.warehouse_id AND w.merchant_id = u.merchant_id`,
		locationID, merchantID, in.ZoneCode, nullStr(in.AisleCode), nullStr(in.RackCode), nullStr(in.BinCode),
		in.LocationType, in.MaxCapacity, in.OccupiedQty, in.Status,
	).Scan(
		&out.ID,
		&out.WarehouseID,
		&out.WarehouseCode,
		&out.WarehouseName,
		&out.LocationCode,
		&out.ZoneCode,
		&out.AisleCode,
		&out.RackCode,
		&out.BinCode,
		&out.LocationType,
		&out.MaxCapacity,
		&out.OccupiedQty,
		&out.Status,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.WarehouseLocation{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.WarehouseLocation{}, mapError("warehouse_location", err)
	}
	return out, nil
}

func (s *StockStore) DeleteWarehouseLocation(ctx context.Context, merchantID, locationID string) error {
	ct, err := s.pool.Exec(ctx, `
		DELETE FROM warehouse_locations WHERE id = $1::uuid AND merchant_id = $2::uuid`,
		locationID, merchantID,
	)
	if err != nil {
		return mapError("warehouse_location", err)
	}
	if ct.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}
	return nil
}

func (s *StockStore) ListTransfers(ctx context.Context, merchantID string, limit int) ([]repositories.StockTransferView, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT out_l.id::text,
		       COALESCE(NULLIF(out_l.reference_id, ''), 'TRF-' || upper(left(out_l.id::text, 8))),
		       v.sku,
		       COALESCE(p.name, ''),
		       w_src.code,
		       COALESCE(w_dst.code, ''),
		       ABS(out_l.quantity),
		       COALESCE(out_l.reason, ''),
		       'RECEIVED',
		       out_l.created_at
		FROM inventory_ledger out_l
		JOIN product_variants v ON v.id = out_l.variant_id AND v.merchant_id = out_l.merchant_id
		LEFT JOIN products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id
		JOIN warehouses w_src ON w_src.id = out_l.warehouse_id AND w_src.merchant_id = out_l.merchant_id
		LEFT JOIN inventory_ledger in_l
		       ON in_l.merchant_id = out_l.merchant_id
		      AND in_l.correlation_id = out_l.correlation_id
		      AND in_l.movement_type = 'STOCK_TRANSFER_IN'
		      AND in_l.variant_id = out_l.variant_id
		LEFT JOIN warehouses w_dst ON w_dst.id = in_l.warehouse_id AND w_dst.merchant_id = in_l.merchant_id
		WHERE out_l.merchant_id = $1
		  AND out_l.movement_type = 'STOCK_TRANSFER_OUT'
		ORDER BY out_l.created_at DESC
		LIMIT $2`,
		merchantID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query transfers: %w", err)
	}
	defer rows.Close()
	out := []repositories.StockTransferView{}
	for rows.Next() {
		var t repositories.StockTransferView
		if err := rows.Scan(
			&t.ID, &t.TransferNo, &t.SKU, &t.ProductName,
			&t.SourceWarehouse, &t.TargetWarehouse, &t.Quantity,
			&t.Reason, &t.Status, &t.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan transfer: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
