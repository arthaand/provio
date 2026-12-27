package finance

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// "Informasi Saldo Transaksi": the seller balance at Shopee, and whether every order of
// the profit and loss statement was paid what it should.

// What became of an order's payout.
const (
	PayoutMatched   = "MATCHED"   // received exactly
	PayoutDifferent = "DIFFERENT" // received another amount
	PayoutLate      = "LATE"      // completed, nothing received
	PayoutWaiting   = "WAITING"   // not completed: Shopee still holds it
	PayoutUnknown   = "UNKNOWN"   // completed before the stored balance history
)

// BalanceShop is the seller balance of one Shopee shop.
type BalanceShop struct {
	ChannelAccountID string     `json:"channel_account_id"`
	ShopName         string     `json:"shop_name"`
	StoreCode        string     `json:"store_code"`
	Balance          *float64   `json:"balance"` // after the latest movement
	BalanceAt        *time.Time `json:"balance_at"`
	Pending          *float64   `json:"pending"` // held by Shopee
	SyncedFrom       *time.Time `json:"synced_from"`
	SyncedTo         *time.Time `json:"synced_to"`
	Error            string     `json:"error"`
}

// PayoutGroup sums the orders of one payout status.
type PayoutGroup struct {
	Orders   int     `json:"orders"`
	Expected float64 `json:"expected"`
	Received float64 `json:"received"`
}

// BalanceMovement sums one category of movements in the period.
type BalanceMovement struct {
	Category string  `json:"category"`
	Count    int     `json:"count"`
	In       float64 `json:"in"`
	Out      float64 `json:"out"`
}

// BalanceOverview answers for the orders placed in the period (the same as the profit and
// loss statement) and, separately, for the balance movements in it.
type BalanceOverview struct {
	From  string        `json:"from"`
	To    string        `json:"to"`
	Shops []BalanceShop `json:"shops"`

	AvailableMonths []string `json:"available_months"`

	// Profit and loss statement to payout.
	NetSales        float64 `json:"net_sales"`
	MarketplaceFees float64 `json:"marketplace_fees"`
	AdsTopUp        float64 `json:"ads_topup"`
	OtherSales      float64 `json:"other_sales"` // paid outside the Shopee balance, or not known yet
	OtherOrders     int     `json:"other_orders"`
	Expected        float64 `json:"expected"`

	Payouts map[string]PayoutGroup `json:"payouts"`
	// Amounts booked on the balance for these orders besides the payout itself.
	OrderAdjustments float64 `json:"order_adjustments"`

	Movements []BalanceMovement `json:"movements"`
	Opening   *float64          `json:"opening"` // nil when the history does not reach it
	Closing   *float64          `json:"closing"`
	// NotInPnL is what the balance gained or lost in the period outside the statement.
	NotInPnL float64 `json:"not_in_pnl"`
}

// PayoutRow is one order against the balance.
type PayoutRow struct {
	OrderID      string     `json:"order_id"`
	OrderSN      string     `json:"order_sn"`
	OrderDate    string     `json:"order_date"`
	StoreCode    string     `json:"store_code"`
	ShopName     string     `json:"shop_name"`
	OrderStatus  string     `json:"order_status"`
	ItemsSold    float64    `json:"items_sold"` // after discounts and refunds
	Deductions   float64    `json:"deductions"` // including the ads top-up
	Expected     *float64   `json:"expected"`
	Received     float64    `json:"received"`
	Adjustments  float64    `json:"adjustments"`
	Difference   float64    `json:"difference"`
	ReceivedAt   *time.Time `json:"received_at"`
	CompletedAt  *time.Time `json:"completed_at"`
	PayoutStatus string     `json:"payout_status"`
}

// MovementRow is one movement of the balance.
type MovementRow struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	ShopName   string    `json:"shop_name"`
	Category   string    `json:"category"`
	Type       string    `json:"type"`
	Status     string    `json:"status"`
	Amount     float64   `json:"amount"`
	Effective  bool      `json:"effective"`
	Balance    float64   `json:"balance"`
	OrderSN    string    `json:"order_sn"`
	KnownOrder bool      `json:"known_order"`
	Title      string    `json:"title"`
	Reason     string    `json:"reason"`
}

const balanceRowLimit = 2000

