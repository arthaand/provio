package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
)

// AirwayBillOrderStore reads the orders to print airway bills for
// (channelintegration.AirwayBillOrderReader).
type AirwayBillOrderStore struct{ pool *pgxpool.Pool }

func NewAirwayBillOrderStore(pool *pgxpool.Pool) *AirwayBillOrderStore {
	return &AirwayBillOrderStore{pool: pool}
}

var _ channelintegration.AirwayBillOrderReader = (*AirwayBillOrderStore)(nil)

// AirwayBillOrders returns the requested orders of the seller that lie in the
// caller's store scope; others are left out.
func (s *AirwayBillOrderStore) AirwayBillOrders(ctx context.Context, sellerID string, orderIDs []string, scope channelintegration.AirwayBillScope) ([]channelintegration.AirwayBillOrder, error) {
	allowed := make([]string, 0, len(scope.AllowedStores))
	for _, a := range scope.AllowedStores {
		if a = strings.ToUpper(strings.TrimSpace(a)); a != "" {
			allowed = append(allowed, a)
		}
	}
	rows, err := s.pool.Query(ctx, `
		SELECT o.id::text, o.external_order_sn,
		       COALESCE(o.raw_payload->'package_list'->0->>'package_number', ''),
		       upper(sc.code), COALESCE(o.channel_account_id::text, ''), o.order_status,
		       COALESCE(o.raw_payload->'package_list'->0->>'logistics_status', '')
		FROM commerce.orders o
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		WHERE o.merchant_id = $1 AND o.id = ANY($2::uuid[])
		  AND ($3 = '' OR upper(o.seller_store_id::text) = upper($3) OR upper(ss.store_code) = upper($3))
		  AND (NOT $4 OR upper(o.seller_store_id::text) = ANY($5::text[]) OR upper(ss.store_code) = ANY($5::text[]))`,
		sellerID, orderIDs, strings.TrimSpace(scope.StoreID), scope.Restricted, allowed)
	if err != nil {
		return nil, fmt.Errorf("query airway bill orders: %w", err)
	}
	defer rows.Close()
	var out []channelintegration.AirwayBillOrder
	for rows.Next() {
		var o channelintegration.AirwayBillOrder
		if err := rows.Scan(&o.OrderID, &o.OrderSN, &o.PackageNumber, &o.ChannelCode, &o.ChannelAccountID, &o.Status, &o.LogisticsStatus); err != nil {
			return nil, fmt.Errorf("scan airway bill order: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
