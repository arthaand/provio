package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
