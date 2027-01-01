package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/synchub"
)

// sameAccountRouteError rejects a same-channel route (e.g. Shopee → PROViO → Shopee) whose source and
// destination resolve to the same marketplace account: the job would read the products from a shop and
// write them straight back to that same shop. An explicit identical pair is refused; with no explicit
// accounts, the store must have at least two connected accounts of that channel.
func sameAccountRouteError(ctx context.Context, pool *pgxpool.Pool, in synchub.StartProductSyncInput, route synchub.RouteSpec) error {
	if route.InboundChannel == "" || len(route.OutboundChannels) != 1 || route.OutboundChannels[0] != route.InboundChannel {
		return nil
	}
	src, dst := strings.TrimSpace(in.SourceAccountID), strings.TrimSpace(in.DestAccountID)
	if src != "" && src == dst {
		return fmt.Errorf("%w: akun sumber dan akun tujuan sama; pilih akun tujuan lain atau gunakan mode Salin antar toko", synchub.ErrInvalidScope)
	}
	storeID := strings.TrimSpace(in.StoreID)
	if storeID == "" || (src != "" && dst != "") {
		return nil
	}
	var n int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE ca.merchant_id = $1 AND sc.code = $2 AND ca.connection_status = 'CONNECTED'
		  AND ca.seller_store_id::text = $3`, in.SellerID, route.InboundChannel, storeID).Scan(&n); err != nil {
		return err
	}
	if n < 2 {
		return fmt.Errorf("%w: toko ini hanya punya 1 akun %s, jadi sumber dan tujuan sama; gunakan mode Salin antar toko untuk menyalin ke toko lain", synchub.ErrInvalidScope, route.InboundChannel)
	}
	return nil
}
