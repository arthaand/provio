package backoffice

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type InsightStats struct {
	TotalMerchants      int     `json:"total_merchants"`
	ActiveMerchants     int     `json:"active_merchants"`
	SuspendedMerchants  int     `json:"suspended_merchants"`
	TotalUsers          int     `json:"total_users"`
	NewMerchants30d     int     `json:"new_merchants_30d"`
	ActiveSubscriptions int     `json:"active_subscriptions"`
	TrialSubscriptions  int     `json:"trial_subscriptions"`
	ExpiringIn7d        int     `json:"expiring_in_7d"`
	MRR                 int64   `json:"mrr"`
	RevenueTotal        int64   `json:"revenue_total"`
	Revenue30d          int64   `json:"revenue_30d"`
	PendingPayments     int     `json:"pending_payments"`
	OpenTickets         int     `json:"open_tickets"`
	AvgCSAT             float64 `json:"avg_csat"`
	ActiveSessionUsers  int     `json:"active_session_users"`
	LoginsLastHour      int     `json:"logins_last_hour"`
}

type DayPoint struct {
	Day          string `json:"day"` // YYYY-MM-DD
	Revenue      int64  `json:"revenue"`
	NewMerchants int    `json:"new_merchants"`
}

type HourPoint struct {
	Hour   string `json:"hour"` // HH:00
	Logins int    `json:"logins"`
}

type PlanShare struct {
	PlanName string `json:"plan_name"`
	Count    int    `json:"count"`
}

