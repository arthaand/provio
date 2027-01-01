package insight

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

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

// Customers pages, filters and sorts the customers of a run.
func (s *RFM) Customers(ctx context.Context, merchantID string, q RFMCustomerQuery) (RFMCustomerPage, error) {
	out := RFMCustomerPage{Items: []RFMCustomer{}}
	if err := s.ownRun(ctx, merchantID, q.RunID); err != nil {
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
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int FROM insight.rfm_customer_scores WHERE `+where, args...).Scan(&out.Total); err != nil {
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
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`SELECT %s FROM insight.rfm_customer_scores WHERE %s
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

// CustomersAll streams every matching customer of a run (CSV export).
func (s *RFM) CustomersAll(ctx context.Context, merchantID string, q RFMCustomerQuery, fn func(RFMCustomer) error) error {
	if err := s.ownRun(ctx, merchantID, q.RunID); err != nil {
		return err
	}
	where, args := rfmCustomerWhere(q)
	rows, err := s.pool.Query(ctx, `SELECT `+rfmCustomerCols+` FROM insight.rfm_customer_scores WHERE `+where+` ORDER BY monetary DESC, customer_key`, args...)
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

// CustomerDetail returns a customer of a run with order history and segment changes.
func (s *RFM) CustomerDetail(ctx context.Context, merchantID, runID, key string) (RFMCustomerDetail, error) {
	out := RFMCustomerDetail{Orders: []RFMOrder{}, Months: []RFMMonth{}, SegmentHistory: []RFMSegmentChange{}, TopProducts: []RFMOption{}}
	if err := s.ownRun(ctx, merchantID, runID); err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+rfmCustomerCols+` FROM insight.rfm_customer_scores WHERE run_id = $1 AND customer_key = $2`, runID, key)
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
	if err := s.customerOrders(ctx, &out, merchantID, key); err != nil {
		return out, err
	}
	if err := s.topProducts(ctx, &out, merchantID); err != nil {
		return out, err
	}
	return out, s.segmentHistory(ctx, &out, merchantID, key)
}

// customerOrders loads the customer's valid orders of the last two years (store
// scope applies), the monthly totals of the last 12 months and the buying rhythm.
func (s *RFM) customerOrders(ctx context.Context, out *RFMCustomerDetail, merchantID, key string) error {
	filter, stores := heatmapStores(ctx)
	now := time.Now().In(wib)
	rows, err := s.pool.Query(ctx, `WITH `+rfmOrdersCTE+`
		SELECT id::text, order_sn, order_at AT TIME ZONE 'Asia/Jakarta', channel, store_name, status, amount::float8, items
		FROM rfm_orders WHERE ckey = $8
		ORDER BY order_at DESC LIMIT 200`,
		merchantID, rfmDay(now.AddDate(-2, 0, 0)), rfmDay(now.AddDate(0, 0, 1)), filter, stores, "", "", key)
	if err != nil {
		return err
	}
	defer rows.Close()
	months := map[string]*RFMMonth{}
	var dates []time.Time
	for rows.Next() {
		var o RFMOrder
		if err := rows.Scan(&o.ID, &o.OrderSN, &o.Date, &o.Channel, &o.Store, &o.Status, &o.Amount, &o.Items); err != nil {
			return err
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
	if err := rows.Err(); err != nil {
		return err
	}
	// The last 12 months, oldest first, including months without purchases.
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
	return nil
}

// topProducts lists the products the customer bought most often.
func (s *RFM) topProducts(ctx context.Context, out *RFMCustomerDetail, merchantID string) error {
	if len(out.Orders) == 0 {
		return nil
	}
	ids := make([]string, 0, len(out.Orders))
	for _, o := range out.Orders {
		ids = append(ids, o.ID)
	}
	rows, err := s.pool.Query(ctx, `SELECT COALESCE(product_name, ''), sum(quantity)::int FROM insight.fact_order_lines
		WHERE merchant_id = $1 AND order_id = ANY($2::uuid[]) GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 5`, merchantID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var qty int
		if err := rows.Scan(&name, &qty); err != nil {
			return err
		}
		out.TopProducts = append(out.TopProducts, RFMOption{Value: fmt.Sprint(qty), Label: name})
	}
	return rows.Err()
}

// segmentHistory is the customer's segment in each stored default run (one per day).
func (s *RFM) segmentHistory(ctx context.Context, out *RFMCustomerDetail, merchantID, key string) error {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (ru.as_of) ru.as_of, sc.segment, sc.r, sc.f, sc.m
		FROM insight.rfm_customer_scores sc JOIN insight.rfm_runs ru ON ru.id = sc.run_id
		WHERE ru.merchant_id = $1 AND ru.is_default AND sc.customer_key = $2
		ORDER BY ru.as_of, ru.computed_at DESC`, merchantID, key)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d time.Time
		var ch RFMSegmentChange
		var r, f, m int
		if err := rows.Scan(&d, &ch.Segment, &r, &f, &m); err != nil {
			return err
		}
		ch.AsOf, ch.Score = rfmDay(d), fmt.Sprintf("%d%d%d", r, f, m)
		out.SegmentHistory = append(out.SegmentHistory, ch)
	}
	return rows.Err()
}