// payoutsSQL sets each Shopee order of the period ($1 merchant, $2 from, $3 to, $4 filter,
// $5 stores) against what its shop's balance received. Cancelled orders only count when
// money moved for them.
const payoutsSQL = `
	WITH sales AS MATERIALIZED (
		SELECT o.id, o.external_order_sn AS sn, o.order_date, o.order_status, o.completed_at, o.channel_account_id, o.seller_store_id, f.escrow_amount AS expected,
		       COALESCE(f.refund_amount, 0) AS refund, COALESCE(f.seller_discount, 0) AS discount
		FROM inventory.orders o
		JOIN inventory.sales_channels sc ON sc.id = o.sales_channel_id AND sc.code = 'SHOPEE'
		LEFT JOIN inventory.marketplace_fee_details f ON f.order_id = o.id AND f.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1 AND o.order_date >= $2 AND o.order_date < $3 AND o.order_status <> 'UNPAID'
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
	), money AS MATERIALIZED (
		SELECT w.channel_account_id, w.order_sn, COALESCE(SUM(w.amount) FILTER (WHERE w.category = 'ORDER'), 0) AS received,
		       COALESCE(SUM(w.amount) FILTER (WHERE w.category IN ('ADJUSTMENT', 'AFFILIATE', 'OTHER')), 0) AS adjustments, COUNT(*) FILTER (WHERE w.category = 'ORDER') AS payouts,
		       MAX(w.occurred_at) FILTER (WHERE w.category = 'ORDER') AS received_at
		FROM finance.wallet_transactions w
		WHERE w.merchant_id = $1 AND w.effective AND w.order_sn <> '' AND w.order_sn IN (SELECT sn FROM sales)
		GROUP BY 1, 2
	), items AS MATERIALIZED (
		SELECT order_id, SUM(quantity * COALESCE(deal_price, 0)) AS amount, SUM(COALESCE(seller_discount, 0)) AS discount
		FROM inventory.order_items WHERE merchant_id = $1 AND order_id IN (SELECT id FROM sales) GROUP BY order_id
	), payouts AS (
		SELECT s.id, s.sn, s.order_date, s.order_status, s.completed_at, s.channel_account_id, s.seller_store_id,
		       CASE WHEN s.order_status = 'CANCELLED' THEN 0 ELSE COALESCE(i.amount, 0) - GREATEST(0, s.discount - COALESCE(i.discount, 0)) - s.refund END AS sold,
		       CASE WHEN s.order_status = 'CANCELLED' THEN 0 ELSE s.expected END AS expected,
		       COALESCE(m.received, 0) AS received, COALESCE(m.adjustments, 0) AS adjustments, m.received_at,
		       CASE
		           WHEN COALESCE(m.payouts, 0) > 0 THEN CASE WHEN ABS(m.received - COALESCE(CASE WHEN s.order_status = 'CANCELLED' THEN 0 ELSE s.expected END, 0)) <= 1 THEN 'MATCHED' ELSE 'DIFFERENT' END
		           WHEN s.order_status = 'CANCELLED' THEN 'DIFFERENT'
		           WHEN s.order_status <> 'COMPLETED' THEN 'WAITING'
		           WHEN y.synced_from IS NULL OR COALESCE(s.completed_at, s.order_date) < y.synced_from THEN 'UNKNOWN'
		           WHEN COALESCE(s.completed_at, s.order_date + interval '15 days') > LEAST(now(), y.synced_to) - interval '1 day' THEN 'WAITING'
		           WHEN ABS(COALESCE(s.expected, 0)) <= 1 THEN 'MATCHED' -- nothing to pay
		           ELSE 'LATE'
		       END AS payout_status
		FROM sales s
		LEFT JOIN money m ON m.order_sn = s.sn AND m.channel_account_id = s.channel_account_id
		LEFT JOIN items i ON i.order_id = s.id
		LEFT JOIN finance.wallet_sync y ON y.channel_account_id = s.channel_account_id
		WHERE s.order_status <> 'CANCELLED' OR COALESCE(m.received, 0) <> 0 OR COALESCE(m.adjustments, 0) <> 0
	)`

