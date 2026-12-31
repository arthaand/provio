package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/ports/repositories"
)

// UnifiedOrderQueryStore reads the unified orders page one tab at a time.
type UnifiedOrderQueryStore struct{ pool *pgxpool.Pool }

func NewUnifiedOrderQueryStore(pool *pgxpool.Pool) *UnifiedOrderQueryStore {
	return &UnifiedOrderQueryStore{pool: pool}
}

var _ channelintegration.UnifiedOrderQueries = (*UnifiedOrderQueryStore)(nil)

// Shopee's package logistics status: arranged once it left "not started/ready".
const arrangedSQL = `COALESCE(o.raw_payload->'package_list'->0->>'logistics_status', '') NOT IN ('', 'LOGISTICS_NOT_START', 'LOGISTICS_READY')`

// tabSQL is the SQL of a status tab, the same rules as the web tabs (status-tabs.tsx).
func tabSQL(tab string) string {
	switch tab {
	case "UNPAID", "SHIPPED", "COMPLETED", "TO_RETURN", "CANCELLED":
		return "o.order_status = '" + tab + "'"
	case "TO_ARRANGE":
		return "(o.order_status = 'READY_TO_SHIP' AND NOT " + arrangedSQL + ")"
	case "TO_PICKUP":
		return "(o.order_status = 'PROCESSED' OR (o.order_status = 'READY_TO_SHIP' AND " + arrangedSQL + "))"
	case "READY":
		return "o.order_status IN ('READY_TO_SHIP', 'PROCESSED')"
	}
	return "TRUE"
}

// unifiedOrderWhere is the date, marketplace and tab filter, numbered from $first.
func unifiedOrderWhere(f channelintegration.UnifiedOrderFilter, first int) (string, []any) {
	var b strings.Builder
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", first+len(args)-1)
	}
	if f.From != "" {
		b.WriteString(" AND (o.order_date AT TIME ZONE 'Asia/Jakarta')::date >= " + arg(f.From) + "::date")
	}
	if f.To != "" {
		b.WriteString(" AND (o.order_date AT TIME ZONE 'Asia/Jakarta')::date <= " + arg(f.To) + "::date")
	}
	if f.Channel != "" {
		p := arg(strings.ToLower(f.Channel))
		b.WriteString(" AND EXISTS (SELECT 1 FROM sales_channels csc WHERE csc.id = o.sales_channel_id AND (" +
			"regexp_replace(lower(csc.name), '[^a-z0-9]', '', 'g') = regexp_replace(" + p + ", '[^a-z0-9]', '', 'g') OR " +
			"regexp_replace(lower(csc.code), '[^a-z0-9]', '', 'g') = regexp_replace(" + p + ", '[^a-z0-9]', '', 'g')))")
	}
	if f.Tab != "" && f.Tab != "ALL" {
		b.WriteString(" AND " + tabSQL(f.Tab))
	}
	return b.String(), args
}

func (s *UnifiedOrderQueryStore) FilteredUnifiedOrders(ctx context.Context, sellerID, storeFilter string, f channelintegration.UnifiedOrderFilter) ([]channelintegration.UnifiedOrderView, error) {
	return queryUnifiedOrders(ctx, s.pool, sellerID, storeFilter, f)
}