type Activity struct {
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

type Insight struct {
	Stats      InsightStats `json:"stats"`
	Revenue    []DayPoint   `json:"revenue_chart"`
	Logins     []HourPoint  `json:"login_chart"`
	PlanShares []PlanShare  `json:"plan_shares"`
	Activities []Activity   `json:"activities"`
}

func (m *Module) Insight(ctx context.Context) (Insight, error) {
	var out Insight
	s := &out.Stats
	err := m.pool.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM merchants),
		  (SELECT count(*) FROM merchants WHERE status = 'ACTIVE'),
		  (SELECT count(*) FROM merchants WHERE status = 'SUSPENDED'),
		  (SELECT count(*) FROM users WHERE status = 'ACTIVE'),
		  (SELECT count(*) FROM merchants WHERE created_at >= now() - interval '30 days'),
		  (SELECT count(*) FROM subscribe.subscriptions WHERE status = 'ACTIVE' AND expires_at > now()),
		  (SELECT count(*) FROM subscribe.subscriptions WHERE status = 'TRIAL' AND expires_at > now()),
		  (SELECT count(*) FROM subscribe.subscriptions WHERE status IN ('ACTIVE','TRIAL') AND expires_at BETWEEN now() AND now() + interval '7 days'),
		  COALESCE((SELECT sum(CASE s.billing_period
		                   WHEN 'YEARLY' THEN COALESCE(NULLIF(p.price_yearly, 0), p.price_monthly * 12) / 12
		                   WHEN 'SEMIANNUAL' THEN COALESCE(NULLIF(p.price_semiannual, 0), p.price_monthly * 6) / 6
		                   WHEN 'QUARTERLY' THEN COALESCE(NULLIF(p.price_quarterly, 0), p.price_monthly * 3) / 3
		                   ELSE p.price_monthly END)
		            FROM subscribe.subscriptions s JOIN subscribe.plans p ON p.id = s.plan_id
		            WHERE s.status = 'ACTIVE' AND s.expires_at > now()), 0)::bigint,
		  COALESCE((SELECT sum(amount) FROM subscribe.transactions WHERE status = 'PAID'), 0)::bigint,
		  COALESCE((SELECT sum(amount) FROM subscribe.transactions WHERE status = 'PAID' AND paid_at >= now() - interval '30 days'), 0)::bigint,
		  (SELECT count(*) FROM subscribe.transactions WHERE status = 'PENDING'),
		  (SELECT count(*) FROM backoffice.tickets WHERE status IN ('OPEN','IN_PROGRESS')),
		  COALESCE((SELECT avg(csat_score) FROM backoffice.feedback), 0)::float8,
		  (SELECT count(DISTINCT user_id) FROM sessions WHERE revoked_at IS NULL AND expires_at > now()),
		  (SELECT count(*) FROM sessions WHERE created_at >= now() - interval '1 hour')`).Scan(
		&s.TotalMerchants, &s.ActiveMerchants, &s.SuspendedMerchants, &s.TotalUsers, &s.NewMerchants30d,
		&s.ActiveSubscriptions, &s.TrialSubscriptions, &s.ExpiringIn7d, &s.MRR, &s.RevenueTotal, &s.Revenue30d,
		&s.PendingPayments, &s.OpenTickets, &s.AvgCSAT, &s.ActiveSessionUsers, &s.LoginsLastHour)
	if err != nil {
		return out, err
	}

	rows, err := m.pool.Query(ctx, `
		SELECT to_char(d, 'YYYY-MM-DD'),
		       COALESCE((SELECT sum(amount) FROM subscribe.transactions t WHERE t.status = 'PAID' AND t.paid_at >= d AND t.paid_at < d + interval '1 day'), 0)::bigint,
		       (SELECT count(*) FROM merchants mm WHERE mm.created_at >= d AND mm.created_at < d + interval '1 day')::int
		FROM generate_series(date_trunc('day', now()) - interval '29 days', date_trunc('day', now()), interval '1 day') d
		ORDER BY d`)
	if err != nil {
		return out, err
	}
	if out.Revenue, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DayPoint]); err != nil {
		return out, err
	}

	rows, err = m.pool.Query(ctx, `
		SELECT to_char(h, 'HH24:00'),
		       (SELECT count(*) FROM sessions se WHERE se.created_at >= h AND se.created_at < h + interval '1 hour')::int
		FROM generate_series(date_trunc('hour', now()) - interval '23 hours', date_trunc('hour', now()), interval '1 hour') h
		ORDER BY h`)
	if err != nil {
		return out, err
	}
	if out.Logins, err = pgx.CollectRows(rows, pgx.RowToStructByPos[HourPoint]); err != nil {
		return out, err
	}

	rows, err = m.pool.Query(ctx, `
		SELECT p.name, count(s.merchant_id)::int
		FROM subscribe.plans p
		LEFT JOIN subscribe.subscriptions s ON s.plan_id = p.id AND s.status IN ('ACTIVE','TRIAL') AND s.expires_at > now()
		GROUP BY p.name, p.sort_order ORDER BY p.sort_order, p.name`)
	if err != nil {
		return out, err
	}
	if out.PlanShares, err = pgx.CollectRows(rows, pgx.RowToStructByPos[PlanShare]); err != nil {
		return out, err
	}

	rows, err = m.pool.Query(ctx, `
		SELECT kind, title, detail, created_at FROM (
		  SELECT 'merchant' AS kind, 'Merchant baru terdaftar' AS title, name AS detail, created_at FROM merchants
		  UNION ALL
		  SELECT 'payment', 'Pembayaran ' || lower(t.status), t.invoice_no || ' · Rp ' || to_char(t.amount, 'FM999G999G999G999'), t.created_at
		    FROM subscribe.transactions t
		  UNION ALL
		  SELECT 'ticket', 'Tiket baru: ' || subject, ticket_no, created_at FROM backoffice.tickets
		  UNION ALL
		  SELECT 'admin', action, admin_email || CASE WHEN target <> '' THEN ' → ' || target ELSE '' END, created_at
		    FROM backoffice.audit_logs WHERE action <> 'auth.login'
		) x ORDER BY created_at DESC LIMIT 20`)
	if err != nil {
		return out, err
	}
	out.Activities, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Activity])
	if err != nil {
		return out, err
	}
	// Send [] rather than null for empty lists (fresh environments), so clients can use .length safely.
	if out.Revenue == nil {
		out.Revenue = []DayPoint{}
	}
	if out.Logins == nil {
		out.Logins = []HourPoint{}
	}
	if out.PlanShares == nil {
		out.PlanShares = []PlanShare{}
	}
	if out.Activities == nil {
		out.Activities = []Activity{}
	}
	return out, nil
}
