package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/application/channelintegration"
)

// queueOrderEvent queues a verified order_status_push webhook (audit F-07).
// The payload carries the order SN, its new status and Shopee's update_time,
// which lets the consumer drop events older than the stored order.
func queueOrderEvent(ctx context.Context, tx pgx.Tx, merchantID, shopID, externalEventID string, raw []byte) error {
	var push struct {
		Data struct {
			OrderSN    string `json:"ordersn"`
			Status     string `json:"status"`
			UpdateTime int64  `json:"update_time"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &push); err != nil || strings.TrimSpace(push.Data.OrderSN) == "" {
		return nil // not an order event we can act on; it stays in the inbox/outbox
	}
	var updated *time.Time
	if push.Data.UpdateTime > 0 {
		t := time.Unix(push.Data.UpdateTime, 0).UTC()
		updated = &t
	}
	id, err := newUUID()
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO channel_order_events
		    (id, merchant_id, channel_code, external_shop_id, external_event_id, order_sn, event_status, event_update_time)
		VALUES ($1, $2, 'SHOPEE', $3, $4, $5, NULLIF($6, ''), $7)
		ON CONFLICT (channel_code, external_event_id) DO NOTHING`,
		id, merchantID, shopID, truncateStr(externalEventID, 200), truncateStr(push.Data.OrderSN, 100),
		truncateStr(push.Data.Status, 40), updated)
	if err != nil {
		return fmt.Errorf("queue order event: %w", err)
	}
	return nil
}

func (s *ShopeeIntegrationStore) PendingOrderEvents(ctx context.Context, limit int) ([]channelintegration.ChannelOrderEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, merchant_id::text, external_shop_id, order_sn, COALESCE(event_status, ''), event_update_time, attempts
		FROM channel_order_events
		WHERE status = 'PENDING'
		ORDER BY received_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("query order events: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (channelintegration.ChannelOrderEvent, error) {
		var e channelintegration.ChannelOrderEvent
		return e, r.Scan(&e.ID, &e.MerchantID, &e.ShopID, &e.OrderSN, &e.Status, &e.UpdateTime, &e.Attempts)
	})
}

func (s *ShopeeIntegrationStore) FinishOrderEvents(ctx context.Context, ids []string, status, errMsg string) error {
	if len(ids) == 0 {
		return nil
	}
	var err error
	switch status {
	case "PROCESSED", "STALE":
		_, err = s.pool.Exec(ctx, `
			UPDATE channel_order_events SET status = $2, processed_at = now(), attempts = attempts + 1
			WHERE id = ANY($1::uuid[])`, ids, status)
	case "RETRY":
		_, err = s.pool.Exec(ctx, `
			UPDATE channel_order_events
			SET attempts = attempts + 1, last_error = $2,
			    status = CASE WHEN attempts + 1 >= 5 THEN 'FAILED' ELSE 'PENDING' END,
			    processed_at = CASE WHEN attempts + 1 >= 5 THEN now() END
			WHERE id = ANY($1::uuid[])`, ids, truncateStr(errMsg, 1000))
	default:
		return fmt.Errorf("unknown order event status %q", status)
	}
	return err
}

func (s *ShopeeIntegrationStore) OrderUpdateTimes(ctx context.Context, sellerID, channelCode string, orderSNs []string) (map[string]time.Time, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT o.external_order_sn, o.status_updated_at
		FROM orders o
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		WHERE o.merchant_id = $1 AND sc.code = $2 AND o.external_order_sn = ANY($3::text[])
		  AND o.status_updated_at IS NOT NULL`, sellerID, channelCode, orderSNs)
	if err != nil {
		return nil, fmt.Errorf("query order update times: %w", err)
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var sn string
		var at time.Time
		if err := rows.Scan(&sn, &at); err != nil {
			return nil, err
		}
		out[sn] = at
	}
	return out, rows.Err()
}
