package insight

// RFM Analysis (Recency, Frequency, Monetary): PROViO Insight > Customer Intelligence.
//
// Source of truth: valid orders in commerce.orders. A customer is one buyer key:
//   - offline / POS orders with a customer record:  "cus-<customer id>"
//   - offline orders with a phone number:           "tel-<hash of phone>"
//   - marketplace orders:                           "usr-<hash of username>"
// The marketplace key is the same pseudonym the PII retention job writes into
// buyer_username after 90 days, so a buyer's recent (plain) and old (scrubbed)
// orders group together, and the key never exposes the username. Orders
// without any buyer identity are left out (reported as anonymous orders).
//
// Valid orders: not cancelled, unpaid, returned or fully refunded, and not a
// voided POS sale. Monetary is the order's item value (deal price × quantity;
// buyer_paid_amount from marketplaces is often only a partial settlement
// figure), falling back to buyer_paid_amount for orders without items;
// frequency counts distinct orders; recency is measured in WIB days from the
// last valid order to the reference date (the end of the analysis window).
//
// Scores (PERCENTILE method): R and M are quintiles (percent_rank × 5), R
// reversed so recent buyers score high. F is 1 for a single order and 2–5 for
// repeat buyers by their percentile among repeat buyers, at most orders + 1
// (F 5 needs 4+ orders): most marketplace buyers order once, and a plain
// quintile would jump from F 1 straight to F 5.
// Ties share a score. The THRESHOLD method uses the merchant's fixed ranges.
//
// A computation ("run") is stored per filter set and reused for six hours, so
// opening the dashboard does not rescan orders. A daily job computes the
// default run (all stores, the configured window) and records segment sizes
// for the trend chart.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrRFMRequest is a bad RFM request (dates, filters, settings).
var ErrRFMRequest = errors.New("rfm: invalid request")

// ErrRFMNotFound is an unknown run, customer or campaign.
var ErrRFMNotFound = errors.New("rfm: not found")

const rfmRunTTL = 6 * time.Hour

// RFM segments, in rule order (the first matching rule wins).
const (
	SegChampions      = "CHAMPIONS"
	SegLoyal          = "LOYAL"
	SegCannotLose     = "CANNOT_LOSE"
	SegAtRisk         = "AT_RISK"
	SegPotentialLoyal = "POTENTIAL_LOYALIST"
	SegRecent         = "RECENT"
	SegPromising      = "PROMISING"
	SegNeedAttention  = "NEED_ATTENTION"
	SegAboutToSleep   = "ABOUT_TO_SLEEP"
	SegHibernating    = "HIBERNATING"
	SegLost           = "LOST"
)

// RFMSegmentOrder lists every segment from best to worst for display.
var RFMSegmentOrder = []string{
	SegChampions, SegLoyal, SegPotentialLoyal, SegRecent, SegPromising, SegNeedAttention,
	SegAboutToSleep, SegAtRisk, SegCannotLose, SegHibernating, SegLost,
}

// RFMSegmentRule is a transparent segment rule shown to users next to the data.
type RFMSegmentRule struct {
	Segment string `json:"segment"`
	Rule    string `json:"rule"`
}

// RFMSegmentRules mirrors rfmSegmentSQL, in evaluation order.
var RFMSegmentRules = []RFMSegmentRule{
	{SegChampions, "R ≥ 4, F ≥ 4, M ≥ 4"},
	{SegLoyal, "R ≥ 3, F ≥ 4"},
	{SegCannotLose, "R ≤ 2, F ≥ 4, M ≥ 4"},
	{SegAtRisk, "R ≤ 2 dan (F ≥ 3 atau M ≥ 4)"},
	{SegPotentialLoyal, "R ≥ 4, F 2–3"},
	{SegRecent, "R = 5, F = 1"},
	{SegPromising, "R = 4, F = 1"},
	{SegNeedAttention, "R = 3 dan (F 2–3 atau M ≥ 4)"},
	{SegAboutToSleep, "R = 3, F = 1"},
	{SegHibernating, "R = 2 (lainnya)"},
	{SegLost, "R = 1 (lainnya)"},
}

// rfmSegmentSQL assigns the segment from columns r, f, m (see RFMSegmentRules).
const rfmSegmentSQL = `CASE
	WHEN r >= 4 AND f >= 4 AND m >= 4 THEN 'CHAMPIONS'
	WHEN r >= 3 AND f >= 4 THEN 'LOYAL'
	WHEN r <= 2 AND f >= 4 AND m >= 4 THEN 'CANNOT_LOSE'
	WHEN r <= 2 AND (f >= 3 OR m >= 4) THEN 'AT_RISK'
	WHEN r >= 4 AND f BETWEEN 2 AND 3 THEN 'POTENTIAL_LOYALIST'
	WHEN r = 5 AND f = 1 THEN 'RECENT'
	WHEN r = 4 AND f = 1 THEN 'PROMISING'
	WHEN r = 3 AND (f BETWEEN 2 AND 3 OR m >= 4) THEN 'NEED_ATTENTION'
	WHEN r = 3 THEN 'ABOUT_TO_SLEEP'
	WHEN r = 2 THEN 'HIBERNATING'
	ELSE 'LOST' END`

// rfmLifecycle groups segments into customer lifecycle stages.
var rfmLifecycle = []struct {
	Stage    string
	Segments []string
}{
	{"NEW", []string{SegRecent, SegPromising}},
	{"GROWING", []string{SegPotentialLoyal}},
	{"LOYAL", []string{SegChampions, SegLoyal}},
	{"COOLING", []string{SegNeedAttention, SegAboutToSleep}},
	{"AT_RISK", []string{SegAtRisk, SegCannotLose}},
	{"LOST", []string{SegHibernating, SegLost}},
}

// ---- Settings ----------------------------------------------------------------

// RFMSettings are the scoring parameters of a merchant.
type RFMSettings struct {
	Method       string    `json:"method"` // PERCENTILE | THRESHOLD
	WindowDays   int       `json:"window_days"`
	RecencyDays  []int     `json:"recency_days"`  // THRESHOLD: max days for R = 5, 4, 3, 2
	FrequencyMin []int     `json:"frequency_min"` // THRESHOLD: min orders for F = 2, 3, 4, 5
	MonetaryMin  []float64 `json:"monetary_min"`  // THRESHOLD: min rupiah for M = 2, 3, 4, 5
	UpdatedAt    time.Time `json:"updated_at"`
	UpdatedBy    string    `json:"updated_by"`
}

func defaultRFMSettings() RFMSettings {
	return RFMSettings{
		Method: "PERCENTILE", WindowDays: 365,
		RecencyDays: []int{30, 60, 120, 240}, FrequencyMin: []int{2, 3, 5, 8},
		MonetaryMin: []float64{100000, 300000, 750000, 2000000},
	}
}