func (s *UnifiedOrderQueryStore) UnifiedOrderSummary(ctx context.Context, sellerID, storeFilter string, f channelintegration.UnifiedOrderFilter) (channelintegration.OrderSummary, error) {
	out := channelintegration.OrderSummary{Tabs: map[string]int{}, Channels: []channelintegration.ChannelShipCount{}, Months: []string{}}
	storeSQL := ` AND ($2 = '' OR o.seller_store_id::text = ANY(string_to_array($2, ',')) OR UPPER(COALESCE(ss.store_code, '')) = ANY(string_to_array(UPPER($2), ',')))`
	base := `FROM orders o JOIN sales_channels sc ON sc.id = o.sales_channel_id LEFT JOIN seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id WHERE o.merchant_id = $1` + storeSQL

	// Tab counts within the date range and marketplace.
	tabFilter := f
	tabFilter.Tab = ""
	where, args := unifiedOrderWhere(tabFilter, 3)
	tabs := []string{"ALL", "UNPAID", "TO_ARRANGE", "TO_PICKUP", "SHIPPED", "COMPLETED", "TO_RETURN", "CANCELLED"}
	cols := make([]string, len(tabs))
	for i, t := range tabs {
		cols[i] = "count(*) FILTER (WHERE " + tabSQL(t) + ")"
	}
	counts := make([]int, len(tabs))
	dst := make([]any, len(tabs))
	for i := range counts {
		dst[i] = &counts[i]
	}
	if err := s.pool.QueryRow(ctx, `SELECT `+strings.Join(cols, ", ")+` `+base+where,
		append([]any{sellerID, storeFilter}, args...)...).Scan(dst...); err != nil {
		return out, fmt.Errorf("count order tabs: %w", err)
	}
	for i, t := range tabs {
		out.Tabs[t] = counts[i]
	}

	// Shipments still due per marketplace, every date (the store's work list).
	rows, err := s.pool.Query(ctx, `
		SELECT sc.name,
		       count(*) FILTER (WHERE `+tabSQL("TO_ARRANGE")+`),
		       count(*) FILTER (WHERE `+tabSQL("TO_PICKUP")+`)
		`+base+` AND o.order_status IN ('READY_TO_SHIP', 'PROCESSED')
		GROUP BY sc.name`, sellerID, storeFilter)
	if err != nil {
		return out, fmt.Errorf("count shipments per channel: %w", err)
	}
	for rows.Next() {
		var c channelintegration.ChannelShipCount
		if err := rows.Scan(&c.Channel, &c.Arrange, &c.Pickup); err != nil {
			rows.Close()
			return out, err
		}
		out.Channels = append(out.Channels, c)
	}
	rows.Close()

	// Months with orders, for the month picker.
	mrows, err := s.pool.Query(ctx, `
		SELECT DISTINCT to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM') AS m `+base+`
		  AND o.order_date > now() - interval '24 months'
		ORDER BY m DESC`, sellerID, storeFilter)
	if err != nil {
		return out, fmt.Errorf("order months: %w", err)
	}
	defer mrows.Close()
	for mrows.Next() {
		var m string
		if err := mrows.Scan(&m); err != nil {
			return out, err
		}
		out.Months = append(out.Months, m)
	}
	return out, mrows.Err()
}

func (s *UnifiedOrderQueryStore) UnifiedOrderRaw(ctx context.Context, sellerID, orderID string) (map[string]any, string, error) {
	var raw []byte
	var store string
	err := s.pool.QueryRow(ctx, `
		SELECT o.raw_payload, COALESCE(ss.store_code, '')
		FROM orders o LEFT JOIN seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		WHERE o.merchant_id = $1 AND o.id::text = $2`, sellerID, orderID).Scan(&raw, &store)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", repositories.ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return SanitizeOrderPayloadForDisplay(raw), store, nil
}