// BalanceInfo returns the balance of the shops and the reconciliation of a period.
func (m *Module) BalanceInfo(ctx context.Context, sc Scope, fromStr, toStr string) (BalanceOverview, error) {
	ov, err := m.GetOverview(ctx, sc, fromStr, toStr)
	if err != nil {
		return BalanceOverview{}, err
	}
	_, _, from, to, _ := parsePeriodWIB(ov.From, ov.To)
	filter, stores := effectiveStoreUUIDs(ctx, m, sc)
	if stores == nil {
		stores = []string{}
	}
	out := BalanceOverview{From: ov.From, To: ov.To, AvailableMonths: ov.AvailableMonths, NetSales: ov.NetSales, MarketplaceFees: ov.TotalMarketplaceFees, AdsTopUp: ov.AdsTopUp,
		Shops: []BalanceShop{}, Payouts: map[string]PayoutGroup{}, Movements: []BalanceMovement{}}

	rows, err := m.pool.Query(ctx, `
		SELECT ca.id::text, COALESCE(NULLIF(ca.store_name, ''), ss.store_name, 'Shopee'), COALESCE(ss.store_code, ''), last.balance_after::float8, last.occurred_at,
		       y.pending_income::float8, y.synced_from, y.synced_to, COALESCE(y.last_error, '')
		FROM inventory.channel_accounts ca
		JOIN inventory.sales_channels sc ON sc.id = ca.sales_channel_id AND sc.code = 'SHOPEE'
		LEFT JOIN inventory.seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = ca.merchant_id
		LEFT JOIN finance.wallet_sync y ON y.channel_account_id = ca.id
		LEFT JOIN LATERAL (
			SELECT w.balance_after, w.occurred_at FROM finance.wallet_transactions w WHERE w.channel_account_id = ca.id AND w.effective
			ORDER BY w.occurred_at DESC, w.seq LIMIT 1
		) last ON true
		WHERE ca.merchant_id = $1 AND ca.connection_status = 'CONNECTED' AND (NOT $2::bool OR ca.seller_store_id = ANY($3::uuid[]))
		ORDER BY 3, 2`, sc.MerchantID, filter, stores)
	if err != nil {
		return out, fmt.Errorf("balance shops: %w", err)
	}
	var s BalanceShop
	if _, err := pgx.ForEachRow(rows, []any{&s.ChannelAccountID, &s.ShopName, &s.StoreCode, &s.Balance, &s.BalanceAt, &s.Pending, &s.SyncedFrom, &s.SyncedTo, &s.Error}, func() error {
		out.Shops = append(out.Shops, s)
		return nil
	}); err != nil {
		return out, fmt.Errorf("balance shops: %w", err)
	}

	rows, err = m.pool.Query(ctx, payoutsSQL+`
		SELECT payout_status, COUNT(*)::int, COALESCE(SUM(expected), 0)::float8, SUM(received)::float8, SUM(adjustments)::float8,
		       COUNT(*) FILTER (WHERE order_status <> 'CANCELLED')::int
		FROM payouts GROUP BY 1`, sc.MerchantID, from, to, filter, stores)
	if err != nil {
		return out, fmt.Errorf("payouts: %w", err)
	}
	var status string
	var g PayoutGroup
	var adjustments float64
	var counted int
	shopeeOrders := 0
	if _, err := pgx.ForEachRow(rows, []any{&status, &g.Orders, &g.Expected, &g.Received, &adjustments, &counted}, func() error {
		g.Expected, g.Received = math.Round(g.Expected), math.Round(g.Received)
		out.Payouts[status] = g
		out.Expected += g.Expected
		out.OrderAdjustments += adjustments
		shopeeOrders += counted
		return nil
	}); err != nil {
		return out, fmt.Errorf("payouts: %w", err)
	}
	out.OtherOrders = max(0, ov.TotalOrders-shopeeOrders)
	out.OtherSales = math.Round(ov.NetSales - ov.TotalMarketplaceFees - ov.AdsTopUp - out.Expected)
	if math.Abs(out.OtherSales) <= 5 { // both sides round their parts
		out.Expected, out.OtherSales = out.Expected+out.OtherSales, 0
	}

	rows, err = m.pool.Query(ctx, `
		SELECT w.category, COUNT(*)::int, COALESCE(SUM(w.amount) FILTER (WHERE w.amount > 0), 0)::float8, COALESCE(SUM(w.amount) FILTER (WHERE w.amount < 0), 0)::float8
		FROM finance.wallet_transactions w JOIN inventory.channel_accounts ca ON ca.id = w.channel_account_id
		WHERE w.merchant_id = $1 AND w.effective AND w.occurred_at >= $2 AND w.occurred_at < $3 AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
		GROUP BY 1 ORDER BY ARRAY_POSITION(ARRAY['ORDER', 'ADJUSTMENT', 'AFFILIATE', 'ADS', 'PAYMENT', 'OTHER', 'ADVANCE', 'LOAN', 'WITHDRAWAL'], w.category::text)`, sc.MerchantID, from, to, filter, stores)
	if err != nil {
		return out, fmt.Errorf("balance movements: %w", err)
	}
	var mv BalanceMovement
	if _, err := pgx.ForEachRow(rows, []any{&mv.Category, &mv.Count, &mv.In, &mv.Out}, func() error {
		out.Movements = append(out.Movements, mv)
		switch mv.Category {
		case "ADJUSTMENT", "AFFILIATE", "OTHER":
			out.NotInPnL += mv.In + mv.Out
		}
		return nil
	}); err != nil {
		return out, fmt.Errorf("balance movements: %w", err)
	}

	// Balance before the first and after the last movement of the period, when the history
	// of every shop reaches that far.
	if err := m.pool.QueryRow(ctx, `
		WITH shops AS (
			SELECT y.channel_account_id AS id, y.synced_from FROM finance.wallet_sync y JOIN inventory.channel_accounts ca ON ca.id = y.channel_account_id
			WHERE y.merchant_id = $1 AND y.synced_from IS NOT NULL AND ca.connection_status = 'CONNECTED' AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
		), edge AS (
			SELECT s.id, s.synced_from <= $2 AS reaches,
			       COALESCE((SELECT w.balance_after - w.amount FROM finance.wallet_transactions w WHERE w.channel_account_id = s.id AND w.effective AND w.occurred_at >= $2 AND w.occurred_at < $3
			                 ORDER BY w.occurred_at, w.seq DESC LIMIT 1),
			                (SELECT w.balance_after FROM finance.wallet_transactions w WHERE w.channel_account_id = s.id AND w.effective AND w.occurred_at < $2 ORDER BY w.occurred_at DESC, w.seq LIMIT 1)) AS opening,
			       (SELECT w.balance_after FROM finance.wallet_transactions w WHERE w.channel_account_id = s.id AND w.effective AND w.occurred_at < $3 ORDER BY w.occurred_at DESC, w.seq LIMIT 1) AS closing
			FROM shops s
		)
		SELECT CASE WHEN BOOL_AND(reaches AND opening IS NOT NULL) THEN SUM(opening) END::float8, CASE WHEN BOOL_AND(reaches AND closing IS NOT NULL) THEN SUM(closing) END::float8 FROM edge`,
		sc.MerchantID, from, to, filter, stores).Scan(&out.Opening, &out.Closing); err != nil {
		return out, fmt.Errorf("balance edges: %w", err)
	}
	out.OrderAdjustments, out.NotInPnL = math.Round(out.OrderAdjustments), math.Round(out.NotInPnL)
	return out, nil
}

