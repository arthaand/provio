package insight

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// RFMFilter selects the orders of a computation. Store scope comes from ctx.
type RFMFilter struct {
	From     string `json:"from"`     // YYYY-MM-DD (WIB), inclusive; empty = window before To
	To       string `json:"to"`       // YYYY-MM-DD (WIB), inclusive; the reference date; empty = today
	Channel  string `json:"channel"`  // sales channel name as in the read model ("" = all)
	Category string `json:"category"` // product category ("" = all)
}

// RFMRun describes a stored computation.
type RFMRun struct {
	ID         string    `json:"id"`
	AsOf       string    `json:"as_of"`
	WindowFrom string    `json:"window_from"`
	WindowTo   string    `json:"window_to"`
	Customers  int       `json:"customers"`
	Orders     int       `json:"orders"`
	Revenue    float64   `json:"revenue"`
	DurationMS int       `json:"duration_ms"`
	ComputedAt time.Time `json:"computed_at"`
	Method     string    `json:"method"`
	Anonymous  int       `json:"anonymous_orders"`
}

type rfmParams struct {
	From, To time.Time // WIB dates; To is the reference date (inclusive)
	Channel  string
	Category string
	Stores   []string
	Filter   bool
	Settings RFMSettings
}

func (p rfmParams) key() string {
	b, _ := json.Marshal(map[string]any{
		"from": p.From.Format("2006-01-02"), "to": p.To.Format("2006-01-02"), "ch": p.Channel, "cat": p.Category,
		"stores": p.Stores, "f": p.Filter, "s": []any{p.Settings.Method, p.Settings.RecencyDays, p.Settings.FrequencyMin, p.Settings.MonetaryMin},
	})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

func (p rfmParams) isDefault() bool {
	return !p.Filter && p.Channel == "" && p.Category == ""
}

func wibDate(s string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", s, wib)
}

func (s *RFM) params(ctx context.Context, merchantID string, f RFMFilter) (rfmParams, error) {
	st, err := s.Settings(ctx, merchantID)
	if err != nil {
		return rfmParams{}, err
	}
	now := time.Now().In(wib)
	to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, wib)
	if f.To != "" {
		if to, err = wibDate(f.To); err != nil {
			return rfmParams{}, fmt.Errorf("%w: tanggal acuan tidak valid", ErrRFMRequest)
		}
	}
	from := to.AddDate(0, 0, 1-st.WindowDays)
	if f.From != "" {
		if from, err = wibDate(f.From); err != nil {
			return rfmParams{}, fmt.Errorf("%w: tanggal awal tidak valid", ErrRFMRequest)
		}
	}
	if from.After(to) {
		return rfmParams{}, fmt.Errorf("%w: tanggal awal setelah tanggal acuan", ErrRFMRequest)
	}
	if to.Sub(from) > 1096*24*time.Hour {
		return rfmParams{}, fmt.Errorf("%w: rentang maksimal 3 tahun", ErrRFMRequest)
	}
	channel, category := strings.TrimSpace(f.Channel), strings.TrimSpace(f.Category)
	if len(channel) > 60 || len(category) > 120 {
		return rfmParams{}, fmt.Errorf("%w: filter tidak valid", ErrRFMRequest)
	}
	filter, stores := heatmapStores(ctx)
	sort.Strings(stores)
	return rfmParams{From: from, To: to, Channel: channel, Category: category, Stores: stores, Filter: filter, Settings: st}, nil
}

// rfmValidStatus keeps the lines of orders that count as a purchase.
const rfmValidStatus = `f.order_status NOT IN ('CANCELLED', 'IN_CANCEL', 'UNPAID', 'TO_RETURN', 'RETURNED')
		  AND COALESCE(f.refund_status, 'NONE') <> 'FULL_REFUNDED'
		  AND NOT f.payment_void`

// rfmOrdersCTE selects valid orders from the Insight read model, one row per
// order with its customer key. Arguments: $1 merchant, $2 from (date, WIB),
// $3 to exclusive (date, WIB), $4 filter stores, $5 stores, $6 channel name
// ("" = all), $7 category ("" = all).
const rfmOrdersCTE = `
	rfm_orders AS (
		SELECT f.order_id AS id,
		       min(f.created_at_wib) AS order_at,
		       COALESCE(min(f.order_sn), '') AS order_sn,
		       min(f.order_status) AS status,
		       COALESCE(min(f.channel), '') AS channel,
		       COALESCE(min(f.store_name), '') AS store_name,
		       sum(GREATEST(COALESCE(f.line_net, 0), 0))::numeric AS amount,
		       COALESCE(sum(f.quantity), 0)::int AS items,
		       min(f.customer_key) AS ckey,
		       COALESCE(min(NULLIF(btrim(f.buyer_username), '')), '') AS cname
		FROM insight.fact_order_lines f
		WHERE f.merchant_id = $1
		  AND ` + rfmValidStatus + `
		  AND f.created_at_wib >= $2::date AND f.created_at_wib < $3::date
		  AND (NOT $4::bool OR f.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '' OR f.channel = $6)
		GROUP BY f.order_id
		HAVING ($7 = '' OR bool_or(f.category = $7))
	)`

