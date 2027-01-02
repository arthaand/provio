package backoffice

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// Monthly order quota.
//
// What counts: the merchant's orders dated in the calendar month (Asia/Jakarta)
// that are not UNPAID or CANCELLED: an order the buyer never paid, or that was
// cancelled, is not billed. A marketplace order is one row (unique per channel
// and order number), so webhook retries and re-syncs never count it twice.
//
// Limit: the plan's max_orders_monthly, plus top-up quota. Orders beyond the
// plan quota spend the top-up balance (SettleOrderQuota, idempotent per month).
//
// Enforcement: on a free plan the quota is a hard maximum. Orders past it keep
// syncing (stopping the sync would desync marketplace stock), but they cannot
// be processed: no shipment arranging, airway bill or label until the seller
// upgrades or tops up (OrdersOverQuota). Paid plans are not blocked.

// quotaOrderSQL selects the orders that count toward the quota (alias o).
const quotaOrderSQL = `o.order_status NOT IN ('UNPAID', 'CANCELLED')`

// orderQuotaFeature is the token ledger feature of top-up quota spent on orders.
const orderQuotaFeature = "ORDER_QUOTA"

// freePlanIDSQL is the active free plan (the fallback of a lapsed subscription).
const freePlanIDSQL = `SELECT fp.id FROM subscribe.plans fp
	WHERE fp.is_active AND fp.price_monthly <= 0 AND fp.price_quarterly <= 0
	  AND fp.price_semiannual <= 0 AND fp.price_yearly <= 0
	ORDER BY fp.sort_order NULLS LAST, fp.created_at LIMIT 1`

var jakarta = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}()

// orderQuotaRef is the ledger reference of a month's top-up spending ("ORDER_QUOTA:2027-01").
func orderQuotaRef(t time.Time) string {
	return orderQuotaFeature + ":" + t.In(jakarta).Format("2006-01")
}

// OrdersOverQuota returns which of orderIDs are past the free plan's monthly
// quota and so cannot be processed. It returns nothing on paid plans or for a
// merchant without a plan.
func (g *PlanGuard) OrdersOverQuota(ctx context.Context, merchantID string, orderIDs []string) ([]string, error) {
	if !g.ok() || len(orderIDs) == 0 {
		return nil, nil
	}
	m := g.m
	e, err := m.Entitlement(ctx, merchantID)
	if err != nil || !e.HasPlan || e.OrdersIncluded || e.MaxOrders <= 0 {
		return nil, err
	}
	var balance int64
	if err := m.pool.QueryRow(ctx, `SELECT COALESCE((SELECT balance FROM subscribe.token_wallets WHERE merchant_id = $1), 0)`, merchantID).Scan(&balance); err != nil {
		return nil, err
	}
	// Each month has its own quota: the plan's, plus what top-up paid for in
	// that month, plus (current month only) the balance still available.
	rows, err := m.pool.Query(ctx, `
		WITH months AS (
		    SELECT DISTINCT date_trunc('month', o.order_date AT TIME ZONE 'Asia/Jakarta') AS m
		    FROM orders o WHERE o.merchant_id = $1 AND o.id::text = ANY($3)
		),
		charged AS (
		    SELECT reference, -sum(delta) AS used FROM subscribe.token_ledger
		    WHERE merchant_id = $1 AND activity = 'USAGE:`+orderQuotaFeature+`' GROUP BY reference
		),
		ranked AS (
		    SELECT o.id, '`+orderQuotaFeature+`:' || to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM') AS ref,
		           row_number() OVER (PARTITION BY date_trunc('month', o.order_date AT TIME ZONE 'Asia/Jakarta') ORDER BY o.order_date, o.id) AS rn
		    FROM orders o
		    WHERE o.merchant_id = $1 AND `+quotaOrderSQL+`
		      AND date_trunc('month', o.order_date AT TIME ZONE 'Asia/Jakarta') IN (SELECT m FROM months)
		)
		SELECT r.id::text FROM ranked r LEFT JOIN charged c ON c.reference = r.ref
		WHERE r.id::text = ANY($3)
		  AND r.rn > $2 + COALESCE(c.used, 0) + CASE WHEN r.ref = $4 THEN $5 ELSE 0 END`,
		merchantID, e.MaxOrders, orderIDs, orderQuotaRef(m.now()), balance)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SettleOrderQuota spends top-up balance on the current month's orders past
// the plan quota. It charges only the difference with what the month already
// spent, so running it again (or from a retried job) never charges twice.
// Callers run it under an advisory lock.
func (g *PlanGuard) SettleOrderQuota(ctx context.Context, logger *slog.Logger) {
	if !g.ok() {
		return
	}
	m := g.m
	if logger == nil {
		logger = slog.Default()
	}
	rows, err := m.pool.Query(ctx, `SELECT merchant_id::text FROM subscribe.token_wallets WHERE balance > 0`)
	if err != nil {
		logger.Warn("order quota settle: list wallets", "err", err)
		return
	}
	var merchants []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			merchants = append(merchants, id)
		}
	}
	rows.Close()
	for _, mid := range merchants {
		if ctx.Err() != nil {
			return
		}
		n, err := g.settleMerchantQuota(ctx, mid)
		if err != nil {
			logger.Warn("order quota settle", "merchant_id", mid, "err", err)
		} else if n > 0 {
			logger.Info("order quota settled", "merchant_id", mid, "orders", n, "month", orderQuotaRef(m.now()))
		}
	}
}

// settleMerchantQuota charges one merchant under a per-merchant transaction
// lock, so concurrent runs (two workers, a retried job) charge the month once.
// It returns how many orders were charged.
func (g *PlanGuard) settleMerchantQuota(ctx context.Context, merchantID string) (int64, error) {
	m := g.m
	var charged int64
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('order_quota:' || $1))`, merchantID); err != nil {
			return err
		}
		// Read after taking the lock: an earlier run has committed its charge.
		e, err := m.Entitlement(ctx, merchantID)
		if err != nil || !e.HasPlan || e.MaxOrders <= 0 {
			return err
		}
		due := int64(e.UsedOrdersMonth) - int64(e.MaxOrders) - e.TopupUsedMonth
		balance := e.OrdersLimit - int64(e.MaxOrders) - e.TopupUsedMonth
		if due > balance {
			due = balance
		}
		if due <= 0 {
			return nil
		}
		if _, err := changeTokens(ctx, tx, merchantID, -due, "USAGE:"+orderQuotaFeature, orderQuotaRef(m.now()),
			"Pesanan di atas kuota paket bulan ini", ""); err != nil {
			return err
		}
		charged = due
		return nil
	})
	return charged, err
}