// Payouts lists the orders of a period against the balance, what needs attention first.
func (m *Module) Payouts(ctx context.Context, sc Scope, fromStr, toStr, status, search string) ([]PayoutRow, int, error) {
	from, to, filter, stores, err := m.balancePeriod(ctx, sc, fromStr, toStr)
	if err != nil {
		return nil, 0, err
	}
	rows, err := m.pool.Query(ctx, payoutsSQL+`
		SELECT p.id::text, p.sn, to_char(p.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'), COALESCE(ss.store_code, ''), COALESCE(NULLIF(ca.store_name, ''), ss.store_name, 'Shopee'),
		       p.order_status, p.sold::float8, (p.sold - COALESCE(p.expected, p.sold))::float8, p.expected::float8, p.received::float8, p.adjustments::float8,
		       CASE WHEN p.payout_status IN ('MATCHED', 'DIFFERENT', 'LATE') THEN p.received - COALESCE(p.expected, 0) ELSE 0 END::float8,
		       p.received_at, p.completed_at, p.payout_status, COUNT(*) OVER ()::int
		FROM payouts p
		LEFT JOIN inventory.seller_stores ss ON ss.id = p.seller_store_id
		LEFT JOIN inventory.channel_accounts ca ON ca.id = p.channel_account_id
		WHERE ($6 = '' OR p.payout_status = $6 OR $6 = 'CHECK' AND p.payout_status IN ('DIFFERENT', 'LATE')) AND ($7 = '' OR p.sn ILIKE '%' || $7 || '%')
		ORDER BY ARRAY_POSITION(ARRAY['DIFFERENT', 'LATE', 'UNKNOWN', 'WAITING', 'MATCHED'], p.payout_status), p.order_date DESC LIMIT $8`,
		sc.MerchantID, from, to, filter, stores, strings.ToUpper(strings.TrimSpace(status)), strings.TrimSpace(search), balanceRowLimit)
	if err != nil {
		return nil, 0, fmt.Errorf("payouts: %w", err)
	}
	out, total := []PayoutRow{}, 0
	var r PayoutRow
	if _, err := pgx.ForEachRow(rows, []any{&r.OrderID, &r.OrderSN, &r.OrderDate, &r.StoreCode, &r.ShopName, &r.OrderStatus, &r.ItemsSold, &r.Deductions, &r.Expected, &r.Received, &r.Adjustments,
		&r.Difference, &r.ReceivedAt, &r.CompletedAt, &r.PayoutStatus, &total}, func() error {
		out = append(out, r)
		return nil
	}); err != nil {
		return nil, 0, fmt.Errorf("payouts: %w", err)
	}
	return out, total, nil
}

