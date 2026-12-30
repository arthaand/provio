package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ConnectedMerchantIDs lists active merchants with an active store and a
// connected channel: the ones a demand forecast is made for.
func ConnectedMerchantIDs(ctx context.Context, pool *pgxpool.Pool) []string {
	rows, err := pool.Query(ctx, `
		SELECT m.id::text
		FROM merchants m
		WHERE m.status = 'ACTIVE'
		  AND EXISTS (SELECT 1 FROM seller_stores ss WHERE ss.seller_id = m.id AND ss.status = 'ACTIVE')
		  AND EXISTS (SELECT 1 FROM channel_accounts ca WHERE ca.merchant_id = m.id AND ca.connection_status = 'CONNECTED')`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