// rfmScoredCTE aggregates rfm_orders per customer and scores them. Extra
// arguments: $8 reference date (date), $9 method, $10 recency days, $11 frequency min, $12 monetary min.
const rfmScoredCTE = `
	rfm_agg AS (
		SELECT ckey,
		       count(*)::int AS orders,
		       sum(amount) AS monetary,
		       min(order_at) AS first_at,
		       max(order_at) AS last_at,
		       COALESCE((array_agg(cname ORDER BY order_at DESC) FILTER (WHERE cname <> ''))[1], '') AS cname,
		       mode() WITHIN GROUP (ORDER BY channel) AS channel,
		       mode() WITHIN GROUP (ORDER BY store_name) AS store_name
		FROM rfm_orders WHERE ckey IS NOT NULL GROUP BY ckey
	),
	rfm_days AS (
		SELECT a.*, GREATEST(0, $8::date - a.last_at::date)::int AS rdays FROM rfm_agg a
	),
	rfm_rank AS (
		SELECT d.*,
		       percent_rank() OVER (ORDER BY rdays DESC) AS pr_r,
		       percent_rank() OVER (PARTITION BY orders > 1 ORDER BY orders) AS pr_f,
		       percent_rank() OVER (ORDER BY monetary) AS pr_m
		FROM rfm_days d
	),
	rfm_scored AS (
		SELECT k.*,
		       CASE WHEN $9 = 'THRESHOLD' THEN
		            CASE WHEN rdays <= ($10::int[])[1] THEN 5 WHEN rdays <= ($10::int[])[2] THEN 4
		                 WHEN rdays <= ($10::int[])[3] THEN 3 WHEN rdays <= ($10::int[])[4] THEN 2 ELSE 1 END
		            ELSE LEAST(5, 1 + floor(pr_r * 5))::int END AS r,
		       CASE WHEN $9 = 'THRESHOLD' THEN
		            CASE WHEN orders >= ($11::int[])[4] THEN 5 WHEN orders >= ($11::int[])[3] THEN 4
		                 WHEN orders >= ($11::int[])[2] THEN 3 WHEN orders >= ($11::int[])[1] THEN 2 ELSE 1 END
		            WHEN orders <= 1 THEN 1
		            ELSE LEAST(5, orders + 1, 2 + floor(pr_f * 4))::int END AS f,
		       CASE WHEN $9 = 'THRESHOLD' THEN
		            CASE WHEN monetary >= ($12::numeric[])[4] THEN 5 WHEN monetary >= ($12::numeric[])[3] THEN 4
		                 WHEN monetary >= ($12::numeric[])[2] THEN 3 WHEN monetary >= ($12::numeric[])[1] THEN 2 ELSE 1 END
		            ELSE LEAST(5, 1 + floor(pr_m * 5))::int END AS m
		FROM rfm_rank k
	)`

func rfmDay(t time.Time) string { return t.Format("2006-01-02") }

// ordersArgs are the arguments of rfmOrdersCTE for the window [from, to] (WIB days).
func (p rfmParams) ordersArgs(merchantID string, from, to time.Time) []any {
	return []any{merchantID, rfmDay(from), rfmDay(to.AddDate(0, 0, 1)), p.Filter, p.Stores, p.Channel, p.Category}
}

func (p rfmParams) args(merchantID string) []any {
	return append(p.ordersArgs(merchantID, p.From, p.To),
		rfmDay(p.To), p.Settings.Method, p.Settings.RecencyDays, p.Settings.FrequencyMin, p.Settings.MonetaryMin)
}

func scanRun(row pgx.Row) (RFMRun, error) {
	var r RFMRun
	var asOf, wf, wt time.Time
	var params []byte
	err := row.Scan(&r.ID, &asOf, &wf, &wt, &r.Customers, &r.Orders, &r.Revenue, &r.DurationMS, &r.ComputedAt, &params)
	if err != nil {
		return r, err
	}
	r.AsOf, r.WindowFrom, r.WindowTo = rfmDay(asOf), rfmDay(wf), rfmDay(wt)
	var p struct {
		Method    string `json:"method"`
		Anonymous int    `json:"anonymous_orders"`
	}
	_ = json.Unmarshal(params, &p)
	r.Method, r.Anonymous = p.Method, p.Anonymous
	return r, nil
}

const runCols = `id::text, as_of, window_from, window_to, customers, orders, revenue::float8, duration_ms, computed_at, params`

// freshRun is the latest run of the filter computed within the TTL.
func freshRun(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, merchantID, key string) (RFMRun, error) {
	return scanRun(q.QueryRow(ctx, `SELECT `+runCols+` FROM insight.rfm_runs
		WHERE merchant_id = $1 AND params_key = $2 AND computed_at > now() - $3::interval
		ORDER BY computed_at DESC LIMIT 1`, merchantID, key, fmt.Sprintf("%d seconds", int(rfmRunTTL.Seconds()))))
}