// BalanceMovements lists the movements of the balance in a period, newest first.
func (m *Module) BalanceMovements(ctx context.Context, sc Scope, fromStr, toStr, category, search string) ([]MovementRow, int, error) {
	from, to, filter, stores, err := m.balancePeriod(ctx, sc, fromStr, toStr)
	if err != nil {
		return nil, 0, err
	}
	rows, err := m.pool.Query(ctx, `
		SELECT w.id::text, w.occurred_at, COALESCE(NULLIF(ca.store_name, ''), 'Shopee'), w.category, w.type, w.status, w.amount::float8, w.effective, w.balance_after::float8, w.order_sn,
		       w.order_sn = '' OR EXISTS (SELECT 1 FROM inventory.orders o WHERE o.merchant_id = w.merchant_id AND o.external_order_sn = w.order_sn), w.title, w.reason, COUNT(*) OVER ()::int
		FROM finance.wallet_transactions w JOIN inventory.channel_accounts ca ON ca.id = w.channel_account_id
		WHERE w.merchant_id = $1 AND w.occurred_at >= $2 AND w.occurred_at < $3 AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '' OR w.category = $6) AND ($7 = '' OR w.order_sn ILIKE '%' || $7 || '%' OR w.title ILIKE '%' || $7 || '%' OR w.reason ILIKE '%' || $7 || '%')
		ORDER BY w.occurred_at DESC, w.seq LIMIT $8`,
		sc.MerchantID, from, to, filter, stores, strings.ToUpper(strings.TrimSpace(category)), strings.TrimSpace(search), balanceRowLimit)
	if err != nil {
		return nil, 0, fmt.Errorf("balance movements: %w", err)
	}
	out, total := []MovementRow{}, 0
	var r MovementRow
	if _, err := pgx.ForEachRow(rows, []any{&r.ID, &r.At, &r.ShopName, &r.Category, &r.Type, &r.Status, &r.Amount, &r.Effective, &r.Balance, &r.OrderSN, &r.KnownOrder, &r.Title, &r.Reason, &total}, func() error {
		out = append(out, r)
		return nil
	}); err != nil {
		return nil, 0, fmt.Errorf("balance movements: %w", err)
	}
	return out, total, nil
}

// balancePeriod resolves the period like GetOverview: none means all orders.
func (m *Module) balancePeriod(ctx context.Context, sc Scope, fromStr, toStr string) (from, to time.Time, filter bool, stores []string, err error) {
	filter, stores = effectiveStoreUUIDs(ctx, m, sc)
	if stores == nil {
		stores = []string{}
	}
	if strings.TrimSpace(fromStr) == "" && strings.TrimSpace(toStr) == "" {
		if first, last, _ := m.loadOrderSpanAndMonths(ctx, sc.MerchantID, filter, stores); first != nil && last != nil {
			fromStr, toStr = first.Format("2006-01-02"), last.Format("2006-01-02")
		}
	}
	_, _, from, to, _ = parsePeriodWIB(fromStr, toStr)
	return from, to, filter, stores, nil
}