// RFMSettings returns the merchant's scoring parameters (defaults when unset).
func (m *Module) RFMSettings(ctx context.Context, merchantID string) (RFMSettings, error) {
	s := defaultRFMSettings()
	err := m.pool.QueryRow(ctx, `
		SELECT method, window_days, recency_days, frequency_min, monetary_min::float8[], updated_at, updated_by
		FROM insight.rfm_settings WHERE merchant_id = $1`, merchantID).
		Scan(&s.Method, &s.WindowDays, &s.RecencyDays, &s.FrequencyMin, &s.MonetaryMin, &s.UpdatedAt, &s.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultRFMSettings(), nil
	}
	return s, err
}

func ascendingInts(v []int) bool {
	for i := 1; i < len(v); i++ {
		if v[i] <= v[i-1] {
			return false
		}
	}
	return true
}

// SaveRFMSettings validates and stores the merchant's scoring parameters.
func (m *Module) SaveRFMSettings(ctx context.Context, merchantID, actor string, in RFMSettings) (RFMSettings, error) {
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	if in.Method != "PERCENTILE" && in.Method != "THRESHOLD" {
		return in, fmt.Errorf("%w: metode harus PERCENTILE atau THRESHOLD", ErrRFMRequest)
	}
	if in.WindowDays < 30 || in.WindowDays > 1095 {
		return in, fmt.Errorf("%w: periode analisis 30–1095 hari", ErrRFMRequest)
	}
	if len(in.RecencyDays) != 4 || len(in.FrequencyMin) != 4 || len(in.MonetaryMin) != 4 {
		return in, fmt.Errorf("%w: setiap ambang batas berisi 4 nilai", ErrRFMRequest)
	}
	if !ascendingInts(in.RecencyDays) || in.RecencyDays[0] < 1 {
		return in, fmt.Errorf("%w: ambang Recency harus naik dan minimal 1 hari", ErrRFMRequest)
	}
	if !ascendingInts(in.FrequencyMin) || in.FrequencyMin[0] < 2 {
		return in, fmt.Errorf("%w: ambang Frequency harus naik dan minimal 2 transaksi", ErrRFMRequest)
	}
	for i, v := range in.MonetaryMin {
		if v <= 0 || (i > 0 && v <= in.MonetaryMin[i-1]) {
			return in, fmt.Errorf("%w: ambang Monetary harus positif dan naik", ErrRFMRequest)
		}
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO insight.rfm_settings (merchant_id, method, window_days, recency_days, frequency_min, monetary_min, updated_at, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, now(), $7)
		ON CONFLICT (merchant_id) DO UPDATE SET method = EXCLUDED.method, window_days = EXCLUDED.window_days,
			recency_days = EXCLUDED.recency_days, frequency_min = EXCLUDED.frequency_min,
			monetary_min = EXCLUDED.monetary_min, updated_at = now(), updated_by = EXCLUDED.updated_by`,
		merchantID, in.Method, in.WindowDays, in.RecencyDays, in.FrequencyMin, in.MonetaryMin, actor)
	if err != nil {
		return in, err
	}
	return m.RFMSettings(ctx, merchantID)
}

// ---- Runs --------------------------------------------------------------------

// RFMFilter selects the orders of a computation. Store scope comes from ctx.
type RFMFilter struct {
	From      string `json:"from"`       // YYYY-MM-DD (WIB), inclusive; empty = window before To
	To        string `json:"to"`         // YYYY-MM-DD (WIB), inclusive; the reference date; empty = today
	ChannelID string `json:"channel_id"` // commerce.sales_channels id
	Category  string `json:"category"`   // inventory.products category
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
	From, To  time.Time // WIB dates; To is the reference date (inclusive)
	ChannelID string
	Category  string
	Stores    []string
	Filter    bool
	Settings  RFMSettings
}

func (p rfmParams) key() string {
	b, _ := json.Marshal(map[string]any{
		"from": p.From.Format("2006-01-02"), "to": p.To.Format("2006-01-02"), "ch": p.ChannelID, "cat": p.Category,
		"stores": p.Stores, "f": p.Filter, "s": []any{p.Settings.Method, p.Settings.RecencyDays, p.Settings.FrequencyMin, p.Settings.MonetaryMin},
	})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

func (p rfmParams) isDefault() bool {
	return !p.Filter && p.ChannelID == "" && p.Category == ""
}

func wibDate(s string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", s, wib)
}

func (m *Module) rfmParams(ctx context.Context, merchantID string, f RFMFilter) (rfmParams, error) {
	st, err := m.RFMSettings(ctx, merchantID)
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
	if f.ChannelID != "" && !uuidLike(f.ChannelID) {
		return rfmParams{}, fmt.Errorf("%w: channel tidak valid", ErrRFMRequest)
	}
	filter, stores := heatmapStores(ctx)
	sort.Strings(stores)
	return rfmParams{From: from, To: to, ChannelID: f.ChannelID, Category: strings.TrimSpace(f.Category), Stores: stores, Filter: filter, Settings: st}, nil
}

// rfmOrdersCTE selects valid orders with their customer key. Arguments:
// $1 merchant, $2 from (timestamptz), $3 to exclusive, $4 filter stores, $5 stores,
// $6 channel id (” = all), $7 category (” = all).
const rfmOrdersCTE = `
	rfm_orders AS (
		SELECT o.id, o.order_date, o.sales_channel_id, o.seller_store_id,
		       COALESCE(NULLIF((SELECT sum(GREATEST(oi.deal_price, 0) * GREATEST(oi.quantity, 0)) FROM commerce.order_items oi WHERE oi.order_id = o.id), 0),
		                GREATEST(COALESCE(o.buyer_paid_amount, 0), 0))::numeric AS amount,
		       CASE
		           WHEN ot.customer_id IS NOT NULL THEN 'cus-' || ot.customer_id::text
		           WHEN length(regexp_replace(COALESCE(ot.customer_phone, ''), '\D', '', 'g')) >= 8
		               THEN 'tel-' || substr(encode(sha256(convert_to(o.merchant_id::text || '|' || regexp_replace(ot.customer_phone, '\D', '', 'g'), 'UTF8')), 'hex'), 1, 12)
		           WHEN btrim(COALESCE(o.buyer_username, '')) = '' THEN NULL
		           WHEN o.buyer_username LIKE 'usr-%' THEN o.buyer_username
		           ELSE 'usr-' || substr(encode(sha256(convert_to(o.merchant_id::text || '|' || lower(btrim(o.buyer_username)), 'UTF8')), 'hex'), 1, 12)
		       END AS ckey,
		       COALESCE(NULLIF(btrim(c.name), ''), NULLIF(btrim(ot.customer_name), ''), NULLIF(btrim(o.buyer_username), ''), '') AS cname
		FROM commerce.orders o
		LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id
		LEFT JOIN commerce.customers c ON c.id = ot.customer_id
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'IN_CANCEL', 'UNPAID', 'TO_RETURN', 'RETURNED')
		  AND COALESCE(o.refund_status, 'NONE') <> 'FULL_REFUNDED'
		  AND COALESCE(ot.payment_status, 'PAID') <> 'VOID'
		  AND o.order_date >= $2 AND o.order_date < $3
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '' OR o.sales_channel_id::text = $6)
		  AND ($7 = '' OR EXISTS (
		        SELECT 1 FROM commerce.order_items oi
		        JOIN inventory.products p ON p.id = oi.product_id
		        WHERE oi.order_id = o.id AND p.category = $7))
	)`

// rfmScoredCTE aggregates rfm_orders per customer and scores them. Extra
// arguments: $8 reference date (date), $9 method, $10 recency days, $11 frequency min, $12 monetary min.
const rfmScoredCTE = `
	rfm_agg AS (
		SELECT ckey,
		       count(DISTINCT id)::int AS orders,
		       sum(amount) AS monetary,
		       min(order_date) AS first_at,
		       max(order_date) AS last_at,
		       COALESCE((array_agg(cname ORDER BY order_date DESC) FILTER (WHERE cname <> ''))[1], '') AS cname,
		       mode() WITHIN GROUP (ORDER BY sales_channel_id) AS channel_id,
		       mode() WITHIN GROUP (ORDER BY seller_store_id) AS store_id
		FROM rfm_orders WHERE ckey IS NOT NULL GROUP BY ckey
	),
	rfm_days AS (
		SELECT a.*, GREATEST(0, $8::date - (a.last_at AT TIME ZONE 'Asia/Jakarta')::date)::int AS rdays FROM rfm_agg a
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

func (p rfmParams) args(merchantID string) []any {
	return []any{
		merchantID, p.From, p.To.AddDate(0, 0, 1), p.Filter, p.Stores, p.ChannelID, p.Category,
		p.To, p.Settings.Method, p.Settings.RecencyDays, p.Settings.FrequencyMin, p.Settings.MonetaryMin,
	}
}

func scanRun(row pgx.Row) (RFMRun, error) {
	var r RFMRun
	var asOf, wf, wt time.Time
	var params []byte
	err := row.Scan(&r.ID, &asOf, &wf, &wt, &r.Customers, &r.Orders, &r.Revenue, &r.DurationMS, &r.ComputedAt, &params)
	if err != nil {
		return r, err
	}
	r.AsOf, r.WindowFrom, r.WindowTo = asOf.Format("2006-01-02"), wf.Format("2006-01-02"), wt.Format("2006-01-02")
	var p struct {
		Method    string `json:"method"`
		Anonymous int    `json:"anonymous_orders"`
	}
	_ = json.Unmarshal(params, &p)
	r.Method, r.Anonymous = p.Method, p.Anonymous
	return r, nil
}

const runCols = `id::text, as_of, window_from, window_to, customers, orders, revenue::float8, duration_ms, computed_at, params`

// rfmRun returns a fresh stored run for the filter, computing one when needed.
func (m *Module) rfmRun(ctx context.Context, merchantID string, p rfmParams, force bool) (RFMRun, error) {
	key := p.key()
	if !force {
		run, err := scanRun(m.pool.QueryRow(ctx, `SELECT `+runCols+` FROM insight.rfm_runs
			WHERE merchant_id = $1 AND params_key = $2 AND computed_at > now() - $3::interval
			ORDER BY computed_at DESC LIMIT 1`, merchantID, key, fmt.Sprintf("%d seconds", int(rfmRunTTL.Seconds()))))
		if err == nil {
			return run, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return run, err
		}
	}
	return m.computeRFMRun(ctx, merchantID, p, !force)
}

// computeRFMRun stores a new run. Concurrent requests for the same filter wait
// on an advisory lock; with reuse, a waiter returns the run the first one made.
func (m *Module) computeRFMRun(ctx context.Context, merchantID string, p rfmParams, reuse bool) (RFMRun, error) {
	started := time.Now()
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return RFMRun{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "rfm|"+merchantID+"|"+p.key()); err != nil {
		return RFMRun{}, fmt.Errorf("rfm lock: %w", err)
	}
	if reuse {
		run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runCols+` FROM insight.rfm_runs
			WHERE merchant_id = $1 AND params_key = $2 AND computed_at > now() - $3::interval
			ORDER BY computed_at DESC LIMIT 1`, merchantID, p.key(), fmt.Sprintf("%d seconds", int(rfmRunTTL.Seconds()))))
		if err == nil {
			return run, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return run, err
		}
	}

	params, _ := json.Marshal(map[string]any{
		"method": p.Settings.Method, "channel_id": p.ChannelID, "category": p.Category, "stores": p.Stores,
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

	args := append(p.args(merchantID), runID)
	if _, err := tx.Exec(ctx, `WITH `+rfmOrdersCTE+`,`+rfmScoredCTE+`
		INSERT INTO insight.rfm_customer_scores
			(run_id, customer_key, customer_name, channel, store_name, orders, monetary, first_order_at, last_order_at, recency_days, r, f, m, segment)
		SELECT $13::uuid, s.ckey, CASE WHEN s.cname = '' THEN s.ckey ELSE s.cname END,
		       COALESCE(sc.name, sc.code, ''), COALESCE(ss.store_name, ''),
		       s.orders, s.monetary, s.first_at, s.last_at, s.rdays, s.r, s.f, s.m, `+rfmSegmentSQL+`
		FROM rfm_scored s
		LEFT JOIN commerce.sales_channels sc ON sc.id = s.channel_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = s.store_id`, args...); err != nil {
		return RFMRun{}, fmt.Errorf("rfm scores: %w", err)
	}

	// Orders without a buyer identity are excluded; count them for transparency.
	var anonymous int
	if err := tx.QueryRow(ctx, `WITH `+rfmOrdersCTE+` SELECT count(*)::int FROM rfm_orders WHERE ckey IS NULL`,
		p.args(merchantID)[:7]...).Scan(&anonymous); err != nil {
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

// ---- Dashboard ---------------------------------------------------------------

// RFMSegmentStat is one segment of a run.
type RFMSegmentStat struct {
	Segment        string  `json:"segment"`
	Customers      int     `json:"customers"`
	Revenue        float64 `json:"revenue"`
	ShareCustomers float64 `json:"share_customers"`
	ShareRevenue   float64 `json:"share_revenue"`
	AvgRecencyDays float64 `json:"avg_recency_days"`
	AvgOrders      float64 `json:"avg_orders"`
	AvgMonetary    float64 `json:"avg_monetary"`
}

// RFMMatrixCell is one Recency × Frequency cell.
type RFMMatrixCell struct {
	R         int     `json:"r"`
	F         int     `json:"f"`
	Customers int     `json:"customers"`
	Revenue   float64 `json:"revenue"`
}

// RFMValueBucket is one monetary range.
type RFMValueBucket struct {
	Key       string  `json:"key"`
	Min       float64 `json:"min"`
	Max       float64 `json:"max"` // 0 = no upper bound
	Customers int     `json:"customers"`
	Revenue   float64 `json:"revenue"`
}

// RFMLifecycleStage groups segments into a lifecycle stage.
type RFMLifecycleStage struct {
	Stage     string   `json:"stage"`
	Segments  []string `json:"segments"`
	Customers int      `json:"customers"`
	Revenue   float64  `json:"revenue"`
}

// RFMTrendPoint is the segment sizes of the default run on one day.
type RFMTrendPoint struct {
	AsOf     string         `json:"as_of"`
	Segments map[string]int `json:"segments"`
}

// RFMKPIs are the headline figures.
type RFMKPIs struct {
	Customers     int     `json:"customers"`
	Active        int     `json:"active"` // R ≥ 3
	Champions     int     `json:"champions"`
	Loyal         int     `json:"loyal"`
	Potential     int     `json:"potential"` // potential loyalists, promising, recent
	AtRisk        int     `json:"at_risk"`   // about to sleep, at risk, cannot lose them
	Inactive      int     `json:"inactive"`  // hibernating, lost
	AvgFrequency  float64 `json:"avg_frequency"`
	AvgOrderValue float64 `json:"avg_order_value"`
	Revenue       float64 `json:"revenue"`
	RepeatRate    float64 `json:"repeat_rate"` // customers with 2+ orders
}

// RFMOption is a filter choice.
type RFMOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// RFMDashboard is the RFM overview of one run.
type RFMDashboard struct {
	Run        RFMRun              `json:"run"`
	KPIs       RFMKPIs             `json:"kpis"`
	Segments   []RFMSegmentStat    `json:"segments"`
	Matrix     []RFMMatrixCell     `json:"matrix"`
	Values     []RFMValueBucket    `json:"values"`
	Lifecycle  []RFMLifecycleStage `json:"lifecycle"`
	Trend      []RFMTrendPoint     `json:"trend"`
	TrendNote  string              `json:"trend_note,omitempty"`
	Rules      []RFMSegmentRule    `json:"rules"`
	Settings   RFMSettings         `json:"settings"`
	Channels   []RFMOption         `json:"channels"`
	Categories []string            `json:"categories"`
	Thresholds RFMThresholds       `json:"thresholds"`
}

// RFMThresholds explains what each score means in this run (ranges per score).
type RFMThresholds struct {
	Recency   []RFMScoreRange `json:"recency"`
	Frequency []RFMScoreRange `json:"frequency"`
	Monetary  []RFMScoreRange `json:"monetary"`
}

// RFMScoreRange is the observed range of a metric for one score.
type RFMScoreRange struct {
	Score     int     `json:"score"`
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	Customers int     `json:"customers"`
}

var rfmValueBuckets = []RFMValueBucket{
	{Key: "lt100k", Min: 0, Max: 100000},
	{Key: "100k_250k", Min: 100000, Max: 250000},
	{Key: "250k_500k", Min: 250000, Max: 500000},
	{Key: "500k_1m", Min: 500000, Max: 1000000},
	{Key: "1m_2_5m", Min: 1000000, Max: 2500000},
	{Key: "2_5m_5m", Min: 2500000, Max: 5000000},
	{Key: "gt5m", Min: 5000000},
}

// RFMDashboard computes (or reuses) the run for the filter and summarises it.
func (m *Module) RFMDashboard(ctx context.Context, merchantID string, f RFMFilter, force bool) (RFMDashboard, error) {
	out := RFMDashboard{Segments: []RFMSegmentStat{}, Matrix: []RFMMatrixCell{}, Values: []RFMValueBucket{}, Trend: []RFMTrendPoint{},
		Rules: RFMSegmentRules, Channels: []RFMOption{}, Categories: []string{}}
	p, err := m.rfmParams(ctx, merchantID, f)
	if err != nil {
		return out, err
	}
	out.Settings = p.Settings
	run, err := m.rfmRun(ctx, merchantID, p, force)
	if err != nil {
		return out, err
	}
	out.Run = run

	// Segments.
	bySeg := map[string]*RFMSegmentStat{}
	rows, err := m.pool.Query(ctx, `
		SELECT segment, count(*)::int, COALESCE(sum(monetary), 0)::float8, avg(recency_days)::float8, avg(orders)::float8, avg(monetary)::float8
		FROM insight.rfm_customer_scores WHERE run_id = $1 GROUP BY segment`, run.ID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var s RFMSegmentStat
		if err := rows.Scan(&s.Segment, &s.Customers, &s.Revenue, &s.AvgRecencyDays, &s.AvgOrders, &s.AvgMonetary); err != nil {
			rows.Close()
			return out, err
		}
		bySeg[s.Segment] = &s
	}
	rows.Close()
	for _, seg := range RFMSegmentOrder {
		s, ok := bySeg[seg]
		if !ok {
			s = &RFMSegmentStat{Segment: seg}
		}
		if run.Customers > 0 {
			s.ShareCustomers = round1(100 * float64(s.Customers) / float64(run.Customers))
		}
		if run.Revenue > 0 {
			s.ShareRevenue = round1(100 * s.Revenue / run.Revenue)
		}
		s.AvgRecencyDays, s.AvgOrders, s.AvgMonetary = round1(s.AvgRecencyDays), round2(s.AvgOrders), math.Round(s.AvgMonetary)
		out.Segments = append(out.Segments, *s)
	}

	// KPIs.
	k := RFMKPIs{Customers: run.Customers, Revenue: run.Revenue}
	count := func(segs ...string) int {
		n := 0
		for _, s := range segs {
			if v, ok := bySeg[s]; ok {
				n += v.Customers
			}
		}
		return n
	}
	k.Champions, k.Loyal = count(SegChampions), count(SegLoyal)
	k.Potential = count(SegPotentialLoyal, SegPromising, SegRecent)
	k.AtRisk = count(SegAboutToSleep, SegAtRisk, SegCannotLose)
	k.Inactive = count(SegHibernating, SegLost)
	var repeat int
	if err := m.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE r >= 3)::int, count(*) FILTER (WHERE orders >= 2)::int
		FROM insight.rfm_customer_scores WHERE run_id = $1`, run.ID).Scan(&k.Active, &repeat); err != nil {
		return out, err
	}
	if run.Customers > 0 {
		k.AvgFrequency = round2(float64(run.Orders) / float64(run.Customers))
		k.RepeatRate = round1(100 * float64(repeat) / float64(run.Customers))
	}
	if run.Orders > 0 {
		k.AvgOrderValue = math.Round(run.Revenue / float64(run.Orders))
	}
	out.KPIs = k

	// R × F matrix.
	cells := map[[2]int]RFMMatrixCell{}
	rows, err = m.pool.Query(ctx, `SELECT r, f, count(*)::int, COALESCE(sum(monetary), 0)::float8
		FROM insight.rfm_customer_scores WHERE run_id = $1 GROUP BY r, f`, run.ID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var c RFMMatrixCell
		if err := rows.Scan(&c.R, &c.F, &c.Customers, &c.Revenue); err != nil {
			rows.Close()
			return out, err
		}
		cells[[2]int{c.R, c.F}] = c
	}
	rows.Close()
	for r := 5; r >= 1; r-- {
		for f := 1; f <= 5; f++ {
			c, ok := cells[[2]int{r, f}]
			if !ok {
				c = RFMMatrixCell{R: r, F: f}
			}
			out.Matrix = append(out.Matrix, c)
		}
	}

	// Monetary distribution.
	for _, b := range rfmValueBuckets {
		hi := b.Max
		if hi == 0 {
			hi = math.MaxFloat64
		}
		if err := m.pool.QueryRow(ctx, `SELECT count(*)::int, COALESCE(sum(monetary), 0)::float8 FROM insight.rfm_customer_scores
			WHERE run_id = $1 AND monetary >= $2 AND monetary < $3`, run.ID, b.Min, hi).Scan(&b.Customers, &b.Revenue); err != nil {
			return out, err
		}
		out.Values = append(out.Values, b)
	}

	// Lifecycle.
	for _, st := range rfmLifecycle {
		stage := RFMLifecycleStage{Stage: st.Stage, Segments: st.Segments}
		for _, s := range st.Segments {
			if v, ok := bySeg[s]; ok {
				stage.Customers += v.Customers
				stage.Revenue += v.Revenue
			}
		}
		out.Lifecycle = append(out.Lifecycle, stage)
	}

	// Score ranges observed in this run (explains what 1..5 mean).
	scoreRanges := func(col, metric string) ([]RFMScoreRange, error) {
		rs := []RFMScoreRange{}
		q := fmt.Sprintf(`SELECT %s, min(%s)::float8, max(%s)::float8, count(*)::int FROM insight.rfm_customer_scores
			WHERE run_id = $1 GROUP BY 1 ORDER BY 1 DESC`, col, metric, metric)
		rows, err := m.pool.Query(ctx, q, run.ID)
		if err != nil {
			return rs, err
		}
		defer rows.Close()
		for rows.Next() {
			var x RFMScoreRange
			if err := rows.Scan(&x.Score, &x.Min, &x.Max, &x.Customers); err != nil {
				return rs, err
			}
			rs = append(rs, x)
		}
		return rs, rows.Err()
	}
	if out.Thresholds.Recency, err = scoreRanges("r", "recency_days"); err != nil {
		return out, err
	}
	if out.Thresholds.Frequency, err = scoreRanges("f", "orders"); err != nil {
		return out, err
	}
	if out.Thresholds.Monetary, err = scoreRanges("m", "monetary"); err != nil {
		return out, err
	}

	// Segment trend: merchant-wide history of the default run. Not shown to
	// store-scoped views, which must not see other stores' customers.
	if p.Filter {
		out.TrendNote = "STORE_SCOPED"
	} else {
		rows, err = m.pool.Query(ctx, `SELECT as_of, segment, customers FROM insight.rfm_segment_history
			WHERE merchant_id = $1 AND as_of >= $2::date - 400 ORDER BY as_of`, merchantID, p.To)
		if err != nil {
			return out, err
		}
		points := map[string]*RFMTrendPoint{}
		var order []string
		for rows.Next() {
			var d time.Time
			var seg string
			var n int
			if err := rows.Scan(&d, &seg, &n); err != nil {
				rows.Close()
				return out, err
			}
			key := d.Format("2006-01-02")
			pt, ok := points[key]
			if !ok {
				pt = &RFMTrendPoint{AsOf: key, Segments: map[string]int{}}
				points[key] = pt
				order = append(order, key)
			}
			pt.Segments[seg] = n
		}
		rows.Close()
		for _, k := range order {
			out.Trend = append(out.Trend, *points[k])
		}
	}

	// Filter options.
	rows, err = m.pool.Query(ctx, `SELECT DISTINCT sc.id::text, COALESCE(sc.name, sc.code)
		FROM commerce.orders o JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		WHERE o.merchant_id = $1 ORDER BY 2`, merchantID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var o RFMOption
		if err := rows.Scan(&o.Value, &o.Label); err != nil {
			rows.Close()
			return out, err
		}
		out.Channels = append(out.Channels, o)
	}
	rows.Close()
	rows, err = m.pool.Query(ctx, `SELECT DISTINCT category FROM inventory.products
		WHERE merchant_id = $1 AND COALESCE(category, '') <> '' ORDER BY 1`, merchantID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return out, err
		}
		out.Categories = append(out.Categories, c)
	}
	rows.Close()
	return out, nil
}

// ---- Customers ---------------------------------------------------------------

// RFMCustomer is one scored customer.
type RFMCustomer struct {
	Key          string    `json:"key"`
	Name         string    `json:"name"`
	Channel      string    `json:"channel"`
	Store        string    `json:"store"`
	Orders       int       `json:"orders"`
	Monetary     float64   `json:"monetary"`
	AvgOrder     float64   `json:"avg_order"`
	FirstOrderAt time.Time `json:"first_order_at"`
	LastOrderAt  time.Time `json:"last_order_at"`
	RecencyDays  int       `json:"recency_days"`
	R            int       `json:"r"`
	F            int       `json:"f"`
	M            int       `json:"m"`
	Score        string    `json:"score"` // e.g. "545"
	Segment      string    `json:"segment"`
}

// RFMCustomerQuery pages the customers of a run.
type RFMCustomerQuery struct {
	RunID    string
	Segment  string
	Search   string
	R, F, M  int // 0 = any
	Sort     string
	Desc     bool
	Page     int
	PageSize int
}

// RFMCustomerPage is one page of customers.
type RFMCustomerPage struct {
	Items    []RFMCustomer `json:"items"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

var rfmSortCols = map[string]string{
	"monetary": "monetary", "orders": "orders", "recency": "recency_days", "last_order": "last_order_at",
	"name": "lower(customer_name)", "score": "(r * 100 + f * 10 + m)", "avg_order": "(monetary / NULLIF(orders, 0))",
}

func (m *Module) ownRun(ctx context.Context, merchantID, runID string) error {
	if !uuidLike(runID) {
		return ErrRFMNotFound
	}
	var ok bool
	if err := m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM insight.rfm_runs WHERE id = $1 AND merchant_id = $2)`, runID, merchantID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrRFMNotFound
	}
	return nil
}

func rfmCustomerWhere(q RFMCustomerQuery) (string, []any) {
	where := []string{"run_id = $1"}
	args := []any{q.RunID}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if q.Segment != "" {
		add("segment = $%d", q.Segment)
	}
	if s := strings.TrimSpace(q.Search); s != "" {
		args = append(args, s)
		n := len(args)
		where = append(where, fmt.Sprintf("(customer_name ILIKE '%%' || $%d || '%%' OR customer_key ILIKE '%%' || $%d || '%%')", n, n))
	}
	if q.R > 0 {
		add("r = $%d", q.R)
	}
	if q.F > 0 {
		add("f = $%d", q.F)
	}
	if q.M > 0 {
		add("m = $%d", q.M)
	}
	return strings.Join(where, " AND "), args
}

const rfmCustomerCols = `customer_key, customer_name, channel, store_name, orders, monetary::float8, first_order_at, last_order_at, recency_days, r, f, m, segment`

func scanCustomer(rows pgx.Rows) (RFMCustomer, error) {
	var c RFMCustomer
	err := rows.Scan(&c.Key, &c.Name, &c.Channel, &c.Store, &c.Orders, &c.Monetary, &c.FirstOrderAt, &c.LastOrderAt, &c.RecencyDays, &c.R, &c.F, &c.M, &c.Segment)
	if c.Orders > 0 {
		c.AvgOrder = math.Round(c.Monetary / float64(c.Orders))
	}
	c.Score = fmt.Sprintf("%d%d%d", c.R, c.F, c.M)
	return c, err
}

// RFMCustomers pages, filters and sorts the customers of a run.
func (m *Module) RFMCustomers(ctx context.Context, merchantID string, q RFMCustomerQuery) (RFMCustomerPage, error) {
	out := RFMCustomerPage{Items: []RFMCustomer{}}
	if err := m.ownRun(ctx, merchantID, q.RunID); err != nil {
		return out, err
	}
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 25
	}
	if q.Page < 1 {
		q.Page = 1
	}
	out.Page, out.PageSize = q.Page, q.PageSize
	where, args := rfmCustomerWhere(q)
	if err := m.pool.QueryRow(ctx, `SELECT count(*)::int FROM insight.rfm_customer_scores WHERE `+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	col, ok := rfmSortCols[q.Sort]
	if !ok {
		col = "monetary"
		q.Desc = true
	}
	dir := "ASC"
	if q.Desc {
		dir = "DESC"
	}
	args = append(args, q.PageSize, (q.Page-1)*q.PageSize)
	rows, err := m.pool.Query(ctx, fmt.Sprintf(`SELECT %s FROM insight.rfm_customer_scores WHERE %s
		ORDER BY %s %s NULLS LAST, customer_key LIMIT $%d OFFSET $%d`, rfmCustomerCols, where, col, dir, len(args)-1, len(args)), args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, c)
	}
	return out, rows.Err()
}

// RFMCustomersAll streams every matching customer of a run (CSV export).
func (m *Module) RFMCustomersAll(ctx context.Context, merchantID string, q RFMCustomerQuery, fn func(RFMCustomer) error) error {
	if err := m.ownRun(ctx, merchantID, q.RunID); err != nil {
		return err
	}
	where, args := rfmCustomerWhere(q)
	rows, err := m.pool.Query(ctx, `SELECT `+rfmCustomerCols+` FROM insight.rfm_customer_scores WHERE `+where+` ORDER BY monetary DESC, customer_key`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return err
		}
		if err := fn(c); err != nil {
			return err
		}
	}
	return rows.Err()
}

// RFMOrder is one valid order of a customer.
type RFMOrder struct {
	ID      string    `json:"id"`
	OrderSN string    `json:"order_sn"`
	Date    time.Time `json:"date"`
	Channel string    `json:"channel"`
	Store   string    `json:"store"`
	Status  string    `json:"status"`
	Amount  float64   `json:"amount"`
	Items   int       `json:"items"`
}

// RFMMonth is a customer's purchases in one month.
type RFMMonth struct {
	Month  string  `json:"month"`
	Orders int     `json:"orders"`
	Amount float64 `json:"amount"`
}

// RFMSegmentChange is the customer's segment in one stored default run.
type RFMSegmentChange struct {
	AsOf    string `json:"as_of"`
	Segment string `json:"segment"`
	Score   string `json:"score"`
}

// RFMCustomerDetail is one customer with history.
type RFMCustomerDetail struct {
	Customer       RFMCustomer        `json:"customer"`
	Orders         []RFMOrder         `json:"orders"`
	Months         []RFMMonth         `json:"months"`
	SegmentHistory []RFMSegmentChange `json:"segment_history"`
	TopProducts    []RFMOption        `json:"top_products"`
	AvgDaysBetween float64            `json:"avg_days_between"`
}

// RFMCustomerDetail returns a customer of a run with order history and segment changes.
func (m *Module) RFMCustomerDetail(ctx context.Context, merchantID, runID, key string) (RFMCustomerDetail, error) {
	out := RFMCustomerDetail{Orders: []RFMOrder{}, Months: []RFMMonth{}, SegmentHistory: []RFMSegmentChange{}, TopProducts: []RFMOption{}}
	if err := m.ownRun(ctx, merchantID, runID); err != nil {
		return out, err
	}
	rows, err := m.pool.Query(ctx, `SELECT `+rfmCustomerCols+` FROM insight.rfm_customer_scores WHERE run_id = $1 AND customer_key = $2`, runID, key)
	if err != nil {
		return out, err
	}
	found := false
	for rows.Next() {
		if out.Customer, err = scanCustomer(rows); err != nil {
			rows.Close()
			return out, err
		}
		found = true
	}
	rows.Close()
	if !found {
		return out, ErrRFMNotFound
	}

	// Valid orders of the customer in the last two years (store scope applies).
	filter, stores := heatmapStores(ctx)
	since := time.Now().In(wib).AddDate(-2, 0, 0)
	rows, err = m.pool.Query(ctx, `WITH `+rfmOrdersCTE+`
		SELECT o.id::text, COALESCE(o.external_order_sn, ''), o.order_date, COALESCE(sc.name, sc.code, ''), COALESCE(ss.store_name, ''),
		       o.order_status, r.amount::float8,
		       COALESCE((SELECT sum(oi.quantity) FROM commerce.order_items oi WHERE oi.order_id = o.id), 0)::int
		FROM rfm_orders r
		JOIN commerce.orders o ON o.id = r.id
		LEFT JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id
		WHERE r.ckey = $8
		ORDER BY o.order_date DESC LIMIT 200`,
		merchantID, since, time.Now().Add(24*time.Hour), filter, stores, "", "", key)
	if err != nil {
		return out, err
	}
	months := map[string]*RFMMonth{}
	var dates []time.Time
	for rows.Next() {
		var o RFMOrder
		if err := rows.Scan(&o.ID, &o.OrderSN, &o.Date, &o.Channel, &o.Store, &o.Status, &o.Amount, &o.Items); err != nil {
			rows.Close()
			return out, err
		}
		out.Orders = append(out.Orders, o)
		dates = append(dates, o.Date)
		k := o.Date.In(wib).Format("2006-01")
		mo, ok := months[k]
		if !ok {
			mo = &RFMMonth{Month: k}
			months[k] = mo
		}
		mo.Orders++
		mo.Amount += o.Amount
	}
	rows.Close()
	// The last 12 months, oldest first, including months without purchases.
	now := time.Now().In(wib)
	for i := 11; i >= 0; i-- {
		k := time.Date(now.Year(), now.Month()-time.Month(i), 1, 0, 0, 0, 0, wib).Format("2006-01")
		if mo, ok := months[k]; ok {
			out.Months = append(out.Months, *mo)
		} else {
			out.Months = append(out.Months, RFMMonth{Month: k})
		}
	}
	if len(dates) > 1 {
		span := dates[0].Sub(dates[len(dates)-1]).Hours() / 24
		out.AvgDaysBetween = round1(span / float64(len(dates)-1))
	}

	// Products bought most often.
	if len(out.Orders) > 0 {
		ids := make([]string, 0, len(out.Orders))
		for _, o := range out.Orders {
			ids = append(ids, o.ID)
		}
		rows, err = m.pool.Query(ctx, `SELECT COALESCE(oi.product_name, ''), sum(oi.quantity)::int FROM commerce.order_items oi
			WHERE oi.order_id = ANY($1::uuid[]) GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 5`, ids)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var name string
			var qty int
			if err := rows.Scan(&name, &qty); err != nil {
				rows.Close()
				return out, err
			}
			out.TopProducts = append(out.TopProducts, RFMOption{Value: fmt.Sprint(qty), Label: name})
		}
		rows.Close()
	}

	// Segment changes across the stored default runs (one per day).
	rows, err = m.pool.Query(ctx, `SELECT DISTINCT ON (ru.as_of) ru.as_of, s.segment, s.r, s.f, s.m
		FROM insight.rfm_customer_scores s JOIN insight.rfm_runs ru ON ru.id = s.run_id
		WHERE ru.merchant_id = $1 AND ru.is_default AND s.customer_key = $2
		ORDER BY ru.as_of, ru.computed_at DESC`, merchantID, key)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var d time.Time
		var ch RFMSegmentChange
		var r, f, mm int
		if err := rows.Scan(&d, &ch.Segment, &r, &f, &mm); err != nil {
			rows.Close()
			return out, err
		}
		ch.AsOf, ch.Score = d.Format("2006-01-02"), fmt.Sprintf("%d%d%d", r, f, mm)
		out.SegmentHistory = append(out.SegmentHistory, ch)
	}
	rows.Close()
	return out, nil
}

// ---- Campaigns (PROViO Growth) -----------------------------------------------

// RFMCampaignInput creates a segment campaign from a run.
type RFMCampaignInput struct {
	Name        string `json:"name"`
	Segment     string `json:"segment"`
	RunID       string `json:"run_id"`
	Offer       string `json:"offer"`
	VoucherCode string `json:"voucher_code"`
	ChannelNote string `json:"channel_note"`
	StartsOn    string `json:"starts_on"`
	EndsOn      string `json:"ends_on"`
}

// RFMCampaign is a campaign with its measured results.
type RFMCampaign struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Segment        string    `json:"segment"`
	Offer          string    `json:"offer"`
	VoucherCode    string    `json:"voucher_code"`
	ChannelNote    string    `json:"channel_note"`
	StartsOn       string    `json:"starts_on"`
	EndsOn         string    `json:"ends_on"`
	Audience       int       `json:"audience"`
	CreatedBy      string    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
	Status         string    `json:"status"` // SCHEDULED | RUNNING | ENDED
	Converted      int       `json:"converted"`
	ConversionRate float64   `json:"conversion_rate"`
	Revenue        float64   `json:"revenue"`
	Orders         int       `json:"orders"`
	BaseConverted  int       `json:"baseline_converted"` // same-length window before the start
	BaseRevenue    float64   `json:"baseline_revenue"`
	BaseRate       float64   `json:"baseline_rate"`
	RevenueLift    float64   `json:"revenue_lift"` // % vs baseline
}

func validSegment(s string) bool {
	for _, x := range RFMSegmentOrder {
		if x == s {
			return true
		}
	}
	return false
}

// CreateRFMCampaign snapshots the segment's customers of a run as the audience.
func (m *Module) CreateRFMCampaign(ctx context.Context, merchantID, actor string, in RFMCampaignInput) (RFMCampaign, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 160 {
		return RFMCampaign{}, fmt.Errorf("%w: nama campaign wajib (maks. 160 karakter)", ErrRFMRequest)
	}
	if !validSegment(in.Segment) {
		return RFMCampaign{}, fmt.Errorf("%w: segmen tidak valid", ErrRFMRequest)
	}
	start, err1 := wibDate(in.StartsOn)
	end, err2 := wibDate(in.EndsOn)
	if err1 != nil || err2 != nil || end.Before(start) {
		return RFMCampaign{}, fmt.Errorf("%w: tanggal campaign tidak valid", ErrRFMRequest)
	}
	if len(in.VoucherCode) > 60 {
		return RFMCampaign{}, fmt.Errorf("%w: kode voucher maks. 60 karakter", ErrRFMRequest)
	}
	if err := m.ownRun(ctx, merchantID, in.RunID); err != nil {
		return RFMCampaign{}, err
	}
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return RFMCampaign{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO insight.rfm_campaigns
		(merchant_id, name, segment, offer, voucher_code, channel_note, starts_on, ends_on, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id::text`,
		merchantID, in.Name, in.Segment, strings.TrimSpace(in.Offer), strings.TrimSpace(in.VoucherCode),
		strings.TrimSpace(in.ChannelNote), start, end, actor).Scan(&id); err != nil {
		return RFMCampaign{}, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO insight.rfm_campaign_members (campaign_id, customer_key, customer_name)
		SELECT $1, customer_key, customer_name FROM insight.rfm_customer_scores WHERE run_id = $2 AND segment = $3`, id, in.RunID, in.Segment)
	if err != nil {
		return RFMCampaign{}, err
	}
	if tag.RowsAffected() == 0 {
		return RFMCampaign{}, fmt.Errorf("%w: segmen ini tidak berisi pelanggan", ErrRFMRequest)
	}
	if _, err := tx.Exec(ctx, `UPDATE insight.rfm_campaigns SET audience_count = $2 WHERE id = $1`, id, tag.RowsAffected()); err != nil {
		return RFMCampaign{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RFMCampaign{}, err
	}
	list, err := m.RFMCampaigns(ctx, merchantID, id)
	if err != nil || len(list) == 0 {
		return RFMCampaign{}, err
	}
	return list[0], nil
}

// RFMCampaigns lists the merchant's campaigns (one when id is set) with results:
// audience members who ordered during the campaign vs. the same-length window before it.
func (m *Module) RFMCampaigns(ctx context.Context, merchantID, id string) ([]RFMCampaign, error) {
	out := []RFMCampaign{}
	q := `SELECT c.id::text, c.name, c.segment, c.offer, c.voucher_code, c.channel_note, c.starts_on, c.ends_on, c.audience_count,
		       COALESCE(NULLIF(u.username, ''), split_part(u.email, '@', 1), ''), c.created_at
		FROM insight.rfm_campaigns c LEFT JOIN identity.users u ON u.id::text = c.created_by
		WHERE c.merchant_id = $1`
	args := []any{merchantID}
	if id != "" {
		if !uuidLike(id) {
			return out, ErrRFMNotFound
		}
		q += ` AND c.id = $2`
		args = append(args, id)
	}
	rows, err := m.pool.Query(ctx, q+` ORDER BY c.created_at DESC LIMIT 100`, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var c RFMCampaign
		var s, e time.Time
		if err := rows.Scan(&c.ID, &c.Name, &c.Segment, &c.Offer, &c.VoucherCode, &c.ChannelNote, &s, &e, &c.Audience, &c.CreatedBy, &c.CreatedAt); err != nil {
			rows.Close()
			return out, err
		}
		c.StartsOn, c.EndsOn = s.Format("2006-01-02"), e.Format("2006-01-02")
		today := time.Now().In(wib).Format("2006-01-02")
		switch {
		case today < c.StartsOn:
			c.Status = "SCHEDULED"
		case today > c.EndsOn:
			c.Status = "ENDED"
		default:
			c.Status = "RUNNING"
		}
		out = append(out, c)
	}
	rows.Close()

	filter, stores := heatmapStores(ctx)
	for i := range out {
		c := &out[i]
		s, _ := wibDate(c.StartsOn)
		e, _ := wibDate(c.EndsOn)
		days := int(e.Sub(s).Hours()/24) + 1
		baseStart := s.AddDate(0, 0, -days)
		measure := func(from, to time.Time) (int, int, float64, error) {
			var buyers, orders int
			var revenue float64
			err := m.pool.QueryRow(ctx, `WITH `+rfmOrdersCTE+`
				SELECT count(DISTINCT r.ckey)::int, count(DISTINCT r.id)::int, COALESCE(sum(r.amount), 0)::float8
				FROM rfm_orders r JOIN insight.rfm_campaign_members cm ON cm.customer_key = r.ckey AND cm.campaign_id = $8`,
				merchantID, from, to, filter, stores, "", "", c.ID).Scan(&buyers, &orders, &revenue)
			return buyers, orders, revenue, err
		}
		var err error
		if c.Converted, c.Orders, c.Revenue, err = measure(s, e.AddDate(0, 0, 1)); err != nil {
			return out, err
		}
		if c.BaseConverted, _, c.BaseRevenue, err = measure(baseStart, s); err != nil {
			return out, err
		}
		if c.Audience > 0 {
			c.ConversionRate = round1(100 * float64(c.Converted) / float64(c.Audience))
			c.BaseRate = round1(100 * float64(c.BaseConverted) / float64(c.Audience))
		}
		if c.BaseRevenue > 0 {
			c.RevenueLift = round1(100 * (c.Revenue - c.BaseRevenue) / c.BaseRevenue)
		}
	}
	return out, nil
}

// RFMCampaignMembers streams a campaign's audience (CSV export).
func (m *Module) RFMCampaignMembers(ctx context.Context, merchantID, id string, fn func(key, name string) error) error {
	if !uuidLike(id) {
		return ErrRFMNotFound
	}
	rows, err := m.pool.Query(ctx, `SELECT cm.customer_key, cm.customer_name FROM insight.rfm_campaign_members cm
		JOIN insight.rfm_campaigns c ON c.id = cm.campaign_id WHERE c.id = $1 AND c.merchant_id = $2 ORDER BY cm.customer_name`, id, merchantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var k, name string
		if err := rows.Scan(&k, &name); err != nil {
			return err
		}
		n++
		if err := fn(k, name); err != nil {
			return err
		}
	}
	if n == 0 {
		var exists bool
		_ = m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM insight.rfm_campaigns WHERE id = $1 AND merchant_id = $2)`, id, merchantID).Scan(&exists)
		if !exists {
			return ErrRFMNotFound
		}
	}
	return rows.Err()
}

