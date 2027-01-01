package insight

import (
	"context"
	"fmt"
	"math"
	"time"
)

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

// Dashboard computes (or reuses) the run for the filter and summarises it.
func (s *RFM) Dashboard(ctx context.Context, merchantID string, f RFMFilter, force bool) (RFMDashboard, error) {
	out := RFMDashboard{Segments: []RFMSegmentStat{}, Matrix: []RFMMatrixCell{}, Values: []RFMValueBucket{}, Trend: []RFMTrendPoint{},
		Rules: RFMSegmentRules, Channels: []RFMOption{}, Categories: []string{}}
	p, err := s.params(ctx, merchantID, f)
	if err != nil {
		return out, err
	}
	out.Settings = p.Settings
	if out.Run, err = s.run(ctx, merchantID, p, force); err != nil {
		return out, err
	}
	bySeg, err := s.segments(ctx, &out)
	if err != nil {
		return out, err
	}
	if err := s.kpis(ctx, &out, bySeg); err != nil {
		return out, err
	}
	if err := s.matrix(ctx, &out); err != nil {
		return out, err
	}
	if err := s.values(ctx, &out); err != nil {
		return out, err
	}
	for _, st := range rfmLifecycle {
		stage := RFMLifecycleStage{Stage: st.Stage, Segments: st.Segments}
		for _, seg := range st.Segments {
			if v, ok := bySeg[seg]; ok {
				stage.Customers += v.Customers
				stage.Revenue += v.Revenue
			}
		}
		out.Lifecycle = append(out.Lifecycle, stage)
	}
	if err := s.thresholds(ctx, &out); err != nil {
		return out, err
	}
	// Segment trend: merchant-wide history of the default run. Not shown to
	// store-scoped views, which must not see other stores' customers.
	if p.Filter {
		out.TrendNote = "STORE_SCOPED"
	} else if err := s.trend(ctx, &out, merchantID, p.To); err != nil {
		return out, err
	}
	return out, s.options(ctx, &out, merchantID)
}

