package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
)

// sellerStoreWriter holds store edits; ChannelIntegrationStore embeds it (kept separate to keep that type small).
type sellerStoreWriter struct {
	pool *pgxpool.Pool
}

// UpdateSellerStore saves edits to one of the seller's stores; nil input fields keep their value.
func (s *sellerStoreWriter) UpdateSellerStore(ctx context.Context, in channelintegration.UpdateSellerStoreInput) (channelintegration.SellerStore, error) {
	var out channelintegration.SellerStore
	err := s.pool.QueryRow(ctx, `
		UPDATE seller_stores SET
		    store_code           = COALESCE($3, store_code),
		    store_name           = COALESCE($4, store_name),
		    description          = CASE WHEN $5::text IS NULL THEN description ELSE NULLIF($5, '') END,
		    inventory_mode       = COALESCE($6, inventory_mode),
		    default_warehouse_id = CASE WHEN $7::text IS NULL THEN default_warehouse_id ELSE NULLIF($7, '')::uuid END,
		    status               = COALESCE($8, status),
		    logo_url             = CASE WHEN $9::text IS NULL THEN logo_url ELSE NULLIF($9, '') END,
		    updated_at           = now()
		WHERE id = $1::uuid AND seller_id = $2::uuid AND status <> 'ARCHIVED'
		RETURNING id::text, seller_id::text, store_code, store_name, COALESCE(description, ''),
		          inventory_mode, COALESCE(default_warehouse_id::text, ''), max_marketplace_connections, status, created_at,
		          COALESCE(logo_url, '')`,
		in.StoreID, in.SellerID, in.StoreCode, in.StoreName, in.Description, in.InventoryMode, in.DefaultWarehouseID, in.Status, in.LogoURL,
	).Scan(
		&out.ID,
		&out.SellerID,
		&out.StoreCode,
		&out.StoreName,
		&out.Description,
		&out.InventoryMode,
		&out.DefaultWarehouseID,
		&out.MaxMarketplaceConnections,
		&out.Status,
		&out.CreatedAt,
		&out.LogoURL,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return channelintegration.SellerStore{}, channelintegration.ErrStoreNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505": // unique (seller_id, store_code)
				return channelintegration.SellerStore{}, channelintegration.ErrStoreCodeConflict
			case "23503", "22P02": // warehouse not owned by this seller / malformed uuid
				return channelintegration.SellerStore{}, fmt.Errorf("%w: invalid default_warehouse_id", channelintegration.ErrInvalidInput)
			}
		}
		return channelintegration.SellerStore{}, fmt.Errorf("update seller store: %w", err)
	}
	out.ChannelAccounts = []channelintegration.ChannelAccountView{}
	return out, nil
}
