package insight

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/insight/repository"
)

// Heatmaps is the Sales Map (heat map grid, overview and conversion tab). It is
// separate from Module so the Insight facade keeps its size; it needs only the
// database.
type Heatmaps struct {
	pool *pgxpool.Pool
}

// NewHeatmaps returns the Sales Map on the Insight module's database.
func NewHeatmaps(m *Module) *Heatmaps { return &Heatmaps{pool: m.pool} }

// Heat Map Analytics: one measure grid (row dimension × time) per data source.
//
//	orders    order lines, by creation hour (WIB)
//	ads       Shopee Ads campaigns per day (per hour: see ConversionReport)
//	stock     inventory ledger movements, by hour (WIB)
//	purchase  purchase orders, per order date
//
// Every cell carries the base measures, not a finished ratio, so the page can
// derive margin, conversion or ROAS without averaging averages. Row, column and
// grand totals come from GROUPING SETS because distinct orders and buyers of
// cells cannot be added up.

const (
	heatmapMaxHourlyDays = 31  // date × hour columns stay readable and light
	heatmapMaxRangeDays  = 731 // two years
	heatmapMaxRows       = 50
	heatmapMinPeakClicks = 30 // a conversion peak needs this many ad clicks
)

// ErrHeatmapRequest is returned for a source, dimension or period that does not exist.
var ErrHeatmapRequest = errors.New("heatmap: invalid request")

// HeatmapRequest selects one heatmap. From and To are WIB dates, inclusive.
type HeatmapRequest struct {
	Source   string // orders | ads | stock | purchase
	Row      string // row dimension of the source
	Column   string // day | week | month | year | weekday_hour | weekday | hour
	RankBy   string // base measure that orders the rows
	Limit    int
	From, To string

	ProductIDs []string // source orders only: master products, empty = all
}

// HeatmapMeasures are the base measures of a cell, row, column or grid; only
// those of the requested source are set.
type HeatmapMeasures struct {
	// orders
	Revenue       float64 `json:"revenue,omitempty"`
	Profit        float64 `json:"profit,omitempty"`         // revenue − HPP − marketplace fees, lines with HPP only
	CostedRevenue float64 `json:"costed_revenue,omitempty"` // revenue of the lines with HPP
	Orders        int64   `json:"orders,omitempty"`
	Units         int64   `json:"units,omitempty"`
	AllOrders     int64   `json:"all_orders,omitempty"` // including cancelled
	Cancelled     int64   `json:"cancelled,omitempty"`
	Returned      int64   `json:"returned,omitempty"`
	Buyers        int64   `json:"buyers,omitempty"`
	RepeatBuyers  int64   `json:"repeat_buyers,omitempty"`
	ProcessHours  float64 `json:"process_hours,omitempty"` // sum over Processed
	Processed     int64   `json:"processed,omitempty"`
	ShipDue       int64   `json:"ship_due,omitempty"` // shipped orders with a deadline
	ShipLate      int64   `json:"ship_late,omitempty"`
	// ads
	Impressions int64   `json:"impressions,omitempty"`
	Clicks      int64   `json:"clicks,omitempty"`
	AdOrders    int64   `json:"ad_orders,omitempty"`
	AdSpend     float64 `json:"ad_spend,omitempty"`
	AdGMV       float64 `json:"ad_gmv,omitempty"`
	// stock
	StockOut int64 `json:"stock_out,omitempty"`
	StockIn  int64 `json:"stock_in,omitempty"`
	// purchase
	PurchaseOrders int64   `json:"purchase_orders,omitempty"`
	PurchaseUnits  int64   `json:"purchase_units,omitempty"`
	PurchaseValue  float64 `json:"purchase_value,omitempty"`
}

// HeatmapRow is one row with its totals over the grid period.
type HeatmapRow struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	Sub      string          `json:"sub"`
	ImageURL string          `json:"image_url"`
	Total    HeatmapMeasures `json:"total"`
}

// HeatmapColumnGroup is a header (a date, a month…) over its columns.
type HeatmapColumnGroup struct {
	Key     string          `json:"key"`
	Label   string          `json:"label"`
	Columns []HeatmapColumn `json:"columns"`
}

// HeatmapColumn is one column of the grid.
type HeatmapColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Title string `json:"title"` // full description, for the tooltip
}

// HeatmapCell is a non-empty cell: indexes into Rows and the flattened columns.
type HeatmapCell struct {
	Row      int             `json:"r"`
	Column   int             `json:"c"`
	Measures HeatmapMeasures `json:"m"`
}

// HeatmapGrid is one heatmap.
type HeatmapGrid struct {
	Source    string               `json:"source"`
	Row       string               `json:"row"`
	Column    string               `json:"column"`
	From      string               `json:"from"` // period of the grid, see Note
	To        string               `json:"to"`
	Groups    []HeatmapColumnGroup `json:"groups"`
	Rows      []HeatmapRow         `json:"rows"`
	TotalRows int                  `json:"total_rows"`
	Cells     []HeatmapCell        `json:"cells"`
	Total     HeatmapMeasures      `json:"total"`
	Note      string               `json:"note"`
}

type heatmapDim struct{ key, label, sub string }

type heatmapSource struct {
	hourly bool // rows have a time of day
	dims   map[string]heatmapDim
	from   string // FROM … WHERE with $1 merchant, $2 from, $3 to (exclusive), $4 filter stores, $5 stores
	ts     string // WIB timestamp of a row
	// measures are the SELECT expressions, in the order scan reads them.
	measures string
	scan     func(*HeatmapMeasures) []any
	rank     map[string]func(HeatmapMeasures) float64
}

const heatmapLineProfit = `(f.line_net - f.quantity * cost.unit_cost - COALESCE(f.line_share, 0) *
	(COALESCE(f.order_commission_fee, 0) + COALESCE(f.order_service_fee, 0) + COALESCE(f.order_transaction_fee, 0) +
	COALESCE((SELECT mfd.other_charges FROM commerce.marketplace_fee_details mfd WHERE mfd.order_id = f.order_id), 0)))`

