package finance

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestBalanceOnPostgres needs a disposable database with Shopee orders.
func TestBalanceOnPostgres(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var merchant, account, store string
	if err := pool.QueryRow(ctx, `
		SELECT o.merchant_id::text, o.channel_account_id::text, o.seller_store_id::text FROM inventory.orders o JOIN inventory.marketplace_fee_details f ON f.order_id = o.id
		JOIN inventory.sales_channels sc ON sc.id = o.sales_channel_id AND sc.code = 'SHOPEE'
		WHERE o.order_status = 'COMPLETED' AND f.escrow_amount > 0 AND o.completed_at IS NOT NULL GROUP BY 1, 2, 3 HAVING COUNT(*) > 100 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &account, &store); err != nil {
		t.Skipf("no completed orders: %v", err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var first, last time.Time
	if err := pool.QueryRow(ctx, `SELECT MIN(order_date), MAX(completed_at) FROM inventory.orders WHERE channel_account_id = $1`, account).Scan(&first, &last); err != nil {
		t.Fatal(err)
	}
	m, sc := New(pool), Scope{MerchantID: merchant, StoreID: store}
	from, to := first.Format("2006-01-02"), last.AddDate(0, 0, 1).Format("2006-01-02")

	// Without a history nothing is called missing.
	exec(`DELETE FROM finance.wallet_transactions; DELETE FROM finance.wallet_sync`)
	b, err := m.BalanceInfo(ctx, sc, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if b.Payouts[PayoutUnknown].Orders < 100 || b.Payouts[PayoutLate].Orders != 0 || b.Opening != nil || len(b.Shops) != 1 || b.Shops[0].Balance != nil {
		t.Fatalf("no history: %+v", b)
	}
	if got := b.NetSales - b.MarketplaceFees - b.AdsTopUp - b.OtherSales - b.Expected; math.Abs(got) > 1 {
		t.Errorf("the statement and the payouts differ by %v", got)
	}

	// Every completed order is paid, except: one not, one 700 short, one with a later fee;
	// a withdrawal, whose completion must not count twice, and a fee for no order.
	exec(`INSERT INTO finance.wallet_sync (channel_account_id, merchant_id, synced_from, synced_to, pending_income) VALUES ($1, $2, $3, $4, 1000)`, account, merchant, first.Add(-24*time.Hour), last.Add(72*time.Hour))
	exec(`
		WITH paid AS (
			SELECT o.external_order_sn AS sn, o.completed_at AS at, f.escrow_amount AS e, ROW_NUMBER() OVER (ORDER BY o.completed_at, o.id) AS n
			FROM inventory.orders o JOIN inventory.marketplace_fee_details f ON f.order_id = o.id
			WHERE o.channel_account_id = $1::uuid AND o.order_status = 'COMPLETED' AND ABS(f.escrow_amount) > 1
		), moves AS (
			SELECT at, 'ORDER' AS c, 'ESCROW_VERIFIED_ADD' AS t, e - CASE WHEN n = 2 THEN 700 ELSE 0 END AS a, sn, true AS eff FROM paid WHERE n <> 1
			UNION ALL SELECT at + interval '1 hour', 'ADJUSTMENT', 'ADJUSTMENT_MINUS', -300, sn, true FROM paid WHERE n = 3
			UNION ALL SELECT $3::timestamptz + interval '1 hour', 'WITHDRAWAL', 'WITHDRAWAL_CREATED', -50000, '', true
			UNION ALL SELECT $3::timestamptz + interval '2 hours', 'WITHDRAWAL', 'WITHDRAWAL_COMPLETED', -50000, '', false
			UNION ALL SELECT $3::timestamptz + interval '3 hours', 'OTHER', '999', -200, '', true
		)
		INSERT INTO finance.wallet_transactions (merchant_id, channel_account_id, occurred_at, seq, category, type, amount, effective, balance_after, order_sn)
		SELECT $2, $1, at, 0, c, t, a, eff, 10000 + SUM(CASE WHEN eff THEN a ELSE 0 END) OVER (ORDER BY at, sn, c), sn FROM moves`, account, merchant, last)
	if b, err = m.BalanceInfo(ctx, sc, from, to); err != nil {
		t.Fatal(err)
	}
	late, diff, matched := b.Payouts[PayoutLate], b.Payouts[PayoutDifferent], b.Payouts[PayoutMatched]
	if late.Orders != 1 || late.Received != 0 || diff.Orders != 1 || math.Abs(diff.Expected-diff.Received-700) > 1 || matched.Orders < 90 || math.Abs(matched.Expected-matched.Received) > float64(matched.Orders) || b.Payouts[PayoutUnknown].Orders != 0 {
		t.Errorf("payouts %+v", b.Payouts)
	}
	if b.OrderAdjustments != -300 || b.NotInPnL != -500 {
		t.Errorf("adjustments %v, outside the statement %v", b.OrderAdjustments, b.NotInPnL)
	}
	if b.Opening == nil || b.Closing == nil || *b.Opening != 10000 {
		t.Fatalf("edges %v %v", b.Opening, b.Closing)
	}
	moved := 0.0
	for _, mv := range b.Movements {
		moved += mv.In + mv.Out
	}
	if math.Abs(*b.Opening+moved-*b.Closing) > 1 {
		t.Errorf("%v + %v is not %v", *b.Opening, moved, *b.Closing)
	}

	rows, total, err := m.Payouts(ctx, sc, from, to, "CHECK", "")
	if err != nil || total != 2 || rows[0].PayoutStatus != PayoutDifferent || rows[0].Difference != -700 || rows[1].PayoutStatus != PayoutLate || rows[1].Difference >= 0 {
		t.Errorf("to check: %d %+v %v", total, rows, err)
	}
	if _, total, err = m.Payouts(ctx, sc, from, to, "", rows[0].OrderSN); err != nil || total != 1 {
		t.Errorf("search: %d %v", total, err)
	}
	moves, total, err := m.BalanceMovements(ctx, sc, from, last.AddDate(0, 0, 2).Format("2006-01-02"), "WITHDRAWAL", "")
	if err != nil || total != 2 || moves[0].Effective || !moves[1].Effective {
		t.Errorf("withdrawals: %+v %v", moves, err)
	}
	// Someone else's shops stay out of sight.
	if b, err = m.BalanceInfo(ctx, Scope{MerchantID: merchant, Restricted: true}, from, to); err != nil || len(b.Shops) != 0 || len(b.Movements) != 0 || len(b.Payouts) != 0 {
		t.Errorf("no stores allowed: %+v %v", b, err)
	}
}