// queryUnifiedOrders lists the orders of the unified orders page. The filter
// narrows them to a status tab, a date range (WIB days) and a marketplace in
// SQL, so the page only downloads the orders it shows.
func queryUnifiedOrders(ctx context.Context, pool *pgxpool.Pool, sellerID, sellerStoreID string, f channelintegration.UnifiedOrderFilter) ([]channelintegration.UnifiedOrderView, error) {
	where, args := unifiedOrderWhere(f, 3)
	rawCol := "o.raw_payload"
	if !f.IncludeRaw {
		rawCol = "NULL::jsonb"
	}
	rows, err := pool.Query(ctx, `
		WITH page_orders AS (
		    SELECT o.id,
		           o.merchant_id,
		           o.sales_channel_id,
		           o.seller_store_id,
		           o.channel_account_id,
		           o.warehouse_id,
		           o.external_order_sn,
		           o.idempotency_key,
		           o.external_status,
		           o.order_status,
		           o.shipping_city,
		           o.shipping_province,
		           o.payment_method,
		           o.buyer_paid_amount,
		           o.order_date,
		           o.raw_payload,
		           ss.store_code AS seller_store_code,
		           ss.store_name AS seller_store_name
		    FROM orders o
		    LEFT JOIN seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		    WHERE o.merchant_id = $1
		      AND ($2 = '' OR o.seller_store_id::text = ANY(string_to_array($2, ',')) OR UPPER(COALESCE(ss.store_code, '')) = ANY(string_to_array(UPPER($2), ',')))`+where+`
		    ORDER BY o.order_date DESC
		    LIMIT 2500
		),
		item_summary AS (
		    SELECT oi.order_id,
		           (array_agg(oi.internal_sku ORDER BY oi.created_at ASC))[1] AS internal_sku,
		           (array_agg(oi.external_sku ORDER BY oi.created_at ASC))[1] AS external_sku,
		           (array_agg(oi.product_name ORDER BY oi.created_at ASC))[1] AS product_name,
		           COALESCE(sum(oi.quantity), 1)::int AS total_qty
		    FROM order_items oi
		    JOIN page_orders po ON po.id = oi.order_id AND po.merchant_id = oi.merchant_id
		    GROUP BY oi.order_id
		)
		SELECT o.id::text,
		       o.external_order_sn,
		       COALESCE(o.idempotency_key, lower(sc.name) || '|' || o.external_order_sn),
		       COALESCE(o.seller_store_code, 'UNASSIGNED'),
		       COALESCE(o.seller_store_name, 'Unassigned Store'),
		       sc.name,
		       COALESCE(ca.store_name, sc.name),
		       COALESCE(o.external_status, o.order_status),
		       o.order_status,
		       COALESCE(w.code, 'WH-UTAMA'),
		       COALESCE(o.shipping_city, '—'),
		       COALESCE(o.shipping_province, 'ID'),
		       COALESCE(first_item.internal_sku, '—'),
		       COALESCE(first_item.external_sku, '—'),
		       COALESCE(first_item.product_name, '—'),
		       COALESCE(first_item.total_qty, 1),
		       o.buyer_paid_amount::float8,
		       mfd.escrow_amount::float8,
		       COALESCE(mfd.verification_status, 'ESTIMATED'),
		       COALESCE(NULLIF(o.payment_method, ''), sc.name || ' Escrow'),
		       o.order_date,
		       `+rawCol+`
		FROM page_orders o
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		LEFT JOIN channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
		LEFT JOIN warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
		LEFT JOIN item_summary first_item ON first_item.order_id = o.id
		ORDER BY o.order_date DESC`, append([]any{sellerID, strings.TrimSpace(sellerStoreID)}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("query unified orders: %w", err)
	}
	defer rows.Close()

	out := []channelintegration.UnifiedOrderView{}
	for rows.Next() {
		var (
			v       channelintegration.UnifiedOrderView
			ordDate time.Time
			rawJSON []byte
		)
		if err := rows.Scan(
			&v.ID, &v.ExternalOrderSN, &v.IdempotencyKey,
			&v.SellerStoreCode, &v.SellerStoreName,
			&v.Channel, &v.ChannelAccountName,
			&v.ExternalStatus, &v.CanonicalStatus,
			&v.WarehouseCode, &v.DestinationCity, &v.DestinationZone,
			&v.SKU, &v.ExternalSKU, &v.ProductName, &v.Quantity,
			&v.BuyerPaidAmount, &v.EstimatedIncome, &v.IncomeStatus, &v.PaymentMethod, &ordDate, &rawJSON,
		); err != nil {
			return nil, fmt.Errorf("scan unified order: %w", err)
		}
		// Keep the absolute instant and timezone explicit; clients render it in
		// the merchant's display timezone instead of inheriting the server TZ.
		v.OrderDate = ordDate.UTC().Format(time.RFC3339Nano)
		switch v.CanonicalStatus {
		case "COMPLETED", "SHIPPED":
			v.ReservationStatus = "COMMITTED"
		case "CANCELLED":
			v.ReservationStatus = "RELEASED"
		default:
			v.ReservationStatus = "RESERVED"
		}
		if f.IncludeRaw {
			v.RawPayload = SanitizeOrderPayloadForDisplay(rawJSON)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, attachUnifiedOrderDetails(ctx, pool, sellerID, out)
}