const (
	heatmapActive      = `f.order_status NOT IN ('CANCELLED', 'UNPAID')`
	heatmapReturned    = `(f.order_status IN ('TO_RETURN', 'RETURNED') OR f.returned_quantity > 0 OR f.return_label = 'Permintaan Pengembalian')`
	heatmapAdsCategory = `COALESCE(NULLIF(pr.category, ''), 'Tanpa kategori')`
	heatmapCostJoin    = `
		LEFT JOIN insight.dim_products d ON d.variant_id = f.variant_id AND d.merchant_id = f.merchant_id
		LEFT JOIN LATERAL (
			SELECT COALESCE(NULLIF(d.cost_price, 0), NULLIF(d.last_purchase_cost, 0))::numeric AS unit_cost
		) cost ON true`
)

var heatmapSources = map[string]heatmapSource{
	"orders": {
		hourly: true,
		dims: map[string]heatmapDim{
			"product":  {"COALESCE(f.product_id::text, NULLIF(f.parent_sku, ''), f.product_name)", "f.product_name", "COALESCE(f.parent_sku, '')"},
			"variant":  {"COALESCE(f.variant_id::text, NULLIF(f.sku, ''), f.product_name)", "COALESCE(NULLIF(f.variation_name, ''), f.product_name)", "COALESCE(f.sku, '')"},
			"category": {"COALESCE(NULLIF(f.category, ''), 'Tanpa kategori')", "COALESCE(NULLIF(f.category, ''), 'Tanpa kategori')", "''"},
			"store":    {"COALESCE(NULLIF(f.store_name, ''), 'Tanpa toko')", "COALESCE(NULLIF(f.store_name, ''), 'Tanpa toko')", "''"},
			"courier":  {"COALESCE(NULLIF(f.shipping_carrier, ''), 'Belum ada ekspedisi')", "COALESCE(NULLIF(f.shipping_carrier, ''), 'Belum ada ekspedisi')", "''"},
			"payment":  {"COALESCE(NULLIF(f.payment_method, ''), 'Tidak diketahui')", "COALESCE(NULLIF(f.payment_method, ''), 'Tidak diketahui')", "''"},
			// NULL keys are dropped: a map of unknown places says nothing.
			"province": {"NULLIF(f.province, '')", "f.province", "''"},
			"city":     {"NULLIF(f.city, '')", "f.city", "COALESCE(f.province, '')"},
		},
		from: `insight.fact_order_lines f` + heatmapCostJoin + `
		LEFT JOIN LATERAL (
			SELECT EXTRACT(EPOCH FROM f.shipped_at_wib - f.paid_at_wib)::float8 / 3600 AS hours
			WHERE f.shipped_at_wib >= f.paid_at_wib
		) proc ON true
		LEFT JOIN (
			SELECT buyer_username, MIN(created_at_wib) AS first_at FROM insight.fact_order_lines
			WHERE merchant_id = $1 AND order_status NOT IN ('CANCELLED', 'UNPAID') AND NULLIF(buyer_username, '') IS NOT NULL
			  AND (NOT $4::bool OR seller_store_id = ANY($5::uuid[]))
			GROUP BY buyer_username
		) fb ON fb.buyer_username = f.buyer_username
		WHERE f.merchant_id = $1 AND f.created_at_wib >= $2::date AND f.created_at_wib < $3::date
		  AND f.order_status <> 'UNPAID' AND (NOT $4::bool OR f.seller_store_id = ANY($5::uuid[]))`,
		ts: "f.created_at_wib",
		measures: `
			COALESCE(SUM(f.line_net) FILTER (WHERE ` + heatmapActive + `), 0)::float8,
			COALESCE(SUM(` + heatmapLineProfit + `) FILTER (WHERE ` + heatmapActive + ` AND cost.unit_cost IS NOT NULL), 0)::float8,
			COALESCE(SUM(f.line_net) FILTER (WHERE ` + heatmapActive + ` AND cost.unit_cost IS NOT NULL), 0)::float8,
			COUNT(DISTINCT f.order_id) FILTER (WHERE ` + heatmapActive + `),
			COALESCE(SUM(f.quantity) FILTER (WHERE ` + heatmapActive + `), 0)::bigint,
			COUNT(DISTINCT f.order_id),
			COUNT(DISTINCT f.order_id) FILTER (WHERE f.order_status = 'CANCELLED'),
			COUNT(DISTINCT f.order_id) FILTER (WHERE ` + heatmapActive + ` AND ` + heatmapReturned + `),
			COUNT(DISTINCT f.buyer_username) FILTER (WHERE ` + heatmapActive + `),
			COUNT(DISTINCT f.buyer_username) FILTER (WHERE ` + heatmapActive + ` AND f.created_at_wib > fb.first_at),
			COALESCE(SUM(proc.hours) FILTER (WHERE ` + heatmapActive + `), 0)::float8,
			COUNT(proc.hours) FILTER (WHERE ` + heatmapActive + `),
			COUNT(DISTINCT f.order_id) FILTER (WHERE ` + heatmapActive + ` AND f.shipped_at_wib IS NOT NULL AND f.ship_by_at_wib IS NOT NULL),
			COUNT(DISTINCT f.order_id) FILTER (WHERE ` + heatmapActive + ` AND f.shipped_at_wib > f.ship_by_at_wib)`,
		scan: func(m *HeatmapMeasures) []any {
			return []any{&m.Revenue, &m.Profit, &m.CostedRevenue, &m.Orders, &m.Units, &m.AllOrders, &m.Cancelled, &m.Returned,
				&m.Buyers, &m.RepeatBuyers, &m.ProcessHours, &m.Processed, &m.ShipDue, &m.ShipLate}
		},
		rank: map[string]func(HeatmapMeasures) float64{
			"revenue":   func(m HeatmapMeasures) float64 { return m.Revenue },
			"profit":    func(m HeatmapMeasures) float64 { return m.Profit },
			"orders":    func(m HeatmapMeasures) float64 { return float64(m.Orders) },
			"units":     func(m HeatmapMeasures) float64 { return float64(m.Units) },
			"cancelled": func(m HeatmapMeasures) float64 { return float64(m.Cancelled) },
			"returned":  func(m HeatmapMeasures) float64 { return float64(m.Returned) },
			"buyers":    func(m HeatmapMeasures) float64 { return float64(m.Buyers) },
		},
	},
	"ads": {
		dims: map[string]heatmapDim{
			"product":  {"COALESCE(cp.master_product_id::text, 'campaign:' || a.campaign_id)", "COALESCE(pr.name, NULLIF(c.name, ''), 'Kampanye ' || a.campaign_id)", "COALESCE(pr.internal_sku, '')"},
			"category": {heatmapAdsCategory, heatmapAdsCategory, "''"},
			"campaign": {"a.channel_account_id::text || ':' || a.campaign_id", "COALESCE(NULLIF(c.name, ''), 'Kampanye ' || a.campaign_id)", "a.campaign_id::text"},
			"store":    {"COALESCE(ss.store_name, 'Tanpa toko')", "COALESCE(ss.store_name, 'Tanpa toko')", "''"},
		},
		from: `insight.ads_campaign_daily a
		LEFT JOIN insight.ads_campaigns c
		       ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
		LEFT JOIN LATERAL (
			SELECT master_product_id FROM inventory.channel_products
			WHERE merchant_id = a.merchant_id AND channel_account_id = a.channel_account_id
			  AND external_product_id = c.item_ids[1]::text
			LIMIT 1
		) cp ON true
		LEFT JOIN inventory.products pr ON pr.id = cp.master_product_id AND pr.merchant_id = a.merchant_id
		LEFT JOIN commerce.channel_accounts ca ON ca.id = a.channel_account_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = ca.seller_store_id
		WHERE a.merchant_id = $1 AND a.date >= $2::date AND a.date < $3::date
		  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))`,
		ts: "a.date::timestamp",
		measures: `
			COALESCE(SUM(a.impressions), 0)::bigint, COALESCE(SUM(a.clicks), 0)::bigint, COALESCE(SUM(a.broad_orders), 0)::bigint,
			COALESCE(SUM(a.expense), 0)::float8, COALESCE(SUM(a.broad_gmv), 0)::float8`,
		scan: func(m *HeatmapMeasures) []any {
			return []any{&m.Impressions, &m.Clicks, &m.AdOrders, &m.AdSpend, &m.AdGMV}
		},
		rank: map[string]func(HeatmapMeasures) float64{
			"ad_spend":  func(m HeatmapMeasures) float64 { return m.AdSpend },
			"clicks":    func(m HeatmapMeasures) float64 { return float64(m.Clicks) },
			"ad_gmv":    func(m HeatmapMeasures) float64 { return m.AdGMV },
			"ad_orders": func(m HeatmapMeasures) float64 { return float64(m.AdOrders) },
		},
	},
	"stock": {
		hourly: true,
		dims: map[string]heatmapDim{
			"product":  {"p.id::text", "p.name", "COALESCE(p.internal_sku, '')"},
			"variant":  {"pv.id::text", "COALESCE(NULLIF(pv.variant_name, ''), p.name)", "pv.sku"},
			"category": {"COALESCE(NULLIF(p.category, ''), 'Tanpa kategori')", "COALESCE(NULLIF(p.category, ''), 'Tanpa kategori')", "''"},
		},
		// Opening balances are the migration of existing stock, not a movement.
		from: `inventory.inventory_ledger l
		JOIN inventory.product_variants pv ON pv.id = l.variant_id AND pv.merchant_id = l.merchant_id
		JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = l.merchant_id
		WHERE l.merchant_id = $1 AND l.movement_type <> 'OPENING_BALANCE' AND l.on_hand_delta <> 0
		  AND l.created_at >= ($2::date)::timestamp AT TIME ZONE 'Asia/Jakarta'
		  AND l.created_at < ($3::date)::timestamp AT TIME ZONE 'Asia/Jakarta'
		  AND (NOT $4::bool OR l.seller_store_id = ANY($5::uuid[]))`,
		ts: "(l.created_at AT TIME ZONE 'Asia/Jakarta')",
		measures: `
			COALESCE(SUM(-l.on_hand_delta) FILTER (WHERE l.on_hand_delta < 0), 0)::bigint,
			COALESCE(SUM(l.on_hand_delta) FILTER (WHERE l.on_hand_delta > 0), 0)::bigint`,
		scan: func(m *HeatmapMeasures) []any { return []any{&m.StockOut, &m.StockIn} },
		rank: map[string]func(HeatmapMeasures) float64{
			"stock_out": func(m HeatmapMeasures) float64 { return float64(m.StockOut) },
			"stock_in":  func(m HeatmapMeasures) float64 { return float64(m.StockIn) },
		},
	},
	"purchase": {
		dims: map[string]heatmapDim{
			"supplier": {"s.id::text", "s.name", "''"},
			"product":  {"COALESCE(pv.product_id::text, i.sku)", "COALESCE(p.name, i.sku)", "COALESCE(p.internal_sku, i.sku)"},
		},
		from: `procure.purchase_orders po
		JOIN procure.purchase_order_items i ON i.po_id = po.id AND i.merchant_id = po.merchant_id
		JOIN procure.suppliers s ON s.id = po.supplier_id AND s.merchant_id = po.merchant_id
		LEFT JOIN inventory.product_variants pv ON pv.id = i.variant_id AND pv.merchant_id = po.merchant_id
		LEFT JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = po.merchant_id
		WHERE po.merchant_id = $1 AND po.order_date >= $2::date AND po.order_date < $3::date
		  AND po.status NOT IN ('DRAFT', 'CANCELLED') AND (NOT $4::bool OR po.seller_store_id = ANY($5::uuid[]))`,
		ts: "po.order_date::timestamp",
		measures: `
			COUNT(DISTINCT po.id), COALESCE(SUM(i.ordered_qty), 0)::bigint, COALESCE(SUM(i.ordered_qty * i.unit_cost), 0)::float8`,
		scan: func(m *HeatmapMeasures) []any {
			return []any{&m.PurchaseOrders, &m.PurchaseUnits, &m.PurchaseValue}
		},
		rank: map[string]func(HeatmapMeasures) float64{
			"purchase_value":  func(m HeatmapMeasures) float64 { return m.PurchaseValue },
			"purchase_orders": func(m HeatmapMeasures) float64 { return float64(m.PurchaseOrders) },
			"purchase_units":  func(m HeatmapMeasures) float64 { return float64(m.PurchaseUnits) },
		},
	},
}

