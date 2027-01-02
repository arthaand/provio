package insight

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func day(s string) time.Time {
	d, _ := time.Parse("2006-01-02", s)
	return d
}

func TestHeatmapColumns(t *testing.T) {
	count := func(gs []HeatmapColumnGroup) (n int) {
		for _, g := range gs {
			n += len(g.Columns)
		}
		return n
	}
	for _, tc := range []struct {
		column, from, to string
		groups, columns  int
		first            string
	}{
		{"day", "2026-12-27", "2026-12-31", 5, 30, "27 Des 2026 (Min)"},
		{"week", "2026-12-02", "2026-12-08", 2, 14, "30 Nov – 6 Des"}, // 2 Dec is a Wednesday
		{"month", "2026-02-10", "2026-03-01", 2, 59, "Feb 2026"},
		{"year", "2025-12-31", "2026-01-01", 2, 24, "2025"},
		{"weekday_hour", "2026-12-01", "2026-12-01", 7, 42, "Senin"},
		{"weekday", "2026-12-01", "2026-12-01", 1, 7, "Hari dalam minggu"},
		{"hour", "2026-12-01", "2026-12-01", 1, 24, "Jam dalam sehari (WIB)"},
	} {
		gs := heatmapColumns(tc.column, day(tc.from), day(tc.to))
		if len(gs) != tc.groups || count(gs) != tc.columns || gs[0].Label != tc.first {
			t.Errorf("%s: %d groups, %d columns, first %q", tc.column, len(gs), count(gs), gs[0].Label)
		}
	}
	if gs := heatmapColumns("nope", day("2026-12-01"), day("2026-12-02")); len(gs) != 0 {
		t.Errorf("unknown column gave %d groups", len(gs))
	}
}

func TestHeatmapBestWindow(t *testing.T) {
	var h [24]int64
	if _, share := heatmapBestWindow(h); share != 0 {
		t.Errorf("no orders: share %v", share)
	}
	h[3], h[19], h[20], h[21] = 2, 3, 3, 2
	if start, share := heatmapBestWindow(h); start != 19 || share != 80 {
		t.Errorf("got %d, %v", start, share)
	}
}

func TestHeatmapRejectsBadRequests(t *testing.T) {
	ok := HeatmapRequest{Source: "orders", Row: "product", Column: "day", RankBy: "revenue", From: "2026-12-01", To: "2026-12-07"}
	for name, change := range map[string]func(*HeatmapRequest){
		"source":        func(r *HeatmapRequest) { r.Source = "x" },
		"row":           func(r *HeatmapRequest) { r.Row = "supplier" },
		"rank":          func(r *HeatmapRequest) { r.RankBy = "clicks" },
		"column":        func(r *HeatmapRequest) { r.Column = "x'; --" },
		"reversed":      func(r *HeatmapRequest) { r.From, r.To = r.To, r.From },
		"no period":     func(r *HeatmapRequest) { r.From = "" },
		"ads per hour":  func(r *HeatmapRequest) { r.Source, r.RankBy = "ads", "clicks" },
		"endless range": func(r *HeatmapRequest) { r.From = "2000-01-01" },
	} {
		r := ok
		change(&r)
		if _, err := new(Heatmaps).Heatmap(context.Background(), "m", r); !errors.Is(err, ErrHeatmapRequest) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// TestHeatmapQueries runs every source, row and column against PostgreSQL. It
// only reads. HEATMAP_TEST_MERCHANT picks the merchant, HEATMAP_TEST_DUMP a
// directory for the JSON of each grid.
func TestHeatmapQueries(t *testing.T) {
	dsn, merchant := os.Getenv("PROVIO_TEST_DATABASE_URL"), os.Getenv("HEATMAP_TEST_MERCHANT")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	if merchant == "" {
		merchant = "7f3e2a10-0000-4000-8000-00000000a11c"
	}
	from, to := os.Getenv("HEATMAP_TEST_FROM"), os.Getenv("HEATMAP_TEST_TO")
	if from == "" {
		from, to = "2026-11-01", "2026-12-31"
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m := New(pool)
	dump := func(name string, v any) {
		if dir := os.Getenv("HEATMAP_TEST_DUMP"); dir != "" {
			b, _ := json.Marshal(v)
			if err := os.WriteFile(filepath.Join(dir, name+".json"), b, 0o600); err != nil {
				t.Error(err)
			}
		}
	}
	one, _ := WithStore(ctx, "7f3e2a10-0000-4000-8000-00000000ffff") // a store without data
	for name, src := range heatmapSources {
		for row := range src.dims {
			for _, col := range []string{"day", "week", "month", "year", "weekday_hour", "weekday", "hour"} {
				if heatmapNeedsHours[col] && !src.hourly {
					continue
				}
				for rank := range src.rank {
					req := HeatmapRequest{Source: name, Row: row, Column: col, RankBy: rank, From: from, To: to}
					g, err := NewHeatmaps(m).Heatmap(ctx, merchant, req)
					if err != nil {
						t.Fatalf("%s/%s/%s: %v", name, row, col, err)
					}
					// Additive measures of a row equal the sum of its cells.
					for i, r := range g.Rows {
						var units, clicks, out int64
						for _, c := range g.Cells {
							if c.Row == i {
								units, clicks, out = units+c.Measures.Units, clicks+c.Measures.Clicks, out+c.Measures.StockOut
							}
						}
						if units != r.Total.Units || clicks != r.Total.Clicks || out != r.Total.StockOut {
							t.Errorf("%s/%s/%s row %q: cells do not add up to the row", name, row, col, r.Label)
						}
					}
					dump(name+"-"+row+"-"+col+"-"+rank, g)
				}
				g, err := NewHeatmaps(m).Heatmap(one, merchant, HeatmapRequest{Source: name, Row: row, Column: col, RankBy: firstKey(src.rank), From: from, To: to})
				if err != nil || len(g.Rows) != 0 {
					t.Errorf("%s/%s/%s: store scope leaks %d rows, err %v", name, row, col, len(g.Rows), err)
				}
			}
		}
	}
	o, err := NewHeatmaps(m).HeatmapOverview(ctx, merchant, from, to)
	if err != nil {
		t.Fatal(err)
	}
	dump("overview", o)
	if o, err = NewHeatmaps(m).HeatmapOverview(one, merchant, from, to); err != nil || o.Current.Orders != 0 || o.Current.Clicks != 0 {
		t.Errorf("overview of an empty store: %+v, %v", o.Current, err)
	}
}

func firstKey[V any](m map[string]V) string {
	for k := range m {
		return k
	}
	return ""
}