// ---- Background job ------------------------------------------------------------

// RunRFMDaily computes today's default run for the merchant (once a day),
// backfills six month-end points of segment history on first use, and prunes
// old runs: filtered runs after two days, default runs after 35 days except
// the last run of each month (kept 13 months for segment changes).
func (m *Module) RunRFMDaily(ctx context.Context, merchantID string) error {
	p, err := m.rfmParams(ctx, merchantID, RFMFilter{})
	if err != nil {
		return err
	}
	var done bool
	if err := m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM insight.rfm_runs
		WHERE merchant_id = $1 AND is_default AND as_of = $2 AND params_key = $3)`, merchantID, p.To, p.key()).Scan(&done); err != nil {
		return err
	}
	if !done {
		if _, err := m.computeRFMRun(ctx, merchantID, p, false); err != nil {
			return err
		}
	}

	var points int
	if err := m.pool.QueryRow(ctx, `SELECT count(DISTINCT as_of)::int FROM insight.rfm_segment_history WHERE merchant_id = $1`, merchantID).Scan(&points); err != nil {
		return err
	}
	if points < 3 {
		for i := 6; i >= 1; i-- {
			monthEnd := time.Date(p.To.Year(), p.To.Month()-time.Month(i)+1, 1, 0, 0, 0, 0, wib).AddDate(0, 0, -1)
			bp := p
			bp.To, bp.From = monthEnd, monthEnd.AddDate(0, 0, 1-p.Settings.WindowDays)
			if _, err := m.pool.Exec(ctx, `WITH `+rfmOrdersCTE+`,`+rfmScoredCTE+`
				INSERT INTO insight.rfm_segment_history (merchant_id, as_of, segment, customers, revenue)
				SELECT $1, $8::date, seg, count(*), sum(monetary)
				FROM (SELECT monetary, `+rfmSegmentSQL+` AS seg FROM rfm_scored) x GROUP BY seg
				ON CONFLICT (merchant_id, as_of, segment) DO NOTHING`, bp.args(merchantID)...); err != nil {
				return fmt.Errorf("rfm backfill: %w", err)
			}
		}
	}

	_, err = m.pool.Exec(ctx, `
		DELETE FROM insight.rfm_runs r
		WHERE r.merchant_id = $1 AND (
		      (NOT r.is_default AND r.computed_at < now() - interval '2 days')
		   OR (r.is_default AND r.as_of < current_date - 35 AND r.id <> (
		          SELECT x.id FROM insight.rfm_runs x
		          WHERE x.merchant_id = r.merchant_id AND x.is_default AND date_trunc('month', x.as_of) = date_trunc('month', r.as_of)
		          ORDER BY x.as_of DESC, x.computed_at DESC LIMIT 1))
		   OR (r.is_default AND r.as_of < current_date - 400))`, merchantID)
	return err
}