// heatmapColumnSQL is the (group key, column key) of a timestamp expression.
func heatmapColumnSQL(column, ts string) (string, string) {
	switch column {
	case "day":
		return "to_char(" + ts + ", 'YYYY-MM-DD')", "(EXTRACT(HOUR FROM " + ts + ")::int / 4 * 4)::text"
	case "week":
		return "to_char(date_trunc('week', " + ts + "), 'YYYY-MM-DD')", "EXTRACT(ISODOW FROM " + ts + ")::int::text"
	case "month":
		return "to_char(" + ts + ", 'YYYY-MM')", "EXTRACT(DAY FROM " + ts + ")::int::text"
	case "year":
		return "to_char(" + ts + ", 'YYYY')", "EXTRACT(MONTH FROM " + ts + ")::int::text"
	case "weekday_hour":
		return "EXTRACT(ISODOW FROM " + ts + ")::int::text", "(EXTRACT(HOUR FROM " + ts + ")::int / 4 * 4)::text"
	case "weekday":
		return "'all'", "EXTRACT(ISODOW FROM " + ts + ")::int::text"
	default: // hour
		return "'all'", "EXTRACT(HOUR FROM " + ts + ")::int::text"
	}
}

var (
	heatmapDays       = []string{"Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"}
	heatmapDaysLong   = []string{"Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Minggu"}
	heatmapMonths     = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	heatmapNeedsHours = map[string]bool{"day": true, "weekday_hour": true, "hour": true}
)