func (s *RFM) segments(ctx context.Context, out *RFMDashboard) (map[string]*RFMSegmentStat, error) {
	run := out.Run
	bySeg := map[string]*RFMSegmentStat{}
	rows, err := s.pool.Query(ctx, `
		SELECT segment, count(*)::int, COALESCE(sum(monetary), 0)::float8, avg(recency_days)::float8, avg(orders)::float8, avg(monetary)::float8
		FROM insight.rfm_customer_scores WHERE run_id = $1 GROUP BY segment`, run.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st RFMSegmentStat
		if err := rows.Scan(&st.Segment, &st.Customers, &st.Revenue, &st.AvgRecencyDays, &st.AvgOrders, &st.AvgMonetary); err != nil {
			return nil, err
		}
		bySeg[st.Segment] = &st
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, seg := range RFMSegmentOrder {
		st, ok := bySeg[seg]
		if !ok {
			st = &RFMSegmentStat{Segment: seg}
		}
		if run.Customers > 0 {
			st.ShareCustomers = round1(100 * float64(st.Customers) / float64(run.Customers))
		}
		if run.Revenue > 0 {
			st.ShareRevenue = round1(100 * st.Revenue / run.Revenue)
		}
		st.AvgRecencyDays, st.AvgOrders, st.AvgMonetary = round1(st.AvgRecencyDays), round2(st.AvgOrders), math.Round(st.AvgMonetary)
		out.Segments = append(out.Segments, *st)
	}
	return bySeg, nil
}

func (s *RFM) kpis(ctx context.Context, out *RFMDashboard, bySeg map[string]*RFMSegmentStat) error {
	run := out.Run
	k := RFMKPIs{Customers: run.Customers, Revenue: run.Revenue}
	count := func(segs ...string) int {
		n := 0
		for _, seg := range segs {
			if v, ok := bySeg[seg]; ok {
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
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE r >= 3)::int, count(*) FILTER (WHERE orders >= 2)::int
		FROM insight.rfm_customer_scores WHERE run_id = $1`, run.ID).Scan(&k.Active, &repeat); err != nil {
		return err
	}
	if run.Customers > 0 {
		k.AvgFrequency = round2(float64(run.Orders) / float64(run.Customers))
		k.RepeatRate = round1(100 * float64(repeat) / float64(run.Customers))
	}
	if run.Orders > 0 {
		k.AvgOrderValue = math.Round(run.Revenue / float64(run.Orders))
	}
	out.KPIs = k
	return nil
}

func (s *RFM) matrix(ctx context.Context, out *RFMDashboard) error {
	cells := map[[2]int]RFMMatrixCell{}
	rows, err := s.pool.Query(ctx, `SELECT r, f, count(*)::int, COALESCE(sum(monetary), 0)::float8
		FROM insight.rfm_customer_scores WHERE run_id = $1 GROUP BY r, f`, out.Run.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c RFMMatrixCell
		if err := rows.Scan(&c.R, &c.F, &c.Customers, &c.Revenue); err != nil {
			return err
		}
		cells[[2]int{c.R, c.F}] = c
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for r := 5; r >= 1; r-- {
		for f := 1; f <= 5; f++ {
			c, ok := cells[[2]int{r, f}]
			if !ok {
				c = RFMMatrixCell{R: r, F: f}
			}
			out.Matrix = append(out.Matrix, c)
		}
	}
	return nil
}

func (s *RFM) values(ctx context.Context, out *RFMDashboard) error {
	for _, b := range rfmValueBuckets {
		hi := b.Max
		if hi == 0 {
			hi = math.MaxFloat64
		}
		if err := s.pool.QueryRow(ctx, `SELECT count(*)::int, COALESCE(sum(monetary), 0)::float8 FROM insight.rfm_customer_scores
			WHERE run_id = $1 AND monetary >= $2 AND monetary < $3`, out.Run.ID, b.Min, hi).Scan(&b.Customers, &b.Revenue); err != nil {
			return err
		}
		out.Values = append(out.Values, b)
	}
	return nil
}

// thresholds reports the score ranges observed in the run (what 1..5 mean).
func (s *RFM) thresholds(ctx context.Context, out *RFMDashboard) error {
	scoreRanges := func(col, metric string) ([]RFMScoreRange, error) {
		rs := []RFMScoreRange{}
		rows, err := s.pool.Query(ctx, fmt.Sprintf(`SELECT %s, min(%s)::float8, max(%s)::float8, count(*)::int FROM insight.rfm_customer_scores
			WHERE run_id = $1 GROUP BY 1 ORDER BY 1 DESC`, col, metric, metric), out.Run.ID)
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
	var err error
	if out.Thresholds.Recency, err = scoreRanges("r", "recency_days"); err != nil {
		return err
	}
	if out.Thresholds.Frequency, err = scoreRanges("f", "orders"); err != nil {
		return err
	}
	out.Thresholds.Monetary, err = scoreRanges("m", "monetary")
	return err
}

func (s *RFM) trend(ctx context.Context, out *RFMDashboard, merchantID string, asOf time.Time) error {
	rows, err := s.pool.Query(ctx, `SELECT as_of, segment, customers FROM insight.rfm_segment_history
		WHERE merchant_id = $1 AND as_of >= $2::date - 400 ORDER BY as_of`, merchantID, asOf)
	if err != nil {
		return err
	}
	defer rows.Close()
	points := map[string]*RFMTrendPoint{}
	var order []string
	for rows.Next() {
		var d time.Time
		var seg string
		var n int
		if err := rows.Scan(&d, &seg, &n); err != nil {
			return err
		}
		key := rfmDay(d)
		pt, ok := points[key]
		if !ok {
			pt = &RFMTrendPoint{AsOf: key, Segments: map[string]int{}}
			points[key] = pt
			order = append(order, key)
		}
		pt.Segments[seg] = n
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range order {
		out.Trend = append(out.Trend, *points[k])
	}
	return nil
}

// options lists the channel and category filter choices from the read model.
func (s *RFM) options(ctx context.Context, out *RFMDashboard, merchantID string) error {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT channel FROM insight.fact_order_lines
		WHERE merchant_id = $1 AND COALESCE(channel, '') <> '' ORDER BY 1`, merchantID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return err
		}
		out.Channels = append(out.Channels, RFMOption{Value: c, Label: c})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.pool.Query(ctx, `SELECT DISTINCT category FROM insight.dim_products
		WHERE merchant_id = $1 AND COALESCE(category, '') <> '' ORDER BY 1`, merchantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return err
		}
		out.Categories = append(out.Categories, c)
	}
	return rows.Err()
}