// run returns a fresh stored run for the filter, computing one when needed.
func (s *RFM) run(ctx context.Context, merchantID string, p rfmParams, force bool) (RFMRun, error) {
	if !force {
		run, err := freshRun(ctx, s.pool, merchantID, p.key())
		if err == nil {
			return run, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return run, err
		}
	}
	return s.compute(ctx, merchantID, p, !force)
}

// compute stores a new run. Concurrent requests for the same filter wait on an
// advisory lock; with reuse, a waiter returns the run the first one made.
func (s *RFM) compute(ctx context.Context, merchantID string, p rfmParams, reuse bool) (RFMRun, error) {
	started := time.Now()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RFMRun{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "rfm|"+merchantID+"|"+p.key()); err != nil {
		return RFMRun{}, fmt.Errorf("rfm lock: %w", err)
	}
	if reuse {
		run, err := freshRun(ctx, tx, merchantID, p.key())
		if err == nil {
			return run, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return run, err
		}
	}

	params, _ := json.Marshal(map[string]any{
		"method": p.Settings.Method, "channel": p.Channel, "category": p.Category, "stores": p.Stores,
		"store_filter": p.Filter, "recency_days": p.Settings.RecencyDays, "frequency_min": p.Settings.FrequencyMin,
		"monetary_min": p.Settings.MonetaryMin,
	})
	var runID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO insight.rfm_runs (merchant_id, params_key, params, is_default, as_of, window_from, window_to)
		VALUES ($1, $2, $3, $4, $5, $6, $5) RETURNING id::text`,
		merchantID, p.key(), params, p.isDefault(), p.To, p.From).Scan(&runID); err != nil {
		return RFMRun{}, fmt.Errorf("rfm run: %w", err)
	}

	if _, err := tx.Exec(ctx, `WITH `+rfmOrdersCTE+`,`+rfmScoredCTE+`
		INSERT INTO insight.rfm_customer_scores
			(run_id, customer_key, customer_name, channel, store_name, orders, monetary, first_order_at, last_order_at, recency_days, r, f, m, segment)
		SELECT $13::uuid, s.ckey, CASE WHEN s.cname = '' THEN s.ckey ELSE s.cname END, s.channel, s.store_name,
		       s.orders, s.monetary, s.first_at AT TIME ZONE 'Asia/Jakarta', s.last_at AT TIME ZONE 'Asia/Jakarta',
		       s.rdays, s.r, s.f, s.m, `+rfmSegmentSQL+`
		FROM rfm_scored s`, append(p.args(merchantID), runID)...); err != nil {
		return RFMRun{}, fmt.Errorf("rfm scores: %w", err)
	}

	// Orders without a buyer identity are excluded; count them for transparency.
	var anonymous int
	if err := tx.QueryRow(ctx, `WITH `+rfmOrdersCTE+` SELECT count(*)::int FROM rfm_orders WHERE ckey IS NULL`,
		p.ordersArgs(merchantID, p.From, p.To)...).Scan(&anonymous); err != nil {
		return RFMRun{}, fmt.Errorf("rfm anonymous: %w", err)
	}

	ms := int(time.Since(started).Milliseconds())
	run, err := scanRun(tx.QueryRow(ctx, `
		UPDATE insight.rfm_runs r SET
			customers = x.n_customers, orders = x.n_orders, revenue = x.n_revenue, duration_ms = $2,
			params = r.params || jsonb_build_object('anonymous_orders', $3::int)
		FROM (SELECT count(*)::int AS n_customers, COALESCE(sum(orders), 0)::int AS n_orders, COALESCE(sum(monetary), 0) AS n_revenue
		      FROM insight.rfm_customer_scores WHERE run_id = $1) x
		WHERE r.id = $1
		RETURNING r.id::text, r.as_of, r.window_from, r.window_to, r.customers, r.orders, r.revenue::float8, r.duration_ms, r.computed_at, r.params`, runID, ms, anonymous))
	if err != nil {
		return RFMRun{}, fmt.Errorf("rfm run totals: %w", err)
	}

	if p.isDefault() {
		if _, err := tx.Exec(ctx, `
			INSERT INTO insight.rfm_segment_history (merchant_id, as_of, segment, customers, revenue)
			SELECT $1, $2, segment, count(*), sum(monetary) FROM insight.rfm_customer_scores WHERE run_id = $3 GROUP BY segment
			ON CONFLICT (merchant_id, as_of, segment) DO UPDATE SET customers = EXCLUDED.customers, revenue = EXCLUDED.revenue`,
			merchantID, p.To, runID); err != nil {
			return RFMRun{}, fmt.Errorf("rfm history: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return RFMRun{}, err
	}
	return run, nil
}

// ownRun checks that the run belongs to the merchant.
func (s *RFM) ownRun(ctx context.Context, merchantID, runID string) error {
	if !uuidLike(runID) {
		return ErrRFMNotFound
	}
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM insight.rfm_runs WHERE id = $1 AND merchant_id = $2)`, runID, merchantID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrRFMNotFound
	}
	return nil
}