func heatmapDate(d time.Time) string {
	return fmt.Sprintf("%d %s %d", d.Day(), heatmapMonths[d.Month()-1], d.Year())
}

func heatmapHours(h, step int) string { return fmt.Sprintf("%02d:00–%02d:00", h, h+step) }

// heatmapColumns lists every column of the period, with or without data.
func heatmapColumns(column string, from, to time.Time) []HeatmapColumnGroup {
	iso := func(d time.Time) int { return (int(d.Weekday())+6)%7 + 1 }
	out := []HeatmapColumnGroup{}
	switch column {
	case "day":
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			g := HeatmapColumnGroup{Key: d.Format("2006-01-02"), Label: heatmapDate(d) + " (" + heatmapDays[iso(d)-1] + ")"}
			for h := 0; h < 24; h += 4 {
				g.Columns = append(g.Columns, HeatmapColumn{fmt.Sprint(h), fmt.Sprintf("%02d", h), heatmapDate(d) + ", " + heatmapHours(h, 4)})
			}
			out = append(out, g)
		}
	case "week":
		for d := from.AddDate(0, 0, 1-iso(from)); !d.After(to); d = d.AddDate(0, 0, 7) {
			end := d.AddDate(0, 0, 6)
			g := HeatmapColumnGroup{Key: d.Format("2006-01-02"),
				Label: fmt.Sprintf("%d %s – %d %s", d.Day(), heatmapMonths[d.Month()-1], end.Day(), heatmapMonths[end.Month()-1])}
			for i := 0; i < 7; i++ {
				day := d.AddDate(0, 0, i)
				g.Columns = append(g.Columns, HeatmapColumn{fmt.Sprint(i + 1), heatmapDays[i], heatmapDaysLong[i] + ", " + heatmapDate(day)})
			}
			out = append(out, g)
		}
	case "month":
		for d := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC); !d.After(to); d = d.AddDate(0, 1, 0) {
			g := HeatmapColumnGroup{Key: d.Format("2006-01"), Label: fmt.Sprintf("%s %d", heatmapMonths[d.Month()-1], d.Year())}
			for day := d; day.Month() == d.Month(); day = day.AddDate(0, 0, 1) {
				g.Columns = append(g.Columns, HeatmapColumn{fmt.Sprint(day.Day()), fmt.Sprint(day.Day()), heatmapDate(day)})
			}
			out = append(out, g)
		}
	case "year":
		for y := from.Year(); y <= to.Year(); y++ {
			g := HeatmapColumnGroup{Key: fmt.Sprint(y), Label: fmt.Sprint(y)}
			for i, name := range heatmapMonths {
				g.Columns = append(g.Columns, HeatmapColumn{fmt.Sprint(i + 1), name, fmt.Sprintf("%s %d", name, y)})
			}
			out = append(out, g)
		}
	case "weekday_hour":
		for i, name := range heatmapDaysLong {
			g := HeatmapColumnGroup{Key: fmt.Sprint(i + 1), Label: name}
			for h := 0; h < 24; h += 4 {
				g.Columns = append(g.Columns, HeatmapColumn{fmt.Sprint(h), fmt.Sprintf("%02d", h), "Setiap " + name + ", " + heatmapHours(h, 4)})
			}
			out = append(out, g)
		}
	case "weekday":
		g := HeatmapColumnGroup{Key: "all", Label: "Hari dalam minggu"}
		for i, name := range heatmapDaysLong {
			g.Columns = append(g.Columns, HeatmapColumn{fmt.Sprint(i + 1), name, "Setiap " + name})
		}
		out = append(out, g)
	case "hour":
		g := HeatmapColumnGroup{Key: "all", Label: "Jam dalam sehari (WIB)"}
		for h := 0; h < 24; h++ {
			g.Columns = append(g.Columns, HeatmapColumn{fmt.Sprint(h), fmt.Sprintf("%02d", h), "Setiap hari, " + heatmapHours(h, 1)})
		}
		out = append(out, g)
	}
	return out
}

func heatmapPeriod(fromS, toS string) (time.Time, time.Time, error) {
	from, err1 := time.Parse("2006-01-02", fromS)
	to, err2 := time.Parse("2006-01-02", toS)
	if err1 != nil || err2 != nil || to.Before(from) || int(to.Sub(from).Hours()/24)+1 > heatmapMaxRangeDays {
		return from, to, fmt.Errorf("%w: period %q – %q", ErrHeatmapRequest, fromS, toS)
	}
	return from, to, nil
}

// Heatmap builds one heatmap. ctx carries the merchant's store scope.
func (m *Heatmaps) Heatmap(ctx context.Context, merchantID string, req HeatmapRequest) (HeatmapGrid, error) {
	out := HeatmapGrid{Source: req.Source, Row: req.Row, Column: req.Column,
		Groups: []HeatmapColumnGroup{}, Rows: []HeatmapRow{}, Cells: []HeatmapCell{}}
	src, ok := heatmapSources[req.Source]
	if !ok {
		return out, fmt.Errorf("%w: source %q", ErrHeatmapRequest, req.Source)
	}
	dim, ok := src.dims[req.Row]
	if !ok {
		return out, fmt.Errorf("%w: row %q of %s", ErrHeatmapRequest, req.Row, req.Source)
	}
	rank, ok := src.rank[req.RankBy]
	if !ok {
		return out, fmt.Errorf("%w: rank %q of %s", ErrHeatmapRequest, req.RankBy, req.Source)
	}
	from, to, err := heatmapPeriod(req.From, req.To)
	if err != nil {
		return out, err
	}
	if heatmapNeedsHours[req.Column] && !src.hourly {
		return out, fmt.Errorf("%w: %s has no hours", ErrHeatmapRequest, req.Source)
	}
	if first := to.AddDate(0, 0, 1-heatmapMaxHourlyDays); req.Column == "day" && from.Before(first) {
		from = first
		out.Note = fmt.Sprintf("Tampilan per jam memuat %d hari terakhir dari periode yang dipilih.", heatmapMaxHourlyDays)
	}
	out.From, out.To = from.Format("2006-01-02"), to.Format("2006-01-02")
	if out.Groups = heatmapColumns(req.Column, from, to); len(out.Groups) == 0 {
		return out, fmt.Errorf("%w: column %q", ErrHeatmapRequest, req.Column)
	}
	colIndex := map[[2]string]int{}
	for _, g := range out.Groups {
		for _, c := range g.Columns {
			colIndex[[2]string{g.Key, c.Key}] = len(colIndex)
		}
	}
	if req.Limit < 1 || req.Limit > heatmapMaxRows {
		req.Limit = 10
	}

	filterStores, stores := heatmapStores(ctx)
	gk, ck := heatmapColumnSQL(req.Column, src.ts)
	cols := "k.rk, k.gk, k.ck"
	// The keys are computed in a lateral so GROUPING SETS can name them.
	body := strings.Replace(src.from, "WHERE "+heatmapAlias(req.Source)+".merchant_id = $1", `
		CROSS JOIN LATERAL (SELECT `+dim.key+` AS rk, `+gk+` AS gk, `+ck+` AS ck) k
		WHERE k.rk IS NOT NULL AND `+heatmapAlias(req.Source)+`.merchant_id = $1`, 1)
	args := []any{merchantID, from, to.AddDate(0, 0, 1), filterStores, stores}
	if len(req.ProductIDs) > 0 {
		if req.Source != "orders" {
			return out, fmt.Errorf("%w: %s has no product filter", ErrHeatmapRequest, req.Source)
		}
		body += ` AND f.product_id = ANY($6::uuid[])`
		args = append(args, req.ProductIDs)
	}
	rows, err := m.pool.Query(ctx, `
		SELECT GROUPING(k.rk), GROUPING(k.gk), COALESCE(k.rk, ''), COALESCE(k.gk, ''), COALESCE(k.ck, ''),
		       CASE WHEN GROUPING(k.rk) = 0 AND GROUPING(k.gk) = 1 THEN COALESCE(MAX(`+dim.label+`), '') ELSE '' END,
		       CASE WHEN GROUPING(k.rk) = 0 AND GROUPING(k.gk) = 1 THEN COALESCE(MAX(`+dim.sub+`), '') ELSE '' END,`+src.measures+`
		FROM `+body+`
		GROUP BY GROUPING SETS ((`+cols+`), (k.rk), ())`, args...)
	if err != nil {
		return out, fmt.Errorf("heatmap %s: %w", req.Source, err)
	}
	defer rows.Close()
	type cell struct {
		row string
		col int
		m   HeatmapMeasures
	}
	var cells []cell
	for rows.Next() {
		var (
			noRow, noCol     int
			rk, g, c, lb, sb string
			v                HeatmapMeasures
		)
		if err := rows.Scan(append([]any{&noRow, &noCol, &rk, &g, &c, &lb, &sb}, src.scan(&v)...)...); err != nil {
			return out, fmt.Errorf("heatmap %s: %w", req.Source, err)
		}
		switch {
		case noRow == 1:
			out.Total = v
		case noCol == 1:
			if rank(v) != 0 {
				out.Rows = append(out.Rows, HeatmapRow{Key: rk, Label: lb, Sub: sb, Total: v})
			}
		default:
			if i, ok := colIndex[[2]string{g, c}]; ok {
				cells = append(cells, cell{rk, i, v})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("heatmap %s: %w", req.Source, err)
	}

	sort.Slice(out.Rows, func(i, j int) bool {
		a, b := rank(out.Rows[i].Total), rank(out.Rows[j].Total)
		if a != b {
			return a > b
		}
		return out.Rows[i].Key < out.Rows[j].Key
	})
	out.TotalRows = len(out.Rows)
	if len(out.Rows) > req.Limit {
		out.Rows = out.Rows[:req.Limit]
	}
	rowIndex := make(map[string]int, len(out.Rows))
	for i, r := range out.Rows {
		rowIndex[r.Key] = i
	}
	for _, c := range cells {
		if i, ok := rowIndex[c.row]; ok {
			out.Cells = append(out.Cells, HeatmapCell{i, c.col, c.m})
		}
	}
	sort.Slice(out.Cells, func(i, j int) bool {
		a, b := out.Cells[i], out.Cells[j]
		return a.Row < b.Row || a.Row == b.Row && a.Column < b.Column
	})
	if req.Row == "product" || req.Row == "variant" {
		if err := m.heatmapImages(ctx, merchantID, out.Rows); err != nil {
			return out, err
		}
	}
	return out, nil
}

func heatmapAlias(source string) string {
	return map[string]string{"orders": "f", "ads": "a", "stock": "l", "purchase": "po"}[source]
}

// heatmapImages sets the image of product and variant rows (keyed by their ID).
func (m *Heatmaps) heatmapImages(ctx context.Context, merchantID string, list []HeatmapRow) error {
	keys := make([]string, len(list))
	for i, r := range list {
		keys[i] = r.Key
	}
	rows, err := m.pool.Query(ctx, `
		SELECT x.id, COALESCE(NULLIF(x.img, ''), (
			SELECT image_url FROM inventory.channel_products
			WHERE merchant_id = $1 AND master_product_id = x.product_id AND NULLIF(image_url, '') IS NOT NULL LIMIT 1), '')
		FROM (
			SELECT p.id::text AS id, p.id AS product_id, p.image_url AS img FROM inventory.products p
			WHERE p.merchant_id = $1 AND p.id::text = ANY($2)
			UNION ALL
			SELECT v.id::text, v.product_id, COALESCE(NULLIF(v.image_url, ''), p.image_url) FROM inventory.product_variants v
			JOIN inventory.products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id
			WHERE v.merchant_id = $1 AND v.id::text = ANY($2)
		) x`, merchantID, keys)
	if err != nil {
		return fmt.Errorf("heatmap images: %w", err)
	}
	images := map[string]string{}
	var id, img string
	if _, err := pgx.ForEachRow(rows, []any{&id, &img}, func() error { images[id] = img; return nil }); err != nil {
		return fmt.Errorf("heatmap images: %w", err)
	}
	for i := range list {
		list[i].ImageURL = images[list[i].Key]
	}
	return nil
}

// ---------------------------------------------------------------------------
// Overview: KPI cards, peaks, top products and insights of the period
// ---------------------------------------------------------------------------

// HeatmapPeak is the best slot of the period.
type HeatmapPeak struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

// HeatmapTopProduct is a product by profit.
type HeatmapTopProduct struct {
	Name   string  `json:"name"`
	SKU    string  `json:"sku"`
	Profit float64 `json:"profit"`
}

// HeatmapInsight is one computed finding. Tone: positive | warning | info.
type HeatmapInsight struct {
	Tone string `json:"tone"`
	Text string `json:"text"`
}

// HeatmapPeriods are the totals of a period and of the one before it.
type HeatmapPeriods struct {
	From    string          `json:"from"`
	To      string          `json:"to"`
	Days    int             `json:"days"`
	Current HeatmapMeasures `json:"current"`
	// Previous is the period of the same length before From; nil when the
	// order (ad) data does not reach back that far, so a growth against a
	// partly empty period is never shown.
	Previous     *HeatmapMeasures `json:"previous"`
	PreviousAds  *HeatmapMeasures `json:"previous_ads"`
	PreviousFrom string           `json:"previous_from"`
	PreviousTo   string           `json:"previous_to"`
	LastOrderAt  string           `json:"last_order_at"`
}

// HeatmapOverview accompanies every heatmap of a period.
type HeatmapOverview struct {
	HeatmapPeriods
	PeakRevenue  *HeatmapPeak        `json:"peak_revenue"`
	PeakOrders   *HeatmapPeak        `json:"peak_orders"`
	PeakConv     *HeatmapPeak        `json:"peak_conversion"`
	DailyRevenue float64             `json:"daily_revenue"`
	TopProducts  []HeatmapTopProduct `json:"top_products"`
	Insights     []HeatmapInsight    `json:"insights"`
}

// heatmapPeriods sums sales and ads between from and to, optionally of one
// product category. Ads of a category are those of its product campaigns;
// without a category they include shop ads.
func (m *Heatmaps) heatmapPeriods(ctx context.Context, merchantID string, from, to time.Time, category string) (HeatmapPeriods, error) {
	out := HeatmapPeriods{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Days: int(to.Sub(from).Hours()/24) + 1}
	prevFrom, prevTo := from.AddDate(0, 0, -out.Days), from.AddDate(0, 0, -1)
	out.PreviousFrom, out.PreviousTo = prevFrom.Format("2006-01-02"), prevTo.Format("2006-01-02")
	filterStores, stores := heatmapStores(ctx)
	accounts := repository.StoreAccountsFilter(ctx, "channel_account_id")

	var firstOrder, lastOrder, firstAd *time.Time
	if err := m.pool.QueryRow(ctx, `
		SELECT MIN(created_at_wib), MAX(created_at_wib) FROM insight.fact_order_lines
		WHERE merchant_id = $1 AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`,
		merchantID, filterStores, stores).Scan(&firstOrder, &lastOrder); err != nil {
		return out, fmt.Errorf("heatmap data span: %w", err)
	}
	if lastOrder != nil {
		out.LastOrderAt = lastOrder.Format("2006-01-02T15:04:05") + "+07:00"
	}
	if err := m.pool.QueryRow(ctx, `SELECT MIN(date)::timestamp FROM insight.ads_daily WHERE merchant_id = $1`+accounts,
		merchantID).Scan(&firstAd); err != nil {
		return out, fmt.Errorf("heatmap ads span: %w", err)
	}

	orders, campaigns := heatmapSources["orders"], heatmapSources["ads"]
	sales := func(f, t time.Time, v *HeatmapMeasures) error {
		err := m.pool.QueryRow(ctx, `SELECT `+orders.measures+` FROM `+orders.from+`
			AND ($6 = '' OR `+orders.dims["category"].key+` = $6)`,
			merchantID, f, t.AddDate(0, 0, 1), filterStores, stores, category).Scan(orders.scan(v)...)
		if err != nil {
			return fmt.Errorf("heatmap sales: %w", err)
		}
		return nil
	}
	ads := func(f, t time.Time, v *HeatmapMeasures) error {
		var err error
		if category != "" {
			err = m.pool.QueryRow(ctx, `SELECT `+campaigns.measures+` FROM `+campaigns.from+` AND `+heatmapAdsCategory+` = $6`,
				merchantID, f, t.AddDate(0, 0, 1), filterStores, stores, category).Scan(campaigns.scan(v)...)
		} else {
			err = m.pool.QueryRow(ctx, `SELECT `+campaigns.measures+` FROM insight.ads_daily a
				WHERE a.merchant_id = $1 AND a.date BETWEEN $2 AND $3`+repository.StoreAccountsFilter(ctx, "a.channel_account_id"),
				merchantID, f, t).Scan(campaigns.scan(v)...)
		}
		if err != nil {
			return fmt.Errorf("heatmap ads: %w", err)
		}
		return nil
	}
	if err := errors.Join(sales(from, to, &out.Current), ads(from, to, &out.Current)); err != nil {
		return out, err
	}
	covers := func(first *time.Time) bool { return first != nil && first.Before(prevFrom.AddDate(0, 0, 1)) }
	if covers(firstOrder) {
		out.Previous = &HeatmapMeasures{}
		if err := sales(prevFrom, prevTo, out.Previous); err != nil {
			return out, err
		}
	}
	if covers(firstAd) {
		out.PreviousAds = &HeatmapMeasures{}
		if err := ads(prevFrom, prevTo, out.PreviousAds); err != nil {
			return out, err
		}
	}
	return out, nil
}

// heatmapStores is the store scope of ctx as query parameters.
func heatmapStores(ctx context.Context) (bool, []string) {
	filter, stores := effectiveComparisonStores(ctx)
	if stores == nil {
		stores = []string{}
	}
	return filter, stores
}

// HeatmapOverview builds the overview between from and to (WIB dates, inclusive).
func (m *Heatmaps) HeatmapOverview(ctx context.Context, merchantID, fromS, toS string) (HeatmapOverview, error) {
	out := HeatmapOverview{TopProducts: []HeatmapTopProduct{}, Insights: []HeatmapInsight{}}
	from, to, err := heatmapPeriod(fromS, toS)
	if err != nil {
		return out, err
	}
	if out.HeatmapPeriods, err = m.heatmapPeriods(ctx, merchantID, from, to, ""); err != nil {
		return out, err
	}
	out.DailyRevenue = out.Current.Revenue / float64(out.Days)
	filterStores, stores := heatmapStores(ctx)
	accounts := repository.StoreAccountsFilter(ctx, "channel_account_id")

	// Best hour of the period, and orders per hour of day.
	slots, err := m.pool.Query(ctx, `
		SELECT date_trunc('hour', f.created_at_wib), SUM(f.line_net)::float8, COUNT(DISTINCT f.order_id)
		FROM insight.fact_order_lines f
		WHERE f.merchant_id = $1 AND f.created_at_wib >= $2::date AND f.created_at_wib < $3::date AND `+heatmapActive+`
		  AND (NOT $4::bool OR f.seller_store_id = ANY($5::uuid[]))
		GROUP BY 1 ORDER BY 1`, merchantID, from, to.AddDate(0, 0, 1), filterStores, stores)
	if err != nil {
		return out, fmt.Errorf("heatmap hours: %w", err)
	}
	var (
		at      time.Time
		rev     float64
		n       int64
		perHour [24]int64
	)
	if _, err := pgx.ForEachRow(slots, []any{&at, &rev, &n}, func() error {
		perHour[at.Hour()] += n
		label := fmt.Sprintf("%d %s, %s", at.Day(), heatmapMonths[at.Month()-1], heatmapHours(at.Hour(), 1))
		if out.PeakRevenue == nil || rev > out.PeakRevenue.Value {
			out.PeakRevenue = &HeatmapPeak{label, rev}
		}
		if out.PeakOrders == nil || float64(n) > out.PeakOrders.Value {
			out.PeakOrders = &HeatmapPeak{label, float64(n)}
		}
		return nil
	}); err != nil {
		return out, fmt.Errorf("heatmap hours: %w", err)
	}

	// Best ad conversion day (Shopee reports ads per day).
	var day time.Time
	var conv float64
	err = m.pool.QueryRow(ctx, `
		SELECT date::timestamp, SUM(broad_orders)::float8 / SUM(clicks) * 100 FROM insight.ads_daily
		WHERE merchant_id = $1 AND date BETWEEN $2 AND $3`+accounts+`
		GROUP BY date HAVING SUM(clicks) >= $4 ORDER BY 2 DESC, 1 DESC LIMIT 1`,
		merchantID, from, to, heatmapMinPeakClicks).Scan(&day, &conv)
	if err == nil {
		out.PeakConv = &HeatmapPeak{fmt.Sprintf("%d %s", day.Day(), heatmapMonths[day.Month()-1]), conv}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, fmt.Errorf("heatmap conversion peak: %w", err)
	}

	top, err := m.pool.Query(ctx, `
		SELECT MAX(f.product_name), COALESCE(MAX(f.parent_sku), ''), SUM(`+heatmapLineProfit+`)::float8 AS profit
		FROM insight.fact_order_lines f`+heatmapCostJoin+`
		WHERE f.merchant_id = $1 AND f.created_at_wib >= $2::date AND f.created_at_wib < $3::date AND `+heatmapActive+`
		  AND cost.unit_cost IS NOT NULL AND (NOT $4::bool OR f.seller_store_id = ANY($5::uuid[]))
		GROUP BY COALESCE(f.product_id::text, NULLIF(f.parent_sku, ''), f.product_name)
		HAVING SUM(`+heatmapLineProfit+`) > 0
		ORDER BY profit DESC LIMIT 3`, merchantID, from, to.AddDate(0, 0, 1), filterStores, stores)
	if err != nil {
		return out, fmt.Errorf("heatmap top products: %w", err)
	}
	if out.TopProducts, err = pgx.CollectRows(top, func(r pgx.CollectableRow) (p HeatmapTopProduct, err error) {
		return p, r.Scan(&p.Name, &p.SKU, &p.Profit)
	}); err != nil {
		return out, fmt.Errorf("heatmap top products: %w", err)
	}
	out.TopProducts = nonNil(out.TopProducts)

	add := func(tone, format string, args ...any) {
		out.Insights = append(out.Insights, HeatmapInsight{tone, fmt.Sprintf(format, args...)})
	}
	if out.PeakConv != nil {
		add("positive", "Konversi iklan tertinggi: %s (%s%%).", out.PeakConv.Label, heatmapDecimal(out.PeakConv.Value))
	}
	if len(out.TopProducts) > 0 {
		add("positive", "Produk paling menguntungkan: %s (profit %s).", heatmapShort(out.TopProducts[0].Name), rupiah(out.TopProducts[0].Profit))
	}
	// Stock is shared by every store, so days of stock only make sense
	// against the sales of all of them.
	if !filterStores {
		risk, err := m.heatmapStockRisk(ctx, merchantID, from, to, out.Days)
		if err != nil {
			return out, err
		}
		if risk != "" {
			add("warning", "%s", risk)
		}
	}
	if start, share := heatmapBestWindow(perHour); share > 0 {
		add("info", "Jam tersibuk: %02d:00–%02d:00 (%s%% order). Pertimbangkan memfokuskan anggaran iklan dan promo di jam ini.",
			start, start+3, heatmapDecimal(share))
	}
	return out, nil
}

// heatmapStockRisk names the best seller that runs out within two weeks at the
// sales pace of the period.
func (m *Heatmaps) heatmapStockRisk(ctx context.Context, merchantID string, from, to time.Time, days int) (string, error) {
	var name string
	var units, stock int64
	err := m.pool.QueryRow(ctx, `
		WITH sold AS (
			SELECT f.product_id, MAX(f.product_name) AS name, SUM(f.quantity)::bigint AS units, SUM(f.line_net) AS revenue
			FROM insight.fact_order_lines f
			WHERE f.merchant_id = $1 AND f.created_at_wib >= $2::date AND f.created_at_wib < $3::date
			  AND f.product_id IS NOT NULL AND `+heatmapActive+`
			GROUP BY f.product_id HAVING SUM(f.quantity) >= 5
		), stock AS (
			SELECT v.product_id, SUM(GREATEST(b.on_hand - b.reserved, 0))::bigint AS available
			FROM inventory.inventory_balances b
			JOIN inventory.product_variants v ON v.id = b.variant_id AND v.merchant_id = b.merchant_id
			WHERE b.merchant_id = $1 AND v.product_id IN (SELECT product_id FROM sold)
			GROUP BY v.product_id
		)
		SELECT s.name, s.units, k.available FROM sold s JOIN stock k USING (product_id)
		WHERE k.available * $4::float8 / s.units <= 14
		ORDER BY s.revenue DESC LIMIT 1`, merchantID, from, to.AddDate(0, 0, 1), days).Scan(&name, &units, &stock)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("heatmap stock risk: %w", err)
	}
	if stock == 0 {
		return fmt.Sprintf("Stok habis: %s (terjual %d unit pada periode ini).", heatmapShort(name), units), nil
	}
	return fmt.Sprintf("Risiko stockout: %s (sisa ±%d hari).", heatmapShort(name), int(float64(stock)*float64(days)/float64(units))), nil
}

// heatmapBestWindow is the busiest 3-hour window of the day and its share of orders, %.
func heatmapBestWindow(perHour [24]int64) (start int, share float64) {
	var total, best int64
	for _, n := range perHour {
		total += n
	}
	if total == 0 {
		return 0, 0
	}
	for h := 0; h+3 <= 24; h++ {
		if n := perHour[h] + perHour[h+1] + perHour[h+2]; n > best {
			best, start = n, h
		}
	}
	return start, float64(best) / float64(total) * 100
}

func heatmapDecimal(v float64) string {
	return strings.Replace(fmt.Sprintf("%.1f", v), ".", ",", 1)
}

func heatmapShort(name string) string {
	if r := []rune(name); len(r) > 48 {
		return strings.TrimSpace(string(r[:47])) + "…"
	}
	return name
}
